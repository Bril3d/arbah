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

type cacheCounterKey struct {
	cache   string
	outcome string
}

type cacheOpKey struct {
	cache string
	op    string
}

type jobCounterKey struct {
	jobType string
	outcome string
}

// JobQueueStats holds low-cardinality counts of durable background jobs by status.
type JobQueueStats struct {
	Pending    int64
	Processing int64
	Failed     int64
	DeadLetter int64
}

// JobQueueStatsProvider supplies scrape-time background job counts.
type JobQueueStatsProvider interface {
	Stats() JobQueueStats
}

// PoolStatsProvider abstracts pgxpool.Pool.Stat for testability.
type PoolStatsProvider interface {
	Stat() *pgxpool.Stat
}

// Registry collects low-cardinality runtime metrics safely across goroutines.
type Registry struct {
	mu              sync.Mutex
	httpRequests    map[httpCounterKey]uint64
	httpLatency     map[routeKey]*histogramData
	cacheRequests   map[cacheCounterKey]uint64
	cacheOpLatency  map[cacheOpKey]*histogramData
	cacheInvalids   map[string]uint64
	jobProcessed    map[jobCounterKey]uint64
	jobDuration     map[string]*histogramData
	jobWaitDuration map[string]*histogramData
	mediaProcDur    map[string]*histogramData
	mediaProcFail   map[string]uint64
	delivShipments  map[jobCounterKey]uint64
	delivLatency    map[string]*histogramData
	delivWebhooks   map[jobCounterKey]uint64
	delivTrackFail  map[string]uint64

	errors4xx        atomic.Uint64
	errors5xx        atomic.Uint64
	authFailures     atomic.Uint64
	rateLimitEvents  atomic.Uint64
	checkoutFailures atomic.Uint64
	dbErrors         atomic.Uint64
	cacheUp          atomic.Int64
	cacheEnabled     atomic.Bool
	workerUp         atomic.Int64
	workerEnabled    atomic.Bool
	mediaVariantsGen atomic.Uint64

	poolMu sync.RWMutex
	pool   PoolStatsProvider

	jobsMu   sync.RWMutex
	jobStats JobQueueStatsProvider
}

// New constructs an initialized Registry.
func New() *Registry {
	return &Registry{
		httpRequests:    make(map[httpCounterKey]uint64),
		httpLatency:     make(map[routeKey]*histogramData),
		cacheRequests:   make(map[cacheCounterKey]uint64),
		cacheOpLatency:  make(map[cacheOpKey]*histogramData),
		cacheInvalids:   make(map[string]uint64),
		jobProcessed:    make(map[jobCounterKey]uint64),
		jobDuration:     make(map[string]*histogramData),
		jobWaitDuration: make(map[string]*histogramData),
		mediaProcDur:    make(map[string]*histogramData),
		mediaProcFail:   make(map[string]uint64),
		delivShipments:  make(map[jobCounterKey]uint64),
		delivLatency:    make(map[string]*histogramData),
		delivWebhooks:   make(map[jobCounterKey]uint64),
		delivTrackFail:  make(map[string]uint64),
	}
}

// SetPoolStatsProvider attaches a PostgreSQL connection pool for live scrape-time stats.
func (r *Registry) SetPoolStatsProvider(p PoolStatsProvider) {
	r.poolMu.Lock()
	r.pool = p
	r.poolMu.Unlock()
}

// SetJobQueueStatsProvider attaches a background job queue stats source for live scrape-time gauges.
func (r *Registry) SetJobQueueStatsProvider(p JobQueueStatsProvider) {
	r.jobsMu.Lock()
	r.jobStats = p
	r.jobsMu.Unlock()
}

// ObserveDeliveryShipment records low-cardinality carrier shipment/test outcomes and API latency.
func (r *Registry) ObserveDeliveryShipment(providerID, outcome string, dur time.Duration) {
	if r == nil {
		return
	}
	if providerID == "" {
		providerID = "unknown"
	}
	if outcome == "" {
		outcome = "unknown"
	}
	r.mu.Lock()
	r.delivShipments[jobCounterKey{jobType: providerID, outcome: outcome}]++
	h, ok := r.delivLatency[providerID]
	if !ok {
		h = &histogramData{counts: make([]uint64, len(durationBuckets))}
		r.delivLatency[providerID] = h
	}
	observeHistogram(h, dur.Seconds())
	r.mu.Unlock()
}

