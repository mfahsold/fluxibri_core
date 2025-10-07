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

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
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
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.SectionStart("Test Model URL Generation")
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

	for i, tt := range tests {
		logger.SectionStart(fmt.Sprintf("Test Case %d", i+1))
		got := ModelURL(tt.path, tt.registry)
		testutil.AssertEqual(t, tt.want, got, "ModelURL result")
		logger.Metric("input_path", tt.path, "string")
		logger.Metric("registry", tt.registry, "string")
		logger.Metric("expected_url", tt.want, "string")
		logger.Success(fmt.Sprintf("Test case %d passed", i+1))
		logger.SectionEnd(fmt.Sprintf("Test Case %d", i+1))
	}
	logger.SectionEnd("Test Model URL Generation")
}

func TestDownloadResume(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.SectionStart("Setup Test Server")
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
	logger.Metric("test_data_size", len(data), "bytes")
	logger.Success("HTTP test server configured for resume testing")
	logger.SectionEnd("Setup Test Server")

	logger.SectionStart("Setup Partial Download")
	dir := t.TempDir()
	dest := filepath.Join(dir, "m.gguf")
	testutil.AssertNoError(t, os.WriteFile(dest, data[:5], 0o644), "write partial file")
	logger.Metric("partial_file_size", 5, "bytes")
	logger.Metric("destination_file", dest, "path")
	logger.SectionEnd("Setup Partial Download")

	logger.SectionStart("Resume Download")
	err := Download(srv.URL, dest, nil)
	testutil.AssertNoError(t, err, "resume download")
	logger.Success("Download resumed successfully")
	logger.SectionEnd("Resume Download")

	logger.SectionStart("Verify Complete File")
	got, err := os.ReadFile(dest)
	testutil.AssertNoError(t, err, "read downloaded file")
	testutil.AssertEqual(t, string(data), string(got), "file content matches original")
	testutil.AssertNotEqual(t, "", rangeHeader, "range request was made")
	logger.Metric("final_file_size", len(got), "bytes")
	logger.Success("File content verified - resume worked correctly")
	logger.SectionEnd("Verify Complete File")
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestDownloadAuth(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.SectionStart("Setup Test Server")
	data := []byte("ok")
	var auth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("Authorization")
		_, _ = w.Write(data)
	}))
	defer srv.Close()
	logger.Metric("test_data", string(data), "content")
	logger.Success("HTTP test server configured for auth testing")
	logger.SectionEnd("Setup Test Server")

	logger.SectionStart("Configure Authentication")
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
	logger.Metric("hf_token", "abc123", "configured")
	logger.Success("Authentication configured")
	logger.SectionEnd("Configure Authentication")

	logger.SectionStart("Download with Auth")
	dest := filepath.Join(t.TempDir(), "m.gguf")
	err := Download("https://huggingface.co/model", dest, nil)
	testutil.AssertNoError(t, err, "download with auth")
	testutil.AssertEqual(t, "Bearer abc123", auth, "authorization header")
	logger.Metric("destination_file", dest, "path")
	logger.Success("Download with authentication succeeded")
	logger.SectionEnd("Download with Auth")
}

func TestDownloadRetry(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.SectionStart("Setup Test Server")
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
	logger.Metric("expected_attempts", 3, "count")
	logger.Success("HTTP test server configured for retry testing")
	logger.SectionEnd("Setup Test Server")

	logger.SectionStart("Download with Retries")
	dest := filepath.Join(t.TempDir(), "m.gguf")
	err := Download(srv.URL, dest, nil)
	testutil.AssertNoError(t, err, "download with retries")
	testutil.AssertEqual(t, 3, attempts, "retry attempts")
	logger.Metric("actual_attempts", attempts, "count")
	logger.Metric("destination_file", dest, "path")
	logger.Success("Download succeeded after retries")
	logger.SectionEnd("Download with Retries")

	logger.SectionStart("Verify Downloaded Content")
	got, err := os.ReadFile(dest)
	testutil.AssertNoError(t, err, "read downloaded file")
	testutil.AssertEqual(t, string(data), string(got), "file content")
	logger.Success("Downloaded content verified")
	logger.SectionEnd("Verify Downloaded Content")
}

func TestDownloadProgress(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.SectionStart("Setup Test Server")
	data := []byte("progress")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(data)
	}))
	defer srv.Close()
	logger.Metric("test_data_size", len(data), "bytes")
	logger.Success("HTTP test server configured for progress testing")
	logger.SectionEnd("Setup Test Server")

	logger.SectionStart("Download with Progress Callback")
	var got int64
	dest := filepath.Join(t.TempDir(), "m.gguf")
	err := Download(srv.URL, dest, func(n, total int64) { got += n })
	testutil.AssertNoError(t, err, "download with progress")
	testutil.AssertEqual(t, int64(len(data)), got, "progress callback total")
	logger.Metric("progress_bytes_received", got, "bytes")
	logger.Metric("destination_file", dest, "path")
	logger.Success("Download with progress callback succeeded")
	logger.SectionEnd("Download with Progress Callback")
}

