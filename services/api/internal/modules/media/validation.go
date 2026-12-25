package media

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
	"net/http"
	"path"
	"strings"

	"golang.org/x/image/webp"
)

const (
	maxFilenameLength = 200
	maxAltTextLength  = 300

	// DefaultMaxImageDimension bounds width and height independently before full pixel decode.
	DefaultMaxImageDimension = 8192
	// DefaultMaxImagePixels bounds width*height (16 MP ~= 64 MiB RGBA worst case per image).
	DefaultMaxImagePixels = int64(16_000_000)
	// DefaultMaxGIFFrames bounds animation frame count to mitigate CPU/memory amplification.
	DefaultMaxGIFFrames = 64
	// DefaultMaxGIFTotalPixels bounds cumulative frame pixel area across an animated GIF.
	DefaultMaxGIFTotalPixels = int64(32_000_000)

	// StagingKeyPrefix namespaces all client-writable quarantine uploads.
	StagingKeyPrefix = "staging/"
)

// ImageValidationLimits configures bounded image inspection and animation resource caps.
type ImageValidationLimits struct {
	MaxDimension      int
	MaxPixels         int64
	MaxGIFFrames      int
	MaxGIFTotalPixels int64
}

// DefaultImageValidationLimits returns production-safe image decoding bounds.
func DefaultImageValidationLimits() ImageValidationLimits {
	return ImageValidationLimits{
		MaxDimension:      DefaultMaxImageDimension,
		MaxPixels:         DefaultMaxImagePixels,
		MaxGIFFrames:      DefaultMaxGIFFrames,
		MaxGIFTotalPixels: DefaultMaxGIFTotalPixels,
	}
}

func (l ImageValidationLimits) normalized() ImageValidationLimits {
	if l.MaxDimension <= 0 {
		l.MaxDimension = DefaultMaxImageDimension
	}
	if l.MaxPixels <= 0 {
		l.MaxPixels = DefaultMaxImagePixels
	}
	if l.MaxGIFFrames <= 0 {
		l.MaxGIFFrames = DefaultMaxGIFFrames
	}
	if l.MaxGIFTotalPixels <= 0 {
		l.MaxGIFTotalPixels = DefaultMaxGIFTotalPixels
	}
	return l
}

var allowedMimeExtensions = map[string]string{
	"image/jpeg": ".jpg",
	"image/png":  ".png",
	"image/webp": ".webp",
	"image/gif":  ".gif",
}

var pngSignature = []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}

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

// NormalizeContentTypeHeader extracts the media-type portion from an HTTP Content-Type header.
func NormalizeContentTypeHeader(raw string) string {
	s := strings.TrimSpace(raw)
	if idx := strings.IndexByte(s, ';'); idx >= 0 {
		s = s[:idx]
	}
	return strings.ToLower(strings.TrimSpace(s))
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
	case UploadStatusPending, UploadStatusProcessing, UploadStatusReady, UploadStatusFailed:
		return s, nil
	default:
		return "", fmt.Errorf("%w: status must be pending, processing, ready, or failed", ErrInvalidInput)
	}
}

// BuildObjectKey generates a deterministic server-owned S3 object key scoped by tenant, store, and media ID.
func BuildObjectKey(tenantID, storeID, mediaID, ext string) string {
	return fmt.Sprintf("tenants/%s/stores/%s/media/%s%s", tenantID, storeID, mediaID, ext)
}

// BuildPromotedObjectKey generates a unique immutable final object key for one promotion attempt.
// Because clients only receive presigned URLs for StagingKeyPrefix, promoted keys cannot be overwritten by clients.
func BuildPromotedObjectKey(tenantID, storeID, mediaID, promotionID, ext string) string {
	return fmt.Sprintf("tenants/%s/stores/%s/media/%s-%s%s", tenantID, storeID, mediaID, promotionID, ext)
}

// BuildStagingObjectKey generates the private quarantine/staging object key where client uploads land.
func BuildStagingObjectKey(tenantID, storeID, mediaID, ext string) string {
	return StagingKeyPrefix + BuildObjectKey(tenantID, storeID, mediaID, ext)
}

