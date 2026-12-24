package media

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"math"

	"github.com/deepteams/webp"
	"golang.org/x/image/draw"
)

const (
	// DefaultWebPQuality provides a strong balance between file size and visual fidelity.
	DefaultWebPQuality = 82
	// defaultWebPEncodeMethod matches libwebp's balanced default effort (0=fastest..6=smallest).
	defaultWebPEncodeMethod = 4
	optimizedVariantMIME    = "image/webp"
)

// VariantProfile defines one responsive WebP output tier.
type VariantProfile struct {
	Name     string
	MaxWidth int
}

var defaultVariantProfiles = []VariantProfile{
	{Name: "thumbnail", MaxWidth: 160},
	{Name: "small", MaxWidth: 400},
	{Name: "medium", MaxWidth: 800},
	{Name: "large", MaxWidth: 1200},
	{Name: "xlarge", MaxWidth: 1600},
}

// DefaultVariantProfiles returns a copy of the responsive image variant definitions.
func DefaultVariantProfiles() []VariantProfile {
	out := make([]VariantProfile, len(defaultVariantProfiles))
	copy(out, defaultVariantProfiles)
	return out
}

// OptimizationOptions tunes server-side WebP variant generation.
type OptimizationOptions struct {
	Enabled  bool
	Quality  int
	Profiles []VariantProfile
}

// DefaultOptimizationOptions returns safe production defaults for variant generation.
func DefaultOptimizationOptions() OptimizationOptions {
	return OptimizationOptions{
		Enabled:  true,
		Quality:  DefaultWebPQuality,
		Profiles: DefaultVariantProfiles(),
	}
}

func (o OptimizationOptions) normalized() OptimizationOptions {
	if o.Quality < 1 || o.Quality > 100 {
		o.Quality = DefaultWebPQuality
	}
	if len(o.Profiles) == 0 {
		o.Profiles = DefaultVariantProfiles()
	}
	return o
}

// GeneratedVariant holds one encoded, metadata-stripped responsive WebP variant ready to upload.
type GeneratedVariant struct {
	Name           string
	MimeType       string
	Width          int
	Height         int
	Data           []byte
	VerifiedSHA256 string
}

// BuildVariantObjectKey generates an immutable server-controlled key for one promoted variant.
// Clients never receive presigned PUT URLs for variant paths.
func BuildVariantObjectKey(tenantID, storeID, mediaID, promotionID, variantName string) string {
	return fmt.Sprintf("tenants/%s/stores/%s/media/%s/variants/%s/%s.webp", tenantID, storeID, mediaID, promotionID, variantName)
}