// ObserveDeliveryWebhook records delivery webhook processing outcomes by provider.
func (r *Registry) ObserveDeliveryWebhook(providerID, outcome string) {
	if r == nil {
		return
	}
	if providerID == "" {
		providerID = "unknown"
	}
	if outcome == "" {
		outcome = "unknown"
	}
	r.mu.Lock()
	r.delivWebhooks[jobCounterKey{jobType: providerID, outcome: outcome}]++
	r.mu.Unlock()
}

// ObserveDeliveryTrackingSyncFailure increments tracking sync failures by provider.
func (r *Registry) ObserveDeliveryTrackingSyncFailure(providerID string) {
	if r == nil {
		return
	}
	if providerID == "" {
		providerID = "unknown"
	}
	r.mu.Lock()
	r.delivTrackFail[providerID]++
	r.mu.Unlock()
}

// SetCacheUp sets whether Redis cache connectivity is healthy.
func (r *Registry) SetCacheUp(up bool) {
	if r == nil {
		return
	}
	r.cacheEnabled.Store(true)
	if up {
		r.cacheUp.Store(1)
	} else {
		r.cacheUp.Store(0)
	}
}

// SetWorkerUp sets whether the background worker loop is healthy.
func (r *Registry) SetWorkerUp(up bool) {
	if r == nil {
		return
	}
	r.workerEnabled.Store(true)
	if up {
		r.workerUp.Store(1)
	} else {
		r.workerUp.Store(0)
	}
}

// ObserveCacheOutcome increments the cache request counter for a bounded cache name and outcome.
func (r *Registry) ObserveCacheOutcome(cacheName, outcome string) {
	if r == nil {
		return
	}
	r.mu.Lock()
	r.cacheRequests[cacheCounterKey{cache: cacheName, outcome: outcome}]++
	r.mu.Unlock()
}

// ObserveCacheOpDuration records latency for a cache operation (get, set, delete, incr_version).
func (r *Registry) ObserveCacheOpDuration(cacheName, op string, dur time.Duration) {
	if r == nil {
		return
	}
	secs := dur.Seconds()
	if secs < 0 {
		secs = 0
	}
	r.mu.Lock()
	k := cacheOpKey{cache: cacheName, op: op}
	h, ok := r.cacheOpLatency[k]
	if !ok {
		h = &histogramData{counts: make([]uint64, len(durationBuckets))}
		r.cacheOpLatency[k] = h
	}
	observeHistogram(h, secs)
	r.mu.Unlock()
}

// ObserveCacheInvalidation increments the invalidation counter for a cache namespace.
func (r *Registry) ObserveCacheInvalidation(cacheName string) {
	if r == nil {
		return
	}
	r.mu.Lock()
	r.cacheInvalids[cacheName]++
	r.mu.Unlock()
}

// ObserveJobProcessed records one job execution attempt outcome and timing.
func (r *Registry) ObserveJobProcessed(jobType, outcome string, execDur, waitDur time.Duration) {
	if r == nil {
		return
	}
	execSecs := execDur.Seconds()
	if execSecs < 0 {
		execSecs = 0
	}
	waitSecs := waitDur.Seconds()
	if waitSecs < 0 {
		waitSecs = 0
	}
	r.mu.Lock()
	r.jobProcessed[jobCounterKey{jobType: jobType, outcome: outcome}]++
	dh, ok := r.jobDuration[jobType]
	if !ok {
		dh = &histogramData{counts: make([]uint64, len(durationBuckets))}
		r.jobDuration[jobType] = dh
	}
	observeHistogram(dh, execSecs)
	if waitDur > 0 {
		wh, ok := r.jobWaitDuration[jobType]
		if !ok {
			wh = &histogramData{counts: make([]uint64, len(durationBuckets))}
			r.jobWaitDuration[jobType] = wh
		}
		observeHistogram(wh, waitSecs)
	}
	r.mu.Unlock()
}

// ObserveMediaProcessing records duration, outcome, variants generated, and optional failure reason.
func (r *Registry) ObserveMediaProcessing(outcome, failureReason string, variantsCount int, dur time.Duration) {
	if r == nil {
		return
	}
	secs := dur.Seconds()
	if secs < 0 {
		secs = 0
	}
	r.mu.Lock()
	h, ok := r.mediaProcDur[outcome]
	if !ok {
		h = &histogramData{counts: make([]uint64, len(durationBuckets))}
		r.mediaProcDur[outcome] = h
	}
	observeHistogram(h, secs)
	if failureReason != "" {
		r.mediaProcFail[failureReason]++
	}
	r.mu.Unlock()
	if variantsCount > 0 {
		r.mediaVariantsGen.Add(uint64(variantsCount))
	}
}

