package main

import (
	"strings"
	"unicode"
	"unicode/utf8"
	c "main/common"
)



func (s *Server) Register(name string, needLog bool, h HandlerFunc) {
	s.handlers[strings.ToUpper(name)] = Command{Handler: h, NeedLog: needLog}
}

func parseline(line string) (cmd, args string, b bool) {
	line = strings.TrimSpace(line)
	if line == "" || !utf8.ValidString(line) {
		return "", "", false
	}

	for _, r := range line {
		if unicode.IsControl(r) {
			return "", "", false
		}
	}
	name, i, _ := strings.Cut(line, " ")
	for _, r := range name {
		if !isASCIILetter(r) {
			return "", "", false
		}
	}
	return strings.ToUpper(name), strings.TrimSpace(i), true
}

func (s *Server) dispatch(p *c.Player, line string) {
	if !p.Allow() {
		logger.Warn("command error", "player", p.Name, "ip", p.Ip)
		p.ReplyErr(902, "RATE_LIMITED")
		return
	}
	cmd, a, b := parseline(line)
	logger.Info("command", "player", p.Name, "ip", p.Ip, "cmd", cmd, "args", a, "valid", b)
	if !b {
		p.ReplyErr(400, "MALFORMED")
		return
	}
	entry, found := s.handlers[cmd]
	if !found {
		p.ReplyErr(400, "UNKNOWN_CMD")
		return
	}
	if entry.NeedLog && p.Name == "" {
		p.ReplyErr(403, "NOT_CONNECTED")
		return
	}
	entry.Handler(s, p, a)
}

func isASCIILetter(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
}