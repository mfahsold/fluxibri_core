// Package backend_adapter provides adapters for inference backends.
// This file implements the adapter for llama.cpp (existing worker integration).
//
// NOTE: This is a placeholder implementation with compile errors (proto dependencies).
// Needs refactoring to use interface.go types instead of proto types.
// Disabled via build tag until refactored (TODO #10).

//go:build llamacpp_adapter

package backend_adapter

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
)

// LlamaCppAdapter wraps the existing llama.cpp gRPC worker.
type LlamaCppAdapter struct {
	config BackendConfig
	conn   *grpc.ClientConn
	client pb.TextInferenceServiceClient
	name   string
}

// NewLlamaCppAdapter creates an adapter for llama.cpp backends.
func NewLlamaCppAdapter(config BackendConfig) (BackendAdapter, error) {
	adapter := &LlamaCppAdapter{
		config: config,
		name:   config.Name,
	}
	return adapter, nil
}

// Initialize connects to the llama.cpp gRPC service.
func (a *LlamaCppAdapter) Initialize(ctx context.Context, config BackendConfig) error {
	a.config = config

	// Setup gRPC connection options
	var opts []grpc.DialOption

	if config.UseTLS && !config.SkipVerify {
		creds, err := credentials.NewClientTLSFromFile(config.CertFile, "")
		if err != nil {
			return fmt.Errorf("failed to load TLS credentials: %w", err)
		}
		opts = append(opts, grpc.WithTransportCredentials(creds))
	} else {
		opts = append(opts, grpc.WithTransportCredentials(insecure.NewCredentials()))
	}

	// Connect with timeout
	dialCtx, cancel := context.WithTimeout(ctx, time.Duration(config.TimeoutSeconds)*time.Second)
	defer cancel()

	conn, err := grpc.DialContext(dialCtx, config.Endpoint, opts...)
	if err != nil {
		return fmt.Errorf("failed to connect to llama.cpp at %s: %w", config.Endpoint, err)
	}

	a.conn = conn
	a.client = pb.NewTextInferenceServiceClient(conn)

	// Verify health
	if err := a.Health(ctx); err != nil {
		a.conn.Close()
		return fmt.Errorf("llama.cpp backend unhealthy: %w", err)
	}

	return nil
}

// GenerateStream performs streaming generation via gRPC.
func (a *LlamaCppAdapter) GenerateStream(ctx context.Context, req GenerateRequest) (<-chan StreamToken, error) {
	// Convert to protobuf request
	pbReq := &pb.InferenceRequest{
		Prompt:            req.Prompt,
		MaxTokens:         int32(req.MaxTokens),
		Temperature:       req.Temperature,
		TopP:              req.TopP,
		TopK:              int32(req.TopK),
		RepetitionPenalty: req.RepetitionPenalty,
		Stop:              req.StopSequences,
		Stream:            true,
	}

	// Start streaming
	stream, err := a.client.GenerateStream(ctx, pbReq)
	if err != nil {
		return nil, fmt.Errorf("failed to start generation stream: %w", err)
	}

	// Create output channel
	ch := make(chan StreamToken, 100)

	// Stream tokens in background
	go func() {
		defer close(ch)

		isFirst := true
		for {
			resp, err := stream.Recv()
			if err == io.EOF {
				// Stream completed normally
				ch <- StreamToken{
					IsLast:       true,
					FinishReason: FinishReasonStop,
				}
				return
			}
			if err != nil {
				ch <- StreamToken{
					Error:        err,
					IsLast:       true,
					FinishReason: FinishReasonError,
				}
				return
			}

			// Send token
			token := StreamToken{
				Token:   resp.Token,
				IsFirst: isFirst,
				IsLast:  false,
			}

			select {
			case ch <- token:
				isFirst = false
			case <-ctx.Done():
				ch <- StreamToken{
					Error:        ctx.Err(),
					IsLast:       true,
					FinishReason: FinishReasonCancelled,
				}
				return
			}
		}
	}()

	return ch, nil
}

