package main

import (
	"bytes"
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/config"
)

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

type fakeDBResource struct {
	mu     sync.Mutex
	closed bool
}

func (f *fakeDBResource) Ping(context.Context) error {
	return nil
}

func (f *fakeDBResource) Close() {
	f.mu.Lock()
	f.closed = true
	f.mu.Unlock()
}

func (f *fakeDBResource) isClosed() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.closed
}

func TestRunRejectsInvalidConfiguration(t *testing.T) {
	t.Setenv("APP_ENV", "invalid")
	t.Setenv("DATABASE_URL", "postgres://user:pass@127.0.0.1:5432/db?sslmode=disable")

	var out bytes.Buffer
	err := run(context.Background(), &out)
	if err == nil {
		t.Fatal("expected run() to fail on invalid APP_ENV")
	}
	if !strings.Contains(err.Error(), "APP_ENV") {
		t.Errorf("error %q should reference APP_ENV", err.Error())
	}
}

func TestRunFailsWhenDatabaseUnavailable(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen() failed: %v", err)
	}
	unusedAddr := ln.Addr().String()
	_ = ln.Close()

	t.Setenv("APP_ENV", "test")
	t.Setenv("HTTP_ADDR", "127.0.0.1:0")
	t.Setenv("DATABASE_URL", "postgres://arbah:secret@"+unusedAddr+"/arbah_test?sslmode=disable")

	var out bytes.Buffer
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	err = run(ctx, &out)
	if err == nil {
		t.Fatal("expected run() to fail when PostgreSQL is unavailable")
	}
	if strings.Contains(err.Error(), "secret") || strings.Contains(out.String(), "secret") {
		t.Fatal("startup failure leaked database password")
	}
}

func TestRunStartsAndClosesDatabaseOnShutdown(t *testing.T) {
	t.Setenv("APP_ENV", "test")
	t.Setenv("HTTP_ADDR", "127.0.0.1:0")
	t.Setenv("HTTP_SHUTDOWN_TIMEOUT", "1s")
	t.Setenv("LOG_LEVEL", "info")
	t.Setenv("DATABASE_URL", "postgres://arbah:secret@127.0.0.1:5432/arbah_test?sslmode=disable")

	fakeDB := &fakeDBResource{}
	ctx, cancel := context.WithCancel(context.Background())
	var out syncBuffer
	errCh := make(chan error, 1)
	go func() {
		errCh <- runWithDBOpener(ctx, &out, func(context.Context, config.DatabaseConfig) (dbResource, error) {
			return fakeDB, nil
		})
	}()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if strings.Contains(out.String(), "http server listening") {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !strings.Contains(out.String(), "http server listening") {
		cancel()
		t.Fatalf("expected startup log before timeout, got: %q", out.String())
	}

	cancel()

	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("runWithDBOpener() returned unexpected error on shutdown: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for runWithDBOpener() to exit")
	}

	if !fakeDB.isClosed() {
		t.Error("expected database pool Close() to be called during graceful shutdown")
	}
	if !strings.Contains(out.String(), "http server stopped") {
		t.Errorf("expected shutdown completion log, got: %q", out.String())
	}
}

func TestRunHealthcheck(t *testing.T) {
	t.Run("succeeds when readiness endpoint returns 200", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/health/ready" {
				http.NotFound(w, r)
				return
			}
			w.WriteHeader(http.StatusOK)
		}))
		defer srv.Close()

		u, _ := url.Parse(srv.URL)
		if err := runHealthcheck(context.Background(), ":"+u.Port()); err != nil {
			t.Fatalf("runHealthcheck() unexpected error: %v", err)
		}
	})

	t.Run("fails when readiness endpoint returns 503", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusServiceUnavailable)
		}))
		defer srv.Close()

		u, _ := url.Parse(srv.URL)
		if err := runHealthcheck(context.Background(), ":"+u.Port()); err == nil {
			t.Fatal("expected runHealthcheck() to fail on HTTP 503")
		}
	})
}
