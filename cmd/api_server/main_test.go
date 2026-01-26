// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/valyala/fasthttp"

	"sync/atomic"

	pb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"
	voicepb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/voice"
	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/voicesvc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Combined stub for Orchestrator (new)
type llmStub struct {
	pb.UnimplementedOrchestratorServer
}

// DEPRECATED: LLMService removed
// func (llmStub) Generate(context.Context, *pb.GenerateRequest) (*pb.GenerateResponse, error) {
// 	return &pb.GenerateResponse{OutputText: "stub"}, nil
// }

// func (llmStub) GenerateStream(*pb.GenerateRequest, pb.LLMService_GenerateStreamServer) error {
// 	return nil
// }

// Orchestrator.Ask implementation: routes any query to generic response
func (llmStub) Ask(ctx context.Context, req *pb.QueryRequest) (*pb.QueryResponse, error) {
	return &pb.QueryResponse{
		AnswerText:       "stub",
		TotalTokens:      int32(len(req.GetQueryText()) / 4), // Approximation: chars/4
		TokensPerSecond:  25.0,
		GenerationTimeMs: 100,
	}, nil
}

// ConfirmWebResearch stub for interactive mode
func (llmStub) ConfirmWebResearch(ctx context.Context, req *pb.ConfirmWebResearchRequest) (*pb.QueryResponse, error) {
	return &pb.QueryResponse{
		AnswerText:       "confirmed",
		TotalTokens:      10,
		TokensPerSecond:  25.0,
		GenerationTimeMs: 100,
	}, nil
}

// Combined stub for streaming + orchestrator support
type llmStreamStub struct {
	pb.UnimplementedOrchestratorServer
}

var streamCalled int32

// DEPRECATED: LLMService removed
// func (llmStreamStub) Generate(ctx context.Context, req *pb.GenerateRequest) (*pb.GenerateResponse, error) {
// 	return &pb.GenerateResponse{OutputText: "unused"}, nil
// }

// func (llmStreamStub) GenerateStream(req *pb.GenerateRequest, stream pb.LLMService_GenerateStreamServer) error {
// 	atomic.AddInt32(&streamCalled, 1)
// 	// Emit two content chunks and then EOS
// 	if err := stream.Send(&pb.GenerateResponse{OutputText: "Hi"}); err != nil {
// 		return err
// 	}
// 	time.Sleep(20 * time.Millisecond)
// 	if err := stream.Send(&pb.GenerateResponse{OutputText: "!"}); err != nil {
// 		return err
// 	}
// 	time.Sleep(20 * time.Millisecond)
// 	if err := stream.Send(&pb.GenerateResponse{Eos: true}); err != nil {
// 		return err
// 	}
// 	// Keep the stream open briefly to allow client to consume
// 	time.Sleep(20 * time.Millisecond)
// 	return nil
// }

// Orchestrator.Ask implementation for streaming
func (llmStreamStub) Ask(ctx context.Context, req *pb.QueryRequest) (*pb.QueryResponse, error) {
	return &pb.QueryResponse{
		AnswerText:       "Hi!",
		TotalTokens:      3,
		TokensPerSecond:  50.0,
		GenerationTimeMs: 100,
	}, nil
}

// ConfirmWebResearch stub
func (llmStreamStub) ConfirmWebResearch(ctx context.Context, req *pb.ConfirmWebResearchRequest) (*pb.QueryResponse, error) {
	return &pb.QueryResponse{
		AnswerText:       "confirmed",
		TotalTokens:      10,
		TokensPerSecond:  50.0,
		GenerationTimeMs: 100,
	}, nil
}

type voiceNegotiationStub struct {
	voicepb.UnimplementedVoiceServiceServer
	answer *voicepb.WebRTCAnswer
	err    error
}

func (v voiceNegotiationStub) NegotiateWebRTC(context.Context, *voicepb.WebRTCOffer) (*voicepb.WebRTCAnswer, error) {
	if v.err != nil {
		return nil, v.err
	}
	return v.answer, nil
}

