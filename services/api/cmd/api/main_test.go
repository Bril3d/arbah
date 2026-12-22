package main

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"
)

func TestRunRejectsInvalidConfiguration(t *testing.T) {
	t.Setenv("APP_ENV", "invalid")

	var out bytes.Buffer
	err := run(context.Background(), &out)
	if err == nil {
		t.Fatal("expected run() to fail on invalid APP_ENV")
	}
	if !strings.Contains(err.Error(), "APP_ENV") {
		t.Errorf("error %q should reference APP_ENV", err.Error())
	}
}

func TestRunStartsAndShutsDownGracefully(t *testing.T) {
	t.Setenv("APP_ENV", "test")
	t.Setenv("HTTP_ADDR", "127.0.0.1:0")
	t.Setenv("HTTP_SHUTDOWN_TIMEOUT", "1s")
	t.Setenv("LOG_LEVEL", "info")

	ctx, cancel := context.WithCancel(context.Background())
	var out bytes.Buffer
	errCh := make(chan error, 1)
	go func() {
		errCh <- run(ctx, &out)
	}()

	// Wait briefly until startup log confirms listener bound, then cancel context.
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
			t.Fatalf("run() returned unexpected error on shutdown: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for run() to exit")
	}

	if !strings.Contains(out.String(), "http server stopped") {
		t.Errorf("expected shutdown completion log, got: %q", out.String())
	}
}
