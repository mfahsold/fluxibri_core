// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package orchestrator provides the core query processing and worker orchestration engine.
//
// This package implements Fluxibri's central intelligence for processing user queries
// through a sophisticated multi-stage pipeline that includes query classification,
// document retrieval, latent reasoning, and intelligent worker cascade execution.
// The orchestrator coordinates between multiple specialized services and worker tiers
// to deliver high-quality responses efficiently.
//
// # Architecture Overview
//
// The orchestrator implements a research-backed query processing pipeline:
//
//  1. Query Classification: Analyzes query type (math, code, factual, reasoning, creative)
//  2. Adaptive Retrieval: Self-RAG pattern with context-free query optimization
//  3. Latent Reasoning: Advanced reasoning for complex queries using latent space models
//  4. Worker Cascade: Intelligent routing to appropriate worker tiers (micro/small/big)
//  5. Response Synthesis: Combines retrieved context with LLM generation
//  6. Self-Verification: Post-answer validation and optional retry mechanisms
//
// # Key Components
//
//   - Server: Main gRPC service implementing query processing pipeline
//   - Query Classification: Research-backed query type detection and optimization
//   - Latent Reasoning: Integration with latent space reasoning models
//   - Worker Selection: Energy-aware load balancing across worker tiers
//   - Document Retrieval: Multi-source retrieval with evidence gating
//   - Prompt Engineering: Dynamic prompt construction with context optimization
//
// # Research Foundation
//
// The orchestrator is built on multiple research contributions:
//   - Self-RAG (arXiv:2310.11511): Adaptive retrieval for context-free queries
//   - Chain-of-Thought: Step-by-step reasoning for complex problems
//   - Latent Space Computing: Vector-based reasoning for 50-80% token reduction
//   - Evidence Gating: Semantic similarity filtering for retrieval quality
//   - Energy-Aware Scheduling: Load balancing based on power consumption
//
// # Performance Characteristics
//
//   - Context-Free Queries: 75s → <10s (30-40% of queries via Self-RAG)
//   - Latent Reasoning: 50-80% token reduction for complex reasoning
//   - Worker Cascade: Automatic tier selection based on query complexity
//   - Evidence Gating: Improved retrieval precision via semantic filtering
//   - Self-Verification: Post-answer validation with optional retry
//
// # Usage
//
// The orchestrator is primarily used through its gRPC interface:
//
//	// Process a query through the full pipeline
//	response, err := client.Ask(ctx, &pb.QueryRequest{
//	    QueryText: "What is the capital of France?",
//	    SessionId: "user-session-123",
//	})
//
//	// Direct generation without retrieval (for simple queries)
//	response, err := client.Generate(ctx, &pb.GenerateRequest{
//	    Prompt: "Calculate 2+2",
//	    MaxTokens: 10,
//	})
//
// # Configuration
//
// The orchestrator respects extensive configuration options:
//   - Worker tier timeouts and resource allocation
//   - Latent reasoning thresholds and confidence levels
//   - Retrieval parameters and evidence gating settings
//   - Energy management and load balancing policies
//   - Feature flags for experimental capabilities
//
// See pkg/config for comprehensive configuration management.
package orchestrator

import (
	"context"
	"crypto/md5"
	"errors"
	"fmt"
	"math"
	"net/http"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/embedding"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/queryanalysis"
	"github.com/mfahsold/fluxibri_core/pkg/warpstore/energy"

	gtranslate "github.com/bregydoc/gtranslate"
	json "github.com/goccy/go-json"
	"github.com/google/uuid"
	"github.com/mfahsold/fluxibri_core/pkg/backendselector"
	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/grpcutil"
	"github.com/mfahsold/fluxibri_core/pkg/llmd"
	"github.com/mfahsold/fluxibri_core/pkg/metrics"
	"github.com/mfahsold/fluxibri_core/pkg/noderegistry"
	fluxredis "github.com/mfahsold/fluxibri_core/pkg/redis"
	"github.com/mfahsold/fluxibri_core/pkg/scheduler"
	"github.com/mfahsold/fluxibri_core/pkg/webresearch"
	webarchive "github.com/mfahsold/fluxibri_core/pkg/webresearch/archive"
	webservice "github.com/mfahsold/fluxibri_core/pkg/webresearch/service"
	"github.com/mfahsold/fluxibri_core/pkg/workerutil"
	latentpb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/latent"
	pb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"
	"github.com/prometheus/client_golang/prometheus"
	redislib "github.com/redis/go-redis/v9"
	"github.com/spf13/viper"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

// PromptOptions configures how a prompt is rendered.
type PromptOptions struct {
	Plan     *PromptPlan
	Guidance string
}

var (
	ErrRedisNotInitialized        = errors.New("redis client not initialized")
	ErrInvalidRequest             = errors.New("invalid request")
	ErrEmptyQuery                 = errors.New("query_text empty")
	ErrDirectGenerationFailed     = errors.New("direct generation failed")
	ErrCascadeFailed              = errors.New("cascade failed")
	ErrTokenSubscriptionFailed    = errors.New("token subscription failed")
	ErrStreamSendFailed           = errors.New("failed to send to stream")
	ErrMarshalJobFailed           = errors.New("failed to marshal job")
	ErrEnqueueVoiceJobFailed      = errors.New("failed to enqueue voice job")
	ErrAwaitVoiceJobFailed        = errors.New("failed to await voice job result")
	ErrUnmarshalVoiceJobFailed    = errors.New("failed to unmarshal voice job result")
	ErrWarpRetrievalFailed        = errors.New("warp retrieval failed")
	ErrTranslatedRetrievalFailed  = errors.New("translated retrieval failed")
	ErrConfigRedisOptions         = errors.New("failed to get Redis options from config")
	ErrConnectRedis               = errors.New("failed to connect to Redis after retries")
	ErrInitConsumerGroups         = errors.New("init consumer groups")
	ErrLoadTLSCreds               = errors.New("failed to load TLS credentials from environment")
	ErrConnectRetriever           = errors.New("failed to connect to retriever")
	ErrConnectLatentReasoner      = errors.New("failed to connect to latent reasoner")
	ErrFinalResultSendFailed      = errors.New("failed to send final result to stream")
	ErrTokenStream                = errors.New("token stream error")
	ErrResultStream               = errors.New("result stream error")
	ErrRequestCancelled           = errors.New("request cancelled")
	ErrTokenSubscriptionCancelled = errors.New("token subscription cancelled")
	ErrRerankHTTP                 = errors.New("rerank http error")
)

const defaultSystemPrompt = "You are Fluxibri, the in-house assistant for Fluxibri employees. Base answers strictly on the provided context; if the context does not contain the information, respond that it is unavailable. Use a concise, professional tone and include inline citations like [doc-id] referencing the documents you rely on."

const (
	errMsgEnqueueJob   = "failed to enqueue job"
	errMsgAwaitJob     = "failed to await job result"
	errMsgUnmarshalJob = "failed to unmarshal job result"
	// PHASE 1: Context key for passing selected tier through execution pipeline
	contextKeySelectedTier  = "selected_tier"
	contextKeyEnergySignals = "energy_signals"
	// 2025-10-28: Context key for explicit model selection (Cline integration)
	contextKeyExplicitModel = "explicit_model"
)

// job represents a generation task to be processed by a worker.
type job struct {
	JobID              string                   `json:"job_id"`
	Prompt             string                   `json:"prompt"`
	Timeout            int                      `json:"timeout"`
	PreferBackend      string                   `json:"prefer_backend,omitempty"`
	Role               string                   `json:"role,omitempty"`
	Attempts           int                      `json:"attempts,omitempty"`
	Temperature        float32                  `json:"temperature,omitempty"`
	Adapters           []string                 `json:"adapters,omitempty"`
	Queue              string                   `json:"queue,omitempty"`
	ClientID           string                   `json:"client_id,omitempty"`
	MaxTokens          int                      `json:"max_tokens,omitempty"`
	LatentAdvice       *workerutil.LatentAdvice `json:"latent_advice,omitempty"`
	QueryType          string                   `json:"query_type,omitempty"`
	SystemPromptSuffix string                   `json:"system_prompt_suffix,omitempty"`
	MinP               float32                  `json:"min_p,omitempty"`
	FrequencyPenalty   float32                  `json:"frequency_penalty,omitempty"`
	PresencePenalty    float32                  `json:"presence_penalty,omitempty"`
	RepeatPenalty      float32                  `json:"repeat_penalty,omitempty"`
	TopK               int                      `json:"top_k,omitempty"`
	TopP               float32                  `json:"top_p,omitempty"`
	GrammarRules       string                   `json:"grammar_rules,omitempty"` // GBNF grammar for constrained decoding
	Model              string                   `json:"model,omitempty"`         // Explicit model override (added 2025-10-28, Cline integration)
}

// jobResult is the payload returned by a worker.
type jobResult struct {
	Output           string      `json:"output"`
	PromptTokens     int         `json:"prompt_tokens"`
	CompletionTokens int         `json:"completion_tokens"`
	TotalTokens      int         `json:"total_tokens"`
	TokensPerSecond  float64     `json:"tokens_per_second"`
	GenerationMS     float64     `json:"generation_ms"`              // Changed from int64 to match llm_service.TokenMetrics
	SourceDocuments  []SourceDoc `json:"source_documents,omitempty"` // NEW: Citations from web research and local context
}

// SourceDoc captures citation metadata for a single source document
type SourceDoc struct {
	DocID    string  `json:"doc_id"`
	Title    string  `json:"title,omitempty"`
	URL      string  `json:"url,omitempty"`
	Provider string  `json:"provider,omitempty"` // "searxng", "brave", "warp", "local"
	Score    float32 `json:"score,omitempty"`
	Type     string  `json:"type"` // "web" or "local"
}

// ensureConsumerGroups creates the necessary Redis consumer groups for the job queues if they don't exist.
// This is crucial for workers to be able to pull jobs from the streams.
func ensureConsumerGroups(rdb *redislib.Client) error {
	return fluxredis.EnsureConsumerGroups(rdb, fluxredis.GetJobQueues())
}

// translate may be replaced in tests.
var translate = func(text string) (string, error) {
	return gtranslate.TranslateWithParams(text, gtranslate.TranslationParams{From: "auto", To: "en"})
}

var (
	// generateID can be replaced in tests to provide predictable job IDs.
	generateID = defaultGenerateID
)

func defaultGenerateID() string {
	return uuid.NewString()
}

// Server implements the orchestrator gRPC service.
type Server struct {
	pb.UnimplementedLLMServiceServer
	pb.UnimplementedOrchestratorServer
	RDB             *redislib.Client
	Retriever       pb.RetrieverClient
	RetrConn        *grpc.ClientConn
	LatentReasoner  latentpb.LatentReasonerClient
	LatentConn      *grpc.ClientConn
	WolPort         int
	Registry        noderegistry.Registry
	JobTimeout      time.Duration
	RetrTimeout     time.Duration
	QueueMicro      string
	QueueSmall      string
	QueueBig        string
	QueueVoice      string
	Mode            atomic.Value
	Decorators      PromptDecorators
	Preprocessor    PromptPreprocessor
	guardrails      *GuardrailPolicy
	planner         *Planner
	poolCancel      context.CancelFunc
	sessionMem      *sessionMemoryStore
	verifyState     *verificationState
	promptTuner     *promptTuner
	webResearch     *webservice.Service
	webArchive      webresearch.Archive
	webResearchTier string
	localReasoner   *Reasoner
	backendSelector *backendselector.Selector
	previewBuilder  *PreviewBuilder // Interactive web research preview generation
	embeddingRouter *EmbeddingRouter

	// Direct backend clients (added 2025-10-21, LocalAI/Ollama integration)
	localaiClient InferenceBackend // LocalAI client for direct inference (optional)
	ollamaClient  InferenceBackend // Ollama client for direct inference (optional)

	// llm-d Gateway clients keyed by tier (Phase 3 distributed inference)
	llmdClients  map[TierType]*llmd.Client
	llmdClientMu sync.RWMutex
}

func (s *Server) currentMode() string {
	if mode, ok := s.Mode.Load().(energy.Profile); ok {
		return mode.String()
	}
	return "unknown"
}

// CurrentMode safely exposes the orchestrator's energy mode for consumers such
// as tests without granting write access to the atomic value.
func (s *Server) CurrentMode() string {
	return s.currentMode()
}

func (s *Server) contextWithRetrievalTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	if s.RetrTimeout <= 0 {
		return ctx, nil
	}
	if deadline, ok := ctx.Deadline(); ok {
		if time.Until(deadline) <= s.RetrTimeout {
			return ctx, nil
		}
	}
	return context.WithTimeout(ctx, s.RetrTimeout)
}

// publishStatus publishes a status update to the client HUD.
func (s *Server) publishStatus(ctx context.Context, jobID, eventType string, payload map[string]any) {
	if s.RDB == nil {
		return
	}

	// CRITICAL DEBUG: Log what we're publishing
	logging.Logger.Sugar().Infow("📤 [PUBLISH_STATUS_START] Publishing status event",
		"job_id", jobID,
		"event_type", eventType,
		"payload", payload,
	)

	msg := statusPayloadPool.Get().(*statusPayload)
	msg.JobID = jobID
	msg.Event = eventType
	msg.Timestamp = time.Now().UTC().Format(time.RFC3339)
	msg.Payload = payload
	defer func() {
		msg.JobID = ""
		msg.Event = ""
		msg.Timestamp = ""
		msg.Payload = nil
		statusPayloadPool.Put(msg)
	}()

	buf := borrowJSONBuffer()
	defer releaseJSONBuffer(buf)

	enc := json.NewEncoder(buf)
	if err := enc.Encode(msg); err != nil {
		logging.Logger.Sugar().Warnw("failed to marshal status payload", "error", err)
		return
	}
	if buf.Len() > 0 {
		data := buf.Bytes()
		if data[len(data)-1] == '\n' {
			buf.Truncate(len(data) - 1)
		}
	}

	payloadStr := buf.String()

	// CRITICAL DEBUG: Log the actual JSON being published
	logging.Logger.Sugar().Infow("📤 [PUBLISH_STATUS_JSON] Marshaled JSON payload",
		"job_id", jobID,
		"event_type", eventType,
		"json_payload", payloadStr,
		"json_length", len(payloadStr),
	)

	// Publish to a general status channel for the job
	if err := s.RDB.Publish(ctx, "status:"+jobID, payloadStr).Err(); err != nil {
		logging.Logger.Sugar().Warnw("failed to publish status update", "job_id", jobID, "event", eventType, "error", err)
	} else {
		logging.Logger.Sugar().Infow("✅ [PUBLISH_STATUS_SUCCESS] Status event published to Redis",
			"job_id", jobID,
			"event_type", eventType,
			"redis_channel", "status:"+jobID,
		)
	}
}

// Redis connections are established via pkg/redis.ConnectWithRetry.