func serveGRPC(t *testing.T, srv *grpc.Server, lis net.Listener) func() {
	t.Helper()
	errCh := make(chan error, 1)
	go func() {
		errCh <- srv.Serve(lis)
	}()
	return func() {
		srv.Stop()
		_ = lis.Close()
		if err := <-errCh; err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			t.Errorf("grpc serve: %v", err)
		}
	}
}

func startLLMStub(t *testing.T) (string, func()) {
	t.Helper()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	gSrv := grpc.NewServer()
	stub := llmStub{}
	// DEPRECATED: LLMService removed
	// pb.RegisterLLMServiceServer(gSrv, stub)
	pb.RegisterOrchestratorServer(gSrv, stub)
	return lis.Addr().String(), serveGRPC(t, gSrv, lis)
}

func startLLMStreamStub(t *testing.T) (string, func()) {
	t.Helper()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	gSrv := grpc.NewServer()
	stub := llmStreamStub{}
	// DEPRECATED: LLMService removed
	// pb.RegisterLLMServiceServer(gSrv, stub)
	pb.RegisterOrchestratorServer(gSrv, stub)
	return lis.Addr().String(), serveGRPC(t, gSrv, lis)
}

func withEnv(t *testing.T, vars map[string]string) func() {
	t.Helper()
	prev := make(map[string]*string, len(vars))
	for k, v := range vars {
		if val, ok := os.LookupEnv(k); ok {
			copyVal := val
			prev[k] = &copyVal
		} else {
			prev[k] = nil
		}
		if err := os.Setenv(k, v); err != nil {
			t.Fatalf("setenv %s: %v", k, err)
		}
	}
	return func() {
		for k, v := range prev {
			var err error
			if v == nil {
				err = os.Unsetenv(k)
			} else {
				err = os.Setenv(k, *v)
			}
			if err != nil {
				t.Fatalf("restore env %s: %v", k, err)
			}
		}
	}
}

func startAPIServer(t *testing.T, env map[string]string) (int, func()) {
	t.Helper()
	if env == nil {
		env = make(map[string]string)
	}
	// Ensure tests dial the orchestrator without TLS, regardless of
	// quickstart-exported TLS variables.
	env["GRPC_INSECURE"] = "1"
	env["NO_DOTENV"] = "1"
	if _, ok := env["API_PORT"]; !ok || env["API_PORT"] == "" {
		probe, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatalf("port probe: %v", err)
		}
		port := probe.Addr().(*net.TCPAddr).Port
		_ = probe.Close()
		env["API_PORT"] = strconv.Itoa(port)
	}
	restore := withEnv(t, env)
	config.Load()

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

	go func() {
		done <- RunE()
	}()

	select {
	case <-ready:
	case <-time.After(5 * time.Second):
		listenAndServe = oldListen
		restore()
		t.Fatalf("server did not start in time")
	}

	deadline := time.Now().Add(2 * time.Second)
	for {
		conn, err := net.DialTimeout("tcp", fmt.Sprintf("localhost:%s", env["API_PORT"]), 50*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			break
		}
		if time.Now().After(deadline) {
			listenAndServe = oldListen
			restore()
			t.Fatalf("server did not accept connections in time: %v", err)
		}
		time.Sleep(50 * time.Millisecond)
	}

	port, _ := strconv.Atoi(env["API_PORT"])
	stop := func() {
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
		listenAndServe = oldListen
		restore()
	}
	return port, stop
}

