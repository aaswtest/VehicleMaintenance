// Package worker runs the background job pool.
//
// River schedules token and attachment cleanup using PostgreSQL.
package worker

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivermigrate"

	"github.com/alanmorrison/garage-logbook/apps/api/internal/attachments"
	"github.com/alanmorrison/garage-logbook/apps/api/internal/db"
)

// CleanupExpiredTokensArgs prunes refresh tokens that expired long enough ago to
// be useless for replay detection.
type CleanupExpiredTokensArgs struct{}

func (CleanupExpiredTokensArgs) Kind() string { return "cleanup_expired_tokens" }

type cleanupExpiredTokensWorker struct {
	river.WorkerDefaults[CleanupExpiredTokensArgs]
	store *db.Store
}

func (w *cleanupExpiredTokensWorker) Work(ctx context.Context, _ *river.Job[CleanupExpiredTokensArgs]) error {
	if err := w.store.DeleteExpiredRefreshTokens(ctx); err != nil {
		return fmt.Errorf("delete expired refresh tokens: %w", err)
	}
	slog.InfoContext(ctx, "pruned expired refresh tokens")
	return nil
}

type CleanupUploadsArgs struct{}

func (CleanupUploadsArgs) Kind() string { return "cleanup_uploads" }

type cleanupUploadsWorker struct {
	river.WorkerDefaults[CleanupUploadsArgs]
	service *attachments.Service
}

func (w *cleanupUploadsWorker) Work(ctx context.Context, _ *river.Job[CleanupUploadsArgs]) error {
	return w.service.CleanupUploads(ctx)
}

// Pool owns the River client.
type Pool struct {
	client *river.Client[pgx.Tx]
}

// Migrate brings River's own tables up to date. Kept separate from the
// application migrations because River owns that schema, not us.
func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	migrator, err := rivermigrate.New(riverpgxv5.New(pool), nil)
	if err != nil {
		return fmt.Errorf("create river migrator: %w", err)
	}
	if _, err := migrator.Migrate(ctx, rivermigrate.DirectionUp, nil); err != nil {
		return fmt.Errorf("run river migrations: %w", err)
	}
	return nil
}

// New builds the job pool. maxWorkers of zero picks a small default suited to
// the single modest instance the plan budgets for (§12).
func New(store *db.Store, objects *attachments.ObjectStore, maxWorkers int) (*Pool, error) {
	if maxWorkers <= 0 {
		maxWorkers = 5
	}

	workers := river.NewWorkers()
	river.AddWorker(workers, &cleanupUploadsWorker{service: attachments.NewService(store, objects)})
	river.AddWorker(workers, &cleanupExpiredTokensWorker{store: store})

	client, err := river.NewClient(riverpgxv5.New(store.Pool), &river.Config{
		Queues: map[string]river.QueueConfig{
			river.QueueDefault: {MaxWorkers: maxWorkers},
		},
		Workers: workers,
		PeriodicJobs: []*river.PeriodicJob{
			river.NewPeriodicJob(river.PeriodicInterval(15*time.Minute), func() (river.JobArgs, *river.InsertOpts) { return CleanupUploadsArgs{}, nil }, &river.PeriodicJobOpts{RunOnStart: true}),
			river.NewPeriodicJob(
				river.PeriodicInterval(24*time.Hour),
				func() (river.JobArgs, *river.InsertOpts) {
					return CleanupExpiredTokensArgs{}, nil
				},
				&river.PeriodicJobOpts{RunOnStart: true},
			),
		},
	})
	if err != nil {
		return nil, fmt.Errorf("create river client: %w", err)
	}
	return &Pool{client: client}, nil
}

func (p *Pool) Start(ctx context.Context) error {
	if err := p.client.Start(ctx); err != nil {
		return fmt.Errorf("start river client: %w", err)
	}
	slog.Info("worker pool started")
	return nil
}

func (p *Pool) Stop(ctx context.Context) error {
	if err := p.client.Stop(ctx); err != nil {
		return fmt.Errorf("stop river client: %w", err)
	}
	return nil
}
