// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// cmd/api_server/main.go
package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"net"
	urlpkg "net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/valyala/fasthttp"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/connectivity"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/keepalive"
	"google.golang.org/grpc/status"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/grpcutil"
	llmservice "github.com/mfahsold/fluxibri_core/pkg/llm_service"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/metrics"
	"github.com/mfahsold/fluxibri_core/pkg/portutil"
	"github.com/mfahsold/fluxibri_core/pkg/voice"
	pb "github.com/mfahsold/fluxibri_core/proto/fluxibri/orchestrator"
	voicepb "github.com/mfahsold/fluxibri_core/proto/fluxibri/voice"
	"github.com/redis/go-redis/v9"
	"github.com/spf13/viper"
)

var listenAndServe = fasthttp.ListenAndServe

func dialGRPC(ctx context.Context, target string, timeout time.Duration, opts ...grpc.DialOption) (*grpc.ClientConn, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	dialCtx := ctx
	var cancel context.CancelFunc
	if timeout > 0 {
		dialCtx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	conn, err := grpc.NewClient(target, opts...)
	if err != nil {
		return nil, err
	}
	conn.Connect()
	for {
		state := conn.GetState()
		if state == connectivity.Ready {
			return conn, nil
		}
		if state == connectivity.Shutdown {
			_ = conn.Close()
			return nil, fmt.Errorf("grpc connection to %s shut down", target)
		}
		if state == connectivity.Idle {
			conn.Connect()
		}
		if !conn.WaitForStateChange(dialCtx, state) {
			err := dialCtx.Err()
			_ = conn.Close()
			if err == nil {
				return nil, context.Canceled
			}
			return nil, err
		}
	}
}

func dialVoiceService(ctx context.Context) (voicepb.VoiceServiceClient, func(), error) {
	addr := viper.GetString("VOICE_SERVICE_ADDR")
	if addr == "" {
		host := viper.GetString("VOICE_SERVICE_HOST")
		if host == "" {
			host = "localhost"
		}
		port := viper.GetString("VOICE_SERVICE_PORT")
		if port == "" {
			port = "59052"
		}
		addr = net.JoinHostPort(host, port)
	}
	keep := keepalive.ClientParameters{Time: config.GRPCKeepaliveTime(), Timeout: config.GRPCKeepaliveTimeout(), PermitWithoutStream: true}
	conn, err := dialGRPC(ctx, addr, 5*time.Second, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithKeepaliveParams(keep))
	if err != nil {
		return nil, nil, err
	}
	client := voicepb.NewVoiceServiceClient(conn)
	cleanup := func() { _ = conn.Close() }
	return client, cleanup, nil
}

var dialVoiceServiceFunc = dialVoiceService

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Messages       []chatMessage `json:"messages"`
	Stream         bool          `json:"stream"`
	MaxTokens      int           `json:"max_tokens"`
	Temperature    float32       `json:"temperature"`
	ConversationID string        `json:"conversation_id,omitempty"`
}

type audioRequest struct {
	AudioPath  string `json:"audio_path"`
	Language   string `json:"language,omitempty"`
	SampleRate int    `json:"sample_rate,omitempty"`
	Channels   int    `json:"channels,omitempty"`
	Prompt     string `json:"prompt,omitempty"`
}

type voiceOrderRequest struct {
	Audio          []byte `json:"audio"`
	SampleRate     int    `json:"sample_rate,omitempty"`
	Channels       int    `json:"channels,omitempty"`
	Language       string `json:"language,omitempty"`
	ConversationID string `json:"conversation_id,omitempty"`
	LocationID     string `json:"location_id,omitempty"`
	EnableTTS      bool   `json:"enable_tts,omitempty"`
}

