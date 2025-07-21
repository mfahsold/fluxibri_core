package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/mfahsold/llm_local/pkg/config"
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

	cmd := exec.Command(config.GoBinary(), "run", ".")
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
