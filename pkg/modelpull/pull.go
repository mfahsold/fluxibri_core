// Package modelpull provides a minimal downloader for GGUF models.
// It forms the basis of the planned `fluxibri pull` command.
// The implementation currently supports HTTP range requests to
// resume interrupted downloads and optional GGUF header checks.
// Caching and registry authentication are future additions.
package modelpull

import (
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mfahsold/llm_local/pkg/gguf"
)

var httpClient = &http.Client{Timeout: 30 * time.Second}

const maxDownloadAttempts = 3

// ModelURL converts a repository ID or path into a download URL.
func ModelURL(path, registry string) string {
	if strings.Contains(path, "://") {
		return path
	}
	path = strings.TrimPrefix(path, "/")
	base := strings.TrimSuffix(registry, "/")
	if base == "" {
		base = "https://huggingface.co"
	}
	if strings.Contains(base, "huggingface.co") {
		return fmt.Sprintf("%s/%s?download=1", base, path)
	}
	return fmt.Sprintf("%s/%s", base, path)
}

func sha256File(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

// Download retrieves url and stores it under dest. Existing files are resumed if possible.
func Download(url, dest string) error {
	var start int64
	if info, err := os.Stat(dest); err == nil {
		start = info.Size()
	}

	for attempt := 1; attempt <= maxDownloadAttempts; attempt++ {
		req, err := http.NewRequest("GET", url, nil)
		if err != nil {
			return err
		}
		if strings.Contains(url, "huggingface.co") {
			if token := os.Getenv("HF_TOKEN"); token != "" {
				req.Header.Set("Authorization", "Bearer "+token)
			}
		}
		if start > 0 {
			req.Header.Set("Range", fmt.Sprintf("bytes=%d-", start))
		}

		resp, err := httpClient.Do(req)
		if err != nil {
			if attempt == maxDownloadAttempts {
				return fmt.Errorf("GET %s: %w", url, err)
			}
			time.Sleep(time.Duration(attempt) * 100 * time.Millisecond)
			continue
		}
		if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
			if resp.StatusCode == http.StatusRequestedRangeNotSatisfiable && start > 0 {
				resp.Body.Close()
				return nil
			}
			if attempt == maxDownloadAttempts {
				resp.Body.Close()
				return fmt.Errorf("download %s failed: %s", url, resp.Status)
			}
			resp.Body.Close()
			time.Sleep(time.Duration(attempt) * 100 * time.Millisecond)
			continue
		}
		defer resp.Body.Close()
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			resp.Body.Close()
			return err
		}
		f, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		if err != nil {
			resp.Body.Close()
			return err
		}
		defer f.Close()
		_, err = io.Copy(f, resp.Body)
		return err
	}
	return fmt.Errorf("download %s failed after %d attempts", url, maxDownloadAttempts)
}

// Pull fetches src and verifies the digest and GGUF header.
func Pull(src, dest, registry, wantHash string, checkHeader bool) (string, error) {
	url := ModelURL(src, registry)
	if err := Download(url, dest); err != nil {
		return "", err
	}
	digest, err := sha256File(dest)
	if err != nil {
		return "", err
	}
	if wantHash != "" && !strings.EqualFold(digest, wantHash) {
		return "", fmt.Errorf("sha256 mismatch: %s", digest)
	}
	if checkHeader {
		arch, err := gguf.Architecture(dest)
		if err != nil {
			return "", err
		}
		if err := gguf.ValidateArchitecture(arch); err != nil {
			return "", err
		}
	}
	return digest, nil
}
