package main

import (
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

	"github.com/mfahsold/llm_local/pkg/config"
	"github.com/mfahsold/llm_local/pkg/voicesvc"
	pb "github.com/mfahsold/llm_local/proto/fluxibri/orchestrator"
	voicepb "github.com/mfahsold/llm_local/proto/fluxibri/voice"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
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
	pb.RegisterLLMServiceServer(gSrv, llmStub{})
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
	if got := resp.Header.Get("Flux-Session-Id"); got != "sess-123" {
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
	if hdr := resp.Header.Get("Flux-Session-Id"); hdr != "" {
		t.Fatalf("expected no session header, got %q", hdr)
	}
}