// NewServer creates a Server using environment configuration.
func NewServer(reg noderegistry.Registry, creds credentials.TransportCredentials) (*Server, error) {
	opts, err := config.RedisOptions()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrConfigRedisOptions, err)
	}

	// Use retry logic for robust startup - tolerates slight timing variations
	rdb, err := fluxredis.ConnectWithRetry(opts, 5)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrConnectRedis, err)
	}

	// Initialize backend selector
	var backendSelector *backendselector.Selector
	if registry := config.GetBackendRegistry(); registry != nil {
		if sel, err := backendselector.New(registry); err != nil {
			logging.Logger.Sugar().Warnf("failed to initialize backend selector: %v", err)
		} else {
			backendSelector = sel
			logging.Logger.Sugar().Info("backend selector initialized")
		}
	} else {
		logging.Logger.Sugar().Warn("backend registry not loaded, backend selector will be disabled")
	}

	// Initialize Redis consumer groups for job queues
	if err := ensureConsumerGroups(rdb); err != nil { // Ensure consumer groups are created
		return nil, fmt.Errorf("%w: %w", ErrInitConsumerGroups, err)
	}

	// Connect to retriever with retry logic - critical for Docker startup where
	// DNS resolution + TLS handshake may take longer than a single 5s timeout.
	// Use shared grpcutil helpers for creds and dial options.
	retrieverAddr := config.RetrieverAddr()
	logging.Logger.Sugar().Infof("🎯 Retriever address resolved: %s (from env RETRIEVER_ADDR or RETRIEVER_HOST:RETRIEVER_PORT)", retrieverAddr)

	tc := creds
	if tc == nil {
		logging.Logger.Sugar().Warnf("⚠️ No credentials provided to NewServer() - falling back to environment variables")
		logging.Logger.Sugar().Infof("🔑 Loading TLS credentials for retriever connection from environment...")
		if c, err := grpcutil.ClientTransportCredentials(retrieverAddr); err == nil {
			tc = c
			logging.Logger.Sugar().Infof("✅ TLS credentials loaded successfully from environment")
		} else {
			logging.Logger.Sugar().Errorf("❌ Failed to load TLS credentials from environment: %v", err)
			return nil, fmt.Errorf("%w for retriever '%s': %w", ErrLoadTLSCreds, retrieverAddr, err)
		}
	} else {
		logging.Logger.Sugar().Infof("✅ Using credentials provided to NewServer() (from command-line flags)")
	}

	var conn *grpc.ClientConn
	var connErr error
	maxRetries := 5
	for attempt := 1; attempt <= maxRetries; attempt++ {
		dialCtx, cancelDial := context.WithTimeout(context.Background(), 15*time.Second)
		dOpts := grpcutil.DefaultDialOptions(tc, grpc.WithBlock())

		// Log detailed TLS config before dial attempt
		if tc != nil {
			// Extract TLS info from credentials if possible
			tlsInfo := tc.Info()
			logging.Logger.Sugar().Infof("🔐 Attempting gRPC dial: addr=%s, tls=enabled, protocol=%s, timeout=15s, attempt=%d/%d",
				retrieverAddr, tlsInfo.SecurityProtocol, attempt, maxRetries)
			logging.Logger.Sugar().Debugf("🔍 Dial options: WithBlock=true, KeepAlive=enabled, TLS=%v", tlsInfo)
		} else {
			logging.Logger.Sugar().Infof("🔓 Attempting gRPC dial: addr=%s, tls=disabled, timeout=15s, attempt=%d/%d",
				retrieverAddr, attempt, maxRetries)
		}

		logging.Logger.Sugar().Debugf("🔌 Executing grpc.DialContext with %d options...", len(dOpts))
		conn, connErr = grpc.DialContext(dialCtx, retrieverAddr, dOpts...)
		cancelDial()

		if connErr == nil {
			logging.Logger.Sugar().Infof("✅ Connected to retriever at %s (attempt %d/%d)", retrieverAddr, attempt, maxRetries)
			// Log connection state details
			state := conn.GetState()
			logging.Logger.Sugar().Debugf("🔗 Connection state: %v", state)
			break
		}

		// Enhanced error logging with error type analysis
		logging.Logger.Sugar().Errorf("❌ gRPC dial failed: error_type=%T, error=%v", connErr, connErr)
		if attempt < maxRetries {
			backoffDuration := time.Duration(1<<uint(attempt-1)) * time.Second
			logging.Logger.Sugar().Warnf("❌ Failed to connect to retriever at %s (attempt %d/%d): %v, retrying in %v",
				retrieverAddr, attempt, maxRetries, connErr, backoffDuration)
			time.Sleep(backoffDuration)
		} else {
			logging.Logger.Sugar().Errorf("❌ Final attempt failed - no more retries")
		}
	}
	if connErr != nil {
		logging.Logger.Sugar().Errorf("🚫 All connection attempts exhausted: addr=%s, attempts=%d, final_error=%v",
			retrieverAddr, maxRetries, connErr)
		return nil, fmt.Errorf("%w at %s after %d attempts: %w", ErrConnectRetriever, retrieverAddr, maxRetries, connErr)
	}

	stub := pb.NewRetrieverClient(conn)

	s := &Server{
		RDB:         rdb,
		Retriever:   stub,
		RetrConn:    conn,
		WolPort:     config.BigModelWOLPort(),
		Registry:    reg,
		JobTimeout:  config.JobTimeout(),
		RetrTimeout: config.RetrieverTimeout(),
		QueueMicro:  config.JobQueueMicro(),
		QueueSmall:  config.JobQueueSmall(),
		QueueBig:    config.JobQueueBig(),
		QueueVoice:  config.JobQueueVoice(),
		Decorators: PromptDecorators{
			PepTalk:      config.PepTalk(),
			FantasyWorld: config.FantasyWorld(),
		},
		Preprocessor:    newPromptPreprocessorFromEnv(),
		backendSelector: backendSelector,
		llmdClients:     make(map[TierType]*llmd.Client),
	}
	s.sessionMem = newSessionMemoryStore(rdb)
	s.verifyState = newVerificationState()
	s.promptTuner = newPromptTuner(rdb)
	s.guardrails = newGuardrailPolicyFromEnv()
	s.planner = newPlanner(s.Preprocessor, stub, s.guardrails, s.RetrTimeout)

	// Initialize latent reasoner client
	latentAddr := viper.GetString("LATENT_REASONER_ADDR")
	if latentAddr == "" {
		latentAddr = "localhost:5001" // Default address for latent reasoner
	}

	latentCtx, latentCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer latentCancel()

	// Use shared TLS + dial helpers for latent reasoner
	latentCreds, lerr := grpcutil.ClientTransportCredentials(latentAddr)
	if lerr != nil {
		logging.Logger.Sugar().Warnf("Failed to derive credentials for latent reasoner: %v (using defaults)", lerr)
	}
	latentDialOpts := grpcutil.DefaultDialOptions(latentCreds, grpc.WithBlock(),
		grpc.WithDefaultCallOptions(
			grpc.MaxCallRecvMsgSize(16*1024*1024),
			grpc.MaxCallSendMsgSize(16*1024*1024),
		),
	)

	latentConn, err := grpc.DialContext(latentCtx, latentAddr, latentDialOpts...)

	if err != nil {
		logging.Logger.Sugar().Warnf("Failed to connect to latent reasoner at %s: %v", latentAddr, err)
		logging.Logger.Sugar().Warn("Latent reasoning will be unavailable")
	} else {
		s.LatentReasoner = latentpb.NewLatentReasonerClient(latentConn)
		s.LatentConn = latentConn
		logging.Logger.Sugar().Infof("Successfully connected to latent reasoner service at %s", latentAddr)
	}

	hiddenSize := viper.GetInt("LATENT_HIDDEN_SIZE")
	if hiddenSize <= 0 {
		hiddenSize = 4096
	}
	maxLayers := viper.GetInt("LATENT_MAX_LAYERS")
	if maxLayers <= 0 {
		maxLayers = 32
	}
	s.localReasoner = NewReasoner(hiddenSize, maxLayers)
	if gain := float32(viper.GetFloat64("LATENT_DEFAULT_GAIN")); gain > 0 {
		s.localReasoner.SetDefaultGain(gain)
	}
	if vecPath := strings.TrimSpace(viper.GetString("LATENT_STEERING_VECTOR")); vecPath != "" {
		if err := s.localReasoner.LoadSteeringVectorFromFile(vecPath); err != nil {
			logging.Logger.Sugar().Warnw("failed to load latent steering vector",
				"path", vecPath,
				"error", err,
			)
		}
	}

	if config.LLMDEnabled() {
		if router, err := NewEmbeddingRouter(); err != nil {
			logging.Logger.Sugar().Warnw("distributed embedding router init failed", "error", err)
		} else {
			s.embeddingRouter = router
			logging.Logger.Sugar().Info("distributed embedding router initialized")
		}
	}

	s.webResearchTier = "balanced"
	if config.WebResearchEnabled() {
		opts := config.WebResearchOptions()
		var archives []webresearch.Archive
		for _, backend := range opts.ArchiveBackends {
			switch backend {
			case "redis":
				archives = append(archives, webarchive.NewRedisArchive(rdb, opts.ArchiveTTL, opts.ArchiveMaxDocs))
			case "warp":
				warpArch, err := webarchive.NewWarpArchive(opts.ArchiveWarpPath, opts.ArchiveTTL, opts.ArchiveMaxDocs)
				if err != nil {
					logging.Logger.Sugar().Warnw("warp archive init failed", "error", err)
					continue
				}
				if warpArch != nil {
					archives = append(archives, warpArch)
				}
			}
		}
		archive := webarchive.NewMultiArchive(archives...)
		if svc, err := webservice.New(opts, archive); err != nil {
			logging.Logger.Sugar().Warnw("web research init failed", "error", err)
		} else {
			s.webResearch = svc
			s.webArchive = archive
			s.webResearchTier = opts.DefaultTier
			logging.Logger.Sugar().Info("web research pipeline enabled")
		}
	}

	// Initialize preview builder for interactive web research UX
	s.previewBuilder = NewPreviewBuilder(logging.Logger)
	logging.Logger.Sugar().Info("preview builder initialized for interactive web research")

	// Initialize direct backend clients (added 2025-10-21, LocalAI/Ollama integration)
	if config.LocalAIEnabled() {
		localaiURL := config.LocalAIURL()
		localaiModel := config.LocalAIModel()
		localaiTimeout := config.LocalAITimeout()

		if localaiClient, err := NewLocalAIClient(localaiURL, localaiModel, localaiTimeout); err != nil {
			logging.Logger.Sugar().Warnf("⚠️ Failed to initialize LocalAI client: %v (continuing without LocalAI)", err)
		} else {
			s.localaiClient = localaiClient
			logging.Logger.Sugar().Infof("✅ LocalAI client initialized: url=%s, model=%s, timeout=%v", localaiURL, localaiModel, localaiTimeout)
		}
	} else {
		logging.Logger.Sugar().Info("ℹ️ LocalAI backend disabled (LOCALAI_ENABLED=false)")
	}

	if config.OllamaEnabled() {
		ollamaURL := config.OllamaURL()
		ollamaModel := config.OllamaModel()
		ollamaTimeout := config.OllamaTimeout()

		if ollamaClient, err := NewOllamaClient(ollamaURL, ollamaModel, ollamaTimeout); err != nil {
			logging.Logger.Sugar().Warnf("⚠️ Failed to initialize Ollama client: %v (continuing without Ollama)", err)
		} else {
			s.ollamaClient = ollamaClient
			logging.Logger.Sugar().Infof("✅ Ollama client initialized: url=%s, model=%s, timeout=%v", ollamaURL, ollamaModel, ollamaTimeout)
		}
	} else {
		logging.Logger.Sugar().Info("ℹ️ Ollama backend disabled (OLLAMA_ENABLED=false)")
	}

	// Initialize llm-d Gateway clients (Phase 3 distributed inference).
	// We create one pooled HTTP client per tier to reuse HTTP/2 connections,
	// following gRPC performance best practices (reuse stubs/channels).
	if config.LLMDEnabled() {
		llmdGatewayHost := strings.TrimSpace(viper.GetString("LLMD_GATEWAY_HOST"))
		llmdGatewayPort := strings.TrimSpace(viper.GetString("LLMD_GATEWAY_PORT"))
		if llmdGatewayHost == "" {
			llmdGatewayHost = "fluxibri-gateway.fluxibri.svc.cluster.local"
		}
		if llmdGatewayPort == "" {
			llmdGatewayPort = "8000"
		}
		llmdGatewayURL := fmt.Sprintf("http://%s:%s", llmdGatewayHost, llmdGatewayPort)
		logging.Logger.Sugar().Infof("✅ llm-d Gateway enabled: base_url=%s", llmdGatewayURL)

		apiKey := strings.TrimSpace(viper.GetString("LLMD_API_KEY"))
		if apiKey == "" {
			logging.Logger.Sugar().Info("ℹ️ llm-d API key not configured; proceeding without authentication header")
		}

		for _, tier := range []TierType{TierMicro, TierSmall, TierBig} {
			endpoint := strings.TrimSpace(s.getLLMDEndpoint(tier))
			if endpoint == "" {
				logging.Logger.Sugar().Warnw("llm-d endpoint missing for tier; skipping client initialization",
					"tier", tier.String(),
				)
				continue
			}

			transport := &http.Transport{
				MaxConnsPerHost:       64,
				MaxIdleConns:          128,
				MaxIdleConnsPerHost:   32,
				IdleConnTimeout:       120 * time.Second,
				TLSHandshakeTimeout:   10 * time.Second,
				ExpectContinueTimeout: 1 * time.Second,
			}

			blockingClient := &http.Client{
				Timeout:   90 * time.Second,
				Transport: transport,
			}
			streamingClient := &http.Client{
				Timeout:   0,
				Transport: transport,
			}

			opts := []llmd.ClientOption{
				llmd.WithHTTPClient(blockingClient),
				llmd.WithStreamingHTTPClient(streamingClient),
			}
			if apiKey != "" {
				opts = append(opts, llmd.WithAPIKey(apiKey))
			}

			tierClient := llmd.NewClient(endpoint, opts...)
			s.llmdClients[tier] = tierClient

			logging.Logger.Sugar().Infow("llm-d tier client initialized with pooled transport",
				"tier", tier.String(),
				"endpoint", endpoint,
				"max_idle_conns", transport.MaxIdleConnsPerHost,
			)
		}

		if len(s.llmdClients) == 0 {
			logging.Logger.Sugar().Warn("⚠️ llm-d enabled but no tier endpoints configured; falling back to worker queue")
		}
	} else {
		logging.Logger.Sugar().Info("ℹ️ llm-d Gateway disabled (LLMD_ENABLED=false, using worker-based inference)")
	}

	// Register HTTP backends as virtual workers (added 2025-10-22, Phase 1b)
	// This enables cascade routing to HTTP clients by registering them
	// as pseudo-workers in the registry with tier information
	initCtx := context.Background()
	if err := s.registerHttpBackendWorkers(initCtx); err != nil {
		logging.Logger.Sugar().Warnf("⚠️ Failed to register HTTP backend workers: %v (continuing without virtual workers)", err)
	} else {
		// Start heartbeat monitoring to keep virtual workers alive in registry
		// Use background context that persists for server lifetime
		go s.startHttpBackendHeartbeats(context.Background())
	}

	m := viper.GetString("ENERGY_MODE")
	if m == "" {
		m = "eco"
	}
	profile := energy.ParseProfile(m)
	energy.SetCurrent(profile)
	s.Mode.Store(profile)
	s.poolCancel = metrics.ExportRedisPoolStats("orchestrator", rdb)
	return s, nil
}

