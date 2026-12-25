// Package metrics provides a lightweight, zero-dependency Prometheus text-format registry
// for HTTP requests, latency histograms, error/security counters, and pgxpool statistics.
package metrics

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
)

var durationBuckets = []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1.0, 2.5, 5.0}

type httpCounterKey struct {
	method      string
	route       string
	statusClass string
}

type routeKey struct {
	method string
	route  string
}

type histogramData struct {
	counts []uint64
	sum    float64
	total  uint64
}

// PoolStatsProvider abstracts pgxpool.Pool.Stat for testability.
type PoolStatsProvider interface {
	Stat() *pgxpool.Stat
}

// Registry collects low-cardinality runtime metrics safely across goroutines.
type Registry struct {
	mu           sync.Mutex
	httpRequests map[httpCounterKey]uint64
	httpLatency  map[routeKey]*histogramData

	errors4xx        atomic.Uint64
	errors5xx        atomic.Uint64
	authFailures     atomic.Uint64
	rateLimitEvents  atomic.Uint64
	checkoutFailures atomic.Uint64
	dbErrors         atomic.Uint64

	poolMu sync.RWMutex
	pool   PoolStatsProvider
}

// New constructs an initialized Registry.
func New() *Registry {
	return &Registry{
		httpRequests: make(map[httpCounterKey]uint64),
		httpLatency:  make(map[routeKey]*histogramData),
	}
}

// SetPoolStatsProvider attaches a PostgreSQL connection pool for live scrape-time stats.
func (r *Registry) SetPoolStatsProvider(p PoolStatsProvider) {
	r.poolMu.Lock()
	r.pool = p
	r.poolMu.Unlock()
}

// RecordDBError increments the database dependency error counter.
func (r *Registry) RecordDBError() {
	r.dbErrors.Add(1)
}

// ObserveHTTP records one completed HTTP request with bounded route cardinality.
func (r *Registry) ObserveHTTP(method, route string, status int, dur time.Duration) {
	if r == nil {
		return
	}
	if route == "" {
		route = "unmatched"
	}
	statusClass := fmt.Sprintf("%dxx", status/100)
	if status < 100 || status >= 600 {
		statusClass = "other"
	}

	secs := dur.Seconds()
	if secs < 0 {
		secs = 0
	}

	r.mu.Lock()
	r.httpRequests[httpCounterKey{method: method, route: route, statusClass: statusClass}]++

	rk := routeKey{method: method, route: route}
	h, ok := r.httpLatency[rk]
	if !ok {
		h = &histogramData{counts: make([]uint64, len(durationBuckets))}
		r.httpLatency[rk] = h
	}
	for i, bound := range durationBuckets {
		if secs <= bound {
			h.counts[i]++
		}
	}
	h.sum += secs
	h.total++
	r.mu.Unlock()

	if status >= 400 && status < 500 {
		r.errors4xx.Add(1)
	} else if status >= 500 {
		r.errors5xx.Add(1)
	}

	if status == http.StatusUnauthorized {
		r.authFailures.Add(1)
	}
	if status == http.StatusTooManyRequests {
		r.rateLimitEvents.Add(1)
	}
	if method == http.MethodPost && route == "/api/v1/public/orders" && status >= 400 {
		r.checkoutFailures.Add(1)
	}
}

// Middleware records Gin request counts, latencies, and security/error counters.
func (r *Registry) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()

		route := c.FullPath()
		if route == "" {
			route = "unmatched"
		}
		r.ObserveHTTP(c.Request.Method, route, c.Writer.Status(), time.Since(start))
	}
}

// Handler serves Prometheus text exposition format 0.0.4.
func (r *Registry) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write([]byte(r.Render()))
	})
}

