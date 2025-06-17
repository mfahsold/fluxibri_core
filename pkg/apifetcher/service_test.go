package apifetcher

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	pb "github.com/mfahsold/llm_local/proto/fluxibri/orchestrator"
)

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