// Close shuts down connections opened by the server.
func (s *Server) Close() {
	if s.poolCancel != nil {
		s.poolCancel()
	}
	if s.RDB != nil {
		if err := s.RDB.Close(); err != nil {
			logging.Logger.Sugar().Warnf("failed to close redis client: %v", err)
		}
	}
	if s.RetrConn != nil {
		if err := s.RetrConn.Close(); err != nil {
			logging.Logger.Sugar().Warnf("failed to close retriever connection: %v", err)
		}
	}
	if s.LatentConn != nil {
		if err := s.LatentConn.Close(); err != nil {
			logging.Logger.Sugar().Warnf("failed to close latent reasoner connection: %v", err)
		}
	}
}

// INJECTION POINT #1: selectWorkerTier - Tier Selection Logic
// Phase 1 Implementation (2025-10-22)
// This function implements intelligent query complexity analysis to route queries
// to the most appropriate worker tier (micro/small/big) based on:
// - Query length (characters)
// - Word count
// - Complexity flag from parallel orchestrator
//
// Tier assignment strategy:
//   - Micro (score < 0.3): Simple queries → Ollama Pico (4-5s latency) - lightweight, fast
//   - Small (0.3 ≤ score < 0.6): Medium queries → LocalAI Small (8-10s latency) - balanced
//   - Big (score ≥ 0.6): Complex queries → LocalAI Big (15-20s latency) - high quality
func (s *Server) selectWorkerTier(query string, isComplex bool, signals *pb.EnergySignals) string {
	decision := classifyQueryTier(query, isComplex)
	tier := decision.Tier
	originalTier := tier
	if signals != nil {
		mode := strings.ToLower(strings.TrimSpace(signals.GetCurrentMode()))
		battery := signals.GetBatteryPercent()
		price := signals.GetElectricityPriceEurKwh()
		solar := signals.GetSolarGenerationW()
		budget := signals.GetEnergyBudgetMws()
		downscale := (mode == "eco") ||
			(price > 0 && price >= 0.45) ||
			(battery > 0 && battery <= 20) ||
			(budget > 0 && budget <= 2000)
		upscale := (mode == "performance") ||
			(solar >= 800) ||
			(battery >= 80)

		switch {
		case downscale && !upscale:
			tier = tier.NextDown()
			logging.Logger.Sugar().Infow("[TIER_SELECTION][ENERGY] Tier downscaled due to energy constraints",
				"requested_mode", mode,
				"battery_percent", battery,
				"electricity_price_eur_kwh", price,
				"energy_budget_mws", budget,
				"solar_generation_w", solar,
				"previous_tier", originalTier.String(),
				"new_tier", tier.String(),
			)
		case upscale:
			tier = tier.NextUp()
			logging.Logger.Sugar().Infow("[TIER_SELECTION][ENERGY] Tier upgraded due to abundant energy",
				"requested_mode", mode,
				"battery_percent", battery,
				"electricity_price_eur_kwh", price,
				"energy_budget_mws", budget,
				"solar_generation_w", solar,
				"previous_tier", originalTier.String(),
				"new_tier", tier.String(),
			)
		}
	}

	// Record metrics and logging
	tierSelectionCounter.WithLabelValues(tier.String()).Inc()
	tierSelectionHistogram.WithLabelValues(tier.String()).Observe(decision.Score)

	logFields := []any{
		"tier", tier.String(),
		"complexity_score", decision.Score,
		"query_length", decision.QueryLength,
		"word_count", decision.WordCount,
		"is_complex", isComplex,
	}
	if signals != nil {
		logFields = append(logFields,
			"energy_mode", strings.ToLower(strings.TrimSpace(signals.GetCurrentMode())),
			"battery_percent", signals.GetBatteryPercent(),
			"solar_generation_w", signals.GetSolarGenerationW(),
			"energy_budget_mws", signals.GetEnergyBudgetMws(),
			"electricity_price_eur_kwh", signals.GetElectricityPriceEurKwh(),
		)
	}
	if len(decision.Reasons) > 0 {
		logFields = append(logFields, "reasons", decision.Reasons)
	}
	logging.Logger.Sugar().Debugw("[TIER_SELECTION] Query analyzed", logFields...)

	return tier.String()
}

func deriveCascadeHintsFromEnergy(signals *pb.EnergySignals) *CascadeHints {
	if signals == nil {
		return nil
	}

	mode := strings.ToLower(strings.TrimSpace(signals.GetCurrentMode()))
	battery := signals.GetBatteryPercent()
	price := signals.GetElectricityPriceEurKwh()
	solar := signals.GetSolarGenerationW()
	budget := signals.GetEnergyBudgetMws()

	downscale := (mode == "eco") ||
		(price > 0 && price >= 0.45) ||
		(battery > 0 && battery <= 20) ||
		(budget > 0 && budget <= 2000)
	upscale := (mode == "performance") ||
		(solar >= 800) ||
		(battery >= 80)

	hints := &CascadeHints{}
	switch {
	case downscale && !upscale:
		hints.InitialTier = "micro"
		hints.ConfidenceCeiling = 0.85
		hints.ConfidenceFloor = 0.45
		return hints
	case upscale:
		hints.InitialTier = "big"
		hints.ConfidenceDelta = -0.05
		hints.ConfidenceFloor = 0.6
		return hints
	default:
		if mode == "balanced" {
			hints.InitialTier = "small"
			return hints
		}
		// Default fallback: use small tier with neutral settings
		hints.InitialTier = "small"
		return hints
	}
}

// resolveModelName maps client-provided model names to actual backend model identifiers.
// Added 2025-10-28 for Cline integration (GitHub Copilot coding assistant).
//
// Supports three formats:
//  1. OpenAI-style tier names: "llmd-micro", "llmd-small", "llmd-big", "llmd-coding", "llmd-ocr"
//  2. Direct Ollama model names: "qwen2.5:0.5b", "qwen2.5-coder:7b-instruct", "llava:7b"
//  3. HuggingFace model names: "meta-llama/Llama-3.1-8B-Instruct"
//
// Returns:
//   - Resolved model name (e.g., "qwen2.5-coder:7b-instruct")
//   - Empty string if modelName is empty (fallback to tier-based selection)
//
// Configuration via environment variables:
//   - OLLAMA_CODING_MODEL (default: "qwen2.5-coder:7b-instruct")
//   - OLLAMA_OCR_MODEL (default: "llava:7b")
//   - LLMD_MICRO_MODEL (default: "qwen2.5:0.5b")
//   - LLMD_SMALL_MODEL (default: "qwen2.5:7b")
//   - LLMD_BIG_MODEL (default: "qwen2.5:14b")
//
// See docs/technical/guides/Model_Name_Mapping.md for complete mapping table.
func resolveModelName(modelName string) string {
	modelName = strings.TrimSpace(modelName)
	if modelName == "" {
		return "" // Empty = use tier-based selection
	}

	// Format 1: OpenAI-style tier names (from Cline, Open WebUI, etc.)
	switch modelName {
	case "llmd-micro":
		if m := viper.GetString("LLMD_MICRO_MODEL"); m != "" {
			return m
		}
		return "qwen2.5:0.5b" // Default micro model
	case "llmd-small":
		if m := viper.GetString("LLMD_SMALL_MODEL"); m != "" {
			return m
		}
		return "qwen2.5:7b" // Default small model
	case "llmd-big":
		if m := viper.GetString("LLMD_BIG_MODEL"); m != "" {
			return m
		}
		return "qwen2.5:14b" // Default big model
	case "llmd-coding":
		if m := viper.GetString("OLLAMA_CODING_MODEL"); m != "" {
			return m
		}
		return "qwen2.5-coder:7b-instruct" // Default coding model
	case "llmd-ocr":
		if m := viper.GetString("OLLAMA_OCR_MODEL"); m != "" {
			return m
		}
		return "llava:7b" // Default OCR model
	}

	// Format 2 & 3: Direct Ollama or HuggingFace names (pass-through)
	// Examples:
	//   - "qwen2.5-coder:7b-instruct" (Ollama)
	//   - "meta-llama/Llama-3.1-8B-Instruct" (HuggingFace)
	//   - "command-r:35b-instruct" (Ollama function calling)
	return modelName
}

