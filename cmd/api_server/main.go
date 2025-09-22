// cmd/api_server/main.go
package main

import (
	"bufio"
	"context"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/valyala/fasthttp"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/keepalive"

	"github.com/mfahsold/llm_local/pkg/config"
	llmservice "github.com/mfahsold/llm_local/pkg/llm_service"
	"github.com/mfahsold/llm_local/pkg/logging"
	"github.com/mfahsold/llm_local/pkg/metrics"
	"github.com/mfahsold/llm_local/pkg/portutil"
	"github.com/mfahsold/llm_local/pkg/voice"
	pb "github.com/mfahsold/llm_local/proto/fluxibri/orchestrator"
)

var listenAndServe = fasthttp.ListenAndServe

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Messages    []chatMessage `json:"messages"`
	Stream      bool          `json:"stream"`
	MaxTokens   int           `json:"max_tokens"`
	Temperature float32       `json:"temperature"`
}

type audioRequest struct {
	AudioPath  string `json:"audio_path"`
	Language   string `json:"language,omitempty"`
	SampleRate int    `json:"sample_rate,omitempty"`
	Channels   int    `json:"channels,omitempty"`
	Prompt     string `json:"prompt,omitempty"`
}

func RunE() error {
	if err := logging.InitFromEnv("info"); err != nil {
		return fmt.Errorf("init logger: %w", err)
	}
	defer logging.Shutdown()

	orch := os.Getenv("ORCHESTRATOR_ADDR")
	if orch == "" {
		orch = "localhost:9000"
	}
	keep := keepalive.ClientParameters{Time: 5 * time.Minute, Timeout: 20 * time.Second}
	conn, err := grpc.Dial(orch,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithKeepaliveParams(keep),
	)
	if err != nil {
		return fmt.Errorf("dial orchestrator: %w", err)
	}
	defer conn.Close()
	client := pb.NewLLMServiceClient(conn)
	timeout := config.ClientTimeout()

	embSvc, _ := llmservice.NewFromEnv("") // darf nil sein
	if _, err := metrics.Start(":"+config.PrometheusPort(), nil); err != nil {
		log.Printf("metrics listen: %v", err)
	}
	defer func() { _ = metrics.Stop(context.Background()) }()

	handler := func(ctx *fasthttp.RequestCtx) {
		switch string(ctx.Path()) {
		case "/api/v1/voice/webrtc/offer":
			if !ctx.IsPost() {
				ctx.Error("method not allowed", fasthttp.StatusMethodNotAllowed)
				return
			}
			if !config.VoiceWebRTCEnabled() {
				writeLegacyFallback(ctx, fasthttp.StatusServiceUnavailable, "disabled", "webrtc disabled via config")
				return
			}
			// Bridge kiosk SDP offers to the voice_service signaling endpoint.
			// Configure VOICE_SIGNAL_URL (e.g., http://127.0.0.1:59100) or VOICE_SIGNAL_ADDR (host:port)
			// The voice_service must expose /webrtc/offer on that base URL.
			base := os.Getenv("VOICE_SIGNAL_URL")
			if base == "" {
				if addr := os.Getenv("VOICE_SIGNAL_ADDR"); addr != "" {
					base = "http://" + addr
				}
			}
			if base == "" {
				writeLegacyFallback(ctx, fasthttp.StatusNotImplemented, "unconfigured", "voice signaling not configured")
				return
			}
			token := config.VoiceSignalToken()
			if token != "" {
				authz := strings.TrimSpace(string(ctx.Request.Header.Peek("Authorization")))
				expected := "Bearer " + token
				if subtle.ConstantTimeCompare([]byte(authz), []byte(expected)) != 1 {
					writeLegacyFallback(ctx, fasthttp.StatusUnauthorized, "unauthorized", "missing or invalid token")
					return
				}
			}
			target := base + "/webrtc/offer"
			var req fasthttp.Request
			var resp fasthttp.Response
			req.Header.SetMethod(fasthttp.MethodPost)
			req.Header.SetContentType("application/sdp")
			req.SetRequestURI(target)
			req.SetBody(ctx.PostBody())
			if token != "" {
				req.Header.Set("Authorization", "Bearer "+token)
			}
			client := fasthttp.Client{ReadTimeout: 5 * time.Second, WriteTimeout: 5 * time.Second}
			deadline := time.Now().Add(5 * time.Second)
			if err := client.DoDeadline(&req, &resp, deadline); err != nil {
				writeLegacyFallback(ctx, fasthttp.StatusBadGateway, "signaling_error", err.Error())
				return
			}
			if status := resp.StatusCode(); status >= 400 {
				writeLegacyFallback(ctx, status, "negotiation_failed", string(resp.Body()))
				return
			}
			// Mirror response (SDP answer expected)
			ctx.Response.SetStatusCode(resp.StatusCode())
			// Preserve content-type if provided, else default to application/sdp
			ct := string(resp.Header.ContentType())
			if ct == "" {
				ct = "application/sdp"
			}
			ctx.Response.Header.SetContentType(ct)
			ctx.Response.Header.Set("Cache-Control", "no-store")
			ctx.Response.SetBodyRaw(resp.Body())
			return

		case "/v1/models":
			if !ctx.IsGet() {
				ctx.Error("method not allowed", fasthttp.StatusMethodNotAllowed)
				return
			}
			status := voice.StatusFromEnv()
			modelID := status.ModelName
			if modelID == "" {
				modelID = "unknown-voice-model"
			}
			resp := map[string]any{
				"data": []map[string]any{
					{
						"id":          modelID,
						"object":      "model",
						"owned_by":    "fluxibri",
						"ready":       status.Ready,
						"type":        "transcription",
						"binary":      status.BinaryExec,
						"ffmpeg":      status.FFmpegPath,
						"sample_rate": status.SampleRate,
						"channels":    status.Channels,
					},
				},
			}
			if issues := status.Issues(); len(issues) > 0 {
				resp["warnings"] = issues
			}
			body, _ := json.Marshal(resp)
			ctx.Response.Header.SetContentType("application/json")
			ctx.Response.SetBodyRaw(body)

		case "/v1/chat/completions":
			if !ctx.IsPost() {
				ctx.Error("method not allowed", fasthttp.StatusMethodNotAllowed)
				return
			}
			var req chatRequest
			if err := json.Unmarshal(ctx.PostBody(), &req); err != nil {
				ctx.Error("bad request", fasthttp.StatusBadRequest)
				return
			}
			if len(req.Messages) == 0 {
				ctx.Error("empty message", fasthttp.StatusBadRequest)
				return
			}

			last := req.Messages[len(req.Messages)-1]
			prompt := last.Content
			role := last.Role
			if role == "" {
				role = "user"
			}
			gReq := &pb.GenerateRequest{
				Prompt:      prompt,
				MaxTokens:   int32(req.MaxTokens),
				Temperature: req.Temperature,
				Role:        role,
			}

			if req.Stream {
				c, cancel := context.WithTimeout(context.Background(), timeout)
				defer cancel()
				stream, err := client.GenerateStream(c, gReq)
				if err != nil {
					ctx.Error(err.Error(), fasthttp.StatusInternalServerError)
					return
				}
				ctx.Response.Header.Set("Content-Type", "text/event-stream")
				ctx.Response.Header.Set("Cache-Control", "no-cache")

				ctx.SetBodyStreamWriter(func(w *bufio.Writer) {
					for {
						res, err := stream.Recv()
						if err != nil {
							fmt.Fprintf(w, "data: [DONE]\n\n")
							w.Flush()
							return
						}
						payload, _ := json.Marshal(map[string]any{
							"choices": []map[string]any{
								{"delta": map[string]string{"content": res.GetOutputText()}},
							},
						})
						fmt.Fprintf(w, "data: %s\n\n", payload)
						w.Flush()
						if res.GetEos() {
							fmt.Fprintf(w, "data: [DONE]\n\n")
							w.Flush()
							return
						}
					}
				})
				return
			}

			c, cancel := context.WithTimeout(context.Background(), timeout)
			defer cancel()
			res, err := client.Generate(c, gReq)
			if err != nil {
				ctx.Error(err.Error(), fasthttp.StatusInternalServerError)
				return
			}
			reply := map[string]any{
				"choices": []map[string]any{{
					"message":       map[string]string{"role": "assistant", "content": res.GetOutputText()},
					"finish_reason": "stop",
					"index":         0,
				}},
			}
			body, _ := json.Marshal(reply)
			ctx.Response.Header.SetContentType("application/json")
			ctx.Response.SetBodyRaw(body)

		case "/v1/embeddings":
			if !ctx.IsPost() {
				ctx.Error("method not allowed", fasthttp.StatusMethodNotAllowed)
				return
			}
			if embSvc == nil {
				ctx.Error("embedding service unavailable", fasthttp.StatusInternalServerError)
				return
			}
			var in struct {
				Input string `json:"input"`
			}
			if err := json.Unmarshal(ctx.PostBody(), &in); err != nil {
				ctx.Error("bad request", fasthttp.StatusBadRequest)
				return
			}
			vec, err := embSvc.Embed(in.Input)
			if err != nil {
				ctx.Error(err.Error(), fasthttp.StatusInternalServerError)
				return
			}
			reply := map[string]any{"data": []map[string]any{{"embedding": vec}}}
			body, _ := json.Marshal(reply)
			ctx.Response.Header.SetContentType("application/json")
			ctx.Response.SetBodyRaw(body)

		case "/v1/audio/transcriptions":
			if !ctx.IsPost() {
				ctx.Error("method not allowed", fasthttp.StatusMethodNotAllowed)
				return
			}
			var req audioRequest
			if err := json.Unmarshal(ctx.PostBody(), &req); err != nil {
				ctx.Error("bad request", fasthttp.StatusBadRequest)
				return
			}
			if req.AudioPath == "" {
				ctx.Error("audio_path required", fasthttp.StatusBadRequest)
				return
			}
			c, cancel := context.WithTimeout(context.Background(), timeout)
			defer cancel()
			resp, err := client.Transcribe(c, &pb.TranscribeRequest{
				AudioPath:  req.AudioPath,
				Language:   req.Language,
				SampleRate: int32(req.SampleRate),
				Channels:   int32(req.Channels),
				Prompt:     req.Prompt,
			})
			if err != nil {
				ctx.Error(err.Error(), fasthttp.StatusInternalServerError)
				return
			}
			segments := make([]map[string]any, len(resp.GetSegments()))
			for i, seg := range resp.GetSegments() {
				segments[i] = map[string]any{
					"start": seg.GetStart(),
					"end":   seg.GetEnd(),
					"text":  seg.GetText(),
				}
			}
			body, _ := json.Marshal(map[string]any{
				"text":     resp.GetTranscript(),
				"segments": segments,
			})
			ctx.Response.Header.SetContentType("application/json")
			ctx.Response.SetBodyRaw(body)

		case "/v1/audio/status":
			if !ctx.IsGet() {
				ctx.Error("method not allowed", fasthttp.StatusMethodNotAllowed)
				return
			}
			status := voice.StatusFromEnv()
			body, _ := json.Marshal(status)
			ctx.Response.Header.SetContentType("application/json")
			ctx.Response.SetBodyRaw(body)

		default:
			ctx.Error("not found", fasthttp.StatusNotFound)
		}
	}

	port := os.Getenv("API_PORT")
	if port == "" {
		port = "8100"
	}
	if p, err := strconv.Atoi(port); err == nil && !portutil.IsFree(p) {
		return fmt.Errorf("port %d busy", p)
	}
	logging.Logger.Sugar().Infof("OpenAI-compatible API listening on :%s", port)
	// Emit a plain stdout line so integration tests waiting on the ready message do not
	// depend on the structured logger configuration.
	fmt.Printf("OpenAI-compatible API listening on :%s\n", port)
	if err := listenAndServe(":"+port, handler); err != nil {
		return err
	}
	return nil
}

type legacyFallbackPayload struct {
	UseLegacyPipeline bool   `json:"use_legacy_pipeline"`
	Reason            string `json:"reason,omitempty"`
	Message           string `json:"message,omitempty"`
}

func writeLegacyFallback(ctx *fasthttp.RequestCtx, status int, reason, message string) {
	if status == 0 {
		status = fasthttp.StatusServiceUnavailable
	}
	if reason == "" {
		reason = "unknown"
	}
	metrics.VoiceFallbacks.WithLabelValues(reason).Inc()
	payload := legacyFallbackPayload{UseLegacyPipeline: true, Reason: reason}
	if message != "" {
		payload.Message = message
	}
	body, _ := json.Marshal(payload)
	ctx.Response.SetStatusCode(status)
	ctx.Response.Header.SetContentType("application/json")
	ctx.Response.Header.Set("Cache-Control", "no-store")
	ctx.Response.SetBody(body)
}

func main() {
	if err := RunE(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
