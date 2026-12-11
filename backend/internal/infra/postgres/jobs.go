package postgres

import (
	"context"
	"fmt"
	"time"
)

// BeginJobRun claims an idempotency key for a job. A key that already
// succeeded is left alone and reports false, so re-running a completed unit of
// work is a no-op. A key that is running or failed is taken over, with the
// attempt counter incremented.
func (s *Store) BeginJobRun(ctx context.Context, name, runKey string, at time.Time) (bool, error) {
	var started bool
	err := s.q.QueryRow(ctx, `
		INSERT INTO job_runs (name, run_key, status, attempts, started_at)
		VALUES ($1, $2, 'running', 1, $3)
		ON CONFLICT (name, run_key) DO UPDATE
		   SET status = 'running',
		       attempts = job_runs.attempts + 1,
		       started_at = EXCLUDED.started_at,
		       finished_at = NULL,
		       last_error = NULL
		 WHERE job_runs.status <> 'succeeded'
		RETURNING true`, name, runKey, at).Scan(&started)
	if err != nil {
		if isNoRows(err) {
			return false, nil
		}
		return false, fmt.Errorf("begin job run: %w", err)
	}
	return started, nil
}

func (s *Store) FinishJobRun(ctx context.Context, name, runKey, status string, at time.Time, lastError string) error {
	_, err := s.q.Exec(ctx, `
		UPDATE job_runs
		   SET status = $3, finished_at = $4, last_error = $5
		 WHERE name = $1 AND run_key = $2`,
		name, runKey, status, at, nullString(lastError))
	if err != nil {
		return fmt.Errorf("finish job run: %w", err)
	}
	return nil
}

func (s *Store) RecordJobAttempt(ctx context.Context, name, runKey string, attempts int, lastError string) error {
	_, err := s.q.Exec(ctx, `
		UPDATE job_runs SET attempts = $3, last_error = $4
		 WHERE name = $1 AND run_key = $2`, name, runKey, attempts, nullString(lastError))
	if err != nil {
		return fmt.Errorf("record job attempt: %w", err)
	}
	return nil
}
