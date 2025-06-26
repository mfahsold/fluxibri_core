//go:build batcherproto

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	miniredis "github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

type stubService struct{ calls int }

func (s *stubService) Generate(p string, _ int, cb func(string) bool) error {
	s.calls++
	cb(p + "_out")
	return nil
}
func (s *stubService) Embed(string) ([]float64, error) { return nil, nil }
func (s *stubService) Close() error                    { return nil }

func TestSubmitEnqueue(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	wk := newWorker(rdb, "q", &stubService{})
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
	if l := mr.List("q"); len(l) != 1 {
		t.Fatalf("expected 1 job, got %d", len(l))
	}
}

func TestKVCacheReuse(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	svc := &stubService{}
	wk := newWorker(rdb, "q", svc)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go wk.run(ctx)

	j := job{ID: "1", Prompt: "same"}
	wk.enqueue(ctx, j)
	wk.enqueue(ctx, job{ID: "2", Prompt: "same"})
	time.Sleep(50 * time.Millisecond)
	if svc.calls != 1 {
		t.Fatalf("expected 1 call, got %d", svc.calls)
	}
	if l := mr.List("result:2"); len(l) != 1 {
		t.Fatalf("missing result")
	}
}
