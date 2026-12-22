//go:build integration

package database_test

import (
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/platform/database"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	goosedb "github.com/pressly/goose/v3/database"
)

func mustTestDatabaseConfig(t *testing.T) database.Config {
	t.Helper()

	testURL := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	if testURL == "" {
		t.Fatal("TEST_DATABASE_URL must be set to run PostgreSQL integration tests (never uses DATABASE_URL)")
	}

	testPoolCfg, err := pgxpool.ParseConfig(testURL)
	if err != nil {
		t.Fatal("TEST_DATABASE_URL is not a valid PostgreSQL connection string")
	}

	dbName := strings.ToLower(strings.TrimSpace(testPoolCfg.ConnConfig.Database))
	if dbName == "" || !strings.Contains(dbName, "test") {
		t.Fatalf("refusing to run integration tests against non-test database %q; database name must contain 'test'", dbName)
	}

	if devURL := strings.TrimSpace(os.Getenv("DATABASE_URL")); devURL != "" {
		if devPoolCfg, err := pgxpool.ParseConfig(devURL); err == nil {
			sameTarget := devPoolCfg.ConnConfig.Host == testPoolCfg.ConnConfig.Host &&
				devPoolCfg.ConnConfig.Port == testPoolCfg.ConnConfig.Port &&
				devPoolCfg.ConnConfig.Database == testPoolCfg.ConnConfig.Database
			if sameTarget {
				t.Fatal("refusing to run integration tests: TEST_DATABASE_URL points to the same target as DATABASE_URL")
			}
		}
	}

	return database.Config{
		URL:               testURL,
		MaxConns:          8,
		MinConns:          2,
		MaxConnLifetime:   30 * time.Minute,
		MaxConnIdleTime:   10 * time.Minute,
		HealthCheckPeriod: 30 * time.Second,
	}
}

func mustTestMigrationConfig(t *testing.T) database.Config {
	t.Helper()

	migURL := strings.TrimSpace(os.Getenv("TEST_MIGRATION_DATABASE_URL"))
	if migURL == "" {
		t.Fatal("TEST_MIGRATION_DATABASE_URL must be set to run migration integration tests (separate owner role from TEST_DATABASE_URL)")
	}

	migPoolCfg, err := pgxpool.ParseConfig(migURL)
	if err != nil {
		t.Fatal("TEST_MIGRATION_DATABASE_URL is not a valid PostgreSQL connection string")
	}

	dbName := strings.ToLower(strings.TrimSpace(migPoolCfg.ConnConfig.Database))
	if dbName == "" || !strings.Contains(dbName, "test") {
		t.Fatalf("refusing to run migration tests against non-test database %q; database name must contain 'test'", dbName)
	}

	if devURL := strings.TrimSpace(os.Getenv("DATABASE_URL")); devURL != "" {
		if devPoolCfg, err := pgxpool.ParseConfig(devURL); err == nil {
			sameTarget := devPoolCfg.ConnConfig.Host == migPoolCfg.ConnConfig.Host &&
				devPoolCfg.ConnConfig.Port == migPoolCfg.ConnConfig.Port &&
				devPoolCfg.ConnConfig.Database == migPoolCfg.ConnConfig.Database
			if sameTarget {
				t.Fatal("refusing to run migration tests: TEST_MIGRATION_DATABASE_URL points to the same target as DATABASE_URL")
			}
		}
	}

	return database.Config{
		URL:               migURL,
		MaxConns:          4,
		MinConns:          1,
		MaxConnLifetime:   30 * time.Minute,
		MaxConnIdleTime:   10 * time.Minute,
		HealthCheckPeriod: 30 * time.Second,
	}
}

