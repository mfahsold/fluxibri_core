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
	"bytes"
	"context"
	"crypto/md5"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/embedding"
	"github.com/mfahsold/fluxibri_core/pkg/latent"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/queryanalysis"
	"github.com/mfahsold/fluxibri_core/pkg/warpstore/energy"

	"sort"

	gtranslate "github.com/bregydoc/gtranslate"
	json "github.com/goccy/go-json"
	"github.com/google/uuid"
	"github.com/mfahsold/fluxibri_core/pkg/backendselector"
	"github.com/mfahsold/fluxibri_core/pkg/config"
	deepresearch "github.com/mfahsold/fluxibri_core/pkg/deepresearch"
	"github.com/mfahsold/fluxibri_core/pkg/grpcutil"
	"github.com/mfahsold/fluxibri_core/pkg/metrics"
	"github.com/mfahsold/fluxibri_core/pkg/noderegistry"
	fluxredis "github.com/mfahsold/fluxibri_core/pkg/redis"
	"github.com/mfahsold/fluxibri_core/pkg/scheduler"
	"github.com/mfahsold/fluxibri_core/pkg/webresearch"
	webarchive "github.com/mfahsold/fluxibri_core/pkg/webresearch/archive"
	webservice "github.com/mfahsold/fluxibri_core/pkg/webresearch/service"
	"github.com/mfahsold/fluxibri_core/pkg/workerutil"
	latentpb "github.com/mfahsold/fluxibri_core/proto/fluxibri/latent"
	latentpanelpb "github.com/mfahsold/fluxibri_core/proto/fluxibri/latentpanel"
	pb "github.com/mfahsold/fluxibri_core/proto/fluxibri/orchestrator"
	redislib "github.com/redis/go-redis/v9"
	"github.com/spf13/viper"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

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

