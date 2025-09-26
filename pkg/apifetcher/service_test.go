// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package apifetcher

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	pb "github.com/mfahsold/fluxibri_core/proto/fluxibri/orchestrator"
)

type cacheEntry struct {
	data   []byte
	expiry time.Time
}

type memStore struct{ m map[string]cacheEntry }

func (m *memStore) Get(_ context.Context, k string) ([]byte, error) {
	v, ok := m.m[k]
	if !ok || (!v.expiry.IsZero() && time.Now().After(v.expiry)) {
		delete(m.m, k)
		return nil, fmt.Errorf("missing")
	}
	return v.data, nil
}

func (m *memStore) Set(_ context.Context, k string, d []byte, ttl time.Duration) error {
	if m.m == nil {
		m.m = make(map[string]cacheEntry)
	}
	var exp time.Time
	if ttl > 0 {
		exp = time.Now().Add(ttl)
	}
	m.m[k] = cacheEntry{data: d, expiry: exp}
	return nil
}

func TestFetchCachesResponse(t *testing.T) {
	var hits int
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.Write([]byte("cached"))
	}))
	defer ts.Close()

	store := &memStore{m: make(map[string]cacheEntry)}
	svc := NewServiceWithCache(store, time.Minute)

	if _, err := svc.Fetch(context.Background(), &pb.APICallRequest{Url: ts.URL}); err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if hits != 1 {
		t.Fatalf("expected one HTTP call, got %d", hits)
	}

	if _, err := svc.Fetch(context.Background(), &pb.APICallRequest{Url: ts.URL}); err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if hits != 1 {
		t.Fatalf("expected cached response")
	}
}

func TestFetch(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s", r.Method)
		}
		if h := r.Header.Get("X-Test"); h != "" {
			t.Errorf("unexpected header %q", h)
		}
		w.WriteHeader(http.StatusCreated)
		w.Write([]byte("ok"))
	}))
	defer ts.Close()

	svc := NewService()
	resp, err := svc.Fetch(context.Background(), &pb.APICallRequest{Url: ts.URL})
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if resp.GetStatus() != http.StatusCreated {
		t.Fatalf("status = %d", resp.GetStatus())
	}
	if string(resp.GetBody()) != "ok" {
		t.Fatalf("body = %q", resp.GetBody())
	}
}

func TestFetchWithHeaders(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Test") != "1" {
			t.Errorf("header missing")
		}
		w.Write([]byte("hdr"))
	}))
	defer ts.Close()

	svc := NewService()
	resp, err := svc.Fetch(context.Background(), &pb.APICallRequest{
		Url:     ts.URL,
		Headers: map[string]string{"X-Test": "1"},
	})
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if resp.GetStatus() != http.StatusOK || string(resp.GetBody()) != "hdr" {
		t.Fatalf("unexpected response: %v %q", resp.GetStatus(), resp.GetBody())
	}
}

func TestFetchInvalidURL(t *testing.T) {
	svc := NewService()
	if _, err := svc.Fetch(context.Background(), &pb.APICallRequest{Url: "://bad"}); err == nil {
		t.Fatalf("expected error")
	}
}

func TestFetchConnectionError(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	url := ts.URL
	ts.Close()

	svc := NewService()
	if _, err := svc.Fetch(context.Background(), &pb.APICallRequest{Url: url}); err == nil {
		t.Fatalf("expected error")
	}
}

func TestFetchCacheExpiry(t *testing.T) {
	const ttl = time.Millisecond
	var hits int
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.Write([]byte("exp"))
	}))
	defer ts.Close()

	store := &memStore{m: make(map[string]cacheEntry)}
	svc := NewServiceWithCache(store, ttl)

	if _, err := svc.Fetch(context.Background(), &pb.APICallRequest{Url: ts.URL}); err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	time.Sleep(ttl + 10*time.Millisecond)
	if _, err := svc.Fetch(context.Background(), &pb.APICallRequest{Url: ts.URL}); err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if hits != 2 {
		t.Fatalf("expected cache expiry, got %d hits", hits)
	}
}
