// Package modelpull provides model downloading functionality
package modelpull

import (
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// Pull downloads a model from src URL to dest path and returns the SHA256 digest.
// If registry is non-empty and src is not an absolute URL, src is resolved relative to registry.
func Pull(src, dest, registry, expectedSHA256 string, verifyHeader bool, progressFn func(float64)) (string, error) {
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return "", fmt.Errorf("create destination directory: %w", err)
	}

	url := src
	if registry != "" && !strings.HasPrefix(src, "http://") && !strings.HasPrefix(src, "https://") {
		url = strings.TrimRight(registry, "/") + "/" + strings.TrimLeft(src, "/")
	}

	resp, err := http.Get(url) //nolint:noctx // no caller-supplied context; acceptable for model downloads
	if err != nil {
		return "", fmt.Errorf("download %s: %w", url, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download %s: HTTP %s", url, resp.Status)
	}

	f, err := os.Create(dest)
	if err != nil {
		return "", fmt.Errorf("create %s: %w", dest, err)
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(io.MultiWriter(f, h), resp.Body); err != nil {
		return "", fmt.Errorf("write %s: %w", dest, err)
	}

	actualSHA256 := fmt.Sprintf("%x", h.Sum(nil))
	if expectedSHA256 != "" && actualSHA256 != expectedSHA256 {
		return "", fmt.Errorf("SHA256 mismatch for %s: expected %s, got %s", dest, expectedSHA256, actualSHA256)
	}

	return actualSHA256, nil
}