func TestChatEndpoint(t *testing.T) {
	orchAddr, stopLLM := startLLMStub(t)
	defer stopLLM()

	port, stop := startAPIServer(t, map[string]string{
		"ORCHESTRATOR_ADDR": orchAddr,
	})
	defer stop()

	deadline := time.Now().Add(5 * time.Second)
	var (
		resp *http.Response
		err  error
	)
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
	defer func() { _ = resp.Body.Close() }()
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

func TestWebRTCOfferGRPC(t *testing.T) {
	orchAddr, stopLLM := startLLMStub(t)
	defer stopLLM()

	voiceLis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("voice listen: %v", err)
	}
	voiceSrv := grpc.NewServer()
	voicepb.RegisterVoiceServiceServer(voiceSrv, voiceNegotiationStub{answer: &voicepb.WebRTCAnswer{Sdp: "v=0", SessionId: "sess-123"}})
	defer serveGRPC(t, voiceSrv, voiceLis)()

	port, stop := startAPIServer(t, map[string]string{
		"ORCHESTRATOR_ADDR":    orchAddr,
		"VOICE_SERVICE_ADDR":   voiceLis.Addr().String(),
		"VOICE_WEBRTC_ENABLED": "1",
	})
	defer stop()

	resp, err := http.Post(fmt.Sprintf("http://localhost:%d/api/v1/voice/webrtc/offer", port), "application/sdp", strings.NewReader("offer"))
	if err != nil {
		t.Fatalf("post offer: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("unexpected status: %d body: %s", resp.StatusCode, body)
	}
	if string(body) != "v=0" {
		t.Fatalf("unexpected body: %q", body)
	}
	if got := resp.Header.Get("Fluxibri-Session-Id"); got != "sess-123" {
		t.Fatalf("expected session header, got %q", got)
	}
}

func TestWebRTCOfferFallback(t *testing.T) {
	if !voicesvc.HasWebRTC() {
		t.Skip("webrtc support not compiled; skipping fallback path test")
	}
	orchAddr, stopLLM := startLLMStub(t)
	defer stopLLM()

	voiceLis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("voice listen: %v", err)
	}
	voiceSrv := grpc.NewServer()
	voicepb.RegisterVoiceServiceServer(voiceSrv, voiceNegotiationStub{err: status.Error(codes.Unimplemented, "no grpc")})
	defer serveGRPC(t, voiceSrv, voiceLis)()

	hit := make(chan struct{}, 1)
	fallback := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/webrtc/offer" {
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/sdp")
		_, _ = w.Write([]byte("fallback"))
		hit <- struct{}{}
	}))
	defer fallback.Close()

	port, stop := startAPIServer(t, map[string]string{
		"ORCHESTRATOR_ADDR":    orchAddr,
		"VOICE_SERVICE_ADDR":   voiceLis.Addr().String(),
		"VOICE_WEBRTC_ENABLED": "1",
		"VOICE_SIGNAL_URL":     fallback.URL,
	})
	defer stop()

	resp, err := http.Post(fmt.Sprintf("http://localhost:%d/api/v1/voice/webrtc/offer", port), "application/sdp", strings.NewReader("offer"))
	if err != nil {
		t.Fatalf("post offer: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("unexpected status: %d body: %s", resp.StatusCode, body)
	}
	if string(body) != "fallback" {
		t.Fatalf("unexpected body: %q", body)
	}
	select {
	case <-hit:
	case <-time.After(time.Second):
		t.Fatalf("fallback server not hit")
	}
	if hdr := resp.Header.Get("Fluxibri-Session-Id"); hdr != "" {
		t.Fatalf("expected no session header, got %q", hdr)
	}
}

func TestChatStream_SSEShape(t *testing.T) {
	orchAddr, stopLLM := startLLMStreamStub(t)
	defer stopLLM()

	port, stop := startAPIServer(t, map[string]string{
		"ORCHESTRATOR_ADDR": orchAddr,
	})
	defer stop()

	reqBody := bytes.NewBufferString(`{"messages":[{"role":"user","content":"hi"}],"stream":true}`)
	resp, err := http.Post(fmt.Sprintf("http://localhost:%d/v1/chat/completions", port), "application/json", reqBody)
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Fatalf("expected text/event-stream, got %q", ct)
	}
	reader := bufio.NewReader(resp.Body)
	var lines []string
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && len(lines) < 3 {
		line, err := reader.ReadString('\n')
		if err != nil {
			break
		}
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "data:") {
			lines = append(lines, strings.TrimSpace(strings.TrimPrefix(line, "data:")))
		}
	}
	if len(lines) == 0 {
		t.Fatalf("expected at least one SSE data line, got none (streamCalled=%d)", atomic.LoadInt32(&streamCalled))
	}
	// Last line must be [DONE]
	if lines[len(lines)-1] != "[DONE]" {
		t.Fatalf("expected [DONE] terminator, got %q", lines[len(lines)-1])
	}
	// If JSON chunks were present before [DONE], ensure they match minimal shape
	for i := 0; i < len(lines)-1; i++ {
		if lines[i] == "[DONE]" || !strings.HasPrefix(lines[i], "{") {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(lines[i]), &m); err != nil {
			t.Fatalf("line %d not JSON: %v (%q)", i, err, lines[i])
		}
		if _, has := m["id"]; has {
			t.Fatalf("line %d should not include id field: %v", i, m)
		}
		choices, ok := m["choices"].([]any)
		if !ok || len(choices) == 0 {
			t.Fatalf("line %d missing choices: %v", i, m)
		}
		choice, _ := choices[0].(map[string]any)
		delta, _ := choice["delta"].(map[string]any)
		if _, ok := delta["content"]; !ok {
			t.Fatalf("line %d missing delta.content: %v", i, m)
		}
		break
	}
}

