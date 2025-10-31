// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package llm_service provides language model backend abstractions and implementations.
//
// This package defines the core interfaces and implementations for interacting with
// various language model backends including llama.cpp, ONNX, vLLM, and llama-server.
// It provides a unified API for text generation, embedding computation, and activation
// steering across different inference engines.
//
// # Backend Support
//
// The package supports multiple LLM backends:
//   - llama.cpp: Native CGO integration with high-performance CPU/GPU inference
//   - ONNX: ONNX Runtime for optimized model execution
//   - vLLM: High-performance HTTP API for large model serving
//   - llama-server: REST API integration for remote inference
//   - BitNet: Experimental CPU-first backend (build tag required)
//
// # Key Interfaces
//
//   - Service: Core interface for text generation and embedding
//   - SteeringService: Extended interface for activation steering
//   - SteeringPayload: Abstraction for steering vector storage
//
// # Steering Support
//
// Advanced backends support activation steering for latent space control:
//   - Dense vector steering for fine-grained behavioral modification
//   - Layer-specific activation with configurable gain parameters
//   - Sparse feature representations for memory-efficient steering
//   - Real-time steering vector switching during generation
//
// # Performance Features
//
//   - Streaming generation with token-level callbacks
//   - Concurrent request handling with connection pooling
//   - Automatic backend selection based on model requirements
//   - Metrics collection and performance monitoring
//   - Graceful fallback between backend implementations
//
// # Usage
//
//	// Initialize backend from environment
//	backend, err := llm_service.NewFromEnv(modelPath)
//	if err != nil {
//	    log.Fatal(err)
//	}
//
//	// Generate text with streaming
//	err = backend.Generate(ctx, prompt, options, func(token string) bool {
//	    fmt.Print(token)
//	    return true // continue generation
//	})
//
//	// Compute embeddings
//	embedding, err := backend.Embed("text to embed")
//
//	// Apply steering (if supported)
//	if steerer, ok := backend.(llm_service.SteeringService); ok {
//	    err = steerer.ApplySteering(steeringConfig)
//	}
package llm_service

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/metrics"
	"github.com/spf13/viper"
)

// shared HTTP client for all network backends
var client = &http.Client{Timeout: config.LLMServiceHTTPTimeout()}

// GenerateOptions tunes how backends produce text. All fields are optional;
// zero values keep the backend defaults.
type GenerateOptions struct {
	Threads       int
	MaxTokens     int
	Temperature   float32
	Role          string
	StopSequences []string // Token sequences that should stop generation
	Grammar       *Grammar // Optional GBNF grammar for constrained decoding
}

// SteeringConfig tunes activation steering for backends that support it.
type SteeringConfig struct {
	LayerStart int
	LayerEnd   int
	Gain       float32
	Vector     []float32
	Payload    SteeringPayload
}

// SteeringPayload abstracts over steering vector storage so backends can work
// with either dense vectors or sparse feature representations without branching
// on implementation detail at call sites.
type SteeringPayload interface {
	// DenseVector returns the steering vector as a dense slice. Implementations
	// must guarantee the returned slice remains valid for the lifetime of the
	// payload or until the next call to DenseVector.
	DenseVector() []float32
}

// DenseSteeringPayload wraps a plain []float32 steering vector so call sites
// can rely on the SteeringPayload abstraction. This keeps existing loaders and
// caches working while paving the way for sparse autoencoder features.
type DenseSteeringPayload struct {
	vec []float32
}

// NewDenseSteeringPayload returns a SteeringPayload backed by the provided
// slice without copying it. Callers should clone the slice themselves when
// they require ownership.
func NewDenseSteeringPayload(vec []float32) SteeringPayload {
	return &DenseSteeringPayload{vec: vec}
}

// DenseVector implements SteeringPayload.
func (p *DenseSteeringPayload) DenseVector() []float32 {
	return p.vec
}