func (s *Server) Ask(ctx context.Context, req *pb.QueryRequest) (*pb.QueryResponse, error) {
	startTime := time.Now()

	if s.RDB == nil {
		return nil, status.Error(codes.Internal, ErrRedisNotInitialized.Error())
	}

	sessionID := strings.TrimSpace(req.GetSessionId())
	if sessionID == "" {
		sessionID = uuid.NewString()
	}

	rawQuery := strings.TrimSpace(req.GetQueryText())
	if rawQuery == "" {
		return nil, status.Error(codes.InvalidArgument, ErrEmptyQuery.Error())
	}

	// Model selection (2025-10-28: Added for Cline integration)
	// If client provides explicit model name (e.g., "llmd-coding"), resolve it
	// to backend model name (e.g., "qwen2.5-coder:7b-instruct") and attach to context.
	// This overrides tier-based model selection in worker_cascade.go.
	explicitModel := resolveModelName(req.GetModelName())
	if explicitModel != "" {
		ctx = context.WithValue(ctx, contextKeyExplicitModel, explicitModel)
		logging.Logger.Sugar().Infow("🎯 [MODEL_SELECTION] Explicit model requested",
			"session_id", sessionID,
			"requested_model", req.GetModelName(),
			"resolved_model", explicitModel,
		)
	}

	energySignals := req.GetEnergySignals()
	if energySignals != nil {
		ctx = context.WithValue(ctx, contextKeyEnergySignals, energySignals)
		logging.Logger.Sugar().Infow("⚡ [ENERGY] Signals received from client",
			"session_id", sessionID,
			"solar_w", energySignals.GetSolarGenerationW(),
			"battery_percent", energySignals.GetBatteryPercent(),
			"battery_available_mwh", energySignals.GetBatteryAvailableMwh(),
			"electricity_price_eur_kwh", energySignals.GetElectricityPriceEurKwh(),
			"current_mode", energySignals.GetCurrentMode(),
			"current_tier", energySignals.GetCurrentTier(),
			"energy_budget_mws", energySignals.GetEnergyBudgetMws(),
		)
	}
	cascadeHints := deriveCascadeHintsFromEnergy(energySignals)
	if cascadeHints != nil {
		logging.Logger.Sugar().Infow("⚡ [ENERGY] Cascade hints derived from energy signals",
			"session_id", sessionID,
			"initial_tier", cascadeHints.InitialTier,
			"confidence_delta", cascadeHints.ConfidenceDelta,
			"confidence_floor", cascadeHints.ConfidenceFloor,
			"confidence_ceiling", cascadeHints.ConfidenceCeiling,
		)
	}

	// ========================================================================
	// 🎭 INTERACTIVE WEB RESEARCH: Two-Stage Flow
	// ========================================================================
	// Check if client requested interactive web research (opt-in via flag)
	// Stage 1: Generate preview from local docs + ask user for consent
	// Stage 2: Execute web research if approved (handled by ConfirmWebResearch RPC)
	if req.GetInteractiveWebResearch() {
		return s.askInteractive(ctx, req, sessionID, rawQuery, startTime)
	}

	// ========================================================================
	// 📊 DEEP INSIGHTS: Query Ingestion Analysis
	// ========================================================================
	// Log comprehensive query characteristics for debugging and optimization
	wordCount := len(strings.Fields(rawQuery))
	hasQuestion := strings.Contains(rawQuery, "?")
	hasNumbers := regexp.MustCompile(`\d+`).MatchString(rawQuery)
	hasCode := regexp.MustCompile(`[{}()\[\];]|def |class |import |function |const |var |let `).MatchString(rawQuery)
	hasURL := regexp.MustCompile(`https?://`).MatchString(rawQuery)

	// Detect query language (basic heuristic)
	queryLang := "en"
	if regexp.MustCompile(`[äöüÄÖÜß]`).MatchString(rawQuery) {
		queryLang = "de"
	} else if regexp.MustCompile(`[àâäéèêëïîôùûüÿçÀÂÄÉÈÊËÏÎÔÙÛÜŸÇ]`).MatchString(rawQuery) {
		queryLang = "fr"
	} else if regexp.MustCompile(`[áéíóúüñÁÉÍÓÚÜÑ¿¡]`).MatchString(rawQuery) {
		queryLang = "es"
	}

	logging.Logger.Sugar().Infow("🚀 [ASK_START] Processing query with deep analysis",
		"session_id", sessionID,
		"query_length", len(rawQuery),
		"query_word_count", wordCount,
		"query_preview", truncateString(rawQuery, 100),
		"query_hash", fmt.Sprintf("%x", md5.Sum([]byte(rawQuery)))[:8],
		"has_question_mark", hasQuestion,
		"has_numbers", hasNumbers,
		"has_code_syntax", hasCode,
		"has_url", hasURL,
		"detected_language", queryLang,
		"session_new", req.GetSessionId() == "",
		"top_k_override", req.GetTopK(),
		"client_metadata", extractClientMetadata(ctx),
	)

	// ========================================================================
	// Phase 1: Query Classification
	// ========================================================================
	phase1Start := time.Now()
	queryType := ClassifyQuery(rawQuery)
	samplingParams := queryType.GetOptimalSampling()

	// NOTE: systemPromptSuffix here is tier-agnostic (backward compatibility)
	// The worker_cascade.go will override with tier-specific suffix via
	// GetSystemPromptSuffixForTier(currentTier) - see DRY consolidation Oct 2025
	systemPromptSuffix := queryType.GetSystemPromptSuffix()

	// NOTE: maxTokens here is base value before tier scaling
	// The worker_cascade.go will apply tier scaling (micro=0.6×, small=1.0×, big=1.5×)
	// after keyword adjustments - see FrugalGPT tier-aware token budgets Oct 2025
	maxTokens := queryType.GetMaxTokens()

	// Phase 1.5: Adjust MaxTokens based on query complexity keywords
	// (e.g., "explain" → 2x, "comprehensive" → 4x, "briefly" → 0.5x)
	baseMaxTokens := maxTokens
	maxTokens = AdjustMaxTokensForComplexity(rawQuery, maxTokens)

	// Phase 1.6: Handle client-specified MaxTokens and Mode overrides
	clientMaxTokens := int(req.GetMaxTokens())
	clientMode := strings.ToLower(strings.TrimSpace(req.GetMode()))

	if clientMaxTokens > 0 {
		// Explicit MaxTokens override from --max-tokens flag
		maxTokens = clientMaxTokens
		logging.Logger.Sugar().Infow("[QUERY_CLASSIFICATION] MaxTokens overridden by client",
			"auto_tokens", baseMaxTokens,
			"client_override", clientMaxTokens,
		)
	} else if clientMode != "" && clientMode != "auto" {
		// Mode-based presets (--mode fast|comprehensive|expert)
		switch clientMode {
		case "fast":
			maxTokens = 150 // Brief, concise answers
			samplingParams.Temperature = 0.2
			logging.Logger.Sugar().Infow("[QUERY_CLASSIFICATION] Fast mode selected",
				"max_tokens", maxTokens,
			)
		case "comprehensive":
			maxTokens = 1024 // Detailed explanations
			samplingParams.Temperature = 0.5
			logging.Logger.Sugar().Infow("[QUERY_CLASSIFICATION] Comprehensive mode selected",
				"max_tokens", maxTokens,
			)
		case "expert":
			maxTokens = 2048 // In-depth analysis
			samplingParams.Temperature = 0.6
			// TODO: Enable web research and CoT steering for expert mode
			logging.Logger.Sugar().Infow("[QUERY_CLASSIFICATION] Expert mode selected",
				"max_tokens", maxTokens,
				"note", "web_research and CoT steering coming soon",
			)
		default:
			logging.Logger.Sugar().Warnw("[QUERY_CLASSIFICATION] Unknown mode, using auto",
				"requested_mode", clientMode,
				"fallback_tokens", maxTokens,
			)
		}
	}

	logging.Logger.Sugar().Infow("[QUERY_CLASSIFICATION] Query classified",
		"session_id", sessionID,
		"elapsed_ms", time.Since(phase1Start).Milliseconds(),
		"query", rawQuery,
		"query_type", queryType.String(),
		"temperature", samplingParams.Temperature,
		"base_max_tokens", baseMaxTokens,
		"adjusted_max_tokens", maxTokens,
		"client_max_tokens", clientMaxTokens,
		"client_mode", clientMode,
		"min_p", samplingParams.MinP,
	)

	// ========================================================================
	// ⚡ ENERGY-AWARE BACKEND SELECTION (Phase 2 Implementation)
	// ========================================================================
	// Research basis: EcoServe (2025), Sprout (2024), DynamoLLM (2025)
	// Select backend based on available power budget and query complexity
	// Expected impact: 40-73% energy reduction, 30-47% carbon reduction
	//
	// This overrides maxTokens based on power availability and selects
	// the most energy-efficient backend (ollama-micro/small vs llm-d GPU)
	if energySignals != nil {
		energySelectionStart := time.Now()
		energySelection, err := s.SelectBackendEnergyAware(
			ctx,
			energySignals,
			rawQuery,
			maxTokens,
		)

		if err != nil {
			logging.Logger.Sugar().Warnw("⚡ [ENERGY] Backend selection failed, continuing with defaults",
				"session_id", sessionID,
				"error", err,
			)
		} else {
			// Apply energy-aware max_tokens adjustment (Sprout 2024 research)
			if energySelection.AdjustedMaxTokens != maxTokens {
				logging.Logger.Sugar().Infow("⚡ [ENERGY] Max tokens adjusted by power budget",
					"session_id", sessionID,
					"original_tokens", maxTokens,
					"adjusted_tokens", energySelection.AdjustedMaxTokens,
					"power_budget_w", energySelection.AvailablePowerW,
					"reason", "Sprout_2024_generation_directives",
				)
				maxTokens = energySelection.AdjustedMaxTokens
			}

			// Log energy-aware selection
			logging.Logger.Sugar().Infow("⚡ [ENERGY] Energy-aware backend selected",
				"session_id", sessionID,
				"backend", energySelection.BackendName,
				"available_power_w", energySelection.AvailablePowerW,
				"estimated_power_ws", energySelection.EstimatedPowerWs,
				"estimated_latency_ms", energySelection.EstimatedLatencyMs,
				"complexity_score", energySelection.ComplexityScore,
				"selection_reason", energySelection.SelectionReason,
				"elapsed_ms", time.Since(energySelectionStart).Milliseconds(),
			)

			// Store energy selection in context for downstream use
			ctx = context.WithValue(ctx, "energy_selection", energySelection)
		}
	}

	// ENHANCED LOGGING: Track prompt from start
	logging.Logger.Sugar().Infow("[PROMPT_START] Query received",
		"session_id", sessionID,
		"query_length", len(rawQuery),
		"query_preview", truncateString(rawQuery, 100),
	)

	preparedQuery, plan := s.preprocessPrompt(ctx, rawQuery, systemPromptSuffix)

	planType := "unknown"
	if plan != nil {
		planType = fmt.Sprintf("%+v", plan)
	}
	logging.Logger.Sugar().Infow("[PROMPT_PREPROCESSED] Query prepared",
		"session_id", sessionID,
		"original_length", len(rawQuery),
		"prepared_length", len(preparedQuery),
		"has_plan", plan != nil,
		"plan_summary", planType,
	)

	// ========================================================================
	// OPTIMIZATION: Adaptive Retrieval (Self-RAG Pattern)
	// ========================================================================
	// Research Basis: Self-RAG (arXiv:2310.11511) - "adaptively retrieves passages on-demand"
	// Skip retrieval entirely for context-free queries (math, code syntax)
	// Expected Impact: 75s → <10s for 30-40% of queries
	//
	// Context-Free Query Types:
	//   - QueryTypeMath: Mathematical calculations (e.g., "5+5", "sqrt(144)")
	//   - QueryTypeCode: Programming syntax (e.g., "Python for loop", "SQL SELECT")
	//
	// These queries are answerable from LLM's parametric knowledge alone.
	// Retrieval adds unnecessary latency (19s web search + 56-88s worker processing huge prompts).
	//
	if queryType == QueryTypeMath || queryType == QueryTypeCode {
		logging.Logger.Sugar().Infow("🚀 [RETRIEVAL_BYPASS] Context-free query detected, skipping retrieval",
			"session_id", sessionID,
			"query_type", queryType.String(),
			"query_preview", truncateString(rawQuery, 50),
			"rationale", "query_answerable_from_parametric_knowledge",
			"research_basis", "Self-RAG_arXiv_2310_11511",
		)

		// Build minimal prompt without retrieval context
		// No need for web search, evidence gating, or document context
		// CRITICAL: Ultra-minimal prompts for best LLM instruction-following
		var directPrompt string
		if queryType == QueryTypeMath {
			// Math queries: Few-shot examples + ultra-minimal format
			// Research: Few-shot prompting improves accuracy 40-60% (GPT-3 paper, Brown et al. 2020)
			directPrompt = fmt.Sprintf(`Answer with only the number:

Q: 5 + 3
A: 8

Q: 12 * 4
A: 48

Q: 20 - 7
A: 13

Q: %s
A: `, preparedQuery)
		} else if queryType == QueryTypeCode {
			// Code queries: Direct request
			directPrompt = fmt.Sprintf(`Provide the code for: %s

Code:`, preparedQuery)
		} else {
			// Fallback for other context-free types
			systemPrompt := fmt.Sprintf("You are a helpful AI assistant specializing in %s queries. %s",
				queryType.String(),
				systemPromptSuffix,
			)
			directPrompt = fmt.Sprintf("%s\n\nQuery: %s\n\nAnswer:", systemPrompt, preparedQuery)
		}

		logging.Logger.Sugar().Infow("📝 [DIRECT_PROMPT] Built minimal prompt for context-free query",
			"session_id", sessionID,
			"prompt_length", len(directPrompt),
			"query_type", queryType.String(),
		)

		// Execute worker cascade with minimal prompt (no retrieval needed)
		jobID := generateID()
		cascadeStart := time.Now()

		// Use ComplexitySimple for context-free queries (no docs to analyze)
		complexity := ComplexitySimple

		// Extract clientID from metadata (same pattern as main flow)
		clientID := ""
		if md, ok := metadata.FromIncomingContext(ctx); ok {
			if vals := md.Get("x-client-id"); len(vals) > 0 {
				clientID = strings.TrimSpace(vals[0])
			}
		}

		logging.Logger.Sugar().Infow("🚀 [PROMPT_CASCADE_START] Starting worker cascade (direct generation)",
			"session_id", sessionID,
			"job_id", jobID,
			"query_type", queryType.String(),
			"complexity", complexity.String(),
			"prompt_length", len(directPrompt),
		)

		cascadeRes, err := s.executeWorkerCascade(
			ctx,
			sessionID,
			jobID,
			preparedQuery,
			directPrompt,
			complexity,
			"",
			clientID,
			nil,
			nil,
			cascadeHints,
			queryType.String(),
			systemPromptSuffix,
			maxTokens,
			samplingParams,
		)

		cascadeDuration := time.Since(cascadeStart)
		logging.Logger.Sugar().Infow("⏱️ [PROMPT_CASCADE_COMPLETE] Cascade finished (direct generation)",
			"session_id", sessionID,
			"elapsed_ms", cascadeDuration.Milliseconds(),
			"worker_tier", cascadeRes.WorkerTier,
		)

		if err != nil {
			logging.Logger.Sugar().Errorw("❌ [DIRECT_GENERATION_FAILED] Worker cascade failed",
				"session_id", sessionID,
				"error", err,
				"elapsed_ms", cascadeDuration.Milliseconds(),
			)
			return nil, status.Errorf(codes.Internal, "%s: %v", ErrDirectGenerationFailed, err)
		}

		// Extract final answer
		finalAnswer := strings.TrimSpace(cascadeRes.AnswerText)
		if finalAnswer == "" {
			finalAnswer = "I'm sorry, I was unable to answer this query."
			logging.Logger.Sugar().Warnw("⚠️ [EMPTY_ANSWER] Direct generation returned empty answer",
				"session_id", sessionID,
				"query_type", queryType.String(),
			)
		}

		totalDuration := time.Since(startTime)
		logging.Logger.Sugar().Infow("✅ [PROMPT_COMPLETE] Direct generation complete (retrieval bypassed)",
			"session_id", sessionID,
			"total_duration_ms", totalDuration.Milliseconds(),
			"query_type", queryType.String(),
			"answer_length", len(finalAnswer),
			"optimization", "Self-RAG_adaptive_retrieval",
			"retrieval_skipped", true,
			"total_tokens", cascadeRes.TotalTokens,
			"tokens_per_second", cascadeRes.TokensPerSecond,
			"generation_ms", int64(cascadeRes.GenerationMS),
		)

		return &pb.QueryResponse{
			AnswerText:       finalAnswer,
			RetrievedDocs:    nil, // No docs retrieved
			SessionId:        sessionID,
			TotalTokens:      int32(cascadeRes.TotalTokens),
			TokensPerSecond:  cascadeRes.TokensPerSecond,
			GenerationTimeMs: int64(cascadeRes.GenerationMS),
		}, nil
	}

	// ========================================================================
	// Phase 2: Document Retrieval & Embedding
	// ========================================================================
	phase2Start := time.Now()

	// Compute embedding for the query to enable latent-aware evidence gating
	var queryEmbeds32 []float32
	if emb, errSel := embedding.SelectEmbedder(); errSel == nil && emb != nil && emb.Embed != nil {
		logging.Logger.Sugar().Infow("✅ [QUERY_EMBEDDING] Embedder selected successfully",
			"session_id", sessionID,
			"embedder_endpoint", emb.Endpoint,
			"embedder_source", emb.Source,
		)
		embStart := time.Now()
		distributedConfigured := config.LLMDEnabled() && s.embeddingRouter != nil
		var (
			embedErr        error
			usedDistributed bool
		)
		if distributedConfigured {
			queryEmbeds32, usedDistributed, embedErr = s.embedDistributed(ctx, preparedQuery, emb)
		} else {
			queryEmbeds32, embedErr = s.embedLocal(emb, preparedQuery)
			usedDistributed = false
		}
		if embedErr == nil && len(queryEmbeds32) > 0 {
			logging.Logger.Sugar().Infow("✅ [QUERY_EMBEDDING] Query embedding computed successfully",
				"session_id", sessionID,
				"embedding_dims", len(queryEmbeds32),
				"distributed", distributedConfigured && usedDistributed,
				"query_preview", truncateString(preparedQuery, 50),
				"elapsed_ms", time.Since(embStart).Milliseconds(),
			)
		} else {
			logging.Logger.Sugar().Errorw("❌ [QUERY_EMBEDDING] Failed to compute query embedding",
				"session_id", sessionID,
				"embed_error", embedErr,
				"embed_error_type", fmt.Sprintf("%T", embedErr),
				"embedder_endpoint", emb.Endpoint,
				"embedder_source", emb.Source,
				"distributed", distributedConfigured,
				"query_preview", truncateString(preparedQuery, 50),
			)
			logging.Logger.Sugar().Warn("💡 This will disable evidence gating and latent steering")
		}
	} else {
		logging.Logger.Sugar().Errorw("❌ [QUERY_EMBEDDING] Failed to select embedder",
			"session_id", sessionID,
			"select_error", errSel,
			"select_error_type", fmt.Sprintf("%T", errSel),
		)
		if errSel != nil {
			logging.Logger.Sugar().Warnf("💡 Embedder selection failed: %v", errSel)
			logging.Logger.Sugar().Warn("💡 Check EMBED_GRPC_ADDR, EMBED_ENDPOINT, or WARP_EMBED_ENDPOINT configuration")
		}
	}

	retrievalStart := time.Now()
	docs, _, _, err := s.retrieveDocumentsWithLatent(ctx, preparedQuery, config.CTXTopK(), true, queryEmbeds32)
	retrievalDuration := time.Since(retrievalStart)

	// ========================================================================
	// 📊 DEEP INSIGHTS: Context Retrieval Analysis
	// ========================================================================
	if err != nil {
		logging.Logger.Sugar().Warnw("❌ [CONTEXT_RETRIEVAL_FAILED] Document retrieval failed",
			"session_id", sessionID,
			"query_preview", truncateString(preparedQuery, 100),
			"top_k_requested", config.CTXTopK(),
			"error", err,
			"error_type", fmt.Sprintf("%T", err),
			"elapsed_ms", retrievalDuration.Milliseconds(),
			"phase2_total_ms", time.Since(phase2Start).Milliseconds(),
		)
	} else {
		// Calculate retrieval statistics
		totalChars := 0
		totalTokensEst := 0
		sources := make(map[string]int)

		for _, doc := range docs {
			content := doc.GetContent()
			totalChars += len(content)
			// Rough token estimate: ~4 chars per token
			totalTokensEst += len(content) / 4

			// Track source distribution
			source := doc.GetDocId()
			if source == "" {
				source = "unknown"
			}
			sources[source]++
		}

		avgDocLength := 0
		if len(docs) > 0 {
			avgDocLength = totalChars / len(docs)
		}

		retrievalEfficiency := 0.0
		if config.CTXTopK() > 0 {
			retrievalEfficiency = (float64(len(docs)) / float64(config.CTXTopK())) * 100
		}

		tokensPerMs := 0.0
		if retrievalDuration.Milliseconds() > 0 {
			tokensPerMs = float64(totalTokensEst) / float64(retrievalDuration.Milliseconds())
		}

		logging.Logger.Sugar().Infow("✅ [CONTEXT_RETRIEVAL_SUCCESS] Documents retrieved with deep analysis",
			"session_id", sessionID,
			"doc_count", len(docs),
			"total_chars", totalChars,
			"total_tokens_est", totalTokensEst,
			"avg_doc_length_chars", avgDocLength,
			"source_distribution", sources,
			"top_k_requested", config.CTXTopK(),
			"retrieval_efficiency_pct", retrievalEfficiency,
			"elapsed_ms", retrievalDuration.Milliseconds(),
			"tokens_per_ms", tokensPerMs,
			"phase2_total_ms", time.Since(phase2Start).Milliseconds(),
		)

		// Log preview of top documents
		for i, doc := range docs {
			if i >= 3 { // Only log top 3
				break
			}
			logging.Logger.Sugar().Debugw("📄 [RETRIEVED_DOC] Top document preview",
				"session_id", sessionID,
				"rank", i+1,
				"doc_id", doc.GetDocId(),
				"content_length", len(doc.GetContent()),
				"content_preview", truncateString(doc.GetContent(), 150),
				"has_metadata", doc.GetMetadata() != "",
			)
		}
	}

	rerankFlag := strings.TrimSpace(viper.GetString("RERANK_ENABLE"))
	if rerankFlag == "1" && len(docs) > 1 {
		rerankStart := time.Now()
		provider := strings.TrimSpace(viper.GetString("RERANK_PROVIDER"))
		logging.Logger.Sugar().Infow("[PROMPT_RERANKING] Reranking documents",
			"session_id", sessionID,
			"provider", provider,
			"doc_count", len(docs),
		)
		docs = s.rerankDocs(ctx, provider, preparedQuery, docs)
		logging.Logger.Sugar().Infow("[PROMPT_RERANKED] Reranking complete",
			"session_id", sessionID,
			"final_doc_count", len(docs),
			"elapsed_ms", time.Since(rerankStart).Milliseconds(),
		)
	}

	complexity := evaluateQueryComplexity(preparedQuery, len(docs))
	useLatent, latentReason := s.shouldUseLatentReasoning(preparedQuery, len(docs), queryType)

	logging.Logger.Sugar().Infow("[PROMPT_COMPLEXITY] Complexity evaluated",
		"session_id", sessionID,
		"complexity", complexity.String(),
		"use_latent", useLatent,
		"latent_reason", latentReason,
	)

	var (
		latentReply     *latentpb.LatentReply
		latentAdvice    *workerutil.LatentAdvice
		guidance        string
		steeringMetrics metrics.LatentSteeringBatch
	)

	clientID := ""
	if md, ok := metadata.FromIncomingContext(ctx); ok {
		if vals := md.Get("x-client-id"); len(vals) > 0 {
			clientID = strings.TrimSpace(vals[0])
		}
	}

	if useLatent && s.LatentReasoner != nil {
		logging.Logger.Sugar().Infow("[PROMPT_LATENT_START] Starting latent reasoning",
			"session_id", sessionID,
			"query_preview", truncateString(preparedQuery, 100),
		)

		latentMode := s.selectLatentReasoningMode(queryType)
		steeringMetrics = metrics.PrepareLatentSteeringBatch("latent",
			"latent-steering-confidence",
			"latent-steering-efficiency",
		)

		// Publish status event for latent COT start
		s.publishStatus(ctx, sessionID, "LATENT_COT_START", map[string]any{
			"query_preview": truncateString(preparedQuery, 100),
			"mode":          latentMode,
		})

		latentReply, err = s.executeLatentReasoning(ctx, preparedQuery, sessionID, latentMode, nil, queryType, systemPromptSuffix, samplingParams)
		if err != nil {
			logging.Logger.Sugar().Warnw("[PROMPT_LATENT_FAILED] Latent reasoning failed",
				"session_id", sessionID,
				"query", preparedQuery,
				"error", err,
			)

			// Publish failure status
			s.publishStatus(ctx, sessionID, "LATENT_COT_FAILED", map[string]any{
				"error": err.Error(),
			})

			useLatent = false
		} else if latentReply != nil {
			logging.Logger.Sugar().Infow("[PROMPT_LATENT_SUCCESS] Latent reasoning complete",
				"session_id", sessionID,
				"has_answer", len(strings.TrimSpace(latentReply.GetFinalAnswer())) > 0,
				"confidence", latentReply.GetConfidence(),
			)

			// Publish completion status
			s.publishStatus(ctx, sessionID, "LATENT_COT_COMPLETE", map[string]any{
				"confidence":    latentReply.GetConfidence(),
				"has_answer":    len(strings.TrimSpace(latentReply.GetFinalAnswer())) > 0,
				"answer_length": len(latentReply.GetFinalAnswer()),
			})
			if summary := strings.TrimSpace(latentReply.GetFinalAnswer()); summary != "" {
				guidance = "Latent reasoning summary:\n" + summary + "\nUse this scaffold to organise the final answer clearly."
			}
			if s.localReasoner != nil {
				if advice, err := s.localReasoner.Advise(preparedQuery, len(docs), queryType); err == nil {
					logging.Logger.Sugar().Infow("[PROMPT_STEERING] Steering advice generated",
						"session_id", sessionID,
						"layer_start", advice.LayerStart,
						"layer_end", advice.LayerEnd,
						"gain", advice.Gain,
						"vector_size", len(advice.Vec),
					)

					// Publish steering vector loaded event
					s.publishStatus(ctx, sessionID, "LATENT_VECTOR_LOADED", map[string]any{
						"layer_start": advice.LayerStart,
						"layer_end":   advice.LayerEnd,
						"gain":        advice.Gain,
						"vector_size": len(advice.Vec),
						"reason":      advice.Reason,
						"confidence":  advice.Confidence,
					})

					vec := make([]float32, len(advice.Vec))
					copy(vec, advice.Vec)
					if trace := latentReply.GetTrace(); len(trace) == len(vec) {
						copy(vec, trace)
					}
					latentAdvice = &workerutil.LatentAdvice{
						LayerStart: advice.LayerStart,
						LayerEnd:   advice.LayerEnd,
						Gain:       advice.Gain,
						Vector:     vec,
					}
					if features := s.localReasoner.LastFeatures(); len(features) > 0 {
						s.localReasoner.TrackFeatureStability(sessionID, features)
					}
					steeringMetrics.IncApplied()
					steeringMetrics.ObserveGain(float64(advice.Gain))
					if advice.Confidence > 0 {
						steeringMetrics.ObserveConfidence("latent-steering-confidence", float64(advice.Confidence))
					}
				}
			}
			cascadeHints = buildCascadeHints(latentReply, complexity)
		}
	}

	latentAnswer := ""
	latentConfidence := 0.0
	if latentReply != nil {
		latentAnswer = strings.TrimSpace(latentReply.GetFinalAnswer())
		latentConfidence = float64(latentReply.GetConfidence())
	}

	allowLatentAnswer := true
	if latentAdvice != nil && s.localReasoner != nil && len(latentAdvice.Vector) > 0 {
		if efficiency, effMetrics := s.localReasoner.ComputeSteeringEfficiency(latentAdvice.Vector); !math.IsNaN(efficiency) {
			steeringMetrics.ObserveConfidence("latent-steering-efficiency", efficiency)
			logging.Logger.Sugar().Infow("[PROMPT_STEERING_EFFICIENCY]",
				"session_id", sessionID,
				"efficiency", efficiency,
				"metrics", effMetrics,
			)
			switch {
			case efficiency < 0.25:
				allowLatentAnswer = false
				logging.Logger.Sugar().Warnw("[PROMPT_STEERING_EFFICIENCY_LOW] Falling back to cascade",
					"session_id", sessionID,
					"efficiency", efficiency,
					"threshold", 0.25,
				)
			case efficiency < 0.4:
				originalGain := latentAdvice.Gain
				latentAdvice.Gain *= 0.5
				logging.Logger.Sugar().Infow("[PROMPT_STEERING_EFFICIENCY_TRIM] Reduced steering gain",
					"session_id", sessionID,
					"efficiency", efficiency,
					"original_gain", originalGain,
					"reduced_gain", latentAdvice.Gain,
				)
			}
		}
	}

	acceptLatent := useLatent && allowLatentAnswer && latentAnswer != "" && shouldAcceptLatentResult(latentConfidence)

	finalAnswer := ""
	finalConfidence := 0.0
	finalTier := ""
	escalated := false
	escalationReason := ""
	totalTokens := 0
	tokensPerSecond := 0.0
	generationMS := 0.0

	if acceptLatent {
		finalAnswer = latentAnswer
		finalConfidence = latentConfidence
		finalTier = "latent"
		logging.Logger.Sugar().Infow("[PROMPT_LATENT_ACCEPTED] Latent answer accepted",
			"session_id", sessionID,
			"confidence", finalConfidence,
			"threshold", latentAcceptanceThreshold(),
			"answer_length", len(latentAnswer),
		)
	} else {
		// ========================================================================
		// Phase 3: Prompt Assembly
		// ========================================================================
		phase3Start := time.Now()

		logging.Logger.Sugar().Infow("[PROMPT_CASCADE_START] Starting worker cascade",
			"session_id", sessionID,
			"complexity", complexity.String(),
			"doc_count", len(docs),
			"has_latent_advice", latentAdvice != nil,
		)

		prompt := s.renderPromptFromDocs(preparedQuery, docs, PromptOptions{
			Plan:     plan,
			Guidance: guidance,
		})

		logging.Logger.Sugar().Infow("📝 [PROMPT_ASSEMBLED] Prompt constructed from documents",
			"session_id", sessionID,
			"prompt_length", len(prompt),
			"doc_count", len(docs),
			"elapsed_ms", time.Since(phase3Start).Milliseconds(),
		)

		// =================================================================
		// =================================================================
		// ========================================================================
		phase4Start := time.Now()

		jobID := generateID()
		cascadeRes, err := s.executeWorkerCascade(
			ctx,
			sessionID,
			jobID,
			preparedQuery,
			prompt,
			complexity,
			"",
			clientID,
			nil,
			latentAdvice,
			cascadeHints,
			queryType.String(),
			systemPromptSuffix,
			maxTokens,
			samplingParams,
		)

		cascadeDuration := time.Since(phase4Start)

		if err != nil {
			logging.Logger.Sugar().Errorw("[PROMPT_CASCADE_FAILED] Cascade execution failed",
				"session_id", sessionID,
				"job_id", jobID,
				"error", err,
				"elapsed_ms", cascadeDuration.Milliseconds(),
			)
			return nil, status.Errorf(codes.Internal, "%s: %v", ErrCascadeFailed, err)
		}
		logging.Logger.Sugar().Infow("[PROMPT_CASCADE_COMPLETE] Cascade execution complete",
			"session_id", sessionID,
			"job_id", jobID,
			"worker_tier", cascadeRes.WorkerTier,
			"confidence", cascadeRes.Confidence,
			"escalated", cascadeRes.Escalated,
			"elapsed_ms", cascadeDuration.Milliseconds(),
		)
		finalAnswer = strings.TrimSpace(cascadeRes.AnswerText)
		if finalAnswer == "" {
			finalAnswer = "I'm sorry, I was unable to derive an answer from the available context."
		}
		finalConfidence = cascadeRes.Confidence
		finalTier = cascadeRes.WorkerTier
		escalated = cascadeRes.Escalated
		escalationReason = cascadeRes.EscalationReason
		totalTokens = cascadeRes.TotalTokens
		tokensPerSecond = cascadeRes.TokensPerSecond
		generationMS = cascadeRes.GenerationMS
		if useLatent && latentAnswer != "" {
			logging.Logger.Sugar().Infow("latent answer superseded by cascade",
				"session_id", sessionID,
				"latent_confidence", latentConfidence,
				"cascade_confidence", finalConfidence,
			)
		}
	}

	logging.Logger.Sugar().Infow("[PROMPT_COMPLETE] Query answered",
		"session_id", sessionID,
		"complexity", complexity.String(),
		"use_latent", useLatent,
		"latent_reason", latentReason,
		"final_tier", finalTier,
		"final_confidence", finalConfidence,
		"answer_length", len(finalAnswer),
	)

	s.selfVerify(sessionID, finalAnswer, "", complexity.String())

	if useLatent {
		tierLabel := finalTier
		if acceptLatent {
			tierLabel = "latent"
		}
		s.appendLatentAnswer(ctx, sessionID, finalAnswer, finalConfidence, tierLabel, escalationReason, escalated)
	}

	totalDuration := time.Since(startTime)
	logging.Logger.Sugar().Infow("✅ [ASK_COMPLETE] Query processing complete",
		"session_id", sessionID,
		"total_elapsed_ms", totalDuration.Milliseconds(),
		"answer_length", len(finalAnswer),
		"retrieved_docs", len(docs),
		"final_tier", finalTier,
		"escalated", escalated,
	)

	return &pb.QueryResponse{
		AnswerText:       finalAnswer,
		RetrievedDocs:    docs,
		SessionId:        sessionID,
		TotalTokens:      int32(totalTokens),
		TokensPerSecond:  tokensPerSecond,
		GenerationTimeMs: int64(generationMS),
	}, nil
}

