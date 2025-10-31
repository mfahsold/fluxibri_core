package llm_service

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/metrics"
)

// ollamaService implements the Service interface using the Ollama REST API.
type ollamaService struct {
	endpoint    string
	apiKey      string
	model       string
	lastMetrics *TokenMetrics
	httpClient  *http.Client
}

// NewOllama returns a Service backed by an Ollama REST endpoint.
func NewOllama(endpoint, apiKey, model string) Service {
	if endpoint == "" {
		endpoint = "http://localhost:11434"
	}
	return &ollamaService{
		endpoint:   strings.TrimRight(endpoint, "/"),
		apiKey:     apiKey,
		model:      model,
		httpClient: &http.Client{Timeout: config.LLMServiceOllamaTimeout()},
	}
}

func (o *ollamaService) Generate(ctx context.Context, prompt string, opts GenerateOptions, cb func(string) bool) error {
	requestModel := o.model
	if opts.Role != "" { // reuse Role to carry model override; future struct should add explicit field
		requestModel = opts.Role
	}
	if requestModel == "" {
		return fmt.Errorf("ollama: model not configured; set LOCALAI_STARTUP_MODEL or pass override")
	}

	payload := map[string]any{
		"model":   requestModel,
		"prompt":  prompt,
		"stream":  true,
		"raw":     false,
		"options": map[string]any{},
	}
	if opts.MaxTokens > 0 {
		payload["max_tokens"] = opts.MaxTokens
	}
	if opts.Temperature > 0 {
		payload["temperature"] = opts.Temperature
	}
	if len(opts.StopSequences) > 0 {
		payload["stop"] = opts.StopSequences
	}

	data, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, o.endpoint+"/api/generate", bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if o.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+o.apiKey)
	}

	resp, err := o.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("ollama: %s", strings.TrimSpace(string(b)))
	}

	reader := bufio.NewReader(resp.Body)
	var promptTokens, completionTokens int
	var lastLatency float64
	var lastTPS float64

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
		if payload == "[DONE]" || payload == "" {
			continue
		}

		var msg struct {
			Response string `json:"response"`
			Done     bool   `json:"done"`
			Metrics  struct {
				PromptTokens     int     `json:"prompt_tokens"`
				CompletionTokens int     `json:"completion_tokens"`
				TotalDurationMS  float64 `json:"total_duration_ms"`
				TokensPerSecond  float64 `json:"tokens_per_second"`
			} `json:"metrics"`
		}
		if err := json.Unmarshal([]byte(payload), &msg); err != nil {
			continue
		}

		if msg.Response != "" {
			if !cb(msg.Response) {
				break
			}
			completionTokens++
		}
		if msg.Metrics.PromptTokens > 0 {
			promptTokens = msg.Metrics.PromptTokens
		}
		if msg.Metrics.CompletionTokens > 0 {
			completionTokens = msg.Metrics.CompletionTokens
		}
		if msg.Metrics.TokensPerSecond > 0 {
			lastTPS = msg.Metrics.TokensPerSecond
		}
		if msg.Metrics.TotalDurationMS > 0 {
			lastLatency = msg.Metrics.TotalDurationMS
		}

		if msg.Done {
			break
		}
	}

	if lastTPS > 0 {
		metrics.LLMTokenRate.WithLabelValues("ollama").Observe(lastTPS)
	}
	if lastLatency > 0 {
		metrics.LLMGenerationLatency.WithLabelValues("ollama").Observe(lastLatency / 1000.0)
	}

	o.lastMetrics = &TokenMetrics{
		PromptTokens:     promptTokens,
		CompletionTokens: completionTokens,
		TotalTokens:      promptTokens + completionTokens,
		TokensPerSecond:  lastTPS,
		GenerationMS:     lastLatency,
	}
	return nil
}

func (o *ollamaService) Embed(input string) ([]float64, error) {
	payload := map[string]any{
		"model": o.model,
		"input": input,
	}
	data, _ := json.Marshal(payload)
	req, err := http.NewRequest(http.MethodPost, o.endpoint+"/api/embeddings", bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if o.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+o.apiKey)
	}

	resp, err := o.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("ollama: %s", strings.TrimSpace(string(b)))
	}

	var out struct {
		Embedding []float64 `json:"embedding"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	if len(out.Embedding) == 0 {
		return nil, fmt.Errorf("ollama: missing embedding data")
	}
	return out.Embedding, nil
}

func (o *ollamaService) Close() error { return nil }

func (o *ollamaService) GetLastMetrics() *TokenMetrics {
	if o.lastMetrics == nil {
		return nil
	}
	copyMetrics := *o.lastMetrics
	return &copyMetrics
}