type voiceOrderResponse struct {
	UseLegacyPipeline  bool             `json:"use_legacy_pipeline"`
	Transcript         string           `json:"transcript"`
	ParsedText         string           `json:"parsed_text"`
	NeedsClarification bool             `json:"needs_clarification"`
	Items              []map[string]any `json:"items,omitempty"`
	TTSAudio           string           `json:"tts_audio,omitempty"`
	TTSEncoding        string           `json:"tts_encoding,omitempty"`
	SampleRate         int              `json:"sample_rate_hz,omitempty"`
	Channels           int              `json:"channels,omitempty"`
}

func RunE() error {
	if err := logging.InitFromEnv("info"); err != nil {
		return fmt.Errorf("init logger: %w", err)
	}
	defer logging.Shutdown()

	if err := config.LoadAll(); err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	// Optional Redis client for chat memory
	var rdb *redis.Client
	if opts, err := config.RedisOptions(); err == nil && opts != nil {
		rdb = redis.NewClient(opts)
		defer func() {
			if rdb != nil {
				_ = rdb.Close()
			}
		}()
	}

	orch := viper.GetString("ORCHESTRATOR_ADDR")
	if orch == "" {
		orch = "localhost:9000"
	}
	keep := keepalive.ClientParameters{Time: config.GRPCKeepaliveTime(), Timeout: config.GRPCKeepaliveTimeout(), PermitWithoutStream: true}
	creds, err := grpcutil.ClientTransportCredentials(orch)
	if err != nil {
		return fmt.Errorf("configure orchestrator TLS: %w", err)
	}
	conn, err := dialGRPC(context.Background(), orch, 5*time.Second,
		grpc.WithTransportCredentials(creds),
		grpc.WithKeepaliveParams(keep),
	)
	if err != nil {
		return fmt.Errorf("dial orchestrator: %w", err)
	}
	defer conn.Close()
	client := pb.NewLLMServiceClient(conn)
	timeout := config.ClientTimeout()

	var embSvc llmservice.Service // lazy init on first use
	if _, err := metrics.Start(":"+config.PrometheusPort(), nil); err != nil {
		log.Printf("metrics listen: %v", err)
	}
	defer func() { _ = metrics.Stop(context.Background()) }()

	handler := func(ctx *fasthttp.RequestCtx) {
		path := string(ctx.Path())
		switch {
		case strings.HasPrefix(path, "/v1/jobs/") && strings.HasSuffix(path, "/status"):
			if ctx.IsGet() {
				if rdb == nil {
					ctx.Error("job status unavailable", fasthttp.StatusServiceUnavailable)
					return
				}
				parts := strings.Split(path, "/")
				if len(parts) != 5 {
					ctx.Error("invalid job path", fasthttp.StatusBadRequest)
					return
				}
				jobID, err := urlpkg.QueryUnescape(parts[3])
				if err != nil || strings.TrimSpace(jobID) == "" {
					ctx.Error("invalid job id", fasthttp.StatusBadRequest)
					return
				}
				serveJobStatusSSE(ctx, rdb, jobID)
				return
			}
			ctx.Error("method not allowed", fasthttp.StatusMethodNotAllowed)
			return
		case path == "/api/v1/voice/webrtc/offer":
			if !ctx.IsPost() {
				ctx.Error("method not allowed", fasthttp.StatusMethodNotAllowed)
				return
			}
			if !config.VoiceWebRTCEnabled() {
				writeLegacyFallback(ctx, fasthttp.StatusServiceUnavailable, "disabled", "webrtc disabled via config")
				return
			}
			// Prefer the gRPC signaling bridge when available.
			token := config.VoiceSignalToken()
			if token != "" {
				authz := strings.TrimSpace(string(ctx.Request.Header.Peek("Authorization")))
				expected := "Bearer " + token
				if subtle.ConstantTimeCompare([]byte(authz), []byte(expected)) != 1 {
					writeLegacyFallback(ctx, fasthttp.StatusUnauthorized, "unauthorized", "missing or invalid token")
					return
				}
			}
			offer := string(ctx.PostBody())
			if client, cleanup, err := dialVoiceServiceFunc(context.Background()); err == nil {
				grpcCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				answer, grpcErr := client.NegotiateWebRTC(grpcCtx, &voicepb.WebRTCOffer{Sdp: offer})
				cancel()
				cleanup()
				if grpcErr == nil {
					ctx.Response.SetStatusCode(fasthttp.StatusOK)
					ctx.Response.Header.SetContentType("application/sdp")
					ctx.Response.Header.Set("Cache-Control", "no-store")
					if sid := strings.TrimSpace(answer.GetSessionId()); sid != "" {
						ctx.Response.Header.Set("Flux-Session-Id", sid)
					}
					ctx.Response.SetBodyString(answer.GetSdp())
					return
				}
				s := status.Convert(grpcErr)
				if s.Code() != codes.Unimplemented && s.Code() != codes.FailedPrecondition {
					writeLegacyFallback(ctx, fasthttp.StatusBadGateway, "grpc_negotiation_failed", s.Message())
					return
				}
			}
			\t\t\t\treturn
\t\t\t\t}
\t\t\t}
\t\t\t// Fall back to the HTTP bridge for older voice_service builds.
\t\t\tbase := viper.GetString("VOICE_SIGNAL_URL")
\t\t\tif base == "" {
\t\t\t\tif addr := viper.GetString("VOICE_SIGNAL_ADDR"); addr != "" {
\t\t\t\t\tbase = "http://" + addr
\t\t\t\t}
\t\t\t}
\t\t\tif base == "" {
				writeLegacyFallback(ctx, fasthttp.StatusNotImplemented, "unconfigured", "voice signaling not configured")
				return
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
			ctx.Response.SetStatusCode(resp.StatusCode())
			ct := string(resp.Header.ContentType())
			if ct == "" {
				ct = "application/sdp"
			}
			ctx.Response.Header.SetContentType(ct)
			ctx.Response.Header.Set("Cache-Control", "no-store")
			ctx.Response.SetBodyRaw(resp.Body())
			return

		case path == "/v1/models":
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

		case path == "/v1/chat/completions":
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
			// apply chat memory when a conversation_id is present
			if rdb != nil && strings.TrimSpace(req.ConversationID) != "" {
				if hist := buildHistoryPrompt(rdb, req.ConversationID); hist != "" {
					prompt = hist + "\n" + prompt
				}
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

				var acc strings.Builder
				ctx.SetBodyStreamWriter(func(w *bufio.Writer) {
					for {
						res, err := stream.Recv()
						if err != nil {
							fmt.Fprintf(w, "data: [DONE]\n\n")
							w.Flush()
							if rdb != nil && strings.TrimSpace(req.ConversationID) != "" {
								persistChatTurn(rdb, req.ConversationID, last.Content, acc.String())
							}
							return
						}
						if t := res.GetOutputText(); t != "" {
							acc.WriteString(t)
						}
						payload, _ := json.Marshal(map[string]any{
							"choices": []map[string]any{{"delta": map[string]string{"content": res.GetOutputText()}}},
						})
						fmt.Fprintf(w, "data: %s\n\n", payload)
						w.Flush()
						if res.GetEos() {
							fmt.Fprintf(w, "data: [DONE]\n\n")
							w.Flush()
							if rdb != nil && strings.TrimSpace(req.ConversationID) != "" {
								persistChatTurn(rdb, req.ConversationID, last.Content, acc.String())
							}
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
			if rdb != nil && strings.TrimSpace(req.ConversationID) != "" {
				persistChatTurn(rdb, req.ConversationID, last.Content, res.GetOutputText())
			}
			body, _ := json.Marshal(reply)
			ctx.Response.Header.SetContentType("application/json")
			ctx.Response.SetBodyRaw(body)

		case path == "/v1/embeddings":
			if !ctx.IsPost() {
				ctx.Error("method not allowed", fasthttp.StatusMethodNotAllowed)
				return
			}
			if embSvc == nil {
				// Try to initialize on-demand; tolerate failure gracefully
				if svc, err := llmservice.NewFromEnv(""); err == nil {
					embSvc = svc
				}
			}
			if embSvc == nil {
				ctx.Error("embedding service unavailable", fasthttp.StatusServiceUnavailable)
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

		case path == "/v1/audio/transcriptions":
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

		case path == "/v1/audio/status":
			if !ctx.IsGet() {
				ctx.Error("method not allowed", fasthttp.StatusMethodNotAllowed)
				return
			}
			status := voice.StatusFromEnv()
			body, _ := json.Marshal(status)
			ctx.Response.Header.SetContentType("application/json")
			ctx.Response.SetBodyRaw(body)

		case path == "/api/v1/voice-order":
			if !ctx.IsPost() {
				ctx.Error("method not allowed", fasthttp.StatusMethodNotAllowed)
				return
			}
			var req voiceOrderRequest
			if err := json.Unmarshal(ctx.PostBody(), &req); err != nil {
				ctx.Error("bad request", fasthttp.StatusBadRequest)
				return
			}
			if len(req.Audio) == 0 {
				ctx.Error("audio required", fasthttp.StatusBadRequest)
				return
			}
			c, cancel := context.WithTimeout(context.Background(), timeout)
			defer cancel()
			voiceClient, cleanup, err := dialVoiceService(c)
			if err != nil {
				ctx.Error(err.Error(), fasthttp.StatusBadGateway)
				return
			}
			defer cleanup()
			blob := &voicepb.AudioBlob{
				Data:         req.Audio,
				Encoding:     voicepb.AudioEncoding_AUDIO_ENCODING_LINEAR16,
				SampleRateHz: int32(req.SampleRate),
				Channels:     int32(req.Channels),
			}
			resp, err := voiceClient.ProcessVoiceOrder(c, &voicepb.ProcessVoiceOrderRequest{
				Audio:          blob,
				ConversationId: req.ConversationID,
				LocationId:     req.LocationID,
				EnableTts:      req.EnableTTS,
			})
			if err != nil {
				ctx.Error(err.Error(), fasthttp.StatusBadGateway)
				return
			}
			out := voiceOrderResponse{
				UseLegacyPipeline:  false,
				Transcript:         resp.GetTranscript(),
				ParsedText:         resp.GetParsedText(),
				NeedsClarification: resp.GetNeedsClarification(),
			}
			if audio := resp.GetTts(); audio != nil && len(audio.GetData()) > 0 {
				out.TTSAudio = base64.StdEncoding.EncodeToString(audio.GetData())
				out.TTSEncoding = "base64_wav"
				out.SampleRate = int(audio.GetSampleRateHz())
				out.Channels = int(audio.GetChannels())
			}
			body, _ := json.Marshal(out)
			ctx.Response.Header.SetContentType("application/json")
			ctx.Response.SetBodyRaw(body)

		default:
			ctx.Error("not found", fasthttp.StatusNotFound)
		}
	}

	port := viper.GetString("API_PORT")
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

// buildHistoryPrompt reads recent chat messages from Redis and formats them
// into a lightweight conversation preamble for LLM prompts.
func buildHistoryPrompt(rdb *redis.Client, convID string) string {
	if rdb == nil || strings.TrimSpace(convID) == "" {
		return ""
	}
	key := "chat:" + convID + ":msgs"
	max := 30
	if v := strings.TrimSpace(viper.GetString("CHAT_HISTORY_MAX")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			max = n
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	vals, err := rdb.LRange(ctx, key, -int64(max), -1).Result()
	if err != nil || len(vals) == 0 {
		return ""
	}
	var b strings.Builder
	b.Grow(256)
	b.WriteString("System: You are the Fluxibri Assistant.\n")
	for _, v := range vals {
		var m chatMessage
		if json.Unmarshal([]byte(v), &m) != nil || m.Content == "" {
			continue
		}
		role := m.Role
		if role == "" {
			role = "user"
		}
		b.WriteString(strings.Title(role))
		b.WriteString(": ")
		b.WriteString(m.Content)
		b.WriteByte('\n')
	}
	return b.String()
}

// persistChatTurn appends the user and assistant messages to the Redis chat
// list for the given conversation id and applies TTL + size trimming.
func persistChatTurn(rdb *redis.Client, convID, user, assistant string) {
	if rdb == nil || strings.TrimSpace(convID) == "" {
		return
	}
	key := "chat:" + convID + ":msgs"
	ttl := 86400
	if v := strings.TrimSpace(viper.GetString("CHAT_TTL_SEC")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			ttl = n
		}
	}
	max := 30
	if v := strings.TrimSpace(viper.GetString("CHAT_HISTORY_MAX")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			max = n
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	pipe := rdb.TxPipeline()
	if strings.TrimSpace(user) != "" {
		urec, _ := json.Marshal(chatMessage{Role: "user", Content: user})
		pipe.RPush(ctx, key, string(urec))
	}
	if strings.TrimSpace(assistant) != "" {
		arec, _ := json.Marshal(chatMessage{Role: "assistant", Content: assistant})
		pipe.RPush(ctx, key, string(arec))
	}
	pipe.LTrim(ctx, key, -int64(max), -1)
	pipe.Expire(ctx, key, time.Duration(ttl)*time.Second)
	_, _ = pipe.Exec(ctx)
}

func serveJobStatusSSE(ctx *fasthttp.RequestCtx, rdb *redis.Client, jobID string) {
	ctx.Response.Header.Set("Content-Type", "text/event-stream")
	ctx.Response.Header.Set("Cache-Control", "no-cache")
	ctx.Response.Header.Set("Connection", "keep-alive")
	ctx.Response.SetStatusCode(fasthttp.StatusOK)
	ctx.SetBodyStreamWriter(func(w *bufio.Writer) {
		streamCtx, cancel := context.WithCancel(context.Background())
		defer cancel()
		defer w.Flush()
		if hash, err := rdb.HGetAll(streamCtx, "job_status:"+jobID).Result(); err == nil && len(hash) > 0 {
			if payload, err := statusSnapshotPayload(jobID, hash); err == nil && len(payload) > 0 {
				_ = writeSSEEvent(w, payload)
			}
		}
		sub := rdb.Subscribe(streamCtx, "status:"+jobID)
		defer sub.Close()
		if _, err := sub.ReceiveTimeout(streamCtx, 5*time.Second); err != nil {
			return
		}
		for {
			msg, err := sub.ReceiveMessage(streamCtx)
			if err != nil {
				return
			}
			if err := writeSSEEvent(w, []byte(msg.Payload)); err != nil {
				return
			}
		}
	})
}

func statusSnapshotPayload(jobID string, hash map[string]string) ([]byte, error) {
	if len(hash) == 0 {
		return nil, nil
	}
	event := strings.ToUpper(hash["state"])
	if event == "" {
		event = strings.ToUpper(hash["last_event"])
	}
	if event == "" {
		event = "UNKNOWN"
	}
	payload := map[string]any{
		"event":  event,
		"job_id": jobID,
		"ts":     hash["updated_ts"],
	}
	for k, v := range hash {
		if k == "state" || k == "updated_ts" || k == "last_event" {
			continue
		}
		payload[k] = v
	}
	return json.Marshal(payload)
}

func writeSSEEvent(w *bufio.Writer, data []byte) error {
	if len(data) == 0 {
		return nil
	}
	lines := bytes.Split(data, []byte{'\n'})
	for _, line := range lines {
		if _, err := w.WriteString("data: "); err != nil {
			return err
		}
		if _, err := w.Write(line); err != nil {
			return err
		}
		if err := w.WriteByte('\n'); err != nil {
			return err
		}
	}
	if _, err := w.WriteString("\n"); err != nil {
		return err
	}
	return w.Flush()
}

func main() {
	if err := RunE(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
