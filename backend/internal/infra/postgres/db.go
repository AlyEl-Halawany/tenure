// Package postgres holds the PostgreSQL implementations of the application's
// repository interfaces. Every query is written by hand against pgx; there is
// no ORM and no query builder in the request path.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AlyEl-Halawany/tenure/backend/internal/app"
)

// Querier is the subset of pgx shared by a pool and a transaction, which lets
// the same repository code run inside and outside a transaction.
type Querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// DB owns the connection pool and opens transactions.
type DB struct {
	pool *pgxpool.Pool
}

// Open connects to PostgreSQL. The caller owns the returned DB and must Close
// it during shutdown.
func Open(ctx context.Context, dsn string) (*DB, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse database dsn: %w", err)
	}
	// A small pool is deliberate: the API is I/O bound on the database and the
	// exclusion constraint serialises conflicting writes anyway. The worker
	// uses its own pool.
	cfg.MaxConns = 10
	cfg.MinConns = 1
	cfg.MaxConnLifetime = time.Hour
	cfg.MaxConnIdleTime = 15 * time.Minute
	cfg.HealthCheckPeriod = 30 * time.Second

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("connect to database: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return &DB{pool: pool}, nil
}

func (db *DB) Close() { db.pool.Close() }

// Pool exposes the underlying pool for the migration runner and tests.
func (db *DB) Pool() *pgxpool.Pool { return db.pool }

// Store returns repositories bound to the pool. Reads use this directly;
// writes go through InTx.
func (db *DB) Store() app.Store { return &Store{q: db.pool} }

// InTx runs fn inside a transaction, handing it repositories bound to that
// transaction. The transaction commits when fn returns nil and rolls back on
// any error, including a panic.
func (db *DB) InTx(ctx context.Context, fn func(context.Context, app.Store) error) (err error) {
	tx, err := db.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer func() {
		if p := recover(); p != nil {
			_ = tx.Rollback(ctx)
			panic(p)
		}
		if err != nil {
			_ = tx.Rollback(ctx)
		}
	}()

	if err = fn(ctx, &Store{q: tx, tx: tx}); err != nil {
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}
	return nil
}

// Store implements app.Store over a Querier, which is either the pool or a
// transaction. tx is set only when the store is bound to a transaction; it is
// what allows a refused statement to be isolated in a savepoint instead of
// aborting the whole transaction.
type Store struct {
	q  Querier
	tx pgx.Tx
}

// pgErrorCode returns the SQLSTATE of a PostgreSQL error, or "" for any other
// error.
func pgErrorCode(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code
	}
	return ""
}

// constraintName returns the violated constraint name for a PostgreSQL error.
func constraintName(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.ConstraintName
	}
	return ""
}

// SQLSTATE codes used to translate database refusals into domain errors.
const (
	codeUniqueViolation     = "23505"
	codeExclusionViolation  = "23P01"
	codeCheckViolation      = "23514"
	codeForeignKeyViolation = "23503"
)

func isNoRows(err error) bool { return errors.Is(err, pgx.ErrNoRows) }