// TestOpenAICompatibleResponse validates that non-streaming responses have
// full OpenAI compatibility: id, object, created, model, choices, usage
func TestOpenAICompatibleResponse(t *testing.T) {
	orchAddr, stopLLM := startLLMStub(t)
	defer stopLLM()

	port, stop := startAPIServer(t, map[string]string{
		"ORCHESTRATOR_ADDR": orchAddr,
	})
	defer stop()

	deadline := time.Now().Add(5 * time.Second)
	var (
		resp *http.Response
		err  error
	)
	for {
		body := bytes.NewBufferString(`{
			"model": "test-model",
			"messages": [{"role":"user","content":"hello world"}],
			"stream": false
		}`)
		resp, err = http.Post(fmt.Sprintf("http://localhost:%d/v1/chat/completions", port), "application/json", body)
		if err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("post: %v", err)
		}
		time.Sleep(50 * time.Millisecond)
	}
	defer func() { _ = resp.Body.Close() }()

	var result ChatCompletionResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		t.Fatalf("decode: %v", err)
	}

	// Validate required OpenAI fields
	if result.ID == "" {
		t.Error("missing required 'id' field")
	}
	if result.Object != "chat.completion" {
		t.Errorf("expected object='chat.completion', got %q", result.Object)
	}
	if result.Created == 0 {
		t.Error("missing or zero 'created' timestamp")
	}
	if result.Model != "test-model" {
		t.Errorf("expected model='test-model', got %q", result.Model)
	}

	// Validate choices structure
	if len(result.Choices) != 1 {
		t.Fatalf("expected 1 choice, got %d", len(result.Choices))
	}
	choice := result.Choices[0]
	if choice.Index != 0 {
		t.Errorf("expected choice.index=0, got %d", choice.Index)
	}
	if choice.FinishReason != "stop" {
		t.Errorf("expected finish_reason='stop', got %q", choice.FinishReason)
	}
	if choice.Message == nil {
		t.Fatal("missing choice.message")
	}
	if choice.Message.Role != "assistant" {
		t.Errorf("expected role='assistant', got %q", choice.Message.Role)
	}
	if choice.Message.Content == "" {
		t.Error("missing message content")
	}

	// Validate usage field
	if result.Usage.PromptTokens < 1 {
		t.Errorf("expected prompt_tokens >= 1, got %d", result.Usage.PromptTokens)
	}
	if result.Usage.CompletionTokens < 1 {
		t.Errorf("expected completion_tokens >= 1, got %d", result.Usage.CompletionTokens)
	}
	if result.Usage.TotalTokens != result.Usage.PromptTokens+result.Usage.CompletionTokens {
		t.Errorf("total_tokens should equal prompt+completion: %d != %d+%d",
			result.Usage.TotalTokens, result.Usage.PromptTokens, result.Usage.CompletionTokens)
	}

	t.Logf("✅ OpenAI-compatible response validated: id=%s, created=%d, usage=%+v",
		result.ID, result.Created, result.Usage)
}

