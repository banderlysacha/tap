package proto

import (
	"fmt"
	"os"
	"sync"
)

var useColor = true
var mu sync.Mutex

const prompt = "> "
const red = "\033[31m"
const green = "\033[32m"
const yellow = "\033[33m"

func PrintError(err error) {
	colorReset := "\033[0m"
	color := red
	if !useColor {
		color = ""
		colorReset = ""
	}
	mu.Lock()
	defer mu.Unlock()
	_, _ = fmt.Fprintf(os.Stdout, "%s%s%s%s\n", "\033[2K\r", color, err, colorReset)
	_, _ = fmt.Fprint(os.Stdout, prompt)
}

func PrintEvent(msg string) {
	cl, err := Parse(msg)
	if err != nil {
		PrintError(err)
		return
	}
	color := ""
	colorReset := "\033[0m"
	switch cl.Typ {
	case "ERR":
		color = red
	case "EVT":
		color = yellow
	case "OK":
		color = green
	}
	if !useColor {
		color = ""
		colorReset = ""
	}
	mu.Lock()
	defer mu.Unlock()
	_, _ = fmt.Fprintf(os.Stdout, "%s%s%s%s\n", "\033[2K\r", color, msg, colorReset)
	_, _ = fmt.Fprint(os.Stdout, prompt)
}

func PrintPrompt() {
	mu.Lock()
	defer mu.Unlock()
	_, _ = fmt.Fprint(os.Stdout, prompt)
}
