// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package tests

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfahsold/fluxibri_core/pkg/warpstore"
	"github.com/mfahsold/fluxibri_core/tests/testhelpers"
)

type embedRequest struct {
	Text string `json:"text"`
}

type embedResponse struct {
	Vector []float32 `json:"vector"`
}

func fakeEmbeddingFor(text string) []float32 {
	vec := make([]float32, 8)
	for i, r := range text {
		idx := i % len(vec)
		vec[idx] += float32((int(r)%11 + 1))
	}
	return vec
}

func TestWarpContextBuilderEndToEnd(t *testing.T) {
	docsDir := t.TempDir()
	sample := "Immanuel Kant described the categorical imperative and laid the groundwork for modern ethics."
	if err := os.WriteFile(filepath.Join(docsDir, "kant.txt"), []byte(sample), 0o644); err != nil {
		t.Fatalf("write sample doc: %v", err)
	}

	persistPath := filepath.Join(docsDir, "index.json")
	warpPath := filepath.Join(docsDir, "index.warp.gob")

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("unexpected method: %s", r.Method)
		}
		if r.URL.Path != "/embed" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		defer r.Body.Close()
		var req embedRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		resp := embedResponse{Vector: fakeEmbeddingFor(req.Text)}
		if err := json.NewEncoder(w).Encode(resp); err != nil {
			t.Fatalf("encode response: %v", err)
		}
	}))
	defer srv.Close()

	t.Setenv("PHI_MINI_ENDPOINT", srv.URL)
	t.Setenv("CTX_DOC_DIR", docsDir)
	t.Setenv("CTX_PERSIST_PATH", persistPath)
	t.Setenv("CTX_BUILD_WARP", "1")
	t.Setenv("CTX_ONESHOT", "1")
	t.Setenv("WARP_DISABLE_MEMVID", "1")
	t.Setenv("WARP_WARM_CACHE", "1")
	t.Setenv("WARP_PATH", warpPath)

	goBin := testhelpers.EnsureTool(t, "go")
	cmd := exec.Command(goBin, "run", "./cmd/context_builder")
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("context builder run: %v\n%s", err, string(output))
	}

	store, err := warpstore.Load(warpPath)
	if err != nil {
		t.Fatalf("load warp store: %v", err)
	}

	queryVec := fakeEmbeddingFor("Kant ethics")
	ids, err := store.Query(queryVec, 1)
	if err != nil {
		t.Fatalf("warp query: %v", err)
	}
	if len(ids) == 0 {
		t.Fatalf("warp query returned no candidates")
	}

	indexBytes, err := os.ReadFile(persistPath)
	if err != nil {
		t.Fatalf("read index: %v", err)
	}
	var index struct {
		Docs []string `json:"docs"`
	}
	if err := json.Unmarshal(indexBytes, &index); err != nil {
		t.Fatalf("decode index: %v", err)
	}
	if ids[0] < 0 || ids[0] >= len(index.Docs) {
		t.Fatalf("invalid snippet id %d (total %d)", ids[0], len(index.Docs))
	}
	snippet := index.Docs[ids[0]]
	if !strings.Contains(strings.ToLower(snippet), "kant") {
		t.Fatalf("expected snippet to reference Kant, got: %q", snippet)
	}
}