func observeHistogram(h *histogramData, secs float64) {
	for i, bound := range durationBuckets {
		if secs <= bound {
			h.counts[i]++
		}
	}
	h.sum += secs
	h.total++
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

	r.renderExtendedMetrics(&b)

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

func (r *Registry) renderExtendedMetrics(b *strings.Builder) {
	r.mu.Lock()
	if r.cacheEnabled.Load() {
		b.WriteString("# HELP arbah_cache_up Whether Redis cache connectivity succeeded on last check (1=up, 0=down).\n")
		b.WriteString("# TYPE arbah_cache_up gauge\n")
		fmt.Fprintf(b, "arbah_cache_up %d\n", r.cacheUp.Load())
	}

	if len(r.cacheRequests) > 0 {
		keys := make([]cacheCounterKey, 0, len(r.cacheRequests))
		for k := range r.cacheRequests {
			keys = append(keys, k)
		}
		sort.Slice(keys, func(i, j int) bool {
			if keys[i].cache != keys[j].cache {
				return keys[i].cache < keys[j].cache
			}
			return keys[i].outcome < keys[j].outcome
		})
		b.WriteString("# HELP arbah_cache_requests_total Total cache lookups by cache namespace and outcome.\n")
		b.WriteString("# TYPE arbah_cache_requests_total counter\n")
		for _, k := range keys {
			fmt.Fprintf(b, "arbah_cache_requests_total{cache=%q,outcome=%q} %d\n", k.cache, k.outcome, r.cacheRequests[k])
		}
	}

	if len(r.cacheOpLatency) > 0 {
		keys := make([]cacheOpKey, 0, len(r.cacheOpLatency))
		for k := range r.cacheOpLatency {
			keys = append(keys, k)
		}
		sort.Slice(keys, func(i, j int) bool {
			if keys[i].cache != keys[j].cache {
				return keys[i].cache < keys[j].cache
			}
			return keys[i].op < keys[j].op
		})
		b.WriteString("# HELP arbah_cache_operation_duration_seconds Cache operation latency histogram.\n")
		b.WriteString("# TYPE arbah_cache_operation_duration_seconds histogram\n")
		for _, k := range keys {
			h := r.cacheOpLatency[k]
			for i, bound := range durationBuckets {
				fmt.Fprintf(b, "arbah_cache_operation_duration_seconds_bucket{cache=%q,op=%q,le=\"%g\"} %d\n", k.cache, k.op, bound, h.counts[i])
			}
			fmt.Fprintf(b, "arbah_cache_operation_duration_seconds_bucket{cache=%q,op=%q,le=\"+Inf\"} %d\n", k.cache, k.op, h.total)
			fmt.Fprintf(b, "arbah_cache_operation_duration_seconds_sum{cache=%q,op=%q} %.6f\n", k.cache, k.op, h.sum)
			fmt.Fprintf(b, "arbah_cache_operation_duration_seconds_count{cache=%q,op=%q} %d\n", k.cache, k.op, h.total)
		}
	}

	if len(r.cacheInvalids) > 0 {
		names := make([]string, 0, len(r.cacheInvalids))
		for n := range r.cacheInvalids {
			names = append(names, n)
		}
		sort.Strings(names)
		b.WriteString("# HELP arbah_cache_invalidations_total Total cache invalidation operations by cache namespace.\n")
		b.WriteString("# TYPE arbah_cache_invalidations_total counter\n")
		for _, n := range names {
			fmt.Fprintf(b, "arbah_cache_invalidations_total{cache=%q} %d\n", n, r.cacheInvalids[n])
		}
	}

	if r.workerEnabled.Load() {
		b.WriteString("# HELP arbah_worker_up Whether the background worker loop is healthy (1=up, 0=down).\n")
		b.WriteString("# TYPE arbah_worker_up gauge\n")
		fmt.Fprintf(b, "arbah_worker_up %d\n", r.workerUp.Load())
	}

	if len(r.jobProcessed) > 0 {
		keys := make([]jobCounterKey, 0, len(r.jobProcessed))
		for k := range r.jobProcessed {
			keys = append(keys, k)
		}
		sort.Slice(keys, func(i, j int) bool {
			if keys[i].jobType != keys[j].jobType {
				return keys[i].jobType < keys[j].jobType
			}
			return keys[i].outcome < keys[j].outcome
		})
		b.WriteString("# HELP arbah_jobs_processed_total Total background job attempts by job type and outcome.\n")
		b.WriteString("# TYPE arbah_jobs_processed_total counter\n")
		for _, k := range keys {
			fmt.Fprintf(b, "arbah_jobs_processed_total{job_type=%q,outcome=%q} %d\n", k.jobType, k.outcome, r.jobProcessed[k])
		}
	}

	if len(r.jobDuration) > 0 {
		types := make([]string, 0, len(r.jobDuration))
		for t := range r.jobDuration {
			types = append(types, t)
		}
		sort.Strings(types)
		b.WriteString("# HELP arbah_jobs_duration_seconds Background job execution duration histogram.\n")
		b.WriteString("# TYPE arbah_jobs_duration_seconds histogram\n")
		for _, jt := range types {
			h := r.jobDuration[jt]
			for i, bound := range durationBuckets {
				fmt.Fprintf(b, "arbah_jobs_duration_seconds_bucket{job_type=%q,le=\"%g\"} %d\n", jt, bound, h.counts[i])
			}
			fmt.Fprintf(b, "arbah_jobs_duration_seconds_bucket{job_type=%q,le=\"+Inf\"} %d\n", jt, h.total)
			fmt.Fprintf(b, "arbah_jobs_duration_seconds_sum{job_type=%q} %.6f\n", jt, h.sum)
			fmt.Fprintf(b, "arbah_jobs_duration_seconds_count{job_type=%q} %d\n", jt, h.total)
		}
	}

	if len(r.jobWaitDuration) > 0 {
		types := make([]string, 0, len(r.jobWaitDuration))
		for t := range r.jobWaitDuration {
			types = append(types, t)
		}
		sort.Strings(types)
		b.WriteString("# HELP arbah_jobs_wait_duration_seconds Time jobs waited in queue before worker execution.\n")
		b.WriteString("# TYPE arbah_jobs_wait_duration_seconds histogram\n")
		for _, jt := range types {
			h := r.jobWaitDuration[jt]
			for i, bound := range durationBuckets {
				fmt.Fprintf(b, "arbah_jobs_wait_duration_seconds_bucket{job_type=%q,le=\"%g\"} %d\n", jt, bound, h.counts[i])
			}
			fmt.Fprintf(b, "arbah_jobs_wait_duration_seconds_bucket{job_type=%q,le=\"+Inf\"} %d\n", jt, h.total)
			fmt.Fprintf(b, "arbah_jobs_wait_duration_seconds_sum{job_type=%q} %.6f\n", jt, h.sum)
			fmt.Fprintf(b, "arbah_jobs_wait_duration_seconds_count{job_type=%q} %d\n", jt, h.total)
		}
	}

	if len(r.mediaProcDur) > 0 {
		outcomes := make([]string, 0, len(r.mediaProcDur))
		for o := range r.mediaProcDur {
			outcomes = append(outcomes, o)
		}
		sort.Strings(outcomes)
		b.WriteString("# HELP arbah_media_processing_duration_seconds Asynchronous media optimization duration histogram.\n")
		b.WriteString("# TYPE arbah_media_processing_duration_seconds histogram\n")
		for _, o := range outcomes {
			h := r.mediaProcDur[o]
			for i, bound := range durationBuckets {
				fmt.Fprintf(b, "arbah_media_processing_duration_seconds_bucket{outcome=%q,le=\"%g\"} %d\n", o, bound, h.counts[i])
			}
			fmt.Fprintf(b, "arbah_media_processing_duration_seconds_bucket{outcome=%q,le=\"+Inf\"} %d\n", o, h.total)
			fmt.Fprintf(b, "arbah_media_processing_duration_seconds_sum{outcome=%q} %.6f\n", o, h.sum)
			fmt.Fprintf(b, "arbah_media_processing_duration_seconds_count{outcome=%q} %d\n", o, h.total)
		}
	}

	if len(r.mediaProcFail) > 0 {
		reasons := make([]string, 0, len(r.mediaProcFail))
		for rs := range r.mediaProcFail {
			reasons = append(reasons, rs)
		}
		sort.Strings(reasons)
		b.WriteString("# HELP arbah_media_processing_failures_total Total asynchronous media processing failures by reason.\n")
		b.WriteString("# TYPE arbah_media_processing_failures_total counter\n")
		for _, rs := range reasons {
			fmt.Fprintf(b, "arbah_media_processing_failures_total{reason=%q} %d\n", rs, r.mediaProcFail[rs])
		}
	}

	if len(r.delivShipments) > 0 {
		keys := make([]jobCounterKey, 0, len(r.delivShipments))
		for k := range r.delivShipments {
			keys = append(keys, k)
		}
		sort.Slice(keys, func(i, j int) bool {
			if keys[i].jobType != keys[j].jobType {
				return keys[i].jobType < keys[j].jobType
			}
			return keys[i].outcome < keys[j].outcome
		})
		b.WriteString("# HELP arbah_delivery_shipments_total Total delivery shipment operations by provider and outcome.\n")
		b.WriteString("# TYPE arbah_delivery_shipments_total counter\n")
		for _, k := range keys {
			fmt.Fprintf(b, "arbah_delivery_shipments_total{provider=%q,outcome=%q} %d\n", k.jobType, k.outcome, r.delivShipments[k])
		}
	}

	if len(r.delivLatency) > 0 {
		providers := make([]string, 0, len(r.delivLatency))
		for p := range r.delivLatency {
			providers = append(providers, p)
		}
		sort.Strings(providers)
		b.WriteString("# HELP arbah_delivery_provider_latency_seconds Delivery carrier API latency histogram.\n")
		b.WriteString("# TYPE arbah_delivery_provider_latency_seconds histogram\n")
		for _, p := range providers {
			h := r.delivLatency[p]
			for i, bound := range durationBuckets {
				fmt.Fprintf(b, "arbah_delivery_provider_latency_seconds_bucket{provider=%q,le=\"%g\"} %d\n", p, bound, h.counts[i])
			}
			fmt.Fprintf(b, "arbah_delivery_provider_latency_seconds_bucket{provider=%q,le=\"+Inf\"} %d\n", p, h.total)
			fmt.Fprintf(b, "arbah_delivery_provider_latency_seconds_sum{provider=%q} %.6f\n", p, h.sum)
			fmt.Fprintf(b, "arbah_delivery_provider_latency_seconds_count{provider=%q} %d\n", p, h.total)
		}
	}

	if len(r.delivWebhooks) > 0 {
		keys := make([]jobCounterKey, 0, len(r.delivWebhooks))
		for k := range r.delivWebhooks {
			keys = append(keys, k)
		}
		sort.Slice(keys, func(i, j int) bool {
			if keys[i].jobType != keys[j].jobType {
				return keys[i].jobType < keys[j].jobType
			}
			return keys[i].outcome < keys[j].outcome
		})
		b.WriteString("# HELP arbah_delivery_webhooks_total Total delivery webhook events by provider and outcome.\n")
		b.WriteString("# TYPE arbah_delivery_webhooks_total counter\n")
		for _, k := range keys {
			fmt.Fprintf(b, "arbah_delivery_webhooks_total{provider=%q,outcome=%q} %d\n", k.jobType, k.outcome, r.delivWebhooks[k])
		}
	}

	if len(r.delivTrackFail) > 0 {
		providers := make([]string, 0, len(r.delivTrackFail))
		for p := range r.delivTrackFail {
			providers = append(providers, p)
		}
		sort.Strings(providers)
		b.WriteString("# HELP arbah_delivery_tracking_sync_failures_total Total tracking synchronization failures by provider.\n")
		b.WriteString("# TYPE arbah_delivery_tracking_sync_failures_total counter\n")
		for _, p := range providers {
			fmt.Fprintf(b, "arbah_delivery_tracking_sync_failures_total{provider=%q} %d\n", p, r.delivTrackFail[p])
		}
	}
	r.mu.Unlock()

	if v := r.mediaVariantsGen.Load(); v > 0 || r.workerEnabled.Load() {
		b.WriteString("# HELP arbah_media_variants_generated_total Total responsive WebP image variants generated.\n")
		b.WriteString("# TYPE arbah_media_variants_generated_total counter\n")
		fmt.Fprintf(b, "arbah_media_variants_generated_total %d\n", v)
	}

	r.jobsMu.RLock()
	jp := r.jobStats
	r.jobsMu.RUnlock()
	if jp != nil {
		st := jp.Stats()
		b.WriteString("# HELP arbah_jobs_queue_depth Current durable background job counts by status.\n")
		b.WriteString("# TYPE arbah_jobs_queue_depth gauge\n")
		fmt.Fprintf(b, "arbah_jobs_queue_depth{status=\"pending\"} %d\n", st.Pending)
		fmt.Fprintf(b, "arbah_jobs_queue_depth{status=\"processing\"} %d\n", st.Processing)
		fmt.Fprintf(b, "arbah_jobs_queue_depth{status=\"failed\"} %d\n", st.Failed)
		fmt.Fprintf(b, "arbah_jobs_queue_depth{status=\"dead_letter\"} %d\n", st.DeadLetter)
	}
}