// GenerateResponsiveVariants decodes already-validated static image bytes (JPEG, PNG, WebP),
// normalizes EXIF orientation, strips all metadata, preserves transparency, and encodes
// aspect-ratio-preserving responsive WebP variants without upscaling or emitting duplicate sizes.
//
// GIFs (static or animated) are intentionally skipped so animations are never flattened.
func GenerateResponsiveVariants(data []byte, sourceMime string, opts OptimizationOptions) ([]GeneratedVariant, error) {
	opts = opts.normalized()
	if !opts.Enabled || sourceMime == "image/gif" {
		return nil, nil
	}

	var src image.Image
	var err error
	orientation := 1

	switch sourceMime {
	case "image/jpeg":
		src, err = jpeg.Decode(bytes.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("%w: failed to decode JPEG for optimization", ErrInvalidContent)
		}
		orientation = readJPEGEXIFOrientation(data)
	case "image/png":
		src, err = png.Decode(bytes.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("%w: failed to decode PNG for optimization", ErrInvalidContent)
		}
	case "image/webp":
		src, err = webp.Decode(bytes.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("%w: failed to decode WebP for optimization", ErrInvalidContent)
		}
	default:
		return nil, nil
	}

	if orientation > 1 {
		src = applyEXIFOrientation(src, orientation)
	}

	bounds := src.Bounds()
	srcW, srcH := bounds.Dx(), bounds.Dy()
	if srcW <= 0 || srcH <= 0 {
		return nil, fmt.Errorf("%w: invalid source dimensions for optimization", ErrInvalidContent)
	}

	hasAlpha := imageHasAlpha(src)
	type dimKey struct{ w, h int }
	emitted := make(map[dimKey]struct{}, len(opts.Profiles))
	variants := make([]GeneratedVariant, 0, len(opts.Profiles))

	for _, profile := range opts.Profiles {
		if profile.MaxWidth <= 0 || profile.Name == "" {
			continue
		}
		targetW := profile.MaxWidth
		if targetW > srcW {
			targetW = srcW // Never upscale.
		}
		targetH := srcH
		if targetW < srcW {
			targetH = int(math.Round(float64(srcH) * float64(targetW) / float64(srcW)))
			if targetH < 1 {
				targetH = 1
			}
		}

		dk := dimKey{w: targetW, h: targetH}
		if _, dup := emitted[dk]; dup {
			continue // Avoid redundant identical-dimension variants.
		}
		emitted[dk] = struct{}{}

		var target image.Image
		if targetW == srcW && targetH == srcH {
			target = normalizeImageSurface(src, hasAlpha)
		} else {
			target = resizeImage(src, targetW, targetH, hasAlpha)
		}

		var buf bytes.Buffer
		encOpts := webp.DefaultOptions()
		encOpts.Lossless = false
		encOpts.Quality = float32(opts.Quality)
		encOpts.Method = defaultWebPEncodeMethod
		// Explicitly omit all metadata chunks (ICC, EXIF, XMP) on generated variants.
		encOpts.ICC = nil
		encOpts.EXIF = nil
		encOpts.XMP = nil
		if err := webp.Encode(&buf, target, encOpts); err != nil {
			return nil, fmt.Errorf("media: encode %s webp variant: %w", profile.Name, err)
		}
		encoded := buf.Bytes()
		if len(encoded) == 0 {
			return nil, fmt.Errorf("media: encoded %s webp variant is empty", profile.Name)
		}
		sum := sha256.Sum256(encoded)

		variants = append(variants, GeneratedVariant{
			Name:           profile.Name,
			MimeType:       optimizedVariantMIME,
			Width:          targetW,
			Height:         targetH,
			Data:           encoded,
			VerifiedSHA256: hex.EncodeToString(sum[:]),
		})
	}

	return variants, nil
}

func resizeImage(src image.Image, dstW, dstH int, hasAlpha bool) image.Image {
	dstRect := image.Rect(0, 0, dstW, dstH)
	if hasAlpha {
		dst := image.NewNRGBA(dstRect)
		draw.CatmullRom.Scale(dst, dstRect, src, src.Bounds(), draw.Over, nil)
		return dst
	}
	dst := image.NewRGBA(dstRect)
	draw.CatmullRom.Scale(dst, dstRect, src, src.Bounds(), draw.Src, nil)
	return dst
}

func normalizeImageSurface(src image.Image, hasAlpha bool) image.Image {
	b := src.Bounds()
	dstRect := image.Rect(0, 0, b.Dx(), b.Dy())
	if hasAlpha {
		dst := image.NewNRGBA(dstRect)
		draw.Draw(dst, dstRect, src, b.Min, draw.Src)
		return dst
	}
	dst := image.NewRGBA(dstRect)
	draw.Draw(dst, dstRect, src, b.Min, draw.Src)
	return dst
}

func imageHasAlpha(img image.Image) bool {
	if op, ok := img.(interface{ Opaque() bool }); ok {
		return !op.Opaque()
	}
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			_, _, _, a := img.At(x, y).RGBA()
			if a != 0xFFFF {
				return true
			}
		}
	}
	return false
}

