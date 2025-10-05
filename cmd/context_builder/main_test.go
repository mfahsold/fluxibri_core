// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	redisearch "github.com/RediSearch/redisearch-go/redisearch"
	redigo "github.com/gomodule/redigo/redis"
	"github.com/mfahsold/fluxibri_core/pkg/embedding"
	"github.com/mfahsold/fluxibri_core/pkg/redisutil"
	"github.com/mfahsold/fluxibri_core/pkg/warpstore"
	th "github.com/mfahsold/fluxibri_core/tests/testhelpers"
	goredis "github.com/redis/go-redis/v9"
)

func TestIndexSearch(t *testing.T) {
	dir := t.TempDir()
	data, err := os.ReadFile(filepath.Join("..", "..", "docs", "technical", "guides", "LLM_Friendly_Docs.md"))
	if err != nil {
		t.Fatalf("read doc: %v", err)
	}
	os.WriteFile(filepath.Join(dir, "guide.md"), data, 0o644)
	cfg := config{docsDir: dir, indexPath: filepath.Join(dir, "idx.json")}
	idx, err := buildIndex(cfg)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := idx.Save(cfg.indexPath); err != nil {
		t.Fatalf("save: %v", err)
	}
	var loaded Index
	if err := loaded.Load(cfg.indexPath); err != nil {
		t.Fatalf("load: %v", err)
	}
	res := loaded.Search("language", 1)
	if len(res) != 1 || res[0] == "" {
		t.Fatalf("unexpected result %v", res)
	}
}

func startRedis(t *testing.T) (addr string, cleanup func()) {
	t.Helper()
	return th.StartRedis(t)
}