func (s *Server) Generate(ctx context.Context, req *pb.GenerateRequest) (*pb.GenerateResponse, error) {
	if s.RDB == nil {
		return nil, status.Error(codes.Internal, ErrRedisNotInitialized.Error())
	}

	jobID := generateID()
	j := job{
		JobID:       jobID,
		Prompt:      req.GetPrompt(),
		Timeout:     int(s.JobTimeout.Seconds()),
		MaxTokens:   int(req.GetMaxTokens()),
		Temperature: req.GetTemperature(),
		Role:        req.GetRole(),
	}
	if j.MaxTokens == 0 {
		j.MaxTokens = config.DefaultMaxTokens()
	}

	node := s.SelectWorker(req.GetRole(), "")
	_, err := s.enqueueJob(ctx, j, node)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "%s: %v", errMsgEnqueueJob, err)
	}

	result, err := s.awaitJobResult(ctx, jobID)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "%s: %v", errMsgAwaitJob, err)
	}

	var jobRes jobResult
	if err := json.Unmarshal([]byte(result), &jobRes); err != nil {
		return nil, status.Errorf(codes.Internal, "%s: %v", errMsgUnmarshalJob, err)
	}

	return &pb.GenerateResponse{
		OutputText: jobRes.Output,
	}, nil
}

func (s *Server) GenerateStream(req *pb.GenerateRequest, stream pb.LLMService_GenerateStreamServer) error {
	if config.LLMDEnabled() && s.hasLLMDClients() {
		ctx := stream.Context()
		initialTier := s.determineLLMDTier(req)

		tiers := []TierType{initialTier}
		for last := initialTier; ; {
			next := last.NextUp()
			if next == last {
				break
			}
			tiers = append(tiers, next)
			last = next
		}

		for idx, currentTier := range tiers {
			err := s.GenerateStreamLLMD(ctx, currentTier, req, stream)
			if err == nil {
				return nil
			}

			if !shouldFallback(err) {
				return err
			}

			if idx < len(tiers)-1 {
				logging.Logger.Sugar().Warnw("llm-d tier fallback triggered",
					"failed_tier", currentTier.String(),
					"next_tier", tiers[idx+1].String(),
					"error", err,
				)
				continue
			}

			logging.Logger.Sugar().Warnw("llm-d tiers exhausted, falling back to worker queue",
				"failed_tier", currentTier.String(),
				"error", err,
			)
			return s.generateStreamViaWorkers(req, stream)
		}
	}

	return s.generateStreamViaWorkers(req, stream)
}

