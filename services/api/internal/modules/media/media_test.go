package media

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func makeValidPNGBytes(w, h int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	img.Set(0, 0, color.RGBA{R: 255, G: 0, B: 0, A: 255})
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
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
	if key := BuildObjectKey("t1", "s1", "m1", ".png"); key != "tenants/t1/stores/s1/media/m1.png" {
		t.Fatalf("BuildObjectKey() = %q", key)
	}
}

func TestInspectUploadedImage(t *testing.T) {
	pngBytes := makeValidPNGBytes(32, 24)
	w, h, err := InspectUploadedImage(pngBytes, "image/png")
	if err != nil || w != 32 || h != 24 {
		t.Fatalf("InspectUploadedImage valid PNG = (%d, %d, %v)", w, h, err)
	}

	// Spoofed MIME type (PNG bytes pretending to be JPEG)
	if _, _, err := InspectUploadedImage(pngBytes, "image/jpeg"); !errors.Is(err, ErrInvalidContent) {
		t.Fatalf("expected ErrInvalidContent for mismatched MIME, got %v", err)
	}

	// Malicious HTML/SVG payload pretending to be PNG
	if _, _, err := InspectUploadedImage([]byte("<svg onload=alert(1)></svg>"), "image/png"); !errors.Is(err, ErrInvalidContent) {
		t.Fatalf("expected ErrInvalidContent for non-image payload, got %v", err)
	}
}