func TestDownloadErrorURL(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.SectionStart("Setup Error Server")
	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()
	logger.Success("HTTP error test server configured")
	logger.SectionEnd("Setup Error Server")

	logger.SectionStart("Download from Error URL")
	dest := filepath.Join(t.TempDir(), "m.gguf")
	err := Download(srv.URL, dest, nil)
	testutil.AssertNotNil(t, err, "expected download error")
	testutil.AssertTrue(t, strings.Contains(err.Error(), srv.URL), "error should mention URL")
	logger.Metric("destination_file", dest, "path")
	logger.Success("Error handling verified - URL included in error message")
	logger.SectionEnd("Download from Error URL")
}

func TestDownloadHTTPDetail(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.SectionStart("Setup Detailed Error Server")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Error-Code", "missing-token")
		w.Header().Set("X-Error-Message", "authentication required")
		http.Error(w, "Forbidden", http.StatusUnauthorized)
	}))
	defer srv.Close()
	logger.Success("HTTP detailed error test server configured")
	logger.SectionEnd("Setup Detailed Error Server")

	logger.SectionStart("Download with Detailed Error")
	dest := filepath.Join(t.TempDir(), "m.gguf")
	err := Download(srv.URL, dest, nil)
	testutil.AssertNotNil(t, err, "expected detailed error")

	msg := err.Error()
	testutil.AssertTrue(t, strings.Contains(msg, "missing-token"), "error should contain X-Error-Code")
	testutil.AssertTrue(t, strings.Contains(msg, "authentication required"), "error should contain X-Error-Message")
	logger.Metric("destination_file", dest, "path")
	logger.Success("Detailed error handling verified")
	logger.SectionEnd("Download with Detailed Error")
}

func TestPull(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.SectionStart("Setup Test Server")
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
	logger.Metric("good_data_size", len(goodData), "bytes")
	logger.Metric("bad_data_size", len(badData), "bytes")
	logger.Success("HTTP test server configured for pull testing")
	logger.SectionEnd("Setup Test Server")

	logger.SectionStart("Pull Valid Model")
	dir := t.TempDir()
	dest := filepath.Join(dir, "good.gguf")
	want := fmt.Sprintf("%x", sha256.Sum256(goodData))
	got, err := Pull(srv.URL+"/good", dest, "", "", true, nil)
	testutil.AssertNoError(t, err, "pull valid model")
	testutil.AssertEqual(t, want, got, "SHA256 hash")
	logger.Metric("destination_file", dest, "path")
	logger.Metric("expected_hash", want, "sha256")
	logger.Success("Valid model pulled successfully")
	logger.SectionEnd("Pull Valid Model")

	logger.SectionStart("Pull Invalid Model")
	_, err = Pull(srv.URL+"/bad", filepath.Join(dir, "bad.gguf"), "", "", true, nil)
	testutil.AssertNotNil(t, err, "expected error for invalid model")
	logger.Success("Invalid model correctly rejected")
	logger.SectionEnd("Pull Invalid Model")
}

func TestPullFileURL(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.SectionStart("Setup Local File")
	dir := t.TempDir()
	src := filepath.Join(dir, "local.gguf")
	testutil.AssertNoError(t, os.WriteFile(src, []byte("hello"), 0o644), "write local test file")
	logger.Metric("source_file", src, "path")
	logger.Success("Local test file created")
	logger.SectionEnd("Setup Local File")

	logger.SectionStart("Pull from File URL")
	dest := filepath.Join(dir, "copy.gguf")
	var steps int
	_, err := Pull("file://"+src, dest, "", "", false, func(_, _ int64) { steps++ })
	testutil.AssertNoError(t, err, "pull from file URL")
	logger.Metric("destination_file", dest, "path")
	logger.Success("File URL pull succeeded")
	logger.SectionEnd("Pull from File URL")

	logger.SectionStart("Verify Copied Content")
	got, err := os.ReadFile(dest)
	testutil.AssertNoError(t, err, "read copied file")
	testutil.AssertEqual(t, "hello", string(got), "copied content")
	testutil.AssertTrue(t, steps > 0, "progress callback was invoked")
	logger.Metric("progress_callbacks", steps, "count")
	logger.Success("Copied content verified")
	logger.SectionEnd("Verify Copied Content")
}

func TestPullONNX(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.SectionStart("Setup ONNX Test Server")
	data := []byte("ONNX")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(data)
	}))
	defer srv.Close()
	logger.Metric("onnx_data_size", len(data), "bytes")
	logger.Success("HTTP test server configured for ONNX testing")
	logger.SectionEnd("Setup ONNX Test Server")

	logger.SectionStart("Pull ONNX Model")
	dest := filepath.Join(t.TempDir(), "model.onnx")
	want := fmt.Sprintf("%x", sha256.Sum256(data))
	got, err := Pull(srv.URL, dest, "", want, false, nil)
	testutil.AssertNoError(t, err, "pull ONNX model")
	testutil.AssertEqual(t, want, got, "SHA256 hash for ONNX")
	logger.Metric("destination_file", dest, "path")
	logger.Metric("expected_hash", want, "sha256")
	logger.Success("ONNX model pulled successfully")
	logger.SectionEnd("Pull ONNX Model")
}
