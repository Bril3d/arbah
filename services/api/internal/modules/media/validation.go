package media

import (
	"bytes"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"net/http"
	"path"
	"strings"

	_ "golang.org/x/image/webp"
)

const (
	maxFilenameLength = 200
	maxAltTextLength  = 300
	maxImageDimension = 16384
)

var allowedMimeExtensions = map[string]string{
	"image/jpeg": ".jpg",
	"image/png":  ".png",
	"image/webp": ".webp",
	"image/gif":  ".gif",
}

// NormalizeFilename extracts the base filename and validates length and character safety.
func NormalizeFilename(raw string) (string, error) {
	cleaned := strings.ReplaceAll(strings.TrimSpace(raw), "\\", "/")
	base := strings.TrimSpace(path.Base(cleaned))
	if base == "" || base == "." || base == ".." || base == "/" {
		return "", fmt.Errorf("%w: filename is required", ErrInvalidInput)
	}
	if len([]rune(base)) > maxFilenameLength {
		return "", fmt.Errorf("%w: filename must not exceed %d characters", ErrInvalidInput, maxFilenameLength)
	}
	for _, r := range base {
		if r < 32 || r == 127 {
			return "", fmt.Errorf("%w: filename contains invalid control characters", ErrInvalidInput)
		}
	}
	return base, nil
}

// NormalizeMimeType validates that raw belongs to the strict raster image allowlist,
// returning the normalized MIME type and canonical file extension.
func NormalizeMimeType(raw string) (mimeType, ext string, err error) {
	m := strings.ToLower(strings.TrimSpace(raw))
	ext, ok := allowedMimeExtensions[m]
	if !ok {
		return "", "", fmt.Errorf("%w: mime_type must be one of image/jpeg, image/png, image/webp, image/gif", ErrInvalidInput)
	}
	return m, ext, nil
}

// NormalizeAltText trims and bounds optional alt text.
func NormalizeAltText(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if len([]rune(s)) > maxAltTextLength {
		return "", fmt.Errorf("%w: alt_text must not exceed %d characters", ErrInvalidInput, maxAltTextLength)
	}
	return s, nil
}

// NormalizeUploadStatus validates an upload status query parameter.
func NormalizeUploadStatus(raw string) (UploadStatus, error) {
	s := UploadStatus(strings.ToLower(strings.TrimSpace(raw)))
	switch s {
	case UploadStatusPending, UploadStatusReady, UploadStatusFailed:
		return s, nil
	default:
		return "", fmt.Errorf("%w: status must be pending, ready, or failed", ErrInvalidInput)
	}
}

// BuildObjectKey generates a deterministic server-owned S3 object key scoped by tenant, store, and media ID.
func BuildObjectKey(tenantID, storeID, mediaID, ext string) string {
	return fmt.Sprintf("tenants/%s/stores/%s/media/%s%s", tenantID, storeID, mediaID, ext)
}

// InspectUploadedImage verifies magic bytes match expectedMime and decodes image dimensions.
func InspectUploadedImage(data []byte, expectedMime string) (width, height int, err error) {
	if len(data) == 0 {
		return 0, 0, fmt.Errorf("%w: uploaded file is empty", ErrInvalidContent)
	}

	detected := http.DetectContentType(data)
	if detected != expectedMime {
		return 0, 0, fmt.Errorf("%w: file content type %q does not match authorized type %q", ErrInvalidContent, detected, expectedMime)
	}

	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return 0, 0, fmt.Errorf("%w: uploaded file is not a valid %s image", ErrInvalidContent, expectedMime)
	}
	if !formatMatchesMime(format, expectedMime) {
		return 0, 0, fmt.Errorf("%w: decoded image format %q does not match authorized type %q", ErrInvalidContent, format, expectedMime)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > maxImageDimension || cfg.Height > maxImageDimension {
		return 0, 0, fmt.Errorf("%w: image dimensions are invalid or exceed %dx%d", ErrInvalidContent, maxImageDimension, maxImageDimension)
	}
	return cfg.Width, cfg.Height, nil
}

func formatMatchesMime(format, mime string) bool {
	switch mime {
	case "image/jpeg":
		return format == "jpeg"
	case "image/png":
		return format == "png"
	case "image/webp":
		return format == "webp"
	case "image/gif":
		return format == "gif"
	default:
		return false
	}
}