// determineLLMDTier selects the initial llm-d tier for streaming requests.
func (s *Server) determineLLMDTier(req *pb.GenerateRequest) TierType {
	role := strings.ToLower(strings.TrimSpace(req.GetRole()))
	if role != "" {
		return TierFromString(role)
	}

	decision := classifyQueryTier(req.GetPrompt(), false)
	return decision.Tier
}

// selectLatentReasoningMode determines the latent reasoning mode to request based on configuration and query type.
func (s *Server) selectLatentReasoningMode(qt QueryType) string {
	mode := config.LatentReasoningMode()
	switch mode {
	case "", "auto":
		return "auto"
	case "steer", "ccot", "coconut":
		return mode
	case "latent":
		return "coconut"
	case "classic":
		return "ccot"
	case "hybrid":
		switch qt {
		case QueryTypeMath, QueryTypeCode:
			return "steer"
		case QueryTypeReasoning:
			return "ccot"
		default:
			return "coconut"
		}
	default:
		logging.Logger.Sugar().Warnw("unknown latent reasoning mode, falling back to auto",
			"mode", mode,
		)
		return "auto"
	}
}

// embedLocal computes embeddings via the locally configured embedder.
func (s *Server) embedLocal(emb *embedding.EnvEmbedder, text string) ([]float32, error) {
	if emb == nil || emb.Embed == nil {
		return nil, errors.New("local embedder unavailable")
	}

	vec64, err := emb.Embed(text)
	if err != nil {
		return nil, err
	}

	vec32 := make([]float32, len(vec64))
	for i, v := range vec64 {
		vec32[i] = float32(v)
	}
	return vec32, nil
}

// embedDistributed routes embedding requests through the distributed router and falls back to the local embedder if needed.
// The boolean return value indicates whether the distributed worker produced the embedding (true) or the local fallback was used (false).
func (s *Server) embedDistributed(ctx context.Context, text string, fallback *embedding.EnvEmbedder) ([]float32, bool, error) {
	if s.embeddingRouter == nil {
		return nil, false, ErrNoEmbeddingWorkers
	}

	vec, _, err := s.embeddingRouter.Embed(ctx, text)
	if err != nil {
		logging.Logger.Sugar().Warnw("❌ [DISTRIBUTED_EMBEDDING] Worker failed, falling back to local",
			"error", err,
		)
		if fallback == nil || fallback.Embed == nil {
			return nil, false, err
		}
		vecLocal, fallbackErr := s.embedLocal(fallback, text)
		return vecLocal, false, fallbackErr
	}

	return vec, true, nil
}

func (s *Server) generateStreamViaWorkers(req *pb.GenerateRequest, stream pb.LLMService_GenerateStreamServer) error {
	if s.RDB == nil {
		return status.Error(codes.Internal, ErrRedisNotInitialized.Error())
	}

	ctx, cancel := context.WithCancel(stream.Context())
	defer cancel()

	jobID := generateID()
	j := job{
		JobID:       jobID,
		Prompt:      req.GetPrompt(),
		Timeout:     int(s.JobTimeout.Seconds()),
		MaxTokens:   int(req.GetMaxTokens()),
		Temperature: req.GetTemperature(),
		Role:        req.GetRole(),
	}
	if j.MaxTokens == 0 {
		j.MaxTokens = config.DefaultMaxTokens()
	}

	node := s.SelectWorker(req.GetRole(), "")
	if _, err := s.enqueueJob(ctx, j, node); err != nil {
		return status.Errorf(codes.Internal, "%s: %v", errMsgEnqueueJob, err)
	}

	streamKey := fmt.Sprintf("stream:%s", jobID)
	logging.Logger.Sugar().Debugf("[GenerateStream] Subscribing to token stream: %s for job %s", streamKey, jobID)
	tokenSub := s.RDB.Subscribe(ctx, streamKey)

	tokenChan := make(chan string)
	tokenErr := make(chan error, 1)

	tokenReadingStarted := make(chan struct{})
	go func() {
		logging.Logger.Sugar().Debugf("[GenerateStream] Token-reading goroutine started for job %s", jobID)
		close(tokenReadingStarted)
		defer close(tokenChan)
		defer func() {
			if err := tokenSub.Close(); err != nil {
				tokenErr <- fmt.Errorf("failed to close token subscription: %w", err)
			}
		}()

		for {
			select {
			case <-ctx.Done():
				tokenErr <- ctx.Err()
				return
			case msg, ok := <-tokenSub.Channel():
				if !ok {
					logging.Logger.Sugar().Debugf("[GenerateStream] Token channel closed for job %s", jobID)
					tokenErr <- nil
					return
				}
				if msg.Payload == "" {
					continue
				}
				logging.Logger.Sugar().Debugf("[GenerateStream] Received token for job %s: %q", jobID, msg.Payload)
				select {
				case tokenChan <- msg.Payload:
				case <-ctx.Done():
					logging.Logger.Sugar().Debugf("[GenerateStream] Context cancelled while sending token for job %s", jobID)
					tokenErr <- ctx.Err()
					return
				}
			}
		}
	}()

	logging.Logger.Sugar().Debugf("[GenerateStream] Waiting for token-reading goroutine to start for job %s", jobID)
	<-tokenReadingStarted
	logging.Logger.Sugar().Debugf("[GenerateStream] Token-reading goroutine confirmed active for job %s", jobID)

	resultKey := fmt.Sprintf("result:%s", jobID)
	resultChan := make(chan string, 1)
	resultErr := make(chan error, 1)

	go func() {
		defer close(resultChan)
		for {
			res, err := s.RDB.BLPop(ctx, time.Second, resultKey).Result()
			if errors.Is(err, fluxredis.ErrNil) {
				if ctx.Err() != nil {
					resultErr <- ctx.Err()
					return
				}
				continue
			}
			if err != nil {
				resultErr <- err
				return
			}
			if len(res) < 2 {
				continue
			}
			resultChan <- res[1]
			return
		}
	}()

	tokenErrCh := tokenErr
	resultErrCh := resultErr
	logging.Logger.Sugar().Debugf("[GenerateStream] Entering dispatch loop for job %s", jobID)
	for {
		select {
		case <-ctx.Done():
			logging.Logger.Sugar().Debugf("[GenerateStream] Context cancelled in dispatch loop for job %s", jobID)
			return status.Errorf(codes.Canceled, "%s: %v", ErrRequestCancelled, ctx.Err())
		case token, ok := <-tokenChan:
			if !ok {
				logging.Logger.Sugar().Debugf("[GenerateStream] Token channel closed in dispatch for job %s", jobID)
				tokenChan = nil
				continue
			}
			logging.Logger.Sugar().Debugf("[GenerateStream] Sending token to client for job %s: %q", jobID, token)
			if err := stream.Send(&pb.GenerateResponse{OutputText: token}); err != nil {
				logging.Logger.Sugar().Warnf("[GenerateStream] Failed to send token for job %s: %v", jobID, err)
				return fmt.Errorf("%w for job '%s': %w", ErrStreamSendFailed, jobID, err)
			}
		case err := <-tokenErrCh:
			logging.Logger.Sugar().Debugf("[GenerateStream] Token error for job %s: %v", jobID, err)
			if err != nil && !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
				return status.Errorf(codes.Internal, "%s: %v", ErrTokenStream, err)
			}
			tokenErrCh = nil
		case payload, ok := <-resultChan:
			if !ok {
				logging.Logger.Sugar().Debugf("[GenerateStream] Result channel closed for job %s", jobID)
				resultChan = nil
				continue
			}
			logging.Logger.Sugar().Debugf("[GenerateStream] Received result for job %s, sending EOS", jobID)
			var jobRes jobResult
			if err := json.Unmarshal([]byte(payload), &jobRes); err != nil {
				logging.Logger.Sugar().Warnf("[GenerateStream] Failed to unmarshal result for job %s: %v", jobID, err)
				return status.Errorf(codes.Internal, "%s: %v", errMsgUnmarshalJob, err)
			}
			if err := stream.Send(&pb.GenerateResponse{
				OutputText: jobRes.Output,
				Eos:        true,
			}); err != nil {
				logging.Logger.Sugar().Warnf("[GenerateStream] Failed to send final result for job %s: %v", jobID, err)
				return fmt.Errorf("%w for job '%s': %w", ErrFinalResultSendFailed, jobID, err)
			}
			logging.Logger.Sugar().Debugf("[GenerateStream] Completed streaming for job %s", jobID)
			return nil
		case err := <-resultErrCh:
			logging.Logger.Sugar().Debugf("[GenerateStream] Result error for job %s: %v", jobID, err)
			if err != nil && !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
				return status.Errorf(codes.Internal, "%s: %v", ErrResultStream, err)
			}
			resultErrCh = nil
		}
	}
}

func (s *Server) Transcribe(ctx context.Context, req *pb.TranscribeRequest) (*pb.TranscribeResponse, error) {
	if s.RDB == nil {
		return nil, status.Error(codes.Internal, ErrRedisNotInitialized.Error())
	}
	jobID := generateID()
	jobData := map[string]any{
		"job_id":     jobID,
		"audio_path": req.AudioPath,
	}
	payload, err := json.Marshal(jobData)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "%s: %v", ErrMarshalJobFailed, err)
	}

	if err := s.RDB.XAdd(ctx, &redislib.XAddArgs{
		Stream: s.QueueVoice,
		Values: map[string]any{"data": payload},
	}).Err(); err != nil {
		return nil, status.Errorf(codes.Internal, "%s: %v", ErrEnqueueVoiceJobFailed, err)
	}

	result, err := s.awaitJobResult(ctx, jobID)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "%s: %v", ErrAwaitVoiceJobFailed, err)
	}

	var jobRes struct {
		Output string `json:"output"`
	}
	if err := json.Unmarshal([]byte(result), &jobRes); err != nil {
		return nil, status.Errorf(codes.Internal, "%s: %v", ErrUnmarshalVoiceJobFailed, err)
	}

	return &pb.TranscribeResponse{
		Transcript: jobRes.Output,
	}, nil
}

func (s *Server) Ping(ctx context.Context, req *pb.PingRequest) (*pb.PingReply, error) {
	return &pb.PingReply{Msg: "pong"}, nil
}

// SelectWorker intelligently chooses a worker node based on role, backend preference, and availability.
// It adapts to the new noderegistry API by listing all nodes and filtering them.
func (s *Server) SelectWorker(role, backend string) string {
	selectionStart := time.Now()

	if s.Registry == nil {
		logging.Logger.Sugar().Warnw("worker selection skipped: registry unavailable",
			"role", role,
			"backend", backend,
		)
		return ""
	}

	hw := s.hardwareInfo()

	profile := energy.NewProfile(energy.Balanced)
	if loaded, ok := s.Mode.Load().(energy.Profile); ok {
		profile = loaded
	}

	node, err := SelectWorker(s.Registry, s.RDB, hw, profile, role, backend)
	if err != nil || node == "" {
		if err != nil {
			logging.Logger.Sugar().Warnw("worker selection failed, falling back to simple selection",
				"role", role,
				"backend", backend,
				"error", err,
			)
		}
		node = s.fallbackSelectWorker(role, backend)
		if node == "" {
			return ""
		}
		logging.Logger.Sugar().Infow("✅ [WORKER_SELECT] Worker selected via fallback",
			"role", role,
			"backend", backend,
			"selected_node", node,
			"elapsed_ms", time.Since(selectionStart).Milliseconds(),
		)
		return node
	}

	logging.Logger.Sugar().Infow("✅ [WORKER_SELECT] Worker selected",
		"role", role,
		"backend", backend,
		"selected_node", node,
		"elapsed_ms", time.Since(selectionStart).Milliseconds(),
	)

	return node
}

func (s *Server) fallbackSelectWorker(role, backend string) string {
	if s.Registry == nil {
		return ""
	}

	nodes := s.Registry.List()
	if len(nodes) == 0 {
		logging.Logger.Sugar().Warnw("no workers available for selection (fallback)", "role", role, "backend", backend)
		return ""
	}

	requestedRole := strings.TrimSpace(role)
	requestedBackend := strings.TrimSpace(backend)
	role = strings.ToLower(requestedRole)
	backend = requestedBackend

	appendCandidate := func(dst []noderegistry.NodeEntry, n noderegistry.NodeEntry) []noderegistry.NodeEntry {
		return append(dst, n)
	}

	var candidates []noderegistry.NodeEntry
	if role != "" {
		for _, n := range nodes {
			if strings.ToLower(strings.TrimSpace(n.Tier)) == role {
				candidates = appendCandidate(candidates, n)
			}
		}
	}

	if len(candidates) == 0 {
		candidates = append(candidates, nodes...)
	}

	if backend != "" {
		backendLower := strings.ToLower(backend)
		filtered := make([]noderegistry.NodeEntry, 0, len(candidates))
		for _, n := range candidates {
			if strings.EqualFold(n.Name, backend) {
				filtered = appendCandidate(filtered, n)
				continue
			}
			matched := false
			for _, b := range n.Backends {
				if strings.ToLower(strings.TrimSpace(b)) == backendLower {
					matched = true
					break
				}
			}
			if matched {
				filtered = appendCandidate(filtered, n)
			}
		}
		if len(filtered) > 0 {
			candidates = filtered
		}
	}

	if len(candidates) == 0 {
		logging.Logger.Sugar().Warnw("worker selection fallback found no candidates",
			"role", requestedRole,
			"backend", requestedBackend,
		)
		return ""
	}

	return candidates[0].Name
}

