package upload

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"path/filepath"
	"strings"

	"golang.org/x/image/webp"
)

const (
	// DefaultMaxImageSize is 5 MiB.
	DefaultMaxImageSize int64 = 5 * 1024 * 1024
	// DefaultMaxDimension limits image width/height to mitigate decompression bombs.
	DefaultMaxDimension = 4096
	// DefaultMaxPixels limits total decoded pixels (4096 * 4096).
	DefaultMaxPixels = 16_000_000
)

var (
	ErrEmptyFile            = errors.New("image file is empty")
	ErrFileTooLarge         = errors.New("image file exceeds maximum allowed size")
	ErrUnsupportedExtension = errors.New("unsupported file extension; allowed: jpg, jpeg, png, webp")
	ErrInvalidImageType     = errors.New("file content is not a valid jpeg, png, or webp image")
	ErrInvalidImageData     = errors.New("corrupted or malformed image payload")
	ErrImageDimensions      = errors.New("image dimensions exceed allowed limits")
)

// ImageOptions configures image validation bounds.
type ImageOptions struct {
	MaxSizeBytes int64
	MaxDimension int
	MaxPixels    int
}

// ValidatedImage contains sanitized image bytes and canonical metadata safe to write to disk.
type ValidatedImage struct {
	ContentType string
	Extension   string
	Width       int
	Height      int
	Data        []byte
}

// ValidateMultipartImage reads and validates an uploaded multipart image against
// extension spoofing, MIME spoofing, path traversal, decompression bombs, and polyglot payloads.
func ValidateMultipartImage(header *multipart.FileHeader, opts *ImageOptions) (*ValidatedImage, error) {
	if header == nil {
		return nil, ErrEmptyFile
	}

	cfg := normalizeOptions(opts)
	if header.Size > cfg.MaxSizeBytes {
		return nil, fmt.Errorf("%w (max %d bytes)", ErrFileTooLarge, cfg.MaxSizeBytes)
	}

	ext := strings.ToLower(filepath.Ext(filepath.Base(header.Filename)))
	if !isAllowedExtension(ext) {
		return nil, ErrUnsupportedExtension
	}

	file, err := header.Open()
	if err != nil {
		return nil, fmt.Errorf("open uploaded file: %w", err)
	}
	defer file.Close()

	raw, err := io.ReadAll(io.LimitReader(file, cfg.MaxSizeBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read uploaded file: %w", err)
	}

	return ValidateImageBytes(raw, ext, &cfg)
}

// ValidateImageBytes validates raw image bytes and returns sanitized image bytes.
func ValidateImageBytes(raw []byte, claimedExt string, opts *ImageOptions) (*ValidatedImage, error) {
	cfg := normalizeOptions(opts)

	if len(raw) == 0 {
		return nil, ErrEmptyFile
	}
	if int64(len(raw)) > cfg.MaxSizeBytes {
		return nil, fmt.Errorf("%w (max %d bytes)", ErrFileTooLarge, cfg.MaxSizeBytes)
	}

	if claimedExt != "" && !isAllowedExtension(strings.ToLower(claimedExt)) {
		return nil, ErrUnsupportedExtension
	}

	detectedType := http.DetectContentType(raw)
	switch detectedType {
	case "image/jpeg":
		if claimedExt != "" && claimedExt != ".jpg" && claimedExt != ".jpeg" {
			return nil, ErrInvalidImageType
		}
		return validateAndSanitizeJPEG(raw, cfg)
	case "image/png":
		if claimedExt != "" && claimedExt != ".png" {
			return nil, ErrInvalidImageType
		}
		return validateAndSanitizePNG(raw, cfg)
	case "image/webp":
		if claimedExt != "" && claimedExt != ".webp" {
			return nil, ErrInvalidImageType
		}
		return validateWebP(raw, cfg)
	default:
		return nil, ErrInvalidImageType
	}
}

func validateAndSanitizeJPEG(raw []byte, cfg ImageOptions) (*ValidatedImage, error) {
	imgCfg, err := jpeg.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidImageData, err)
	}
	if err := checkDimensions(imgCfg, cfg); err != nil {
		return nil, err
	}

	img, err := jpeg.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidImageData, err)
	}

	// Re-encoding strips EXIF metadata and any trailing polyglot bytes.
	var sanitized bytes.Buffer
	if err := jpeg.Encode(&sanitized, img, &jpeg.Options{Quality: 90}); err != nil {
		return nil, fmt.Errorf("re-encode jpeg: %w", err)
	}

	return &ValidatedImage{
		ContentType: "image/jpeg",
		Extension:   ".jpg",
		Width:       imgCfg.Width,
		Height:      imgCfg.Height,
		Data:        sanitized.Bytes(),
	}, nil
}