func TestRunEOneshot(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CTX_DOC_DIR", dir)
	t.Setenv("CTX_PERSIST_PATH", filepath.Join(dir, "idx.json"))
	t.Setenv("CTX_ONESHOT", "1")

	if err := os.WriteFile(filepath.Join(dir, "doc.txt"), []byte("foo"), 0o644); err != nil {
		t.Fatalf("write doc: %v", err)
	}
	if err := RunE(); err != nil {
		t.Fatalf("%v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "idx.json")); err != nil {
		t.Fatalf("index not created: %v", err)
	}
}

func TestRunERedis(t *testing.T) {
	addr, cleanup := startRedis(t)
	if cleanup != nil {
		defer cleanup()
	}

	c := goredis.NewClient(&goredis.Options{Addr: addr})
	defer func() { _ = c.Close() }()
	if _, err := c.Do(context.Background(), "FT._LIST").Result(); err != nil {
		t.Skipf("rediSearch not available: %v", err)
	}

	host, port, _ := net.SplitHostPort(addr)
	dir := t.TempDir()
	t.Setenv("NO_DOTENV", "1")
	t.Setenv("RS_INDEX_NAME", "emb_idx")
	t.Setenv("LOG_LEVEL", "debug")
	t.Setenv("CTX_DOC_DIR", dir)
	t.Setenv("CTX_PERSIST_PATH", filepath.Join(dir, "idx.json"))
	t.Setenv("CTX_ONESHOT", "1")
	t.Setenv("CTX_INDEX_REDIS", "1")
	t.Setenv("REDIS_HOST", host)
	t.Setenv("REDIS_PORT", port)
	t.Setenv("REDIS_URL", "")
	t.Setenv("REDIS_RS_HOST", host)
	t.Setenv("REDIS_RS_PORT", port)

	if err := os.WriteFile(filepath.Join(dir, "doc.txt"), []byte("hello world"), 0o644); err != nil {
		t.Fatalf("write doc: %v", err)
	}
	if err := RunE(); err != nil {
		t.Fatalf("%v", err)
	}
	res, err := c.Do(context.Background(), "FT.INFO", "emb_idx").Result()
	if err != nil {
		t.Fatalf("FT.INFO: %v", err)
	}
	vals, err := redisutil.InfoToMap(res)
	if err != nil {
		t.Fatalf("parse info: %v", err)
	}
	var failures int
	if v, ok := vals["indexing_failures"]; ok {
		failures, err = redigo.Int(v, nil)
	} else if v, ok := vals["indexing failures"]; ok {
		failures, err = redigo.Int(v, nil)
	}
	if err != nil {
		t.Fatalf("parse failures: %v", err)
	}
	if failures != 0 {
		t.Fatalf("indexing failures: %d", failures)
	}

	client := redisearch.NewClient(addr, "emb_idx")
	q := redisearch.NewQuery("hello").Limit(0, 1)
	docs, _, err := client.Search(q)
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(docs) == 0 {
		t.Fatalf("no docs indexed")
	}
}

func TestRunEWarpBuild(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("NO_DOTENV", "1")
	t.Setenv("CTX_DOC_DIR", dir)
	t.Setenv("CTX_PERSIST_PATH", filepath.Join(dir, "idx.json"))
	t.Setenv("CTX_ONESHOT", "1")
	t.Setenv("CTX_BUILD_WARP", "1")
	t.Setenv("WARP_PATH", filepath.Join(dir, "warp.gob"))
	t.Setenv("WARP_DISABLE_MEMVID", "1")

	if err := os.WriteFile(filepath.Join(dir, "doc.txt"), []byte("warp core prototype"), 0o644); err != nil {
		t.Fatalf("write doc: %v", err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer r.Body.Close()
		var req struct {
			Text string `json:"text"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		sum := float32(len(req.Text))
		for _, r := range req.Text {
			sum += float32(r % 31)
		}
		_ = json.NewEncoder(w).Encode(map[string][]float32{"vector": {float32(len(req.Text)), sum}})
	}))
	defer srv.Close()
	t.Setenv("PHI_MINI_ENDPOINT", srv.URL)

	if err := RunE(); err != nil {
		t.Fatalf("RunE: %v", err)
	}
	store, err := warpstore.Load(filepath.Join(dir, "warp.gob"))
	if err != nil {
		t.Fatalf("warp load: %v", err)
	}
	if store.MemvidEnabled() {
		t.Fatalf("expected memvid disabled in test")
	}
	emb := embedding.NewFromEnv()
	vec, err := emb.Encode("warp core prototype")
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	ids, err := store.Query(vec, 1)
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	if len(ids) != 1 || ids[0] != 0 {
		t.Fatalf("unexpected warp ids: %v", ids)
	}
}

func TestRunEIncrementalSkipsWhenUnchanged(t *testing.T) {
	dir := t.TempDir()
	idxPath := filepath.Join(dir, "idx.json")
	warpPath := filepath.Join(dir, "warp.gob")
	docPath := filepath.Join(dir, "doc.txt")
	if err := os.WriteFile(docPath, []byte("incremental warp test"), 0o644); err != nil {
		t.Fatalf("write doc: %v", err)
	}
	var embedCalls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&embedCalls, 1)
		defer r.Body.Close()
		_ = json.NewEncoder(w).Encode(map[string][]float32{"vector": {1, 2}})
	}))
	defer srv.Close()

	for run := 0; run < 2; run++ {
		if run == 1 {
			atomic.StoreInt32(&embedCalls, 0)
			if _, err := os.Stat(idxPath); err != nil {
				t.Fatalf("index missing before incremental run: %v", err)
			}
			if _, err := os.Stat(manifestPath(dir)); err != nil {
				t.Fatalf("manifest missing before incremental run: %v", err)
			}
			existing := &Index{}
			if err := existing.Load(idxPath); err != nil {
				t.Fatalf("load existing index: %v", err)
			}
			m, err := loadManifest(dir)
			if err != nil {
				t.Fatalf("load manifest: %v", err)
			}
			ignore := map[string]struct{}{}
			addIgnore := func(p string) {
				if p == "" {
					return
				}
				if rel, relErr := filepath.Rel(dir, p); relErr == nil && !strings.HasPrefix(rel, "..") {
					ignore[filepath.ToSlash(rel)] = struct{}{}
				}
			}
			addIgnore(idxPath)
			opts := warpstore.DefaultBuildOptions(warpPath)
			addIgnore(opts.MetaPath)
			addIgnore(opts.MetaPath + ".bak")
			addIgnore(opts.VideoPath)
			addIgnore(opts.VideoPath + ".sha256")
			addIgnore(opts.VideoPath + ".bak")
			addIgnore(opts.IndexPath)
			addIgnore(opts.IndexPath + ".sha256")
			addIgnore(opts.SegmentDir)
			newPaths, changed, err := scanNewDocFiles(dir, m, ignore)
			if err != nil {
				t.Fatalf("scan docs: %v", err)
			}
			t.Logf("incremental probe: new=%d changed=%v", len(newPaths), changed)
			for _, p := range newPaths {
				rel, _ := filepath.Rel(dir, p)
				t.Logf("new path: %s", rel)
			}
		}
		t.Setenv("NO_DOTENV", "1")
		t.Setenv("CTX_DOC_DIR", dir)
		t.Setenv("CTX_PERSIST_PATH", idxPath)
		t.Setenv("CTX_ONESHOT", "1")
		t.Setenv("CTX_BUILD_WARP", "1")
		t.Setenv("CTX_INCREMENTAL", "1")
		t.Setenv("WARP_PATH", warpPath)
		t.Setenv("WARP_DISABLE_MEMVID", "1")
		t.Setenv("PHI_MINI_ENDPOINT", srv.URL)

		if err := RunE(); err != nil {
			t.Fatalf("RunE (run %d): %v", run+1, err)
		}
		if run == 0 {
			if atomic.LoadInt32(&embedCalls) == 0 {
				t.Fatalf("expected embeddings on initial run")
			}
			info, err := os.Stat(warpPath)
			if err != nil {
				t.Fatalf("warp not created: %v", err)
			}
			_ = info // ensure file exists for second run comparison if needed
		} else {
			if atomic.LoadInt32(&embedCalls) != 0 {
				t.Fatalf("expected no embeddings on incremental run")
			}
		}
	}
}
