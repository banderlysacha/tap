package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"main/proto"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

func main() {
	host := flag.String("host", "localhost", "host name")
	port := flag.Int("port", 4242, "server port")
	name := flag.String("name", "", "player name")
	flag.Parse()
	if *name == "" {
		fmt.Fprintln(os.Stderr, "-name is required")
		os.Exit(1)
	}
	var once sync.Once
	ready := make(chan struct{})
	serveur := net.JoinHostPort(*host, strconv.Itoa(*port))
	client, err := net.Dial("tcp", serveur)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer func() { _ = client.Close() }()
	reader := bufio.NewReader(client)
	scan := bufio.NewScanner(os.Stdin)
	quitting := make(chan struct{})
	go func() {
		for {
			reply, err2 := reader.ReadString('\n')
			if err2 != nil {
				select {
				case <-quitting:
					return
				default:
					if errors.Is(err2, io.EOF) {
						fmt.Fprintln(os.Stderr, "server closed the connection")
						os.Exit(1)
					}
					if errors.Is(err2, net.ErrClosed) {
						return
					}
					fmt.Fprintln(os.Stderr, err2)
					os.Exit(1)
				}

			}
			reply = strings.TrimRight(reply, "\r\n")
			proto.PrintEvent(reply)
			if strings.HasPrefix(reply, "OK hello") {
				once.Do(func() {
					_, _ = fmt.Fprintln(client, "CONNECT", *name)
					close(ready)
				})
			}
		}
	}()
	select {
	case <-ready:

	case <-time.After(5 * time.Second):
		fmt.Fprintln(os.Stderr, "server did not send hello within 5s")
		os.Exit(1)
	}
	proto.PrintPrompt()
	for scan.Scan() {
		text := scan.Text()
		line, err4 := proto.Translate(text)
		if err4 != nil {
			proto.PrintError(err4)
			continue
		}
		if line == "QUIT" {
			_, _ = fmt.Fprintln(os.Stdout, "you close the connection")
			close(quitting)
			_, _ = fmt.Fprintln(client, "QUIT")
			return
		}
		_, _ = fmt.Fprintln(client, line)
		proto.PrintPrompt()
	}
	err3 := scan.Err()
	if err3 != nil {
		fmt.Fprintln(os.Stderr, err3)
		os.Exit(1)
	}
}
