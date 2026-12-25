package media

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/middleware"
	"github.com/Bril3d/arbah/services/api/internal/platform/cache"
	"github.com/Bril3d/arbah/services/api/internal/platform/jobs"
	"github.com/jackc/pgx/v5"
)

type stubEnqueuer struct {
	calls int
}

func (s *stubEnqueuer) EnqueueTx(_ context.Context, _ pgx.Tx, _ jobs.EnqueueInput) (string, bool, error) {
	s.calls++
	return "job-1", true, nil
}

type asyncTestRepo struct {
	fakeRepo
	deletedOnComplete bool
}

func (r *asyncTestRepo) CompleteProcessing(ctx context.Context, sc middleware.StoreContext, id string, variants []MarkReadyVariantInput) (MarkReadyResult, error) {
	r.mu.Lock()
	if r.deletedOnComplete {
		r.mu.Unlock()
		return MarkReadyResult{}, ErrNotFound
	}
	r.mu.Unlock()
	return r.fakeRepo.CompleteProcessing(ctx, sc, id, variants)
}

func TestAsyncMediaLifecycleIdempotencyAndSafety(t *testing.T) {
	sc := middleware.StoreContext{
		TenantID: "11111111-1111-1111-1111-111111111111",
		StoreID:  "22222222-2222-2222-2222-222222222222",
		UserID:   "33333333-3333-3333-3333-333333333333",
	}
	mediaID := "44444444-4444-4444-4444-444444444444"
	pngBytes := makeTransparentPNGBytes(500, 300)
	stagingKey := BuildStagingObjectKey(sc.TenantID, sc.StoreID, mediaID, ".png")

	t.Run("complete upload promotes original, returns processing, and worker finishes ready + invalidates cache", func(t *testing.T) {
		fs := newFakeStore()
		fs.objs[stagingKey] = fakeObject{data: pngBytes, contentType: "image/png", etag: "etag-1"}

		repo := &asyncTestRepo{fakeRepo: fakeRepo{rec: Media{
			ID: mediaID, TenantID: sc.TenantID, StoreID: sc.StoreID,
			ObjectKey:        BuildObjectKey(sc.TenantID, sc.StoreID, mediaID, ".png"),
			StagingObjectKey: stagingKey,
			MimeType:         "image/png", FileSizeBytes: int64(len(pngBytes)),
			UploadStatus: UploadStatusPending, ExpiresAt: time.Now().Add(time.Minute),
		}}}

		enq := &stubEnqueuer{}
		memCache := cache.NewMemoryCache(nil)
		cacheHelper := cache.NewHelper(memCache, "arbah", nil)

		svc, err := NewService(repo, fs, ServiceConfig{MaxFileSizeBytes: 1024 * 1024})
		if err != nil {
			t.Fatalf("NewService: %v", err)
		}
		svc.SetJobEnqueuer(enq, true)
		svc.SetCache(cacheHelper)

		// 1. CompleteUpload returns processing immediately without generating WebP variants inline.
		procMedia, err := svc.CompleteUpload(context.Background(), sc, mediaID)
		if err != nil {
			t.Fatalf("CompleteUpload: %v", err)
		}
		if procMedia.UploadStatus != UploadStatusProcessing {
			t.Fatalf("expected upload_status=processing, got %q", procMedia.UploadStatus)
		}
		if strings.HasPrefix(procMedia.ObjectKey, StagingKeyPrefix) {
			t.Fatalf("promoted object key must not be in staging: %q", procMedia.ObjectKey)
		}
		if len(procMedia.Variants) != 0 {
			t.Fatalf("expected zero inline variants during async CompleteUpload, got %d", len(procMedia.Variants))
		}
		if _, stagingLeft := fs.objs[stagingKey]; stagingLeft {
			t.Fatal("staging object should be deleted after promotion")
		}

		// 2. Worker executes media.optimize job.
		payload, _ := json.Marshal(OptimizeJobPayload{MediaID: mediaID, PromotionID: procMedia.PromotionID})
		job := jobs.Job{
			ID: "job-1", TenantID: sc.TenantID, StoreID: sc.StoreID,
			Type: JobTypeMediaOptimize, Payload: payload, AttemptCount: 1, MaxAttempts: 5,
		}
		if err := svc.ProcessMediaOptimizeJob(context.Background(), job); err != nil {
			t.Fatalf("ProcessMediaOptimizeJob: %v", err)
		}
		if repo.rec.UploadStatus != UploadStatusReady {
			t.Fatalf("expected status ready after worker, got %q", repo.rec.UploadStatus)
		}
		if len(repo.rec.Variants) != 3 { // 160, 400, 500
			t.Fatalf("expected 3 generated WebP variants, got %d", len(repo.rec.Variants))
		}
		ver, _ := cacheHelper.GetVersion(context.Background(), "product_list", sc.StoreID, "catalog")
		if ver != 1 {
			t.Fatalf("expected catalog cache version bumped to 1, got %d", ver)
		}

		// 3. Idempotent replay does nothing.
		if err := svc.ProcessMediaOptimizeJob(context.Background(), job); err != nil {
			t.Fatalf("idempotent replay failed: %v", err)
		}
	})

	t.Run("delete during processing cleans up uploaded variants without resurrecting record", func(t *testing.T) {
		fs := newFakeStore()
		promoID := "55555555-5555-5555-5555-555555555555"
		promotedKey := BuildPromotedObjectKey(sc.TenantID, sc.StoreID, mediaID, promoID, ".png")
		sum := sha256.Sum256(pngBytes)
		fs.objs[promotedKey] = fakeObject{data: pngBytes, contentType: "image/png", etag: "e1"}

		repo := &asyncTestRepo{
			deletedOnComplete: true,
			fakeRepo: fakeRepo{rec: Media{
				ID: mediaID, TenantID: sc.TenantID, StoreID: sc.StoreID,
				ObjectKey: promotedKey, PromotionID: promoID,
				VerifiedSHA256: hex.EncodeToString(sum[:]),
				MimeType:       "image/png", FileSizeBytes: int64(len(pngBytes)),
				UploadStatus: UploadStatusProcessing,
			}},
		}
		svc, _ := NewService(repo, fs, ServiceConfig{MaxFileSizeBytes: 1024 * 1024})
		payload, _ := json.Marshal(OptimizeJobPayload{MediaID: mediaID, PromotionID: promoID})
		err := svc.ProcessMediaOptimizeJob(context.Background(), jobs.Job{
			ID: "j2", TenantID: sc.TenantID, StoreID: sc.StoreID,
			Type: JobTypeMediaOptimize, Payload: payload, AttemptCount: 1, MaxAttempts: 5,
		})
		if err != nil {
			t.Fatalf("expected clean nil when media deleted mid-processing, got %v", err)
		}
		if len(fs.deletedKeys) != 3 {
			t.Fatalf("expected 3 orphan variant keys cleaned up, got %d: %v", len(fs.deletedKeys), fs.deletedKeys)
		}
	})

	t.Run("checksum mismatch marks failed permanently", func(t *testing.T) {
		fs := newFakeStore()
		promoID := "66666666-6666-6666-6666-666666666666"
		promotedKey := BuildPromotedObjectKey(sc.TenantID, sc.StoreID, mediaID, promoID, ".png")
		fs.objs[promotedKey] = fakeObject{data: pngBytes, contentType: "image/png", etag: "e1"}

		repo := &asyncTestRepo{fakeRepo: fakeRepo{rec: Media{
			ID: mediaID, TenantID: sc.TenantID, StoreID: sc.StoreID,
			ObjectKey: promotedKey, PromotionID: promoID,
			VerifiedSHA256: strings.Repeat("a", 64),
			MimeType:       "image/png", FileSizeBytes: int64(len(pngBytes)),
			UploadStatus: UploadStatusProcessing,
		}}}
		svc, _ := NewService(repo, fs, ServiceConfig{MaxFileSizeBytes: 1024 * 1024})
		payload, _ := json.Marshal(OptimizeJobPayload{MediaID: mediaID, PromotionID: promoID})
		err := svc.ProcessMediaOptimizeJob(context.Background(), jobs.Job{
			ID: "j3", TenantID: sc.TenantID, StoreID: sc.StoreID,
			Type: JobTypeMediaOptimize, Payload: payload, AttemptCount: 1, MaxAttempts: 5,
		})
		if !errors.Is(err, jobs.ErrPermanent) {
			t.Fatalf("expected permanent error on checksum mismatch, got %v", err)
		}
		if repo.rec.UploadStatus != UploadStatusFailed {
			t.Fatalf("expected status failed, got %q", repo.rec.UploadStatus)
		}
	})

	t.Run("retry rejects pre-promotion failure and accepts post-promotion failure", func(t *testing.T) {
		fs := newFakeStore()
		enq := &stubEnqueuer{}
		repo := &asyncTestRepo{fakeRepo: fakeRepo{rec: Media{
			ID: mediaID, TenantID: sc.TenantID, StoreID: sc.StoreID,
			ObjectKey: stagingKey, PromotionID: "",
			UploadStatus: UploadStatusFailed,
		}}}
		svc, _ := NewService(repo, fs, ServiceConfig{MaxFileSizeBytes: 1024 * 1024})
		svc.SetJobEnqueuer(enq, true)

		if _, err := svc.RetryProcessing(context.Background(), sc, mediaID); !errors.Is(err, ErrConflict) {
			t.Fatalf("expected ErrConflict for pre-promotion failure, got %v", err)
		}

		repo.rec.ObjectKey = BuildPromotedObjectKey(sc.TenantID, sc.StoreID, mediaID, "77777777-7777-7777-7777-777777777777", ".png")
		repo.rec.PromotionID = "77777777-7777-7777-7777-777777777777"
		retried, err := svc.RetryProcessing(context.Background(), sc, mediaID)
		if err != nil || retried.UploadStatus != UploadStatusProcessing {
			t.Fatalf("expected retry success -> processing, got status=%q err=%v", retried.UploadStatus, err)
		}
	})
}
