// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package modelpull

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/spf13/viper"
)

func makeGGUF(t *testing.T, arch string) []byte {
	t.Helper()
	buf := new(bytes.Buffer)
	buf.WriteString("GGUF")
	_ = binary.Write(buf, binary.LittleEndian, uint32(3))
	_ = binary.Write(buf, binary.LittleEndian, int64(0))
	_ = binary.Write(buf, binary.LittleEndian, int64(1))
	key := []byte("general.architecture")
	_ = binary.Write(buf, binary.LittleEndian, uint64(len(key)))
	buf.Write(key)
	_ = binary.Write(buf, binary.LittleEndian, int32(8))
	_ = binary.Write(buf, binary.LittleEndian, uint64(len(arch)))
	buf.WriteString(arch)
	return buf.Bytes()
}

func TestModelURL(t *testing.T) {
	tests := []struct {
		path     string
		registry string
		want     string
	}{
		{"http://example.com/m.gguf", "", "http://example.com/m.gguf"},
		{"repo/m.gguf", "", "https://huggingface.co/repo/m.gguf?download=1"},
		{"/repo/m.gguf", "https://example.com/", "https://example.com/repo/m.gguf"},
		{"repo/m.gguf", "https://my.huggingface.co", "https://my.huggingface.co/repo/m.gguf?download=1"},
		{"repo/model.onnx", "", "https://huggingface.co/repo/model.onnx?download=1"},
	}
	for _, tt := range tests {
		if got := ModelURL(tt.path, tt.registry); got != tt.want {
			t.Errorf("ModelURL(%q,%q)=%q want %q", tt.path, tt.registry, got, tt.want)
		}
	}
}

func TestDownloadResume(t *testing.T) {
	data := []byte("0123456789")
	var rangeHeader string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rangeHeader = r.Header.Get("Range")
		if rangeHeader != "" {
			var start int
			fmt.Sscanf(rangeHeader, "bytes=%d-", &start)
			w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, len(data)-1, len(data)))
			w.WriteHeader(http.StatusPartialContent)
			_, _ = w.Write(data[start:])
			return
		}
		_, _ = w.Write(data)
	}))
	defer srv.Close()

	dir := t.TempDir()
	dest := filepath.Join(dir, "m.gguf")
	if err := os.WriteFile(dest, data[:5], 0o644); err != nil {
		t.Fatalf("write partial: %v", err)
	}
	if err := Download(srv.URL, dest, nil); err != nil {
		t.Fatalf("Download: %v", err)
	}
	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatalf("read file: %v", err)
	}
	if string(got) != string(data) {
		t.Fatalf("file mismatch: %q", got)
	}
	if rangeHeader == "" {
		t.Fatalf("expected range request")
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestDownloadAuth(t *testing.T) {
	data := []byte("ok")
	var auth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("Authorization")
		_, _ = w.Write(data)
	}))
	defer srv.Close()

	// Save and restore viper state
	origToken := viper.GetString("HF_TOKEN")
	defer viper.Set("HF_TOKEN", origToken)

	viper.Set("HF_TOKEN", "abc123")
	oldClient := httpClient
	httpClient = &http.Client{
		Timeout: 30 * time.Second,
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			req.URL.Scheme = "http"
			req.URL.Host = strings.TrimPrefix(srv.URL, "http://")
			return http.DefaultTransport.RoundTrip(req)
		}),
	}
	defer func() { httpClient = oldClient }()

	dest := filepath.Join(t.TempDir(), "m.gguf")
	if err := Download("https://huggingface.co/model", dest, nil); err != nil {
		t.Fatalf("Download: %v", err)
	}
	if auth != "Bearer abc123" {
		t.Fatalf("expected auth header, got %q", auth)
	}
}

