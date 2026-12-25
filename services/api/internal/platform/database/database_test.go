package database_test

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/platform/database"
)

func validDBConfig(url string) database.Config {
	return database.Config{
		URL:               url,
		MaxConns:          10,
		MinConns:          2,
		MaxConnLifetime:   time.Hour,
		MaxConnIdleTime:   30 * time.Minute,
		HealthCheckPeriod: time.Minute,
	}
}

func TestBuildPoolConfigValid(t *testing.T) {
	cfg := validDBConfig("postgres://arbah_test:secret-pass@127.0.0.1:5433/arbah_test?sslmode=disable")
	poolCfg, err := database.BuildPoolConfig(cfg)
	if err != nil {
		t.Fatalf("BuildPoolConfig() unexpected error: %v", err)
	}

	if poolCfg.MaxConns != 10 {
		t.Errorf("MaxConns = %d, want 10", poolCfg.MaxConns)
	}
	if poolCfg.MinConns != 2 {
		t.Errorf("MinConns = %d, want 2", poolCfg.MinConns)
	}
	if poolCfg.MaxConnLifetime != time.Hour {
		t.Errorf("MaxConnLifetime = %v, want 1h", poolCfg.MaxConnLifetime)
	}
	if poolCfg.MaxConnIdleTime != 30*time.Minute {
		t.Errorf("MaxConnIdleTime = %v, want 30m", poolCfg.MaxConnIdleTime)
	}
	if poolCfg.HealthCheckPeriod != time.Minute {
		t.Errorf("HealthCheckPeriod = %v, want 1m", poolCfg.HealthCheckPeriod)
	}
}

func TestBuildPoolConfigValidationErrors(t *testing.T) {
	const secret = "super-secret-db-password"

	tests := []struct {
		name string
		cfg  database.Config
	}{
		{
			name: "empty URL",
			cfg:  validDBConfig("   "),
		},
		{
			name: "malformed URL",
			cfg:  validDBConfig("postgres://user:" + secret + "@[::1:5432/db"),
		},
		{
			name: "non-postgres scheme",
			cfg:  validDBConfig("mysql://user:" + secret + "@127.0.0.1:3306/db"),
		},
		{
			name: "zero MaxConns",
			cfg: func() database.Config {
				c := validDBConfig("postgres://user:" + secret + "@127.0.0.1:5432/db")
				c.MaxConns = 0
				return c
			}(),
		},
		{
			name: "negative MinConns",
			cfg: func() database.Config {
				c := validDBConfig("postgres://user:" + secret + "@127.0.0.1:5432/db")
				c.MinConns = -1
				return c
			}(),
		},
		{
			name: "MinConns exceeds MaxConns",
			cfg: func() database.Config {
				c := validDBConfig("postgres://user:" + secret + "@127.0.0.1:5432/db")
				c.MaxConns = 4
				c.MinConns = 5
				return c
			}(),
		},
		{
			name: "non-positive MaxConnLifetime",
			cfg: func() database.Config {
				c := validDBConfig("postgres://user:" + secret + "@127.0.0.1:5432/db")
				c.MaxConnLifetime = 0
				return c
			}(),
		},
		{
			name: "non-positive MaxConnIdleTime",
			cfg: func() database.Config {
				c := validDBConfig("postgres://user:" + secret + "@127.0.0.1:5432/db")
				c.MaxConnIdleTime = -time.Second
				return c
			}(),
		},
		{
			name: "non-positive HealthCheckPeriod",
			cfg: func() database.Config {
				c := validDBConfig("postgres://user:" + secret + "@127.0.0.1:5432/db")
				c.HealthCheckPeriod = 0
				return c
			}(),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := database.BuildPoolConfig(tc.cfg)
			if err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
			if strings.Contains(err.Error(), secret) {
				t.Fatalf("error leaked secret password: %q", err.Error())
			}
		})
	}
}

func TestNewFailsCleanlyWhenPostgreSQLUnavailable(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen() failed: %v", err)
	}
	unusedAddr := ln.Addr().String()
	_ = ln.Close()

	const secret = "unreachable-secret-pass"
	cfg := validDBConfig("postgres://arbah:" + secret + "@" + unusedAddr + "/arbah_test?sslmode=disable")

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	db, err := database.New(ctx, cfg)
	if err == nil {
		db.Close()
		t.Fatal("expected database.New() to fail when PostgreSQL port is unreachable")
	}
	if strings.Contains(err.Error(), secret) {
		t.Fatalf("error leaked database password: %q", err.Error())
	}
}

func TestNilDBSafety(t *testing.T) {
	var db *database.DB
	db.Close()

	if err := db.Ping(context.Background()); err == nil {
		t.Fatal("expected nil DB.Ping() to return an error")
	}
	if db.Pool() != nil {
		t.Fatal("expected nil DB.Pool() to return nil")
	}
}