func (s *Server) shouldUseLatentReasoning(query string, docCount int, queryType QueryType) (bool, string) {
	if s.LatentReasoner == nil {
		return false, "latent-reasoner-unavailable"
	}

	if !config.LatentReasoningPipelineEnabled() {
		return false, "latent-reasoning-disabled"
	}

	queryLower := strings.ToLower(strings.TrimSpace(query))

	mathDetector := queryanalysis.NewMathDetector()
	mathAnalysis := mathDetector.Analyze(query)

	reasoningIndicators := []string{
		"why", "how", "explain", "analyze", "compare", "contrast", "evaluate",
		"reason", "think", "consider", "approach", "strategy", "method",
		"conclude", "infer", "deduce", "logic", "argument", "evidence",
	}

	reasoningScore := 0
	for _, indicator := range reasoningIndicators {
		if strings.Contains(queryLower, indicator) {
			reasoningScore++
		}
	}

	latentThreshold := config.LatentReasoningThreshold()
	docCountThreshold := config.LatentReasoningMinDocs()

	shouldUse := false
	var reasons []string

	mathScore := mathAnalysis.OverallScore
	mathOps := mathAnalysis.OperationCount

	if mathScore >= 0.3 {
		shouldUse = true
		if mathScore >= 0.7 || mathOps >= 5 {
			reasons = append(reasons, "high-math-complexity")
		} else {
			reasons = append(reasons, "math-query-latent-capable")
		}
	} else if docCount >= docCountThreshold {
		if reasoningScore >= 1 {
			shouldUse = true
			reasons = append(reasons, "reasoning-preprocessing")
		} else if mathScore >= 0.2 && docCount >= 3 {
			shouldUse = true
			reasons = append(reasons, "hybrid-reasoning-with-context")
		}
	}

	localConfidence := -1.0
	localReason := ""
	if s.localReasoner != nil {
		if advice, err := s.localReasoner.Advise(query, docCount, queryType); err != nil {
			logging.Logger.Sugar().Warnw("local reasoner advice failed",
				"query_preview", truncateString(query, 80),
				"doc_count", docCount,
				"error", err,
			)
		} else {
			localConfidence = float64(advice.Confidence)
			localReason = advice.Reason
			if reason := strings.TrimSpace(advice.Reason); reason != "" {
				reasons = append(reasons, "local-advice:"+reason)
			}

			switch {
			case !shouldUse && advice.Confidence >= 0.6:
				shouldUse = true
				reasons = append(reasons, "local-confidence-boost")
			case shouldUse && advice.Confidence <= 0.2:
				shouldUse = false
				reasons = append(reasons, "local-confidence-suppress")
			}
		}
	}

	if explicitMode := strings.TrimSpace(viper.GetString("LATENT_REASONING_MODE")); explicitMode != "" {
		switch explicitMode {
		case "always":
			shouldUse = true
			reasons = append(reasons, "explicit-always-mode")
		case "never":
			shouldUse = false
			reasons = append(reasons, "explicit-never-mode")
		case "auto":
			// already computed
		}
	}

	reasoningMatched := make([]string, 0, reasoningScore)
	for _, indicator := range reasoningIndicators {
		if strings.Contains(queryLower, indicator) {
			reasoningMatched = append(reasoningMatched, indicator)
		}
	}

	reason := strings.Join(reasons, "|")
	if reason == "" {
		reason = "heuristic-none"
	}

	logging.Logger.Sugar().Infow("latent reasoning decision",
		"query", query,
		"doc_count", docCount,
		"math_score", mathScore,
		"math_operations", mathOps,
		"reasoning_score", reasoningScore,
		"should_use", shouldUse,
		"reason", reason,
		"math_symbols_matched", mathAnalysis.MatchedSymbols,
		"math_keywords_matched", mathAnalysis.MatchedKeywords,
		"reasoning_indicators_matched", reasoningMatched,
		"query_type", queryType.String(),
		"local_reasoner_confidence", localConfidence,
		"local_reasoner_reason", localReason,
		"threshold", latentThreshold,
	)

	return shouldUse, reason
}

func (s *Server) preprocessPrompt(ctx context.Context, query, role string) (string, *PromptPlan) {
	cleaned := strings.TrimSpace(query)
	sanitized := strings.TrimSpace(sanitizeText(cleaned))
	if sanitized == "" {
		sanitized = cleaned
	}

	if s == nil {
		return sanitized, nil
	}

	var plan *PromptPlan
	if s.planner != nil && s.planner.Enabled() {
		drafted, _ := s.planner.Draft(ctx, sanitized, role)
		plan = &drafted
	} else if s.Preprocessor != nil && s.Preprocessor.Enabled() {
		drafted := s.Preprocessor.Plan(sanitized, role)
		plan = &drafted
	}
	if plan != nil {
		planCopy := *plan
		if strings.TrimSpace(planCopy.CanonicalQuestion) == "" {
			planCopy.CanonicalQuestion = sanitized
		}
		if planCopy.SystemPrompt == "" {
			planCopy.SystemPrompt = configString("SYSTEM_PROMPT")
		}
		plan = &planCopy
	}
	return sanitized, plan
}

func (s *Server) retrieveDocumentsWithLatent(ctx context.Context, query string, topK int, allowWarp bool, queryEmbeds []float32) ([]*pb.Document, []*pb.Document, *pb.EnergyHint, error) {
	if s == nil || s.Retriever == nil {
		return nil, nil, nil, fmt.Errorf("%w: retriever unavailable", ErrConnectRetriever)
	}

	req := &pb.RetrievalRequest{QueryText: query, TopK: int32(topK)}
	rCtx, cancel := s.contextWithRetrievalTimeout(ctx)
	if cancel != nil {
		defer cancel()
	}

	resp, err := s.Retriever.Retrieve(rCtx, req)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("retriever query failed: %w", err)
	}

	docs := resp.GetResults()
	if docs == nil {
		docs = nil
	}

	if s.verifyState != nil {
		s.verifyState.observeRetrieval(resp.GetEnergy())
	}

	return docs, nil, resp.GetEnergy(), nil
}

func (s *Server) rerankDocs(ctx context.Context, provider, query string, docs []*pb.Document) []*pb.Document {
	if len(docs) <= 1 {
		return docs
	}
	provider = strings.ToLower(strings.TrimSpace(provider))
	switch provider {
	case "", "overlap":
		tokens := tokenize(strings.ToLower(query))
		tokenSet := make(map[string]struct{}, len(tokens))
		for _, tok := range tokens {
			tok = strings.TrimSpace(tok)
			if len(tok) < 3 {
				continue
			}
			tokenSet[tok] = struct{}{}
		}
		ranked := make([]*pb.Document, len(docs))
		copy(ranked, docs)
		sort.SliceStable(ranked, func(i, j int) bool {
			score := func(d *pb.Document) int {
				words := tokenize(strings.ToLower(d.GetContent()))
				hits := 0
				for _, w := range words {
					if _, ok := tokenSet[w]; ok {
						hits++
					}
				}
				if strings.TrimSpace(d.GetDocId()) != "" {
					hits++
				}
				return hits
			}
			return score(ranked[i]) > score(ranked[j])
		})
		return ranked
	default:
		return docs
	}
}

func shouldAcceptLatentResult(confidence float64) bool {
	if math.IsNaN(confidence) || confidence <= 0 {
		return false
	}
	threshold := latentAcceptanceThreshold()
	return confidence >= threshold
}

func latentAcceptanceThreshold() float64 {
	return config.LatentConfidenceAccept()
}

func (s *Server) selfVerify(sessionID, answer, query, variant string) {
	if s == nil || s.Retriever == nil {
		return
	}
	trimmed := strings.TrimSpace(answer)
	if trimmed == "" {
		return
	}

	topK := selfVerifyMinResults()
	if topK <= 0 {
		topK = 2
	}
	req := &pb.RetrievalRequest{QueryText: trimmed, TopK: int32(topK)}
	vCtx, cancel := s.contextWithRetrievalTimeout(context.Background())
	if cancel != nil {
		defer cancel()
	}

	resp, err := s.Retriever.Retrieve(vCtx, req)
	if err != nil {
		logging.Logger.Sugar().Debugw("self verification retrieval failed", "error", err)
		return
	}

	docs := resp.GetResults()
	metrics.SelfVerifyDocs.WithLabelValues(variant).Observe(float64(len(docs)))
	if s.verifyState != nil {
		s.verifyState.record(len(docs))
		s.verifyState.observeRetrieval(resp.GetEnergy())
	}
	if s.sessionMem != nil && len(docs) > 0 {
		go s.sessionMem.storeVerification(context.Background(), sessionID, trimmed, docs)
	}
}

func (s *Server) renderPromptFromDocs(query string, docs []*pb.Document, opts PromptOptions) string {
	snippets := s.prepareContextSnippets(query, docs)
	contextText := strings.Join(snippets, "\n")
	if contextText == "" {
		contextText = "No relevant documents were retrieved."
	}

	systemPrompt := strings.TrimSpace(configString("SYSTEM_PROMPT"))
	if systemPrompt == "" {
		systemPrompt = defaultSystemPrompt
	}
	if opts.Plan != nil {
		if custom := strings.TrimSpace(opts.Plan.SystemPrompt); custom != "" {
			systemPrompt = custom
		}
	}

	var planBlock string
	if opts.Plan != nil {
		if block := strings.TrimSpace(opts.Plan.FormatBlock()); block != "" {
			planBlock = block
		}
	}

	var builder strings.Builder
	builder.WriteString(systemPrompt)
	builder.WriteString("\n\n")
	if planBlock != "" {
		builder.WriteString(planBlock)
		builder.WriteString("\n\n")
	}
	if guidance := strings.TrimSpace(opts.Guidance); guidance != "" {
		builder.WriteString("[GUIDANCE]\n")
		builder.WriteString(guidance)
		builder.WriteString("\n\n")
	}
	builder.WriteString("[CONTEXT]\n")
	builder.WriteString(contextText)
	builder.WriteString("\n\n[QUESTION]\n")
	builder.WriteString(strings.TrimSpace(sanitizeText(query)))

	prompt := strings.TrimSpace(builder.String())
	return s.Decorators.Apply(prompt)
}

func getIntEnv(key string, fallback int) int {
	if value, exists := os.LookupEnv(key); exists {
		if i, err := strconv.Atoi(value); err == nil {
			return i
		}
	}
	return fallback
}

func sanitizeText(s string) string {
	s = strings.ReplaceAll(s, "{", "")
	s = strings.ReplaceAll(s, "}", "")
	s = strings.ReplaceAll(s, "<", "")
	s = strings.ReplaceAll(s, ">", "")
	return s
}

func focusModeSentenceLimit() int {
	return getIntEnv("FOCUS_MODE_SENTENCE_LIMIT", 4)
}

func getFocusModeTokenLimit(query string) int {
	base := getIntEnv("FOCUS_MODE_TOKENS", 256)
	if len(query) > 512 {
		base *= 2
	}
	return base
}

func selfVerifyMinResults() int {
	return getIntEnv("SELF_VERIFY_MIN_RESULTS", 2)
}

func computeWarpProbeScale(query string, contextCount int, complexity QueryComplexity) float64 {
	base := 1.0
	switch complexity {
	case ComplexitySimple:
		base = 0.9
		base -= math.Min(float64(contextCount), 6) * 0.01
	case ComplexityMedium:
		base = 1.0 + math.Log1p(float64(contextCount))*0.04
	case ComplexityComplex:
		base = 1.2 + math.Log1p(float64(contextCount+1))*0.07
	}
	if base < 0.5 {
		base = 0.5
	}
	if base > 1.6 {
		base = 1.6
	}
	return base
}

func (s *Server) assemblePrompt(ctx context.Context, query string, translated bool, opts PromptOptions) string {
	sanitized := strings.TrimSpace(sanitizeText(query))
	if sanitized == "" {
		sanitized = strings.TrimSpace(query)
	}

	topK := config.CTXTopK()
	if topK <= 0 {
		topK = 3
	}

	docs, _, _, err := s.retrieveDocumentsWithLatent(ctx, sanitized, topK, false, nil)
	if err != nil {
		logging.Logger.Sugar().Warnw("prompt assembly primary retrieval failed", "error", err)
	}

	if translated && len(docs) == 0 {
		translatedQuery, trErr := translate(query)
		if trErr == nil {
			trSanitized := strings.TrimSpace(sanitizeText(translatedQuery))
			if trSanitized == "" {
				trSanitized = strings.TrimSpace(translatedQuery)
			}
			altDocs, _, _, altErr := s.retrieveDocumentsWithLatent(ctx, trSanitized, topK, false, nil)
			if altErr == nil && len(altDocs) > 0 {
				docs = altDocs
			}
		} else {
			logging.Logger.Sugar().Debugw("prompt assembly translation failed", "error", trErr)
		}
	}

	contextPieces := s.prepareContextSnippets(sanitized, docs)
	template := strings.TrimSpace(configString("PROMPT_TEMPLATE"))
	if template != "" {
		rendered := applyPromptTemplate(template, sanitized, contextPieces, opts)
		if rendered != "" {
			return s.Decorators.Apply(rendered)
		}
	}

	return s.renderPromptFromDocs(sanitized, docs, opts)
}

func selectFocusSentences(query, text string) []string {
	sentences := splitSentences(text)
	if len(sentences) <= 1 {
		if len(sentences) == 0 {
			trimmed := strings.TrimSpace(text)
			if trimmed == "" {
				return nil
			}
			return []string{trimmed}
		}
		return sentences
	}

	queryTokens := tokenize(strings.ToLower(query))
	tokenSet := make(map[string]struct{}, len(queryTokens))
	for _, token := range queryTokens {
		token = strings.TrimSpace(token)
		if len(token) < 3 {
			continue
		}
		tokenSet[token] = struct{}{}
	}

	type scoredSentence struct {
		text  string
		score float64
		index int
	}
	scored := make([]scoredSentence, 0, len(sentences))
	for idx, sentence := range sentences {
		lower := strings.ToLower(sentence)
		words := tokenize(lower)
		if len(words) == 0 {
			continue
		}
		matches := 0
		for _, word := range words {
			if _, ok := tokenSet[word]; ok {
				matches++
			}
		}
		score := float64(matches)
		if strings.Contains(lower, "improv") || strings.Contains(lower, "plan") {
			score += 0.25
		}
		if score == 0 {
			continue
		}
		scored = append(scored, scoredSentence{text: sentence, score: score, index: idx})
	}
	if len(scored) == 0 {
		return sentences[:min(len(sentences), 1)]
	}
	sort.SliceStable(scored, func(i, j int) bool {
		if scored[i].score == scored[j].score {
			return scored[i].index < scored[j].index
		}
		return scored[i].score > scored[j].score
	})

	out := make([]string, len(scored))
	for i := range scored {
		out[i] = scored[i].text
	}
	return out
}

func buildCascadeHints(reply *latentpb.LatentReply, complexity QueryComplexity) *CascadeHints {
	if reply == nil {
		return nil
	}
	conf := reply.GetConfidence()
	hints := &CascadeHints{LatentConfidence: float64(conf)}

	switch {
	case conf >= 0.75:
		hints.ConfidenceDelta = -0.1
		hints.ConfidenceFloor = 0.6
	case conf <= 0.4:
		hints.ConfidenceDelta = 0.15
		hints.ConfidenceCeiling = 0.98
		if complexity == ComplexityComplex {
			hints.InitialTier = "big"
		} else {
			hints.InitialTier = "small"
		}
	default:
		hints.ConfidenceDelta = 0
	}
	return hints
}

func (s *Server) enqueueJob(ctx context.Context, j job, node string) (string, error) {
	if s.RDB == nil {
		return "", ErrRedisNotInitialized
	}

	if node == "" {
		return "", errors.New("no worker node selected")
	}

	queueName := s.resolveJobQueue(node, j.Role, j.PreferBackend)
	if queueName == "" {
		return "", fmt.Errorf("unable to resolve queue for node '%s'", node)
	}
	j.Queue = queueName

	payload, err := json.Marshal(j)
	if err != nil {
		return "", fmt.Errorf("failed to marshal job: %w", err)
	}

	return s.RDB.XAdd(ctx, &redislib.XAddArgs{
		Stream: queueName,
		Values: map[string]any{"data": payload},
	}).Result()
}

