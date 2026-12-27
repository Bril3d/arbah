package media

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/middleware"
	"github.com/Bril3d/arbah/services/api/internal/platform/storage"
)

func makeValidPNGBytes(w, h int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	img.Set(0, 0, color.RGBA{R: 255, G: 0, B: 0, A: 255})
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func makeValidJPEGBytes(w, h int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	img.Set(0, 0, color.RGBA{R: 20, G: 140, B: 220, A: 255})
	var buf bytes.Buffer
	_ = jpeg.Encode(&buf, img, &jpeg.Options{Quality: 85})
	return buf.Bytes()
}

func makeValidGIFBytes(w, h, frames int) []byte {
	palette := color.Palette{color.White, color.Black, color.RGBA{R: 200, G: 40, B: 40, A: 255}}
	anim := gif.GIF{}
	for i := 0; i < frames; i++ {
		frame := image.NewPaletted(image.Rect(0, 0, w, h), palette)
		frame.SetColorIndex(0, 0, uint8((i%2)+1))
		anim.Image = append(anim.Image, frame)
		anim.Delay = append(anim.Delay, 10)
	}
	var buf bytes.Buffer
	_ = gif.EncodeAll(&buf, &anim)
	return buf.Bytes()
}

// craftPNGWithDimensions builds a syntactically valid PNG header + IEND claiming arbitrary width/height
// with valid CRCs so pixel-area limits trigger before any large allocation.
func craftPNGWithDimensions(w, h uint32) []byte {
	var buf bytes.Buffer
	buf.Write(pngSignature)

	writeChunk := func(typ string, payload []byte) {
		var lenBuf [4]byte
		binary.BigEndian.PutUint32(lenBuf[:], uint32(len(payload)))
		buf.Write(lenBuf[:])
		buf.WriteString(typ)
		buf.Write(payload)
		crc := crc32.NewIEEE()
		_, _ = crc.Write([]byte(typ))
		_, _ = crc.Write(payload)
		var crcBuf [4]byte
		binary.BigEndian.PutUint32(crcBuf[:], crc.Sum32())
		buf.Write(crcBuf[:])
	}

	var ihdr [13]byte
	binary.BigEndian.PutUint32(ihdr[0:4], w)
	binary.BigEndian.PutUint32(ihdr[4:8], h)
	ihdr[8] = 8 // bit depth
	ihdr[9] = 2 // RGB
	writeChunk("IHDR", ihdr[:])
	writeChunk("IEND", nil)
	return buf.Bytes()
}

func makeAPNGBytes() []byte {
	pngBytes := makeValidPNGBytes(8, 8)
	// Insert an acTL chunk right after IHDR (8-byte sig + 25-byte IHDR chunk).
	var buf bytes.Buffer
	buf.Write(pngBytes[:33])
	payload := make([]byte, 8)
	binary.BigEndian.PutUint32(payload[0:4], 2)
	binary.BigEndian.PutUint32(payload[4:8], 0)
	var lenBuf [4]byte
	binary.BigEndian.PutUint32(lenBuf[:], uint32(len(payload)))
	buf.Write(lenBuf[:])
	buf.WriteString("acTL")
	buf.Write(payload)
	crc := crc32.NewIEEE()
	_, _ = crc.Write([]byte("acTL"))
	_, _ = crc.Write(payload)
	var crcBuf [4]byte
	binary.BigEndian.PutUint32(crcBuf[:], crc.Sum32())
	buf.Write(crcBuf[:])
	buf.Write(pngBytes[33:])
	return buf.Bytes()
}

func TestValidationHelpers(t *testing.T) {
	if got, err := NormalizeFilename(`C:\Users\alice\photo.png`); err != nil || got != "photo.png" {
		t.Fatalf("NormalizeFilename() = %q, %v", got, err)
	}
	if _, err := NormalizeFilename(".."); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for '..'")
	}
	if m, ext, err := NormalizeMimeType(" IMAGE/PNG "); err != nil || m != "image/png" || ext != ".png" {
		t.Fatalf("NormalizeMimeType() = (%q, %q, %v)", m, ext, err)
	}
	if _, _, err := NormalizeMimeType("image/svg+xml"); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected SVG MIME type to be rejected, got %v", err)
	}
	if got := NormalizeContentTypeHeader(" Image/PNG ; charset=utf-8 "); got != "image/png" {
		t.Fatalf("NormalizeContentTypeHeader() = %q", got)
	}
	if key := BuildObjectKey("t1", "s1", "m1", ".png"); key != "tenants/t1/stores/s1/media/m1.png" {
		t.Fatalf("BuildObjectKey() = %q", key)
	}
	if skey := BuildStagingObjectKey("t1", "s1", "m1", ".png"); skey != "staging/tenants/t1/stores/s1/media/m1.png" {
		t.Fatalf("BuildStagingObjectKey() = %q", skey)
	}
	if pkey := BuildPromotedObjectKey("t1", "s1", "m1", "p1", ".png"); pkey != "tenants/t1/stores/s1/media/m1-p1.png" {
		t.Fatalf("BuildPromotedObjectKey() = %q", pkey)
	}
}