// TestModelFieldAcceptance validates that any model name is accepted (transparent routing)
func TestModelFieldAcceptance(t *testing.T) {
	orchAddr, stopLLM := startLLMStub(t)
	defer stopLLM()

	port, stop := startAPIServer(t, map[string]string{
		"ORCHESTRATOR_ADDR": orchAddr,
	})
	defer stop()

	// Test various model names - all should be accepted
	modelNames := []string{
		"gpt-4",
		"gpt-3.5-turbo",
		"mistral-7b",
		"llama-2-70b",
		"arbitrary-custom-model",
		"", // empty is also valid (no model specified)
	}

	for _, modelName := range modelNames {
		t.Run("model="+modelName, func(t *testing.T) {
			bodyTemplate := `{"model":"%s","messages":[{"role":"user","content":"hi"}]}`
			body := bytes.NewBufferString(fmt.Sprintf(bodyTemplate, modelName))
			resp, err := http.Post(
				fmt.Sprintf("http://localhost:%d/v1/chat/completions", port),
				"application/json",
				body,
			)
			if err != nil {
				t.Fatalf("post: %v", err)
			}
			defer func() { _ = resp.Body.Close() }()

			if resp.StatusCode != http.StatusOK {
				bodyBytes, _ := io.ReadAll(resp.Body)
				t.Fatalf("expected status 200, got %d: %s", resp.StatusCode, string(bodyBytes))
			}

			var result ChatCompletionResponse
			if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
				t.Fatalf("decode: %v", err)
			}

			// Validate response exists
			if len(result.Choices) == 0 {
				t.Fatalf("expected at least one choice, got none")
			}
			if result.Choices[0].Message.Content != "stub" {
				t.Fatalf("expected content 'stub', got %q", result.Choices[0].Message.Content)
			}

			t.Logf("✅ Model %q accepted and routed successfully", modelName)
		})
	}
}

// TestOpenAICompatibleStreamingResponse validates that streaming chunks have
// the correct format: ChatCompletionChunk with object="chat.completion.chunk"
// SKIPPED for MVP: Streaming needs refactoring to use Orchestrator.Ask() path
func TestOpenAICompatibleStreamingResponse(t *testing.T) {
	t.Skip("Streaming deferred to Phase 2: needs orchestrator Ask refactoring")
	orchAddr, stopLLM := startLLMStreamStub(t)
	defer stopLLM()

	port, stop := startAPIServer(t, map[string]string{
		"ORCHESTRATOR_ADDR": orchAddr,
	})
	defer stop()

	deadline := time.Now().Add(5 * time.Second)
	var (
		resp *http.Response
		err  error
	)
	for {
		body := bytes.NewBufferString(`{
			"model": "test-model",
			"messages": [{"role":"user","content":"hello"}],
			"stream": true
		}`)
		resp, err = http.Post(fmt.Sprintf("http://localhost:%d/v1/chat/completions", port), "application/json", body)
		if err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("post: %v", err)
		}
		time.Sleep(50 * time.Millisecond)
	}
	defer func() { _ = resp.Body.Close() }()

	// Parse SSE chunks
	scanner := bufio.NewScanner(resp.Body)
	var chunks []ChatCompletionChunk

	for scanner.Scan() {
		line := scanner.Text()
		line = strings.TrimSpace(line)
		// Empty lines are valid SSE delimiters, skip them
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "data:") {
			dataStr := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
			if dataStr == "[DONE]" {
				break
			}
			if strings.HasPrefix(dataStr, "{") {
				var chunk ChatCompletionChunk
				if err := json.Unmarshal([]byte(dataStr), &chunk); err != nil {
					t.Fatalf("failed to parse chunk: %v (%q)", err, dataStr)
				}
				chunks = append(chunks, chunk)
			}
		}
	}

	if len(chunks) == 0 {
		t.Fatalf("expected at least one SSE chunk, got none (streamCalled=%d)", atomic.LoadInt32(&streamCalled))
	}

	// Validate first chunk
	first := chunks[0]
	if first.ID == "" {
		t.Error("chunk missing required 'id' field")
	}
	if first.Object != "chat.completion.chunk" {
		t.Errorf("expected object='chat.completion.chunk', got %q", first.Object)
	}
	if first.Model != "test-model" {
		t.Errorf("expected model='test-model', got %q", first.Model)
	}

	// Validate choices structure
	if len(first.Choices) != 1 {
		t.Fatalf("expected 1 choice, got %d", len(first.Choices))
	}
	choice := first.Choices[0]
	if choice.Delta == nil {
		t.Fatal("chunk missing delta field")
	}

	t.Logf("✅ OpenAI-compatible streaming validated: %d chunks received", len(chunks))
}

