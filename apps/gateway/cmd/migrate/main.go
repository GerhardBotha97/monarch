package main

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

func main() {
	if err := run(); err != nil {
		log.Fatalf("migration failed: %v", err)
	}
}

func run() error {
	if len(os.Args) < 2 {
		return errors.New("usage: migrate [up|down|status|version]")
	}
	command := os.Args[1]

	dsn := os.Getenv("MONARCH_DATABASE_URL")
	if dsn == "" {
		return errors.New("MONARCH_DATABASE_URL is required")
	}
	dir := os.Getenv("MIGRATIONS_DIR")
	if dir == "" {
		dir = "../../database/migrations"
	}

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer func() { _ = db.Close() }()
	if err := db.Ping(); err != nil {
		return fmt.Errorf("ping database: %w", err)
	}

	if err := goose.SetDialect("postgres"); err != nil {
		return err
	}
	log.SetFlags(0)
	goose.SetLogger(gooseLogger{})

	switch strings.ToLower(command) {
	case "up":
		if err := goose.Up(db, dir); err != nil {
			return err
		}
		return configureRuntimeRole(db)
	case "down":
		return goose.Down(db, dir)
	case "status":
		return goose.Status(db, dir)
	case "version":
		version, err := goose.GetDBVersion(db)
		if err != nil {
			return err
		}
		log.Printf("database version: %d", version)
		return nil
	default:
		return fmt.Errorf("unknown command %q (expected up, down, status or version)", command)
	}
}

// configureRuntimeRole gives the non-owner RLS role a login when a password is
// supplied, so the gateway can connect directly instead of using SET ROLE.
func configureRuntimeRole(db *sql.DB) error {
	password := os.Getenv("MONARCH_RUNTIME_PASSWORD")
	if password == "" {
		return nil
	}
	// PostgreSQL does not accept bind parameters in ALTER ROLE, so quote the
	// password as a SQL string literal.
	literal := "'" + strings.ReplaceAll(password, "'", "''") + "'"
	if _, err := db.Exec(`ALTER ROLE monarch_runtime WITH LOGIN PASSWORD ` + literal); err != nil {
		return fmt.Errorf("configure runtime role: %w", err)
	}
	return nil
}

type gooseLogger struct{}

func (gooseLogger) Fatalf(format string, args ...any) {
	log.Fatalf(format, args...)
}

func (gooseLogger) Printf(format string, args ...any) {
	log.Printf(format, args...)
}