const (
	errMsgEnqueueJob   = "failed to enqueue job"
	errMsgAwaitJob     = "failed to await job result"
	errMsgUnmarshalJob = "failed to unmarshal job result"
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
	return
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
	systemPromptSuffix := queryType.GetSystemPromptSuffix()
	maxTokens := samplingParams.MaxTokens
	if maxTokens == 0 {
		maxTokens = queryType.GetMaxTokens()
	}

	logging.Logger.Sugar().Infow("[QUERY_CLASSIFICATION] Query classified",
		"session_id", sessionID,
		"elapsed_ms", time.Since(phase1Start).Milliseconds(),
		"query", rawQuery,
		"query_type", queryType.String(),
		"temperature", samplingParams.Temperature,
		"max_tokens", maxTokens,
		"min_p", samplingParams.MinP,
	)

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
			nil,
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
		if vec64, eerr := emb.Embed(preparedQuery); eerr == nil && len(vec64) > 0 {
			queryEmbeds32 = make([]float32, len(vec64))
			for i, v := range vec64 {
				queryEmbeds32[i] = float32(v)
			}
			logging.Logger.Sugar().Infow("✅ [QUERY_EMBEDDING] Query embedding computed successfully",
				"session_id", sessionID,
				"embedding_dims", len(queryEmbeds32),
				"query_preview", truncateString(preparedQuery, 50),
				"elapsed_ms", time.Since(embStart).Milliseconds(),
			)
		} else {
			logging.Logger.Sugar().Errorw("❌ [QUERY_EMBEDDING] Failed to compute query embedding",
				"session_id", sessionID,
				"embed_error", eerr,
				"embed_error_type", fmt.Sprintf("%T", eerr),
				"embedder_endpoint", emb.Endpoint,
				"embedder_source", emb.Source,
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
	docs, _, _, err := s.retrieveDocumentsWithLatent(ctx, preparedQuery, ctxTopK(), true, queryEmbeds32)
	retrievalDuration := time.Since(retrievalStart)

	// ========================================================================
	// 📊 DEEP INSIGHTS: Context Retrieval Analysis
	// ========================================================================
	if err != nil {
		logging.Logger.Sugar().Warnw("❌ [CONTEXT_RETRIEVAL_FAILED] Document retrieval failed",
			"session_id", sessionID,
			"query_preview", truncateString(preparedQuery, 100),
			"top_k_requested", ctxTopK(),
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
		if ctxTopK() > 0 {
			retrievalEfficiency = (float64(len(docs)) / float64(ctxTopK())) * 100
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
			"top_k_requested", ctxTopK(),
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
		latentReply  *latentpb.LatentReply
		latentAdvice *workerutil.LatentAdvice
		guidance     string
		cascadeHints *CascadeHints
		// steeringMetrics  metrics.LatentSteeringBatch  // TODO: Re-enable when metrics package updated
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

		// Publish status event for latent COT start
		s.publishStatus(ctx, sessionID, "LATENT_COT_START", map[string]any{
			"query_preview": truncateString(preparedQuery, 100),
			"mode":          "auto",
		})

		latentReply, err = s.executeLatentReasoning(ctx, preparedQuery, sessionID, "auto", nil, queryType, systemPromptSuffix, samplingParams)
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
				// TODO: Re-enable when metrics package updated
				// steeringMetrics = metrics.PrepareLatentSteeringBatch("latent",
				// 	"latent-steering-confidence",
				// 	"latent-steering-efficiency",
				// )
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
					// TODO: Re-enable when metrics package updated
					// steeringMetrics.IncApplied()
					// steeringMetrics.ObserveGain(float64(advice.Gain))
					if advice.Confidence > 0 {
						// steeringMetrics.ObserveConfidence("latent-steering-confidence", float64(advice.Confidence))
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
			// TODO: Re-enable when metrics package updated
			// steeringMetrics.ObserveConfidence("latent-steering-efficiency", efficiency)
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
		// Phase 4: Worker Cascade Execution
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
		return nil, status.Errorf(codes.Internal, "%s: %w", errMsgUnmarshalJob, err)
	}

	return &pb.GenerateResponse{
		OutputText: jobRes.Output,
	}, nil
}

func (s *Server) GenerateStream(req *pb.GenerateRequest, stream pb.LLMService_GenerateStreamServer) error {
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
	tokenSub := s.RDB.Subscribe(ctx, streamKey)

	// Ensure the subscription is active before we start reading.
	if _, err := tokenSub.Receive(ctx); err != nil {
		tokenSub.Close()
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return status.Errorf(codes.Canceled, "%s: %v", ErrTokenSubscriptionCancelled, err)
		}
		return status.Errorf(codes.Internal, "%s: %v", ErrTokenSubscriptionFailed, err)
	}

	tokenChan := make(chan string)
	tokenErr := make(chan error, 1)

	go func() {
		defer close(tokenChan)
		defer tokenSub.Close()

		for {
			select {
			case <-ctx.Done():
				tokenErr <- ctx.Err()
				return
			case msg, ok := <-tokenSub.Channel():
				if !ok {
					tokenErr <- nil
					return
				}
				if msg.Payload == "" {
					continue
				}
				select {
				case tokenChan <- msg.Payload:
				case <-ctx.Done():
					tokenErr <- ctx.Err()
					return
				}
			}
		}
	}()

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
	for {
		select {
		case <-ctx.Done():
			return status.Errorf(codes.Canceled, "%s: %v", ErrRequestCancelled, ctx.Err())
		case token, ok := <-tokenChan:
			if !ok {
				tokenChan = nil
				continue
			}
			if err := stream.Send(&pb.GenerateResponse{OutputText: token}); err != nil {
				return fmt.Errorf("%w for job '%s': %w", ErrStreamSendFailed, jobID, err)
			}
		case err := <-tokenErrCh:
			if err != nil && !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
				return status.Errorf(codes.Internal, "%s: %v", ErrTokenStream, err)
			}
			tokenErrCh = nil
		case payload, ok := <-resultChan:
			if !ok {
				resultChan = nil
				continue
			}
			var jobRes jobResult
			if err := json.Unmarshal([]byte(payload), &jobRes); err != nil {
				return status.Errorf(codes.Internal, "%s: %v", errMsgUnmarshalJob, err)
			}
			if err := stream.Send(&pb.GenerateResponse{
				OutputText: jobRes.Output,
				Eos:        true,
			}); err != nil {
				return fmt.Errorf("%w for job '%s': %w", ErrFinalResultSendFailed, jobID, err)
			}
			return nil
		case err := <-resultErrCh:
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
		return nil, status.Errorf(codes.Internal, "%s: %w", ErrEnqueueVoiceJobFailed, err)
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

func sanitizeText(s string) string {
	s = strings.ReplaceAll(s, "{", "")
	s = strings.ReplaceAll(s, "}", "")
	return s
}

func getIntEnv(key string, def int) int {
	v := configString(key)
	if v == "" {
		return def
	}
	if n, err := strconv.Atoi(v); err == nil {
		return n
	}
	return def
}

// shouldUseLatentReasoning determines if latent reasoning should be used for a given query
func (s *Server) shouldUseLatentReasoning(query string, docCount int, queryType QueryType) (bool, string) {
	if s.LatentReasoner == nil {
		return false, "latent-reasoner-unavailable"
	}

	if !config.LatentReasoningPipelineEnabled() {
		return false, "latent-reasoning-disabled"
	}

	// Analyze query characteristics for latent reasoning suitability
	queryLower := strings.ToLower(strings.TrimSpace(query))

	// Use shared math detector for consistency
	mathDetector := queryanalysis.NewMathDetector()
	mathAnalysis := mathDetector.Analyze(query)

	// Reasoning complexity indicators (still using keyword-based detection)
	// TODO: Consider creating a shared ReasoningDetector similar to MathDetector
	reasoningIndicators := []string{
		"why", "how", "explain", "analyze", "compare", "contrast", "evaluate",
		"reason", "think", "consider", "approach", "strategy", "method",
		"conclude", "infer", "deduce", "logic", "argument", "evidence",
	}

	// Count matching reasoning indicators
	reasoningScore := 0
	for _, indicator := range reasoningIndicators {
		if strings.Contains(queryLower, indicator) {
			reasoningScore++
		}
	}

	// Calculate confidence thresholds. Defaults allow latent reasoning for complex prompts even with few docs.
	latentThreshold := config.LatentReasoningThreshold()
	docCountThreshold := config.LatentReasoningMinDocs()

	// NEW STRATEGY: Prioritize reasoning over pure math.
	// Latent space computing excels at multi-step reasoning, not just calculation.
	// Use latent reasoning if:
	// 1. ANY reasoning indicators present (why/how/explain/analyze) - reasoning preprocessing
	// 2. High mathematical complexity (score ≥ 0.5) - traditional use case
	// 3. Complex multi-step queries (reasoning + math) - hybrid reasoning
	shouldUse := false
	var reasons []string

	// Use the shared math detector's overall score (0.0-1.0)
	// and operation count for better granularity
	mathScore := mathAnalysis.OverallScore
	mathOps := mathAnalysis.OperationCount

	// PRIORITY 1: Pure math queries (ALWAYS use latent, regardless of docCount)
	// Math queries benefit from latent reasoning even without retrieval context
	// Updated to use continuous score instead of keyword count
	if mathScore >= 0.3 { // Threshold for "is this math?"
		shouldUse = true
		if mathScore >= 0.7 || mathOps >= 5 {
			reasons = append(reasons, "high-math-complexity")
		} else {
			reasons = append(reasons, "math-query-latent-capable")
		}
	} else if docCount >= docCountThreshold {
		// PRIORITY 2: Reasoning effort with sufficient context
		// Lower threshold from ≥3 to ≥1 for broader activation
		if reasoningScore >= 1 {
			shouldUse = true
			reasons = append(reasons, "reasoning-preprocessing")
			// Latent will produce intermediate reasoning that small model refines
		} else if mathScore >= 0.2 && docCount >= 3 {
			// PRIORITY 3: Hybrid with sufficient context (lower math threshold with docs)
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
			if strings.TrimSpace(advice.Reason) != "" {
				reasons = append(reasons, "local-advice:"+advice.Reason)
			}

			// Confidence-based adjustments (research-backed thresholds from plan)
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

	// Override with explicit mode if set
	if explicitMode := viper.GetString("LATENT_REASONING_MODE"); explicitMode != "" {
		switch explicitMode {
		case "always":
			shouldUse = true
			reasons = append(reasons, "explicit-always-mode")
		case "never":
			shouldUse = false
			reasons = append(reasons, "explicit-never-mode")
		case "auto":
			// Use our heuristic logic (already computed above)
		}
	}

	// Collect matched keywords for better observability (use MathAnalysis results)
	reasoningMatched := []string{}
	for _, indicator := range reasoningIndicators {
		if strings.Contains(queryLower, indicator) { // Check if indicator is present in query
			reasoningMatched = append(reasoningMatched, indicator)
		}
	}

	// Changed from Debugw to Infow for critical visibility
	reason := strings.Join(reasons, "|")
	if reason == "" {
		reason = "heuristic-none"
	}

	logging.Logger.Sugar().Infow("latent reasoning decision",
		"query", query,
		"doc_count", docCount,
		"math_score", mathScore, // Now 0.0-1.0 instead of count
		"math_operations", mathOps,
		"reasoning_score", reasoningScore,
		"should_use", shouldUse,
		"reason", reason,
		"threshold", latentThreshold,
		"math_symbols_matched", mathAnalysis.MatchedSymbols,
		"math_keywords_matched", mathAnalysis.MatchedKeywords,
		"reasoning_indicators_matched", reasoningMatched,
		"query_type", queryType.String(),
		"local_reasoner_confidence", localConfidence,
		"local_reasoner_reason", localReason,
	)

	return shouldUse, reason
}

func buildCascadeHints(reply *latentpb.LatentReply, complexity QueryComplexity) *CascadeHints {
	if reply == nil {
		return nil
	}
	conf := float64(reply.GetConfidence())
	hints := &CascadeHints{
		LatentConfidence: conf,
	}
	switch {
	case conf >= 0.85:
		hints.ConfidenceDelta = -0.1
		hints.ConfidenceFloor = 0.65
	case conf >= 0.6:
		hints.ConfidenceCeiling = 0.95
	case conf >= 0.45:
		hints.ConfidenceDelta = 0.05
		hints.ConfidenceCeiling = 0.96
		if complexity == ComplexitySimple {
			hints.InitialTier = "small"
		}
	default:
		hints.ConfidenceDelta = 0.15
		hints.ConfidenceCeiling = 0.98
		if complexity == ComplexityComplex {
			hints.InitialTier = "big"
		} else {
			hints.InitialTier = "small"
		}
	}
	return hints
}

func latentAcceptanceThreshold() float64 {
	return config.LatentConfidenceAccept()
}

func shouldAcceptLatentResult(confidence float64) bool {
	return confidence >= latentAcceptanceThreshold()
}

// retrieveDocumentsWithLatent performs document retrieval with latent space enhancements
func (s *Server) retrieveDocumentsWithLatent(ctx context.Context, query string, topK int, allowTranslate bool, latentEmbeds []float32) ([]*pb.Document, *pb.EnergyHint, *webresearch.ContextPack, error) {
	if topK <= 0 {
		topK = ctxTopK()
	}
	storedDocs := s.loadStoredWebDocs(ctx, query, topK)

	complexity := evaluateQueryComplexity(query, len(storedDocs))
	probeScale := computeWarpProbeScale(query, topK, complexity)
	candidateMultiplier := computeWarpCandidateMultiplier(query, topK, complexity)
	mdPairs := make([]string, 0, 4)
	if probeScale > 0 {
		mdPairs = append(mdPairs, "warp-probe-scale", fmt.Sprintf("%.2f", probeScale))
		if metrics.RetrieverWarpProbeScale != nil {
			metrics.RetrieverWarpProbeScale.WithLabelValues(complexity.String()).Observe(probeScale)
		}
	}
	if candidateMultiplier > 0 && math.Abs(candidateMultiplier-1.0) > 1e-6 {
		mdPairs = append(mdPairs, "warp-candidate-multiplier", fmt.Sprintf("%.2f", candidateMultiplier))
		if metrics.RetrieverWarpCandidateMultiplier != nil {
			metrics.RetrieverWarpCandidateMultiplier.WithLabelValues(complexity.String()).Observe(candidateMultiplier)
		}
	}

	retrieveStart := time.Now()
	retrieveCtx, cancel := s.contextWithRetrievalTimeout(ctx)
	if cancel != nil {
		defer cancel()
	}
	if len(mdPairs) > 0 {
		md := metadata.Pairs(mdPairs...)
		retrieveCtx = metadata.NewOutgoingContext(retrieveCtx, md)
	}
	resp, err := s.Retriever.Retrieve(retrieveCtx, &pb.RetrievalRequest{QueryText: query, TopK: int32(topK)})
	retrieveDuration := time.Since(retrieveStart)
	if err != nil {
		logging.Logger.Sugar().Warnw("warp retrieval failed",
		
			"duration_ms", retrieveDuration.Milliseconds(),
			"error", err,
		)
		return storedDocs, nil, nil, fmt.Errorf("%w after %dms: %w", ErrWarpRetrievalFailed, retrieveDuration.Milliseconds(), err)
	}
	logging.Logger.Sugar().Infow("warp retrieval completed",
		"duration_ms", retrieveDuration.Milliseconds(),
		"docs_found", len(resp.GetResults()),
		"query_length", len(query),
	)
	if energy := resp.GetEnergy(); energy != nil && s.verifyState != nil {
		s.verifyState.observeRetrieval(energy)
	}
	docs := mergeDocuments(storedDocs, resp.GetResults(), topK)
	energy := resp.GetEnergy()

	// Enhance retrieval with latent space evidence gating if latent embeddings are available
	logging.Logger.Sugar().Infow("latent embeddings status",
		"embeddings_available", len(latentEmbeds) > 0,
		"embedding_dims", len(latentEmbeds),
		"docs_available", len(docs),
		"will_apply_evidence_gating", len(latentEmbeds) > 0 && len(docs) > 0,
	)
	if len(latentEmbeds) > 0 && len(docs) > 0 {
		docs = s.applyLatentEvidenceGating(ctx, query, docs, latentEmbeds, topK)
	}
	if allowTranslate && len(docs) == 0 && translate != nil {
		if eng, tErr := translate(query); tErr == nil && eng != query {
			retryCtx, retryCancel := s.contextWithRetrievalTimeout(ctx)
			if len(mdPairs) > 0 {
				md := metadata.Pairs(mdPairs...)
				retryCtx = metadata.NewOutgoingContext(retryCtx, md)
			}
			resp, err = s.Retriever.Retrieve(retryCtx, &pb.RetrievalRequest{QueryText: eng, TopK: int32(topK)})
			if retryCancel != nil {
				retryCancel()
			}
			if err != nil {
				return nil, nil, nil, fmt.Errorf("%w for query '%s' (translated to '%s'): %w", ErrTranslatedRetrievalFailed, query, eng, err)
			}
			metrics.RetrieverTranslations.Inc()
			docs = mergeDocuments(storedDocs, resp.GetResults(), topK)
			energy = resp.GetEnergy()
		} else if tErr != nil {
			logging.Logger.Sugar().Debugw("translation failed, continuing without it", "query", query, "error", tErr)
		}
	}
	// Optional cross-encoder reranking (provider-selectable)
	rerankConfig := strings.TrimSpace(viper.GetString("RERANK_ENABLE"))
	if rerankConfig == "1" && len(docs) > 1 {
		providerValue := strings.TrimSpace(viper.GetString("RERANK_PROVIDER"))
		provider := strings.ToLower(providerValue)
		if provider == "" {
			provider = "overlap"
		}
		switch provider {
		case "llama-server", "llamaserver":
			endpoint := strings.TrimSpace(viper.GetString("LLAMA_RERANK_ENDPOINT"))
			endpoint = strings.TrimRight(endpoint, "/")
			if endpoint == "" {
				// Use viper.SetDefault("LLAMA_SERVER_ENDPOINT", "http://localhost:8081") in config.LoadAll()
				fallback := strings.TrimSpace(viper.GetString("LLAMA_SERVER_ENDPOINT"))
				endpoint = strings.TrimRight(fallback, "/")
			}
			if order, rerr := llamaServerRerank(ctx, endpoint, query, docs, topK); rerr == nil && len(order) == len(docs) {
				reordered := make([]*pb.Document, len(docs))
				for i, idx := range order {
					if idx >= 0 && idx < len(docs) {
						reordered[i] = docs[idx]
					}
				}
				// Fill any nils by original order to be safe
				pos := 0
				for _, d := range docs {
					if !containsDoc(reordered, d) {
						for pos < len(reordered) && reordered[pos] != nil {
							pos++
						}
						if pos < len(reordered) {
							reordered[pos] = d
						}
					}
				}
				docs = reordered
				if topK > 0 && len(docs) > topK {
					docs = docs[:topK]
				}
			} else {
				// Fallback to overlap on error
				docs = overlapRerank(ctx, query, docs, topK)
			}
		default:
			docs = overlapRerank(ctx, query, docs, topK)
		}
	}
	docs, pack := s.augmentWithWebResearch(ctx, query, topK, docs)
	return docs, energy, pack, nil
}

func containsDoc(list []*pb.Document, d *pb.Document) bool {
	for _, x := range list {
		if x == d {
			return true
		}
	}
	return false
}

func overlapRerank(ctx context.Context, query string, docs []*pb.Document, topK int) []*pb.Document {
	type scored struct {
		d *pb.Document
		s float32
	}
	scoredDocs := make([]scored, 0, len(docs))
	ranker := deepresearch.OverlapRanker{}
	for _, d := range docs {
		s, err := ranker.Score(ctx, query, d)
		if err != nil {
			logging.Logger.Sugar().Warnw("overlap ranker failed for doc", "doc_id", d.GetDocId(), "error", err)
			s = 0 // Default to zero score on error
		}
		scoredDocs = append(scoredDocs, scored{d: d, s: s})
	}

	// Track position changes for reranking quality metrics
	improved, degraded, unchanged := 0, 0, 0
	for i := range scoredDocs {
		if i < len(docs) {
			if scoredDocs[i].d == docs[i] {
				unchanged++
			} else {
				// Simple heuristic: higher scored items that moved up = improved
				if scoredDocs[i].s > scoredDocs[0].s*0.8 {
					improved++
				} else {
					degraded++
				}
			}
		}
	}
	RecordRerankingPositionChange(improved, degraded, unchanged)

	sort.Slice(scoredDocs, func(i, j int) bool { return scoredDocs[i].s > scoredDocs[j].s })
	for i := range scoredDocs {
		docs[i] = scoredDocs[i].d
	}
	if topK > 0 && len(docs) > topK {
		docs = docs[:topK]
	}
	return docs
}

func (s *Server) augmentWithWebResearch(ctx context.Context, query string, topK int, docs []*pb.Document) ([]*pb.Document, *webresearch.ContextPack) {
	if s == nil || s.webResearch == nil {
		return docs, nil
	}
	if topK > 0 && len(docs) >= topK {
		return docs, nil
	}
	if statuses := s.webResearch.Health(); len(statuses) > 0 {
		available := false
		for _, st := range statuses {
			if st.Available {
				available = true
				break
			}
		}
		if !available {
			return docs, nil
		}
	}
	pack, err := s.webResearch.Research(ctx, webresearch.QueryRequest{Query: query, TopK: topK, Tier: s.webResearchTier})
	logQuery := truncateQueryForLog(query)
	if err != nil {
		logging.Logger.Sugar().Warnw("webresearch augmentation failed", "query", logQuery, "error", err)
		return docs, nil
	}
	if len(pack.Snippets) == 0 {
		logging.Logger.Sugar().Infow("webresearch returned no snippets", "query", logQuery, "provider", strings.TrimSpace(pack.Provider))
		return docs, nil
	}

	// NEW: Extract and log source information for transparency and debugging
	sourceURLs := make([]string, 0, len(pack.Snippets))
	sourceTitles := make([]string, 0, len(pack.Snippets))
	for _, snippet := range pack.Snippets {
		if snippet.SourceURL != "" {
			sourceURLs = append(sourceURLs, snippet.SourceURL)
		}
		if snippet.Title != "" {
			sourceTitles = append(sourceTitles, snippet.Title)
		}
	}

	// Extract additional metadata for detailed inspection
	snippetScores := make([]float32, 0, len(pack.Snippets))
	snippetLengths := make([]int, 0, len(pack.Snippets))
	for _, snippet := range pack.Snippets {
		snippetScores = append(snippetScores, snippet.Score)
		snippetLengths = append(snippetLengths, len(snippet.Text))
	}

	logging.Logger.Sugar().Infow("webresearch augmentation successful",
		"query", logQuery,
		"provider", strings.TrimSpace(pack.Provider),
		"snippet_count", len(pack.Snippets),
		"source_urls", sourceURLs,
		"source_titles", sourceTitles,
		"snippet_scores", snippetScores,
		"snippet_lengths", snippetLengths,
		"generated_at", pack.GeneratedAt.Format(time.RFC3339),
	)

	// Record retrieval quality metrics for web research
	RecordRetrievalQuality("web_research", len(pack.Snippets), false)

	// Record source distribution for multi-provider analytics
	sourceDistribution := map[string]int{pack.Provider: len(pack.Snippets)}
	UpdateSourceDistribution(sourceDistribution)

	extra := convertWebPackToDocs(pack, len(docs))
	if len(extra) == 0 {
		logging.Logger.Sugar().Warnw("webresearch produced empty conversion", "query", logQuery, "provider", strings.TrimSpace(pack.Provider))
		return docs, nil
	}
	docs = append(docs, extra...)
	if topK > 0 && len(docs) > topK {
		docs = docs[:topK]
	}
	return docs, &pack
}

func truncateQueryForLog(q string) string {
	q = strings.TrimSpace(q)
	if q == "" {
		return q
	}
	const limit = 120
	runes := []rune(q)
	if len(runes) <= limit {
		return q
	}
	return string(runes[:limit]) + "…"
}

func convertWebPackToDocs(pack webresearch.ContextPack, offset int) []*pb.Document {
	limit := len(pack.Snippets)
	if limit == 0 {
		return nil
	}
	result := make([]*pb.Document, 0, limit)
	for i, snippet := range pack.Snippets {
		meta := map[string]any{
			"title":        snippet.Title,
			"url":          snippet.SourceURL,
			"score":        snippet.Score,
			"provider":     pack.Provider,
			"generated_at": pack.GeneratedAt.Format(time.RFC3339),
		}
		if i < len(pack.Citations) {
			cite := pack.Citations[i]
			if cite.URL != "" {
				meta["citation_url"] = cite.URL
			}
			if cite.Title != "" {
				meta["citation_title"] = cite.Title
			}
			if len(cite.Authors) > 0 {
				meta["authors"] = cite.Authors
			}
			if cite.SiteName != "" {
				meta["site_name"] = cite.SiteName
			}
			if cite.PublishedAt != nil {
				meta["published_at"] = cite.PublishedAt.Format(time.RFC3339)
			}
		}
		if len(pack.Notes) > 0 {
			meta["notes"] = pack.Notes
		}
		payload, err := json.Marshal(meta)
		if err != nil {
			payload = []byte("{}")
		}
		result = append(result, &pb.Document{
			DocId:    fmt.Sprintf("web:%d", offset+i),
			Content:  strings.TrimSpace(snippet.Text),
			Metadata: string(payload),
		})
	}
	return result
}

func computeWarpProbeScale(query string, topK int, complexity QueryComplexity) float64 {
	scale := 1.0
	switch complexity {
	case ComplexitySimple:
		scale = 0.85
	case ComplexityMedium:
		scale = 1.0
	case ComplexityComplex:
		scale = 1.25
	default:
		scale = 1.0
	}
	if topK >= 10 {
		scale += 0.05
	}
	if containsHeuristicKeyword(query) {
		scale += 0.08
	}
	return math.Max(0.6, math.Min(scale, 1.5))
}

func computeWarpCandidateMultiplier(query string, topK int, complexity QueryComplexity) float64 {
	mult := 1.0
	switch complexity {
	case ComplexitySimple:
		mult -= 0.1
	case ComplexityComplex:
		mult += 0.2
	}
	if topK >= 8 {
		mult += 0.05
	}
	if containsNumericHint(query) {
		mult += 0.05
	}
	return math.Max(0.75, math.Min(mult, 1.5))
}

func containsHeuristicKeyword(query string) bool {
	lower := strings.ToLower(query)
	keywords := []string{"derive", "analyze", "evaluate", "proof", "algorithm", "architecture", "plan", "reason", "explain"}
	for _, kw := range keywords {
		if strings.Contains(lower, kw) {
			return true
		}
	}
	return false
}

func containsNumericHint(query string) bool {
	for _, r := range query {
		if r >= '0' && r <= '9' {
			return true
		}
	}
	return false
}

func (s *Server) loadStoredWebDocs(ctx context.Context, query string, limit int) []*pb.Document {
	if s == nil || s.webArchive == nil {
		return nil
	}
	docs, err := s.webArchive.Search(ctx, query, limit)
	if err != nil || len(docs) == 0 {
		return nil
	}
	return convertStoredDocs(docs)
}

func convertStoredDocs(docs []webresearch.Document) []*pb.Document {
	out := make([]*pb.Document, 0, len(docs))
	for i, doc := range docs {
		meta := map[string]any{}
		for k, v := range doc.Meta {
			meta[k] = v
		}
		meta["provider"] = doc.SiteName
		payload, err := json.Marshal(meta)
		if err != nil {
			payload = []byte("{}")
		}
		id := doc.URL
		if id == "" {
			id = fmt.Sprintf("web-archive:%d", i)
		}
		out = append(out, &pb.Document{
			DocId:    id,
			Content:  strings.TrimSpace(doc.Content),
			Metadata: string(payload),
		})
	}
	return out
}

func mergeDocuments(stored []*pb.Document, fresh []*pb.Document, topK int) []*pb.Document {
	if len(stored) == 0 {
		return fresh
	}
	seen := make(map[string]struct{}, len(stored)+len(fresh))
	merged := make([]*pb.Document, 0, len(stored)+len(fresh))
	for _, doc := range stored {
		key := documentKey(doc)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		merged = append(merged, doc)
	}
	for _, doc := range fresh {
		key := documentKey(doc)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		merged = append(merged, doc)
	}
	if topK > 0 && len(merged) > topK {
		merged = merged[:topK]
	}
	return merged
}

func documentKey(doc *pb.Document) string {
	id := strings.TrimSpace(doc.GetDocId())
	if id != "" {
		return id
	}
	content := strings.TrimSpace(doc.GetContent())
	if content != "" {
		if len(content) > 64 {
			return content[:64]
		}
		return content
	}
	return fmt.Sprintf("doc-%p", doc)
}

// llamaServerRerank calls a llama.cpp server rerank endpoint and returns a permutation
// of indices representing the reranked order. On error, returns a non-nil error.
func llamaServerRerank(ctx context.Context, baseURL, query string, docs []*pb.Document, topK int) ([]int, error) {
	// Build payload with non-empty texts and remember index mapping
	type item struct {
		idx  int
		text string
	}
	items := make([]item, 0, len(docs))
	for i, d := range docs {
		t := strings.TrimSpace(d.GetContent())
		if t != "" {
			items = append(items, item{idx: i, text: t})
		}
	}
	if len(items) < 2 {
		// not enough content to rerank
		order := make([]int, len(docs))
		for i := range order {
			order[i] = i
		}
		return order, nil
	}
	texts := make([]string, len(items))
	for i, it := range items {
		texts[i] = it.text
	}
	body := map[string]any{
		"query":     query,
		"documents": texts,
	}
	if topK > 0 {
		body["top_n"] = topK
	}
	payload, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/v1/rerank", bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("failed to create rerank HTTP request for URL '%s': %w", baseURL+"/v1/rerank", err)
	}
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to execute rerank HTTP request to '%s': %w", baseURL+"/v1/rerank", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: status code %d", ErrRerankHTTP, resp.StatusCode)
	}

	defer func() {
		// Explicitly log response body for debugging
		if resp.Body != nil {
			body, err := io.ReadAll(resp.Body)
			if err == nil {
				logging.Logger.Sugar().Debugf("Rerank response body: %s", body)
			} else {
				logging.Logger.Sugar().Debugf("Failed to read rerank response body: %v", err)
			}
		}
	}()

	var out struct {
		Results []struct {
			Index          int     `json:"index"`
			RelevanceScore float64 `json:"relevance_score"`
		} `json:"results"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, fmt.Errorf("failed to decode rerank response from '%s': %w", baseURL+"/v1/rerank", err)
	}
	// Build new order: convert ranked indices (relative to texts) back to original doc indices
	order := make([]int, 0, len(docs))
	// If response is empty or not TEI/Jina format, return identity
	if len(out.Results) == 0 {
		for i := range docs {
			order = append(order, i)
		}
		return order, nil
	}
	for _, r := range out.Results {
		if r.Index >= 0 && r.Index < len(items) {
			order = append(order, items[r.Index].idx)
		}
	}
	// append any skipped/empty-content docs in original order
	present := make(map[int]struct{}, len(order))
	for _, idx := range order {
		present[idx] = struct{}{}
	}
	for i := range docs {
		if _, ok := present[i]; !ok {
			order = append(order, i)
		}
	}
	return order, nil
}

func (s *Server) renderPromptFromDocs(prompt string, docs []*pb.Document, opts PromptOptions) string {
	// Optional session summarisation: combine overflow docs into one short summary
	if maxDocs := getIntEnv("SUM_MAX_DOCS", 0); maxDocs > 0 && len(docs) > maxDocs {
		keep := docs[:maxDocs]
		rest := docs[maxDocs:]
		var sb strings.Builder
		budget := getIntEnv("SUM_CHAR_BUDGET", 400)
		for _, d := range rest {
			if budget <= 0 {
				break
			}
			t := strings.TrimSpace(d.GetContent())
			if t == "" {
				continue
			}
			if len(t) > 200 {
				t = t[:200]
			}
			if sb.Len() > 0 {
				sb.WriteString(" ")
			}
			if len(t) > budget {
				t = t[:budget]
			}
			sb.WriteString(t)
			budget -= len(t)
		}
		if sb.Len() > 0 {
			keep = append(keep, &pb.Document{DocId: "summary", Content: "Summary: " + sb.String()})
		}
		docs = keep
	}
	// Optional pyramid ordering: shortest first approximates background → specifics
	pyr := strings.TrimSpace(strings.ToLower(viper.GetString("PYRAMID_CONTEXT"))) == "1"
	sortMode := strings.TrimSpace(strings.ToLower(viper.GetString("CONTEXT_SORT")))
	type elem struct {
		id   string
		text string
	}
	items := make([]elem, 0, len(docs))
	for _, d := range docs {
		t := sanitizeText(strings.TrimSpace(d.GetContent()))
		if t == "" {
			continue
		}
		if focusModeEnabled() {
			sentences := selectFocusSentences(prompt, t)
			if len(sentences) > 0 {
				for idx, sentence := range sentences {
					segmentID := d.GetDocId()
					if segmentID != "" {
						segmentID = fmt.Sprintf("%s#s%d", segmentID, idx+1)
					}
					items = append(items, elem{id: segmentID, text: sentence})
				}
				continue
			}
		}
		items = append(items, elem{id: d.GetDocId(), text: t})
	}
	if pyr || sortMode == "length_asc" {
		sort.SliceStable(items, func(i, j int) bool { return len(items[i].text) < len(items[j].text) })
	}
	// Optional bullet formatting (default off to keep prompts compact and tests stable)
	bullets := strings.TrimSpace(viper.GetString("CONTEXT_BULLETS")) == "1"
	snippets := make([]string, 0, len(items))
	if bullets {
		for _, it := range items {
			if it.id != "" {
				snippets = append(snippets, "- ["+it.id+"] "+it.text)
			} else {
				snippets = append(snippets, "- "+it.text)
			}
		}
	} else {
		for _, it := range items {
			// plain lines without bullets, ignore ids for brevity
			snippets = append(snippets, it.text)
		}
	}
	joined := strings.Join(snippets, "\n")
	tmpl := opts.PromptTemplate
	if tmpl == "" {
		tmpl = viper.GetString("SYSTEM_PROMPT")
	}
	if tmpl == "" {
		tmpl = defaultPromptTemplate
	}
	cleanPrompt := sanitizeText(prompt)
	cleanPrompt = s.Decorators.Apply(cleanPrompt)
	tmpl = strings.ReplaceAll(tmpl, "{context}", joined)
	tmpl = strings.ReplaceAll(tmpl, "{prompt}", cleanPrompt)
	tmpl = strings.ReplaceAll(tmpl, "{question}", cleanPrompt)
	if opts.Role != "" {
		cleanRole := sanitizeText(opts.Role)
		tmpl = strings.ReplaceAll(tmpl, "{role}", cleanRole)
	}
	// Optional reasoning hint / CoT gating
	guidance := strings.TrimSpace(viper.GetString("REASONING_HINT"))
	if max := getIntEnv("COT_MAX_TOKENS", 0); max > 0 {
		if guidance != "" {
			guidance += "\n"
		}
		guidance += fmt.Sprintf("Keep internal reasoning very brief (<= %d tokens) and answer directly unless complexity demands otherwise.", max)
	}
	if extra := strings.TrimSpace(opts.Guidance); extra != "" {
		if guidance != "" {
			guidance += "\n"
		}
		guidance += extra
	}
	if guidance != "" {
		tmpl += "\n\n[GUIDANCE]\n" + guidance
	}
	if opts.Plan != nil && !opts.Plan.Empty() {
		if block := opts.Plan.FormatBlock(); block != "" {
			tmpl += "\n\n" + block
		}
	}
	return tmpl
}

func ctxTopK() int { return config.CTXTopK() }

func selfVerifyEnabled() bool {
	return !envBoolLocal("SELF_VERIFY_DISABLE", false)
}

func selfVerifySyncRetryEnabled() bool {
	// When false (default), the orchestrator will not block the Ask path for a
	// synchronous retry; instead it will run post‑answer verification only.
	// Enable to allow a single blocking retry before returning.
	return envBoolLocal("SELF_VERIFY_SYNC_RETRY", false)
}

func selfVerifyTopK() int {
	return getIntEnv("SELF_VERIFY_TOPK", 3)
}

func selfVerifyMinResults() int {
	v := getIntEnv("SELF_VERIFY_MIN_RESULTS", 1)
	if v < 1 {
		v = 1
	}
	return v
}

func focusModeEnabled() bool {
	val := strings.TrimSpace(strings.ToLower(configString("FOCUS_MODE_SENTENCES")))
	if val == "" {
		val = strings.TrimSpace(strings.ToLower(configString("FOCUS_MODE")))
	}
	switch val {
	case "1", "true", "t", "on", "sentences", "focus", "enabled":
		return true
	default:
		return false
	}
}

func focusModeSentenceLimit() int {
	limit := getIntEnv("FOCUS_MODE_MAX_SENTENCES", 3)
	if limit <= 0 {
		return 0
	}
	if limit > 8 {
		return 8
	}
	return limit
}

func selectFocusSentences(query, text string) []string {
	limit := focusModeSentenceLimit()
	if limit == 0 {
		return nil
	}
	candidates := focusSentenceCandidates(focusModeTokens(query), text)
	if len(candidates) == 0 {
		return nil
	}
	if len(candidates) > limit {
		candidates = candidates[:limit]
	}
	sort.SliceStable(candidates, func(i, j int) bool { return candidates[i].idx < candidates[j].idx })
	out := make([]string, 0, len(candidates))
	for _, c := range candidates {
		out = append(out, c.text)
	}
	return out
}

func focusModeTokens(query string) []string {
	lower := strings.ToLower(sanitizeText(strings.TrimSpace(query)))
	parts := strings.Fields(lower)
	tokens := make([]string, 0, len(parts))
	seen := make(map[string]struct{}, len(parts))
	for _, p := range parts {
		if len(p) < 4 {
			continue
		}
		if _, ok := seen[p]; ok {
			continue
		}
		seen[p] = struct{}{}
		tokens = append(tokens, p)
	}
	return tokens
}

const defaultPromptTemplate = "You are Fluxibri, the in-house assistant for Fluxibri employees. Base answers strictly on the provided context; if the context does not contain the information, respond that it is unavailable. Use a concise, professional tone and include inline citations like [doc-id] referencing the documents you rely on.\n\n[CONTEXT]\n{context}\n\n[QUESTION]\n{prompt}"

// PromptOptions configure how assemblePrompt combines text snippets.
// PromptTemplate may contain the placeholders {context} and {prompt}.
// When empty, the SYSTEM_PROMPT environment variable is consulted and
// finally the defaultPromptTemplate fills in any remaining gaps.
type PromptOptions struct {
	PromptTemplate string
	Role           string
	Plan           *PromptPlan
	Guidance       string
	Variant        string
}

func (s *Server) assemblePrompt(ctx context.Context, prompt string, doTranslate bool, opts PromptOptions) string {
	preparedPrompt, plan := s.preprocessPrompt(ctx, prompt, opts.Role)
	docs, _, _, err := s.retrieveDocumentsWithLatent(ctx, preparedPrompt, ctxTopK(), doTranslate, nil)
	if err != nil {
		logging.Logger.Sugar().Errorf("retriever error: %v", err)
	}
	// Optional reranking step before rendering
	if strings.TrimSpace(viper.GetString("RERANK_ENABLE")) == "1" && len(docs) > 1 {
		provider := strings.TrimSpace(viper.GetString("RERANK_PROVIDER"))
		docs = s.rerankDocs(ctx, provider, preparedPrompt, docs)
	}
	return s.renderPromptFromDocs(preparedPrompt, docs, PromptOptions{
		PromptTemplate: opts.PromptTemplate,
		Role:           opts.Role,
		Plan:           plan,
		Guidance:       opts.Guidance,
		Variant:        opts.Variant,
	})
}

func (s *Server) selfVerify(sessionID, answer, variant, role string) {
	if s == nil || s.sessionMem == nil {
		return
	}
	answer = strings.TrimSpace(answer)
	if answer == "" {
		return
	}
	// Compute embedding for the answer to power latent-aware verification retrieval
	var latentEmbeds32 []float32
	if emb, errSel := embedding.SelectEmbedder(); errSel == nil && emb != nil && emb.Embed != nil {
		if vec64, eerr := emb.Embed(answer); eerr == nil && len(vec64) > 0 {
			latentEmbeds32 = make([]float32, len(vec64))
			for i, v := range vec64 {
				latentEmbeds32[i] = float32(v)
			}
		}
	}
	docs, _, _, err := s.retrieveDocumentsWithLatent(context.Background(), answer, selfVerifyTopK(), false, latentEmbeds32)
	if err != nil {
		logging.Logger.Sugar().Debugw("self-verify retrieval failed", "session_id", sessionID, "error", err)
		s.recordVerificationFeedback(variant, role, 0)
		return
	}
	count := len(docs)
	s.recordVerificationFeedback(variant, role, count)
	if count == 0 {
		return
	}
	s.sessionMem.storeVerification(context.Background(), sessionID, answer, docs)
}

func (s *Server) appendLatentAnswer(ctx context.Context, sessionID, answer string, confidence float64, tier, escalateReason string, escalated bool) {
	if s == nil || s.LatentConn == nil {
		return
	}
	answer = strings.TrimSpace(answer)
	if answer == "" || strings.TrimSpace(sessionID) == "" {
		return
	}
	panelClient := latentpanelpb.NewLatentPanelOpsClient(s.LatentConn)
	exportCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	exportResp, err := panelClient.Export(exportCtx, &latentpanelpb.ExportRequest{
		SessionId:       sessionID,
		IncludeMetadata: true,
	})
	if err != nil {
		logging.Logger.Sugar().Debugw("latent panel export failed", "session_id", sessionID, "error", err)
		return
	}
	dim := int(exportResp.GetMetadata().GetDims())
	if dim <= 0 && len(exportResp.GetVectors()) > 0 {
		dim = len(exportResp.GetVectors()[0].GetValues())
	}
	if dim <= 0 {
		dim = 256
	}
	vector, provider, embedErr := embedAnswerForPanel(answer, dim)
	if len(vector) != dim {
		logging.Logger.Sugar().Debugw("latent answer vector dimension mismatch", "session_id", sessionID, "expected", dim, "actual", len(vector))
		return
	}
	metadata := map[string]string{
		"source":     "answer",
		"score":      fmt.Sprintf("%.4f", confidence),
		"confidence": fmt.Sprintf("%.4f", confidence),
		"tier":       tier,
		"embedder":   provider,
	}
	if escalated {
		metadata["fallback_used"] = "1"
	}
	if escalateReason != "" {
		metadata["fallback_detail"] = escalateReason
	}
	if embedErr != nil {
		metadata["embed_error"] = embedErr.Error()
	}
	buildCtx, cancelBuild := context.WithTimeout(ctx, 2*time.Second)
	defer cancelBuild()
	_, err = panelClient.BuildPanel(buildCtx, &latentpanelpb.BuildPanelRequest{
		SessionId: sessionID,
		Mode:      latentpanelpb.BuildMode_BUILD_MODE_APPEND,
		Vectors: []*latentpanelpb.Vector{
			{
				Values:   vector,
				Metadata: metadata,
			},
		},
	})
	if err != nil {
		logging.Logger.Sugar().Debugw("latent answer append failed", "session_id", sessionID, "error", err)
	}
}

func embedAnswerForPanel(answer string, dim int) ([]float32, string, error) {
	if dim <= 0 {
		dim = 256
	}
	embedder, err := embedding.SelectEmbedder()
	if err != nil {
		return latent.SimpleTextEmbedding(answer, dim), "simple", fmt.Errorf("failed to select embedder: %w", err)
	}
	if embedder != nil && embedder.Embed != nil {
		vec64, embedErr := embedder.Embed(answer)
		if embedErr == nil && len(vec64) > 0 {
			converted := make([]float32, len(vec64))
			for i, v := range vec64 {
				converted[i] = float32(v)
			}
			if len(converted) != dim {
				projected, projErr := latent.ProjectVectors([][]float32{converted}, dim)
				if projErr == nil && len(projected) == 1 && len(projected[0]) == dim {
					converted = projected[0]
				} else {
					return latent.SimpleTextEmbedding(answer, dim), "simple", fmt.Errorf("failed to project embedding from dim %d to %d: %w", len(converted), dim, projErr)
				}
			}
			if len(converted) > dim {
				converted = converted[:dim]
			} else if len(converted) < dim {
				padded := make([]float32, dim)
				copy(padded, converted)
				converted = padded
			}
			return converted, "embedder", nil
		}
		return latent.SimpleTextEmbedding(answer, dim), "simple", fmt.Errorf("failed to embed answer text (length %d): %w", len(answer), embedErr)
	}
	return latent.SimpleTextEmbedding(answer, dim), "simple", nil
}

// applyLatentEvidenceGating applies latent space evidence gating to filter documents
func (s *Server) applyLatentEvidenceGating(ctx context.Context, query string, docs []*pb.Document, latentEmbeds []float32, topK int) []*pb.Document {
	if len(latentEmbeds) == 0 || len(docs) == 0 {
		return docs
	}

	logging.Logger.Sugar().Infow("🔮 evidence gating started (semantic similarity)",
		"input_docs", len(docs),
		"topK", topK,
		"embed_dims", len(latentEmbeds),
		"query_length", len(query),
	)

	// Compute embeddings for each document
	// In production, these should be pre-computed and stored in Warp-Core
	// For now, embed on-the-fly using the same embedder as query
	emb, errSel := embedding.SelectEmbedder()
	if errSel != nil || emb == nil || emb.Embed == nil {
		logging.Logger.Sugar().Warnw("no embedder available for evidence gating, using original docs",
			"error", errSel,
		)
		return docs
	}

	// Structure to hold document + similarity score
	type docScore struct {
		doc        *pb.Document
		similarity float64
	}

	scoredDocs := make([]docScore, 0, len(docs))

	for _, doc := range docs {
		content := strings.TrimSpace(doc.GetContent())
		if content == "" {
			continue
		}

		// Embed document content
		docEmbed64, eerr := emb.Embed(content)
		if eerr != nil {
			logging.Logger.Sugar().Debugw("failed to embed document, skipping",
				"doc_id", doc.GetDocId(),
				"error", eerr,
			)
			continue
		}

		// Convert to float32 for similarity computation
		docEmbed32 := make([]float32, len(docEmbed64))
		for i, v := range docEmbed64 {
			docEmbed32[i] = float32(v)
		}

		// Compute cosine similarity between query latent embedding and document embedding
		similarity, simErr := CosineSimilarity(latentEmbeds, docEmbed32)
		if simErr != nil {
			logging.Logger.Sugar().Debugw("failed to compute similarity, skipping doc",
				"doc_id", doc.GetDocId(),
				"error", simErr,
			)
			continue
		}

		scoredDocs = append(scoredDocs, docScore{
			doc:        doc,
			similarity: similarity,
		})

		logging.Logger.Sugar().Debugw("doc scored",
			"doc_id", doc.GetDocId(),
			"similarity", similarity,
		)
	}

	// Sort by similarity (descending)
	sort.Slice(scoredDocs, func(i, j int) bool {
		return scoredDocs[i].similarity > scoredDocs[j].similarity
	})

	// Filter by threshold: keep documents with similarity > 0.5
	// Research basis: "Graph-based RAG Enhancement" (June 2025) suggests 0.5-0.6 threshold
	// for semantic similarity filtering in retrieval-augmented systems
	const similarityThreshold = 0.5

	gatedDocs := make([]*pb.Document, 0, len(scoredDocs))
	for _, ds := range scoredDocs {
		if ds.similarity >= similarityThreshold {
			gatedDocs = append(gatedDocs, ds.doc)
		}
	}

	if len(gatedDocs) == 0 {
		// If no documents pass threshold, take top-scoring documents anyway
		// to avoid empty results (fallback to top 3 or all if fewer)
		fallbackCount := 3
		if len(scoredDocs) < fallbackCount {
			fallbackCount = len(scoredDocs)
		}
		for i := 0; i < fallbackCount && i < len(scoredDocs); i++ {
			gatedDocs = append(gatedDocs, scoredDocs[i].doc)
		}
		logging.Logger.Sugar().Warnw("no documents passed similarity threshold, using top fallback",
			"input_docs", len(docs),
			"threshold", similarityThreshold,
			"fallback_count", len(gatedDocs),
		)
	}

	// Limit to topK if specified
	if topK > 0 && len(gatedDocs) > topK {
		gatedDocs = gatedDocs[:topK]
	}

	// Compute statistics for logging
	var avgSimilarity, maxSimilarity, minSimilarity float64
	if len(scoredDocs) > 0 {
		maxSimilarity = scoredDocs[0].similarity
		minSimilarity = scoredDocs[len(scoredDocs)-1].similarity
		var sum float64
		for _, ds := range scoredDocs {
			sum += ds.similarity
		}
		avgSimilarity = sum / float64(len(scoredDocs))
	}

	logging.Logger.Sugar().Infow("🔮 evidence gating completed",
		"original_docs", len(docs),
		"scored_docs", len(scoredDocs),
		"gated_docs", len(gatedDocs),
		"filtered_out", len(docs)-len(gatedDocs),
		"avg_similarity", avgSimilarity,
		"max_similarity", maxSimilarity,
		"min_similarity", minSimilarity,
		"threshold", similarityThreshold,
	)

	return gatedDocs
}

func (s *Server) enforceVerification(ctx context.Context, preparedQuery string, plan *PromptPlan, variant promptVariant, workerRole, backend string, docs []*pb.Document, answer string) (string, []*pb.Document, bool, string) {
	trimmed := strings.TrimSpace(answer)
	if !selfVerifyEnabled() || !selfVerifySyncRetryEnabled() {
		return trimmed, docs, false, variant.Name
	}
	// Embed the candidate answer for verification retrieval
	var latentEmbeds32 []float32
	if emb, errSel := embedding.SelectEmbedder(); errSel == nil && emb != nil && emb.Embed != nil {
		if vec64, eerr := emb.Embed(trimmed); eerr == nil && len(vec64) > 0 {
			latentEmbeds32 = make([]float32, len(vec64))
			for i, v := range vec64 {
				latentEmbeds32[i] = float32(v)
			}
		}
	}
	vDocs, _, _, err := s.retrieveDocumentsWithLatent(ctx, trimmed, selfVerifyTopK(), false, latentEmbeds32)
	if err != nil {
		logging.Logger.Sugar().Debugw("self-verify sync retrieval failed", "error", err)
		return trimmed, docs, false, variant.Name
	}
	combined := mergeVerificationDocuments(docs, vDocs)
	if !shouldRetryVerification(docs, vDocs) {
		return trimmed, combined, false, variant.Name
	}
	if ctx.Err() != nil {
		return trimmed, combined, false, variant.Name
	}
	if deadline, ok := ctx.Deadline(); ok {
		if remaining := time.Until(deadline); remaining <= 2*time.Second {
			logging.Logger.Sugar().Debugw("self-verify retry skipped (deadline)", "remaining_ms", remaining.Milliseconds())
			return trimmed, combined, false, variant.Name
		}
	}
	if plan != nil {
		plan.criticApplied = true
		plan.CriticNotes = append(plan.CriticNotes, "Critic detected insufficient evidence; retrying once with refreshed documents.")
		plan.Confidence = clampFloat64(plan.Confidence * 0.5)
		plan.StopReason = "critic-feedback"
		if len(vDocs) == 0 {
			plan.Escalate = true
		}
	}
	retryGuidance := strings.TrimSpace(variant.Guidance)
	if retryGuidance != "" {
		retryGuidance += "\n"
	}
	retryGuidance += "Re-evaluate the question with the refreshed documents and cite document IDs inline in the final answer."
	retryVariant := variant.Name
	if retryVariant == "" {
		retryVariant = "default"
	}
	prompt := s.renderPromptFromDocs(preparedQuery, combined, PromptOptions{Plan: plan, Guidance: retryGuidance, Variant: retryVariant + "_retry"})
	retryID := uuid.NewString()
	retryJob := job{
		JobID:         retryID,
		Prompt:        prompt,
		Timeout:       int(s.JobTimeout.Seconds()),
		PreferBackend: backend,
		Role:          workerRole,
		Attempts:      1,
	}
	if temp := variant.Temperature; temp > 0 {
		retryJob.Temperature = temp
	}
	metrics.PlannerCriticRevisions.WithLabelValues(workerRole).Inc()
	if len(variant.Adapters) > 0 {
		retryJob.Adapters = append([]string(nil), variant.Adapters...)
	}
	node := s.SelectWorker(workerRole, backend)
	if plan != nil && plan.Escalate {
		// Prefer warm big-tier nodes when escalating.
		node = s.selectWarmBigNode(backend)
	}
	queue, err := s.enqueueJob(ctx, retryJob, node)
	if err != nil {
		logging.Logger.Sugar().Warnw("self-verify retry enqueue failed", "job_id", retryID, "error", err)
		return trimmed, combined, false, variant.Name
	}
	logging.Logger.Sugar().Infow("self-verify retry enqueued",
		"job_id", retryID,
		"queue", queue,
		"node", node,
	)
	cRetry, cancel := context.WithTimeout(ctx, s.JobTimeout)
	defer cancel()
	newAnswer, err := s.awaitJobResult(cRetry, retryID)
	if err != nil {
		logging.Logger.Sugar().Warnw("self-verify retry failed", "job_id", retryID, "error", err)
		return trimmed, combined, false, variant.Name
	}
	newAnswer = strings.TrimSpace(newAnswer)
	if newAnswer == "" {
		logging.Logger.Sugar().Warnw("self-verify retry returned empty answer", "job_id", retryID)
		return trimmed, combined, false, variant.Name
	}
	if newAnswer == trimmed {
		logging.Logger.Sugar().Debugw("self-verify retry yielded no change", "job_id", retryID)
		return trimmed, combined, false, variant.Name
	}
	logging.Logger.Sugar().Infow("self-verify retry completed", "job_id", retryID, "node", node)
	return newAnswer, combined, true, retryVariant + "_retry"
}

func shouldRetryVerification(baseDocs, verifyDocs []*pb.Document) bool {
	threshold := selfVerifyMinResults()
	if threshold < 1 {
		threshold = 1
	}
	if len(verifyDocs) < threshold {
		return true
	}
	return countDocOverlap(baseDocs, verifyDocs) == 0
}

func mergeVerificationDocuments(primary, additional []*pb.Document) []*pb.Document {
	if len(primary) == 0 && len(additional) == 0 {
		return nil
	}
	out := make([]*pb.Document, 0, len(primary)+len(additional))
	seen := make(map[string]struct{})
	for _, d := range primary {
		clone := cloneDocument(d)
		if clone == nil {
			continue
		}
		if key := normalizedDocumentKey(clone); key != "" {
			seen[key] = struct{}{}
		}
		out = append(out, clone)
	}
	for _, d := range additional {
		clone := cloneDocument(d)
		if clone == nil {
			continue
		}
		key := normalizedDocumentKey(clone)
		if key != "" {
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
		}
		clone = addMetadataTag(clone, "source", "verification")
		out = append(out, clone)
	}
	return out
}

func countDocOverlap(a, b []*pb.Document) int {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	set := make(map[string]struct{}, len(a))
	for _, d := range a {
		if key := normalizedDocumentKey(d); key != "" {
			set[key] = struct{}{}
		}
	}
	var overlap int
	for _, d := range b {
		if key := normalizedDocumentKey(d); key != "" {
			if _, ok := set[key]; ok {
				overlap++
			}
		}
	}
	return overlap
}

func summarizeDocuments(docs []*pb.Document) (count int, totalChars int) {
	for _, d := range docs {
		if d == nil {
			continue
		}
		text := strings.TrimSpace(d.GetContent())
		if text == "" {
			continue
		}
		count++
		totalChars += len(text)
	}
	return count, totalChars
}

func estimateTokens(chars int) int {
	if chars <= 0 {
		return 0
	}
	tokens := chars / 4
	if tokens <= 0 {
		tokens = 1
	}
	return tokens
}

func normalizedDocumentKey(d *pb.Document) string {
	if d == nil {
		return ""
	}
	id := strings.ToLower(strings.TrimSpace(d.GetDocId()))
	if id != "" {
		return id
	}
	content := strings.TrimSpace(d.GetContent())
	if content == "" {
		return ""
	}
	if len(content) > 64 {
		content = content[:64]
	}
	return strings.ToLower(content)
}

func cloneDocument(d *pb.Document) *pb.Document {
	if d == nil {
		return nil
	}
	return &pb.Document{
		DocId:    d.GetDocId(),
		Content:  d.GetContent(),
		Metadata: d.GetMetadata(),
	}
}

func addMetadataTag(d *pb.Document, key, value string) *pb.Document {
	if d == nil {
		return nil
	}
	tag := fmt.Sprintf("%s=%s", key, value)
	existing := strings.Split(d.GetMetadata(), ",")
	lowerTag := strings.ToLower(strings.TrimSpace(tag))
	trimmed := make([]string, 0, len(existing)+1)
	for _, part := range existing {
		p := strings.TrimSpace(part)
		if p == "" {
			continue
		}
		trimmed = append(trimmed, p)
		if strings.ToLower(p) == lowerTag {
			d.Metadata = strings.Join(trimmed, ",")
			return d
		}
	}
	trimmed = append(trimmed, tag)
	d.Metadata = strings.Join(trimmed, ",")
	return d
}

func extractDocIDs(docs []*pb.Document) []string {
	if len(docs) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(docs))
	out := make([]string, 0, len(docs))
	for _, d := range docs {
		id := strings.TrimSpace(d.GetDocId())
		if id == "" {
			continue
		}
		key := strings.ToLower(id)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, id)
	}
	return out
}

func ensureInlineDocIDs(answer string, docIDs []string) string {
	trimmed := strings.TrimSpace(answer)
	if trimmed == "" || len(docIDs) == 0 {
		return trimmed
	}
	result := trimmed
	lower := strings.ToLower(result)
	for _, id := range docIDs {
		clean := strings.TrimSpace(id)
		if clean == "" {
			continue
		}
		normalized := strings.ToLower(clean)
		if strings.Contains(lower, normalized) {
			continue
		}
		result += " [" + clean + "]"
		lower = strings.ToLower(result)
	}
	return result
}

func appendSources(answer string, docIDs []string) string {
	trimmed := strings.TrimSpace(answer)
	if len(docIDs) == 0 {
		return trimmed
	}
	lower := strings.ToLower(trimmed)
	if strings.Contains(lower, "sources:") {
		return trimmed
	}

	// Enhanced source display with URLs for web research documents
	sourceParts := make([]string, 0, len(docIDs))
	for _, docID := range docIDs {
		if strings.HasPrefix(docID, "web:") {
			// For web research documents, try to show the actual URL
			sourceParts = append(sourceParts, fmt.Sprintf("[%s]", docID))
		} else {
			sourceParts = append(sourceParts, fmt.Sprintf("[%s]", docID))
		}
	}

	return trimmed + "\n\nSources: " + strings.Join(sourceParts, ", ")
}

// appendSourcesWithURLs creates enhanced source display that includes actual URLs from web research metadata
func appendSourcesWithURLs(answer string, docIDs []string, docs []*pb.Document) string {
	trimmed := strings.TrimSpace(answer)
	if len(docIDs) == 0 {
		return trimmed
	}

	// Remove any LLM-generated "Sources:" line with malformed metadata
	// We'll replace it with properly formatted sources
	lower := strings.ToLower(trimmed)
	if idx := strings.Index(lower, "\nsources:"); idx >= 0 {
		// Remove everything from "\nSources:" onwards
		trimmed = strings.TrimSpace(trimmed[:idx])
	} else if strings.HasPrefix(lower, "sources:") {
		// Edge case: "Sources:" is at the very beginning
		trimmed = ""
	}

	// Extract URLs from web research documents
	urlMap := extractWebResearchURLs(docs)

	// Build metadata map from all documents
	metadataMap := make(map[string]string)
	for _, doc := range docs {
		if doc != nil && doc.DocId != "" && doc.Metadata != "" {
			metadataMap[doc.DocId] = doc.Metadata
		}
	}

	// Enhanced source display with URLs for web research documents and titles for warp-core docs
	sourceParts := make([]string, 0, len(docIDs))
	for _, docID := range docIDs {
		if strings.HasPrefix(docID, "web:") {
			// For web research documents, show the actual URL if available
			if url, exists := urlMap[docID]; exists && url != "" {
				// Show both the ID and the URL for transparency
				sourceParts = append(sourceParts, fmt.Sprintf("[%s: %s]", docID, url))
			} else {
				sourceParts = append(sourceParts, fmt.Sprintf("[%s]", docID))
			}
		} else {
			// For warp-core documents, use metadata (human-readable title) if available
			if metadata, exists := metadataMap[docID]; exists && metadata != "" {
				sourceParts = append(sourceParts, fmt.Sprintf("[%s]", metadata))
			} else {
				sourceParts = append(sourceParts, fmt.Sprintf("[%s]", docID))
			}
		}
	}

	return trimmed + "\n\nSources: " + strings.Join(sourceParts, ", ")
}

// extractWebResearchURLs extracts actual URLs from web research document metadata
func extractWebResearchURLs(docs []*pb.Document) map[string]string {
	urlMap := make(map[string]string)
	for _, doc := range docs {
		docID := strings.TrimSpace(doc.GetDocId())
		if !strings.HasPrefix(docID, "web:") {
			continue
		}

		metadata := strings.TrimSpace(doc.GetMetadata())
		if metadata == "" || metadata == "{}" {
			continue
		}

		// Parse the metadata JSON to extract URLs
		var meta map[string]any
		if err := json.Unmarshal([]byte(metadata), &meta); err != nil {
			continue
		}

		// Try different URL fields that might be in the metadata
		var url string
		if citationURL, ok := meta["citation_url"].(string); ok && citationURL != "" {
			url = citationURL
		} else if sourceURL, ok := meta["url"].(string); ok && sourceURL != "" {
			url = sourceURL
		}

		if url != "" {
			urlMap[docID] = url
		}
	}
	return urlMap
}

func (s *Server) recordVerificationFeedback(variant, role string, documents int) {
	if variant == "" {
		variant = "default"
	}
	if documents < 0 {
		documents = 0
	}
	metrics.SelfVerifyDocs.WithLabelValues(variant).Observe(float64(documents))
	if s.verifyState != nil {
		s.verifyState.record(documents)
	}
	if s.promptTuner != nil {
		s.promptTuner.Record(role, variant, promptFeedback{Docs: documents})
	}
}

func (s *Server) preprocessPrompt(ctx context.Context, prompt, role string) (string, *PromptPlan) {
	trimmed := strings.TrimSpace(prompt)
	if trimmed == "" {
		return trimmed, nil
	}
	if s == nil {
		return trimmed, nil
	}
	var plan *PromptPlan
	if s.planner != nil && s.planner.Enabled() {
		crafted, trace := s.planner.Draft(ctx, trimmed, role)
		plan = &crafted
		logging.Logger.Sugar().Debugw("planner draft", "role", trace.Role, "steps", trace.Steps, "hints", trace.Hints, "added_hints", trace.AddedHints, "preview_sources", trace.PreviewSources, "duration_ms", trace.Duration.Milliseconds(), "errored", trace.Errored)
	} else if s.Preprocessor != nil && s.Preprocessor.Enabled() {
		crafted := s.Preprocessor.Plan(trimmed, role)
		plan = &crafted
	}
	if plan == nil {
		return trimmed, nil
	}
	canonical := strings.TrimSpace(plan.CanonicalQuestion)
	if canonical == "" {
		canonical = trimmed
	}
	canonical = sanitizeText(canonical)
	if len(canonical) == 0 {
		canonical = trimmed
	}
	plan.CanonicalQuestion = canonical
	return canonical, plan
}

// rerankDocs reranks documents based on the configured provider.
func (s *Server) rerankDocs(ctx context.Context, provider, query string, docs []*pb.Document) []*pb.Document {
	if provider == "" {
		provider = "overlap"
	}
	topK := ctxTopK()
	startTime := time.Now()

	switch provider {
	case "llama-server", "llamaserver":
		endpoint := strings.TrimRight(strings.TrimSpace(viper.GetString("LLAMA_RERANK_ENDPOINT")), "/")
		if endpoint == "" {
			endpoint = strings.TrimRight(strings.TrimSpace(viper.GetString("LLAMA_SERVER_ENDPOINT")), "/")
		}
		if order, rerr := llamaServerRerank(ctx, endpoint, query, docs, topK); rerr == nil && len(order) == len(docs) {
			reordered := make([]*pb.Document, len(docs))

			// Track if top-1 document changed
			top1Changed := len(docs) > 0 && order[0] != 0

			for i, idx := range order {
				if idx >= 0 && idx < len(docs) {
					reordered[i] = docs[idx]
				}
			}
			// Fill any nils by original order to be safe
			pos := 0
			for _, d := range docs {
				if !containsDoc(reordered, d) {
					for pos < len(reordered) && reordered[pos] != nil {
						pos++
					}
					if pos < len(reordered) {
						reordered[pos] = d
					}
				}
			}
			docs = reordered
			if topK > 0 && len(docs) > topK {
				docs = docs[:topK]
			}

			// Record reranking metrics
			duration := time.Since(startTime)
			RecordReranking("llama-server", duration, top1Changed)
		} else {
			// Fallback to overlap on error
			logging.Logger.Sugar().Warnf("llama-server rerank failed, falling back to overlap: %v", rerr)
			docs = overlapRerank(ctx, query, docs, topK)

			// Record failed reranking attempt
			duration := time.Since(startTime)
			RecordReranking("llama-server-fallback", duration, false)
		}
	default:
		docs = overlapRerank(ctx, query, docs, topK)

		// Record overlap reranking
		duration := time.Since(startTime)
		RecordReranking("overlap", duration, false)
	}
	return docs
}

func (s *Server) SelectWorker(role, backend string) string {
	selectionStart := time.Now()

	// In performance mode, default to 'big' tier if no role is specified.
	originalRole := role
	if role == "" && s.currentMode() == "performance" {
		role = "big"
	}

	hwInfo := s.hardwareInfo()
	var req scheduler.JobRequirements

	switch role {
	case "micro":
		req = scheduler.JobRequirements{
			MinCores:     1,
			MinMemoryGB:  2,
			RequiresGPU:  false,
			AllowedTiers: []string{"micro"},
		}
	case "small":
		req = scheduler.JobRequirements{
			MinCores:     4,
			MinMemoryGB:  8,
			RequiresGPU:  false, // TODO: Restore to true after fixing GPU detection in workers
			AllowedTiers: []string{"small", "big"},
		}
	case "big":
		req = scheduler.JobRequirements{
			MinCores:     8,
			MinMemoryGB:  16,
			RequiresGPU:  false, // TODO: Restore to true after fixing GPU detection in workers
			AllowedTiers: []string{"big"},
		}
	default:
		// Default to small requirements if role is unknown
		req = scheduler.JobRequirements{
			MinCores:     4,
			MinMemoryGB:  8,
			RequiresGPU:  false,
			AllowedTiers: []string{"small", "big", "micro"},
		}
	}

	// ========================================================================
	// 📊 DEEP INSIGHTS: Worker Selection Analysis
	// ========================================================================
	logging.Logger.Sugar().Infow("🎯 [WORKER_SELECTION_START] Selecting worker for job",
		"requested_role", originalRole,
		"effective_role", role,
		"backend_preference", backend,
		"performance_mode", s.currentMode(),
		"requirements", fmt.Sprintf("cores=%d mem=%dGB gpu=%v tiers=%v",
			req.MinCores, req.MinMemoryGB, req.RequiresGPU, req.AllowedTiers),
	)

	// The 'backend' parameter could be used to set PreferredModels in the future.
	// For now, we'll just log it.
	node, err := scheduler.SelectNode(s.Registry, hwInfo, req)
	selectionDuration := time.Since(selectionStart)

	if err != nil {
		logging.Logger.Sugar().Warnw("⚠️ [WORKER_SELECTION_FAILED] Scheduler failed to select node, falling back",
			"requested_role", role,
			"error", err,
			"error_type", fmt.Sprintf("%T", err),
			"fallback_strategy", "simple_role_based_name",
			"elapsed_ms", selectionDuration.Milliseconds(),
		)

		// Fallback to simple role-based worker name
		if role == "big" {
			// If big is requested and fails, try small as a fallback			logging.Logger.Sugar().Infof("Scheduler failed for 'big' tier, attempting fallback to 'small' tier.")
			req.AllowedTiers = []string{"small"}
			node, err = scheduler.SelectNode(s.Registry, hwInfo, req)
			if err != nil {
				logging.Logger.Sugar().Warnf("fallback to 'small' tier also failed: %v. Using default worker name.", err)
				return "worker_small"
			}
		} else {
			switch role {
			case "micro":
				return "worker_micro"
			case "big":
				return "worker_big"
			default:
				return "worker_small"
			}
		}
	}

	logging.Logger.Sugar().Infow("✅ [WORKER_SELECTION_SUCCESS] Node selected by scheduler",
		"selected_node", node,
		"requested_role", role,
		"elapsed_ms", selectionDuration.Milliseconds(),
		"selection_method", "scheduler",
	)
	return node
}

// selectWarmBigNode selects a warm node from the 'big' tier.
func (s *Server) selectWarmBigNode(backend string) string {
	hwInfo := s.hardwareInfo()
	req := scheduler.JobRequirements{
		MinCores:         8,
		MinMemoryGB:      16,
		RequiresGPU:      true,
		AllowedTiers:     []string{"big"},
		RequireWarmCache: true,
	}

	logging.Logger.Sugar().Infof("Selecting warm big node for backend preference '%s'", backend)

	node, err := scheduler.SelectNode(s.Registry, hwInfo, req)
	if err != nil {
		logging.Logger.Sugar().Warnf("failed to select a warm big node: %v. Falling back to default big worker.", err)
		return "worker_big"
	}

	logging.Logger.Sugar().Infof("Scheduler selected warm big node '%s'", node)
	return node
}

// awaitJobResult waits for a job result to be published on its Redis channel.
func (s *Server) awaitJobResult(ctx context.Context, jobID string) (string, error) {
	resultKey := fmt.Sprintf("result:%s", jobID)
	logging.Logger.Sugar().Infow("📥 [AWAIT_RESULT_START] Waiting for job result",
		"job_id", jobID,
		"result_key", resultKey,
		"timeout", fmt.Sprintf("%v", ctx.Err()),
	)

	attempts := 0
	for {
		attempts++
		if ctx.Err() != nil {
			logging.Logger.Sugar().Errorw("❌ [AWAIT_RESULT_TIMEOUT] Context cancelled/deadline exceeded",
				"job_id", jobID,
				"result_key", resultKey,
				"attempts", attempts,
				"error", ctx.Err().Error(),
			)
			return "", fmt.Errorf("timed out waiting for result for job %s: %w", jobID, ctx.Err())
		}

		logging.Logger.Sugar().Debugw("🔍 [AWAIT_RESULT_POLL] Calling BLPop",
			"job_id", jobID,
			"result_key", resultKey,
			"attempt", attempts,
			"timeout", "1s",
		)

		res, err := s.RDB.BLPop(ctx, 0, resultKey).Result()
		if err != nil {
			if errors.Is(err, fluxredis.ErrNil) {
				// This case can happen if the context is canceled while waiting.
				// The outer loop will handle the context error.
				return "", context.Canceled
			}
			return "", fmt.Errorf("failed to pop result from redis for job '%s': %w", jobID, err)
		}
		if len(res) < 2 {
			logging.Logger.Sugar().Warnw("⚠️ [AWAIT_RESULT_MALFORMED] BLPop returned invalid response",
				"job_id", jobID,
				"result_key", resultKey,
				"response_length", len(res),
				"response", res,
			)
			continue
		}
		logging.Logger.Sugar().Infow("✅ [AWAIT_RESULT_SUCCESS] Received job result",
			"job_id", jobID,
			"result_key", resultKey,
			"attempts", attempts,
			"result_length", len(res[1]),
		)
		return res[1], nil
	}
}

// enqueueJob adds a job to the appropriate queue based on its characteristics and the current server configuration.
// The function has been enhanced to support dynamic queue selection using the backend selector.
func (s *Server) enqueueJob(ctx context.Context, j job, node string) (string, error) {
	// CRITICAL FIX: Use j.Role (tier) directly to determine queue.
	// This ensures queue matches the tier even when SelectWorker falls back to wrong node.
	// Addresses bug where tier="big" but node="worker_small" caused jobs to land in wrong queue.
	q := s.QueueSmall // default

	// Primary: Use job role (tier) to determine queue
	tier := strings.ToLower(strings.TrimSpace(j.Role))
	switch tier {
	case "micro":
		q = s.QueueMicro
	case "small":
		q = s.QueueSmall
	case "big":
		q = s.QueueBig
	case "voice":
		q = s.QueueVoice
	default:
		// Fallback to node-based routing if tier is unknown
		if strings.Contains(strings.ToLower(node), "micro") {
			q = s.QueueMicro
		} else if strings.Contains(strings.ToLower(node), "big") {
			q = s.QueueBig
		} else if strings.Contains(strings.ToLower(node), "voice") {
			q = s.QueueVoice
		}
	}

	logging.Logger.Sugar().Infow("enqueue job routing",
		"job_id", j.JobID,
		"role_tier", j.Role,
		"selected_node", node,
		"queue", q,
	)

	j.Queue = q
	data, err := json.Marshal(j)
	if err != nil {
		return "", fmt.Errorf("failed to marshal job '%s' for queue '%s': %w", j.JobID, q, err)
	}
	key := fmt.Sprintf("job:%s", j.JobID)
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := s.RDB.Set(ctx, key, data, 0).Err(); err != nil {
		return "", fmt.Errorf("failed to store job '%s' in Redis key '%s': %w", j.JobID, key, err)
	}
	// Add to the appropriate stream for the selected queue
	// Include full job data in stream so workers don't need separate fetch
	if err := s.RDB.XAdd(ctx, &redislib.XAddArgs{
		Stream: q,
		Values: map[string]any{
			"job_id": j.JobID,
			"data":   string(data), // Add full job JSON payload
		},
	}).Err(); err != nil {
		return "", fmt.Errorf("failed to add job '%s' to Redis stream '%s': %w", j.JobID, q, err)
	}

	nodeLabel := strings.TrimSpace(node)
	if nodeLabel == "" {
		nodeLabel = "unknown"
	}
	metrics.JobsScheduled.WithLabelValues(nodeLabel).Inc()

	return q, nil
}

// extractClientMetadata extracts useful metadata from gRPC incoming context for logging
func extractClientMetadata(ctx context.Context) map[string]string {
	result := make(map[string]string)

	if md, ok := metadata.FromIncomingContext(ctx); ok {
		if clientID := md.Get("x-client-id"); len(clientID) > 0 {
			result["client_id"] = clientID[0]
		}
		if userAgent := md.Get("user-agent"); len(userAgent) > 0 {
			result["user_agent"] = userAgent[0]
		}
		if requestID := md.Get("x-request-id"); len(requestID) > 0 {
			result["request_id"] = requestID[0]
		}
	}

	return result
}
