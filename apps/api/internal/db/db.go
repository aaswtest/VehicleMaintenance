// Package db owns the connection pool, the embedded migrations, and the small
// transaction helper every module uses.
package db

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/alanmorrison/garage-logbook/apps/api/internal/config"
	"github.com/alanmorrison/garage-logbook/apps/api/internal/db/sqlcgen"
)

// Store bundles the pool with the generated query set. Modules take a *Store and
// call the embedded Queries directly for single statements, or InTx when several
// writes must land together.
type Store struct {
	*sqlcgen.Queries
	Pool *pgxpool.Pool
}

func Open(ctx context.Context, cfg config.Database) (*Store, error) {
	poolCfg, err := pgxpool.ParseConfig(cfg.URL)
	if err != nil {
		return nil, fmt.Errorf("parse database url: %w", err)
	}
	poolCfg.MaxConns = cfg.MaxConns
	poolCfg.MinConns = cfg.MinConns
	poolCfg.MaxConnIdleTime = cfg.MaxConnIdle

	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return nil, fmt.Errorf("create pool: %w", err)
	}

	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}

	return &Store{Queries: sqlcgen.New(pool), Pool: pool}, nil
}

func (s *Store) Close() { s.Pool.Close() }

// InTx runs fn inside a transaction, rolling back on error or panic.
func (s *Store) InTx(ctx context.Context, fn func(q *sqlcgen.Queries) error) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer func() {
		// Rollback on the happy path is a no-op after Commit; on a panic it is
		// what stops a half-applied write from being held open.
		_ = tx.Rollback(ctx)
	}()

	if err := fn(s.Queries.WithTx(tx)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// IsNotFound reports whether err is pgx's "no rows" sentinel. Several queries
// return no row when the account does not own the target, so callers translate
// this to 404 rather than 500.
func IsNotFound(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

// IsUniqueViolation reports whether err is a unique-constraint failure,
// optionally narrowed to one named constraint.
func IsUniqueViolation(err error, constraint string) bool {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23505" {
		return false
	}
	return constraint == "" || pgErr.ConstraintName == constraint
}

// IsCheckViolation reports whether err failed a CHECK constraint, which means
// the service layer let through something the schema rejects.
func IsCheckViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23514"
}
