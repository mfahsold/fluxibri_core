// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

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
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/gguf"
	"github.com/spf13/viper"
)

// httpClient performs the actual downloads with a modest timeout. A single
// instance avoids reusing connections across retries without keeping state.
// http client timeout can be tuned via HF_HUB_DOWNLOAD_TIMEOUT (seconds).
func timeoutFromEnv() time.Duration {
	if v := viper.GetString("HF_HUB_DOWNLOAD_TIMEOUT"); v != "" {
		if secs, err := strconv.Atoi(v); err == nil && secs > 0 {
			return time.Duration(secs) * time.Second
		}
	}
	// Default to a generous timeout so large GGUF downloads complete even on
	// slower mirrors. This can be overridden via HF_HUB_DOWNLOAD_TIMEOUT.
	return 30 * time.Minute
}

var httpClient = newHTTPClient()

func newHTTPClient() *http.Client {
	transport := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		MaxIdleConns:          64,
		MaxIdleConnsPerHost:   16,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}
	return &http.Client{
		Timeout:   timeoutFromEnv(),
		Transport: transport,
	}
}

var copyBufPool = sync.Pool{
	New: func() any {
		buf := make([]byte, 32*1024)
		return &buf
	},
}

// maxDownloadAttempts guards against transient network failures. Each retry
// waits a little longer so unstable connections have a chance to recover.
const maxDownloadAttempts = 3

// ModelURL converts a repository ID or absolute path into a direct download URL.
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

func localFilePath(url string) (string, bool) {
	if strings.HasPrefix(url, "file://") {
		path := strings.TrimPrefix(url, "file://")
		// Preserve absolute paths while normalising separators for the host OS.
		if path == "" {
			return "", true
		}
		return filepath.FromSlash(path), true
	}
	return "", false
}

func copyLocalFile(src, dest string, progress func(written, total int64)) (err error) {
	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() {
		if cerr := in.Close(); cerr != nil && err == nil {
			err = cerr
		}
	}()

	perm := info.Mode().Perm()
	if perm == 0 {
		perm = 0o644
	}
	out, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	defer func() {
		if cerr := out.Close(); cerr != nil && err == nil {
			err = cerr
		}
	}()

	bufPtr := copyBufPool.Get().(*[]byte)
	buf := *bufPtr
	reader := io.Reader(in)
	if progress != nil {
		total := info.Size()
		progress(0, total)
		reader = io.TeeReader(in, &progressWriter{total: total, cb: progress})
	}
	_, err = io.CopyBuffer(out, reader, buf)
	*bufPtr = buf
	copyBufPool.Put(bufPtr)
	return err
}

// sha256File returns the hex encoded SHA256 of the given file. It streams the
// content so even large model files fit into memory while computing the digest.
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

