package main

import (
	"bufio"
	"fmt"
	"net"
	"strings"
	"time"
	"sync"
	c "main/common"
	d "main/gameplay"
)

const (
	OutQueuesize = 64
)

type HandlerFunc func(s *Server, c *c.Player, str string)

func game(f func(*d.World, *c.Player, string)) HandlerFunc {
    return func(s *Server, p *c.Player, arg string) {
        f(s.World, p, arg)
    }
}

type Command struct {
	Handler HandlerFunc
	NeedLog	bool
}

type Server struct {
	mu sync.RWMutex
	connLog map[string][]time.Time
	nextGroup int
	handlers map[string]Command
	World *d.World
}

const (
	maxBytes = 1024
	startRoom = "room.start"
)

func NewServer() (*Server, error) {
	a, err := d.LoadGame("gameplay/map.json")
	if err != nil {
		return nil, err
	}
	
	i := d.NewWorld(a)

	s := &Server{
		World : i,
		connLog: make(map[string][]time.Time),
		handlers: make(map[string]Command),
	}
	s.registrerCoreHandlers()
	return s, nil
}

func (s *Server) Serve(l net.Listener) error {
	for {
		conn, err := l.Accept()
		if err != nil {
			return err
		}
		go s.handlePlayer(conn)
	}
}


func NewPlayer(conn net.Conn) *c.Player {
	ip, _, err := net.SplitHostPort(conn.RemoteAddr().String())
	if err != nil {
		ip = conn.RemoteAddr().String()
	}
	return &c.Player {
		Conn: conn,
		Ip: ip,
		Out: make(chan string, OutQueuesize),
		Done: make(chan struct{}),
		Invites: make(map[string]bool),
		Quests: make(map[string]string),
		HP: 100,
		MaxHP: 100,
		Atk: 10,
		Def: 10,
	}
}


func (s *Server) handlePlayer(conn net.Conn) {
	c := NewPlayer(conn)
	start := time.Now()

	logger.Info("Player Connected", "ip", c.Ip)
	go c.WriteLoop()
	defer s.cleanup(c, start)

	c.Reply("OK hello proto=1")

	scanner := bufio.NewScanner(conn)
	scanner.Buffer(make([]byte, 0, maxBytes), maxBytes)

	for scanner.Scan() {
		s.dispatch(c, scanner.Text())
		if c.Quit {
			return
		}
	}
	if err := scanner.Err(); err != nil {
		if err == bufio.ErrTooLong {
			logger.Warn("Line too long", "ip", c.Ip, "player", c.Name)
			c.ReplyErr(400, "LINE_TOO_LONG")
		} else {
			logger.Info("read ended", "ip", c.Ip, "player", c.Name, "reason", err.Error())
		}
	}
}

func (s *Server) cleanup(p *c.Player, start time.Time) {
	name := p.Name
	if name != "" {
		s.mu.Lock()
		if s.World.Players[strings.ToLower(name)] == p {
			delete(s.World.Players, strings.ToLower(name))
		}
		s.mu.Unlock()
	}
	room, group := p.Room, p.Group
	s.toRoom(room, fmt.Sprintf("EVT ROOM PRESENCE LEAVE %s", name))
	if group != "" {
		s.toGroup(group, fmt.Sprintf("EVT GROUP PRESENCE LEAVE %s", name))
	}
	s.toAll(fmt.Sprintf("EVT STATS players=%d", s.PlayerCount()))
	p.Close()
	logger.Info("Player disconnected", "ip", p.Ip, "player", p.Name, "durations_ms", time.Since(start).Milliseconds())
}


func (s *Server) register_bis(p *c.Player, str string) bool {
	key := strings.ToLower(str)
	s.mu.Lock()
	if _, taken := s.World.Players[key]; taken {
		s.mu.Unlock()
		return false
	}
	s.World.Players[key] = p
	s.mu.Unlock()
	p.SetID(str, startRoom)
	return true
}

func (s *Server) PlayerCount() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.World.Players)
}

func (s *Server) snapshot() []*c.Player {
	s.mu.RLock()
	defer s.mu.RUnlock()
	list := make([]*c.Player, 0, len(s.World.Players))
	for _, c := range s.World.Players {
		list = append(list, c)
	}
	return list
}

func (s *Server) broadcast(str string, no func(*c.Player) bool) {
	for _, c := range s.snapshot() {
		if no(c) {
			c.Event(str)
		}
	}
}

func (s *Server) toAll(str string) {
	s.broadcast(str, func(c *c.Player) bool { return true})
}

func (s *Server) toRoom(room, str string) {
	s.broadcast(str, func(c *c.Player) bool { return c.Room == room})
}

func (s *Server) toGroup(group, str string) {
	s.broadcast(str, func(c *c.Player) bool { return c.Group == group})
}

func (s *Server) NewG_ID() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.nextGroup++
	return fmt.Sprintf("g%d", s.nextGroup)
}

func (s *Server) findPlayer(name string) *c.Player {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.World.Players[strings.ToLower(name)]
}

func (s *Server) MovePlayer(p *c.Player, newRoom string) {
	old := p.Room
	name := p.Name
	p.SetRoom(newRoom)
	s.toRoom(old, fmt.Sprintf("EVT ROOM PRESENCE LEAVE %s", name))
	s.toRoom(newRoom, fmt.Sprintf("EVT ROOM PRESENCE ENTER %s", name))
}
