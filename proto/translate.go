package proto

import (
	"errors"
	"strings"
)

func Translate(input string) (string, error) {
	newline := strings.TrimRight(input, "\r\n")
	if strings.TrimSpace(newline) == "" {
		return "", errors.New("empty line")
	}
	splitInput := strings.SplitN(newline, " ", 2)
	splitInput[0] = strings.ToUpper(splitInput[0])
	if len(splitInput) == 1 {
		switch splitInput[0] {
		case "LOOK", "INVENTORY", "WHO", "QUIT", "STATUS", "QUESTS", "FLEE":
			return splitInput[0], nil
		case "MOVE", "TAKE", "DROP", "TALK", "GROUP", "QUEST", "COMPLETE", "ATTACK":
			return "", errors.New("missing argument")
		default:
			return "", errors.New("unknown action type")
		}
	}
	switch splitInput[0] {
	case "MOVE", "TAKE", "DROP", "TALK", "GROUP", "QUEST", "COMPLETE", "ATTACK":
		if strings.TrimSpace(splitInput[1]) == "" {
			return "", errors.New("missing argument")
		}
		return splitInput[0] + " " + splitInput[1], nil
	case "LOOK", "INVENTORY", "WHO", "QUIT", "STATUS", "QUESTS", "FLEE":
		if strings.TrimSpace(splitInput[1]) == "" {
			return splitInput[0], nil
		}
		return "", errors.New("unexpected argument")
	default:
		return "", errors.New("unknown action type")
	}
}
