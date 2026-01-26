// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// cmd/api_server/main.go
package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/viper"
	"github.com/valyala/fasthttp"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/status"

	pb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"
	voicepb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/voice"
	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/discovery"
	errpkg "github.com/mfahsold/fluxibri_core/pkg/errors"
	"github.com/mfahsold/fluxibri_core/pkg/grpcutil"
	llmservice "github.com/mfahsold/fluxibri_core/pkg/llm_service"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/metrics"
	"github.com/mfahsold/fluxibri_core/pkg/modelcatalog"
	mnmonitor "github.com/mfahsold/fluxibri_core/pkg/multinode/monitor"
	"github.com/mfahsold/fluxibri_core/pkg/portutil"
	redisutil "github.com/mfahsold/fluxibri_core/pkg/redis"
	"github.com/mfahsold/fluxibri_core/pkg/voice"
	"github.com/mfahsold/fluxibri_core/products/energy-scheduler/core/energy"
	redisclient "github.com/redis/go-redis/v9"
	"github.com/sirupsen/logrus"
)

var listenAndServe = fasthttp.ListenAndServe

// Global hardware monitor instance
var hwMonitor *mnmonitor.Monitor

func dialGRPC(ctx context.Context, target string, timeout time.Duration, creds credentials.TransportCredentials, extras ...grpc.DialOption) (*grpc.ClientConn, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	opts := grpcutil.DefaultDialOptions(creds, append(extras, grpc.WithBlock())...)
	return grpc.DialContext(ctx, target, opts...)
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
	creds, err := grpcutil.ClientTransportCredentials(addr)
	if err != nil {
		return nil, nil, err
	}
	conn, err := dialGRPC(ctx, addr, 5*time.Second, creds)
	if err != nil {
		return nil, nil, err
	}
	client := voicepb.NewVoiceServiceClient(conn)
	cleanup := func() { _ = conn.Close() }
	return client, cleanup, nil
}

var dialVoiceServiceFunc = dialVoiceService

// chatContent can be either a string (simple text) or an array (multimodal with images)
type chatContent interface{}

type chatMessage struct {
	Role    string      `json:"role"`
	Content chatContent `json:"content"`
}

// GetTextContent extracts text from Content (handles both string and array formats)
func (m *chatMessage) GetTextContent() string {
	switch v := m.Content.(type) {
	case string:
		return v
	case []interface{}:
		// Multimodal format: [{"type":"text","text":"..."},{"type":"image_url",...}]
		for _, item := range v {
			if obj, ok := item.(map[string]interface{}); ok {
				if obj["type"] == "text" {
					if text, ok := obj["text"].(string); ok {
						return text
					}
				}
			}
		}
		return ""
	default:
		return ""
	}
}

