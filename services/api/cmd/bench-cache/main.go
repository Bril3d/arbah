// Command bench-cache runs a repeatable HTTP latency comparison against a live Arbah API
// storefront endpoint to measure cold/warm response latency (mean, p50, p95, p99).
//
// Example:
//
//	go run ./cmd/bench-cache -url http://127.0.0.1:8080/api/v1/public/products -host shop.local -requests 200 -concurrency 10
package main

import (
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

func main() {
	targetURL := flag.String("url", "", "public storefront API URL to benchmark (required)")
	hostHeader := flag.String("host", "", "optional Host header for tenant resolution")
	totalReqs := flag.Int("requests", 200, "total number of HTTP requests to send")
	concurrency := flag.Int("concurrency", 10, "concurrent worker goroutines")
	warmup := flag.Int("warmup", 5, "warmup requests sent before timing")
	timeout := flag.Duration("timeout", 10*time.Second, "per-request timeout")
	flag.Parse()

	if *targetURL == "" || *totalReqs <= 0 || *concurrency <= 0 {
		fmt.Fprintln(os.Stderr, "usage: bench-cache -url <URL> [-host <DOMAIN>] [-requests 200] [-concurrency 10] [-warmup 5]")
		os.Exit(2)
	}

	client := &http.Client{
		Timeout: *timeout,
		Transport: &http.Transport{
			MaxIdleConns:        *concurrency * 2,
			MaxIdleConnsPerHost: *concurrency * 2,
		},
	}

	doOne := func() (time.Duration, int, error) {
		req, err := http.NewRequest(http.MethodGet, *targetURL, nil)
		if err != nil {
			return 0, 0, err
		}
		if *hostHeader != "" {
			req.Host = *hostHeader
		}
		start := time.Now()
		resp, err := client.Do(req)
		if err != nil {
			return 0, 0, err
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
		return time.Since(start), resp.StatusCode, nil
	}

	for i := 0; i < *warmup; i++ {
		_, _, _ = doOne()
	}

	durations := make([]time.Duration, 0, *totalReqs)
	var mu sync.Mutex
	var failures atomic.Int64
	var sent atomic.Int64
	var wg sync.WaitGroup

	wallStart := time.Now()
	for w := 0; w < *concurrency; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				idx := sent.Add(1)
				if idx > int64(*totalReqs) {
					return
				}
				d, status, err := doOne()
				if err != nil || status < 200 || status >= 400 {
					failures.Add(1)
					continue
				}
				mu.Lock()
				durations = append(durations, d)
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	wall := time.Since(wallStart)

	if len(durations) == 0 {
		fmt.Fprintf(os.Stderr, "no successful responses (%d failures)\n", failures.Load())
		os.Exit(1)
	}

	sort.Slice(durations, func(i, j int) bool { return durations[i] < durations[j] })
	var sum time.Duration
	for _, d := range durations {
		sum += d
	}
	mean := sum / time.Duration(len(durations))
	pct := func(p float64) time.Duration {
		idx := int(float64(len(durations)-1) * p)
		return durations[idx]
	}
	rps := float64(len(durations)) / wall.Seconds()

	fmt.Printf("target=%s host=%s\n", *targetURL, *hostHeader)
	fmt.Printf("completed=%d failed=%d wall=%s rps=%.1f\n", len(durations), failures.Load(), wall.Round(time.Millisecond), rps)
	fmt.Printf("latency mean=%s p50=%s p95=%s p99=%s min=%s max=%s\n",
		mean.Round(10*time.Microsecond),
		pct(0.50).Round(10*time.Microsecond),
		pct(0.95).Round(10*time.Microsecond),
		pct(0.99).Round(10*time.Microsecond),
		durations[0].Round(10*time.Microsecond),
		durations[len(durations)-1].Round(10*time.Microsecond),
	)
}
