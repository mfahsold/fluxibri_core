// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/mfahsold/fluxibri_core/pkg/metrics"
	"github.com/prometheus/client_golang/prometheus/testutil"
)

func TestSyncModels(t *testing.T) {
	data := []byte("alpha")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(data)
	}))
	defer srv.Close()

	dir := t.TempDir()
	dest := filepath.Join(dir, "m.gguf")
	specs := []modelSpec{{name: "test", repo: srv.URL, path: dest}}
	digests := make(map[string]string)

	syncModels(specs, "", digests)
	if c := testutil.ToFloat64(metrics.ModelSyncs.WithLabelValues("test")); c != 1 {
		t.Fatalf("metric %v", c)
	}
	first := digests[dest]
	data = []byte("beta")
	syncModels(specs, "", digests)
	if c := testutil.ToFloat64(metrics.ModelSyncs.WithLabelValues("test")); c != 2 {
		t.Fatalf("metric after update %v", c)
	}
	if digests[dest] == first {
		t.Fatalf("digest not updated")
	}
}
