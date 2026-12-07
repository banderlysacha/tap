package common

import (
	"bufio"
	"fmt"
	"time"
	"log/slog"
	"os"
)

var logLevel = new(slog.LevelVar)

var logger = slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: logLevel,}))


const (
	OutQueuesize = 64
	maxCmd = 20
	writeTimeOut = 5 * time.Second //writeloop
)


func (p *Player) SetID(login, room string) {
	p.Mu.Lock()
	p.Name, p.Room = login, room
	p.Mu.Unlock()
}

func (p *Player) SetRoom(room string) { p.Mu.Lock(); p.Room = room; p.Mu.Unlock() }
func (p *Player) SetGroup(group string) { p.Mu.Lock(); p.Group = group; p.Mu.Unlock() }
func (p *Player) AddInvite(g string) { p.Mu.Lock(); p.Invites[g] = true; p.Mu.Unlock() }

func (p *Player) Send(line string) {
	select {
	case <-p.Done:
			return
	default:
	}
	select{
	case p.Out <- line:
	default:
		logger.Warn("queue full", "ip", p.Ip, "player", p.Name)
		p.Close()
	}
}


func (p *Player) Reply(line string) {
	logger.Info("response", "player", p.Name, "ip", p.Ip, "line", line)
	if line == "OK hello proto=1" {
		p.Send(line)
	} else {
		p.Send(line)
	}
}

func (p *Player) ReplyErr(code int, str string) {
	line := fmt.Sprintf("ERR %d %s", code, str)
	logger.Warn("error response", "player", p.Name, "ip", p.Ip, "code", code, "line", line)
	p.Send(line)
}

func (p *Player) TakeInvite(str string) bool {
	p.Mu.Lock()
	defer p.Mu.Unlock()
	ok := p.Invites[str]
	delete(p.Invites, str)
	return ok
}


func (p *Player) Event(line string) {
	logger.Debug("event", "player", p.Name, "line", line)
	p.Send(line)
}

func (p *Player) Close() {
	p.Once.Do(func() { close(p.Done)})
}



func (p *Player) WriteLoop() {
	w := bufio.NewWriter(p.Conn)
	write := func(line string) bool {
		_ = p.Conn.SetWriteDeadline(time.Now().Add(writeTimeOut))
		if _, err := w.WriteString(line + "\n"); err != nil {
			return false
		}
		return w.Flush() == nil
	}
	defer func() { _ = p.Conn.Close() } () 

	for {
		select {
		case line := <-p.Out:
			if !write(line) { 
				p.Close()
				return
			}
		case <-p.Done:
			for {
				select {
				case line := <-p.Out:
					if !write(line) {
						return
					}
				default:
					return
				}
			}
		}
	}
}

func (p *Player) Allow() bool {
	now := time.Now()
	i := p.Recent[:0]
	for _, t := range p.Recent {
		if now.Sub(t) < time.Second {
			i = append(i, t)
		}
	}
	p.Recent = append(i, now)
	return len(p.Recent) <= maxCmd
}

