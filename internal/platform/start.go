package platform

import (
	"context"
	"encoding/base64"
	"errors"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"supportplatform/internal/adapters"
	"supportplatform/internal/application"
	"supportplatform/internal/transport"
)

func Main(mode string) {
	if e := run(mode); e != nil {
		log.Fatal(e)
	}
}
func run(mode string) error {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	env := os.Getenv
	local := env("APP_ENV") == "local"
	if !local && env("APP_ENV") != "production" && env("APP_ENV") != "preproduction" {
		return errors.New("APP_ENV must be local, preproduction or production")
	}
	closeTracing, err := tracing(ctx, mode, env("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT"), local)
	if err != nil {
		return err
	}
	defer closeTracing()
	dsn := env("DATABASE_URL")
	key, e := base64.StdEncoding.DecodeString(env("DATA_KEY"))
	if dsn == "" || mode != "scanner" && (e != nil || len(key) != 32) {
		return errors.New("database required, API and worker require 32-byte DATA_KEY")
	}
	if mode == "scanner" {
		key = nil
	}
	cfg, e := pgxpool.ParseConfig(dsn)
	if e != nil {
		return errors.New("invalid database configuration")
	}
	if !local {
		u, e := url.Parse(dsn)
		if e != nil || u.Query().Get("sslmode") != "verify-full" {
			return errors.New("production database requires verify-full")
		}
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = "support,pg_catalog"
	db, e := pgxpool.NewWithConfig(ctx, cfg)
	if e != nil {
		return errors.New("database pool failed")
	}
	defer db.Close()
	if e = application.MustRuntime(ctx, db, mode); e != nil {
		return e
	}
	svc := &application.Service{DB: db, Key: key}
	if mode != "scanner" {
		if !local && !httpsOrigin(env("PUBLIC_URL")) {
			return errors.New("production-like API and worker require an HTTPS PUBLIC_URL origin")
		}
		svc.Telegram = adapters.Telegram{PublicURL: env("PUBLIC_URL"), Client: &http.Client{Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
		svc.Events = adapters.NewWebhooks(env("WEBHOOK_DESTINATIONS"))
	}
	if !local && env("S3_ENDPOINT") == "" {
		return errors.New("production-like processes require private object storage")
	}
	if env("S3_ENDPOINT") != "" {
		if env("S3_BUCKET") == "" || env("S3_ACCESS_KEY") == "" || env("S3_SECRET_KEY") == "" {
			return errors.New("incomplete private storage configuration")
		}
		svc.Blobs, e = adapters.NewObjects(env("S3_ENDPOINT"), env("S3_BUCKET"), env("S3_ACCESS_KEY"), env("S3_SECRET_KEY"), !local || env("S3_TLS") == "true")
		if e != nil {
			return errors.New("invalid storage configuration")
		}
	}
	if mode == "api" {
		if env("SMTP_ADDR") == "" || env("SMTP_FROM") == "" {
			return errors.New("SMTP configuration required")
		}
		if !local && (env("SMTP_USER") == "" || env("SMTP_PASSWORD") == "") {
			return errors.New("production-like SMTP requires credentials")
		}
		svc.Mail = adapters.SMTP{Addr: env("SMTP_ADDR"), From: env("SMTP_FROM"), User: env("SMTP_USER"), Password: env("SMTP_PASSWORD"), Local: local}
		addr := env("LISTEN_ADDR")
		if addr == "" {
			addr = "127.0.0.1:8080"
		}
		if !local {
			host, _, _ := net.SplitHostPort(addr)
			if ip := net.ParseIP(host); ip == nil || !ip.IsLoopback() {
				return errors.New("bind production API to loopback behind HTTPS ingress")
			}
			if env("TRUST_LOOPBACK_CLIENT_IP") != "true" {
				return errors.New("production ingress must overwrite X-Real-IP and enable TRUST_LOOPBACK_CLIENT_IP")
			}
		}
		handler := transport.API{
			App: svc, Origin: env("WEB_ORIGIN"), TrustLoopbackClientIP: env("TRUST_LOOPBACK_CLIENT_IP") == "true",
		}.Handler()
		srv := &http.Server{Addr: addr, Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 25 * time.Second, WriteTimeout: 40 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16384}
		done := make(chan error, 1)
		cleanupCtx, stopCleanup := context.WithCancel(ctx)
		defer stopCleanup()
		go func() {
			tick := time.NewTicker(10 * time.Minute)
			defer tick.Stop()
			for {
				cleanup, stop := context.WithTimeout(cleanupCtx, 10*time.Second)
				if err := svc.Janitor(cleanup); err != nil && cleanupCtx.Err() == nil {
					log.Print("credential cleanup deferred")
				}
				stop()
				select {
				case <-cleanupCtx.Done():
					return
				case <-tick.C:
				}
			}
		}()
		go func() { done <- srv.ListenAndServe() }()
		select {
		case e := <-done:
			return e
		case <-ctx.Done():
			stop, end := context.WithTimeout(context.Background(), 20*time.Second)
			defer end()
			return srv.Shutdown(stop)
		}
	}
	if mode == "scanner" && (env("CLAMD_ADDR") == "" || svc.Blobs == nil) {
		return errors.New("scanner requires clamd and object storage")
	}
	rows, e := db.Query(ctx, "SELECT project_id FROM dispatch_projects LIMIT 0")
	if e != nil {
		return errors.New("background process cannot read the dispatch registry")
	}
	rows.Close()
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for ctx.Err() == nil {
		rows, e := db.Query(ctx, "SELECT project_id FROM dispatch_projects ORDER BY project_id")
		if e != nil {
			return errors.New("dispatcher query failed")
		}
		var projects []string
		for rows.Next() {
			var p string
			if e = rows.Scan(&p); e != nil {
				rows.Close()
				return errors.New("invalid dispatch record")
			}
			projects = append(projects, p)
		}
		rows.Close()
		if rows.Err() != nil {
			return errors.New("dispatcher read failed")
		}
		for _, p := range projects {
			if ctx.Err() != nil {
				break
			}
			// Give an acquired delivery time to commit its outcome during shutdown.
			op, stop := context.WithTimeout(context.WithoutCancel(ctx), 35*time.Second)
			if mode == "worker" {
				e = svc.Work(op, p)
				if e == nil {
					e = svc.Maintenance(op, p)
				}
			} else {
				e = svc.Scan(op, p, adapters.Clamd{Addr: env("CLAMD_ADDR")})
			}
			stop()
			if e != nil && ctx.Err() == nil {
				log.Print("project job deferred")
			}
		}
		select {
		case <-ctx.Done():
		case <-tick.C:
		}
	}
	return nil
}

func httpsOrigin(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && u.Path == "" && u.RawQuery == "" && u.Fragment == "" && !u.ForceQuery
}
