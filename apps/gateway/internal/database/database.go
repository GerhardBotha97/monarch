package database

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct {
	pool *pgxpool.Pool
}

// RuntimeRole is the non-owner role created by the RLS migration.
const RuntimeRole = "monarch_runtime"

type workspaceContextKey struct{}

// WithWorkspace marks the PostgreSQL session with the tenant used by row-level
// security policies. Every request or background job must carry it before the
// first database call.
func WithWorkspace(ctx context.Context, workspaceID string) context.Context {
	return context.WithValue(ctx, workspaceContextKey{}, workspaceID)
}

func WorkspaceFrom(ctx context.Context) string {
	value, _ := ctx.Value(workspaceContextKey{}).(string)
	return value
}

// Open opens a pool without assuming a runtime role. Migrations and tests use
// it; the gateway and worker use OpenRuntime.
func Open(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	return open(ctx, dsn, "")
}

// OpenRuntime opens a pool that assumes a non-owner role on every connection.
// RLS policies are enforced for that role and the workspace GUC is supplied
// from the context of each acquisition. Passing an empty role is useful when a
// dedicated runtime login already connects as the non-owner role.
func OpenRuntime(ctx context.Context, dsn, role string) (*pgxpool.Pool, error) {
	return open(ctx, dsn, role)
}

func open(ctx context.Context, dsn, role string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse database URL: %w", err)
	}
	cfg.MaxConns = 10
	cfg.MinConns = 1
	cfg.MaxConnLifetime = time.Hour
	cfg.MaxConnIdleTime = 30 * time.Minute
	cfg.HealthCheckPeriod = 30 * time.Second

	if role != "" {
		cfg.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
			if _, err := conn.Exec(ctx, "SET ROLE "+pgx.Identifier{role}.Sanitize()); err != nil {
				return fmt.Errorf("assume database runtime role %q: %w", role, err)
			}
			return nil
		}
	}
	// Fail closed: a connection without a workspace sees no tenant rows.
	cfg.BeforeAcquire = func(ctx context.Context, conn *pgx.Conn) bool {
		_, err := conn.Exec(ctx, "SELECT set_config('app.workspace_id', $1, false)", WorkspaceFrom(ctx))
		return err == nil
	}

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("create database pool: %w", err)
	}

	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return pool, nil
}

func New(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

func (s *Store) Ping(ctx context.Context) error {
	return s.pool.Ping(ctx)
}

func (s *Store) Close() {
	s.pool.Close()
}

// queryer allows the same helper to run against a pool or a transaction.
type queryer interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

var _ queryer = (*pgxpool.Pool)(nil)
var _ queryer = (pgx.Tx)(nil)
