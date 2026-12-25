package media

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Bril3d/arbah/services/api/internal/middleware"
	"github.com/Bril3d/arbah/services/api/internal/platform/storage"
	"github.com/deepteams/webp"
)

// makeGradientPhotoImage produces a realistic smooth gradient + geometric texture fixture
// so lossy JPEG/WebP and lossless PNG measurements reflect real ecommerce photography better than flat solid fills.
func makeGradientPhotoImage(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			fx := float64(x) / float64(w)
			fy := float64(y) / float64(h)
			wave := 0.5 + 0.5*math.Sin(fx*18.0)*math.Cos(fy*14.0)
			r := uint8(30 + 180*fx + 35*wave)
			g := uint8(40 + 140*fy + 45*(1-wave))
			b := uint8(60 + 120*(1-fx*fy) + 30*wave)
			img.SetRGBA(x, y, color.RGBA{R: r, G: g, B: b, A: 255})
		}
	}
	return img
}

func makeTransparentPNGBytes(w, h int) []byte {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			dx := float64(x) - float64(w)/2
			dy := float64(y) - float64(h)/2
			if dx*dx+dy*dy <= float64(min(w, h)*min(w, h))/9 {
				img.SetNRGBA(x, y, color.NRGBA{R: 25, G: 135, B: 84, A: 255})
			} else {
				img.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 0, A: 0})
			}
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

// injectJPEGEXIFOrientation inserts an APP1 Exif segment carrying TIFF orientation tag 0x0112 (little-endian).
func injectJPEGEXIFOrientation(jpg []byte, orientation uint16) []byte {
	var tiff bytes.Buffer
	tiff.WriteString("II")
	_ = binary.Write(&tiff, binary.LittleEndian, uint16(0x002A))
	_ = binary.Write(&tiff, binary.LittleEndian, uint32(8))
	_ = binary.Write(&tiff, binary.LittleEndian, uint16(1))      // 1 IFD entry
	_ = binary.Write(&tiff, binary.LittleEndian, uint16(0x0112)) // Orientation
	_ = binary.Write(&tiff, binary.LittleEndian, uint16(3))      // SHORT
	_ = binary.Write(&tiff, binary.LittleEndian, uint32(1))      // count=1
	_ = binary.Write(&tiff, binary.LittleEndian, orientation)
	_ = binary.Write(&tiff, binary.LittleEndian, uint16(0)) // pad
	_ = binary.Write(&tiff, binary.LittleEndian, uint32(0)) // next IFD=0

	payload := append([]byte("Exif\x00\x00"), tiff.Bytes()...)
	segLen := uint16(len(payload) + 2)

	var out bytes.Buffer
	out.Write(jpg[:2]) // SOI
	out.Write([]byte{0xFF, 0xE1})
	_ = binary.Write(&out, binary.BigEndian, segLen)
	out.Write(payload)
	out.Write(jpg[2:])
	return out.Bytes()
}

func webpContainsMetadataChunk(data []byte) bool {
	for _, chunk := range []string{"EXIF", "ICCP", "XMP "} {
		if bytes.Contains(data, []byte(chunk)) {
			return true
		}
	}
	return false
}

