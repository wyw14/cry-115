package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"runwayguard/internal/app"
)

func main() {
	address := flag.String("addr", envOr("RUNWAYGUARD_ADDR", "127.0.0.1:21215"), "listen address")
	dataRoot := flag.String("data", envOr("RUNWAYGUARD_DATA", "data"), "data directory")
	webRoot := flag.String("web", envOr("RUNWAYGUARD_WEB", "web"), "web directory")
	flag.Parse()

	application, err := app.New(app.Config{DataRoot: *dataRoot, WebRoot: *webRoot})
	if err != nil {
		log.Fatal(err)
	}
	listener, err := net.Listen("tcp", *address)
	if err != nil {
		log.Fatal(err)
	}
	server := &http.Server{
		Handler:           application.Handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	log.Printf("RunwayGuard listening on http://%s", listener.Addr())
	errorChannel := make(chan error, 1)
	go func() {
		errorChannel <- server.Serve(listener)
	}()
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	select {
	case signalValue := <-stop:
		log.Printf("received %s", signalValue)
	case serveErr := <-errorChannel:
		if !errors.Is(serveErr, http.ErrServerClosed) {
			log.Fatal(serveErr)
		}
		return
	}
	contextValue, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(contextValue); err != nil {
		log.Printf("shutdown error: %v", err)
	}
}

func envOr(name, fallback string) string {
	value := os.Getenv(name)
	if value == "" {
		return fallback
	}
	return value
}
