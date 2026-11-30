package upload_test

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"

	"github.com/femas66/mini-ecommerce/pkg/upload"
)

func makeValidPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	img.Set(0, 0, color.RGBA{R: 255, G: 0, B: 0, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func makeValidJPEG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	img.Set(0, 0, color.RGBA{R: 0, G: 128, B: 255, A: 255})
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatalf("encode jpeg: %v", err)
	}
	return buf.Bytes()
}

// Valid 1x1 lossy VP8 WebP image
func makeValidWebP() []byte {
	raw, _ := base64.StdEncoding.DecodeString("UklGRiQAAABXRUJQVlA4IBgAAAAwAQCdASoBAAEAAwA0JaQAA3AA/vuUAAA=")
	return raw
}

func TestValidateImageBytesSupportedFormats(t *testing.T) {
	pngBytes := makeValidPNG(t, 4, 4)
	res, err := upload.ValidateImageBytes(pngBytes, ".png", nil)
	if err != nil {
		t.Fatalf("expected valid png, got %v", err)
	}
	if res.Extension != ".png" || res.ContentType != "image/png" || res.Width != 4 || res.Height != 4 {
		t.Fatalf("unexpected png metadata: %+v", res)
	}

	jpgBytes := makeValidJPEG(t, 6, 4)
	res, err = upload.ValidateImageBytes(jpgBytes, ".jpeg", nil)
	if err != nil {
		t.Fatalf("expected valid jpeg, got %v", err)
	}
	if res.Extension != ".jpg" || res.ContentType != "image/jpeg" {
		t.Fatalf("unexpected jpeg metadata: %+v", res)
	}

	webpBytes := makeValidWebP()
	res, err = upload.ValidateImageBytes(webpBytes, ".webp", nil)
	if err != nil {
		t.Fatalf("expected valid webp, got %v", err)
	}
	if res.Extension != ".webp" || res.ContentType != "image/webp" {
		t.Fatalf("unexpected webp metadata: %+v", res)
	}
}

func TestValidateImageBytesRejectsAttacks(t *testing.T) {
	// 1. PHP / script disguised as .png
	if _, err := upload.ValidateImageBytes([]byte("<?php system($_GET['cmd']); ?>"), ".png", nil); !errors.Is(err, upload.ErrInvalidImageType) {
		t.Fatalf("expected ErrInvalidImageType for php payload, got %v", err)
	}

	// 2. SVG XSS payload
	if _, err := upload.ValidateImageBytes([]byte(`<svg onload="alert(1)"></svg>`), ".svg", nil); !errors.Is(err, upload.ErrUnsupportedExtension) {
		t.Fatalf("expected ErrUnsupportedExtension for svg, got %v", err)
	}

	// 3. MIME / Extension mismatch (JPEG bytes claiming .png)
	jpgBytes := makeValidJPEG(t, 4, 4)
	if _, err := upload.ValidateImageBytes(jpgBytes, ".png", nil); !errors.Is(err, upload.ErrInvalidImageType) {
		t.Fatalf("expected ErrInvalidImageType on extension mismatch, got %v", err)
	}

	// 4. Polyglot JPEG + trailing script is sanitized on re-encode
	polyglot := append(append([]byte{}, jpgBytes...), []byte("<?php echo 'evil'; ?>")...)
	res, err := upload.ValidateImageBytes(polyglot, ".jpg", nil)
	if err != nil {
		t.Fatalf("expected re-encoded polyglot jpeg to sanitize cleanly, got %v", err)
	}
	if bytes.Contains(res.Data, []byte("<?php")) {
		t.Fatal("sanitized jpeg still contains trailing php payload")
	}

	// 5. Polyglot WebP with trailing bytes rejected by RIFF length check
	webpPolyglot := append(makeValidWebP(), []byte("<script>alert(1)</script>")...)
	if _, err := upload.ValidateImageBytes(webpPolyglot, ".webp", nil); !errors.Is(err, upload.ErrInvalidImageData) {
		t.Fatalf("expected ErrInvalidImageData for webp with trailing bytes, got %v", err)
	}

	// 6. Dimension bomb check
	bigPNG := makeValidPNG(t, 100, 100)
	if _, err := upload.ValidateImageBytes(bigPNG, ".png", &upload.ImageOptions{MaxDimension: 50}); !errors.Is(err, upload.ErrImageDimensions) {
		t.Fatalf("expected ErrImageDimensions, got %v", err)
	}

	// 7. File size limit check
	if _, err := upload.ValidateImageBytes(bigPNG, ".png", &upload.ImageOptions{MaxSizeBytes: 10}); !errors.Is(err, upload.ErrFileTooLarge) {
		t.Fatalf("expected ErrFileTooLarge, got %v", err)
	}
}