// payload resolves the steering payload for this config. It falls back to the
// legacy Vector field to preserve backwards compatibility when callers have
// not been updated to provide Payload explicitly.
func (cfg *SteeringConfig) payload() (SteeringPayload, error) {
	if cfg == nil {
		return nil, fmt.Errorf("steering config is nil")
	}
	if cfg.Payload != nil {
		return cfg.Payload, nil
	}
	if len(cfg.Vector) == 0 {
		return nil, fmt.Errorf("steering config is missing vector payload")
	}
	cfg.Payload = &DenseSteeringPayload{vec: cfg.Vector}
	return cfg.Payload, nil
}

// Service defines the interface for all LLM backends.
type Service interface {
	Generate(ctx context.Context, prompt string, opts GenerateOptions, cb func(string) bool) error
	Embed(input string) ([]float64, error)
	Close() error
	// GetLastMetrics returns token generation metrics from the last Generate call (if available)
	GetLastMetrics() *TokenMetrics
}

// SteeringService is implemented by backends capable of activation steering.
type SteeringService interface {
	ApplySteering(cfg SteeringConfig) error
	DisableSteering()
}

// --- VLLM HTTP‐Client ---
type vllmService struct{ endpoint string }

// NewVLLM returns a Service that calls a vLLM HTTP endpoint.
func NewVLLM(url string) Service { return &vllmService{endpoint: strings.TrimRight(url, "/")} }

func (v *vllmService) Generate(ctx context.Context, prompt string, opts GenerateOptions, cb func(string) bool) error {
	payload := map[string]any{"prompt": prompt, "stream": true}
	if opts.MaxTokens > 0 {
		payload["max_tokens"] = opts.MaxTokens
	}
	if opts.Temperature > 0 {
		payload["temperature"] = opts.Temperature
	}
	data, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, v.endpoint+"/generate", bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") {
		scanner := bufio.NewScanner(resp.Body)
		scanner.Buffer(make([]byte, 0, 64*1024), 512*1024)
		for scanner.Scan() {
			// Check for context cancellation
			select {
			case <-ctx.Done():
				return ctx.Err()
			default:
			}

			line := scanner.Text()
			if !strings.HasPrefix(line, "data: ") {
				continue
			}
			payload := strings.TrimPrefix(line, "data: ")
			if payload == "[DONE]" {
				break
			}
			var msg struct {
				Choices []struct {
					Text string `json:"text"`
				} `json:"choices"`
			}
			if err := json.Unmarshal([]byte(payload), &msg); err != nil {
				continue
			}
			for _, c := range msg.Choices {
				if !cb(c.Text) {
					return nil
				}
			}
		}
		return scanner.Err()
	}

	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	cb(string(b))
	return nil
}

func (v *vllmService) Embed(string) ([]float64, error) {
	return nil, fmt.Errorf("vllm backend has no embedding endpoint")
}

func (v *vllmService) Close() error { return nil }

// GetLastMetrics returns nil for vLLM (metrics not supported)
func (v *vllmService) GetLastMetrics() *TokenMetrics { return nil }

// --- Llama-Server REST-Client ---
type llamaServerService struct {
	endpoint    string
	lastMetrics *TokenMetrics
}

// NewLlamaServer returns a Service for the llama-server REST API.
func NewLlamaServer(url string) Service {
	return &llamaServerService{endpoint: strings.TrimRight(url, "/")}
}

// TokenMetrics represents generation performance metrics from llama-server
type TokenMetrics struct {
	PromptTokens     int     `json:"prompt_tokens"`
	CompletionTokens int     `json:"completion_tokens"`
	TotalTokens      int     `json:"total_tokens"`
	TokensPerSecond  float64 `json:"tokens_per_second"`
	GenerationMS     float64 `json:"generation_ms"`
	FinishReason     string  `json:"finish_reason,omitempty"`
	StoppingWord     string  `json:"stopping_word,omitempty"`
	Truncated        bool    `json:"truncated,omitempty"`
}

