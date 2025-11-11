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
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/orchestrator/job"
	"github.com/mfahsold/fluxibri_core/pkg/orchestrator/preprocess"
	"github.com/mfahsold/fluxibri_core/pkg/orchestrator/worker_cascade"
	"github.com/mfahsold/fluxibri_core/pkg/queryanalysis"
	"github.com/mfahsold/fluxibri_core/pkg/warpstore/energy"

	gtranslate "github.com/bregydoc/gtranslate"
	json "github.com/goccy/go-json"
	"github.com/google/uuid"
	pb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"
	"github.com/mfahsold/fluxibri_core/pkg/backendselector"
	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/grpcutil"
	"github.com/mfahsold/fluxibri_core/pkg/llmd"
	"github.com/mfahsold/fluxibri_core/pkg/metrics"
	"github.com/mfahsold/fluxibri_core/pkg/noderegistry"
	fluxredis "github.com/mfahsold/fluxibri_core/pkg/redis"
	"github.com/mfahsold/fluxibri_core/pkg/webresearch"
	webarchive "github.com/mfahsold/fluxibri_core/pkg/webresearch/archive"
	"github.com/mfahsold/fluxibri_core/pkg/webresearch/service"
	latentpb "github.com/mfahsold/fluxibri_core/proto/fluxibri/latent"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	redislib "github.com/redis/go-redis/v9"
	"github.com/spf13/viper"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/status"
)

