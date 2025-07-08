package main

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"testing"
	"time"

	miniredis "github.com/alicebob/miniredis/v2"
	pb "github.com/mfahsold/llm_local/proto/fluxibri/orchestrator"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func TestFetchEndpoint(t *testing.T) {
	// HTTP server to fetch
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("ok"))
	}))
	defer ts.Close()

	// free grpc port
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	port := lis.Addr().(*net.TCPAddr).Port
	lis.Close()

	cmd := exec.Command("go", "run", ".", "--port", fmt.Sprintf("%d", port))
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Start(); err != nil {
		t.Fatalf("start server: %v", err)
	}
	defer func() { _ = cmd.Process.Kill() }()

	ready := false
	for i := 0; i < 200; i++ {
		if bytes.Contains(out.Bytes(), []byte(fmt.Sprintf("%d", port))) {
			ready = true
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !ready {
		t.Fatalf("server not ready: %s", out.String())
	}

	conn, err := grpc.Dial(fmt.Sprintf("localhost:%d", port), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()
	client := pb.NewAPIFetcherClient(conn)
	resp, err := client.Fetch(context.Background(), &pb.APICallRequest{Url: ts.URL})
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if resp.GetStatus() != http.StatusOK || string(resp.GetBody()) != "ok" {
		t.Fatalf("unexpected response: %v %q", resp.GetStatus(), resp.GetBody())
	}
}

func TestFetchCaching(t *testing.T) {
	mr := miniredis.RunT(t)
	defer mr.Close()

	hits := 0
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.Write([]byte("cached"))
	}))
	defer ts.Close()

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	port := lis.Addr().(*net.TCPAddr).Port
	lis.Close()

	cmd := exec.Command("go", "run", ".", "--port", fmt.Sprintf("%d", port), "--cache-ttl", "1s")
	cmd.Env = append(os.Environ(),
		fmt.Sprintf("REDIS_HOST=%s", mr.Host()),
		fmt.Sprintf("REDIS_PORT=%s", mr.Port()))
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Start(); err != nil {
		t.Fatalf("start server: %v", err)
	}
	defer func() { _ = cmd.Process.Kill() }()

	ready := false
	for i := 0; i < 200; i++ {
		if bytes.Contains(out.Bytes(), []byte(fmt.Sprintf("%d", port))) {
			ready = true
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !ready {
		t.Fatalf("server not ready: %s", out.String())
	}

	conn, err := grpc.Dial(fmt.Sprintf("localhost:%d", port), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()
	client := pb.NewAPIFetcherClient(conn)
	_, err = client.Fetch(context.Background(), &pb.APICallRequest{Url: ts.URL})
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	_, err = client.Fetch(context.Background(), &pb.APICallRequest{Url: ts.URL})
	if err != nil {
		t.Fatalf("Fetch second: %v", err)
	}
	if hits != 1 {
		t.Fatalf("expected cache to serve second call, hits=%d", hits)
	}
}