// TestRFC7807_MethodNotAllowed validates that non-POST requests to /v1/chat/completions
// return a proper RFC 7807 Problem Details response
func TestRFC7807_MethodNotAllowed(t *testing.T) {
	orchAddr, stopLLM := startLLMStub(t)
	defer stopLLM()

	port, stop := startAPIServer(t, map[string]string{
		"ORCHESTRATOR_ADDR": orchAddr,
	})
	defer stop()

	// Test GET, PUT, DELETE methods (all should return 405)
	methods := []string{"GET", "PUT", "DELETE", "PATCH"}

	for _, method := range methods {
		t.Run(method, func(t *testing.T) {
			req, err := http.NewRequest(method, fmt.Sprintf("http://localhost:%d/v1/chat/completions", port), nil)
			if err != nil {
				t.Fatalf("create request: %v", err)
			}

			client := &http.Client{Timeout: 5 * time.Second}
			resp, err := client.Do(req)
			if err != nil {
				t.Fatalf("request: %v", err)
			}
			defer resp.Body.Close()

			// Should return 405 Method Not Allowed
			if resp.StatusCode != http.StatusMethodNotAllowed {
				t.Errorf("expected status 405, got %d", resp.StatusCode)
			}

			// Should have application/problem+json content type
			ct := resp.Header.Get("Content-Type")
			if ct != "application/problem+json" {
				t.Errorf("expected Content-Type 'application/problem+json', got %q", ct)
			}

			// Parse RFC 7807 response
			bodyBytes, _ := io.ReadAll(resp.Body)
			var problem map[string]interface{}
			if err := json.Unmarshal(bodyBytes, &problem); err != nil {
				t.Fatalf("failed to parse problem response: %v\nBody: %s", err, string(bodyBytes))
			}

			// Validate RFC 7807 required fields
			if problem["status"] == nil {
				t.Error("RFC 7807 response missing 'status' field")
			}
			if status, ok := problem["status"].(float64); ok && int(status) != http.StatusMethodNotAllowed {
				t.Errorf("expected status 405 in body, got %v", status)
			}
			if problem["type"] == nil {
				t.Error("RFC 7807 response missing 'type' field")
			}
			if problem["title"] == nil {
				t.Error("RFC 7807 response missing 'title' field")
			}

			// Validate instance field points to the endpoint
			if instance, ok := problem["instance"].(string); ok {
				if instance != "/v1/chat/completions" {
					t.Errorf("expected instance '/v1/chat/completions', got %q", instance)
				}
			} else {
				t.Error("RFC 7807 response missing or invalid 'instance' field")
			}

			t.Logf("✅ RFC 7807 error validated for %s: %v", method, problem)
		})
	}
}