// InspectUploadedImage validates bytes using DefaultImageValidationLimits.
func InspectUploadedImage(data []byte, expectedMime string) (width, height int, err error) {
	return InspectUploadedImageWithLimits(data, expectedMime, DefaultImageValidationLimits())
}

// InspectUploadedImageWithLimits verifies magic bytes, strict container structure (rejecting
// trailing polyglot bytes and truncation), dimension and pixel-area limits, GIF animation limits,
// and performs a full raster decode to ensure the payload is a valid image.
func InspectUploadedImageWithLimits(data []byte, expectedMime string, limits ImageValidationLimits) (width, height int, err error) {
	limits = limits.normalized()
	if len(data) == 0 {
		return 0, 0, fmt.Errorf("%w: uploaded file is empty", ErrInvalidContent)
	}

	detected := http.DetectContentType(data)
	if detected != expectedMime {
		return 0, 0, fmt.Errorf("%w: file content type %q does not match authorized type %q", ErrInvalidContent, detected, expectedMime)
	}

	switch expectedMime {
	case "image/png":
		if err := validatePNGStructure(data); err != nil {
			return 0, 0, err
		}
	case "image/jpeg":
		if err := validateJPEGStructure(data); err != nil {
			return 0, 0, err
		}
	case "image/gif":
		if err := validateGIFStructure(data, limits); err != nil {
			return 0, 0, err
		}
	case "image/webp":
		if err := validateWebPStructure(data); err != nil {
			return 0, 0, err
		}
	default:
		return 0, 0, fmt.Errorf("%w: unsupported image mime type %q", ErrInvalidContent, expectedMime)
	}

	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return 0, 0, fmt.Errorf("%w: uploaded file is not a valid %s image", ErrInvalidContent, expectedMime)
	}
	if !formatMatchesMime(format, expectedMime) {
		return 0, 0, fmt.Errorf("%w: decoded image format %q does not match authorized type %q", ErrInvalidContent, format, expectedMime)
	}
	if err := checkImageDimensions(cfg.Width, cfg.Height, limits); err != nil {
		return 0, 0, err
	}

	// Full pixel decode verifies compressed streams are intact and not truncated/corrupted.
	switch expectedMime {
	case "image/png":
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			return 0, 0, fmt.Errorf("%w: PNG image data is invalid or truncated", ErrInvalidContent)
		}
		if err := checkDecodedBounds(img.Bounds(), cfg.Width, cfg.Height); err != nil {
			return 0, 0, err
		}
	case "image/jpeg":
		img, err := jpeg.Decode(bytes.NewReader(data))
		if err != nil {
			return 0, 0, fmt.Errorf("%w: JPEG image data is invalid or truncated", ErrInvalidContent)
		}
		if err := checkDecodedBounds(img.Bounds(), cfg.Width, cfg.Height); err != nil {
			return 0, 0, err
		}
	case "image/webp":
		img, err := webp.Decode(bytes.NewReader(data))
		if err != nil {
			return 0, 0, fmt.Errorf("%w: WebP image data is invalid or truncated", ErrInvalidContent)
		}
		if err := checkDecodedBounds(img.Bounds(), cfg.Width, cfg.Height); err != nil {
			return 0, 0, err
		}
	case "image/gif":
		anim, err := gif.DecodeAll(bytes.NewReader(data))
		if err != nil {
			return 0, 0, fmt.Errorf("%w: GIF image data is invalid or truncated", ErrInvalidContent)
		}
		if len(anim.Image) == 0 || len(anim.Image) > limits.MaxGIFFrames {
			return 0, 0, fmt.Errorf("%w: GIF frame count (%d) exceeds limit (%d)", ErrInvalidContent, len(anim.Image), limits.MaxGIFFrames)
		}
		if err := checkImageDimensions(anim.Config.Width, anim.Config.Height, limits); err != nil {
			return 0, 0, err
		}
		var totalPixels int64
		for _, frame := range anim.Image {
			b := frame.Bounds()
			if b.Dx() <= 0 || b.Dy() <= 0 {
				return 0, 0, fmt.Errorf("%w: GIF contains empty frame", ErrInvalidContent)
			}
			totalPixels += int64(b.Dx()) * int64(b.Dy())
			if totalPixels > limits.MaxGIFTotalPixels {
				return 0, 0, fmt.Errorf("%w: GIF total decoded pixel area exceeds limit (%d)", ErrInvalidContent, limits.MaxGIFTotalPixels)
			}
		}
	}

	return cfg.Width, cfg.Height, nil
}