func TestInspectUploadedImageFormatsAndSecurity(t *testing.T) {
	pngBytes := makeValidPNGBytes(32, 24)
	if w, h, err := InspectUploadedImage(pngBytes, "image/png"); err != nil || w != 32 || h != 24 {
		t.Fatalf("valid PNG = (%d, %d, %v)", w, h, err)
	}

	jpgBytes := makeValidJPEGBytes(20, 16)
	if w, h, err := InspectUploadedImage(jpgBytes, "image/jpeg"); err != nil || w != 20 || h != 16 {
		t.Fatalf("valid JPEG = (%d, %d, %v)", w, h, err)
	}

	gifBytes := makeValidGIFBytes(12, 10, 3)
	if w, h, err := InspectUploadedImage(gifBytes, "image/gif"); err != nil || w != 12 || h != 10 {
		t.Fatalf("valid GIF = (%d, %d, %v)", w, h, err)
	}

	// MIME mismatches and non-image payloads.
	if _, _, err := InspectUploadedImage(pngBytes, "image/jpeg"); !errors.Is(err, ErrInvalidContent) {
		t.Fatalf("expected ErrInvalidContent for mismatched MIME, got %v", err)
	}
	if _, _, err := InspectUploadedImage([]byte("<svg onload=alert(1)></svg>"), "image/png"); !errors.Is(err, ErrInvalidContent) {
		t.Fatalf("expected ErrInvalidContent for SVG payload, got %v", err)
	}

	// Trailing polyglot content appended after valid EOF/IEND/EOI/trailer.
	pngPoly := append(append([]byte(nil), pngBytes...), []byte("<script>alert(1)</script>")...)
	if _, _, err := InspectUploadedImage(pngPoly, "image/png"); !errors.Is(err, ErrInvalidContent) {
		t.Fatalf("expected PNG polyglot rejection, got %v", err)
	}
	jpgPoly := append(append([]byte(nil), jpgBytes...), []byte("<script>alert(1)</script>")...)
	if _, _, err := InspectUploadedImage(jpgPoly, "image/jpeg"); !errors.Is(err, ErrInvalidContent) {
		t.Fatalf("expected JPEG polyglot rejection, got %v", err)
	}
	gifPoly := append(append([]byte(nil), gifBytes...), []byte("<html>polyglot</html>")...)
	if _, _, err := InspectUploadedImage(gifPoly, "image/gif"); !errors.Is(err, ErrInvalidContent) {
		t.Fatalf("expected GIF polyglot rejection, got %v", err)
	}

	// Truncated images.
	if _, _, err := InspectUploadedImage(pngBytes[:len(pngBytes)-6], "image/png"); !errors.Is(err, ErrInvalidContent) {
		t.Fatalf("expected truncated PNG rejection, got %v", err)
	}
	if _, _, err := InspectUploadedImage(jpgBytes[:len(jpgBytes)-4], "image/jpeg"); !errors.Is(err, ErrInvalidContent) {
		t.Fatalf("expected truncated JPEG rejection, got %v", err)
	}
	if _, _, err := InspectUploadedImage(gifBytes[:len(gifBytes)-3], "image/gif"); !errors.Is(err, ErrInvalidContent) {
		t.Fatalf("expected truncated GIF rejection, got %v", err)
	}

	// APNG rejected.
	if _, _, err := InspectUploadedImage(makeAPNGBytes(), "image/png"); !errors.Is(err, ErrInvalidContent) {
		t.Fatalf("expected APNG rejection, got %v", err)
	}

	// Oversized pixel area (within individual dimension <= 8192 but > 16M pixels).
	bombPNG := craftPNGWithDimensions(5000, 5000) // 25,000,000 px > 16,000,000
	if _, _, err := InspectUploadedImage(bombPNG, "image/png"); !errors.Is(err, ErrInvalidContent) {
		t.Fatalf("expected oversized pixel-area PNG rejection, got %v", err)
	}
	hugeDimPNG := craftPNGWithDimensions(16384, 16384)
	if _, _, err := InspectUploadedImage(hugeDimPNG, "image/png"); !errors.Is(err, ErrInvalidContent) {
		t.Fatalf("expected 16384x16384 PNG rejection, got %v", err)
	}

	// GIF animation limits (frame count and cumulative pixel area).
	manyFrameGIF := makeValidGIFBytes(8, 8, DefaultMaxGIFFrames+1)
	if _, _, err := InspectUploadedImage(manyFrameGIF, "image/gif"); !errors.Is(err, ErrInvalidContent) {
		t.Fatalf("expected GIF frame-count rejection, got %v", err)
	}
	bigAreaGIF := makeValidGIFBytes(50, 50, 4)
	if _, _, err := InspectUploadedImageWithLimits(bigAreaGIF, "image/gif", ImageValidationLimits{
		MaxDimension:      1000,
		MaxPixels:         10000,
		MaxGIFFrames:      10,
		MaxGIFTotalPixels: 50 * 50 * 3, // 3 frames max area
	}); !errors.Is(err, ErrInvalidContent) {
		t.Fatalf("expected GIF cumulative pixel-area rejection, got %v", err)
	}

	// WebP container validation (trailing bytes, truncated RIFF, animated ANIM/ANMF chunks).
	validLikeWebP := func(extraChunk string) []byte {
		var payload bytes.Buffer
		payload.WriteString("WEBP")
		if extraChunk != "" {
			payload.WriteString(extraChunk)
			payload.Write([]byte{4, 0, 0, 0, 0, 0, 0, 0})
		} else {
			payload.WriteString("VP8 ")
			payload.Write([]byte{4, 0, 0, 0, 0, 0, 0, 0})
		}
		var buf bytes.Buffer
		buf.WriteString("RIFF")
		var sz [4]byte
		binary.LittleEndian.PutUint32(sz[:], uint32(payload.Len()))
		buf.Write(sz[:])
		buf.Write(payload.Bytes())
		return buf.Bytes()
	}
	if err := validateWebPStructure(append(validLikeWebP(""), []byte("trailing")...)); !errors.Is(err, ErrInvalidContent) {
		t.Fatalf("expected WebP trailing-data rejection, got %v", err)
	}
	w := validLikeWebP("")
	if err := validateWebPStructure(w[:len(w)-2]); !errors.Is(err, ErrInvalidContent) {
		t.Fatalf("expected truncated WebP rejection, got %v", err)
	}
	if err := validateWebPStructure(validLikeWebP("ANIM")); !errors.Is(err, ErrInvalidContent) {
		t.Fatalf("expected animated WebP rejection, got %v", err)
	}
}