// readJPEGEXIFOrientation scans JPEG APP1 Exif segments for TIFF IFD0 Orientation tag (0x0112).
// Returns 1 (normal) if EXIF is absent or malformed so valid JPEGs never fail optimization.
func readJPEGEXIFOrientation(data []byte) int {
	if len(data) < 4 || data[0] != 0xFF || data[1] != 0xD8 {
		return 1
	}
	i := 2
	for i < len(data) {
		if data[i] != 0xFF {
			return 1
		}
		for i < len(data) && data[i] == 0xFF {
			i++
		}
		if i >= len(data) {
			return 1
		}
		marker := data[i]
		i++
		if marker == 0xDA || marker == 0xD9 { // SOS or EOI
			return 1
		}
		if marker == 0x01 || (marker >= 0xD0 && marker <= 0xD7) {
			continue
		}
		if i+2 > len(data) {
			return 1
		}
		segLen := int(binary.BigEndian.Uint16(data[i : i+2]))
		if segLen < 2 || i+segLen > len(data) {
			return 1
		}
		segData := data[i+2 : i+segLen]
		i += segLen

		if marker == 0xE1 && len(segData) >= 14 && string(segData[:6]) == "Exif\x00\x00" {
			if ori := parseTIFFOrientation(segData[6:]); ori >= 1 && ori <= 8 {
				return ori
			}
			return 1
		}
	}
	return 1
}

func parseTIFFOrientation(tiff []byte) int {
	if len(tiff) < 8 {
		return 1
	}
	var bo binary.ByteOrder
	switch string(tiff[:2]) {
	case "II":
		bo = binary.LittleEndian
	case "MM":
		bo = binary.BigEndian
	default:
		return 1
	}
	if bo.Uint16(tiff[2:4]) != 0x002A {
		return 1
	}
	ifdOff := uint64(bo.Uint32(tiff[4:8]))
	if ifdOff+2 > uint64(len(tiff)) {
		return 1
	}
	count := uint64(bo.Uint16(tiff[ifdOff : ifdOff+2]))
	// Bound IFD entry count conservatively to prevent wasted work on crafted segments.
	if count > 256 {
		count = 256
	}
	pos := ifdOff + 2
	for e := uint64(0); e < count; e++ {
		if pos+12 > uint64(len(tiff)) {
			return 1
		}
		tag := bo.Uint16(tiff[pos : pos+2])
		typ := bo.Uint16(tiff[pos+2 : pos+4])
		valCount := bo.Uint32(tiff[pos+4 : pos+8])
		if tag == 0x0112 && typ == 3 && valCount == 1 {
			ori := int(bo.Uint16(tiff[pos+8 : pos+10]))
			if ori >= 1 && ori <= 8 {
				return ori
			}
			return 1
		}
		pos += 12
	}
	return 1
}

func applyEXIFOrientation(src image.Image, orientation int) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	hasAlpha := imageHasAlpha(src)

	swapDims := orientation >= 5 && orientation <= 8
	dstW, dstH := w, h
	if swapDims {
		dstW, dstH = h, w
	}
	dstRect := image.Rect(0, 0, dstW, dstH)

	var setPixel func(dx, dy int, srcX, srcY int)
	var out image.Image
	if hasAlpha {
		dst := image.NewNRGBA(dstRect)
		out = dst
		setPixel = func(dx, dy, sx, sy int) { dst.Set(dx, dy, src.At(sx, sy)) }
	} else {
		dst := image.NewRGBA(dstRect)
		out = dst
		setPixel = func(dx, dy, sx, sy int) { dst.Set(dx, dy, src.At(sx, sy)) }
	}

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			sx, sy := b.Min.X+x, b.Min.Y+y
			var dx, dy int
			switch orientation {
			case 2: // flip horizontal
				dx, dy = w-1-x, y
			case 3: // rotate 180
				dx, dy = w-1-x, h-1-y
			case 4: // flip vertical
				dx, dy = x, h-1-y
			case 5: // transpose
				dx, dy = y, x
			case 6: // rotate 90 CW
				dx, dy = h-1-y, x
			case 7: // transverse
				dx, dy = h-1-y, w-1-x
			case 8: // rotate 270 CW
				dx, dy = y, w-1-x
			default:
				dx, dy = x, y
			}
			setPixel(dx, dy, sx, sy)
		}
	}
	return out
}
