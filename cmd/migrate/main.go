package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net/url"
	"os"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"supportplatform/migrations"
)

func main() {
	dsn := os.Getenv("MIGRATION_DATABASE_URL")
	if dsn == "" {
		log.Fatal("MIGRATION_DATABASE_URL required")
	}
	if env := os.Getenv("APP_ENV"); env == "preproduction" || env == "production" {
		u, err := url.Parse(dsn)
		if err != nil || u.Query().Get("sslmode") != "verify-full" {
			log.Fatal("production-like migrations require verify-full")
		}
	}
	ctx := context.Background()
	c, e := pgx.Connect(ctx, dsn)
	if e != nil {
		log.Fatal("migration connection failed")
	}
	defer c.Close(ctx)
	if _, e = c.Exec(ctx, "SELECT pg_advisory_lock(72180693)"); e != nil {
		log.Fatal("migration lock failed")
	}
	var applied bool
	if e = c.QueryRow(ctx, "SELECT to_regclass('support.schema_version') IS NOT NULL").Scan(&applied); e != nil {
		log.Fatal("cannot read schema version")
	}
	current := 0
	if applied {
		if e = c.QueryRow(ctx, "SELECT max(version) FROM support.schema_version").Scan(&current); e != nil {
			log.Fatal("schema version unreadable")
		}
	}
	files, e := fs.Glob(migrations.Files, "*.sql")
	if e != nil || len(files) != migrations.CurrentVersion || current > len(files) {
		log.Fatal("unsupported schema version")
	}
	for index, name := range files {
		var version int
		if _, e = fmt.Sscanf(name, "%03d_", &version); e != nil || version != index+1 {
			log.Fatal("invalid migration order")
		}
		if version <= current {
			continue
		}
		sql, e := migrations.Files.ReadFile(name)
		if e != nil {
			log.Fatal("migration unavailable")
		}
		if _, e = c.Exec(ctx, string(sql)); e != nil {
			var fault *pgconn.PgError
			if errors.As(e, &fault) {
				log.Fatalf("migration %d failed with SQLSTATE %s", version, fault.Code)
			}
			log.Fatalf("migration %d failed", version)
		}
	}
}
