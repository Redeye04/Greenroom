package storage

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

var (
	ErrUnsupportedFileType = errors.New("unsupported receipt file type (allowed: PNG, JPEG, WebP, PDF)")
	ErrFileTooLarge        = errors.New("file exceeds 10 MB limit")
)

const MaxReceiptBytes = 10 << 20 // 10 MB

// ObjectStore abstracts local filesystem and S3-compatible storage (R2/MinIO).
type ObjectStore interface {
	Put(ctx context.Context, key string, data []byte) error
	Get(ctx context.Context, key string) ([]byte, error)
	Delete(ctx context.Context, key string) error
}

// LocalStore persists proof files cleanly on the local filesystem outside the SQL database.
type LocalStore struct {
	Root string
}

func NewLocalStore(root string) (*LocalStore, error) {
	if root == "" {
		root = "./data/uploads"
	}
	if err := os.MkdirAll(root, 0o750); err != nil {
		return nil, fmt.Errorf("create storage dir: %w", err)
	}
	return &LocalStore{Root: root}, nil
}

func (s *LocalStore) safePath(key string) (string, error) {
	clean := filepath.Clean(strings.TrimLeft(key, "/"))
	if strings.HasPrefix(clean, "..") || filepath.IsAbs(clean) {
		return "", errors.New("invalid storage key")
	}
	full := filepath.Join(s.Root, clean)
	if !strings.HasPrefix(full, filepath.Clean(s.Root)) {
		return "", errors.New("storage path escapes root")
	}
	return full, nil
}

func (s *LocalStore) Put(_ context.Context, key string, data []byte) error {
	full, err := s.safePath(key)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
		return err
	}
	return os.WriteFile(full, data, 0o640)
}

func (s *LocalStore) Get(_ context.Context, key string) ([]byte, error) {
	full, err := s.safePath(key)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(full)
}

func (s *LocalStore) Delete(_ context.Context, key string) error {
	full, err := s.safePath(key)
	if err != nil {
		return err
	}
	if err := os.Remove(full); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// ValidateReceipt checks file size and magic bytes (never trusts client Content-Type).
func ValidateReceipt(r io.Reader) ([]byte, string, error) {
	limited := io.LimitReader(r, MaxReceiptBytes+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return nil, "", err
	}
	if len(data) == 0 {
		return nil, "", errors.New("empty file")
	}
	if len(data) > MaxReceiptBytes {
		return nil, "", ErrFileTooLarge
	}
	mime := http.DetectContentType(data)
	switch mime {
	case "image/jpeg", "image/png", "image/webp", "application/pdf":
		return data, mime, nil
	default:
		// Check PDF header explicitly in case DetectContentType returns octet-stream
		if len(data) >= 4 && string(data[:4]) == "%PDF" {
			return data, "application/pdf", nil
		}
		return nil, "", ErrUnsupportedFileType
	}
}

// ComputeReceiptHash computes a 64-bit perceptual difference hash (dHash) for PNG/JPEG
// images so re-compressed or resized duplicate receipt photos are flagged, falling back
// to SHA-256 content fingerprint for PDFs/WebP.
func ComputeReceiptHash(data []byte, mime string) string {
	if mime == "image/png" || mime == "image/jpeg" {
		if img, _, err := image.Decode(bytes.NewReader(data)); err == nil {
			return "dhash:" + computeDHash(img)
		}
	}
	sum := sha256.Sum256(data)
	return "sha256:" + hex.EncodeToString(sum[:16])
}

func computeDHash(img image.Image) string {
	bounds := img.Bounds()
	w := bounds.Dx()
	h := bounds.Dy()
	if w == 0 || h == 0 {
		return "0000000000000000"
	}
	// Sample 9x8 grayscale grid
	var grid [8][9]uint32
	for y := 0; y < 8; y++ {
		sy := bounds.Min.Y + (y*h)/8
		for x := 0; x < 9; x++ {
			sx := bounds.Min.X + (x*w)/9
			r, g, b, _ := img.At(sx, sy).RGBA()
			grid[y][x] = (299*r + 587*g + 114*b) / 1000
		}
	}
	var hash uint64
	var bit uint
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			if grid[y][x] > grid[y][x+1] {
				hash |= 1 << bit
			}
			bit++
		}
	}
	return fmt.Sprintf("%016x", hash)
}
