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

	cfgpkg "github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/latent"
	"github.com/mfahsold/fluxibri_core/pkg/warpstore"
	"github.com/mfahsold/fluxibri_core/testhelpers"
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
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
	ctx := NewTestContext(t)
	logger := ctx.Logger

	logger.SectionStart("Setup Test Data")
	docsDir := t.TempDir()
	sample := "Immanuel Kant described the categorical imperative and laid the groundwork for modern ethics."
	if err := os.WriteFile(filepath.Join(docsDir, "kant.txt"), []byte(sample), 0o644); err != nil {
		testutil.AssertNoError(t, err, "write sample document")
	}

	persistPath := filepath.Join(docsDir, "index.json")
	warpPath := filepath.Join(docsDir, "index.warp.gob")
	logger.SectionEnd("Setup Test Data")

	logger.SectionStart("Setup Mock Embedding Server")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		testutil.AssertEqual(t, http.MethodPost, r.Method, "HTTP method should be POST")
		testutil.AssertEqual(t, "/embed", r.URL.Path, "request path should be /embed")
		defer r.Body.Close()
		var req embedRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			testutil.AssertNoError(t, err, "decode embedding request")
		}
		resp := embedResponse{Vector: fakeEmbeddingFor(req.Text)}
		if err := json.NewEncoder(w).Encode(resp); err != nil {
			testutil.AssertNoError(t, err, "encode embedding response")
		}
	}))
	defer srv.Close()
	logger.SectionEnd("Setup Mock Embedding Server")

	logger.SectionStart("Configure Environment")
	t.Setenv("PHI_MINI_ENDPOINT", srv.URL)
	t.Setenv("CTX_DOC_DIR", docsDir)
	t.Setenv("CTX_PERSIST_PATH", persistPath)
	t.Setenv("CTX_BUILD_WARP", "1")
	t.Setenv("CTX_ONESHOT", "1")
	t.Setenv("WARP_DISABLE_MEMVID", "1")
	t.Setenv("WARP_WARM_CACHE", "1")
	t.Setenv("WARP_PATH", warpPath)
	t.Setenv("WARP_STORE_PATH", warpPath)
	t.Setenv("LATENT_WARP_STORE_PATH", warpPath)
	logger.SectionEnd("Configure Environment")

	logger.SectionStart("Run Context Builder")
	goBin := testhelpers.EnsureTool(t, "go")
	repoRoot := cfgpkg.RepoRoot()
	testutil.AssertTrue(t, repoRoot != "", "resolve repository root")
	cmd := exec.Command(goBin, "run", "./cmd/context_builder")
	cmd.Dir = repoRoot
	output, err := cmd.CombinedOutput()
	testutil.AssertNoError(t, err, "run context builder command, output: %s", string(output))
	logger.SectionEnd("Run Context Builder")

	logger.SectionStart("Load and Query WARP Store")
	store, err := warpstore.Load(warpPath)
	testutil.AssertNoError(t, err, "load WARP store from built index")

	queryVec := fakeEmbeddingFor("Kant ethics")
	ids, err := store.Query(queryVec, 1)
	testutil.AssertNoError(t, err, "query WARP store")
	testutil.AssertTrue(t, len(ids) > 0, "WARP query should return at least one candidate")
	logger.SectionEnd("Load and Query WARP Store")

	logger.SectionStart("Validate Results")
	indexBytes, err := os.ReadFile(persistPath)
	testutil.AssertNoError(t, err, "read persisted index file")

	var index struct {
		Docs []string `json:"docs"`
	}
	if err := json.Unmarshal(indexBytes, &index); err != nil {
		testutil.AssertNoError(t, err, "decode index JSON")
	}
	testutil.AssertTrue(t, ids[0] >= 0 && ids[0] < len(index.Docs), "snippet ID %d should be valid (total docs: %d)", ids[0], len(index.Docs))

	snippet := index.Docs[ids[0]]
	testutil.AssertTrue(t, strings.Contains(strings.ToLower(snippet), "kant"), "retrieved snippet should reference Kant, got: %q", snippet)
	snapshotPath := warpPath + ".latent.json"
	snapshotBytes, err := os.ReadFile(snapshotPath)
	testutil.AssertNoError(t, err, "read latent snapshot")
	var snapshot latent.PanelSnapshot
	testutil.AssertNoError(t, json.Unmarshal(snapshotBytes, &snapshot), "decode latent snapshot")
	testutil.AssertEqual(t, latent.PanelEncodingVersion, snapshot.Version, "latent snapshot version")
	testutil.AssertTrue(t, len(snapshot.Vector) > 0, "latent snapshot vector should not be empty")
	testutil.AssertTrue(t, snapshot.VectorNorm > 0, "latent snapshot norm recorded")
	logger.Success("WARP context builder end-to-end test completed successfully")
	logger.SectionEnd("Validate Results")
}