func TestGenerateResponsiveVariantsFormatsAndSizes(t *testing.T) {
	// 1. Large 2000x1500 JPEG -> all 5 variants (160, 400, 800, 1200, 1600), metadata stripped, aspect preserved.
	photo := makeGradientPhotoImage(2000, 1500)
	var jpgBuf bytes.Buffer
	if err := jpeg.Encode(&jpgBuf, photo, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatalf("encode JPEG fixture: %v", err)
	}
	jpgWithExif := injectJPEGEXIFOrientation(jpgBuf.Bytes(), 1)

	vars, err := GenerateResponsiveVariants(jpgWithExif, "image/jpeg", DefaultOptimizationOptions())
	if err != nil {
		t.Fatalf("GenerateResponsiveVariants(JPEG) failed: %v", err)
	}
	wantWidths := []struct {
		name string
		w, h int
	}{
		{"thumbnail", 160, 120},
		{"small", 400, 300},
		{"medium", 800, 600},
		{"large", 1200, 900},
		{"xlarge", 1600, 1200},
	}
	if len(vars) != len(wantWidths) {
		t.Fatalf("got %d variants, want %d", len(vars), len(wantWidths))
	}
	for i, w := range wantWidths {
		v := vars[i]
		if v.Name != w.name || v.Width != w.w || v.Height != w.h || v.MimeType != "image/webp" {
			t.Fatalf("variant[%d] = (%s %dx%d %s), want (%s %dx%d image/webp)", i, v.Name, v.Width, v.Height, v.MimeType, w.name, w.w, w.h)
		}
		if webpContainsMetadataChunk(v.Data) {
			t.Fatalf("variant %s unexpectedly contains EXIF/ICC/XMP metadata chunk", v.Name)
		}
		if _, err := webp.Decode(bytes.NewReader(v.Data)); err != nil {
			t.Fatalf("variant %s is not valid decodable WebP: %v", v.Name, err)
		}
		t.Logf("JPEG 2000x1500 (%d B) -> %s %dx%d WebP (%d B)", len(jpgWithExif), v.Name, v.Width, v.Height, len(v.Data))
	}

	// 2. Small 600x400 PNG -> no upscaling, no duplicate variants (only thumbnail 160, small 400, medium 600).
	smallPhoto := makeGradientPhotoImage(600, 400)
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, smallPhoto); err != nil {
		t.Fatalf("encode PNG fixture: %v", err)
	}
	pngVars, err := GenerateResponsiveVariants(pngBuf.Bytes(), "image/png", DefaultOptimizationOptions())
	if err != nil {
		t.Fatalf("GenerateResponsiveVariants(PNG) failed: %v", err)
	}
	if len(pngVars) != 3 {
		t.Fatalf("600x400 PNG got %d variants, want 3 (no upscaling/duplicates)", len(pngVars))
	}
	if pngVars[2].Width != 600 || pngVars[2].Height != 400 {
		t.Fatalf("largest variant = %dx%d, want 600x400", pngVars[2].Width, pngVars[2].Height)
	}
	t.Logf("PNG 600x400 (%d B) -> medium 600x400 WebP (%d B)", pngBuf.Len(), len(pngVars[2].Data))

	// 3. Transparent PNG preserves alpha channel in WebP output.
	transPNG := makeTransparentPNGBytes(500, 500)
	transVars, err := GenerateResponsiveVariants(transPNG, "image/png", DefaultOptimizationOptions())
	if err != nil {
		t.Fatalf("GenerateResponsiveVariants(transparent PNG) failed: %v", err)
	}
	if len(transVars) == 0 {
		t.Fatal("expected variants for transparent PNG")
	}
	decoded, err := webp.Decode(bytes.NewReader(transVars[0].Data))
	if err != nil {
		t.Fatalf("decode transparent WebP variant: %v", err)
	}
	_, _, _, cornerAlpha := decoded.At(0, 0).RGBA()
	if cornerAlpha != 0 {
		t.Fatalf("expected transparent corner alpha=0 in WebP variant, got %d", cornerAlpha)
	}
	t.Logf("Transparent PNG 500x500 (%d B) -> small 400x400 WebP (%d B)", len(transPNG), len(transVars[1].Data))

	// 4. WebP re-encoding produces stripped WebP variants.
	srcWebP := vars[len(vars)-1].Data // 1600x1200 WebP
	reVars, err := GenerateResponsiveVariants(srcWebP, "image/webp", DefaultOptimizationOptions())
	if err != nil {
		t.Fatalf("GenerateResponsiveVariants(WebP) failed: %v", err)
	}
	if len(reVars) != 5 || reVars[4].Width != 1600 {
		t.Fatalf("unexpected WebP re-encode variants: count=%d last=%dx%d", len(reVars), reVars[len(reVars)-1].Width, reVars[len(reVars)-1].Height)
	}

	// 5. EXIF Orientation=6 (rotate 90 CW) swaps visual dimensions (600x300 -> 300x600) and strips EXIF.
	rect := image.NewRGBA(image.Rect(0, 0, 600, 300))
	for y := 0; y < 300; y++ {
		for x := 0; x < 600; x++ {
			rect.SetRGBA(x, y, color.RGBA{R: uint8(x % 256), G: uint8(y % 256), B: 180, A: 255})
		}
	}
	var oriBuf bytes.Buffer
	_ = jpeg.Encode(&oriBuf, rect, &jpeg.Options{Quality: 85})
	oriJPG := injectJPEGEXIFOrientation(oriBuf.Bytes(), 6)
	if got := readJPEGEXIFOrientation(oriJPG); got != 6 {
		t.Fatalf("readJPEGEXIFOrientation() = %d, want 6", got)
	}
	oriVars, err := GenerateResponsiveVariants(oriJPG, "image/jpeg", DefaultOptimizationOptions())
	if err != nil {
		t.Fatalf("GenerateResponsiveVariants(oriented JPEG) failed: %v", err)
	}
	last := oriVars[len(oriVars)-1]
	if last.Width != 300 || last.Height != 600 {
		t.Fatalf("oriented variant dimensions = %dx%d, want 300x600", last.Width, last.Height)
	}
	if webpContainsMetadataChunk(last.Data) {
		t.Fatal("oriented WebP variant still contains metadata chunk")
	}

	// 6. Animated GIF is skipped (original animation preserved unchanged).
	gifBytes := makeValidGIFBytes(20, 20, 4)
	gifVars, err := GenerateResponsiveVariants(gifBytes, "image/gif", DefaultOptimizationOptions())
	if err != nil || len(gifVars) != 0 {
		t.Fatalf("expected GIF optimization skipped (nil, nil), got len=%d err=%v", len(gifVars), err)
	}

	// 7. Optimization disabled returns nil, nil.
	disabled := OptimizationOptions{Enabled: false, Quality: 80}
	disVars, err := GenerateResponsiveVariants(pngBuf.Bytes(), "image/png", disabled)
	if err != nil || len(disVars) != 0 {
		t.Fatalf("expected disabled optimization skipped, got len=%d err=%v", len(disVars), err)
	}

	// 8. Corrupted input rejected.
	if _, err := GenerateResponsiveVariants([]byte("not an image"), "image/jpeg", DefaultOptimizationOptions()); !errors.Is(err, ErrInvalidContent) {
		t.Fatalf("expected ErrInvalidContent for corrupt JPEG, got %v", err)
	}
}