func checkImageDimensions(w, h int, limits ImageValidationLimits) error {
	if w <= 0 || h <= 0 || w > limits.MaxDimension || h > limits.MaxDimension {
		return fmt.Errorf("%w: image dimensions (%dx%d) are invalid or exceed %dx%d", ErrInvalidContent, w, h, limits.MaxDimension, limits.MaxDimension)
	}
	pixels := int64(w) * int64(h)
	if pixels <= 0 || pixels > limits.MaxPixels {
		return fmt.Errorf("%w: image pixel area (%d) exceeds limit (%d)", ErrInvalidContent, pixels, limits.MaxPixels)
	}
	return nil
}

func checkDecodedBounds(b image.Rectangle, cfgW, cfgH int) error {
	if b.Dx() != cfgW || b.Dy() != cfgH || b.Dx() <= 0 || b.Dy() <= 0 {
		return fmt.Errorf("%w: decoded image dimensions do not match header", ErrInvalidContent)
	}
	return nil
}

// validatePNGStructure verifies chunk CRCs, rejects APNG (acTL), requires IHDR first and
// enforces IEND exactly at EOF to reject trailing polyglot payloads and truncated streams.
func validatePNGStructure(data []byte) error {
	if len(data) < len(pngSignature)+12 || !bytes.Equal(data[:8], pngSignature) {
		return fmt.Errorf("%w: invalid PNG signature", ErrInvalidContent)
	}
	offset := 8
	chunkIndex := 0
	for {
		if offset+8 > len(data) {
			return fmt.Errorf("%w: truncated PNG chunk header", ErrInvalidContent)
		}
		chunkLen := int64(binary.BigEndian.Uint32(data[offset : offset+4]))
		chunkType := data[offset+4 : offset+8]
		offset += 8
		if chunkLen < 0 || int64(offset)+chunkLen+4 > int64(len(data)) {
			return fmt.Errorf("%w: truncated PNG chunk payload", ErrInvalidContent)
		}
		for _, ch := range chunkType {
			if !((ch >= 'A' && ch <= 'Z') || (ch >= 'a' && ch <= 'z')) {
				return fmt.Errorf("%w: invalid PNG chunk type", ErrInvalidContent)
			}
		}
		payload := data[offset : offset+int(chunkLen)]
		offset += int(chunkLen)
		wantCRC := binary.BigEndian.Uint32(data[offset : offset+4])
		offset += 4

		h := crc32.NewIEEE()
		_, _ = h.Write(chunkType)
		_, _ = h.Write(payload)
		if h.Sum32() != wantCRC {
			return fmt.Errorf("%w: PNG chunk CRC mismatch", ErrInvalidContent)
		}

		typeStr := string(chunkType)
		if chunkIndex == 0 && (typeStr != "IHDR" || chunkLen != 13) {
			return fmt.Errorf("%w: PNG must begin with valid IHDR chunk", ErrInvalidContent)
		}
		if typeStr == "acTL" {
			return fmt.Errorf("%w: animated PNG images are not supported", ErrInvalidContent)
		}
		if typeStr == "IEND" {
			if chunkLen != 0 {
				return fmt.Errorf("%w: invalid PNG IEND chunk", ErrInvalidContent)
			}
			if offset != len(data) {
				return fmt.Errorf("%w: PNG contains unexpected trailing data after IEND", ErrInvalidContent)
			}
			return nil
		}
		chunkIndex++
	}
}