// --- Deterministic fakes for storage/DB failure & concurrency race tests ---

type fakeObject struct {
	data        []byte
	contentType string
	etag        string
}

type fakeStore struct {
	mu            sync.Mutex
	objs          map[string]fakeObject
	deletedKeys   []string
	putErr        error
	forceIfMatch  error
	onHead        func(key string)
	onGet         func(key string)
	headETagReply string
}

func newFakeStore() *fakeStore {
	return &fakeStore{objs: make(map[string]fakeObject)}
}

func (f *fakeStore) PresignPutObject(_ context.Context, in storage.PresignPutInput) (storage.PresignedURL, error) {
	return storage.PresignedURL{
		URL:       "http://fake.local/" + in.ObjectKey,
		Method:    "PUT",
		ExpiresAt: time.Now().Add(in.Expires),
		Headers:   map[string]string{"Content-Type": in.ContentType},
	}, nil
}

func (f *fakeStore) PresignGetObject(_ context.Context, key string, expires time.Duration) (storage.PresignedURL, error) {
	return storage.PresignedURL{URL: "http://fake.local/" + key, Method: "GET", ExpiresAt: time.Now().Add(expires)}, nil
}

func (f *fakeStore) PutObject(_ context.Context, in storage.PutObjectInput) (storage.ObjectMetadata, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.putErr != nil {
		return storage.ObjectMetadata{}, f.putErr
	}
	copied := append([]byte(nil), in.Body...)
	etag := "etag-" + in.ObjectKey
	f.objs[in.ObjectKey] = fakeObject{data: copied, contentType: in.ContentType, etag: etag}
	return storage.ObjectMetadata{Size: int64(len(copied)), ContentType: in.ContentType, ETag: etag}, nil
}

