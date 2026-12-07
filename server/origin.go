package main

import (
	"net"
	"os"
	"os/signal"
	"fmt"
	"log/slog"
)



func main() {
	if len(os.Args) != 2 {
		fmt.Println("go run * <port>")
		os.Exit(1)
	}

	port := fmt.Sprintf(":%s", os.Args[1])

	listener, err := net.Listen("tcp", port)
	if err != nil {
		logger.Error("Error port", "err", err.Error())
		os.Exit(1)
	}
	logger.Info("server started", "port", port)

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt)
	go func() {
		<-sig
		logger.Info("Control C(^C)")
		_ = listener.Close()
	}()

	server, err := NewServer();
	if err != nil {
		logger.Info("server stopped", "reason", err.Error())
	}

	err = server.Serve(listener)
	logger.Info("server stopped", "reason", err.Error())
}

var logLevel = new(slog.LevelVar)

var logger = slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: logLevel,}))
