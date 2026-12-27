package metrics

import (
	"strings"
	"testing"
	"time"
)

type stubJobStats struct{}

func (stubJobStats) Stats() JobQueueStats {
	return JobQueueStats{Pending: 3, Processing: 1, Failed: 2, DeadLetter: 4}
}

func TestExtendedMetricsLowCardinalityOutput(t *testing.T) {
	reg := New()
	reg.SetCacheUp(true)
	reg.ObserveCacheOutcome("catalog", "hit")
	reg.ObserveCacheOutcome("catalog", "miss")
	reg.ObserveCacheOpDuration("catalog", "get", 2*time.Millisecond)
	reg.ObserveCacheInvalidation("catalog")

	reg.SetWorkerUp(true)
	reg.SetJobQueueStatsProvider(stubJobStats{})
	reg.ObserveJobProcessed("media.optimize", "completed", 150*time.Millisecond, 20*time.Millisecond)
	reg.ObserveMediaProcessing("completed", "", 4, 140*time.Millisecond)
	reg.ObserveMediaProcessing("failed", "transient", 0, 10*time.Millisecond)

	out := reg.Render()
	for _, want := range []string{
		`arbah_cache_up 1`,
		`arbah_cache_requests_total{cache="catalog",outcome="hit"} 1`,
		`arbah_cache_invalidations_total{cache="catalog"} 1`,
		`arbah_worker_up 1`,
		`arbah_jobs_queue_depth{status="pending"} 3`,
		`arbah_jobs_queue_depth{status="dead_letter"} 4`,
		`arbah_jobs_processed_total{job_type="media.optimize",outcome="completed"} 1`,
		`arbah_media_variants_generated_total 4`,
		`arbah_media_processing_failures_total{reason="transient"} 1`,
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing metric line %q in output:\n%s", want, out)
		}
	}

	// Ensure no high-cardinality label keys crept in.
	for _, forbidden := range []string{"tenant_id=", "store_id=", "product_id=", "media_id=", "job_id="} {
		if strings.Contains(out, forbidden) {
			t.Fatalf("high-cardinality label %q found in metrics output", forbidden)
		}
	}
}