func (f *fakeStore) HeadObject(_ context.Context, key string) (storage.ObjectMetadata, error) {
	if f.onHead != nil {
		f.onHead(key)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	o, ok := f.objs[key]
	if !ok {
		return storage.ObjectMetadata{}, storage.ErrNotFound
	}
	etag := o.etag
	if f.headETagReply != "" {
		etag = f.headETagReply
	}
	return storage.ObjectMetadata{Size: int64(len(o.data)), ContentType: o.contentType, ETag: etag}, nil
}

func (f *fakeStore) GetObjectBounded(ctx context.Context, key string, maxBytes int64) ([]byte, error) {
	d, _, err := f.GetObjectBoundedIfMatch(ctx, key, "", maxBytes)
	return d, err
}

func (f *fakeStore) GetObjectBoundedIfMatch(_ context.Context, key, ifMatch string, maxBytes int64) ([]byte, storage.ObjectMetadata, error) {
	if f.onGet != nil {
		f.onGet(key)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.forceIfMatch != nil {
		return nil, storage.ObjectMetadata{}, f.forceIfMatch
	}
	o, ok := f.objs[key]
	if !ok {
		return nil, storage.ObjectMetadata{}, storage.ErrNotFound
	}
	if ifMatch != "" && o.etag != ifMatch {
		return nil, storage.ObjectMetadata{}, storage.ErrPreconditionFailed
	}
	n := int64(len(o.data))
	if n > maxBytes+1 {
		n = maxBytes + 1
	}
	return append([]byte(nil), o.data[:n]...), storage.ObjectMetadata{Size: int64(len(o.data)), ContentType: o.contentType, ETag: o.etag}, nil
}

func (f *fakeStore) DeleteObject(_ context.Context, key string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deletedKeys = append(f.deletedKeys, key)
	delete(f.objs, key)
	return nil
}

func (f *fakeStore) ObjectExists(_ context.Context, key string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	_, ok := f.objs[key]
	return ok, nil
}

func (f *fakeStore) ObjectURL(key string) string {
	if strings.HasPrefix(key, "staging/") {
		return ""
	}
	return "https://cdn.example.test/" + key
}

type fakeRepo struct {
	mu            sync.Mutex
	rec           Media
	markReadyErr  error
	markFailedWon bool
	markFailedSet bool
}

func (r *fakeRepo) CreatePending(_ context.Context, _ middleware.StoreContext, in CreatePendingInput) (Media, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.rec = Media{
		ID: in.MediaID, TenantID: "t1", StoreID: "s1",
		ObjectKey: in.ObjectKey, StagingObjectKey: in.StagingObjectKey,
		MimeType: in.MimeType, FileSizeBytes: in.FileSizeBytes,
		UploadStatus: UploadStatusPending, ExpiresAt: in.ExpiresAt,
	}
	return r.rec, nil
}

func (r *fakeRepo) GetByID(_ context.Context, _ middleware.StoreContext, _ string) (Media, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.rec, nil
}

func (r *fakeRepo) MarkReady(_ context.Context, _ middleware.StoreContext, in MarkReadyInput) (MarkReadyResult, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.markReadyErr != nil {
		return MarkReadyResult{}, r.markReadyErr
	}
	if r.rec.UploadStatus == UploadStatusReady {
		return MarkReadyResult{Media: r.rec, Won: false}, nil
	}
	if r.rec.UploadStatus == UploadStatusFailed {
		return MarkReadyResult{}, ErrConflict
	}
	r.rec.UploadStatus = UploadStatusReady
	r.rec.ObjectKey = in.ObjectKey
	r.rec.VerifiedSHA256 = in.VerifiedSHA256
	w, h := in.Width, in.Height
	r.rec.Width, r.rec.Height = &w, &h
	r.rec.FileSizeBytes = in.VerifiedSize
	return MarkReadyResult{Media: r.rec, Won: true}, nil
}

func (r *fakeRepo) MarkProcessingAndEnqueue(_ context.Context, _ middleware.StoreContext, in MarkProcessingInput, _ JobEnqueuer) (MarkProcessingResult, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.rec.UploadStatus == UploadStatusReady || r.rec.UploadStatus == UploadStatusProcessing {
		return MarkProcessingResult{Media: r.rec, Won: false}, nil
	}
	if r.rec.UploadStatus == UploadStatusFailed {
		return MarkProcessingResult{}, ErrConflict
	}
	r.rec.UploadStatus = UploadStatusProcessing
	r.rec.ObjectKey = in.ObjectKey
	r.rec.PromotionID = in.PromotionID
	r.rec.VerifiedSHA256 = in.VerifiedSHA256
	w, h := in.Width, in.Height
	r.rec.Width, r.rec.Height = &w, &h
	r.rec.FileSizeBytes = in.VerifiedSize
	return MarkProcessingResult{Media: r.rec, Won: true}, nil
}

func (r *fakeRepo) CompleteProcessing(_ context.Context, _ middleware.StoreContext, _ string, variants []MarkReadyVariantInput) (MarkReadyResult, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.rec.ID == "" {
		return MarkReadyResult{}, ErrNotFound
	}
	if r.rec.UploadStatus == UploadStatusReady {
		return MarkReadyResult{Media: r.rec, Won: false}, nil
	}
	if r.rec.UploadStatus != UploadStatusProcessing {
		return MarkReadyResult{}, ErrConflict
	}
	r.rec.UploadStatus = UploadStatusReady
	r.rec.ProcessingError = ""
	for _, v := range variants {
		r.rec.Variants = append(r.rec.Variants, MediaVariant{
			ID: v.ID, Name: v.Name, ObjectKey: v.ObjectKey, MimeType: v.MimeType,
			Width: v.Width, Height: v.Height, FileSizeBytes: v.FileSizeBytes, VerifiedSHA256: v.VerifiedSHA256,
		})
	}
	return MarkReadyResult{Media: r.rec, Won: true}, nil
}

func (r *fakeRepo) RecordProcessingFailure(_ context.Context, _ middleware.StoreContext, _, errMsg string, markFailed bool) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.rec.ProcessingError = errMsg
	r.rec.ProcessingAttempts++
	if markFailed && r.rec.UploadStatus == UploadStatusProcessing {
		r.rec.UploadStatus = UploadStatusFailed
	}
	return nil
}

func (r *fakeRepo) RetryProcessingAndEnqueue(_ context.Context, _ middleware.StoreContext, _ string, _ JobEnqueuer) (Media, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.rec.UploadStatus != UploadStatusFailed || r.rec.PromotionID == "" || strings.HasPrefix(r.rec.ObjectKey, StagingKeyPrefix) {
		return Media{}, ErrConflict
	}
	r.rec.UploadStatus = UploadStatusProcessing
	r.rec.ProcessingError = ""
	return r.rec, nil
}

func (r *fakeRepo) MarkFailed(_ context.Context, _ middleware.StoreContext, _ string) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.markFailedSet {
		return r.markFailedWon, nil
	}
	if r.rec.UploadStatus != UploadStatusPending {
		return false, nil
	}
	r.rec.UploadStatus = UploadStatusFailed
	return true, nil
}

