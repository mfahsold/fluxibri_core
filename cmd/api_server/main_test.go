package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	pb "github.com/mfahsold/llm_local/proto/fluxibri/orchestrator"
	"google.golang.org/grpc"
)

type llmStub struct {
	pb.UnimplementedLLMServiceServer
}

func (llmStub) Generate(context.Context, *pb.GenerateRequest) (*pb.GenerateResponse, error) {
	return &pb.GenerateResponse{OutputText: "stub"}, nil
}

func (llmStub) GenerateStream(*pb.GenerateRequest, pb.LLMService_GenerateStreamServer) error {
	return nil
}

func TestChatEndpoint(t *testing.T) {
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	gSrv := grpc.NewServer()
	pb.RegisterLLMServiceServer(gSrv, llmStub{})
	go gSrv.Serve(lis)
	defer func() {
		gSrv.Stop()
		lis.Close()
	}()

	port := 0
	addr := lis.Addr().String()
	// choose free HTTP port
	httpLis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("http listen: %v", err)
	}
	port = httpLis.Addr().(*net.TCPAddr).Port
	httpLis.Close()

	cmd := exec.Command("go", "run", ".")
	cmd.Env = append(os.Environ(), fmt.Sprintf("ORCHESTRATOR_ADDR=%s", addr), fmt.Sprintf("API_PORT=%d", port))
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Start(); err != nil {
		t.Fatalf("start server: %v", err)
	}
	defer func() { _ = cmd.Process.Kill() }()

	// wait for server ready
	ready := false
	// go run compiles the server first which may take a few seconds.
	// wait up to roughly 10s for the ready message
	for i := 0; i < 200; i++ {
		if strings.Contains(out.String(), fmt.Sprintf(":%d", port)) {
			ready = true
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !ready {
		t.Fatalf("server not ready: %s", out.String())
	}

	body := bytes.NewBufferString(`{"messages":[{"role":"user","content":"hi"}]}`)
	resp, err := http.Post(fmt.Sprintf("http://localhost:%d/v1/chat/completions", port), "application/json", body)
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	defer resp.Body.Close()
	var m struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&m); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(m.Choices) == 0 || m.Choices[0].Message.Content != "stub" {
		t.Fatalf("unexpected response: %v", m)
	}
}

func TestEmbeddingsEndpoint(t *testing.T) {
	// stub orchestrator for grpc dial
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	gSrv := grpc.NewServer()
	pb.RegisterLLMServiceServer(gSrv, llmStub{})
	go gSrv.Serve(lis)
	defer func() {
		gSrv.Stop()
		lis.Close()
	}()

	// stub llama server for embeddings
	emb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"data":[{"embedding":[1,2,3]}]}`)
	}))
	defer emb.Close()

	// choose free HTTP port
	httpLis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("http listen: %v", err)
	}
	port := httpLis.Addr().(*net.TCPAddr).Port
	httpLis.Close()

	cmd := exec.Command("go", "run", ".")
	cmd.Env = append(os.Environ(),
		fmt.Sprintf("ORCHESTRATOR_ADDR=%s", lis.Addr().String()),
		fmt.Sprintf("API_PORT=%d", port),
		"FLUXIBRI_BACKEND=llama-server",
		fmt.Sprintf("LLAMA_SERVER_ENDPOINT=%s", emb.URL),
	)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Start(); err != nil {
		t.Fatalf("start server: %v", err)
	}
	defer func() { _ = cmd.Process.Kill() }()

	// wait for server ready
	ready := false
	for i := 0; i < 200; i++ {
		if strings.Contains(out.String(), fmt.Sprintf(":%d", port)) {
			ready = true
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !ready {
		t.Fatalf("server not ready: %s", out.String())
	}

	body := bytes.NewBufferString(`{"input":"hi"}`)
	resp, err := http.Post(fmt.Sprintf("http://localhost:%d/v1/embeddings", port), "application/json", body)
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	defer resp.Body.Close()
	var m struct {
		Data []struct {
			Embedding []float64 `json:"embedding"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&m); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(m.Data) == 0 || len(m.Data[0].Embedding) != 3 {
		t.Fatalf("unexpected response: %v", m)
	}
}