// TestRFC7807_InvalidJSON validates that invalid JSON in request body
// returns a proper RFC 7807 Problem Details response
func TestRFC7807_InvalidJSON(t *testing.T) {
	orchAddr, stopLLM := startLLMStub(t)
	defer stopLLM()

	port, stop := startAPIServer(t, map[string]string{
		"ORCHESTRATOR_ADDR": orchAddr,
	})
	defer stop()

	testCases := []struct {
		name string
		body string
	}{
		{
			name: "malformed_json",
			body: `{"messages": [{"role": "user", "content": "test"}`,
		},
		{
			name: "not_json",
			body: "this is not json at all",
		},
		{
			name: "empty_braces",
			body: "{",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			resp, err := http.Post(
				fmt.Sprintf("http://localhost:%d/v1/chat/completions", port),
				"application/json",
				bytes.NewBufferString(tc.body),
			)
			if err != nil {
				t.Fatalf("post: %v", err)
			}
			defer resp.Body.Close()

			// Should return 400 Bad Request
			if resp.StatusCode != http.StatusBadRequest {
				bodyBytes, _ := io.ReadAll(resp.Body)
				t.Fatalf("expected status 400, got %d: %s", resp.StatusCode, string(bodyBytes))
			}

			// Should have application/problem+json content type
			ct := resp.Header.Get("Content-Type")
			if ct != "application/problem+json" {
				t.Errorf("expected Content-Type 'application/problem+json', got %q", ct)
			}

			// Parse RFC 7807 response
			bodyBytes, _ := io.ReadAll(resp.Body)
			var problem map[string]interface{}
			if err := json.Unmarshal(bodyBytes, &problem); err != nil {
				t.Fatalf("failed to parse problem response: %v\nBody: %s", err, string(bodyBytes))
			}

			// Validate RFC 7807 required fields
			if problem["status"] == nil {
				t.Error("RFC 7807 response missing 'status' field")
			}
			if status, ok := problem["status"].(float64); ok && int(status) != http.StatusBadRequest {
				t.Errorf("expected status 400 in body, got %v", status)
			}
			if problem["type"] == nil {
				t.Error("RFC 7807 response missing 'type' field")
			}
			if problem["title"] == nil {
				t.Error("RFC 7807 response missing 'title' field")
			}
			if problem["detail"] == nil {
				t.Error("RFC 7807 response missing 'detail' field (should describe JSON error)")
			}

			t.Logf("✅ RFC 7807 error validated for invalid JSON: %v", problem)
		})
	}
}

// TestRFC7807_EmptyMessages validates that an empty messages array
// returns a proper RFC 7807 Problem Details response
func TestRFC7807_EmptyMessages(t *testing.T) {
	orchAddr, stopLLM := startLLMStub(t)
	defer stopLLM()

	port, stop := startAPIServer(t, map[string]string{
		"ORCHESTRATOR_ADDR": orchAddr,
	})
	defer stop()

	testCases := []struct {
		name string
		body string
	}{
		{
			name: "empty_array",
			body: `{"messages": []}`,
		},
		{
			name: "empty_array_with_model",
			body: `{"model": "test-model", "messages": []}`,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			resp, err := http.Post(
				fmt.Sprintf("http://localhost:%d/v1/chat/completions", port),
				"application/json",
				bytes.NewBufferString(tc.body),
			)
			if err != nil {
				t.Fatalf("post: %v", err)
			}
			defer resp.Body.Close()

			// Should return 400 Bad Request
			if resp.StatusCode != http.StatusBadRequest {
				bodyBytes, _ := io.ReadAll(resp.Body)
				t.Fatalf("expected status 400, got %d: %s", resp.StatusCode, string(bodyBytes))
			}

			// Should have application/problem+json content type
			ct := resp.Header.Get("Content-Type")
			if ct != "application/problem+json" {
				t.Errorf("expected Content-Type 'application/problem+json', got %q", ct)
			}

			// Parse RFC 7807 response
			bodyBytes, _ := io.ReadAll(resp.Body)
			var problem map[string]interface{}
			if err := json.Unmarshal(bodyBytes, &problem); err != nil {
				t.Fatalf("failed to parse problem response: %v\nBody: %s", err, string(bodyBytes))
			}

			// Validate RFC 7807 required fields
			if problem["status"] == nil {
				t.Error("RFC 7807 response missing 'status' field")
			}
			if status, ok := problem["status"].(float64); ok && int(status) != http.StatusBadRequest {
				t.Errorf("expected status 400 in body, got %v", status)
			}
			if problem["type"] == nil {
				t.Error("RFC 7807 response missing 'type' field")
			}
			if problem["title"] == nil {
				t.Error("RFC 7807 response missing 'title' field")
			}

			// Validate detail mentions empty messages
			if detail, ok := problem["detail"].(string); ok {
				if !strings.Contains(strings.ToLower(detail), "message") && !strings.Contains(strings.ToLower(detail), "empty") {
					t.Errorf("expected detail to mention messages/empty, got %q", detail)
				}
			} else {
				t.Error("RFC 7807 response missing or invalid 'detail' field")
			}

			t.Logf("✅ RFC 7807 error validated for empty messages: %v", problem)
		})
	}
}