func openIntegrationDB(t *testing.T) *database.DB {
	t.Helper()

	cfg := mustTestDatabaseConfig(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	db, err := database.New(ctx, cfg)
	if err != nil {
		t.Fatalf("database.New() failed: %v", err)
	}
	t.Cleanup(db.Close)
	return db
}

func TestIntegrationConnectionPingAndPoolConfig(t *testing.T) {
	db := openIntegrationDB(t)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := db.Ping(ctx); err != nil {
		t.Fatalf("db.Ping() failed: %v", err)
	}

	poolCfg := db.Pool().Config()
	if poolCfg.MaxConns != 8 {
		t.Errorf("MaxConns = %d, want 8", poolCfg.MaxConns)
	}
	if poolCfg.MinConns != 2 {
		t.Errorf("MinConns = %d, want 2", poolCfg.MinConns)
	}
	if poolCfg.MaxConnLifetime != 30*time.Minute {
		t.Errorf("MaxConnLifetime = %v, want 30m", poolCfg.MaxConnLifetime)
	}
	if poolCfg.MaxConnIdleTime != 10*time.Minute {
		t.Errorf("MaxConnIdleTime = %v, want 10m", poolCfg.MaxConnIdleTime)
	}
	if poolCfg.HealthCheckPeriod != 30*time.Second {
		t.Errorf("HealthCheckPeriod = %v, want 30s", poolCfg.HealthCheckPeriod)
	}

	var version string
	if err := db.Pool().QueryRow(ctx, "SHOW server_version").Scan(&version); err != nil {
		t.Fatalf("SHOW server_version failed: %v", err)
	}
	if !strings.HasPrefix(version, "18.") && version != "18" {
		t.Errorf("PostgreSQL server_version = %q, expected PostgreSQL 18.x", version)
	}
}

func TestIntegrationPoolClose(t *testing.T) {
	cfg := mustTestDatabaseConfig(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	db, err := database.New(ctx, cfg)
	if err != nil {
		t.Fatalf("database.New() failed: %v", err)
	}

	if err := db.Ping(ctx); err != nil {
		db.Close()
		t.Fatalf("initial Ping() failed: %v", err)
	}

	db.Close()

	if err := db.Ping(ctx); err == nil {
		t.Fatal("expected Ping() to fail after db.Close()")
	}
}

func TestIntegrationParameterizedQuery(t *testing.T) {
	db := openIntegrationDB(t)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var sum int
	var label string
	err := db.Pool().QueryRow(ctx, "SELECT $1::int + $2::int, $3::text", 17, 25, "arbah").Scan(&sum, &label)
	if err != nil {
		t.Fatalf("parameterized query failed: %v", err)
	}
	if sum != 42 || label != "arbah" {
		t.Errorf("got (%d, %q), want (42, %q)", sum, label, "arbah")
	}
}

func TestIntegrationTransactionsCommitAndRollback(t *testing.T) {
	migCfg := mustTestMigrationConfig(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	ownerDB, err := database.New(ctx, migCfg)
	if err != nil {
		t.Fatalf("database.New(owner) failed: %v", err)
	}
	t.Cleanup(ownerDB.Close)

	db := openIntegrationDB(t)

	tableName := fmt.Sprintf("it_tx_items_%d", time.Now().UnixNano())
	t.Cleanup(func() {
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanCancel()
		_, _ = ownerDB.Pool().Exec(cleanCtx, "DROP TABLE IF EXISTS "+tableName)
	})

	if _, err := ownerDB.Pool().Exec(ctx, "CREATE TABLE "+tableName+" (id INT PRIMARY KEY, name TEXT NOT NULL)"); err != nil {
		t.Fatalf("create isolated test table failed: %v", err)
	}
	if _, err := ownerDB.Pool().Exec(ctx, "GRANT SELECT, INSERT, UPDATE, DELETE ON "+tableName+" TO arbah_app"); err != nil {
		t.Fatalf("grant runtime privileges on isolated test table failed: %v", err)
	}

	// Commit test.
	txCommit, err := db.Pool().Begin(ctx)
	if err != nil {
		t.Fatalf("Begin() for commit failed: %v", err)
	}
	if _, err := txCommit.Exec(ctx, "INSERT INTO "+tableName+" (id, name) VALUES ($1, $2)", 1, "committed"); err != nil {
		_ = txCommit.Rollback(ctx)
		t.Fatalf("insert in commit tx failed: %v", err)
	}
	if err := txCommit.Commit(ctx); err != nil {
		t.Fatalf("Commit() failed: %v", err)
	}

	var gotName string
	if err := db.Pool().QueryRow(ctx, "SELECT name FROM "+tableName+" WHERE id = $1", 1).Scan(&gotName); err != nil {
		t.Fatalf("query committed row failed: %v", err)
	}
	if gotName != "committed" {
		t.Errorf("committed row name = %q, want %q", gotName, "committed")
	}

	// Rollback test.
	txRollback, err := db.Pool().Begin(ctx)
	if err != nil {
		t.Fatalf("Begin() for rollback failed: %v", err)
	}
	if _, err := txRollback.Exec(ctx, "INSERT INTO "+tableName+" (id, name) VALUES ($1, $2)", 2, "rolled-back"); err != nil {
		_ = txRollback.Rollback(ctx)
		t.Fatalf("insert in rollback tx failed: %v", err)
	}
	if err := txRollback.Rollback(ctx); err != nil {
		t.Fatalf("Rollback() failed: %v", err)
	}

	var count int
	if err := db.Pool().QueryRow(ctx, "SELECT COUNT(*) FROM "+tableName+" WHERE id = $1", 2).Scan(&count); err != nil {
		t.Fatalf("count rolled-back row failed: %v", err)
	}
	if count != 0 {
		t.Errorf("rolled-back row count = %d, want 0", count)
	}
}

func TestIntegrationPostgreSQLUnavailable(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen() failed: %v", err)
	}
	closedAddr := ln.Addr().String()
	_ = ln.Close()

	cfg := mustTestDatabaseConfig(t)
	cfg.URL = "postgres://arbah_test:secret-pass@" + closedAddr + "/arbah_test?sslmode=disable"

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	db, err := database.New(ctx, cfg)
	if err == nil {
		db.Close()
		t.Fatal("expected database.New() to fail when PostgreSQL is unavailable")
	}
	if strings.Contains(err.Error(), "secret-pass") {
		t.Fatalf("error leaked password: %q", err.Error())
	}
}

func TestIntegrationGooseTemporaryMigrations(t *testing.T) {
	cfg := mustTestMigrationConfig(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	db, err := database.New(ctx, cfg)
	if err != nil {
		t.Fatalf("database.New(migration) failed: %v", err)
	}
	t.Cleanup(db.Close)

	suffix := time.Now().UnixNano()
	tableName := fmt.Sprintf("it_goose_probe_%d", suffix)
	versionTable := fmt.Sprintf("goose_db_version_it_%d", suffix)

	tmpDir := t.TempDir()
	migrationFile := filepath.Join(tmpDir, "00001_create_probe.sql")
	migrationSQL := fmt.Sprintf(`-- +goose Up
-- +goose StatementBegin
CREATE TABLE %s (
    id INT PRIMARY KEY,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS %s;
-- +goose StatementEnd
`, tableName, tableName)

	if err := os.WriteFile(migrationFile, []byte(migrationSQL), 0o600); err != nil {
		t.Fatalf("write temp migration file failed: %v", err)
	}

	sqlDB := stdlib.OpenDBFromPool(db.Pool())
	t.Cleanup(func() {
		_ = sqlDB.Close()
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanCancel()
		_, _ = db.Pool().Exec(cleanCtx, "DROP TABLE IF EXISTS "+tableName)
		_, _ = db.Pool().Exec(cleanCtx, "DROP TABLE IF EXISTS "+versionTable)
	})

	store, err := goosedb.NewStore(goose.DialectPostgres, versionTable)
	if err != nil {
		t.Fatalf("goosedb.NewStore() failed: %v", err)
	}

	provider, err := goose.NewProvider("", sqlDB, os.DirFS(tmpDir), goose.WithStore(store))
	if err != nil {
		t.Fatalf("goose.NewProvider() failed: %v", err)
	}

	statusesBefore, err := provider.Status(ctx)
	if err != nil {
		t.Fatalf("provider.Status() before up failed: %v", err)
	}
	if len(statusesBefore) != 1 || statusesBefore[0].State != goose.StatePending {
		t.Fatalf("unexpected status before up: %+v", statusesBefore)
	}

	upResults, err := provider.Up(ctx)
	if err != nil {
		t.Fatalf("provider.Up() failed: %v", err)
	}
	if len(upResults) != 1 {
		t.Fatalf("Up() applied %d migrations, want 1", len(upResults))
	}

	var regclass *string
	if err := db.Pool().QueryRow(ctx, "SELECT to_regclass($1)", tableName).Scan(&regclass); err != nil {
		t.Fatalf("check migrated table existence failed: %v", err)
	}
	if regclass == nil {
		t.Fatalf("expected table %q to exist after Up()", tableName)
	}

	statusesAfterUp, err := provider.Status(ctx)
	if err != nil {
		t.Fatalf("provider.Status() after up failed: %v", err)
	}
	if len(statusesAfterUp) != 1 || statusesAfterUp[0].State != goose.StateApplied {
		t.Fatalf("unexpected status after up: %+v", statusesAfterUp)
	}

	downResult, err := provider.Down(ctx)
	if err != nil {
		t.Fatalf("provider.Down() failed: %v", err)
	}
	if downResult == nil || downResult.Direction != "down" {
		t.Fatalf("unexpected Down() result: %+v", downResult)
	}

	regclass = nil
	if err := db.Pool().QueryRow(ctx, "SELECT to_regclass($1)", tableName).Scan(&regclass); err != nil {
		t.Fatalf("check rolled-back table existence failed: %v", err)
	}
	if regclass != nil {
		t.Fatalf("expected table %q to be dropped after Down()", tableName)
	}
}
