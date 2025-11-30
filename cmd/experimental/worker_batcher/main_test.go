// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build batcherproto

package main

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	miniredis "github.com/alicebob/miniredis/v2"
	llmservice "github.com/mfahsold/fluxibri_core/pkg/llm_service"
	"github.com/redis/go-redis/v9"
)

type stubService struct{ calls [][]string }

func (s *stubService) Generate(p string, _ llmservice.GenerateOptions, cb func(string) bool) error {
	s.calls = append(s.calls, []string{p})
	cb(p + "_out")
	return nil
}
func (s *stubService) GenerateBatch(ps []string, _ int) ([]string, error) {
	s.calls = append(s.calls, ps)
	outs := make([]string, len(ps))
	for i, p := range ps {
		outs[i] = p + "_out"
	}
	return outs, nil
}
func (s *stubService) Embed(string) ([]float64, error) { return nil, nil }
func (s *stubService) Close() error                    { return nil }

func waitForResult(t *testing.T, rdb *redis.Client, key string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if n, _ := rdb.LLen(context.Background(), key).Result(); n > 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timeout waiting for %s", key)
}

func TestSubmitEnqueue(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	wk := newWorker(rdb, "q", "g", "c", &stubService{}, 2)
	h := submitHandler(wk)
	srv := httptest.NewServer(h)
	defer srv.Close()

	body := bytes.NewBufferString(`{"prompt":"hi"}`)
	resp, err := http.Post(srv.URL, "application/json", body)
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d", resp.StatusCode)
	}
	if n, _ := rdb.XLen(context.Background(), "q").Result(); n != 1 {
		t.Fatalf("expected 1 job, got %d", n)
	}
}

func TestKVCacheReuse(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	svc := &stubService{}
	wk := newWorker(rdb, "q", "g", "c", svc, 2)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	j := job{ID: "1", Prompt: "same"}
	wk.enqueue(ctx, j)
	wk.enqueue(ctx, job{ID: "2", Prompt: "same"})
	done := make(chan struct{})
	go func() {
		wk.run(ctx)
		close(done)
	}()
	waitForResult(t, rdb, "result:2")
	cancel()
	<-done
	if len(svc.calls) != 1 {
		t.Fatalf("expected 1 call, got %d", len(svc.calls))
	}
	if l, _ := mr.List("result:2"); len(l) != 1 {
		t.Fatalf("missing result")
	}
}

func TestBatchProcessing(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	svc := &stubService{}
	wk := newWorker(rdb, "q", "g", "c", svc, 2)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	wk.enqueue(ctx, job{ID: "1", Prompt: "a"})
	wk.enqueue(ctx, job{ID: "2", Prompt: "b"})
	done := make(chan struct{})
	go func() {
		wk.run(ctx)
		close(done)
	}()
	waitForResult(t, rdb, "result:2")
	cancel()
	<-done

	if len(svc.calls) != 1 || len(svc.calls[0]) != 2 {
		t.Fatalf("expected one batch call with two prompts, got %+v", svc.calls)
	}
	if r1, _ := mr.List("result:1"); r1[0] != "a_out" {
		t.Fatalf("missing result")
	}
	if r2, _ := mr.List("result:2"); r2[0] != "b_out" {
		t.Fatalf("missing results")
	}
}

func TestBatchDeduplicate(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	svc := &stubService{}
	wk := newWorker(rdb, "q", "g", "c", svc, 4)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	wk.enqueue(ctx, job{ID: "1", Prompt: "same"})
	wk.enqueue(ctx, job{ID: "2", Prompt: "same"})
	wk.enqueue(ctx, job{ID: "3", Prompt: "same"})
	done := make(chan struct{})
	go func() {
		wk.run(ctx)
		close(done)
	}()
	waitForResult(t, rdb, "result:3")
	cancel()
	<-done

	if len(svc.calls) != 1 || len(svc.calls[0]) != 1 {
		t.Fatalf("expected one deduplicated call, got %+v", svc.calls)
	}
	if r, _ := mr.List("result:3"); r[0] != "same_out" {
		t.Fatalf("missing result")
	}
}