// validateJPEGStructure walks JPEG markers through entropy-coded scan(s) until EOI (0xFFD9)
// and rejects missing EOI (truncation) or trailing bytes after EOI (polyglots).
func validateJPEGStructure(data []byte) error {
	if len(data) < 4 || data[0] != 0xFF || data[1] != 0xD8 {
		return fmt.Errorf("%w: invalid JPEG signature", ErrInvalidContent)
	}
	i := 2
	sawSOS := false
	for {
		if i >= len(data) {
			return fmt.Errorf("%w: truncated JPEG stream before EOI", ErrInvalidContent)
		}
		if data[i] != 0xFF {
			return fmt.Errorf("%w: malformed JPEG marker alignment", ErrInvalidContent)
		}
		for i < len(data) && data[i] == 0xFF {
			i++
		}
		if i >= len(data) {
			return fmt.Errorf("%w: truncated JPEG marker", ErrInvalidContent)
		}
		marker := data[i]
		i++

		switch {
		case marker == 0xD9: // EOI
			if !sawSOS {
				return fmt.Errorf("%w: JPEG ended without image scan data", ErrInvalidContent)
			}
			if i != len(data) {
				return fmt.Errorf("%w: JPEG contains unexpected trailing data after EOI", ErrInvalidContent)
			}
			return nil
		case marker == 0x00 || (marker >= 0xD0 && marker <= 0xD7) || marker == 0x01:
			continue
		case marker == 0xD8:
			return fmt.Errorf("%w: unexpected nested JPEG SOI marker", ErrInvalidContent)
		}

		if i+2 > len(data) {
			return fmt.Errorf("%w: truncated JPEG segment length", ErrInvalidContent)
		}
		segLen := int(binary.BigEndian.Uint16(data[i : i+2]))
		if segLen < 2 || i+segLen > len(data) {
			return fmt.Errorf("%w: invalid JPEG segment length", ErrInvalidContent)
		}
		i += segLen

		if marker == 0xDA { // SOS: scan entropy-coded data until next non-stuffed, non-restart marker.
			sawSOS = true
			for i < len(data) {
				if data[i] != 0xFF {
					i++
					continue
				}
				j := i + 1
				for j < len(data) && data[j] == 0xFF {
					j++
				}
				if j >= len(data) {
					return fmt.Errorf("%w: truncated JPEG entropy stream", ErrInvalidContent)
				}
				next := data[j]
				if next == 0x00 || (next >= 0xD0 && next <= 0xD7) {
					i = j + 1
					continue
				}
				// Position i at the 0xFF preceding the next marker.
				i = j - 1
				break
			}
		}
	}
}

