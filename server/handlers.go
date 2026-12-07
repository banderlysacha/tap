package main

import (
	"fmt"
	c "main/common"
	d "main/gameplay"
	"strings"
	// "encoding/json"
	"unicode"
)



func (s *Server) registrerCoreHandlers() {
	s.Register("CONNECT", false, handleConnect)
	s.Register("QUIT", false, handleQuit)
	s.Register("CHAT", true, handleChat)
	s.Register("WHO", true, handleWho)
	s.Register("GROUP", true, handleGroup)
	s.Register("TAKE", true, game((*d.World).Take))
	s.Register("DROP", true, game((*d.World).Drop))
	s.Register("INVENTORY", true, game((*d.World).Inventory))
	s.Register("STATUS", true, game((*d.World).Status))
	s.Register("TALK", true, game((*d.World).Talk))
	s.Register("LOOK", true, game((*d.World).Look))

	s.Register("MOVE", true,  game((*d.World).Move))
	s.Register("QUEST", true, game((*d.World).Quest))
	s.Register("QUESTS", true, game((*d.World).Quests))
	s.Register("COMPLETE", true, game((*d.World).Complete))
	s.Register("ATTACK", true, game((*d.World).Attack))
	s.Register("FLEE", true, game((*d.World).Flee))
}

func validName(name string) bool {
	i := 0
	for _, r := range name {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' {
			return false
		}
		i++
	}
	return i >= 1 && i <= 16
}

func handleConnect(s *Server, p *c.Player, str string) {
	if p.Name != "" {
		p.ReplyErr(203, "ALREADY_CONNECTED")
		return
	}
	if !validName(str) {
		p.ReplyErr(202, "CONNECT <login>")
		return
	}
	if !s.register_bis(p, str) {
		p.ReplyErr(201, "NAME_IS_USE")
		return
	}
	logger.Info("player logged in", "player", str, "ip", p.Ip)
	p.Reply("OK connected")

	for _, other := range s.snapshot() {
		if other != p && other.Room == p.Room {
			other.Event(fmt.Sprintf("EVT ROOM PRESENCE ENTER %s", str))
		}
	}
	s.toAll(fmt.Sprintf("EVT STATS players=%d", s.PlayerCount()))
}

func handleQuit(s *Server, p *c.Player, str string) {
	p.Reply("OK bye")
	p.Quit = true
}

func handleChat(s *Server, p *c.Player, str string) {
	cmd, i, _ := strings.Cut(str, " ")
	i = strings.TrimSpace(i)
	if i == "" {
		p.ReplyErr(400, "BAD_ARGUMENTS")
		return
	}
	name := p.Name

	switch strings.ToUpper(cmd) {
	case "GLOBAL":
		p.Reply("OK")
		s.toAll(fmt.Sprintf("EVT GLOBAL CHAT %s %s", name, i))
	case "ROOM":
		p.Reply("OK")
		s.toRoom(p.Room, fmt.Sprintf("EVT ROOM CHAT %s %s", name, i))
	case "GROUP":
		g := p.Group
		if g == "" {
			p.ReplyErr(401, "NOT_IN_GROUP")
			return
		}
		p.Reply("OK")
		s.toGroup(g, fmt.Sprintf("EVT GROUP CHAT %s %s", name, i))
	default:
		p.ReplyErr(400, "BAD_ARGUMENTS")
	}
}

func handleWho(s *Server, p *c.Player, str string) {
	i := fmt.Sprintf("OK players=%d", s.PlayerCount())
	p.Reply(i)
}

func handleGroup(s *Server, p *c.Player, str string) {
	src, param, _ := strings.Cut(str, " ")
	param = strings.TrimSpace(param)
	name := p.Name

	switch strings.ToUpper(src) {
	case "CREATE":
		if p.Group != "" {
			p.ReplyErr(402, "ALREADY_IN_GROUP")
			return
		}
		id := s.NewG_ID()
		p.SetGroup(id)
		p.Reply("OK group=" + id)
	case "INVITE":
		g := p.Group
		if g == "" {
			p.ReplyErr(401, "NOT_IN_GROUP")
			return
		}
		t := s.findPlayer(param)
		if t == nil {
			p.ReplyErr(401, "PLAYER_NO_FOUND")
			return
		}
		t.AddInvite(g)
		t.Event(fmt.Sprintf("EVT GROUP INVITE %s %s", g, name))
		p.Reply("OK")
	case "JOIN":
		if p.Group != "" {
			p.ReplyErr(402, "ALREADY_IN_GROUP")
			return
		}
		if param == "" || !p.TakeInvite(param) {
			p.ReplyErr(404, "GROUP_NOT_FOUND")
			return
		}
		p.SetGroup(param)
		p.Reply("OK GROUP=" + param)
		s.toGroup(param, fmt.Sprintf("EVT GROUP JOIN %s", name))
	case "LEAVE":
		g := p.Group
		if g == "" {
			p.ReplyErr(401, "NOT_IN_GROUP")
			return
		}
		s.toGroup(g, fmt.Sprintf("EVT GROUP LEAVE %s", name))
		p.SetGroup("")
		p.Reply("OK")

	default:
		p.ReplyErr(400, "BAD_ARGUMENTS")
	}
}

