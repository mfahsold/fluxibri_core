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

	pb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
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
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Test Server and Cache")
	var hits int
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.Write([]byte("cached"))
	}))
	defer ts.Close()

	store := &memStore{m: make(map[string]cacheEntry)}
	svc := NewServiceWithCache(store, time.Minute)
	logger.Success("Test server and cache service initialized")
	logger.SectionEnd("Setup Test Server and Cache")

	logger.SectionStart("First Fetch - Should Hit Server")
	_, err := svc.Fetch(context.Background(), &pb.APICallRequest{Url: ts.URL})
	testutil.AssertNoError(t, err, "first fetch should succeed")
	testutil.AssertEqual(t, 1, hits, "should have made one HTTP call")
	logger.Success("First fetch completed with server hit")
	logger.SectionEnd("First Fetch - Should Hit Server")

	logger.SectionStart("Second Fetch - Should Use Cache")
	_, err = svc.Fetch(context.Background(), &pb.APICallRequest{Url: ts.URL})
	testutil.AssertNoError(t, err, "second fetch should succeed")
	testutil.AssertEqual(t, 1, hits, "should have used cached response")
	logger.Success("Second fetch used cache correctly")
	logger.SectionEnd("Second Fetch - Should Use Cache")
}

func TestFetch(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Test Server")
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		testutil.AssertEqual(t, http.MethodGet, r.Method, "request method should be GET")
		testutil.AssertEqual(t, "", r.Header.Get("X-Test"), "X-Test header should be empty")
		w.WriteHeader(http.StatusCreated)
		w.Write([]byte("ok"))
	}))
	defer ts.Close()
	logger.Success("Test server configured")
	logger.SectionEnd("Setup Test Server")

	logger.SectionStart("Execute Fetch Request")
	svc := NewService()
	resp, err := svc.Fetch(context.Background(), &pb.APICallRequest{Url: ts.URL})
	testutil.AssertNoError(t, err, "fetch should succeed")
	testutil.AssertEqual(t, http.StatusCreated, int(resp.GetStatus()), "response status should be 201")
	testutil.AssertEqual(t, "ok", string(resp.GetBody()), "response body should match")
	logger.Success("Fetch request completed successfully")
	logger.SectionEnd("Execute Fetch Request")
}

func TestFetchWithHeaders(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Test Server with Header Validation")
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		testutil.AssertEqual(t, "1", r.Header.Get("X-Test"), "X-Test header should be present")
		w.Write([]byte("hdr"))
	}))
	defer ts.Close()
	logger.Success("Test server configured for header validation")
	logger.SectionEnd("Setup Test Server with Header Validation")

	logger.SectionStart("Execute Fetch with Custom Headers")
	svc := NewService()
	resp, err := svc.Fetch(context.Background(), &pb.APICallRequest{
		Url:     ts.URL,
		Headers: map[string]string{"X-Test": "1"},
	})
	testutil.AssertNoError(t, err, "fetch with headers should succeed")
	testutil.AssertEqual(t, http.StatusOK, int(resp.GetStatus()), "response status should be 200")
	testutil.AssertEqual(t, "hdr", string(resp.GetBody()), "response body should match")
	logger.Success("Fetch with custom headers completed successfully")
	logger.SectionEnd("Execute Fetch with Custom Headers")
}

func TestFetchInvalidURL(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Test Invalid URL Handling")
	svc := NewService()
	_, err := svc.Fetch(context.Background(), &pb.APICallRequest{Url: "://bad"})
	testutil.AssertError(t, err, "fetch with invalid URL should fail")
	logger.Success("Invalid URL correctly rejected")
	logger.SectionEnd("Test Invalid URL Handling")
}

func TestFetchConnectionError(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Closed Test Server")
	ts := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	url := ts.URL
	ts.Close()
	logger.Success("Test server closed to simulate connection error")
	logger.SectionEnd("Setup Closed Test Server")

	logger.SectionStart("Test Connection Error Handling")
	svc := NewService()
	_, err := svc.Fetch(context.Background(), &pb.APICallRequest{Url: url})
	testutil.AssertError(t, err, "fetch to closed server should fail")
	logger.Success("Connection error correctly handled")
	logger.SectionEnd("Test Connection Error Handling")
}

func TestFetchCacheExpiry(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Test Server with Cache Expiry")
	const ttl = time.Millisecond
	var hits int
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.Write([]byte("exp"))
	}))
	defer ts.Close()

	store := &memStore{m: make(map[string]cacheEntry)}
	svc := NewServiceWithCache(store, ttl)
	logger.Success("Test server and cache with short TTL configured")
	logger.SectionEnd("Setup Test Server with Cache Expiry")

	logger.SectionStart("First Fetch - Cache Entry")
	_, err := svc.Fetch(context.Background(), &pb.APICallRequest{Url: ts.URL})
	testutil.AssertNoError(t, err, "first fetch should succeed")
	logger.Success("First fetch cached response")
	logger.SectionEnd("First Fetch - Cache Entry")

	logger.SectionStart("Wait for Cache Expiry")
	time.Sleep(ttl + 10*time.Millisecond)
	logger.Success("Waited for cache expiry")
	logger.SectionEnd("Wait for Cache Expiry")

	logger.SectionStart("Second Fetch - Cache Miss")
	_, err = svc.Fetch(context.Background(), &pb.APICallRequest{Url: ts.URL})
	testutil.AssertNoError(t, err, "second fetch should succeed")
	testutil.AssertEqual(t, 2, hits, "should have made two HTTP calls after expiry")
	logger.Success("Cache expiry triggered second server hit")
	logger.SectionEnd("Second Fetch - Cache Miss")
}