func (s *llamaServerService) Generate(ctx context.Context, prompt string, opts GenerateOptions, cb func(string) bool) error {
	metrics, err := s.generateWithMetrics(ctx, prompt, opts, cb)
	if metrics != nil {
		copyMetrics := *metrics
		s.lastMetrics = &copyMetrics
	} else {
		s.lastMetrics = nil
	}
	return err
}

func (s *llamaServerService) generateWithMetrics(ctx context.Context, prompt string, opts GenerateOptions, cb func(string) bool) (*TokenMetrics, error) {
	req := map[string]any{"prompt": prompt, "stream": true, "timings_per_token": true}
	if opts.MaxTokens > 0 {
		req["max_tokens"] = opts.MaxTokens
	}
	if opts.Temperature > 0 {
		req["temperature"] = opts.Temperature
	}
	data, _ := json.Marshal(req)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, s.endpoint+"/v1/completions", bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("llama-server: %s", strings.TrimSpace(string(b)))
	}

	type timingsPayload struct {
		PromptTokens    int     `json:"prompt_n"`
		PromptMS        float64 `json:"prompt_ms"`
		PredictedTokens int     `json:"predicted_n"`
		PredictedMS     float64 `json:"predicted_ms"`
		PredictedTPS    float64 `json:"predicted_per_second"`
		DraftTokens     int     `json:"draft_n"`
		DraftAccepted   int     `json:"draft_n_accepted"`
	}
	type streamChunk struct {
		Choices []struct {
			Text  string `json:"text"`
			Delta struct {
				Content string `json:"content"`
			} `json:"delta"`
			Stop bool `json:"stop"`
		} `json:"choices"`
		Content string          `json:"content"`
		Stop    bool            `json:"stop"`
		Timings *timingsPayload `json:"timings"`
	}

	reader := bufio.NewReader(resp.Body)
	var lastTimings *timingsPayload
loop:
	for {
		// Check for context cancellation BEFORE reading next chunk
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}

		line, err := reader.ReadString('\n')
		if err != nil {
			if err == io.EOF {
				break
			}
			return nil, err
		}
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if payload == "[DONE]" || payload == "" {
			continue
		}
		var msg streamChunk
		if err := json.Unmarshal([]byte(payload), &msg); err != nil {
			continue
		}
		if msg.Timings != nil {
			lastTimings = msg.Timings
		}
		deliver := func(tok string) bool {
			if tok == "" {
				return true
			}
			return cb(tok)
		}
		if len(msg.Choices) > 0 {
			for _, choice := range msg.Choices {
				tok := choice.Text
				if tok == "" {
					tok = choice.Delta.Content
				}
				if tok != "" {
					if !deliver(tok) {
						break loop
					}
				}
			}
		} else if msg.Content != "" {
			if !deliver(msg.Content) {
				break loop
			}
		}
		if msg.Stop {
			break
		}
	}
	var tokenMetrics *TokenMetrics
	if lastTimings != nil {
		backend := "llama-server"
		if lastTimings.PredictedTPS > 0 {
			metrics.LLMTokenRate.WithLabelValues(backend).Observe(lastTimings.PredictedTPS)
		}
		if lastTimings.PredictedMS > 0 {
			metrics.LLMGenerationLatency.WithLabelValues(backend).Observe(lastTimings.PredictedMS / 1000.0)
		}
		if lastTimings.DraftTokens > 0 && lastTimings.DraftAccepted >= 0 {
			ratio := float64(lastTimings.DraftAccepted) / float64(lastTimings.DraftTokens)
			if ratio >= 0 && ratio <= 1 {
				metrics.LLMSpecAcceptance.WithLabelValues(backend).Observe(ratio)
			}
		}
		// Build metrics for caller
		tokenMetrics = &TokenMetrics{
			PromptTokens:     lastTimings.PromptTokens,
			CompletionTokens: lastTimings.PredictedTokens,
			TotalTokens:      lastTimings.PromptTokens + lastTimings.PredictedTokens,
			TokensPerSecond:  lastTimings.PredictedTPS,
			GenerationMS:     lastTimings.PredictedMS,
		}
	}
	return tokenMetrics, nil
}