func (s *Server) awaitJobResult(ctx context.Context, jobID string) (string, error) {
	if s.RDB == nil {
		return "", ErrRedisNotInitialized
	}
	resultKey := fmt.Sprintf("result:%s", jobID)
	deadline := time.Time{}
	if s.JobTimeout > 0 {
		deadline = time.Now().Add(s.JobTimeout)
	}
	block := time.Second
	for {
		if ctx.Err() != nil {
			return "", fmt.Errorf("await job %s cancelled: %w", jobID, ctx.Err())
		}
		if !deadline.IsZero() && time.Now().After(deadline) {
			return "", fmt.Errorf("await job %s timeout after %s", jobID, s.JobTimeout)
		}
		res, err := s.RDB.BLPop(ctx, block, resultKey).Result()
		if errors.Is(err, fluxredis.ErrNil) {
			continue
		}
		if err != nil {
			return "", fmt.Errorf("failed to await job result: %w", err)
		}
		if len(res) < 2 {
			continue
		}
		return res[1], nil
	}
}

func (s *Server) resolveJobQueue(node, role, preferBackend string) string {
	if q := s.queueForBackend(preferBackend); q != "" {
		return q
	}
	if q := s.queueForTier(role); q != "" {
		return q
	}
	if nodeTier := s.nodeTier(node); nodeTier != "" {
		if q := s.queueForTier(nodeTier); q != "" {
			return q
		}
	}
	return s.QueueSmall
}

func (s *Server) queueForTier(t string) string {
	switch strings.ToLower(strings.TrimSpace(t)) {
	case "micro":
		return s.QueueMicro
	case "small":
		return s.QueueSmall
	case "big":
		return s.QueueBig
	case "voice":
		return s.QueueVoice
	default:
		return ""
	}
}

func (s *Server) queueForBackend(name string) string {
	name = strings.TrimSpace(name)
	if name == "" || s.backendSelector == nil {
		return ""
	}
	backend, err := s.backendSelector.GetBackendByName(name)
	if err != nil || backend == nil {
		return ""
	}
	return strings.TrimSpace(backend.JobQueue)
}

func (s *Server) appendLatentAnswer(ctx context.Context, sessionID, answer string, confidence float64, tier, reason string, escalated bool) {
	// This is a placeholder. A real implementation would store the latent answer.
	logging.Logger.Sugar().Infow("Appending latent answer (placeholder)",
		"session_id", sessionID,
		"answer_length", len(answer),
		"confidence", confidence,
		"tier", tier,
		"reason", reason,
		"escalated", escalated,
	)
}

func (s *Server) loadStoredWebDocs(ctx context.Context, query string, topK int) []*pb.Document {
	// This is a placeholder. A real implementation would load docs from web archive.
	return nil
}

func computeWarpCandidateMultiplier(query string, topK int, complexity QueryComplexity) float64 {
	base := 1.0
	switch complexity {
	case ComplexitySimple:
		base = 0.75 + math.Min(float64(topK), 8)*0.015
	case ComplexityMedium:
		base = 1.0 + math.Min(float64(topK), 10)*0.02
	case ComplexityComplex:
		base = 1.15 + math.Min(float64(topK), 15)*0.01
		lower := strings.ToLower(query)
		if strings.Contains(lower, "algorithm") || strings.Contains(lower, "step") {
			base += 0.05
		}
	}
	if base < 0.6 {
		base = 0.6
	}
	if base > 1.6 {
		base = 1.6
	}
	return base
}

func (s *Server) prepareContextSnippets(query string, docs []*pb.Document) []string {
	if len(docs) == 0 {
		return nil
	}
	sentencesTotal := getIntEnv("FOCUS_MODE_SENTENCES", 0)
	perDocLimit := getIntEnv("FOCUS_MODE_MAX_SENTENCES", focusModeSentenceLimit())
	if perDocLimit <= 0 && sentencesTotal > 0 {
		perDocLimit = sentencesTotal
	}
	useFocus := sentencesTotal > 0 || perDocLimit > 0 || focusModeSentenceLimit() > 0

	var snippets []string
	consumed := 0
	for _, doc := range docs {
		content := strings.TrimSpace(doc.GetContent())
		if content == "" {
			continue
		}
		snippet := content
		if useFocus {
			selected := selectFocusSentences(query, content)
			if len(selected) == 0 {
				selected = []string{content}
			}
			if perDocLimit > 0 && len(selected) > perDocLimit {
				selected = selected[:perDocLimit]
			}
			if sentencesTotal > 0 {
				remaining := sentencesTotal - consumed
				if remaining <= 0 {
					break
				}
				if len(selected) > remaining {
					selected = selected[:remaining]
				}
				consumed += len(selected)
			}
			snippet = strings.Join(selected, " ")
		}
		snippets = append(snippets, strings.TrimSpace(snippet))
		if sentencesTotal > 0 && consumed >= sentencesTotal {
			break
		}
	}
	return snippets
}

func applyPromptTemplate(tmpl, query string, contextPieces []string, opts PromptOptions) string {
	tmpl = strings.TrimSpace(tmpl)
	if tmpl == "" {
		return ""
	}
	replacements := map[string]string{
		"{prompt}":   strings.TrimSpace(query),
		"{question}": strings.TrimSpace(query),
		"{context}":  strings.Join(contextPieces, "\n"),
		"{guidance}": strings.TrimSpace(opts.Guidance),
	}
	if opts.Plan != nil {
		replacements["{plan}"] = strings.TrimSpace(opts.Plan.FormatBlock())
	} else {
		replacements["{plan}"] = ""
	}
	rendered := tmpl
	for placeholder, value := range replacements {
		rendered = strings.ReplaceAll(rendered, placeholder, value)
	}
	return strings.TrimSpace(rendered)
}

func mergeDocuments(docsA, docsB []*pb.Document, topK int) []*pb.Document {
	seen := make(map[string]bool)
	merged := make([]*pb.Document, 0, len(docsA)+len(docsB))

	for _, doc := range docsA {
		if !seen[doc.DocId] {
			merged = append(merged, doc)
			seen[doc.DocId] = true
		}
	}

	for _, doc := range docsB {
		if !seen[doc.DocId] {
			merged = append(merged, doc)
			seen[doc.DocId] = true
		}
	}

	if topK > 0 && len(merged) > topK {
		return merged[:topK]
	}

	return merged
}

func (s *Server) hardwareInfo() map[string]scheduler.HardwareInfo {
	nodes := s.Registry.List()
	out := make(map[string]scheduler.HardwareInfo)
	for _, n := range nodes {
		data, ok := s.Registry.GetHardwareInfo(n.Name)
		if !ok {
			continue
		}
		var pbInfo pb.HardwareInfo
		if err := json.Unmarshal(data, &pbInfo); err == nil &&
			(pbInfo.Cores != 0 || pbInfo.MemoryGb != 0 || pbInfo.HasGpu) {
			out[n.Name] = scheduler.HardwareInfo{
				Cores:    int(pbInfo.GetCores()),
				MemoryGB: int(pbInfo.GetMemoryGb()),
				HasGPU:   pbInfo.GetHasGpu(),
			}
			continue
		}
		var inv struct {
			CPUCount      int      `json:"cpu_count"`
			TotalMemoryGB float64  `json:"total_memory_gb"`
			GPU           []string `json:"gpu"`
		}
		if err := json.Unmarshal(data, &inv); err != nil {
			continue
		}
		out[n.Name] = scheduler.HardwareInfo{
			Cores:    inv.CPUCount,
			MemoryGB: int(inv.TotalMemoryGB),
			HasGPU:   len(inv.GPU) > 0,
		}
	}
	return out
}

var viperEnvOnce sync.Once

func ensureViperEnv() {
	viperEnvOnce.Do(func() {
		replacer := strings.NewReplacer(".", "_")
		viper.SetEnvKeyReplacer(replacer)
		viper.AutomaticEnv()
	})
}

func configString(key string) string {
	ensureViperEnv()
	if val, ok := os.LookupEnv(key); ok {
		return strings.TrimSpace(val)
	}
	return strings.TrimSpace(viper.GetString(key))
}

func extractClientMetadata(ctx context.Context) map[string]string {
	if ctx == nil {
		return nil
	}
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok || len(md) == 0 {
		return nil
	}
	keys := []string{
		"x-client-id",
		"x-request-id",
		"user-agent",
		"x-user-agent",
		"x-app-version",
	}
	meta := make(map[string]string, len(keys))
	for _, key := range keys {
		vals := md.Get(key)
		if len(vals) == 0 {
			continue
		}
		if val := strings.TrimSpace(vals[0]); val != "" {
			meta[key] = val
		}
	}
	if len(meta) == 0 {
		return nil
	}
	return meta
}

// registerHttpBackendWorkers registers HTTP backends (LocalAI, Ollama) as virtual workers
// in the registry, enabling them to be discovered by the cascade routing logic.
// This bridges the gap between HTTP clients and the worker-based architecture.
//
// Virtual worker names:
//   - "http-localai-big" for LocalAI (tier: big, most capable)
//   - "http-ollama-small" for Ollama (tier: small)
//   - "http-ollama-micro" for Ollama (tier: micro, least capable)
func (s *Server) registerHttpBackendWorkers(ctx context.Context) error {
	if s.Registry == nil {
		return fmt.Errorf("registerHttpBackendWorkers: registry is nil")
	}

	// Register LocalAI as "big" tier if enabled and reachable
	if s.localaiClient != nil {
		registerCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		if err := s.localaiClient.Health(registerCtx); err == nil {
			nodeOpts := noderegistry.NodeOptions{
				Tier:      "big",
				Models:    []string{"gpt-3.5-turbo"},
				Backends:  []string{"localai"},
				WarmCache: true,
			}
			// Use unique virtual MAC to distinguish workers: 00:00:00:00:00:01 for LocalAI
			if err := s.Registry.Register("http-localai-big", "127.0.0.1", "00:00:00:00:00:01", nodeOpts); err != nil {
				logging.Logger.Sugar().Warnf("⚠️ Failed to register LocalAI as virtual worker: %v", err)
				cancel()
				return fmt.Errorf("registerHttpBackendWorkers: register localai failed: %w", err)
			}
			logging.Logger.Sugar().Infof("✅ Registered LocalAI as virtual worker: name=http-localai-big, tier=big")
		} else {
			logging.Logger.Sugar().Warnw("⚠️ LocalAI health check failed during registration", "error", err)
		}
		cancel()
	}

	// Register Ollama as "small" and "micro" tiers if enabled and reachable
	if s.ollamaClient != nil {
		registerCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		if err := s.ollamaClient.Health(registerCtx); err == nil {
			// Register small tier
			smallOpts := noderegistry.NodeOptions{
				Tier:      "small",
				Models:    []string{"qwen2.5:0.5b"},
				Backends:  []string{"ollama"},
				WarmCache: true,
			}
			// Use unique virtual MAC to distinguish tiers: 00:00:00:00:00:02 for Ollama small
			if err := s.Registry.Register("http-ollama-small", "127.0.0.11", "00:00:00:00:00:02", smallOpts); err != nil {
				logging.Logger.Sugar().Warnf("⚠️ Failed to register Ollama (small) as virtual worker: %v", err)
				cancel()
				return fmt.Errorf("registerHttpBackendWorkers: register ollama small failed: %w", err)
			}
			logging.Logger.Sugar().Infof("✅ Registered Ollama as virtual worker: name=http-ollama-small, tier=small")

			// Register micro tier (same backend, different tier for efficiency)
			microOpts := noderegistry.NodeOptions{
				Tier:      "micro",
				Models:    []string{"qwen2.5:0.5b"},
				Backends:  []string{"ollama"},
				WarmCache: true,
			}
			// Use unique virtual MAC: 00:00:00:00:00:03 for Ollama micro
			if err := s.Registry.Register("http-ollama-micro", "127.0.0.12", "00:00:00:00:00:03", microOpts); err != nil {
				logging.Logger.Sugar().Warnf("⚠️ Failed to register Ollama (micro) as virtual worker: %v", err)
				cancel()
				return fmt.Errorf("registerHttpBackendWorkers: register ollama micro failed: %w", err)
			}
			logging.Logger.Sugar().Infof("✅ Registered Ollama as virtual worker: name=http-ollama-micro, tier=micro")
		} else {
			logging.Logger.Sugar().Warnw("⚠️ Ollama health check failed during registration", "error", err)
		}
		cancel()
	}

	return nil
}

// startHttpBackendHeartbeats starts periodic health checking goroutines for HTTP backends.
// Keeps virtual worker entries alive in the registry by periodically updating their heartbeats.
// This ensures hasActiveWorkerTier() continues to find them.
func (s *Server) startHttpBackendHeartbeats(ctx context.Context) {
	if s.localaiClient != nil {
		go s.heartbeatHttpBackend(ctx, "http-localai-big", s.localaiClient, 30*time.Second)
	}
	if s.ollamaClient != nil {
		go s.heartbeatHttpBackend(ctx, "http-ollama-small", s.ollamaClient, 30*time.Second)
		go s.heartbeatHttpBackend(ctx, "http-ollama-micro", s.ollamaClient, 30*time.Second)
	}
}

// heartbeatHttpBackend periodically checks the health of an HTTP backend and updates
// its registry entry to keep it marked as "active" for cascade routing.
// Runs in a goroutine for each virtual worker.
func (s *Server) heartbeatHttpBackend(
	ctx context.Context,
	workerName string,
	client InferenceBackend,
	interval time.Duration,
) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			logging.Logger.Sugar().Debugf("❌ Stopping heartbeat for %s (context cancelled)", workerName)
			return
		case <-ticker.C:
			// Perform health check with timeout
			healthCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			if err := client.Health(healthCtx); err == nil {
				// Health check passed - update heartbeat in registry
				if s.Registry.UpdateHeartbeat(workerName) {
					// Debug logging - only log every 10th heartbeat to reduce noise
					if time.Now().Unix()%10 == 0 {
						logging.Logger.Sugar().Debugf("✅ Heartbeat OK: %s", workerName)
					}
				} else {
					logging.Logger.Sugar().Warnf("⚠️ Failed to update heartbeat in registry: %s", workerName)
				}
			} else {
				// Health check failed
				logging.Logger.Sugar().Warnf("❌ Heartbeat FAILED for %s: %v", workerName, err)
			}
			cancel()
		}
	}
}

// ============================================================================
// PHASE 1: TIER SELECTION - PROMETHEUS METRICS
// ============================================================================
//
// Prometheus metrics for tier selection injection point
// These track the distribution of queries across worker tiers
var (
	// tierSelectionCounter tracks how many queries are routed to each tier
	tierSelectionCounter = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "fluxibri_tier_selections_total",
			Help: "Total number of tier selections by tier",
		},
		[]string{"tier"},
	)

	// tierSelectionHistogram tracks the distribution of complexity scores per tier
	tierSelectionHistogram = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "fluxibri_tier_complexity_score",
			Help:    "Distribution of complexity scores for each tier",
			Buckets: []float64{0.1, 0.2, 0.3, 0.4, 0.5, 0.6, 0.7, 0.8, 0.9, 1.0},
		},
		[]string{"tier"},
	)
)

func init() {
	// Register metrics with Prometheus when orchestrator package is loaded
	prometheus.MustRegister(tierSelectionCounter)
	prometheus.MustRegister(tierSelectionHistogram)
}