// Render encodes all collected metrics into Prometheus exposition text format.
func (r *Registry) Render() string {
	var b strings.Builder

	r.mu.Lock()
	reqKeys := make([]httpCounterKey, 0, len(r.httpRequests))
	for k := range r.httpRequests {
		reqKeys = append(reqKeys, k)
	}
	sort.Slice(reqKeys, func(i, j int) bool {
		if reqKeys[i].route != reqKeys[j].route {
			return reqKeys[i].route < reqKeys[j].route
		}
		if reqKeys[i].method != reqKeys[j].method {
			return reqKeys[i].method < reqKeys[j].method
		}
		return reqKeys[i].statusClass < reqKeys[j].statusClass
	})

	b.WriteString("# HELP arbah_http_requests_total Total HTTP requests processed by method, route template, and status class.\n")
	b.WriteString("# TYPE arbah_http_requests_total counter\n")
	for _, k := range reqKeys {
		fmt.Fprintf(&b, "arbah_http_requests_total{method=%q,route=%q,status_class=%q} %d\n",
			k.method, k.route, k.statusClass, r.httpRequests[k])
	}

	latKeys := make([]routeKey, 0, len(r.httpLatency))
	for k := range r.httpLatency {
		latKeys = append(latKeys, k)
	}
	sort.Slice(latKeys, func(i, j int) bool {
		if latKeys[i].route != latKeys[j].route {
			return latKeys[i].route < latKeys[j].route
		}
		return latKeys[i].method < latKeys[j].method
	})

	b.WriteString("# HELP arbah_http_request_duration_seconds HTTP request latency histogram.\n")
	b.WriteString("# TYPE arbah_http_request_duration_seconds histogram\n")
	for _, k := range latKeys {
		h := r.httpLatency[k]
		for i, bound := range durationBuckets {
			fmt.Fprintf(&b, "arbah_http_request_duration_seconds_bucket{method=%q,route=%q,le=\"%g\"} %d\n",
				k.method, k.route, bound, h.counts[i])
		}
		fmt.Fprintf(&b, "arbah_http_request_duration_seconds_bucket{method=%q,route=%q,le=\"+Inf\"} %d\n",
			k.method, k.route, h.total)
		fmt.Fprintf(&b, "arbah_http_request_duration_seconds_sum{method=%q,route=%q} %.6f\n",
			k.method, k.route, h.sum)
		fmt.Fprintf(&b, "arbah_http_request_duration_seconds_count{method=%q,route=%q} %d\n",
			k.method, k.route, h.total)
	}
	r.mu.Unlock()

	b.WriteString("# HELP arbah_http_errors_total Total HTTP error responses by class.\n")
	b.WriteString("# TYPE arbah_http_errors_total counter\n")
	fmt.Fprintf(&b, "arbah_http_errors_total{status_class=\"4xx\"} %d\n", r.errors4xx.Load())
	fmt.Fprintf(&b, "arbah_http_errors_total{status_class=\"5xx\"} %d\n", r.errors5xx.Load())

	b.WriteString("# HELP arbah_auth_failures_total Total HTTP 401 unauthorized responses.\n")
	b.WriteString("# TYPE arbah_auth_failures_total counter\n")
	fmt.Fprintf(&b, "arbah_auth_failures_total %d\n", r.authFailures.Load())

	b.WriteString("# HELP arbah_rate_limit_events_total Total HTTP 429 rate-limited responses.\n")
	b.WriteString("# TYPE arbah_rate_limit_events_total counter\n")
	fmt.Fprintf(&b, "arbah_rate_limit_events_total %d\n", r.rateLimitEvents.Load())

	b.WriteString("# HELP arbah_checkout_failures_total Total failed checkout order submissions.\n")
	b.WriteString("# TYPE arbah_checkout_failures_total counter\n")
	fmt.Fprintf(&b, "arbah_checkout_failures_total %d\n", r.checkoutFailures.Load())

	b.WriteString("# HELP arbah_db_errors_total Total PostgreSQL dependency errors observed.\n")
	b.WriteString("# TYPE arbah_db_errors_total counter\n")
	fmt.Fprintf(&b, "arbah_db_errors_total %d\n", r.dbErrors.Load())

	r.poolMu.RLock()
	pool := r.pool
	r.poolMu.RUnlock()
	if pool != nil {
		if st := pool.Stat(); st != nil {
			b.WriteString("# HELP arbah_db_pool_acquired_conns Currently acquired PostgreSQL pool connections.\n")
			b.WriteString("# TYPE arbah_db_pool_acquired_conns gauge\n")
			fmt.Fprintf(&b, "arbah_db_pool_acquired_conns %d\n", st.AcquiredConns())

			b.WriteString("# HELP arbah_db_pool_idle_conns Currently idle PostgreSQL pool connections.\n")
			b.WriteString("# TYPE arbah_db_pool_idle_conns gauge\n")
			fmt.Fprintf(&b, "arbah_db_pool_idle_conns %d\n", st.IdleConns())

			b.WriteString("# HELP arbah_db_pool_total_conns Total PostgreSQL pool connections.\n")
			b.WriteString("# TYPE arbah_db_pool_total_conns gauge\n")
			fmt.Fprintf(&b, "arbah_db_pool_total_conns %d\n", st.TotalConns())

			b.WriteString("# HELP arbah_db_pool_max_conns Configured max PostgreSQL pool connections.\n")
			b.WriteString("# TYPE arbah_db_pool_max_conns gauge\n")
			fmt.Fprintf(&b, "arbah_db_pool_max_conns %d\n", st.MaxConns())

			b.WriteString("# HELP arbah_db_pool_acquire_count_total Cumulative successful pool connection acquisitions.\n")
			b.WriteString("# TYPE arbah_db_pool_acquire_count_total counter\n")
			fmt.Fprintf(&b, "arbah_db_pool_acquire_count_total %d\n", st.AcquireCount())

			b.WriteString("# HELP arbah_db_pool_empty_acquire_count_total Cumulative acquisitions that waited for an empty pool.\n")
			b.WriteString("# TYPE arbah_db_pool_empty_acquire_count_total counter\n")
			fmt.Fprintf(&b, "arbah_db_pool_empty_acquire_count_total %d\n", st.EmptyAcquireCount())
		}
	}

	return b.String()
}
