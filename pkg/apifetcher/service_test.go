package apifetcher

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	pb "github.com/mfahsold/llm_local/proto/fluxibri/orchestrator"
)

type memStore struct{ m map[string][]byte }

func (m *memStore) Get(_ context.Context, k string) ([]byte, error) {
	v, ok := m.m[k]
	if !ok {
		return nil, fmt.Errorf("missing")
	}
	return v, nil
}

func (m *memStore) Set(_ context.Context, k string, d []byte, _ time.Duration) error {
	if m.m == nil {
		m.m = make(map[string][]byte)
	}
	m.m[k] = d
	return nil
}

func TestFetchCachesResponse(t *testing.T) {
	var hits int
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.Write([]byte("cached"))
	}))
	defer ts.Close()

	store := &memStore{m: make(map[string][]byte)}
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