func validateAndSanitizePNG(raw []byte, cfg ImageOptions) (*ValidatedImage, error) {
	imgCfg, err := png.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidImageData, err)
	}
	if err := checkDimensions(imgCfg, cfg); err != nil {
		return nil, err
	}

	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidImageData, err)
	}

	// Re-encoding strips ancillary/polyglot chunks.
	var sanitized bytes.Buffer
	if err := png.Encode(&sanitized, img); err != nil {
		return nil, fmt.Errorf("re-encode png: %w", err)
	}

	return &ValidatedImage{
		ContentType: "image/png",
		Extension:   ".png",
		Width:       imgCfg.Width,
		Height:      imgCfg.Height,
		Data:        sanitized.Bytes(),
	}, nil
}

func validateWebP(raw []byte, cfg ImageOptions) (*ValidatedImage, error) {
	// Enforce exact RIFF container bounds to reject trailing appended payloads.
	if len(raw) < 12 || string(raw[:4]) != "RIFF" || string(raw[8:12]) != "WEBP" {
		return nil, ErrInvalidImageType
	}
	riffPayloadSize := binary.LittleEndian.Uint32(raw[4:8])
	if uint64(riffPayloadSize)+8 != uint64(len(raw)) {
		return nil, ErrInvalidImageData
	}

	imgCfg, err := webp.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidImageData, err)
	}
	if err := checkDimensions(imgCfg, cfg); err != nil {
		return nil, err
	}

	if _, err := webp.Decode(bytes.NewReader(raw)); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidImageData, err)
	}

	out := make([]byte, len(raw))
	copy(out, raw)

	return &ValidatedImage{
		ContentType: "image/webp",
		Extension:   ".webp",
		Width:       imgCfg.Width,
		Height:      imgCfg.Height,
		Data:        out,
	}, nil
}

func checkDimensions(imgCfg image.Config, cfg ImageOptions) error {
	if imgCfg.Width <= 0 || imgCfg.Height <= 0 {
		return ErrInvalidImageData
	}
	if imgCfg.Width > cfg.MaxDimension || imgCfg.Height > cfg.MaxDimension {
		return ErrImageDimensions
	}
	if int64(imgCfg.Width)*int64(imgCfg.Height) > int64(cfg.MaxPixels) {
		return ErrImageDimensions
	}
	return nil
}

func isAllowedExtension(ext string) bool {
	switch ext {
	case ".jpg", ".jpeg", ".png", ".webp":
		return true
	default:
		return false
	}
}

func normalizeOptions(opts *ImageOptions) ImageOptions {
	cfg := ImageOptions{
		MaxSizeBytes: DefaultMaxImageSize,
		MaxDimension: DefaultMaxDimension,
		MaxPixels:    DefaultMaxPixels,
	}
	if opts == nil {
		return cfg
	}
	if opts.MaxSizeBytes > 0 {
		cfg.MaxSizeBytes = opts.MaxSizeBytes
	}
	if opts.MaxDimension > 0 {
		cfg.MaxDimension = opts.MaxDimension
	}
	if opts.MaxPixels > 0 {
		cfg.MaxPixels = opts.MaxPixels
	}
	return cfg
}