func (s *llamaServerService) Embed(input string) ([]float64, error) {
	req := map[string]any{"input": input}
	data, _ := json.Marshal(req)
	httpReq, err := http.NewRequest(http.MethodPost, s.endpoint+"/v1/embeddings", bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("llama-server: %s", strings.TrimSpace(string(b)))
	}

	var res struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
		return nil, err
	}
	var vec []float64
	if err := json.Unmarshal(res.Data, &vec); err == nil {
		return vec, nil
	}
	var arr []struct {
		Embedding []float64 `json:"embedding"`
	}
	if err := json.Unmarshal(res.Data, &arr); err == nil && len(arr) > 0 {
		return arr[0].Embedding, nil
	}
	return nil, fmt.Errorf("llama-server: invalid embedding response")
}

func (s *llamaServerService) Close() error { return nil }

// GetLastMetrics returns token generation metrics from the last Generate call
func (s *llamaServerService) GetLastMetrics() *TokenMetrics {
	if s.lastMetrics == nil {
		return nil
	}
	copyMetrics := *s.lastMetrics
	return &copyMetrics
}

// --- LocalAI REST-Client ---
type localAIService struct {
	endpoint    string
	apiKey      string
	model       string
	lastMetrics *TokenMetrics
}

// NewLocalAI returns a Service backed by a LocalAI REST endpoint.
func NewLocalAI(url, model, apiKey string) (Service, error) {
	url = strings.TrimSpace(url)
	if url == "" {
		url = "http://localhost:8080"
	}
	model = strings.TrimSpace(model)
	if model == "" {
		return nil, fmt.Errorf("localai: model not configured; set LOCALAI_MODEL or LOCALAI_STARTUP_MODEL")
	}
	return &localAIService{
		endpoint: strings.TrimRight(url, "/"),
		apiKey:   strings.TrimSpace(apiKey),
		model:    model,
	}, nil
}

func (s *localAIService) Generate(ctx context.Context, prompt string, opts GenerateOptions, cb func(string) bool) error {
	payload := map[string]any{
		"model":  s.model,
		"prompt": prompt,
		"stream": true,
	}
	if opts.MaxTokens > 0 {
		payload["max_tokens"] = opts.MaxTokens
	}
	if opts.Temperature > 0 {
		payload["temperature"] = opts.Temperature
	}
	if len(opts.StopSequences) == 1 {
		payload["stop"] = opts.StopSequences[0]
	} else if len(opts.StopSequences) > 1 {
		payload["stop"] = opts.StopSequences
	}

	data, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.endpoint+"/v1/completions", bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if s.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+s.apiKey)
	}

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("localai: %s", strings.TrimSpace(string(body)))
	}

	reader := bufio.NewReader(resp.Body)
	s.lastMetrics = nil

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		line, err := reader.ReadString('\n')
		if err != nil {
			if err == io.EOF {
				break
			}
			return err
		}
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if payload == "" || payload == "[DONE]" {
			if payload == "[DONE]" {
				break
			}
			continue
		}
		var chunk struct {
			Choices []struct {
				Text  string `json:"text"`
				Delta struct {
					Content string `json:"content"`
				} `json:"delta"`
			} `json:"choices"`
		}
		if err := json.Unmarshal([]byte(payload), &chunk); err != nil {
			continue
		}
		for _, choice := range chunk.Choices {
			token := choice.Text
			if token == "" {
				token = choice.Delta.Content
			}
			if token == "" {
				continue
			}
			if !cb(token) {
				return nil
			}
		}
	}

	return nil
}

