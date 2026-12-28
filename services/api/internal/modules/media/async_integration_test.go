//go:build integration

package media_test

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/middleware"
	"github.com/Bril3d/arbah/services/api/internal/modules/media"
	"github.com/Bril3d/arbah/services/api/internal/platform/jobs"
	"github.com/Bril3d/arbah/services/api/internal/platform/storage"
)

func encodeTestJPEG(w, h int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x % 255), G: uint8(y % 255), B: 180, A: 255})
		}
	}
	var buf bytes.Buffer
	_ = jpeg.Encode(&buf, img, &jpeg.Options{Quality: 85})
	return buf.Bytes()
}

func encodeTestPNG(w, h int) []byte {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.NRGBA{R: 40, G: uint8(x % 255), B: uint8(y % 255), A: 220})
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func TestAsyncMediaWorkerPostgresMinIOIntegration(t *testing.T) {
	if strings.TrimSpace(os.Getenv("TEST_DATABASE_URL")) == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	env := openIntegrationEnv(t)
	ctx := context.Background()

	// Seed two isolated tenants/stores + owner users.
	var tenantA, storeA, userA, tenantB, storeB, userB string
	if err := env.ownerDB.Pool().QueryRow(ctx, `
		INSERT INTO public.tenants (name, slug, status) VALUES ('MediaAsync A', 'media-async-a-' || substr(gen_random_uuid()::text,1,8), 'active') RETURNING id::text
	`).Scan(&tenantA); err != nil {
		t.Fatalf("seed tenantA: %v", err)
	}
	if err := env.ownerDB.Pool().QueryRow(ctx, `
		INSERT INTO public.stores (tenant_id, name, slug, status, currency_code, time_zone) VALUES ($1::uuid, 'Store A', 'sa', 'active', 'TND', 'Africa/Tunis') RETURNING id::text
	`, tenantA).Scan(&storeA); err != nil {
		t.Fatalf("seed storeA: %v", err)
	}
	if err := env.ownerDB.Pool().QueryRow(ctx, `
		INSERT INTO public.users (email, name) VALUES ('media-a-' || substr(gen_random_uuid()::text,1,8) || '@example.test', 'Owner A') RETURNING id::text
	`).Scan(&userA); err != nil {
		t.Fatalf("seed userA: %v", err)
	}
	if err := env.ownerDB.Pool().QueryRow(ctx, `
		INSERT INTO public.tenants (name, slug, status) VALUES ('MediaAsync B', 'media-async-b-' || substr(gen_random_uuid()::text,1,8), 'active') RETURNING id::text
	`).Scan(&tenantB); err != nil {
		t.Fatalf("seed tenantB: %v", err)
	}
	if err := env.ownerDB.Pool().QueryRow(ctx, `
		INSERT INTO public.stores (tenant_id, name, slug, status, currency_code, time_zone) VALUES ($1::uuid, 'Store B', 'sb', 'active', 'TND', 'Africa/Tunis') RETURNING id::text
	`, tenantB).Scan(&storeB); err != nil {
		t.Fatalf("seed storeB: %v", err)
	}
	if err := env.ownerDB.Pool().QueryRow(ctx, `
		INSERT INTO public.users (email, name) VALUES ('media-b-' || substr(gen_random_uuid()::text,1,8) || '@example.test', 'Owner B') RETURNING id::text
	`).Scan(&userB); err != nil {
		t.Fatalf("seed userB: %v", err)
	}
	t.Cleanup(func() {
		_, _ = env.ownerDB.Pool().Exec(context.Background(), `DELETE FROM public.tenants WHERE id IN ($1::uuid, $2::uuid)`, tenantA, tenantB)
		_, _ = env.ownerDB.Pool().Exec(context.Background(), `DELETE FROM public.users WHERE id IN ($1::uuid, $2::uuid)`, userA, userB)
	})

	scA := middleware.StoreContext{TenantID: tenantA, StoreID: storeA, UserID: userA}
	scB := middleware.StoreContext{TenantID: tenantB, StoreID: storeB, UserID: userB}

	jobsRepo, err := jobs.NewPostgresRepository(env.runtimeDB)
	if err != nil {
		t.Fatalf("jobs.NewPostgresRepository: %v", err)
	}
	mediaRepo, err := media.NewPostgresRepository(env.runtimeDB)
	if err != nil {
		t.Fatalf("media.NewPostgresRepository: %v", err)
	}
	asyncSvc, err := media.NewService(mediaRepo, env.objectStore, media.ServiceConfig{
		PresignTTL:                5 * time.Minute,
		MaxFileSizeBytes:          10 * 1024 * 1024,
		MaxConcurrentVerification: 2,
		Optimization: &media.OptimizationOptions{
			Enabled: true,
			Quality: 82,
		},
		Clock: env.currentTime,
	})
	if err != nil {
		t.Fatalf("media.NewService: %v", err)
	}
	asyncSvc.SetJobEnqueuer(jobsRepo, true)

	// Helper to authorize, upload to staging, and complete (leaving media processing + pending job).
	uploadAsync := func(filename, mime string, body []byte) media.Media {
		t.Helper()
		authRes, err := asyncSvc.AuthorizeUpload(ctx, scA, media.AuthorizeUploadInput{
			Filename:      filename,
			MimeType:      mime,
			FileSizeBytes: int64(len(body)),
		})
		if err != nil {
			t.Fatalf("AuthorizeUpload(%s): %v", filename, err)
		}
		if _, err := env.objectStore.PutObject(ctx, storage.PutObjectInput{
			ObjectKey:   authRes.Media.StagingObjectKey,
			ContentType: mime,
			Body:        body,
		}); err != nil {
			t.Fatalf("PutObject staging(%s): %v", filename, err)
		}
		completed, err := asyncSvc.CompleteUpload(ctx, scA, authRes.Media.ID)
		if err != nil {
			t.Fatalf("CompleteUpload(%s): %v", filename, err)
		}
		if completed.UploadStatus != media.UploadStatusProcessing {
			t.Fatalf("expected processing for %s, got %q", filename, completed.UploadStatus)
		}
		t.Cleanup(func() {
			_ = env.objectStore.DeleteObject(context.Background(), completed.ObjectKey)
			if m, gErr := asyncSvc.GetByID(context.Background(), scA, completed.ID); gErr == nil {
				for _, v := range m.Variants {
					_ = env.objectStore.DeleteObject(context.Background(), v.ObjectKey)
				}
			}
		})
		return completed
	}

	// 1. Worker unavailable -> jobs remain pending, media stays processing, not publicly readable.
	jpgMedia := uploadAsync("cover.jpg", "image/jpeg", encodeTestJPEG(640, 480))
	pngMedia := uploadAsync("photo.png", "image/png", encodeTestPNG(500, 350))

	gotPending, err := asyncSvc.GetByID(ctx, scA, jpgMedia.ID)
	if err != nil {
		t.Fatalf("GetByID pending jpg: %v", err)
	}
	if gotPending.ProcessingJobStatus != jobs.StatusPending {
		t.Fatalf("expected processing_job_status=pending while worker stopped, got %q", gotPending.ProcessingJobStatus)
	}
	if _, err := asyncSvc.GetPublicMediaContent(ctx, jpgMedia.ID, "", "", false); err == nil {
		t.Fatal("processing media must never be publicly accessible")
	}

	// Tenant isolation: Tenant B cannot read or retry Tenant A's media.
	if _, err := asyncSvc.GetByID(ctx, scB, jpgMedia.ID); err == nil {
		t.Fatal("RLS leak: Tenant B read Tenant A's media")
	}
	if _, err := asyncSvc.RetryProcessing(ctx, scB, jpgMedia.ID); err == nil {
		t.Fatal("RLS leak: Tenant B retried Tenant A's media")
	}

	// 2. Worker crash during processing & lease recovery for jpgMedia.
	claimedJob, ok, err := jobsRepo.ClaimNext(ctx, "crashed-worker", 10*time.Second, []string{media.JobTypeMediaOptimize})
	if err != nil || !ok {
		t.Fatalf("ClaimNext for simulated crash: ok=%v err=%v", ok, err)
	}
	var firstPayload media.OptimizeJobPayload
	_ = json.Unmarshal(claimedJob.Payload, &firstPayload)
	if _, err := env.ownerDB.Pool().Exec(ctx, `UPDATE public.background_jobs SET locked_until = NOW() - INTERVAL '5 seconds' WHERE id = $1::uuid`, claimedJob.ID); err != nil {
		t.Fatalf("expire lease: %v", err)
	}
	recovered, err := jobsRepo.RecoverExpired(ctx, 10)
	if err != nil || recovered < 1 {
		t.Fatalf("expected >=1 recovered job, got %d err=%v", recovered, err)
	}

	// 3. Two workers competing concurrently process both JPG and PNG cleanly once each.
	var processed atomic.Int32
	seenJobs := sync.Map{}
	var wg sync.WaitGroup
	for _, wid := range []string{"worker-a", "worker-b"} {
		wg.Add(1)
		go func(id string) {
			defer wg.Done()
			for {
				j, ok, cErr := jobsRepo.ClaimNext(ctx, id, 30*time.Second, []string{media.JobTypeMediaOptimize})
				if cErr != nil {
					t.Errorf("ClaimNext(%s): %v", id, cErr)
					return
				}
				if !ok {
					return
				}
				if _, dup := seenJobs.LoadOrStore(j.ID, id); dup {
					t.Errorf("job %s claimed concurrently by two workers!", j.ID)
				}
				if pErr := asyncSvc.ProcessMediaOptimizeJob(ctx, j); pErr != nil {
					t.Errorf("ProcessMediaOptimizeJob(%s): %v", j.ID, pErr)
					return
				}
				// Duplicate replay check: re-running completed job must remain idempotent.
				if pErr := asyncSvc.ProcessMediaOptimizeJob(ctx, j); pErr != nil {
					t.Errorf("duplicate replay(%s): %v", j.ID, pErr)
					return
				}
				if _, compErr := jobsRepo.Complete(ctx, j.ID, id); compErr != nil {
					t.Errorf("Complete(%s): %v", j.ID, compErr)
					return
				}
				processed.Add(1)
			}
		}(wid)
	}
	wg.Wait()
	if processed.Load() < 2 {
		t.Fatalf("expected at least 2 jobs processed, got %d", processed.Load())
	}

	for _, id := range []string{jpgMedia.ID, pngMedia.ID} {
		ready, err := asyncSvc.GetByID(ctx, scA, id)
		if err != nil {
			t.Fatalf("GetByID(%s): %v", id, err)
		}
		if ready.UploadStatus != media.UploadStatusReady {
			t.Fatalf("expected ready for %s, got %q", id, ready.UploadStatus)
		}
		if len(ready.Variants) < 3 {
			t.Fatalf("expected >=3 WebP variants for %s, got %d", id, len(ready.Variants))
		}
		// Original preserved & public delivery works.
		exists, err := env.objectStore.ObjectExists(ctx, ready.ObjectKey)
		if err != nil || !exists {
			t.Fatalf("expected original object preserved for %s: exists=%v err=%v", id, exists, err)
		}
		if _, err := asyncSvc.GetPublicMediaContent(ctx, id, "thumbnail", "", false); err != nil {
			t.Fatalf("expected public thumbnail delivery for %s: %v", id, err)
		}
	}

	// 4. Stuck processing record with dead_letter job exposes status & allows safe retry without duplicate media.
	stuckDead := uploadAsync("stuck-dead.png", "image/png", encodeTestPNG(320, 240))
	if _, err := env.ownerDB.Pool().Exec(ctx, `
		UPDATE public.background_jobs
		SET status = 'dead_letter', last_error = 'worker lease expired after maximum attempts', attempt_count = 5
		WHERE payload->>'media_id' = $1
	`, stuckDead.ID); err != nil {
		t.Fatalf("simulate dead_letter: %v", err)
	}
	deadView, err := asyncSvc.GetByID(ctx, scA, stuckDead.ID)
	if err != nil {
		t.Fatalf("GetByID deadView: %v", err)
	}
	if deadView.ProcessingJobStatus != jobs.StatusDeadLetter || deadView.ProcessingError == "" {
		t.Fatalf("expected dead_letter status & error surfaced, got status=%q err=%q", deadView.ProcessingJobStatus, deadView.ProcessingError)
	}
	retried, err := asyncSvc.RetryProcessing(ctx, scA, stuckDead.ID)
	if err != nil || retried.ProcessingJobStatus != jobs.StatusPending {
		t.Fatalf("RetryProcessing dead_letter failed: status=%q err=%v", retried.ProcessingJobStatus, err)
	}
	// Run the retried job through a real Worker.RunOnce.
	w, err := jobs.NewWorker(jobsRepo, jobs.WorkerConfig{WorkerID: "recovery-w", Concurrency: 1})
	if err != nil {
		t.Fatalf("jobs.NewWorker: %v", err)
	}
	_ = w.Register(media.JobTypeMediaOptimize, asyncSvc.ProcessMediaOptimizeJob)
	ran, err := w.RunOnce(ctx)
	if err != nil || !ran {
		t.Fatalf("Worker.RunOnce failed: ran=%v err=%v", ran, err)
	}
	recoveredMedia, err := asyncSvc.GetByID(ctx, scA, stuckDead.ID)
	if err != nil || recoveredMedia.UploadStatus != media.UploadStatusReady || len(recoveredMedia.Variants) < 2 {
		t.Fatalf("expected stuckDead recovered to ready with variants, got status=%q variants=%d err=%v",
			recoveredMedia.UploadStatus, len(recoveredMedia.Variants), err)
	}

	// 5. Missing job on stuck processing row (older than 30s) surfaces missing & supports retry.
	stuckMissing := uploadAsync("stuck-missing.jpg", "image/jpeg", encodeTestJPEG(320, 240))
	if _, err := env.ownerDB.Pool().Exec(ctx, `DELETE FROM public.background_jobs WHERE payload->>'media_id' = $1`, stuckMissing.ID); err != nil {
		t.Fatalf("delete job: %v", err)
	}
	if _, err := env.ownerDB.Pool().Exec(ctx, `UPDATE public.media SET updated_at = NOW() - INTERVAL '2 minutes' WHERE id = $1::uuid`, stuckMissing.ID); err != nil {
		t.Fatalf("age media row: %v", err)
	}
	missView, err := asyncSvc.GetByID(ctx, scA, stuckMissing.ID)
	if err != nil || missView.ProcessingJobStatus != "missing" {
		t.Fatalf("expected processing_job_status=missing, got %q err=%v", missView.ProcessingJobStatus, err)
	}
	if _, err := asyncSvc.RetryProcessing(ctx, scA, stuckMissing.ID); err != nil {
		t.Fatalf("RetryProcessing missing job failed: %v", err)
	}
	if ran, err := w.RunOnce(ctx); err != nil || !ran {
		t.Fatalf("Worker.RunOnce for missing job retry failed: ran=%v err=%v", ran, err)
	}
	missRecovered, err := asyncSvc.GetByID(ctx, scA, stuckMissing.ID)
	if err != nil || missRecovered.UploadStatus != media.UploadStatusReady {
		t.Fatalf("expected missing job media recovered to ready, got %q err=%v", missRecovered.UploadStatus, err)
	}
}