func (r *fakeRepo) ClearStagingKey(_ context.Context, _ middleware.StoreContext, _, skey string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.rec.StagingObjectKey == skey {
		r.rec.StagingObjectKey = ""
	}
	return nil
}

func (r *fakeRepo) ClaimAbandonedStagingForStore(context.Context, middleware.StoreContext, time.Duration, int) ([]AbandonedStagingItem, error) {
	return nil, nil
}
func (r *fakeRepo) ClaimAbandonedStagingGlobal(context.Context, time.Duration, int) ([]AbandonedStagingItem, error) {
	return nil, nil
}
func (r *fakeRepo) ClearAbandonedStagingKeyGlobal(context.Context, string, string) error { return nil }
func (r *fakeRepo) List(context.Context, middleware.StoreContext, *string, int, int) ([]Media, PageMeta, error) {
	return nil, PageMeta{}, nil
}
func (r *fakeRepo) UpdateAltText(context.Context, middleware.StoreContext, string, string) (Media, error) {
	return Media{}, nil
}
func (r *fakeRepo) DeleteWithKeys(context.Context, middleware.StoreContext, string) (string, string, []string, error) {
	return "", "", nil, nil
}
func (r *fakeRepo) ResolveReadyMedia(context.Context, string, string) (ResolvedPublicMedia, error) {
	return ResolvedPublicMedia{}, ErrNotFound
}