// Download retrieves url and stores it under dest. Existing files resume
// automatically so aborted transfers continue where they stopped.
func Download(url, dest string, progress func(written, total int64)) error {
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
			if token := viper.GetString("HF_TOKEN"); token != "" {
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
				_ = resp.Body.Close()
				return nil
			}
			errDetail := buildHTTPError(url, resp)
			if attempt == maxDownloadAttempts {
				return errDetail
			}
			time.Sleep(time.Duration(attempt) * 100 * time.Millisecond)
			_ = resp.Body.Close()
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			_ = resp.Body.Close()
			return err
		}
		// If server ignored Range and responded with 200 OK, start from scratch
		if start > 0 && resp.StatusCode == http.StatusOK {
			start = 0
		}
		attemptStart := start
		flags := os.O_CREATE | os.O_WRONLY
		if start > 0 {
			flags |= os.O_APPEND
		} else {
			flags |= os.O_TRUNC
		}
		f, err := os.OpenFile(dest, flags, 0o644)
		if err != nil {
			_ = resp.Body.Close()
			return err
		}
		bufPtr := copyBufPool.Get().(*[]byte)
		buf := *bufPtr
		var reader io.Reader = resp.Body
		if progress != nil {
			total := resp.ContentLength
			if total >= 0 {
				total += start
			}
			pw := &progressWriter{total: total, cb: progress}
			progress(0, total)
			reader = io.TeeReader(resp.Body, pw)
		}
		written, copyErr := io.CopyBuffer(f, reader, buf)
		*bufPtr = buf
		copyBufPool.Put(bufPtr)
		closeErr := f.Close()
		if closeErr != nil {
			if copyErr == nil {
				copyErr = closeErr
			} else {
				copyErr = fmt.Errorf("%w; close %s: %v", copyErr, dest, closeErr)
			}
		}
		_ = resp.Body.Close()
		expected := resp.ContentLength
		if copyErr != nil {
			if attemptStart == 0 {
				_ = os.Remove(dest)
			} else if err := os.Truncate(dest, attemptStart); err != nil {
				return fmt.Errorf("truncate %s: %w", dest, err)
			}
			start = attemptStart
			if attempt == maxDownloadAttempts {
				return fmt.Errorf("download %s: %w", url, copyErr)
			}
			time.Sleep(time.Duration(attempt) * 100 * time.Millisecond)
			continue
		}
		if expected >= 0 && written != expected {
			if attemptStart == 0 {
				_ = os.Remove(dest)
			} else if err := os.Truncate(dest, attemptStart); err != nil {
				return fmt.Errorf("truncate %s: %w", dest, err)
			}
			start = attemptStart
			errShort := fmt.Errorf("short read: expected %d bytes, got %d", expected, written)
			if attempt == maxDownloadAttempts {
				return fmt.Errorf("download %s: %w", url, errShort)
			}
			time.Sleep(time.Duration(attempt) * 100 * time.Millisecond)
			continue
		}
		start = attemptStart + written
		return nil
	}
	return fmt.Errorf("download %s failed after %d attempts", url, maxDownloadAttempts)
}

func buildHTTPError(url string, resp *http.Response) error {
	defer resp.Body.Close()
	b := &strings.Builder{}
	b.WriteString(resp.Status)
	if code := resp.Header.Get("X-Error-Code"); code != "" {
		b.WriteString(" [")
		b.WriteString(code)
		b.WriteByte(']')
	}
	if msg := resp.Header.Get("X-Error-Message"); msg != "" {
		b.WriteString(" ")
		b.WriteString(msg)
	}
	if reqID := resp.Header.Get("X-Request-Id"); reqID != "" {
		b.WriteString(" (request ")
		b.WriteString(reqID)
		b.WriteByte(')')
	}
	if auth := resp.Header.Get("WWW-Authenticate"); auth != "" {
		b.WriteString(" [WWW-Authenticate: ")
		b.WriteString(auth)
		b.WriteByte(']')
	}
	if body, err := io.ReadAll(io.LimitReader(resp.Body, 2048)); err == nil {
		if trimmed := strings.TrimSpace(string(body)); trimmed != "" {
			b.WriteString(" - ")
			b.WriteString(trimmed)
		}
	}
	return fmt.Errorf("download %s failed: %s", url, b.String())
}

type progressWriter struct {
	cb    func(written, total int64)
	total int64
	n     int64
}

func (pw *progressWriter) Write(p []byte) (int, error) {
	pw.n += int64(len(p))
	pw.cb(pw.n, pw.total)
	return len(p), nil
}

// Pull fetches src and verifies the digest and optional GGUF header. It returns
// the SHA256 digest of the downloaded file so callers can store or compare it.
func Pull(src, dest, registry, wantHash string, checkHeader bool, progress func(written, total int64)) (string, error) {
	// Skip download if file exists and is valid (fast path for cached models)
	if _, err := os.Stat(dest); err == nil {
		digest, err := sha256File(dest)
		if err == nil {
			// File exists and is readable; verify hash if requested
			if wantHash != "" && !strings.EqualFold(digest, wantHash) {
				return "", fmt.Errorf("sha256 mismatch: %s (cached file, not re-downloading)", digest)
			}
			// File exists and is valid; skip download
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
	}
	
	url := ModelURL(src, registry)
	if local, ok := localFilePath(url); ok {
		if err := copyLocalFile(local, dest, progress); err != nil {
			return "", err
		}
	} else {
		if err := Download(url, dest, progress); err != nil {
			return "", err
		}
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