// validateGIFStructure parses GIF87a/89a blocks strictly BEFORE gif.DecodeAll so frame-count,
// total pixel-area, truncation, and trailing polyglot checks run with O(1) memory overhead.
func validateGIFStructure(data []byte, limits ImageValidationLimits) error {
	if len(data) < 14 {
		return fmt.Errorf("%w: truncated GIF header", ErrInvalidContent)
	}
	header := string(data[:6])
	if header != "GIF87a" && header != "GIF89a" {
		return fmt.Errorf("%w: invalid GIF header", ErrInvalidContent)
	}
	logicalW := int(binary.LittleEndian.Uint16(data[6:8]))
	logicalH := int(binary.LittleEndian.Uint16(data[8:10]))
	if err := checkImageDimensions(logicalW, logicalH, limits); err != nil {
		return err
	}

	packed := data[10]
	i := 13
	if packed&0x80 != 0 {
		gctEntries := 1 << ((packed & 0x07) + 1)
		i += gctEntries * 3
		if i > len(data) {
			return fmt.Errorf("%w: truncated GIF global color table", ErrInvalidContent)
		}
	}

	frames := 0
	var totalPixels int64
	skipSubBlocks := func() error {
		for {
			if i >= len(data) {
				return fmt.Errorf("%w: truncated GIF data sub-block", ErrInvalidContent)
			}
			blockSize := int(data[i])
			i++
			if blockSize == 0 {
				return nil
			}
			if i+blockSize > len(data) {
				return fmt.Errorf("%w: truncated GIF sub-block payload", ErrInvalidContent)
			}
			i += blockSize
		}
	}

	for {
		if i >= len(data) {
			return fmt.Errorf("%w: truncated GIF missing trailer", ErrInvalidContent)
		}
		intro := data[i]
		i++
		switch intro {
		case 0x3B: // Trailer
			if frames == 0 {
				return fmt.Errorf("%w: GIF contains no image frames", ErrInvalidContent)
			}
			if i != len(data) {
				return fmt.Errorf("%w: GIF contains unexpected trailing data after trailer", ErrInvalidContent)
			}
			return nil
		case 0x21: // Extension block
			if i >= len(data) {
				return fmt.Errorf("%w: truncated GIF extension label", ErrInvalidContent)
			}
			i++ // extension label
			if err := skipSubBlocks(); err != nil {
				return err
			}
		case 0x2C: // Image descriptor
			if i+9 > len(data) {
				return fmt.Errorf("%w: truncated GIF image descriptor", ErrInvalidContent)
			}
			left := int(binary.LittleEndian.Uint16(data[i : i+2]))
			top := int(binary.LittleEndian.Uint16(data[i+2 : i+4]))
			w := int(binary.LittleEndian.Uint16(data[i+4 : i+6]))
			h := int(binary.LittleEndian.Uint16(data[i+6 : i+8]))
			imgPacked := data[i+8]
			i += 9

			if w <= 0 || h <= 0 || left+w > logicalW || top+h > logicalH {
				return fmt.Errorf("%w: GIF frame bounds exceed logical screen", ErrInvalidContent)
			}
			frames++
			if frames > limits.MaxGIFFrames {
				return fmt.Errorf("%w: GIF frame count exceeds limit (%d)", ErrInvalidContent, limits.MaxGIFFrames)
			}
			totalPixels += int64(w) * int64(h)
			if totalPixels > limits.MaxGIFTotalPixels {
				return fmt.Errorf("%w: GIF total decoded pixel area exceeds limit (%d)", ErrInvalidContent, limits.MaxGIFTotalPixels)
			}

			if imgPacked&0x80 != 0 {
				lctEntries := 1 << ((imgPacked & 0x07) + 1)
				i += lctEntries * 3
				if i > len(data) {
					return fmt.Errorf("%w: truncated GIF local color table", ErrInvalidContent)
				}
			}
			if i >= len(data) {
				return fmt.Errorf("%w: truncated GIF missing LZW code size", ErrInvalidContent)
			}
			lzwMin := data[i]
			i++
			if lzwMin < 2 || lzwMin > 12 {
				return fmt.Errorf("%w: invalid GIF LZW minimum code size", ErrInvalidContent)
			}
			if err := skipSubBlocks(); err != nil {
				return err
			}
		default:
			return fmt.Errorf("%w: unexpected GIF block introducer 0x%02x", ErrInvalidContent, intro)
		}
	}
}

// validateWebPStructure verifies RIFF/WEBP container size equals len(data) exactly (rejecting
// trailing polyglot bytes and truncated files) and rejects animated WebP chunks.
func validateWebPStructure(data []byte) error {
	if len(data) < 20 || string(data[:4]) != "RIFF" || string(data[8:12]) != "WEBP" {
		return fmt.Errorf("%w: invalid WebP container header", ErrInvalidContent)
	}
	riffSize := int64(binary.LittleEndian.Uint32(data[4:8]))
	if riffSize+8 != int64(len(data)) {
		return fmt.Errorf("%w: WebP container size does not match file length", ErrInvalidContent)
	}
	offset := 12
	for offset < len(data) {
		if offset+8 > len(data) {
			return fmt.Errorf("%w: truncated WebP chunk header", ErrInvalidContent)
		}
		fourCC := string(data[offset : offset+4])
		chunkSize := int64(binary.LittleEndian.Uint32(data[offset+4 : offset+8]))
		offset += 8
		padded := chunkSize
		if padded%2 == 1 {
			padded++
		}
		if chunkSize < 0 || int64(offset)+padded > int64(len(data)) {
			return fmt.Errorf("%w: truncated WebP chunk payload", ErrInvalidContent)
		}
		if fourCC == "ANIM" || fourCC == "ANMF" {
			return fmt.Errorf("%w: animated WebP images are not supported", ErrInvalidContent)
		}
		offset += int(padded)
	}
	return nil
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
