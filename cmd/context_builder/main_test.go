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
