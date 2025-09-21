package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/valyala/fasthttp"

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

	addr := lis.Addr().String()
	tcpLis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("port probe: %v", err)
	}
	port := tcpLis.Addr().(*net.TCPAddr).Port
	tcpLis.Close()

	ready := make(chan struct{})
	done := make(chan error, 1)
	var srv *fasthttp.Server
	oldListen := listenAndServe
	listenAndServe = func(addr string, handler fasthttp.RequestHandler) error {
		srv = &fasthttp.Server{Handler: handler}
		close(ready)
		err := srv.ListenAndServe(addr)
		if err == nil || strings.Contains(err.Error(), "use of closed network connection") {
			return nil
		}
		return err
	}
	defer func() {
		listenAndServe = oldListen
	}()

	os.Setenv("ORCHESTRATOR_ADDR", addr)
	os.Setenv("API_PORT", fmt.Sprintf("%d", port))

	go func() {
		done <- RunE()
	}()

	timeout := time.After(5 * time.Second)
	select {
	case <-ready:
	case <-timeout:
		t.Fatal("server did not start in time")
	}

	deadline := time.Now().Add(5 * time.Second)
	var resp *http.Response
	for {
		body := bytes.NewBufferString(`{"messages":[{"role":"user","content":"hi"}]}`)
		resp, err = http.Post(fmt.Sprintf("http://localhost:%d/v1/chat/completions", port), "application/json", body)
		if err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("post: %v", err)
		}
		time.Sleep(50 * time.Millisecond)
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

	if srv != nil {
		_ = srv.Shutdown()
	}

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("RunE returned error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("server did not shut down")
	}
}