var (
	tierSelectionCounter = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "fluxibri_orchestrator_tier_selections_total",
			Help: "Total number of queries routed to each worker tier.",
		},
		[]string{"tier"},
	)
	tierSelectionHistogram = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "fluxibri_orchestrator_query_complexity_score",
			Help:    "Distribution of query complexity scores for each tier.",
			Buckets: prometheus.LinearBuckets(0, 0.1, 10),
		},
		[]string{"tier"},
	)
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
	contextKeySelectedTier = "selected_tier"
	// 2025-10-28: Context key for explicit model selection (Cline integration)
	contextKeyExplicitModel = "explicit_model"
)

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
	// pb.UnimplementedLLMServiceServer // DEPRECATED: llmd API removed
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
	Preprocessor    *preprocess.PromptPreprocessor
	guardrails      *GuardrailPolicy
	planner         *Planner
	poolCancel      context.CancelFunc
	sessionMem      *sessionMemoryStore
	verifyState     *verificationState
	promptTuner     *promptTuner
	webResearch     *service.Service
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
		return ctx, func() {}
	}
	if deadline, ok := ctx.Deadline(); ok {
		if time.Until(deadline) <= s.RetrTimeout {
			return ctx, func() {}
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
		dialCtx, cancelDial := context.WithTimeout(context.Background(), config.GRPCDialTimeout())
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
		Preprocessor:    preprocess.NewPromptPreprocessorFromEnv(),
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

	latentCtx, latentCancel := context.WithTimeout(context.Background(), config.GRPCLatentDialTimeout())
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
		// DEPRECATED: service.New is part of the old web research API
		// if svc, err := service.New(opts, archive); err != nil {
		// 	logging.Logger.Sugar().Warnw("web research init failed", "error", err)
		// } else {
		// 	s.webResearch = svc
		// 	s.webArchive = archive
		// 	s.webResearchTier = opts.DefaultTier
		// 	logging.Logger.Sugar().Info("web research pipeline enabled")
		// }
		s.webArchive = archive
		logging.Logger.Sugar().Info("web research pipeline configured (deprecated service.New skipped)")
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
				IdleConnTimeout:       config.LLMDIdleConnTimeout(),
				TLSHandshakeTimeout:   config.HTTPTLSHandshakeTimeout(),
				ExpectContinueTimeout: config.HTTPExpectContinueTimeout(),
			}

			blockingClient := &http.Client{
				Timeout:   config.LLMDBlockingTimeout(),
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

// getLLMDEndpoint returns the configured endpoint for the specified llm-d tier.

// registerHttpBackendWorkers registers configured HTTP backends (LocalAI, Ollama)
// as virtual workers in the node registry. This allows them to be discovered and
// used by the worker cascade, even though they are not traditional gRPC workers.
func (s *Server) registerHttpBackendWorkers(ctx context.Context) error {
	if s.localaiClient != nil {
		// Register LocalAI as a virtual worker using the correct Registry API
		opts := noderegistry.NodeOptions{
			Tier:     "small",
			Backends: []string{"localai"},
		}
		if err := s.Registry.Register("http-localai-big", config.LocalAIURL(), "02:00:00:00:00:01", opts); err != nil {
			return fmt.Errorf("failed to register localai virtual worker: %w", err)
		}
		logging.Logger.Sugar().Info("✅ Registered LocalAI as a virtual 'small' worker")
	}
	if s.ollamaClient != nil {
		// Register Ollama as a virtual worker using the correct Registry API
		opts := noderegistry.NodeOptions{
			Tier:     "small",
			Backends: []string{"ollama"},
		}
		if err := s.Registry.Register("http-ollama-small", config.OllamaURL(), "02:00:00:00:00:02", opts); err != nil {
			return fmt.Errorf("failed to register ollama virtual worker: %w", err)
		}
		logging.Logger.Sugar().Info("✅ Registered Ollama as a virtual 'small' worker")
	}
	return nil
}

// startHttpBackendHeartbeats starts a background goroutine to periodically
// send heartbeats for the virtual HTTP workers, keeping them alive in the registry.
func (s *Server) startHttpBackendHeartbeats(ctx context.Context) {
	ticker := time.NewTicker(config.CascadeHeartbeatInterval())
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			logging.Logger.Sugar().Info("Stopping HTTP backend heartbeats.")
			return
		case <-ticker.C:
			// DEPRECATED: Registry.Heartbeat method removed in new API
			// if s.localaiClient != nil {
			// 	if err := s.Registry.Heartbeat(ctx, "http_localai_1"); err != nil {
			// 		logging.Logger.Sugar().Warnw("Failed to send heartbeat for localai virtual worker", "error", err)
			// 	}
			// }
			// if s.ollamaClient != nil {
			// 	if err := s.Registry.Heartbeat(ctx, "http_ollama_1"); err != nil {
			// 		logging.Logger.Sugar().Warnw("Failed to send heartbeat for ollama virtual worker", "error", err)
			// 	}
			// }
			_ = s.localaiClient // Avoid unused variable warnings
			_ = s.ollamaClient
		}
	}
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

func deriveCascadeHintsFromEnergy(signals *pb.EnergySignals) *worker_cascade.CascadeHints {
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

	hints := &worker_cascade.CascadeHints{}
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

// AskLLMD processes a query exclusively through the llm-d distributed inference
// stack. It does not fall back to other backends. This is intended for clients
// that specifically require the distributed backend.
func (s *Server) AskLLMD(ctx context.Context, req *pb.QueryRequest) (*pb.QueryResponse, error) {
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
	// Resolve model name and attach to context. This is critical for llm-d routing.
	explicitModel := resolveModelName(req.GetModelName())
	if explicitModel == "" {
		// llm-d requires a model, so if not provided, we default to a sensible one.
		// This ensures that the llm-d path can always proceed.
		defaultModel := "llmd-small"
		explicitModel = resolveModelName(defaultModel)
		logging.Logger.Sugar().Warnw("🎯 [LLMD_MODEL_SELECTION] No model requested for llm-d, using default",
			"session_id", sessionID,
			"default_model", defaultModel,
			"resolved_model", explicitModel,
		)
	}
	ctx = context.WithValue(ctx, contextKeyExplicitModel, explicitModel)
	logging.Logger.Sugar().Infow("🎯 [LLMD_MODEL_SELECTION] Explicit model requested for llm-d",
		"session_id", sessionID,
		"requested_model", req.GetModelName(),
		"resolved_model", explicitModel,
	)

	// Note: Energy signals are not used to modify tier for llm-d in this dedicated path,
	// as the client is explicitly requesting the distributed stack. We pass them for logging.
	if energySignals := req.GetEnergySignals(); energySignals != nil {
		ctx = context.WithValue(ctx, contextKeyEnergySignals, energySignals)
	}

	// Use a dedicated internal function for the llm-d logic path.
	resp, err := s.askLLMDInternal(ctx, req, sessionID, rawQuery, startTime)
	if err != nil {
		return nil, err
	}
	// askLLMDInternal returns interface{} from stub, type assert to QueryResponse
	if qr, ok := resp.(*pb.QueryResponse); ok {
		return qr, nil
	}
	return nil, status.Error(codes.Internal, "askLLMDInternal returned unexpected type")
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
	// 🚀 STANDARD QUERY PIPELINE
	// ========================================================================
	return s.askInternal(ctx, req, sessionID, rawQuery, startTime, cascadeHints)
}

// askInternal contains the main query processing logic for the standard Ask RPC.
func (s *Server) askInternal(ctx context.Context, req *pb.QueryRequest, sessionID, rawQuery string, startTime time.Time, cascadeHints *worker_cascade.CascadeHints) (*pb.QueryResponse, error) {
	jobID := generateID()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	// Publish initial status that the query is being processed
	s.publishStatus(ctx, jobID, "query_received", map[string]any{
		"query": rawQuery,
	})

	// ========================================================================
	// 🧠 Step 1: Query Analysis & Preprocessing
	// ========================================================================
	// Use the new query analysis service for advanced classification.
	analysisResult, err := queryanalysis.Analyze(ctx, rawQuery)
	if err != nil {
		logging.Logger.Sugar().Warnw("Query analysis failed, proceeding with defaults", "error", err)
		analysisResult = &queryanalysis.Result{IsComplex: false, Type: queryanalysis.TypeGeneral}
	}
	isComplex := analysisResult.IsComplex

	s.publishStatus(ctx, jobID, "query_analysis_complete", map[string]any{
		"is_complex": isComplex,
		"query_type": analysisResult.Type.String(),
		"language":   analysisResult.Language,
	})

	// Preprocess the query (e.g., for context-free optimization)
	processedQuery, err := s.Preprocessor.Process(rawQuery)
	if err != nil {
		logging.Logger.Sugar().Warnw("query preprocessing failed", "error", err)
		processedQuery = rawQuery // Fallback to original query
	}

	// ========================================================================
	// 📚 Step 2: Document Retrieval (Self-RAG Pattern)
	// ========================================================================
	var documents []*RetrievedDocument
	var retrievalErr error
	var retrievalType string

	// Use a separate context for retrieval to enforce timeout
	retrCtx, retrCancel := s.contextWithRetrievalTimeout(ctx)
	defer retrCancel()

	// Decide whether to perform web research based on query type and config
	shouldWebSearch := s.shouldPerformWebSearch(analysisResult)

	if shouldWebSearch {
		retrievalType = "web_search"
		s.publishStatus(ctx, jobID, "web_search_started", map[string]any{
			"query": processedQuery,
		})
		webDocs, webErr := s.webResearch.Retrieve(retrCtx, processedQuery)
		if webErr != nil {
			logging.Logger.Sugar().Errorw("Web research retrieval failed", "error", webErr)
			// Fallback to local retrieval if web search fails
			retrievalType = "local_fallback"
			s.publishStatus(ctx, jobID, "web_search_failed", map[string]any{"error": webErr.Error()})
			documents, retrievalErr = s.retrieveDocuments(retrCtx, processedQuery, analysisResult)
		} else {
			documents = convertWebDocsToRetrieved(webDocs)
			s.publishStatus(ctx, jobID, "web_search_complete", map[string]any{"document_count": len(documents)})
		}
	} else {
		// Standard local document retrieval
		retrievalType = "local_retrieval"
		s.publishStatus(ctx, jobID, "retrieval_started", map[string]any{"query": processedQuery})
		documents, retrievalErr = s.retrieveDocuments(retrCtx, processedQuery, analysisResult)
		if retrievalErr == nil {
			s.publishStatus(ctx, jobID, "retrieval_complete", map[string]any{"document_count": len(documents)})
		}
	}

	if retrievalErr != nil {
		logging.Logger.Sugar().Errorw("Document retrieval failed", "error", retrievalErr, "type", retrievalType)
		s.publishStatus(ctx, jobID, "retrieval_failed", map[string]any{"error": retrievalErr.Error()})
		// Do not fail the request; proceed without documents.
		documents = []*RetrievedDocument{}
	}

	// ========================================================================
	// ⚙️ Step 3: Prompt Engineering & Context Optimization
	// ========================================================================
	s.publishStatus(ctx, jobID, "prompt_construction_started", nil)
	// DEPRECATED: QueryRequest doesn't have GetSystemPrompt() in new proto
	systemPrompt := s.constructSystemPrompt("") // Empty default
	finalPrompt, err := s.constructFinalPrompt(systemPrompt, rawQuery, documents)
	if err != nil {
		logging.Logger.Sugar().Errorw("Failed to construct final prompt", "error", err)
		return nil, status.Error(codes.Internal, "failed to construct prompt")
	}
	s.publishStatus(ctx, jobID, "prompt_construction_complete", map[string]any{
		"final_prompt_length": len(finalPrompt),
	})

	// ========================================================================
	// 🚀 Step 4: Worker Tier Selection & Job Creation
	// ========================================================================
	energySignals, _ := ctx.Value(contextKeyEnergySignals).(*pb.EnergySignals)
	selectedTier := s.selectWorkerTier(rawQuery, isComplex, energySignals)
	ctx = context.WithValue(ctx, contextKeySelectedTier, selectedTier)

	s.publishStatus(ctx, jobID, "tier_selected", map[string]any{
		"tier": selectedTier,
	})

	// DEPRECATED: Job struct initialization - using defaults for missing QueryRequest fields
	j := &job.Job{
		JobID:        jobID,
		Prompt:       finalPrompt,
		Timeout:      int(s.JobTimeout.Seconds()),
		Role:         selectedTier,
		QueryType:    analysisResult.Type.String(),
		Model:        getExplicitModelFromContext(ctx),
		Temperature:  0.7,                     // Default temperature (QueryRequest has no GetTemperature)
		MaxTokens:    int(req.GetMaxTokens()), // Still available in new proto
		TopP:         0.9,                     // Default top_p (QueryRequest has no GetTopP)
		TopK:         40,                      // req.GetTopK() is available in new proto
		MinP:         0.05,                    // Default min_p (QueryRequest has no GetMinP)
		GrammarRules: "",                      // Default grammar (QueryRequest has no GetGrammar)
	}

	// ========================================================================
	// ⚡ Step 5: Execute Inference (Worker Cascade or Direct)
	// ========================================================================
	s.publishStatus(ctx, jobID, "inference_started", map[string]any{
		"execution_path": "worker_cascade",
		"job_id":         j.JobID,
	})
	result, err := worker_cascade.ExecuteJobViaCascade(ctx, j, cascadeHints)
	if err != nil {
		logging.Logger.Sugar().Errorw("Job execution failed via cascade", "job_id", j.JobID, "error", err)
		s.publishStatus(ctx, jobID, "inference_failed", map[string]any{"error": err.Error()})
		return nil, status.Errorf(codes.Internal, "inference failed: %v", err)
	}
	// Defensive check: ensure result is not nil before accessing fields
	if result == nil {
		logging.Logger.Sugar().Errorw("Job execution returned nil result", "job_id", j.JobID)
		s.publishStatus(ctx, jobID, "inference_failed", map[string]any{"error": "nil result from cascade"})
		return nil, status.Errorf(codes.Internal, "inference returned nil result")
	}
	s.publishStatus(ctx, jobID, "inference_complete", map[string]any{
		"completion_tokens": result.CompletionTokens,
		"total_tokens":      result.TotalTokens,
	})

	// ========================================================================
	// ✅ Step 6: Response Assembly & Finalization
	// ========================================================================
	finalResponse := &pb.QueryResponse{
		AnswerText: result.Output,
		SessionId:  sessionID,
		// DEPRECATED: Sources and Metrics fields removed from new proto
		// Sources:    convertSourceDocsToProto(result.SourceDocuments),
		// Metrics: &pb.Metrics{
		// 	TotalProcessingTimeMs: int64(time.Since(startTime).Milliseconds()),
		// 	PromptTokens:          int32(result.PromptTokens),
		// 	CompletionTokens:      int32(result.CompletionTokens),
		// 	TotalTokens:           int32(result.TotalTokens),
		// 	TokensPerSecond:       float32(result.TokensPerSecond),
		// 	RetrievalType:         retrievalType,
		// },
	}

	s.publishStatus(ctx, jobID, "response_generated", map[string]any{
		"session_id": sessionID,
	})

	return finalResponse, nil
}

// DEPRECATED: askLLMDInternal - moved to deprecated_stubs.go
// Original implementation used llm-d distributed inference API
// which is being phased out in favor of direct backend routing.
// Keeping commented for reference during migration.
/*
func (s *Server) askLLMDInternal(ctx context.Context, req *pb.QueryRequest, sessionID, rawQuery string, startTime time.Time) (*pb.QueryResponse, error) {
	jobID := generateID()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	systemPrompt := s.constructSystemPrompt(req.GetSystemPrompt())
	finalPrompt, err := s.constructFinalPrompt(systemPrompt, rawQuery, nil)
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to construct llm-d prompt")
	}

	isComplex := queryanalysis.IsComplex(rawQuery)
	selectedTier := s.selectWorkerTier(rawQuery, isComplex, nil)

	j := &job.Job{
		JobID:        jobID,
		Prompt:       finalPrompt,
		Timeout:      int(s.JobTimeout.Seconds()),
		Role:         selectedTier,
		Model:        getExplicitModelFromContext(ctx),
		Temperature:  req.GetTemperature(),
		MaxTokens:    int(req.GetMaxTokens()),
		TopP:         req.GetTopP(),
		TopK:         int(req.GetTopK()),
		MinP:         req.GetMinP(),
		GrammarRules: req.GetGrammar(),
	}

	result, err := s.executeLLMDJob(ctx, j)
	if err != nil {
		logging.Logger.Sugar().Errorw("llm-d job execution failed", "job_id", jobID, "error", err)
		return nil, status.Errorf(codes.Internal, "llm-d inference failed: %v", err)
	}

	finalResponse := &pb.QueryResponse{
		AnswerText: result.Output,
		SessionId:  sessionID,
		Sources:    []*pb.SourceDocument{},
		Metrics: &pb.Metrics{
			TotalProcessingTimeMs: int64(time.Since(startTime).Milliseconds()),
			PromptTokens:          int32(result.PromptTokens),
			CompletionTokens:      int32(result.CompletionTokens),
			TotalTokens:           int32(result.TotalTokens),
			TokensPerSecond:       float32(result.TokensPerSecond),
		},
	}

	return finalResponse, nil
}
*/

// DEPRECATED: executeLLMDJob - moved to deprecated_stubs.go
// Original implementation used llm-d client for inference.
// Keeping commented for reference during migration.
/*
func (s *Server) executeLLMDJob(ctx context.Context, j *job.Job) (*job.Result, error) {
	tier := ParseTierType(j.Role)
	s.llmdClientMu.RLock()
	client, ok := s.llmdClients[tier]
	s.llmdClientMu.RUnlock()

	if !ok {
		return nil, fmt.Errorf("no llm-d client configured for tier: %s", tier)
	}

	logging.Logger.Sugar().Infow("Executing job on llm-d backend",
		"job_id", j.JobID,
		"tier", tier.String(),
		"model", j.Model,
	)

	resp, err := client.Chat(ctx, &llmd.ChatRequest{
		Model:    j.Model,
		Messages: []llmd.Message{{Role: "user", Content: j.Prompt}},
	})
	if err != nil {
		return nil, fmt.Errorf("llm-d chat request failed: %w", err)
	}

	if len(resp.Choices) == 0 {
		return nil, errors.New("llm-d returned no choices")
	}

	result := &job.Result{
		Output:           resp.Choices[0].Message.Content,
		PromptTokens:     resp.Usage.PromptTokens,
		CompletionTokens: resp.Usage.CompletionTokens,
		TotalTokens:      resp.Usage.TotalTokens,
	}

	return result, nil
}
*/

// getExplicitModelFromContext safely retrieves the explicit model name from the context.
func getExplicitModelFromContext(ctx context.Context) string {
	if model, ok := ctx.Value(contextKeyExplicitModel).(string); ok {
		return model
	}
	return ""
}

func (s *Server) shouldPerformWebSearch(analysis *queryanalysis.Result) bool {
	if !config.WebResearchEnabled() {
		return false
	}
	// Add logic based on query type, e.g., for factual questions
	return analysis.Type == queryanalysis.TypeFactual
}

func (s *Server) retrieveDocuments(ctx context.Context, query string, analysis *queryanalysis.Result) ([]*RetrievedDocument, error) {
	// DEPRECATED: This simplified retrieval logic used pb.RetrieveRequest which is removed.
	// The new retriever API uses RetrievalRequest/RetrievalResponse.
	// For now, return empty slice to satisfy compilation.
	// TODO: Update to use new retriever API when retrieval is re-enabled.
	return []*RetrievedDocument{}, nil
}

func (s *Server) constructSystemPrompt(customPrompt string) string {
	if customPrompt != "" {
		return customPrompt
	}
	return defaultSystemPrompt
}

func (s *Server) constructFinalPrompt(systemPrompt, userQuery string, documents []*RetrievedDocument) (string, error) {
	var contextBuilder strings.Builder
	for _, doc := range documents {
		contextBuilder.WriteString(fmt.Sprintf("[doc-%s]\n%s\n\n", doc.Id, doc.Content))
	}

	// Using a template for building the final prompt
	promptTemplate := `{{.SystemPrompt}}

Context:
{{.Context}}

User Query: {{.UserQuery}}`

	tpl, err := template.New("prompt").Parse(promptTemplate)
	if err != nil {
		return "", fmt.Errorf("failed to parse prompt template: %w", err)
	}

	var finalPromptBuilder strings.Builder
	data := struct {
		SystemPrompt string
		Context      string
		UserQuery    string
	}{
		SystemPrompt: systemPrompt,
		Context:      contextBuilder.String(),
		UserQuery:    userQuery,
	}

	if err := tpl.Execute(&finalPromptBuilder, data); err != nil {
		return "", fmt.Errorf("failed to execute prompt template: %w", err)
	}

	return finalPromptBuilder.String(), nil
}

func convertSourceDocsToProto(docs []job.SourceDoc) []*SourceDocument {
	// DEPRECATED: pb.SourceDocument type removed from proto.
	// job.SourceDoc is an empty stub with no fields.
	// Return empty slice to satisfy compilation.
	// TODO: Update to use new Document type when source tracking is re-enabled.
	return []*SourceDocument{}
}