func (s *localAIService) Embed(input string) ([]float64, error) {
	payload := map[string]any{
		"input": input,
	}
	if s.model != "" {
		payload["model"] = s.model
	}

	data, _ := json.Marshal(payload)
	req, err := http.NewRequest(http.MethodPost, s.endpoint+"/v1/embeddings", bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if s.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+s.apiKey)
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("localai: %s", strings.TrimSpace(string(body)))
	}

	var out struct {
		Data []struct {
			Embedding []float64 `json:"embedding"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	if len(out.Data) == 0 {
		return nil, fmt.Errorf("localai: missing embedding data")
	}
	return out.Data[0].Embedding, nil
}

func (s *localAIService) Close() error { return nil }

func (s *localAIService) GetLastMetrics() *TokenMetrics {
	if s.lastMetrics == nil {
		return nil
	}
	copyMetrics := *s.lastMetrics
	return &copyMetrics
}

// NewFromEnv selects the backend based on environment variables and returns an appropriate Service implementation.
//
// This function automatically detects the available LLM backend based on the FLUXIBRI_BACKEND
// environment variable and configures it with the provided model path. It supports multiple
// backend types including LocalAI, llama.cpp, ONNX, vLLM, and llama-server with automatic fallback.
//
// Parameters:
//   - modelPath: Path to the model file or directory (can be empty for HTTP backends)
//
// Returns:
//   - Service: Configured LLM service implementation
//   - error: Any error that occurred during backend initialization
//
// Supported backends:
//   - localai: LocalAI REST API (OpenAI compatible, default)
//   - ollama: Ollama REST API (streaming inference)
//   - llama.cpp: Native CGO integration (deprecated)
//   - onnx: ONNX Runtime backend
//   - vllm: vLLM HTTP API
//   - llama-server: llama-server REST API
//   - bitnet: Experimental CPU-first backend
//
// Example:
//
//	service, err := llm_service.NewFromEnv("/path/to/model.bin")
//	if err != nil {
//	    log.Fatal(err)
//	}
//	defer service.Close()
func NewFromEnv(modelPath string) (Service, error) {
	backend := strings.ToLower(viper.GetString("FLUXIBRI_BACKEND"))
	if backend == "" {
		backend = "localai"
	}

	// PHASE 1: Diagnostic logging for backend selection
	logging.Logger.Sugar().Infow("🔧 LLM_BACKEND_SELECTION",
		"backend", backend,
		"model_path", modelPath,
		"small_model_path_env", viper.GetString("SMALL_MODEL_PATH"),
	)

	switch backend {
	case "localai":
		endpoint := viper.GetString("LOCALAI_ENDPOINT")
		model := viper.GetString("LOCALAI_MODEL")
		if model == "" {
			model = viper.GetString("LOCALAI_STARTUP_MODEL")
		}
		apiKey := viper.GetString("LOCALAI_API_KEY")
		svc, err := NewLocalAI(endpoint, model, apiKey)
		if err != nil {
			logging.Logger.Sugar().Errorw("🔴 LOCALAI_INIT_FAILED",
				"endpoint", endpoint,
				"model", model,
				"error", err,
			)
			return nil, err
		}
		logging.Logger.Sugar().Infow("✅ LOCALAI_INITIALIZED",
			"endpoint", endpoint,
			"model", model,
		)
		return svc, nil

	case "llama.cpp", "llama":
		err := fmt.Errorf("llama.cpp backend is deprecated; set FLUXIBRI_BACKEND=localai or ollama")
		logging.Logger.Sugar().Errorw("🔴 LLAMA_CPP_BACKEND_DISABLED", "error", err)
		return nil, err

	case "ollama":
		endpoint := viper.GetString("OLLAMA_ENDPOINT")
		apiKey := viper.GetString("OLLAMA_API_KEY")
		model := viper.GetString("OLLAMA_MODEL")
		if model == "" {
			model = viper.GetString("LOCALAI_MODEL")
		}
		if model == "" {
			model = viper.GetString("LOCALAI_STARTUP_MODEL")
		}
		svc := NewOllama(endpoint, apiKey, model)
		logging.Logger.Sugar().Infow("✅ OLLAMA_INITIALIZED",
			"endpoint", endpoint,
			"model", model,
		)
		return svc, nil

	case "bitnet":
		// Experimental CPU-first backend; requires build tag 'bitnet'.
		logging.Logger.Sugar().Infow("🔧 TRYING_BITNET_BACKEND", "model_path", modelPath)
		svc, err := NewBitNetService(modelPath)
		if err == nil {
			logging.Logger.Sugar().Infow("✅ BITNET_INITIALIZED")
			return svc, nil
		}
		if viper.GetString("FLUXIBRI_BACKEND") != "" {
			logging.Logger.Sugar().Errorw("🔴 BITNET_FAILED", "error", err)
			return nil, err
		}
		fmt.Fprintf(os.Stderr, "bitnet backend unavailable: %v, falling back to llama.cpp\n", err)
		if modelPath == "" {
			modelPath = viper.GetString("SMALL_MODEL_PATH")
		}
		if modelPath == "" {
			return nil, fmt.Errorf("model path not specified; set SMALL_MODEL_PATH")
		}
		logging.Logger.Sugar().Infow("⚠️ BITNET_FALLBACK_TO_LLAMA", "model_path", modelPath)
		return NewLLama(modelPath)

	case "onnx":
		path := viper.GetString("ONNX_MODEL_PATH")
		if path == "" {
			path = viper.GetString("SMALL_MODEL_PATH")
		}
		logging.Logger.Sugar().Infow("🔧 TRYING_ONNX_BACKEND", "model_path", path)
		svc, err := NewONNXService(path)
		if err == nil {
			logging.Logger.Sugar().Infow("✅ ONNX_INITIALIZED")
			return svc, nil
		}
		if viper.GetString("FLUXIBRI_BACKEND") != "" {
			logging.Logger.Sugar().Errorw("🔴 ONNX_FAILED", "error", err)
			return nil, err
		}
		fmt.Fprintf(os.Stderr, "onnx backend unavailable: %v, falling back to llama.cpp\n", err)
		if modelPath == "" {
			modelPath = viper.GetString("SMALL_MODEL_PATH")
		}
		if modelPath == "" {
			return nil, fmt.Errorf("model path not specified; set SMALL_MODEL_PATH")
		}
		logging.Logger.Sugar().Infow("⚠️ ONNX_FALLBACK_TO_LLAMA", "model_path", modelPath)
		return NewLLama(modelPath)

	case "vllm", "tensorrt":
		// Use viper.SetDefault("VLLM_ENDPOINT", "http://localhost:8000") in config.LoadAll()
		url := viper.GetString("VLLM_ENDPOINT")
		logging.Logger.Sugar().Infow("🔧 USING_VLLM_HTTP", "endpoint", url)
		return NewVLLM(url), nil

	case "llama-server":
		// Use viper.SetDefault("LLAMA_SERVER_ENDPOINT", "http://localhost:8081") in config.LoadAll()
		url := viper.GetString("LLAMA_SERVER_ENDPOINT")
		logging.Logger.Sugar().Infow("🔧 USING_LLAMA_SERVER_HTTP", "endpoint", url)
		return NewLlamaServer(url), nil

	default:
		// Unrecognized backend - fall back to CGO llama.cpp
		logging.Logger.Sugar().Warnw("⚠️ UNRECOGNIZED_BACKEND_DEFAULTING_TO_LLAMA",
			"backend", backend,
			"recognized_backends", []string{"localai", "llama.cpp", "llama", "bitnet", "onnx", "vllm", "tensorrt", "llama-server"},
		)
		if modelPath == "" {
			modelPath = viper.GetString("SMALL_MODEL_PATH")
		}
		if modelPath == "" {
			return nil, fmt.Errorf("model path not specified; set SMALL_MODEL_PATH")
		}
		return NewLLama(modelPath)
	}
}