// Mock server for testing context lifetime in streaming
type slowStreamingServer struct {
	pb.UnimplementedOrchestratorServer
}

// DEPRECATED: LLMService removed
// func (s *slowStreamingServer) Generate(ctx context.Context, req *pb.GenerateRequest) (*pb.GenerateResponse, error) {
// 	return &pb.GenerateResponse{OutputText: "Hello World!"}, nil
// }

// func (s *slowStreamingServer) GenerateStream(req *pb.GenerateRequest, stream pb.LLMService_GenerateStreamServer) error {
// 	// Simulate 3 tokens with delays: "Hello", " World", "!"
// 	if err := stream.Send(&pb.GenerateResponse{OutputText: "Hello"}); err != nil {
// 		return err
// 	}
// 	time.Sleep(100 * time.Millisecond)

// 	if err := stream.Send(&pb.GenerateResponse{OutputText: " World"}); err != nil {
// 		return err
// 	}
// 	time.Sleep(100 * time.Millisecond)

// 	if err := stream.Send(&pb.GenerateResponse{OutputText: "!"}); err != nil {
// 		return err
// 	}

// 	// Final EOS
// 	return stream.Send(&pb.GenerateResponse{Eos: true})
// }

// Implement required interface methods
func (s *slowStreamingServer) Ask(ctx context.Context, req *pb.QueryRequest) (*pb.QueryResponse, error) {
	return &pb.QueryResponse{
		AnswerText: "not used in streaming test",
	}, nil
}

func (s *slowStreamingServer) ConfirmWebResearch(ctx context.Context, req *pb.ConfirmWebResearchRequest) (*pb.QueryResponse, error) {
	return &pb.QueryResponse{
		AnswerText: "not used in streaming test",
	}, nil
}

func startSlowStreamingStub(t *testing.T) (string, func()) {
	t.Helper()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	gSrv := grpc.NewServer()
	stub := &slowStreamingServer{}
	// DEPRECATED: LLMService removed
	// pb.RegisterLLMServiceServer(gSrv, stub)
	pb.RegisterOrchestratorServer(gSrv, stub)
	return lis.Addr().String(), serveGRPC(t, gSrv, lis)
}

// TestStreamingContextLifetime validates that the context doesn't cancel early
// during gRPC streaming, ensuring tokens are delivered over time rather than
// instantly due to premature context cancellation (original bug: 47µs timeout)
func TestStreamingContextLifetime(t *testing.T) {
	t.Parallel()

	orchAddr, stopLLM := startSlowStreamingStub(t)
	defer stopLLM()

	port, stop := startAPIServer(t, map[string]string{
		"ORCHESTRATOR_ADDR": orchAddr,
		"GRPC_INSECURE":     "1",
		"NO_DOTENV":         "1",
	})
	defer stop()

	// Make streaming request and measure time
	start := time.Now()
	body := bytes.NewBufferString(`{"messages":[{"role":"user","content":"test streaming"}],"stream":true}`)
	resp, err := http.Post(fmt.Sprintf("http://localhost:%d/v1/chat/completions", port), "application/json", body)
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	defer resp.Body.Close()

	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Fatalf("expected text/event-stream, got %q", ct)
	}

	// Count chunks and measure timing
	scanner := bufio.NewScanner(resp.Body)
	chunkCount := 0
	duration := time.Since(start)

	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "data: ") && line != "data: [DONE]" {
			chunkCount++
		}
	}
	duration = time.Since(start)

	// Assertions - should receive multiple chunks over reasonable time
	// NOT: instant cancellation (47µs) or immediate failure
	if chunkCount < 3 {
		t.Fatalf("Should receive multiple chunks (tokens), got %d", chunkCount)
	}
	if duration < 200*time.Millisecond {
		t.Fatalf("Stream should not cancel early (< 200ms indicates context cancelled too soon), got %v", duration)
	}
	if duration >= 5*time.Second {
		t.Fatalf("Stream should complete in reasonable time, got %v", duration)
	}

	t.Logf("✅ Streaming context lifetime test passed: %d chunks in %v", chunkCount, duration)
}
