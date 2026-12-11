// Package pgtest creates throwaway PostgreSQL databases for integration tests.
// Each test gets its own database, so tests can run in parallel without
// sharing rows and without a truncate step.
package pgtest

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/AlyEl-Halawany/tenure/backend/internal/infra/postgres"
)

// EnvDatabaseURL names the environment variable holding a DSN for a server the
// tests may create databases on. It must point at a role that can CREATE
// DATABASE.
const EnvDatabaseURL = "TENURE_TEST_DATABASE_URL"

// Setup returns a migrated database that is dropped when the test finishes.
// It skips the test when the environment variable is not set, so `go test
// ./...` works without a database, and CI sets it to run everything.
func Setup(t *testing.T) *postgres.DB {
	t.Helper()

	adminDSN := os.Getenv(EnvDatabaseURL)
	if adminDSN == "" {
		t.Skipf("%s is not set; skipping integration test", EnvDatabaseURL)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	admin, err := pgx.Connect(ctx, adminDSN)
	if err != nil {
		t.Fatalf("connect to admin database: %v", err)
	}
	defer admin.Close(ctx)

	name := "tenure_test_" + randomSuffix(t)
	// The identifier is generated here from hex characters only; it cannot
	// carry SQL from outside.
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatalf("create test database: %v", err)
	}

	dsn, err := withDatabase(adminDSN, name)
	if err != nil {
		t.Fatalf("build test dsn: %v", err)
	}

	db, err := postgres.Open(ctx, dsn)
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	if err := db.Migrate(ctx); err != nil {
		db.Close()
		t.Fatalf("migrate test database: %v", err)
	}

	t.Cleanup(func() {
		db.Close()
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		conn, err := pgx.Connect(cleanupCtx, adminDSN)
		if err != nil {
			return
		}
		defer conn.Close(cleanupCtx)
		_, _ = conn.Exec(cleanupCtx, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)")
	})

	return db
}

func withDatabase(dsn, name string) (string, error) {
	parsed, err := url.Parse(dsn)
	if err != nil {
		return "", err
	}
	if parsed.Scheme == "" {
		// key=value DSN: append dbname.
		if strings.Contains(dsn, "dbname=") {
			return "", fmt.Errorf("cannot rewrite key=value DSN; use a URL DSN")
		}
		return dsn + " dbname=" + name, nil
	}
	parsed.Path = "/" + name
	return parsed.String(), nil
}

func randomSuffix(t *testing.T) string {
	t.Helper()
	buf := make([]byte, 6)
	if _, err := rand.Read(buf); err != nil {
		t.Fatalf("random suffix: %v", err)
	}
	return hex.EncodeToString(buf)
}
