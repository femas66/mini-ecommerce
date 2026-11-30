package storage

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/femas66/mini-ecommerce/pkg/upload"
	"github.com/google/uuid"
)

// ImageStorage securely stores and removes validated product images on disk.
type ImageStorage struct {
	dir          string
	publicPrefix string
}

// NewImageStorage constructs an ImageStorage rooted at dir.
func NewImageStorage(dir, publicPrefix string) (*ImageStorage, error) {
	if strings.TrimSpace(dir) == "" {
		dir = "./uploads/products"
	}
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("resolve upload dir: %w", err)
	}
	if err := os.MkdirAll(absDir, 0o750); err != nil {
		return nil, fmt.Errorf("create upload dir: %w", err)
	}
	if strings.TrimSpace(publicPrefix) == "" {
		publicPrefix = "/uploads/products"
	}

	return &ImageStorage{
		dir:          absDir,
		publicPrefix: "/" + strings.Trim(publicPrefix, "/"),
	}, nil
}

// Dir returns the resolved absolute storage directory path.
func (s *ImageStorage) Dir() string {
	return s.dir
}

// PublicPrefix returns the normalized URL path prefix for serving uploaded images.
func (s *ImageStorage) PublicPrefix() string {
	return s.publicPrefix
}

// Save writes sanitized image bytes under a random UUID filename and returns its public URL path.
func (s *ImageStorage) Save(img *upload.ValidatedImage) (string, error) {
	if img == nil || len(img.Data) == 0 {
		return "", upload.ErrEmptyFile
	}

	filename := uuid.NewString() + img.Extension
	targetPath := filepath.Join(s.dir, filename)

	// Defense in depth: ensure target stays strictly inside s.dir.
	cleanTarget := filepath.Clean(targetPath)
	if !strings.HasPrefix(cleanTarget, s.dir+string(filepath.Separator)) {
		return "", fmt.Errorf("unsafe storage path")
	}

	if err := os.WriteFile(cleanTarget, img.Data, 0o640); err != nil {
		return "", fmt.Errorf("write image file: %w", err)
	}

	return s.publicPrefix + "/" + filename, nil
}

// DeleteByURL safely removes a previously uploaded image if it matches this storage prefix.
func (s *ImageStorage) DeleteByURL(publicURL string) {
	prefix := s.publicPrefix + "/"
	if !strings.HasPrefix(publicURL, prefix) {
		return
	}

	filename := strings.TrimPrefix(publicURL, prefix)
	if filename == "" || strings.Contains(filename, "/") || strings.Contains(filename, "\\") || strings.Contains(filename, "..") {
		return
	}

	targetPath := filepath.Clean(filepath.Join(s.dir, filename))
	if !strings.HasPrefix(targetPath, s.dir+string(filepath.Separator)) {
		return
	}

	_ = os.Remove(targetPath)
}