func TestDownloadRetry(t *testing.T) {
	attempts := 0
	data := []byte("ok")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		if attempts < 3 {
			http.Error(w, "bad", http.StatusInternalServerError)
			return
		}
		_, _ = w.Write(data)
	}))
	defer srv.Close()

	dest := filepath.Join(t.TempDir(), "m.gguf")
	if err := Download(srv.URL, dest, nil); err != nil {
		t.Fatalf("Download: %v", err)
	}
	if attempts != 3 {
		t.Fatalf("expected 3 attempts, got %d", attempts)
	}
	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatalf("read dest: %v", err)
	}
	if string(got) != string(data) {
		t.Fatalf("file mismatch: %q", got)
	}
}

func TestDownloadProgress(t *testing.T) {
	data := []byte("progress")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(data)
	}))
	defer srv.Close()

	var got int64
	dest := filepath.Join(t.TempDir(), "m.gguf")
	err := Download(srv.URL, dest, func(n, total int64) { got += n })
	if err != nil {
		t.Fatalf("Download: %v", err)
	}
	if got != int64(len(data)) {
		t.Fatalf("progress %d != %d", got, len(data))
	}
}

func TestDownloadErrorURL(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()

	dest := filepath.Join(t.TempDir(), "m.gguf")
	err := Download(srv.URL, dest, nil)
	if err == nil || !strings.Contains(err.Error(), srv.URL) {
		t.Fatalf("error should mention URL, got %v", err)
	}
}

func TestDownloadHTTPDetail(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Error-Code", "missing-token")
		w.Header().Set("X-Error-Message", "authentication required")
		http.Error(w, "Forbidden", http.StatusUnauthorized)
	}))
	defer srv.Close()

	dest := filepath.Join(t.TempDir(), "m.gguf")
	err := Download(srv.URL, dest, nil)
	if err == nil {
		t.Fatalf("expected error")
	}
	msg := err.Error()
	if !strings.Contains(msg, "missing-token") || !strings.Contains(msg, "authentication required") {
		t.Fatalf("expected detailed error message, got %q", msg)
	}
}

func TestPull(t *testing.T) {
	goodData := makeGGUF(t, "llama")
	badData := makeGGUF(t, "wrong")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/good" {
			_, _ = w.Write(goodData)
			return
		}
		_, _ = w.Write(badData)
	}))
	defer srv.Close()

	dir := t.TempDir()
	dest := filepath.Join(dir, "good.gguf")
	want := fmt.Sprintf("%x", sha256.Sum256(goodData))
	got, err := Pull(srv.URL+"/good", dest, "", "", true, nil)
	if err != nil {
		t.Fatalf("Pull good: %v", err)
	}
	if got != want {
		t.Fatalf("sha mismatch: %s != %s", got, want)
	}

	if _, err := Pull(srv.URL+"/bad", filepath.Join(dir, "bad.gguf"), "", "", true, nil); err == nil {
		t.Fatalf("expected error for bad header")
	}
}

func TestPullFileURL(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "local.gguf")
	if err := os.WriteFile(src, []byte("hello"), 0o644); err != nil {
		t.Fatalf("write src: %v", err)
	}
	dest := filepath.Join(dir, "copy.gguf")
	var steps int
	_, err := Pull("file://"+src, dest, "", "", false, func(_, _ int64) { steps++ })
	if err != nil {
		t.Fatalf("Pull file: %v", err)
	}
	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatalf("read dest: %v", err)
	}
	if string(got) != "hello" {
		t.Fatalf("copy mismatch: %q", got)
	}
	if steps == 0 {
		t.Fatalf("expected progress callback")
	}
}

func TestPullONNX(t *testing.T) {
	data := []byte("ONNX")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(data)
	}))
	defer srv.Close()

	dest := filepath.Join(t.TempDir(), "model.onnx")
	want := fmt.Sprintf("%x", sha256.Sum256(data))
	got, err := Pull(srv.URL, dest, "", want, false, nil)
	if err != nil {
		t.Fatalf("Pull: %v", err)
	}
	if got != want {
		t.Fatalf("sha mismatch: %s != %s", got, want)
	}
}
