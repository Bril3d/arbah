package metrics_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/platform/metrics"
)

func TestRegistryRenderPrometheusCountersAndHistogram(t *testing.T) {
	reg := metrics.New()
	reg.ObserveHTTP(http.MethodGet, "/health/live", http.StatusOK, 8*time.Millisecond)
	reg.ObserveHTTP(http.MethodPost, "/api/v1/auth/login", http.StatusUnauthorized, 30*time.Millisecond)
	reg.ObserveHTTP(http.MethodPost, "/api/v1/auth/login", http.StatusTooManyRequests, 2*time.Millisecond)
	reg.ObserveHTTP(http.MethodPost, "/api/v1/public/orders", http.StatusConflict, 120*time.Millisecond)
	reg.RecordDBError()

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	reg.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("GET /metrics status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/plain; version=0.0.4") {
		t.Errorf("Content-Type = %q, want Prometheus 0.0.4", ct)
	}

	body := rec.Body.String()
	for _, want := range []string{
		`arbah_http_requests_total{method="GET",route="/health/live",status_class="2xx"} 1`,
		`arbah_auth_failures_total 1`,
		`arbah_rate_limit_events_total 1`,
		`arbah_checkout_failures_total 1`,
		`arbah_db_errors_total 1`,
		`arbah_http_errors_total{status_class="4xx"} 3`,
		`arbah_http_request_duration_seconds_bucket{method="GET",route="/health/live",le="0.01"} 1`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("metrics output missing %q\nfull output:\n%s", want, body)
		}
	}
}