func TestCompleteUploadStorageFailuresAndRaces(t *testing.T) {
	sc := middleware.StoreContext{TenantID: "11111111-1111-1111-1111-111111111111", StoreID: "22222222-2222-2222-2222-222222222222", UserID: "33333333-3333-3333-3333-333333333333"}
	mediaID := "44444444-4444-4444-4444-444444444444"
	pngBytes := makeValidPNGBytes(16, 16)
	stagingKey := BuildStagingObjectKey(sc.TenantID, sc.StoreID, mediaID, ".png")
	finalKey := BuildObjectKey(sc.TenantID, sc.StoreID, mediaID, ".png")

	t.Run("HEAD to GET ETag swap rejected without promoting", func(t *testing.T) {
		fs := newFakeStore()
		fs.objs[stagingKey] = fakeObject{data: pngBytes, contentType: "image/png", etag: "etag-2"}
		fs.headETagReply = "etag-1"
		fr := &fakeRepo{rec: Media{
			ID: mediaID, TenantID: sc.TenantID, StoreID: sc.StoreID,
			ObjectKey: finalKey, StagingObjectKey: stagingKey,
			MimeType: "image/png", FileSizeBytes: int64(len(pngBytes)),
			UploadStatus: UploadStatusPending, ExpiresAt: time.Now().Add(time.Minute),
		}}
		svc, _ := NewService(fr, fs, ServiceConfig{MaxFileSizeBytes: 1024 * 1024})
		if _, err := svc.CompleteUpload(context.Background(), sc, mediaID); !errors.Is(err, ErrConflict) {
			t.Fatalf("expected ErrConflict on ETag swap, got %v", err)
		}
		if fr.rec.UploadStatus != UploadStatusPending {
			t.Fatalf("record must remain pending on TOCTOU retry, got %s", fr.rec.UploadStatus)
		}
		if len(fs.objs) != 1 {
			t.Fatalf("no promoted object should exist, objs=%d", len(fs.objs))
		}
	})

	t.Run("PutObject failure leaves DB pending", func(t *testing.T) {
		fs := newFakeStore()
		fs.objs[stagingKey] = fakeObject{data: pngBytes, contentType: "image/png", etag: "etag-1"}
		fs.putErr = errors.New("s3 outage")
		fr := &fakeRepo{rec: Media{
			ID: mediaID, TenantID: sc.TenantID, StoreID: sc.StoreID,
			ObjectKey: finalKey, StagingObjectKey: stagingKey,
			MimeType: "image/png", FileSizeBytes: int64(len(pngBytes)),
			UploadStatus: UploadStatusPending, ExpiresAt: time.Now().Add(time.Minute),
		}}
		svc, _ := NewService(fr, fs, ServiceConfig{MaxFileSizeBytes: 1024 * 1024})
		if _, err := svc.CompleteUpload(context.Background(), sc, mediaID); err == nil {
			t.Fatal("expected error when PutObject fails")
		}
		if fr.rec.UploadStatus != UploadStatusPending {
			t.Fatalf("DB must stay pending on promotion failure, got %s", fr.rec.UploadStatus)
		}
	})

	t.Run("MarkReady DB failure cleans up newly promoted key", func(t *testing.T) {
		fs := newFakeStore()
		fs.objs[stagingKey] = fakeObject{data: pngBytes, contentType: "image/png", etag: "etag-1"}
		fr := &fakeRepo{
			rec: Media{
				ID: mediaID, TenantID: sc.TenantID, StoreID: sc.StoreID,
				ObjectKey: finalKey, StagingObjectKey: stagingKey,
				MimeType: "image/png", FileSizeBytes: int64(len(pngBytes)),
				UploadStatus: UploadStatusPending, ExpiresAt: time.Now().Add(time.Minute),
			},
			markReadyErr: errors.New("db commit failed"),
		}
		svc, _ := NewService(fr, fs, ServiceConfig{MaxFileSizeBytes: 1024 * 1024})
		if _, err := svc.CompleteUpload(context.Background(), sc, mediaID); err == nil {
			t.Fatal("expected error when MarkReady fails")
		}
		if fr.rec.UploadStatus != UploadStatusPending {
			t.Fatalf("DB must stay pending, got %s", fr.rec.UploadStatus)
		}
		// Only staging should remain; promoted original and generated thumbnail variant must both be deleted.
		if len(fs.objs) != 1 || len(fs.deletedKeys) != 2 {
			t.Fatalf("expected promoted original and variant deleted, objs=%d deleted=%v", len(fs.objs), fs.deletedKeys)
		}
		for _, dk := range fs.deletedKeys {
			if strings.HasPrefix(dk, "staging/") {
				t.Fatalf("MarkReady DB failure must not delete staging key %q", dk)
			}
		}
	})

	t.Run("failing validation losing race to ready NEVER deletes any object", func(t *testing.T) {
		fs := newFakeStore()
		bad := []byte("<svg>bad</svg>")
		winningKey := BuildPromotedObjectKey(sc.TenantID, sc.StoreID, mediaID, "winner-uuid", ".png")
		fs.objs[stagingKey] = fakeObject{data: bad, contentType: "image/png", etag: "etag-bad"}
		fs.objs[winningKey] = fakeObject{data: pngBytes, contentType: "image/png", etag: "etag-win"}
		fr := &fakeRepo{
			rec: Media{
				ID: mediaID, TenantID: sc.TenantID, StoreID: sc.StoreID,
				ObjectKey: finalKey, StagingObjectKey: stagingKey,
				MimeType: "image/png", FileSizeBytes: int64(len(bad)),
				UploadStatus: UploadStatusPending, ExpiresAt: time.Now().Add(time.Minute),
			},
		}
		// Simulate another goroutine winning pending->ready right before MarkFailed executes.
		fs.onGet = func(string) {
			fr.mu.Lock()
			fr.rec.UploadStatus = UploadStatusReady
			fr.rec.ObjectKey = winningKey
			fr.mu.Unlock()
		}
		svc, _ := NewService(fr, fs, ServiceConfig{MaxFileSizeBytes: 1024 * 1024})
		got, err := svc.CompleteUpload(context.Background(), sc, mediaID)
		if err != nil {
			t.Fatalf("expected idempotent return of winning ready record, got %v", err)
		}
		if got.ObjectKey != winningKey || got.UploadStatus != UploadStatusReady {
			t.Fatalf("unexpected returned record: %+v", got)
		}
		if len(fs.deletedKeys) != 0 {
			t.Fatalf("losing failed caller MUST NOT delete any object, deleted=%v", fs.deletedKeys)
		}
		if _, ok := fs.objs[winningKey]; !ok {
			t.Fatal("winning ready object must remain intact")
		}
	})

	t.Run("verification concurrency semaphore returns ErrBusy when saturated", func(t *testing.T) {
		fs := newFakeStore()
		started := make(chan struct{})
		release := make(chan struct{})
		fs.objs[stagingKey] = fakeObject{data: pngBytes, contentType: "image/png", etag: "etag-1"}
		fs.onHead = func(string) {
			select {
			case <-started:
			default:
				close(started)
			}
			<-release
		}
		fr := &fakeRepo{rec: Media{
			ID: mediaID, TenantID: sc.TenantID, StoreID: sc.StoreID,
			ObjectKey: finalKey, StagingObjectKey: stagingKey,
			MimeType: "image/png", FileSizeBytes: int64(len(pngBytes)),
			UploadStatus: UploadStatusPending, ExpiresAt: time.Now().Add(time.Minute),
		}}
		svc, _ := NewService(fr, fs, ServiceConfig{
			MaxFileSizeBytes:          1024 * 1024,
			MaxConcurrentVerification: 1,
			VerifyAcquireTimeout:      50 * time.Millisecond,
		})
		done := make(chan struct{})
		go func() {
			_, _ = svc.CompleteUpload(context.Background(), sc, mediaID)
			close(done)
		}()
		<-started
		_, err := svc.CompleteUpload(context.Background(), sc, mediaID)
		close(release)
		<-done
		if !errors.Is(err, ErrBusy) {
			t.Fatalf("expected ErrBusy when semaphore saturated, got %v", err)
		}
	})
}
