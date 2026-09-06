package db

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"log/slog"

	// Registers the "pgx" database/sql driver that goose runs through.
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

// Migrate applies migrations in the given direction: up, down, status or reset.
//
// goose runs as a library against an embedded filesystem rather than as a CLI,
// so `garage migrate up` is the only thing an operator needs — there is no
// separate tool to install and no chance of the binary and its migration set
// drifting apart.
func Migrate(ctx context.Context, databaseURL, direction string) error {
	goose.SetBaseFS(migrationsFS)
	goose.SetLogger(gooseLogger{})
	if err := goose.SetDialect("postgres"); err != nil {
		return fmt.Errorf("set goose dialect: %w", err)
	}

	sqlDB, err := sql.Open("pgx", databaseURL)
	if err != nil {
		return fmt.Errorf("open database for migration: %w", err)
	}
	defer func() { _ = sqlDB.Close() }()

	if err := sqlDB.PingContext(ctx); err != nil {
		return fmt.Errorf("connect for migration: %w", err)
	}

	switch direction {
	case "up":
		return goose.UpContext(ctx, sqlDB, "migrations")
	case "down":
		return goose.DownContext(ctx, sqlDB, "migrations")
	case "status":
		return goose.StatusContext(ctx, sqlDB, "migrations")
	case "reset":
		return goose.ResetContext(ctx, sqlDB, "migrations")
	default:
		return fmt.Errorf("unknown migration direction %q (want up, down, status or reset)", direction)
	}
}

type gooseLogger struct{}

func (gooseLogger) Printf(format string, v ...any) { slog.Info(fmt.Sprintf(format, v...)) }
func (gooseLogger) Fatalf(format string, v ...any) { slog.Error(fmt.Sprintf(format, v...)) }