type chatRequest struct {
	Messages       []chatMessage `json:"messages"`
	Model          string        `json:"model,omitempty"`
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

// OpenAI-compatible chat completion response structures (RFC 7807 + OpenAI API spec)

// ChatCompletionUsage tracks token counts (approximated via char count, can be upgraded)
type ChatCompletionUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

// ChatCompletionChoice represents a single choice in the completion response
type ChatCompletionChoice struct {
	Index        int          `json:"index"`
	Message      *chatMessage `json:"message,omitempty"`
	Delta        *chatMessage `json:"delta,omitempty"` // Used in streaming
	FinishReason string       `json:"finish_reason"`
}

// ChatCompletionResponse is the non-streaming response (OpenAI-compatible)
type ChatCompletionResponse struct {
	ID      string                 `json:"id"`
	Object  string                 `json:"object"` // "chat.completion"
	Created int64                  `json:"created"`
	Model   string                 `json:"model"`
	Choices []ChatCompletionChoice `json:"choices"`
	Usage   ChatCompletionUsage    `json:"usage"`
}

// ChatCompletionChunk is a streaming response chunk (OpenAI-compatible)
type ChatCompletionChunk struct {
	ID      string                 `json:"id"`
	Object  string                 `json:"object"` // "chat.completion.chunk"
	Created int64                  `json:"created"`
	Model   string                 `json:"model"`
	Choices []ChatCompletionChoice `json:"choices"`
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

	var modelCatalog *modelcatalog.Catalog
	{
		providers := make([]modelcatalog.Provider, 0, 2)
		kubeNamespaces := config.ModelCatalogNamespaces()
		kubeCfg := config.ModelCatalogKubeconfig()
		if kubeProvider, err := modelcatalog.NewKubeAIProvider(modelcatalog.KubeAIProviderConfig{
			KubeconfigPath: kubeCfg,
			Namespaces:     kubeNamespaces,
		}); err != nil {
			logging.Logger.Sugar().Warnw("kubeai model catalog disabled", "error", err)
		} else {
			logging.Logger.Sugar().Infow("kubeai model catalog enabled", "namespaces", kubeNamespaces)
			providers = append(providers, kubeProvider)
		}
		providers = append(providers, modelcatalog.NewStaticProvider(buildStaticModelEntries()))
		modelCatalog = modelcatalog.New(providers, config.ModelCatalogCacheTTL())
	}

	// Optional Redis client for chat memory and service discovery
	var rdb *redisclient.Client
	if opts, err := config.RedisOptions(); err != nil {
		logging.Logger.Sugar().Warnw("redis options unavailable", "error", err)
	} else if opts != nil {
		if client, connErr := redisutil.ConnectWithRetry(opts, 3); connErr != nil {
			logging.Logger.Sugar().Warnw("redis connection failed", "error", connErr)
		} else {
			rdb = client
			defer func() {
				_ = rdb.Close()
			}()
		}
	}

	orch := ""
	resolvedViaRegistry := false
	if config.ServiceRegistryEnabled() && rdb != nil {
		reg := discovery.NewRedisRegistry(rdb, config.ServiceRegistryTTL())
		lookupCtx, cancel := context.WithTimeout(context.Background(), config.ServiceRegistryDiscoverTimeout())
		addr, err := reg.ResolveAddr(lookupCtx, discovery.ServiceOrchestrator)
		cancel()
		if err == nil {
			orch = addr
			resolvedViaRegistry = true
		} else if !errors.Is(err, redisclient.Nil) {
			logging.Logger.Sugar().Warnw("service discovery orchestrator lookup failed", "error", err)
		}
	}
	if orch == "" {
		orch = config.GetStringWithFallback("ORCHESTRATOR_ADDR", "localhost:9000")
	}
	if resolvedViaRegistry {
		logging.Logger.Sugar().Infow("orchestrator endpoint resolved via service registry", "addr", orch)
	} else {
		logging.Logger.Sugar().Infow("orchestrator endpoint resolved via configuration", "addr", orch)
	}

	// Service Registry Registration for API Server instances
	var serviceRegistry *discovery.RedisRegistry
	var serviceInstanceID string
	var stopRegistry context.CancelFunc
	if config.ServiceRegistryEnabled() && rdb != nil {
		serviceRegistry = discovery.NewRedisRegistry(rdb, config.ServiceRegistryTTL())
		hostname, _ := os.Hostname()
		port := config.GetStringWithFallback("API_PORT", "8100")
		serviceInstanceID = fmt.Sprintf("api_server-%s-%d", hostname, os.Getpid())

		regCtx, regCancel := context.WithTimeout(context.Background(), config.ServiceRegistryDiscoverTimeout())
		if err := serviceRegistry.Register(regCtx, discovery.Instance{
			Service: "api_server",
			ID:      serviceInstanceID,
			Addr:    fmt.Sprintf("%s:%s", hostname, port),
			Metadata: map[string]string{
				"hostname": hostname,
				"port":     port,
				"type":     "http",
				"version":  "openai-compatible",
			},
		}); err != nil {
			logging.Logger.Sugar().Warnw("service registry registration failed", "service", "api_server", "instance", serviceInstanceID, "error", err)
			serviceInstanceID = ""
		} else {
			logging.Logger.Sugar().Infow("registered api_server service instance", "service", "api_server", "instance", serviceInstanceID, "addr", fmt.Sprintf("%s:%s", hostname, port))
			hbCtx, hbCancel := context.WithCancel(context.Background())
			stopRegistry = hbCancel
			go runAPIServerHeartbeat(hbCtx, serviceRegistry, serviceInstanceID)
		}
		regCancel()
	}

	creds, err := grpcutil.ClientTransportCredentials(orch)
	if err != nil {
		return fmt.Errorf("configure orchestrator TLS: %w", err)
	}
	conn, err := dialGRPC(context.Background(), orch, 5*time.Second, creds)
	if err != nil {
		return fmt.Errorf("dial orchestrator: %w", err)
	}
	defer conn.Close()
	orchClient := pb.NewOrchestratorClient(conn) // For Ask endpoint with citations
	timeout := config.ClientTimeout()

	var embSvc llmservice.Service // lazy init on first use
	if _, err := metrics.Start(":"+config.PrometheusPort(), nil); err != nil {
		log.Printf("metrics listen: %v", err)
	}
	defer func() { _ = metrics.Stop(context.Background()) }()

	// Initialize hardware monitor if multinode enabled
	if viper.GetBool("FLUXIBRI_MULTINODE_ENABLED") {
		nodeID := viper.GetString("FLUXIBRI_NODE_ID")
		if nodeID == "" {
			hostname, _ := os.Hostname()
			nodeID = hostname
		}
		monitorLogger := logrus.New()
		monitorLogger.SetLevel(logrus.InfoLevel)
		hwMonitor = mnmonitor.NewMonitor(nodeID, monitorLogger)
		if err := hwMonitor.Start(context.Background()); err != nil {
			logging.Logger.Sugar().Warnf("Failed to start hardware monitor: %v", err)
		} else {
			logging.Logger.Sugar().Infof("Hardware monitor started for node: %s", nodeID)
		}
	}

	// Initialize energy telemetry if enabled
	var energyHandler *energy.SSEHandler
	if viper.GetBool("ENERGY_TELEMETRY_ENABLED") {
		if err := energy.InitGlobalTelemetry(); err != nil {
			logging.Logger.Sugar().Warnf("Failed to initialize energy telemetry: %v", err)
		} else {
			energyHandler = energy.NewSSEHandler(energy.GlobalTelemetry)
			logging.Logger.Sugar().Infof("Energy telemetry initialized")

			// Start steering controller
			steering := energy.NewSteeringController(energy.GlobalTelemetry, nil)
			go steering.Start(context.Background())
		}
	}

	handler := logging.FasthttpLoggingMiddleware(func(ctx *fasthttp.RequestCtx) {
		reqCtx := logging.HTTPContext(ctx)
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
			if client, cleanup, err := dialVoiceServiceFunc(reqCtx); err == nil {
				grpcCtx, cancel := context.WithTimeout(reqCtx, 5*time.Second)
				answer, grpcErr := client.NegotiateWebRTC(grpcCtx, &voicepb.WebRTCOffer{Sdp: offer})
				cancel()
				cleanup()
				if grpcErr == nil {
					ctx.Response.SetStatusCode(fasthttp.StatusOK)
					ctx.Response.Header.SetContentType("application/sdp")
					ctx.Response.Header.Set("Cache-Control", "no-store")
					if sid := strings.TrimSpace(answer.GetSessionId()); sid != "" {
						ctx.Response.Header.Set("Fluxibri-Session-Id", sid)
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
			// Fall back to the HTTP bridge for older voice_service builds.
			base := viper.GetString("VOICE_SIGNAL_URL")
			if base == "" {
				if addr := viper.GetString("VOICE_SIGNAL_ADDR"); addr != "" {
					base = "http://" + addr
				}
			}
			if base == "" {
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

		case "/v1/models":
			if !ctx.IsGet() {
				ctx.Error("method not allowed", fasthttp.StatusMethodNotAllowed)
				return
			}

			warnings := make([]string, 0)
			models := make([]map[string]any, 0, 8)
			now := time.Now()
			if modelCatalog != nil {
				if entries, err := modelCatalog.List(reqCtx); err != nil {
					logging.Logger.Sugar().Warnw("model catalog partially available", "error", err)
					warnings = append(warnings, err.Error())
					for _, entry := range entries {
						models = append(models, entry.AsOpenAIModel(now))
					}
				} else {
					for _, entry := range entries {
						models = append(models, entry.AsOpenAIModel(now))
					}
				}
			}

			if viper.GetBool("STABLE_DIFFUSION_ENABLED") {
				models = append(models, map[string]any{
					"id":           "llmd-diffusion",
					"object":       "model",
					"owned_by":     "fluxibri",
					"created":      now.Unix(),
					"tier":         "diffusion",
					"type":         "image",
					"capabilities": []string{"text-to-image", "image-to-image", "inpainting"},
					"backend":      "automatic1111",
					"backend_url":  viper.GetString("STABLE_DIFFUSION_URL"),
					"energy_cost":  "high",
				})
			}

			status := voice.StatusFromEnv()
			modelID := status.ModelName
			if modelID == "" {
				modelID = "unknown-voice-model"
			}
			voiceModel := map[string]any{
				"id":          modelID,
				"object":      "model",
				"owned_by":    "fluxibri",
				"ready":       status.Ready,
				"type":        "transcription",
				"binary":      status.BinaryExec,
				"ffmpeg":      status.FFmpegPath,
				"sample_rate": status.SampleRate,
				"channels":    status.Channels,
			}
			models = append(models, voiceModel)
			if issues := status.Issues(); len(issues) > 0 {
				warnings = append(warnings, issues...)
			}

			resp := map[string]any{
				"object": "list",
				"data":   models,
			}
			if len(warnings) > 0 {
				resp["warnings"] = warnings
			}
			body, _ := json.Marshal(resp)
			ctx.Response.Header.SetContentType("application/json")
			ctx.Response.SetBodyRaw(body)

		case "/v1/chat/completions":
			if !ctx.IsPost() {
				prob := errpkg.NewProblem(fasthttp.StatusMethodNotAllowed, "method-not-allowed",
					"This endpoint only accepts POST requests").
					WithInstance("/v1/chat/completions")
				writeRFC7807Error(ctx, prob)
				return
			}

			logging.Logger.Sugar().Infow("📥 [API_REQUEST] /v1/chat/completions received",
				"remote_ip", ctx.RemoteIP().String(),
				"body_size", len(ctx.PostBody()),
			)

			var req chatRequest
			if err := json.Unmarshal(ctx.PostBody(), &req); err != nil {
				logging.Logger.Sugar().Errorw("❌ [API_REQUEST] JSON parse failed",
					"error", err,
					"body_preview", string(ctx.PostBody()[:min(100, len(ctx.PostBody()))]),
				)
				prob := errpkg.BadRequest().
					WithDetailf("Invalid JSON in request body: %v", err).
					WithInstance("/v1/chat/completions")
				writeRFC7807Error(ctx, prob)
				return
			}
			if len(req.Messages) == 0 {
				logging.Logger.Sugar().Warnw("⚠️ [API_REQUEST] Empty messages array",
					"request_body", string(ctx.PostBody()),
				)
				prob := errpkg.BadRequest().
					WithDetail("messages array must not be empty").
					WithInstance("/v1/chat/completions")
				writeRFC7807Error(ctx, prob)
				return
			}

			last := req.Messages[len(req.Messages)-1]

			// Streaming support now enabled after context cancellation fix

			promptText := last.GetTextContent()
			logging.Logger.Sugar().Infow("✅ [API_REQUEST] Request parsed successfully",
				"message_count", len(req.Messages),
				"last_role", last.Role,
				"content_length", len(promptText),
				"content_preview", truncateString(promptText, 100),
				"stream", req.Stream,
			)
			prompt := promptText
			role := last.Role
			if role == "" {
				role = "user"
			}
			// apply chat memory when a conversation_id is present
			if rdb != nil && strings.TrimSpace(req.ConversationID) != "" {
				if hist := buildHistoryPrompt(reqCtx, rdb, req.ConversationID); hist != "" {
					prompt = hist + "\n" + prompt
				}
			}

			var energySignals *pb.EnergySignals
			// Parse energy headers if telemetry enabled
			if energyHandler != nil {
				if hasEnergyHeaders(ctx) {
					status := energy.GlobalHeaderParser.ParseEnergyHeadersFromRequest(ctx)
					energySignals = statusToProtoEnergySignals(status)
					logging.Logger.Sugar().Infow("⚡ [ENERGY] Energy signals parsed from headers",
						"solar_w", status.SolarGeneration,
						"battery_pct", status.BatteryPercent,
						"price_eur_kwh", status.ElectricityPrice,
						"tier", status.CurrentTier,
						"mode", status.CurrentMode,
					)
					energyHandler.Telemetry.UpdateStatus(status)
				}
			}

			// Use Ask instead of Generate to get citations from web research
			askReq := &pb.QueryRequest{
				QueryText:     prompt,
				TopK:          10, // reasonable default for context retrieval
				EnergySignals: energySignals,
				ModelName:     req.Model, // Pass client's model selection (llmd-micro/small/big/coding/ocr)
			}

			logging.Logger.Sugar().Infow("🔍 [DEBUG] About to check req.Stream",
				"stream_value", req.Stream,
				"query_preview", truncateString(prompt, 50),
				"model_requested", req.Model,
			)

			if req.Stream {
				// Streaming implementation: Call Ask() and simulate streaming by chunking the response
				// This follows OpenAI's SSE pattern while maintaining full orchestrator pipeline (citations, web research, etc.)
				c, cancel := context.WithTimeout(reqCtx, timeout)
				defer cancel()

				logging.Logger.Sugar().Infow("🔄 [GRPC_STREAM] Calling orchClient.Ask() with SSE streaming wrapper",
					"query_text", truncateString(prompt, 100),
					"top_k", 10,
					"timeout", timeout,
					"model", req.Model,
				)

				// Call Ask (non-streaming) - this goes through full orchestrator pipeline
				res, err := orchClient.Ask(c, askReq)
				if err != nil {
					logging.Logger.Sugar().Errorw("❌ [GRPC_STREAM] orchClient.Ask() failed",
						"error", err,
						"error_type", fmt.Sprintf("%T", err),
						"query_preview", truncateString(prompt, 100),
					)
					ctx.Error(err.Error(), fasthttp.StatusInternalServerError)
					return
				}

				logging.Logger.Sugar().Infow("✅ [GRPC_STREAM] orchClient.Ask() succeeded, streaming response",
					"answer_length", len(res.GetAnswerText()),
					"retrieved_docs_count", len(res.GetRetrievedDocs()),
				)

				ctx.Response.Header.Set("Content-Type", "text/event-stream")
				ctx.Response.Header.Set("Cache-Control", "no-cache")
				ctx.Response.Header.Set("Connection", "keep-alive")
				ctx.Response.Header.Set("Transfer-Encoding", "chunked")

				// Generate once for all chunks
				completionID := fmt.Sprintf("chatcmpl-%s", generateRequestID())
				createdTime := time.Now().Unix()
				modelName := req.Model
				if modelName == "" {
					modelName = "fluxibri-default"
				}

				answerText := res.GetAnswerText()

				// Stream the response in chunks (simulated streaming for better UX)
				ctx.SetBodyStreamWriter(func(w *bufio.Writer) {
					// Split response into words for smoother streaming
					words := strings.Fields(answerText)
					chunkSize := 3 // Stream 3 words at a time

					for i := 0; i < len(words); i += chunkSize {
						end := i + chunkSize
						if end > len(words) {
							end = len(words)
						}

						chunkText := strings.Join(words[i:end], " ")
						if end < len(words) {
							chunkText += " " // Add space between chunks
						}

						// OpenAI-compatible streaming chunk
						chunk := ChatCompletionChunk{
							ID:      completionID,
							Object:  "chat.completion.chunk",
							Created: createdTime,
							Model:   modelName,
							Choices: []ChatCompletionChoice{
								{
									Index:        0,
									Delta:        &chatMessage{Role: "assistant", Content: chatContent(chunkText)},
									FinishReason: "",
								},
							},
						}
						payload, _ := json.Marshal(chunk)
						fmt.Fprintf(w, "data: %s\n\n", payload)
						w.Flush()

						// Small delay for smoother UX (optional, can be removed for max speed)
						time.Sleep(20 * time.Millisecond)
					}

					// Final chunk with finish_reason
					finalChunk := ChatCompletionChunk{
						ID:      completionID,
						Object:  "chat.completion.chunk",
						Created: createdTime,
						Model:   modelName,
						Choices: []ChatCompletionChoice{
							{
								Index:        0,
								Delta:        &chatMessage{},
								FinishReason: "stop",
							},
						},
					}
					finalPayload, _ := json.Marshal(finalChunk)
					fmt.Fprintf(w, "data: %s\n\n", finalPayload)
					fmt.Fprintf(w, "data: [DONE]\n\n")
					w.Flush()

					// Persist conversation
					if rdb != nil && strings.TrimSpace(req.ConversationID) != "" {
						persistChatTurn(reqCtx, rdb, req.ConversationID, last.GetTextContent(), answerText)
					}

					logging.Logger.Sugar().Infow("📤 [GRPC_STREAM] Streaming complete",
						"completion_id", completionID,
						"total_chunks", (len(words)+chunkSize-1)/chunkSize,
						"total_length", len(answerText),
					)
				})
				return
			}

			logging.Logger.Sugar().Infow("🔄 [GRPC_CALL] Calling orchClient.Ask()",
				"query_text", truncateString(askReq.QueryText, 100),
				"top_k", askReq.TopK,
				"timeout", timeout,
			)

			c, cancel := context.WithTimeout(reqCtx, timeout)
			defer cancel()
			res, err := orchClient.Ask(c, askReq)
			if err != nil {
				logging.Logger.Sugar().Errorw("❌ [GRPC_CALL] orchClient.Ask() failed",
					"error", err,
					"error_type", fmt.Sprintf("%T", err),
					"query_preview", truncateString(askReq.QueryText, 50),
				)
				ctx.Error(err.Error(), fasthttp.StatusInternalServerError)
				return
			}

			logging.Logger.Sugar().Infow("✅ [GRPC_CALL] orchClient.Ask() succeeded",
				"answer_length", len(res.GetAnswerText()),
				"retrieved_docs_count", len(res.GetRetrievedDocs()),
				"answer_preview", truncateString(res.GetAnswerText(), 100),
			)

			// Extract citations from RetrievedDocs metadata
			sources := extractCitations(res.GetRetrievedDocs())

			logging.Logger.Sugar().Infow("📋 [CITATIONS] Citation extraction complete",
				"retrieved_docs", len(res.GetRetrievedDocs()),
				"extracted_sources", len(sources),
			)

			// Build OpenAI-compatible response
			answerText := res.GetAnswerText()
			promptTokens := approximateTokenCount(prompt)
			completionTokens := approximateTokenCount(answerText)

			response := ChatCompletionResponse{
				ID:      fmt.Sprintf("chatcmpl-%s", generateRequestID()),
				Object:  "chat.completion",
				Created: time.Now().Unix(),
				Model:   req.Model, // Use model from request, or default
				Choices: []ChatCompletionChoice{
					{
						Index:        0,
						Message:      &chatMessage{Role: "assistant", Content: answerText},
						FinishReason: "stop",
					},
				},
				Usage: ChatCompletionUsage{
					PromptTokens:     promptTokens,
					CompletionTokens: completionTokens,
					TotalTokens:      promptTokens + completionTokens,
				},
			}

			// Add sources as custom field if citations found
			var reply map[string]any
			if len(sources) > 0 {
				logging.Logger.Sugar().Infow("✅ [RESPONSE] Including sources in response",
					"sources_count", len(sources),
				)
				// Serialize to map to add custom fields
				respBytes, _ := json.Marshal(response)
				json.Unmarshal(respBytes, &reply)
				reply["sources"] = sources
			} else {
				logging.Logger.Sugar().Infow("ℹ️ [RESPONSE] No sources to include",
					"retrieved_docs_count", len(res.GetRetrievedDocs()),
				)
				respBytes, _ := json.Marshal(response)
				json.Unmarshal(respBytes, &reply)
			}

			if rdb != nil && strings.TrimSpace(req.ConversationID) != "" {
				persistChatTurn(reqCtx, rdb, req.ConversationID, last.GetTextContent(), answerText)
			}
			body, _ := json.Marshal(reply)
			ctx.Response.Header.SetContentType("application/json")
			ctx.Response.SetBodyRaw(body)

			logging.Logger.Sugar().Infow("📤 [RESPONSE] HTTP response sent (OpenAI-compatible)",
				"status", 200,
				"body_size", len(body),
				"has_sources", len(sources) > 0,
				"prompt_tokens", promptTokens,
				"completion_tokens", completionTokens,
			)

		case "/v1/embeddings":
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
			c, cancel := context.WithTimeout(reqCtx, timeout)
			defer cancel()

			voiceClient, cleanup, err := dialVoiceService(c)
			if err != nil {
				ctx.Error(err.Error(), fasthttp.StatusInternalServerError)
				return
			}
			defer cleanup()

			// Load audio file
			audioData, err := os.ReadFile(req.AudioPath)
			if err != nil {
				ctx.Error(fmt.Sprintf("read audio file: %v", err), fasthttp.StatusInternalServerError)
				return
			}

			resp, err := voiceClient.TranscribeAudio(c, &voicepb.TranscribeAudioRequest{
				Audio: &voicepb.AudioBlob{
					Data:         audioData,
					Encoding:     voicepb.AudioEncoding_AUDIO_ENCODING_LINEAR16,
					SampleRateHz: int32(req.SampleRate),
					Channels:     int32(req.Channels),
				},
				LanguageHint: req.Language,
			})
			if err != nil {
				ctx.Error(err.Error(), fasthttp.StatusInternalServerError)
				return
			}

			// Note: New API doesn't return segments
			output := map[string]any{
				"text": resp.GetTranscript(),
			}
			body, _ := json.Marshal(output)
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

		case "/api/v1/voice-order":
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
			c, cancel := context.WithTimeout(reqCtx, timeout)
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

		case "/health":
			// Liveness probe - always return 200 if service is running
			ctx.Response.SetStatusCode(fasthttp.StatusOK)
			ctx.Response.Header.SetContentType("application/json")
			ctx.Response.SetBodyString(`{"status":"healthy"}`)

		case "/ready":
			// Readiness probe - check critical dependencies
			readiness := map[string]interface{}{
				"status": "ready",
				"checks": []map[string]interface{}{},
			}

			// Check Redis connection if available
			if rdb != nil {
				redisCheck := map[string]interface{}{
					"service": "redis",
					"status":  "failed",
				}
				c, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				if result := rdb.Ping(c); result.Err() == nil {
					redisCheck["status"] = "ok"
				} else {
					redisCheck["status"] = "error"
					redisCheck["error"] = result.Err().Error()
					readiness["status"] = "not ready"
				}
				cancel()
				readiness["checks"] = append(readiness["checks"].([]map[string]interface{}), redisCheck)
			}

			// Check Orchestrator connection
			orchCheck := map[string]interface{}{
				"service": "orchestrator",
				"status":  "failed",
			}
			// Simple ping test to orchestrator
			c, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			if _, err := orchClient.Ask(c, &pb.QueryRequest{QueryText: "ping"}); err == nil {
				orchCheck["status"] = "ok"
			} else {
				orchCheck["status"] = "error"
				orchCheck["error"] = "ping failed"
				readiness["status"] = "not ready"
			}
			cancel()
			readiness["checks"] = append(readiness["checks"].([]map[string]interface{}), orchCheck)

			body, _ := json.Marshal(readiness)
			if readiness["status"] == "ready" {
				ctx.Response.SetStatusCode(fasthttp.StatusOK)
			} else {
				ctx.Response.SetStatusCode(fasthttp.StatusServiceUnavailable)
			}
			ctx.Response.Header.SetContentType("application/json")
			ctx.Response.SetBodyRaw(body)

		case "/api/multinode/hardware":
			if !ctx.IsGet() {
				ctx.Error("method not allowed", fasthttp.StatusMethodNotAllowed)
				return
			}
			if hwMonitor == nil {
				ctx.Response.SetStatusCode(fasthttp.StatusServiceUnavailable)
				ctx.Response.Header.SetContentType("application/json")
				ctx.Response.SetBodyString(`{"error":"hardware monitor not enabled"}`)
				return
			}
			status := hwMonitor.GetLatestStatus()
			body, err := json.Marshal(status)
			if err != nil {
				ctx.Error(fmt.Sprintf("marshal hardware status: %v", err), fasthttp.StatusInternalServerError)
				return
			}
			ctx.Response.Header.SetContentType("application/json")
			ctx.Response.SetBodyRaw(body)

		case "/api/v1/energy/status":
			if !ctx.IsGet() {
				ctx.Error("method not allowed", fasthttp.StatusMethodNotAllowed)
				return
			}
			if energyHandler == nil {
				ctx.Response.SetStatusCode(fasthttp.StatusServiceUnavailable)
				ctx.Response.Header.SetContentType("application/json")
				ctx.Response.SetBodyString(`{"error":"energy telemetry not enabled"}`)
				return
			}
			energyHandler.HandleEnergyStatus(ctx)

		case "/api/v1/energy/stream":
			if !ctx.IsGet() {
				ctx.Error("method not allowed", fasthttp.StatusMethodNotAllowed)
				return
			}
			if energyHandler == nil {
				ctx.Response.SetStatusCode(fasthttp.StatusServiceUnavailable)
				ctx.Response.Header.SetContentType("application/json")
				ctx.Response.SetBodyString(`{"error":"energy telemetry not enabled"}`)
				return
			}
			energyHandler.HandleEnergyStream(ctx)

		default:
			ctx.Error("not found", fasthttp.StatusNotFound)
		}
	})

	port := config.GetStringWithFallback("API_PORT", "8100")
	if p, err := strconv.Atoi(port); err == nil && !portutil.IsFree(p) {
		return fmt.Errorf("port %d busy", p)
	}
	logging.Logger.Sugar().Infof("OpenAI-compatible API listening on :%s", port)
	// Emit a plain stdout line so integration tests waiting on the ready message do not
	// depend on the structured logger configuration.
	fmt.Printf("OpenAI-compatible API listening on :%s\n", port)

	// Graceful shutdown handling
	shutdownCtx, shutdownCancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer shutdownCancel()

	// Stop service registry heartbeat and deregister on shutdown
	go func() {
		<-shutdownCtx.Done()
		logging.Logger.Sugar().Info("shutting down api_server gracefully")

		if stopRegistry != nil {
			stopRegistry()
		}
		if serviceRegistry != nil && serviceInstanceID != "" {
			dCtx, cancel := context.WithTimeout(context.Background(), config.ServiceRegistryDiscoverTimeout())
			if err := serviceRegistry.Deregister(dCtx, discovery.Instance{Service: "api_server", ID: serviceInstanceID}); err != nil {
				logging.Logger.Sugar().Warnw("service registry deregistration failed", "service", "api_server", "instance", serviceInstanceID, "error", err)
			} else {
				logging.Logger.Sugar().Infow("deregistered api_server service instance", "service", "api_server", "instance", serviceInstanceID)
			}
			cancel()
		}
	}()

	if err := listenAndServe(":"+port, handler); err != nil {
		return err
	}
	return nil
}

// runAPIServerHeartbeat runs a heartbeat loop to keep the API server registration alive
func runAPIServerHeartbeat(ctx context.Context, registry *discovery.RedisRegistry, instanceID string) {
	interval := config.ServiceRegistryHeartbeatInterval()
	if interval <= 0 {
		interval = 10 * time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			timeout := config.ServiceRegistryDiscoverTimeout()
			if timeout <= 0 {
				timeout = 2 * time.Second
			}
			hbCtx, cancel := context.WithTimeout(ctx, timeout)
			if err := registry.Heartbeat(hbCtx, "api_server", instanceID); err != nil {
				logging.Logger.Sugar().Warnw("service registry heartbeat failed", "service", "api_server", "instance", instanceID, "error", err)
			}
			cancel()
		}
	}
}

func buildStaticModelEntries() []modelcatalog.Entry {
	return []modelcatalog.Entry{
		newStaticEntry("llmd-micro", "micro", "chat", "orchestrator", viper.GetString("LLMD_MICRO_MODEL"), []string{"chat", "summaries"}, "low", "active", 0, 1),
		newStaticEntry("llmd-small", "small", "chat", "orchestrator", viper.GetString("LLMD_SMALL_MODEL"), []string{"chat", "analysis"}, "medium", "on-request", 600, 0),
		newStaticEntry("llmd-big", "big", "chat", "orchestrator", viper.GetString("LLMD_BIG_MODEL"), []string{"chat", "long-form"}, "high", "on-request", 900, 0),
		newStaticEntry("llmd-coding", "coding", "chat", "ollama", viper.GetString("OLLAMA_CODING_MODEL"), []string{"code-completion", "function-calling"}, "medium", "on-request", 600, 0),
		newStaticEntry("llmd-ocr", "ocr", "multimodal", "ollama", viper.GetString("OLLAMA_OCR_MODEL"), []string{"document-ocr", "table-extraction", "handwriting"}, "medium-high", "on-request", 900, 0),
	}
}

func newStaticEntry(id, tier, modelType, backend, backendModel string, capabilities []string, energyCost, powerMode string, idleSeconds int, minReplicas int64) modelcatalog.Entry {
	return modelcatalog.Entry{
		ID:           id,
		Tier:         tier,
		Type:         modelType,
		Backend:      backend,
		BackendModel: backendModel,
		OwnedBy:      "fluxibri",
		Capabilities: capabilities,
		EnergyCost:   energyCost,
		Metadata: modelcatalog.Metadata{
			PowerMode:          powerMode,
			IdleTimeoutSeconds: idleSeconds,
			MinReplicas:        minReplicas,
			Source:             "static",
		},
	}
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

// writeRFC7807Error writes an RFC 7807 Problem Details response to ctx.
// This is the standard error format for OpenAI-compatible and REST APIs.
func writeRFC7807Error(ctx *fasthttp.RequestCtx, prob *errpkg.Problem) {
	body, _ := json.Marshal(prob)
	ctx.Response.SetStatusCode(prob.Status)
	ctx.Response.Header.SetContentType("application/problem+json")
	ctx.Response.Header.Set("X-Content-Type-Options", "nosniff")
	ctx.Response.Header.Set("Cache-Control", "no-store")
	ctx.Response.SetBodyRaw(body)
}

// generateRequestID creates a unique ID for chat completions (OpenAI-style format)
// Format: base64 encoded random bytes (12 bytes = 16 chars when base64-encoded)
func generateRequestID() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	// Use only alphanumeric chars for compatibility (strip padding)
	return strings.TrimRight(base64.URLEncoding.EncodeToString(b), "=")
}

// approximateTokenCount estimates token count using character-based heuristic (1 token ≈ 4 characters)
// This is a lightweight approximation for hybrid token counting. Can be upgraded to actual tokenizer later.
func approximateTokenCount(text string) int {
	// Simple heuristic: 1 token ≈ 4 characters (common LLM tokenizer pattern)
	charCount := len(text)
	tokenCount := (charCount + 3) / 4 // Round up division
	if tokenCount < 1 && charCount > 0 {
		tokenCount = 1 // Minimum 1 token for non-empty text
	}
	return tokenCount
}

// buildHistoryPrompt reads recent chat messages from Redis and formats them
// into a lightweight conversation preamble for LLM prompts.
func buildHistoryPrompt(ctx context.Context, rdb *redisclient.Client, convID string) string {
	if rdb == nil || strings.TrimSpace(convID) == "" {
		return ""
	}
	if ctx == nil {
		ctx = context.Background()
	}
	key := "chat:" + convID + ":msgs"
	max := config.GetIntWithFallback("CHAT_HISTORY_MAX", 30)
	c, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
	defer cancel()
	vals, err := rdb.LRange(c, key, -int64(max), -1).Result()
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
		b.WriteString(m.GetTextContent())
		b.WriteByte('\n')
	}
	return b.String()
}

// persistChatTurn appends the user and assistant messages to the Redis chat
// list for the given conversation id and applies TTL + size trimming.
func persistChatTurn(ctx context.Context, rdb *redisclient.Client, convID, user, assistant string) {
	if rdb == nil || strings.TrimSpace(convID) == "" {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	key := "chat:" + convID + ":msgs"
	ttl := config.GetIntWithFallback("CHAT_TTL_SEC", 86400)
	max := config.GetIntWithFallback("CHAT_HISTORY_MAX", 30)
	c, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()
	pipe := rdb.TxPipeline()
	if strings.TrimSpace(user) != "" {
		urec, _ := json.Marshal(chatMessage{Role: "user", Content: user})
		pipe.RPush(c, key, string(urec))
	}
	if strings.TrimSpace(assistant) != "" {
		arec, _ := json.Marshal(chatMessage{Role: "assistant", Content: assistant})
		pipe.RPush(c, key, string(arec))
	}
	pipe.LTrim(c, key, -int64(max), -1)
	pipe.Expire(c, key, time.Duration(ttl)*time.Second)
	_, _ = pipe.Exec(c)
}

// truncateString safely truncates a string to maxLen characters
func truncateString(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}

// extractCitations parses Document metadata to extract web research citations
// Returns array of source objects with url, title, provider, score
func hasEnergyHeaders(ctx *fasthttp.RequestCtx) bool {
	if ctx == nil {
		return false
	}
	headers := [...]string{
		"X-Energy-Solar",
		"X-Energy-Battery",
		"X-Energy-Price",
		"X-Energy-Hardware",
		"X-Energy-Budget-Mode",
		"X-Energy-Tier",
		"X-Energy-Budget",
	}
	for _, key := range headers {
		if len(ctx.Request.Header.Peek(key)) > 0 {
			return true
		}
	}
	return false
}

func statusToProtoEnergySignals(status energy.EnergyStatus) *pb.EnergySignals {
	signals := &pb.EnergySignals{
		SolarGenerationW:       status.SolarGeneration,
		BatteryPercent:         status.BatteryPercent,
		BatteryAvailableMwh:    status.BatteryAvailable,
		ElectricityPriceEurKwh: status.ElectricityPrice,
		CurrentTier:            status.CurrentTier,
		CurrentMode:            status.CurrentMode,
		EnergyBudgetMws:        status.EnergyBudget,
	}
	if len(status.HardwareStatus) > 0 {
		signals.HardwareStatus = make(map[string]string, len(status.HardwareStatus))
		for key, value := range status.HardwareStatus {
			signals.HardwareStatus[key] = value
		}
	}
	return signals
}

func extractCitations(docs []*pb.Document) []map[string]any {
	if len(docs) == 0 {
		return nil
	}

	sources := make([]map[string]any, 0, len(docs))

	for _, doc := range docs {
		metadata := doc.GetMetadata()
		if metadata == "" {
			continue
		}

		// Parse JSON metadata
		var meta map[string]any
		if err := json.Unmarshal([]byte(metadata), &meta); err != nil {
			continue
		}

		// Extract citation fields
		source := make(map[string]any)
		hasData := false

		if url, ok := meta["url"].(string); ok && url != "" {
			source["url"] = url
			hasData = true
		}
		if title, ok := meta["title"].(string); ok && title != "" {
			source["title"] = title
			hasData = true
		}
		if provider, ok := meta["provider"].(string); ok && provider != "" {
			source["provider"] = provider
			hasData = true
		}
		if score, ok := meta["score"].(float64); ok {
			source["score"] = score
			hasData = true
		}

		// Extract additional metadata: publication date and author
		if publishedDate, ok := meta["publishedDate"].(string); ok && publishedDate != "" {
			source["publishedDate"] = publishedDate
			hasData = true
		} else if pubDate, ok := meta["published_date"].(string); ok && pubDate != "" {
			source["publishedDate"] = pubDate
			hasData = true
		} else if date, ok := meta["date"].(string); ok && date != "" {
			source["publishedDate"] = date
			hasData = true
		}

		if author, ok := meta["author"].(string); ok && author != "" {
			source["author"] = author
			hasData = true
		} else if authors, ok := meta["authors"].(string); ok && authors != "" {
			source["author"] = authors
			hasData = true
		}

		// Only add if we found at least one citation field
		if hasData {
			source["doc_id"] = doc.GetDocId()
			source["type"] = "context" // Default, could be "web" if provider set
			if _, hasProvider := source["provider"]; hasProvider {
				source["type"] = "web"
			}
			sources = append(sources, source)
		}
	}

	return sources
}

func main() {
	if err := RunE(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
