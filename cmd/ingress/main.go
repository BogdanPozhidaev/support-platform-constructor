package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"syscall"
	"time"

	"supportplatform/internal/ingress"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	trusted, err := ingress.ParseTrusted(os.Getenv("INGRESS_TRUSTED_PROXIES"))
	if err != nil {
		return err
	}
	addr, cert, key := os.Getenv("INGRESS_LISTEN_ADDR"), os.Getenv("INGRESS_CERT_FILE"), os.Getenv("INGRESS_KEY_FILE")
	if addr == "" || cert == "" || key == "" {
		return errors.New("ingress listen address, certificate and key are required")
	}
	root, err := os.OpenRoot(os.Getenv("INGRESS_WEB_ROOT"))
	if err != nil {
		return errors.New("web root unavailable")
	}
	defer root.Close()
	if _, err = root.Stat("index.html"); err != nil {
		return errors.New("web admin build unavailable")
	}
	upstream, _ := url.Parse("http://127.0.0.1:8080")
	server := &http.Server{
		Addr: addr, Handler: ingress.New(upstream, root.FS(), trusted),
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 50 * time.Second,
		IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16 << 10,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	done := make(chan error, 1)
	go func() { done <- server.ListenAndServeTLS(cert, key) }()
	select {
	case err = <-done:
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		return server.Shutdown(shutdown)
	}
}