// Generate performs non-streaming generation.
func (a *LlamaCppAdapter) Generate(ctx context.Context, req GenerateRequest) (*GenerateResponse, error) {
	startTime := time.Now()

	// Convert to protobuf request
	pbReq := &pb.InferenceRequest{
		Prompt:            req.Prompt,
		MaxTokens:         int32(req.MaxTokens),
		Temperature:       req.Temperature,
		TopP:              req.TopP,
		TopK:              int32(req.TopK),
		RepetitionPenalty: req.RepetitionPenalty,
		Stop:              req.StopSequences,
		Stream:            false,
	}

	// Execute generation
	resp, err := a.client.Generate(ctx, pbReq)
	if err != nil {
		return nil, fmt.Errorf("generation failed: %w", err)
	}

	latency := time.Since(startTime).Milliseconds()
	tokens := len(strings.Fields(resp.Text)) // Rough estimate

	return &GenerateResponse{
		Text:            resp.Text,
		Tokens:          tokens,
		FinishReason:    mapFinishReason(resp.FinishReason),
		Latency:         float64(latency),
		TokensPerSec:    float64(tokens) / (float64(latency) / 1000.0),
		PromptTokens:    int(pbReq.MaxTokens),
		GeneratedTokens: tokens,
		Backend:         a.name,
		Model:           a.config.Model,
	}, nil
}

// Tokenize uses the backend's tokenizer.
func (a *LlamaCppAdapter) Tokenize(ctx context.Context, text string) ([]int, error) {
	req := &pb.TokenizeRequest{
		Text: text,
	}

	resp, err := a.client.Tokenize(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("tokenization failed: %w", err)
	}

	tokens := make([]int, len(resp.Tokens))
	for i, t := range resp.Tokens {
		tokens[i] = int(t)
	}

	return tokens, nil
}

// GetMetrics retrieves current backend metrics.
func (a *LlamaCppAdapter) GetMetrics(ctx context.Context) (*BackendMetrics, error) {
	// Call health endpoint to get basic metrics
	req := &pb.HealthRequest{}
	resp, err := a.client.Health(ctx, req)
	if err != nil {
		return &BackendMetrics{
			Healthy:   false,
			LastError: err.Error(),
		}, nil
	}

	return &BackendMetrics{
		Healthy:          resp.Healthy,
		ActiveRequests:   int(resp.ActiveRequests),
		TokensPerSec:     float64(resp.TokensPerSec),
		AvgLatencyMS:     float64(resp.AvgLatencyMs),
		GPUMemoryUsedMB:  resp.GpuMemoryUsedMb,
		GPUMemoryTotalMB: resp.GpuMemoryTotalMb,
	}, nil
}

// Health checks backend availability.
func (a *LlamaCppAdapter) Health(ctx context.Context) error {
	req := &pb.HealthRequest{}
	resp, err := a.client.Health(ctx, req)
	if err != nil {
		return fmt.Errorf("health check failed: %w", err)
	}

	if !resp.Healthy {
		return fmt.Errorf("backend reports unhealthy status")
	}

	return nil
}

// Close shuts down the gRPC connection.
func (a *LlamaCppAdapter) Close() error {
	if a.conn != nil {
		return a.conn.Close()
	}
	return nil
}

// Name returns the backend identifier.
func (a *LlamaCppAdapter) Name() string {
	return a.name
}

// Type returns "llama.cpp".
func (a *LlamaCppAdapter) Type() string {
	return "llama.cpp"
}

// mapFinishReason converts protobuf finish reason to adapter enum.
func mapFinishReason(reason string) FinishReason {
	switch reason {
	case "stop":
		return FinishReasonStop
	case "length":
		return FinishReasonLength
	case "stop_sequence":
		return FinishReasonStopSequence
	case "error":
		return FinishReasonError
	default:
		return FinishReasonStop
	}
}
