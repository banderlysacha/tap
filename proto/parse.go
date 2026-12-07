package proto

import (
	"errors"
	"strings"
)

type CommandLine struct {
	Typ  string
	Text string
}

func Parse(line string) (CommandLine, error) {
	newline := strings.TrimRight(line, "\r\n")
	if strings.TrimSpace(newline) == "" {
		return CommandLine{}, errors.New("empty line")
	}
	splitString := strings.SplitN(newline, " ", 2)
	switch splitString[0] {
	case "OK", "ERR", "EVT":
		if len(splitString) == 1 {
			cl := CommandLine{Typ: splitString[0], Text: ""}
			return cl, nil
		}
		cl := CommandLine{Typ: splitString[0], Text: splitString[1]}
		return cl, nil
	default:
		return CommandLine{Typ: splitString[0]}, errors.New("unknown line type")
	}
}
