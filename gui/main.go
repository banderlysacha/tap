package main

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
)

type Bridge struct {
	conn   net.Conn
	reader *bufio.Reader
	line   chan string
	mutexB  sync.Mutex
	onClose func()
}

type Server struct {
	b  *Bridge
	adresse string
	mutexS sync.Mutex
}

func (s *Server) cmd(w http.ResponseWriter, r *http.Request) {
	s.mutexS.Lock()
	b := s.b
	s.mutexS.Unlock()
	if b == nil {
		http.Error(w, "401", http.StatusUnauthorized)
		return
	}
	b.cmd(w, r)
}

func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	s.mutexS.Lock()
	b := s.b
	s.mutexS.Unlock()
	if b == nil {
		http.Error(w, "401", http.StatusUnauthorized)
		return
	}
	b.events(w, r)
}

func (x *Bridge) events(w http.ResponseWriter, r *http.Request) {
	f, err := w.(http.Flusher)
	if err == false {
		http.Error(w, "serveur probleme", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	f.Flush()
	for {
		select{
		case msg, err := <-x.line:
			if err == false {
				return
			}
			fmt.Fprintf(w, "data: %s\n\n", msg)
			f.Flush()
		case <-r.Context().Done():
			return
		}
	}
}

func (x *Bridge) cmd(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST uniquement", http.StatusMethodNotAllowed)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1024)
	line, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	new_line := string(line)
	new_line = strings.TrimSpace(new_line)
	if new_line == "" || strings.ContainsAny(new_line, "\r\n") {
		http.Error(w, "400", http.StatusBadRequest)
		return
	}
	log.Printf("commande reçue : %s", line)
	x.mutexB.Lock()
	_, err = fmt.Fprintln(x.conn, new_line)
	x.mutexB.Unlock()
	if  err != nil {
		http.Error(w, "502", http.StatusBadGateway)
		return
	}
	fmt.Fprintln(w, "ok")
}

func (x *Bridge) readloop(reader *bufio.Reader, line chan string) {
	defer close(line)
	defer func() {
	if x.onClose != nil {
	x.onClose()
	}
	}()
	for {
		text, err:= reader.ReadString('\n')
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return
		}
		text = strings.TrimRight(text, "\r\n")
		line <- text
	}
}

func (s *Server) connect(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "405", http.StatusMethodNotAllowed)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 64)
	line, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	nom := string(line)
	nom = strings.TrimSpace(nom)
	if nom == "" || len(nom) > 32{
		http.Error(w, "400", http.StatusBadRequest)
		return
	}
	for _, c := range nom {
		if unicode.IsSpace(c) || unicode.IsControl(c) {
			http.Error(w, "400", http.StatusBadRequest)
			return
		}
	}
	s.mutexS.Lock()
	defer s.mutexS.Unlock()
	if s.b != nil {
		http.Error(w, "déjà connecté", http.StatusConflict)
		return
	}
	var b *Bridge
	b, err = newBridge(s.adresse, nom, func() {
		s.mutexS.Lock()
		if s.b == b {
			s.b = nil
		}
		s.mutexS.Unlock()
	})
	if err != nil {
		if strings.Contains(err.Error(), "NAME_IN_USE") {
			http.Error(w, err.Error(), http.StatusConflict)
		} else {
			http.Error(w, err.Error(), http.StatusBadGateway)
		}
		return
	}
	s.b = b
	fmt.Fprintln(w, "ok")
}

func (s *Server) disconnect(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "405", http.StatusMethodNotAllowed)
		return
	}
	s.mutexS.Lock()
	defer s.mutexS.Unlock()
	if s.b == nil {
		http.Error(w, "401", http.StatusUnauthorized)
		return
	}
	b := s.b
	s.b = nil
	b.conn.Close()
	fmt.Fprintln(w, "ok")
}

func readServ(reader *bufio.Reader) (string, error) {
	reply, err := reader.ReadString('\n')
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return "", err
	}
	reply = strings.TrimRight(reply, "\r\n")
	return reply, err
}

func newBridge(adresse, nom string, onClose func()) (*Bridge, error) {
	client, err := net.DialTimeout("tcp", adresse, 5*time.Second)
	if err != nil {
		return nil, err
	}
	client.SetReadDeadline(time.Now().Add(5 * time.Second))
	reader := bufio.NewReader(client)
	reply, err := readServ(reader)
	if err != nil {
		client.Close()
		return nil, err
	}
	if strings.HasPrefix(reply, "OK hello") {
		fmt.Fprintln(client, "CONNECT", nom)
	} else {
		client.Close()
		return nil, fmt.Errorf("%s", reply)
	}
	client.SetReadDeadline(time.Now().Add(5 * time.Second))
	reply, err = readServ(reader)
	if err != nil {
		client.Close()
		return nil, err
	}
	if reply != "OK connected" {
		client.Close()
		return nil, fmt.Errorf("%s", reply)
	}
	client.SetReadDeadline(time.Time{})
	loop := make(chan string)
	b := Bridge{
		conn:   client,
		reader: reader,
		line: loop,
		onClose: onClose,
	}
	go b.readloop(b.reader, b.line)
	return &b, nil
}


func main() {
	port := flag.Int("port", 8080, "server port")
	tapHost := flag.String("tapHost", "localhost", "host name")
	tapPort := flag.Int("tapPort", 4242, "server port")
	flag.Parse()
	serveur := net.JoinHostPort(*tapHost, strconv.Itoa(*tapPort))
	s := Server{
		adresse: serveur,
	}
	p := fmt.Sprintf(":%d", *port)
	http.Handle("/", http.FileServer(http.Dir("web")))
	log.Printf("listening on %s", p)
	//go b.readtake()
	http.HandleFunc("/connect", s.connect)
	http.HandleFunc("/disconnect", s.disconnect)
	http.HandleFunc("/cmd", s.cmd)
	http.HandleFunc("/events", s.events)
	err := http.ListenAndServe(p, nil)
	if err != nil {
		log.Fatal(err)
	}
}