func TestCompleteUploadVariantPartialFailureAndLoserCleanup(t *testing.T) {
	sc := middleware.StoreContext{
		TenantID: "11111111-1111-1111-1111-111111111111",
		StoreID:  "22222222-2222-2222-2222-222222222222",
		UserID:   "33333333-3333-3333-3333-333333333333",
	}
	mediaID := "55555555-5555-5555-5555-555555555555"
	pngBytes := makeValidPNGBytes(500, 300) // produces thumbnail, small, medium
	stagingKey := BuildStagingObjectKey(sc.TenantID, sc.StoreID, mediaID, ".png")
	finalKey := BuildObjectKey(sc.TenantID, sc.StoreID, mediaID, ".png")

	t.Run("partial variant upload failure cleans up original and uploaded variants", func(t *testing.T) {
		fs := newVariantFailStore(2) // fail on 3rd PutObject (original + 1st variant succeed, 2nd variant fails)
		fs.objs[stagingKey] = fakeObject{data: pngBytes, contentType: "image/png", etag: "e1"}
		fr := &fakeRepo{rec: Media{
			ID: mediaID, TenantID: sc.TenantID, StoreID: sc.StoreID,
			ObjectKey: finalKey, StagingObjectKey: stagingKey,
			MimeType: "image/png", FileSizeBytes: int64(len(pngBytes)),
			UploadStatus: UploadStatusPending, ExpiresAt: time.Now().Add(time.Minute),
		}}
		svc, _ := NewService(fr, fs, ServiceConfig{MaxFileSizeBytes: 1024 * 1024})
		if _, err := svc.CompleteUpload(context.Background(), sc, mediaID); err == nil {
			t.Fatal("expected error on partial variant upload failure")
		}
		if fr.rec.UploadStatus != UploadStatusPending {
			t.Fatalf("DB must stay pending on variant upload failure, got %s", fr.rec.UploadStatus)
		}
		// Only staging should remain in storage; promoted original and 1st variant must be deleted.
		if len(fs.objs) != 1 {
			t.Fatalf("expected only staging object remaining after rollback cleanup, got %d objects", len(fs.objs))
		}
		if len(fs.deletedKeys) != 2 {
			t.Fatalf("expected 2 rolled-back objects deleted, got %v", fs.deletedKeys)
		}
	})

	t.Run("losing completion deletes only its own promoted original and variants", func(t *testing.T) {
		fs := newFakeStore()
		winOrig := BuildPromotedObjectKey(sc.TenantID, sc.StoreID, mediaID, "win", ".png")
		winVar := BuildVariantObjectKey(sc.TenantID, sc.StoreID, mediaID, "win", "thumbnail")
		fs.objs[stagingKey] = fakeObject{data: pngBytes, contentType: "image/png", etag: "e1"}
		fs.objs[winOrig] = fakeObject{data: pngBytes, contentType: "image/png", etag: "ewin"}
		fs.objs[winVar] = fakeObject{data: []byte("webp-win"), contentType: "image/webp", etag: "ewinv"}

		fr := &fakeRepo{rec: Media{
			ID: mediaID, TenantID: sc.TenantID, StoreID: sc.StoreID,
			ObjectKey: winOrig, StagingObjectKey: stagingKey,
			MimeType: "image/png", FileSizeBytes: int64(len(pngBytes)),
			UploadStatus: UploadStatusReady, ExpiresAt: time.Now().Add(time.Minute),
			Variants: []MediaVariant{{Name: "thumbnail", ObjectKey: winVar, MimeType: "image/webp", Width: 160, Height: 96, FileSizeBytes: 8}},
		}}
		// Bypass initial ready short-circuit by flipping ready right after GetByID returns pending.
		firstGet := true
		repo := &raceSwitchRepo{fakeRepo: fr, onFirstGet: func() {
			if firstGet {
				firstGet = false
				fr.rec.UploadStatus = UploadStatusReady
				fr.rec.ObjectKey = winOrig
			}
		}}
		fr.rec.UploadStatus = UploadStatusPending
		svc, _ := NewService(repo, fs, ServiceConfig{MaxFileSizeBytes: 1024 * 1024})
		res, err := svc.CompleteUpload(context.Background(), sc, mediaID)
		if err != nil {
			t.Fatalf("expected idempotent return on lost race, got %v", err)
		}
		if res.ObjectKey != winOrig {
			t.Fatalf("expected winning key %q, got %q", winOrig, res.ObjectKey)
		}
		if _, ok := fs.objs[winOrig]; !ok {
			t.Fatal("winning original must NEVER be deleted by loser")
		}
		if _, ok := fs.objs[winVar]; !ok {
			t.Fatal("winning variant must NEVER be deleted by loser")
		}
		for _, dk := range fs.deletedKeys {
			if dk == winOrig || dk == winVar || strings.HasPrefix(dk, "staging/") {
				t.Fatalf("loser deleted protected key %q", dk)
			}
		}
		if len(fs.deletedKeys) != 4 { // 1 promoted original + 3 variants (160, 400, 500)
			t.Fatalf("expected loser to clean up all 4 of its own objects, got %d: %v", len(fs.deletedKeys), fs.deletedKeys)
		}
	})
}

type variantFailStore struct {
	*fakeStore
	failAfterPuts int
	puts          int
}

func newVariantFailStore(allowPuts int) *variantFailStore {
	return &variantFailStore{fakeStore: newFakeStore(), failAfterPuts: allowPuts}
}

func (s *variantFailStore) PutObject(ctx context.Context, in storage.PutObjectInput) (storage.ObjectMetadata, error) {
	s.mu.Lock()
	s.puts++
	p := s.puts
	s.mu.Unlock()
	if p > s.failAfterPuts {
		return storage.ObjectMetadata{}, errors.New("simulated variant put failure")
	}
	return s.fakeStore.PutObject(ctx, in)
}

type raceSwitchRepo struct {
	*fakeRepo
	once       sync.Once
	onFirstGet func()
}

func (r *raceSwitchRepo) GetByID(ctx context.Context, sc middleware.StoreContext, id string) (Media, error) {
	r.mu.Lock()
	rec := r.rec
	r.mu.Unlock()
	r.once.Do(r.onFirstGet)
	return rec, nil
}
