// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/metrics"
	"github.com/prometheus/client_golang/prometheus/testutil"
)

// digest computes the SHA256 hex digest of path.
func digest(t *testing.T, path string) string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		t.Fatalf("hash %s: %v", path, err)
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}

func TestStartModelSync(t *testing.T) {
	data := []byte("alpha")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(data)
	}))
	defer srv.Close()

	dir := t.TempDir()
	dest := filepath.Join(dir, "m.gguf")
	specs := []modelSpec{{name: "test", repo: srv.URL, path: dest}}

	cancel := StartModelSync(specs, "", 20*time.Millisecond)
	defer cancel()

	// wait for initial sync
	time.Sleep(40 * time.Millisecond)
	if c := testutil.ToFloat64(metrics.ModelSyncs.WithLabelValues("test")); c < 1 {
		t.Fatalf("initial metric %v", c)
	}
	first := digest(t, dest)

	data = []byte("beta")

	// wait for next tick
	time.Sleep(40 * time.Millisecond)
	if c := testutil.ToFloat64(metrics.ModelSyncs.WithLabelValues("test")); c < 2 {
		t.Fatalf("metric after update %v", c)
	}
	if d := digest(t, dest); d == first {
		t.Fatalf("digest not updated")
	}
}
