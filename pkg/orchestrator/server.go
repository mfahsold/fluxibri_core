// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package orchestrator

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/mfahsold/fluxibri_core/pkg/embedding"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/rerank"
	"github.com/mfahsold/fluxibri_core/pkg/retriever"
	"github.com/mfahsold/fluxibri_core/pkg/warpstore/energy"

	"sort"

	gtranslate "github.com/bregydoc/gtranslate"
	json "github.com/goccy/go-json"
	"github.com/google/uuid"
	"github.com/mfahsold/fluxibri_core/pkg/backends"
	"github.com/mfahsold/fluxibri_core/pkg/config"
	deepresearch "github.com/mfahsold/fluxibri_core/pkg/deepresearch"
	"github.com/mfahsold/fluxibri_core/pkg/jobstatus"
	"github.com/mfahsold/fluxibri_core/pkg/metrics"
	"github.com/mfahsold/fluxibri_core/pkg/noderegistry"
	"github.com/mfahsold/fluxibri_core/pkg/scheduler"
	"github.com/mfahsold/fluxibri_core/pkg/voice"
	"github.com/mfahsold/fluxibri_core/pkg/webresearch"
	webarchive "github.com/mfahsold/fluxibri_core/pkg/webresearch/archive"
	webservice "github.com/mfahsold/fluxibri_core/pkg/webresearch/service"
	"github.com/mfahsold/fluxibri_core/pkg/wol"
	latentpb "github.com/mfahsold/fluxibri_core/proto/fluxibri/latent"
	pb "github.com/mfahsold/fluxibri_core/proto/fluxibri/orchestrator"
	"github.com/redis/go-redis/v9"
	"github.com/spf13/viper"
	"google.golang.org/grpc"
	"google.golang.org/grpc/backoff"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/keepalive"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

// retrieverCredsFromEnv loads TLS credentials for the retriever connection when
// RETRIEVER_CA or RETRIEVER_CERT/RETRIEVER_KEY are set. When no credentials are
// configured the function returns nil.
func retrieverCredsFromEnv() (credentials.TransportCredentials, error) {
	ca := viper.GetString("RETRIEVER_CA")
	certFile := viper.GetString("RETRIEVER_CERT")
	keyFile := viper.GetString("RETRIEVER_KEY")
	if ca == "" && (certFile == "" || keyFile == "") {
		return nil, nil
	}
	tlsConf := &tls.Config{}
	if ca != "" {
		caPEM, err := os.ReadFile(ca)
		if err != nil {
			return nil, err
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(caPEM) {
			return nil, errors.New("parse retriever ca")
		}
		tlsConf.RootCAs = pool
	}
	if certFile != "" && keyFile != "" {
		cert, err := tls.LoadX509KeyPair(certFile, keyFile)
		if err != nil {
			return nil, err
		}
		tlsConf.Certificates = []tls.Certificate{cert}
	}
	return credentials.NewTLS(tlsConf), nil
}

// translate may be replaced in tests.
var translate = func(text string) (string, error) {
	return gtranslate.TranslateWithParams(text, gtranslate.TranslationParams{From: "auto", To: "en"})
}

// Server implements the orchestrator gRPC service.
type Server struct {
	pb.UnimplementedLLMServiceServer
	pb.UnimplementedOrchestratorServer
	RDB             *redis.Client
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
}

// connectRedisWithRetry establishes a Redis connection with exponential backoff.
// Implements robust startup by retrying transient failures during service initialization.
func connectRedisWithRetry(opts *redis.Options, maxRetries int) (*redis.Client, error) {
	var client *redis.Client
	var err error
	backoff := 1 * time.Second

	for i := 0; i < maxRetries; i++ {
		client = redis.NewClient(opts)
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		err = client.Ping(ctx).Err()
		cancel()

		if err == nil {
			return client, nil
		}

		if i < maxRetries-1 { // Don't sleep on last attempt
			logging.Logger.Sugar().Warnf("Redis connection attempt %d/%d failed: %v, retrying in %v", i+1, maxRetries, err, backoff)
			time.Sleep(backoff)
			backoff *= 2
			if backoff > 30*time.Second {
				backoff = 30 * time.Second
			}
		}
	}

	return nil, fmt.Errorf("failed to connect to Redis after %d attempts: %w", maxRetries, err)
}

// NewServer creates a Server using environment configuration.
func NewServer(reg noderegistry.Registry, creds credentials.TransportCredentials) (*Server, error) {
	opts, err := config.RedisOptions()
	if err != nil {
		return nil, err
	}

	// Use retry logic for robust startup - tolerates slight timing variations
	rdb, err := connectRedisWithRetry(opts, 5)
	if err != nil {
		return nil, err
	}

	// Initialize Redis consumer groups for job queues
	if err := ensureConsumerGroups(rdb); err != nil {
		return nil, fmt.Errorf("init consumer groups: %w", err)
	}

	dialCtx, cancelDial := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelDial()
	tc := creds
	if tc == nil {
		var err error
		tc, err = retrieverCredsFromEnv()
		if err != nil {
			return nil, err
		}
		if tc == nil {
			tc = insecure.NewCredentials()
		}
	}
	// enable client keepalive and a sane reconnect backoff so transient
	// network issues do not stall requests silently
	dOpts := []grpc.DialOption{
		grpc.WithTransportCredentials(tc),
		grpc.WithBlock(),
		grpc.WithKeepaliveParams(keepalive.ClientParameters{
			Time:    config.GRPCKeepaliveTime(),
			Timeout: config.GRPCKeepaliveTimeout(),
		}),
		grpc.WithConnectParams(grpc.ConnectParams{
			Backoff: backoff.Config{
				BaseDelay:  100 * time.Millisecond,
				Multiplier: 1.6,
				Jitter:     0.2,
				MaxDelay:   3 * time.Second,
			},
			MinConnectTimeout: 3 * time.Second,
		}),
	}
	conn, err := grpc.DialContext(dialCtx, config.RetrieverAddr(), dOpts...)
	if err != nil {
		return nil, err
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
		Preprocessor: newPromptPreprocessorFromEnv(),
	}
	s.sessionMem = newSessionMemoryStore(rdb)
	s.verifyState = newVerificationState()
	s.promptTuner = newPromptTuner(rdb)
	s.guardrails = newGuardrailPolicyFromEnv()
	s.planner = newPlanner(s.Preprocessor, stub, s.guardrails, s.RetrTimeout)

	// Initialize latent reasoner client
	latentAddr := viper.GetString("LATENT_REASONER_ADDR")
	if latentAddr == "" {
		latentAddr = "localhost:5001" // Default latent reasoner port
	}

	latentCtx, latentCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer latentCancel()

	latentConn, err := grpc.DialContext(latentCtx, latentAddr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithKeepaliveParams(keepalive.ClientParameters{
			Time:                10 * time.Second,
			Timeout:             3 * time.Second,
			PermitWithoutStream: true,
		}),
		grpc.WithDefaultCallOptions(
			grpc.MaxCallRecvMsgSize(16*1024*1024),
			grpc.MaxCallSendMsgSize(16*1024*1024),
		),
	)

	if err != nil {
		logging.Logger.Sugar().Warnf("Failed to connect to latent reasoner at %s: %v", latentAddr, err)
		logging.Logger.Sugar().Warn("Latent reasoning will be unavailable")
	} else {
		s.LatentReasoner = latentpb.NewLatentReasonerClient(latentConn)
		s.LatentConn = latentConn
		logging.Logger.Sugar().Infof("Successfully connected to latent reasoner service at %s", latentAddr)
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
		s.RDB.Close()
	}
	if s.RetrConn != nil {
		s.RetrConn.Close()
	}
	if s.LatentConn != nil {
		s.LatentConn.Close()
	}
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
func (s *Server) shouldUseLatentReasoning(query string, docCount int) (bool, string) {
	if s.LatentReasoner == nil {
		return false, "latent-reasoner-unavailable"
	}

	// Check if latent reasoning is explicitly enabled/disabled
	if viper.GetString("LATENT_REASONING_ENABLE") == "0" {
		return false, "latent-reasoning-disabled"
	}

	// Default to enabled if not specified
	if viper.GetString("LATENT_REASONING_ENABLE") != "" && viper.GetString("LATENT_REASONING_ENABLE") != "1" {
		return false, "latent-reasoning-disabled"
	}

	// Analyze query characteristics for latent reasoning suitability
	queryLower := strings.ToLower(strings.TrimSpace(query))

	// Mathematical and structured problem indicators
	mathIndicators := []string{
		"equation", "formula", "theorem", "proof", "derive", "integrate", "differentiate",
		"matrix", "vector", "optimization", "algorithm", "compute", "calculate",
		"solve", "minimize", "maximize", "gradient", "eigenvalue", "determinant",
		"polynomial", "trigonometric", "logarithm", "exponential", "complex",
	}

	// Reasoning complexity indicators
	reasoningIndicators := []string{
		"why", "how", "explain", "analyze", "compare", "contrast", "evaluate",
		"reason", "think", "consider", "approach", "strategy", "method",
		"conclude", "infer", "deduce", "logic", "argument", "evidence",
	}

	// Count matching indicators
	mathScore := 0
	reasoningScore := 0

	for _, indicator := range mathIndicators {
		if strings.Contains(queryLower, indicator) {
			mathScore++
		}
	}

	for _, indicator := range reasoningIndicators {
		if strings.Contains(queryLower, indicator) {
			reasoningScore++
		}
	}

	// Calculate confidence thresholds. Default doc threshold is 0 so latent
	// can be used for reasoning-heavy prompts even with few docs.
	latentThreshold := getFloatEnv("LATENT_REASONING_THRESHOLD", 0.3)
	docCountThreshold := getIntEnv("LATENT_REASONING_MIN_DOCS", 0)

	// NEW STRATEGY: Prioritize reasoning over pure math.
	// Latent space computing excels at multi-step reasoning, not just calculation.
	// Use latent reasoning if:
	// 1. ANY reasoning indicators present (why/how/explain/analyze) - reasoning preprocessing
	// 2. High mathematical complexity (≥2 math indicators) - traditional use case
	// 3. Complex multi-step queries (≥1 reasoning + ≥1 math) - hybrid reasoning
	shouldUse := false
	reason := ""

	// PRIORITY 1: Pure math queries (ALWAYS use latent, regardless of docCount)
	// Math queries benefit from latent reasoning even without retrieval context
	if mathScore >= 1 {
		shouldUse = true
		if mathScore >= 2 {
			reason = "high-math-complexity"
		} else {
			reason = "math-query-latent-capable"
		}
	} else if docCount >= docCountThreshold {
		// PRIORITY 2: Reasoning effort with sufficient context
		// Lower threshold from ≥3 to ≥1 for broader activation
		if reasoningScore >= 1 {
			shouldUse = true
			reason = "reasoning-preprocessing"
			// Latent will produce intermediate reasoning that small model refines
		} else if mathScore >= 1 && docCount >= 3 {
			// PRIORITY 3: Hybrid with sufficient context
			shouldUse = true
			reason = "hybrid-reasoning-with-context"
		}
	}

	// Override with explicit mode if set
	if explicitMode := viper.GetString("LATENT_REASONING_MODE"); explicitMode != "" {
		switch explicitMode {
		case "always":
			shouldUse = true
			reason = "explicit-always-mode"
		case "never":
			shouldUse = false
			reason = "explicit-never-mode"
		case "auto":
			// Use our heuristic logic (already computed above)
		}
	}

	// Collect matched keywords for better observability
	mathMatched := []string{}
	for _, indicator := range mathIndicators {
		if strings.Contains(queryLower, indicator) {
			mathMatched = append(mathMatched, indicator)
		}
	}
	reasoningMatched := []string{}
	for _, indicator := range reasoningIndicators {
		if strings.Contains(queryLower, indicator) {
			reasoningMatched = append(reasoningMatched, indicator)
		}
	}

	// Changed from Debugw to Infow for critical visibility
	logging.Logger.Sugar().Infow("latent reasoning decision",
		"query", query,
		"doc_count", docCount,
		"math_score", mathScore,
		"reasoning_score", reasoningScore,
		"should_use", shouldUse,
		"reason", reason,
		"threshold", latentThreshold,
		"math_indicators_matched", mathMatched,
		"reasoning_indicators_matched", reasoningMatched,
	)

	return shouldUse, reason
}

// retrieveDocumentsWithLatent performs document retrieval with latent space enhancements
func (s *Server) retrieveDocumentsWithLatent(ctx context.Context, query string, topK int, allowTranslate bool, latentEmbeds []float32) ([]*pb.Document, *pb.EnergyHint, *webresearch.ContextPack, error) {
	if topK <= 0 {
		topK = ctxTopK()
	}
	storedDocs := s.loadStoredWebDocs(ctx, query, topK)
	retrieveStart := time.Now()
	c, cancel := context.WithTimeout(ctx, s.RetrTimeout)
	resp, err := s.Retriever.Retrieve(c, &pb.RetrievalRequest{QueryText: query, TopK: int32(topK)})
	cancel()
	retrieveDuration := time.Since(retrieveStart)
	if err != nil {
		logging.Logger.Sugar().Warnw("warp retrieval failed",
			"duration_ms", retrieveDuration.Milliseconds(),
			"error", err,
		)
		return storedDocs, nil, nil, err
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
			c2, cancel2 := context.WithTimeout(ctx, s.RetrTimeout)
			resp, err = s.Retriever.Retrieve(c2, &pb.RetrievalRequest{QueryText: eng, TopK: int32(topK)})
			cancel2()
			if err != nil {
				return nil, nil, nil, err
			}
			metrics.RetrieverTranslations.Inc()
			docs = mergeDocuments(storedDocs, resp.GetResults(), topK)
			energy = resp.GetEnergy()
		}
	}
	// Optional cross-encoder reranking (provider-selectable)
	if viper.GetString("RERANK_ENABLE") == "1" && len(docs) > 1 {
		provider := strings.ToLower(strings.TrimSpace(viper.GetString("RERANK_PROVIDER")))
		if provider == "" {
			provider = "overlap"
		}
		switch provider {
		case "llama-server", "llamaserver":
			endpoint := strings.TrimRight(strings.TrimSpace(viper.GetString("LLAMA_RERANK_ENDPOINT")), "/")
			if endpoint == "" {
				// Use viper.SetDefault("LLAMA_SERVER_ENDPOINT", "http://localhost:8081") in config.LoadAll()
				endpoint = strings.TrimRight(strings.TrimSpace(viper.GetString("LLAMA_SERVER_ENDPOINT")), "/")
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
		s, _ := ranker.Score(ctx, query, d)
		scoredDocs = append(scoredDocs, scored{d: d, s: s})
	}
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
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("rerank http %d", resp.StatusCode)
	}
	var out struct {
		Results []struct {
			Index          int     `json:"index"`
			RelevanceScore float64 `json:"relevance_score"`
		} `json:"results"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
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

// applyLatentEvidenceGating applies latent space evidence gating to filter documents
func (s *Server) applyLatentEvidenceGating(ctx context.Context, query string, docs []*pb.Document, latentEmbeds []float32, topK int) []*pb.Document {
	if len(latentEmbeds) == 0 || len(docs) == 0 {
		return docs
	}

	logging.Logger.Sugar().Infow("evidence gating started",
		"input_docs", len(docs),
		"topK", topK,
		"embed_dims", len(latentEmbeds),
		"query_length", len(query),
	)

	// For now, implement a simple similarity-based gating
	// In a full implementation, this would use the latent embeddings to compute
	// semantic similarity and filter documents based on latent space distance
	gatedDocs := make([]*pb.Document, 0, len(docs))

	for _, doc := range docs {
		content := strings.TrimSpace(doc.GetContent())
		if content == "" {
			continue
		}

		// Simple heuristic: check if document contains mathematical or reasoning keywords
		// that would benefit from latent reasoning
		contentLower := strings.ToLower(content)
		mathKeywords := []string{"equation", "formula", "solve", "compute", "calculate", "matrix", "vector"}
		reasoningKeywords := []string{"therefore", "consequently", "because", "reason", "explain", "analyze"}

		mathScore := 0
		reasoningScore := 0

		for _, keyword := range mathKeywords {
			if strings.Contains(contentLower, keyword) {
				mathScore++
			}
		}

		for _, keyword := range reasoningKeywords {
			if strings.Contains(contentLower, keyword) {
				reasoningScore++
			}
		}

		// Include document if it has significant mathematical or reasoning content
		passed := mathScore >= 1 || reasoningScore >= 2
		if passed {
			gatedDocs = append(gatedDocs, doc)
		}

		// Log individual document scoring at DEBUG level
		logging.Logger.Sugar().Debugw("doc scored",
			"doc_id", doc.GetDocId(),
			"math_score", mathScore,
			"reasoning_score", reasoningScore,
			"passed_gate", passed,
		)
	}

	if len(gatedDocs) == 0 {
		// If no documents pass the gate, return original docs to avoid empty results
		logging.Logger.Sugar().Warnw("latent evidence gating filtered all documents, using original set",
			"input_docs", len(docs),
			"filtered_out", len(docs),
		)
		return docs
	}

	// Limit to topK if specified
	if topK > 0 && len(gatedDocs) > topK {
		gatedDocs = gatedDocs[:topK]
	}

	logging.Logger.Sugar().Infow("evidence gating completed",
		"original_docs", len(docs),
		"gated_docs", len(gatedDocs),
		"filtered_out", len(docs)-len(gatedDocs),
		"using_fallback", false,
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
	if plan != nil && plan.criticApplied {
		return trimmed, mergeVerificationDocuments(docs, vDocs), false, variant.Name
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
	newAnswer, err := s.awaitResult(cRetry, retryID)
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

// rerankDocs reorders retrieved documents by relevance. Provider "overlap" is
// built-in; "llama-server" calls an external rerank endpoint and falls back to
// overlap on error. New providers: "rrf" for Reciprocal Rank Fusion and "onnx"
// for ONNX cross-encoder reranking.
func (s *Server) rerankDocs(ctx context.Context, provider, query string, docs []*pb.Document) []*pb.Document {
	switch strings.ToLower(strings.TrimSpace(provider)) {
	case "", "overlap":
		return rerankOverlap(query, docs)
	case "rrf":
		// Use Reciprocal Rank Fusion
		rrfConfig := retriever.DefaultRRFConfig()
		rrf := retriever.NewRRFFusion(rrfConfig)
		if reranked, err := rrf.Fuse(ctx, docs); err == nil {
			logging.Logger.Sugar().Debugw("RRF reranking completed", "docs", len(reranked))
			return reranked
		}
		logging.Logger.Sugar().Warn("RRF reranking failed, falling back to overlap")
		return rerankOverlap(query, docs)
	case "onnx":
		// Use ONNX Cross-Encoder
		ceConfig := rerank.DefaultONNXCrossEncoderConfig()
		ce := rerank.NewONNXCrossEncoder(ceConfig)
		if reranked, err := ce.Rerank(ctx, query, docs); err == nil {
			logging.Logger.Sugar().Debugw("ONNX cross-encoder reranking completed", "docs", len(reranked))
			return reranked
		}
		logging.Logger.Sugar().Warn("ONNX cross-encoder reranking failed, falling back to overlap")
		return rerankOverlap(query, docs)
	case "llama-server":
		if out, ok := rerankViaLlamaServer(ctx, query, docs); ok {
			return out
		}
		return rerankOverlap(query, docs)
	default:
		logging.Logger.Sugar().Warnf("unknown rerank provider %q; using overlap", provider)
		return rerankOverlap(query, docs)
	}
}

func rerankOverlap(query string, docs []*pb.Document) []*pb.Document {
	qset := make(map[string]struct{})
	for _, w := range strings.Fields(strings.ToLower(sanitizeText(query))) {
		if len(w) >= 2 {
			qset[w] = struct{}{}
		}
	}
	type scored struct {
		d *pb.Document
		s int
	}
	ss := make([]scored, 0, len(docs))
	for _, d := range docs {
		score := 0
		for _, w := range strings.Fields(strings.ToLower(sanitizeText(d.GetContent()))) {
			if _, ok := qset[w]; ok {
				score++
			}
		}
		ss = append(ss, scored{d: d, s: score})
	}
	sort.SliceStable(ss, func(i, j int) bool { return ss[i].s > ss[j].s })
	out := make([]*pb.Document, len(ss))
	for i := range ss {
		out[i] = ss[i].d
	}
	return out
}

func rerankViaLlamaServer(ctx context.Context, query string, docs []*pb.Document) ([]*pb.Document, bool) {
	base := strings.TrimSpace(viper.GetString("LLAMA_RERANK_ENDPOINT"))
	if base == "" {
		base = strings.TrimSpace(viper.GetString("LLAMA_SERVER_ENDPOINT"))
	}
	if base == "" {
		return nil, false
	}
	url := strings.TrimRight(base, "/") + "/v1/rerank"
	payload := struct {
		Query     string   `json:"query"`
		Documents []string `json:"documents"`
	}{Query: query, Documents: make([]string, len(docs))}
	for i, d := range docs {
		payload.Documents[i] = d.GetContent()
	}
	body, _ := json.Marshal(payload)
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	hc := &http.Client{Timeout: 2 * time.Second}
	resp, err := hc.Do(req)
	if err != nil || resp == nil || resp.StatusCode >= 400 {
		return nil, false
	}
	defer resp.Body.Close()
	var res struct {
		Results []struct {
			Index int     `json:"index"`
			Score float64 `json:"score"`
		} `json:"results"`
	}
	dec := json.NewDecoder(resp.Body)
	if err := dec.Decode(&res); err != nil || len(res.Results) == 0 {
		return nil, false
	}
	sort.SliceStable(res.Results, func(i, j int) bool { return res.Results[i].Score > res.Results[j].Score })
	out := make([]*pb.Document, 0, len(docs))
	for _, r := range res.Results {
		if r.Index >= 0 && r.Index < len(docs) {
			out = append(out, docs[r.Index])
		}
	}
	if len(out) == 0 {
		return nil, false
	}
	return out, true
}

type job struct {
	JobID         string   `json:"job_id"`
	Prompt        string   `json:"prompt"`
	Adapters      []string `json:"adapters,omitempty"`
	Timeout       int      `json:"timeout,omitempty"`
	PreferBackend string   `json:"prefer_backend,omitempty"`
	MaxTokens     int      `json:"max_tokens,omitempty"`
	Temperature   float32  `json:"temperature,omitempty"`
	Role          string   `json:"role,omitempty"`
	Queue         string   `json:"queue,omitempty"`
	Attempts      int      `json:"attempts,omitempty"`
	ClientID      string   `json:"client_id,omitempty"`
}

type jobResult struct {
	Output   string          `json:"output"`
	Error    string          `json:"error"`
	Segments []voice.Segment `json:"segments,omitempty"`
	// Token generation metrics from llama-server
	PromptTokens     int     `json:"prompt_tokens,omitempty"`
	CompletionTokens int     `json:"completion_tokens,omitempty"`
	TotalTokens      int     `json:"total_tokens,omitempty"`
	TokensPerSecond  float64 `json:"tokens_per_second,omitempty"`
	GenerationMS     float64 `json:"generation_ms,omitempty"`
}

func (s *Server) enqueueJob(ctx context.Context, j job, node string) (string, error) {
	q := s.QueueSmall
	if node == "worker_micro" {
		q = s.QueueMicro
	} else if node == "worker_big" {
		q = s.QueueBig
	}
	j.Queue = q
	data, err := json.Marshal(j)
	if err != nil {
		return q, err
	}
	if err := s.RDB.XAdd(ctx, &redis.XAddArgs{Stream: q, Values: map[string]any{"data": string(data)}}).Err(); err != nil {
		return q, err
	}
	jobstatus.Publish(ctx, s.RDB, j.JobID, "QUEUED", map[string]any{
		"queue":             q,
		"requested_backend": j.PreferBackend,
		"max_tokens":        j.MaxTokens,
		"temperature":       j.Temperature,
		"role":              j.Role,
		"queued_ts":         time.Now().UTC().Format(time.RFC3339Nano),
		"attempt":           j.Attempts,
		"max_retries":       config.WorkerMaxRetries(),
		"client_id":         j.ClientID,
	})
	return q, nil
}

func (s *Server) enqueueVoiceJob(ctx context.Context, j voice.Job) error {
	stream := s.QueueVoice
	if stream == "" {
		stream = config.JobQueueVoice()
	}
	data, err := json.Marshal(j)
	if err != nil {
		return err
	}
	return s.RDB.XAdd(ctx, &redis.XAddArgs{Stream: stream, Values: map[string]any{"data": string(data)}}).Err()
}

func (s *Server) availableBackends() map[string]int {
	entries := s.Registry.ActiveSince(time.Minute)
	result := make(map[string]int)
	for _, entry := range entries {
		for _, name := range entry.Backends {
			if canonical := backends.Canonical(name); canonical != "" {
				result[canonical]++
			}
		}
	}
	return result
}

func (s *Server) selectBackend(mode string) string {
	available := s.availableBackends()
	backend := preferBackendForMode(mode, available)
	if backend == "" {
		return "llama"
	}
	return backend
}

func preferBackendForMode(mode string, available map[string]int) string {
	priorities := backends.Priority(mode)
	if len(priorities) == 0 {
		return "llama"
	}
	if len(available) == 0 {
		return priorities[0]
	}
	for _, candidate := range priorities {
		if available[backends.Canonical(candidate)] > 0 {
			return backends.Canonical(candidate)
		}
	}
	return priorities[0]
}

func (s *Server) awaitResult(ctx context.Context, jobID string) (string, error) {
	start := time.Now()
	logging.Logger.Sugar().Debugw("awaiting job result", "job_id", jobID)
	res, err := s.awaitJobResult(ctx, jobID)
	if err != nil {
		logging.Logger.Sugar().Warnw("job result error", "job_id", jobID, "error", err)
		return "", err
	}
	logging.Logger.Sugar().Infow("job result received",
		"job_id", jobID,
		"duration_ms", time.Since(start).Milliseconds(),
	)
	return res.Output, nil
}

// publishStatus emits a small JSON blob to status:<job_id> so clients can
// subscribe to orchestration milestones. It's best-effort and silent on errors
// to avoid impacting hot paths.
func (s *Server) publishStatus(ctx context.Context, jobID, event string, extra map[string]any) {
	if s == nil || s.RDB == nil || jobID == "" {
		return
	}
	m := map[string]any{
		"event":  strings.ToUpper(strings.TrimSpace(event)),
		"job_id": jobID,
		"ts":     time.Now().UTC().Format(time.RFC3339Nano),
	}
	for k, v := range extra {
		m[k] = v
	}
	b, _ := json.Marshal(m)
	pubCtx, cancel := context.WithTimeout(ctx, config.RedisPubSubTimeout())
	defer cancel()
	_ = s.RDB.Publish(pubCtx, "status:"+jobID, string(b)).Err()
}

func recordFallbackTelemetry(dst map[string]any, hint *pb.EnergyHint) {
	if dst == nil || hint == nil || !hint.GetFallbackUsed() {
		return
	}
	dst["warp_fallback_used"] = true
	traces := hint.GetFallbacks()
	if len(traces) == 0 {
		return
	}
	chain := make([]string, 0, len(traces))
	reasons := make([]string, 0, len(traces))
	for _, trace := range traces {
		if trace == nil {
			continue
		}
		from := strings.TrimSpace(trace.GetFrom())
		if from == "" {
			from = "unknown"
		}
		to := strings.TrimSpace(trace.GetTo())
		if to == "" {
			to = "unknown"
		}
		reason := strings.TrimSpace(trace.GetReason())
		chain = append(chain, fmt.Sprintf("%s→%s", from, to))
		if reason != "" {
			reasons = append(reasons, reason)
		}
	}
	if len(chain) > 0 {
		dst["warp_fallback_chain"] = strings.Join(chain, ", ")
	}
	if len(reasons) > 0 {
		dst["warp_fallback_reasons"] = strings.Join(reasons, ", ")
	}
}

func (s *Server) awaitJobResult(ctx context.Context, jobID string) (jobResult, error) {
	key := "result:" + jobID
	for {
		if ctx.Err() != nil {
			return jobResult{}, ctx.Err()
		}
		ctxRead, cancel := context.WithTimeout(ctx, config.RedisPubSubTimeout())
		res, err := s.RDB.BRPop(ctxRead, 0, key).Result()
		cancel()
		if err != nil {
			if errors.Is(err, context.DeadlineExceeded) {
				continue
			}
			return jobResult{}, err
		}
		if len(res) != 2 {
			continue
		}
		var out jobResult
		if err := json.Unmarshal([]byte(res[1]), &out); err != nil {
			continue
		}
		if out.Error != "" {
			return jobResult{}, errors.New(out.Error)
		}
		return out, nil
	}
}

// CurrentMode returns the configured energy mode.
func (s *Server) CurrentMode() string {
	return s.currentProfile().String()
}

func (s *Server) currentProfile() energy.Profile {
	if s == nil {
		return energy.ParseProfile("")
	}
	if v := s.Mode.Load(); v != nil {
		switch val := v.(type) {
		case energy.Profile:
			if val.Mode != energy.Unknown {
				return val
			}
		case string:
			profile := energy.ParseProfile(val)
			energy.SetCurrent(profile)
			s.Mode.Store(profile)
			return profile
		}
	}
	profile := energy.FromEnv()
	energy.SetCurrent(profile)
	s.Mode.Store(profile)
	return profile
}

// SelectWorker chooses the target node for a job.
func (s *Server) SelectWorker(role, backend string) string {
	profile := s.currentProfile()
	node, err := SelectWorker(s.Registry, s.RDB, s.hardwareInfo(), profile, role, backend)
	if err != nil {
		logging.Logger.Sugar().Warnf("scheduler fallback: %v", err)
		if profile.Mode == energy.Performance {
			return "worker_big"
		}
		return "worker_small"
	}
	metrics.JobsScheduled.WithLabelValues(node).Inc()
	return node
}

// selectWarmBigNode prefers warm cached big-tier nodes for escalations.
// Falls back to any big-tier node and finally to legacy scheduler when none fit.
func (s *Server) selectWarmBigNode(backend string) string {
	policy := UseCasePolicy{
		MinCores:         4,
		MinMemoryGB:      8,
		RequiresGPU:      false,
		AllowedTiers:     []string{"big"},
		RequireWarmCache: true,
		PreferredModels:  nil,
	}
	if node, err := selectWorkerWithPolicy(s.Registry, s.RDB, s.hardwareInfo(), policy, backend); err == nil {
		return node
	}
	policy.RequireWarmCache = false
	if node, err := selectWorkerWithPolicy(s.Registry, s.RDB, s.hardwareInfo(), policy, backend); err == nil {
		return node
	}
	return "worker_big"
}

func (s *Server) Ping(ctx context.Context, req *pb.PingRequest) (*pb.PingReply, error) {
	return &pb.PingReply{Msg: "pong"}, nil
}

func (s *Server) Ask(ctx context.Context, req *pb.QueryRequest) (*pb.QueryResponse, error) {
	requestStart := time.Now()
	query := strings.TrimSpace(req.GetQueryText())
	if query == "" {
		return nil, status.Error(codes.InvalidArgument, "query_text is required")
	}
	topK := int(req.GetTopK())
	if topK <= 0 {
		topK = ctxTopK()
	}
	tuningRole := "chat"
	variant := promptVariant{Name: "default"}
	if s.promptTuner != nil {
		variant = s.promptTuner.Select(tuningRole)
		if variant.Name == "" {
			variant.Name = "default"
		}
	}
	workerRole := strings.TrimSpace(variant.RoleHint)
	roleSelectionReason := "variant-hint"
	if workerRole == "" {
		workerRole = tuningRole
		roleSelectionReason = "tuning-role-fallback"
	}
	logging.Logger.Sugar().Infow("worker role selected",
		"role", workerRole,
		"reason", roleSelectionReason,
		"variant", variant.Name,
		"tuning_role", tuningRole,
	)
	jobID := uuid.NewString()
	preparedQuery, plan := s.preprocessPrompt(ctx, query, "chat")

	// ========== PIPELINE STEP 1: USER REQUEST ==========
	logging.Logger.Sugar().Infow("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")
	logging.Logger.Sugar().Infow("🚀 STEP 1/5: USER QUERY RECEIVED",
		"job_id", jobID,
		"original_query", query,
		"prepared_query", preparedQuery,
		"query_length", len(preparedQuery),
		"query_modified", query != preparedQuery,
		"has_plan", plan != nil,
	)
	logging.Logger.Sugar().Infow("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")

	// Optional: compute a query embedding to power latent-aware retrieval gating
	var latentEmbeds32 []float32
	if emb, err := embedding.SelectEmbedder(); err == nil && emb != nil && emb.Embed != nil {
		if vec64, eerr := emb.Embed(preparedQuery); eerr == nil && len(vec64) > 0 {
			latentEmbeds32 = make([]float32, len(vec64))
			for i, v := range vec64 {
				latentEmbeds32[i] = float32(v)
			}
		} else if eerr != nil {
			logging.Logger.Sugar().Debugw("embedding failed; proceeding without latent gating", "error", eerr)
		}
	} else if err != nil {
		logging.Logger.Sugar().Debugw("no embedder available; proceeding without latent gating", "error", err)
	}

	// ========== CHECK FOR PARALLEL ORCHESTRATION ==========
	// Analyze query complexity - if it needs multi-angle reasoning, activate parallel mode
	parallelResult, parallelErr := s.executeParallelOrchestration(ctx, preparedQuery, jobID, topK, latentEmbeds32)

	var docs []*pb.Document
	var energyHint *pb.EnergyHint
	var webPack *webresearch.ContextPack
	var err error

	if parallelErr == nil && parallelResult != nil {
		// Use parallel orchestration results
		logging.Logger.Sugar().Infow("✅ Using Parallel Orchestration Results",
			"warp_docs", len(parallelResult.WarpDocs),
			"web_snippets", func() int {
				if parallelResult.WebContext != nil {
					return len(parallelResult.WebContext.Snippets)
				}
				return 0
			}(),
			"latent_results", len(parallelResult.LatentResults),
			"parallel_duration_ms", parallelResult.TotalDuration.Milliseconds(),
		)

		docs = parallelResult.WarpDocs
		webPack = parallelResult.WebContext

		// If we have multiple latent results, synthesize them immediately
		if len(parallelResult.LatentResults) > 0 {
			synthesized := s.synthesizeParallelResults(parallelResult, preparedQuery)

			logging.Logger.Sugar().Infow("🎯 PARALLEL SYNTHESIS COMPLETE",
				"synthesized_length", len(synthesized),
				"source_results", len(parallelResult.LatentResults),
				"total_latency_ms", time.Since(requestStart).Milliseconds(),
			)

			// Build session ID if not provided
			responseSessionID := strings.TrimSpace(req.GetSessionId())
			if responseSessionID == "" {
				responseSessionID = uuid.NewString()
			}

			// Return synthesized answer immediately (parallel orchestration replaces full pipeline)
			return &pb.QueryResponse{
				AnswerText:    synthesized,
				SessionId:     responseSessionID,
				RetrievedDocs: docs,
			}, nil
		}
	} else {
		// Fall back to standard serial pipeline
		if parallelErr != nil {
			logging.Logger.Sugar().Infow("⚠️ Query not complex enough for parallel orchestration, using standard pipeline",
				"reason", parallelErr.Error(),
			)
		}

		docs, energyHint, webPack, err = s.retrieveDocumentsWithLatent(ctx, preparedQuery, topK, true, latentEmbeds32)
		if err != nil {
			logging.Logger.Sugar().Warnw("retrieval failed; proceeding with empty context", "session_id", req.GetSessionId(), "error", err)
			docs = nil
			energyHint = nil
			webPack = nil
		}
	}

	// Continue with standard pipeline (serial mode or parallel without latent synthesis)
	_ = energyHint // Keep for future use
	retrievedOriginal := docs
	var contextPayload map[string]any
	sessionID := strings.TrimSpace(req.GetSessionId())
	if sessionID == "" {
		sessionID = uuid.NewString()
	}
	if sessionID != "" && s.sessionMem != nil {
		if stored, loadErr := s.sessionMem.load(ctx, sessionID); loadErr != nil {
			logging.Logger.Sugar().Warnw("session memory load failed", "session_id", sessionID, "error", loadErr)
		} else if len(stored) > 0 {
			docs = append(stored, docs...)
		}
	}
	forceEscalate := len(docs) == 0
	contextCount, contextChars := summarizeDocuments(docs)
	retrievedCount, retrievedChars := summarizeDocuments(retrievedOriginal)
	memoryDocs := contextCount - retrievedCount
	if memoryDocs < 0 {
		memoryDocs = 0
	}
	contextPayload = map[string]any{
		"doc_count":      contextCount,
		"retrieved_docs": retrievedCount,
		"memory_docs":    memoryDocs,
		"context_chars":  contextChars,
	}
	if webPack != nil {
		contextPayload["web_research_provider"] = strings.TrimSpace(webPack.Provider)
		contextPayload["web_research_docs"] = len(webPack.Snippets)
	}
	escalate := forceEscalate
	if plan != nil {
		plan.Escalate = plan.Escalate || forceEscalate
		escalate = plan.Escalate
	}
	if escalate {
		workerRole = "big"
		if plan != nil && plan.StopReason == "" {
			plan.StopReason = "context-empty"
		}
	}
	if contextTokens := estimateTokens(contextChars); contextTokens > 0 {
		contextPayload["context_tokens"] = contextTokens
	}
	if retrievedTokens := estimateTokens(retrievedChars); retrievedTokens > 0 {
		contextPayload["retrieved_tokens"] = retrievedTokens
	}
	if energyHint != nil {
		if mode := strings.TrimSpace(energyHint.GetMode()); mode != "" {
			contextPayload["warp_mode"] = mode
		}
		if detail := strings.TrimSpace(energyHint.GetDetail()); detail != "" {
			contextPayload["warp_detail"] = detail
		}
		if joules := energyHint.GetJoules(); joules > 0 {
			contextPayload["warp_joules"] = joules
		}
		if refine := energyHint.GetRefinement(); refine > 0 {
			contextPayload["warp_refinement"] = refine
		}
		recordFallbackTelemetry(contextPayload, energyHint)
	}
	// Critic-triggered pre-generation web research retry (single augmentation)
	coverageStop := getFloatEnv("PLANNER_COVERAGE_STOP", 0.75)
	minResults := selfVerifyMinResults()
	needWeb := false
	planCoverage := -1.0
	if plan != nil {
		planCoverage = plan.Coverage
	}
	logging.Logger.Sugar().Debugw("web research decision",
		"plan_exists", plan != nil,
		"coverage", planCoverage,
		"coverage_stop", coverageStop,
		"retrieved_count", retrievedCount,
		"min_results", minResults)
	if plan != nil && plan.Coverage > 0 && plan.Coverage < coverageStop {
		needWeb = true
		logging.Logger.Sugar().Infow("web research triggered by low coverage", "coverage", plan.Coverage, "threshold", coverageStop)
	}
	if retrievedCount < minResults {
		needWeb = true
		logging.Logger.Sugar().Infow("web research triggered by low doc count", "count", retrievedCount, "min", minResults)
	}
	if needWeb && s.webResearch != nil {
		// Only proceed when at least one provider is available
		if statuses := s.webResearch.Health(); len(statuses) > 0 {
			available := false
			for _, st := range statuses {
				if st.Available {
					available = true
					break
				}
			}
			if !available {
				needWeb = false
			}
		}
	}
	if needWeb {
		// Use original query for web search, not the preprocessed/templated version
		webQuery := query
		logging.Logger.Sugar().Infow("executing web research", "query", webQuery, "topK", topK, "tier", s.webResearchTier)
		if pack, err := s.webResearch.Research(ctx, webresearch.QueryRequest{Query: webQuery, TopK: topK, Tier: s.webResearchTier}); err == nil && len(pack.Snippets) > 0 {
			logging.Logger.Sugar().Infow("web research successful", "snippets", len(pack.Snippets), "provider", pack.Provider)
			extra := convertWebPackToDocs(pack, len(docs))
			firstID := "none"
			extraIDs := []string{}
			if len(extra) > 0 {
				firstID = extra[0].DocId
				for _, d := range extra {
					extraIDs = append(extraIDs, d.GetDocId())
				}
			}
			logging.Logger.Sugar().Infow("converted web pack to docs", "web_docs", len(extra), "first_id", firstID, "all_ids", extraIDs)
			// Log docs BEFORE merge
			logging.Logger.Sugar().Infow("BEFORE merge", "docs_len", len(docs), "has_web", func() bool {
				for _, d := range docs {
					if strings.HasPrefix(d.GetDocId(), "web:") {
						return true
					}
				}
				return false
			}())
			// Merge and cap at topK to keep prompt size bounded
			// Increase topK to accommodate web research docs
			webTopK := topK + len(extra)
			docs = mergeDocuments(docs, extra, webTopK)
			// Log docs AFTER merge
			logging.Logger.Sugar().Infow("AFTER merge", "docs_len", len(docs), "has_web", func() bool {
				for _, d := range docs {
					if strings.HasPrefix(d.GetDocId(), "web:") {
						return true
					}
				}
				return false
			}(), "doc_ids", func() []string {
				ids := make([]string, len(docs))
				for i, d := range docs {
					ids[i] = d.GetDocId()
				}
				return ids
			}())
			if contextPayload != nil {
				contextPayload["web_research_provider"] = strings.TrimSpace(pack.Provider)
				contextPayload["web_research_docs"] = len(pack.Snippets)
			}
			if plan != nil {
				plan.criticApplied = true
				plan.CriticNotes = append(plan.CriticNotes, "Critic detected low coverage; web.research augmentation applied before generation.")
				if plan.StopReason == "" {
					plan.StopReason = "critic-webresearch"
				}
			}
			metrics.PlannerCriticRevisions.WithLabelValues(tuningRole).Inc()
			s.publishStatus(ctx, jobID, "WEB_RESEARCH", map[string]any{
				"provider": strings.TrimSpace(pack.Provider),
				"docs":     len(pack.Snippets),
			})
		} else if err != nil {
			logging.Logger.Sugar().Debugw("web research augmentation failed", "error", err)
		}
	}

	// Check if we should use latent reasoning for this query
	useLatent, latentReason := s.shouldUseLatentReasoning(preparedQuery, retrievedCount)

	var promptText string
	var latentResult *latentpb.LatentReply

	if useLatent && s.LatentReasoner != nil {
		// ========== PIPELINE STEP 3: LATENT SPACE COMPUTING PREPARATION ==========
		logging.Logger.Sugar().Infow("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")
		logging.Logger.Sugar().Infow("🧠 STEP 3/5: PREPARING LATENT SPACE COMPUTING",
			"activation_reason", latentReason,
			"query", preparedQuery,
			"warp_docs_available", len(docs),
			"web_docs_available", func() int {
				if webPack != nil {
					return len(webPack.Snippets)
				}
				return 0
			}(),
			"total_context_docs", retrievedCount,
		)

		logging.Logger.Sugar().Infow("📦 Building Context Package for Latent Reasoner")

		// Build context-enriched query for latent reasoning
		// Include snippets from retrieved documents and web research
		contextSnippets := make([]string, 0, len(docs)+5)

		// Add Warp-Core document snippets (top 5 most relevant)
		for i, doc := range docs {
			if i >= 5 {
				break
			}
			snippet := doc.GetContent()
			if len(snippet) > 300 {
				snippet = snippet[:300] + "..."
			}
			contextSnippets = append(contextSnippets, snippet)
		}

		// Add web research snippets if available
		if webPack != nil {
			for i, webSnippet := range webPack.Snippets {
				if i >= 3 {
					break
				}
				snippet := webSnippet.Text
				if len(snippet) > 200 {
					snippet = snippet[:200] + "..."
				}
				contextSnippets = append(contextSnippets, snippet)
			}
		}

		// Enhance query with context hints for latent reasoner
		contextualQuery := preparedQuery
		if len(contextSnippets) > 0 {
			var builder strings.Builder
			builder.Grow(len(preparedQuery) + len(contextSnippets)*128)
			builder.WriteString(preparedQuery)
			builder.WriteString("\n\n[CONTEXT_SNIPPETS]\n")
			addedSnippets := 0
			for _, snippet := range contextSnippets {
				trimmed := strings.TrimSpace(snippet)
				if trimmed == "" {
					continue
				}
				builder.WriteString("- ")
				builder.WriteString(trimmed)
				builder.WriteByte('\n')
				addedSnippets++
			}
			if addedSnippets > 0 {
				builder.WriteString("[END_CONTEXT]\n")
				contextualQuery = builder.String()
			} else {
				contextualQuery = preparedQuery
			}
		}

		logging.Logger.Sugar().Infow("📤 Sending to Latent Reasoner",
			"contextual_query", contextualQuery,
			"context_snippets_count", len(contextSnippets),
			"embedding_dims", len(latentEmbeds32),
			"max_steps", 10,
			"mode", "auto",
		)
		logging.Logger.Sugar().Infow("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━") // Perform context-aware latent reasoning
		latentReq := &latentpb.LatentRequest{
			SessionId: sessionID,
			TaskId:    jobID,
			Text:      contextualQuery,
			Embeds:    latentEmbeds32,
			MaxSteps:  10,
			Mode:      "auto", // Let the latent reasoner decide the best mode
		}

		latentCtx, latentCancel := context.WithTimeout(ctx, 30*time.Second)
		var latentErr error
		latentResult, latentErr = s.LatentReasoner.Reason(latentCtx, latentReq)
		latentCancel()

		if latentErr != nil {
			logging.Logger.Sugar().Warnw("latent reasoning failed, falling back to classical RAG",
				"error", latentErr,
				"query", preparedQuery,
			)
			useLatent = false
		} else {
			// ADAPTIVE ROUTING: Check confidence for direct answer vs two-stage refinement
			highConfidenceThreshold := float32(0.85)
			skipRefinement := latentResult.Confidence >= highConfidenceThreshold

			pipelineMode := "two-stage-refinement"
			if skipRefinement {
				pipelineMode = "direct-latent-answer"
			}

			logging.Logger.Sugar().Infow("latent reasoning completed with adaptive routing",
				"confidence", latentResult.Confidence,
				"trace_length", len(latentResult.Trace),
				"pipeline_mode", pipelineMode,
				"skip_llm_refinement", skipRefinement,
				"confidence_threshold", highConfidenceThreshold,
			)

			// Publish latent reasoning metrics
			s.publishStatus(ctx, jobID, "LATENT_REASONING", map[string]any{
				"confidence":    latentResult.Confidence,
				"trace_length":  len(latentResult.Trace),
				"evidence_note": latentResult.EvidenceNote,
				"reason":        latentReason,
				"pipeline_mode": pipelineMode,
				"skip_llm":      skipRefinement,
				"context_docs":  len(contextSnippets),
				"warp_docs":     len(docs),
				"web_docs": func() int {
					if webPack != nil {
						return len(webPack.Snippets)
					}
					return 0
				}(),
			})

			// ========== PIPELINE STEP 4: LATENT OUTPUT & ROUTING DECISION ==========
			logging.Logger.Sugar().Infow("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")
			logging.Logger.Sugar().Infow("🎯 STEP 4/5: LATENT SPACE COMPUTING COMPLETED",
				"confidence", latentResult.Confidence,
				"trace_vectors", len(latentResult.Trace),
				"evidence_note", latentResult.EvidenceNote,
				"answer_preview", func() string {
					preview := latentResult.FinalAnswer
					if len(preview) > 200 {
						preview = preview[:200] + "..."
					}
					return preview
				}(),
				"answer_full_length", len(latentResult.FinalAnswer),
			)

			// ADAPTIVE ROUTING DECISION:
			// High confidence (≥0.85): Use latent answer directly, skip expensive LLM refinement
			// Low confidence (<0.85): Use two-stage pipeline for quality improvement
			if skipRefinement {
				logging.Logger.Sugar().Infow("✅ ADAPTIVE ROUTING: HIGH CONFIDENCE → DIRECT LATENT ANSWER",
					"confidence", latentResult.Confidence,
					"confidence_threshold", highConfidenceThreshold,
					"skip_llm_refinement", true,
					"estimated_time_saved", "40-60 seconds",
					"answer_length", len(latentResult.FinalAnswer),
				)
				logging.Logger.Sugar().Infow("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")

				// Return latent answer directly without LLM refinement
				// Set promptText to trigger fast path below
				promptText = "" // Signal to skip LLM generation

				s.publishStatus(ctx, jobID, "ADAPTIVE_ROUTING", map[string]any{
					"decision":                    "skip_llm_refinement",
					"confidence":                  latentResult.Confidence,
					"time_saved_estimate_seconds": 50,
				})
			} else {
				logging.Logger.Sugar().Infow("⚠️  ADAPTIVE ROUTING: MODERATE CONFIDENCE → TWO-STAGE REFINEMENT",
					"confidence", latentResult.Confidence,
					"confidence_threshold", highConfidenceThreshold,
					"next_stage", "small-model-refinement",
					"latent_output_will_be_refined", true,
				)
				logging.Logger.Sugar().Infow("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")

				s.publishStatus(ctx, jobID, "ADAPTIVE_ROUTING", map[string]any{
					"decision":   "two_stage_refinement",
					"confidence": latentResult.Confidence,
				})
			}
		}
	} // Enhanced latent reasoning with local reasoner for steering advice
	if useLatent {
		// Initialize local latent reasoner if not already done
		if s.localReasoner == nil {
			// Use typical LLaMA model dimensions (adjust based on your model)
			hiddenSize := 4096 // Typical for 7B models
			maxLayers := 32    // Typical transformer layers
			s.localReasoner = NewReasoner(hiddenSize, maxLayers)

			// Try to load a pre-computed steering vector
			if err := s.localReasoner.LoadSteeringVectorFromFile("/models/cot_steering_vector.bin"); err != nil {
				logging.Logger.Sugar().Debugw("No steering vector file found, using default",
					"error", err,
				)
			}
		}

		// Generate steering advice
		if advice, err := s.localReasoner.Advise(preparedQuery, retrievedCount); err == nil {
			logging.Logger.Sugar().Infow("Generated local latent steering advice",
				"layer_start", advice.LayerStart,
				"layer_end", advice.LayerEnd,
				"gain", advice.Gain,
				"confidence", advice.Confidence,
				"reason", advice.Reason,
			)

			// Apply steering advice (in full implementation, this would call C hooks)
			if err := s.localReasoner.ApplyAdvice(advice); err != nil {
				logging.Logger.Sugar().Warnw("Failed to apply steering advice",
					"error", err,
				)
			}

			// Publish steering metrics
			s.publishStatus(ctx, jobID, "LATENT_STEERING", map[string]any{
				"layer_start": advice.LayerStart,
				"layer_end":   advice.LayerEnd,
				"gain":        advice.Gain,
				"confidence":  advice.Confidence,
				"reason":      advice.Reason,
			})
		}
	}

	if useLatent && latentResult != nil && promptText == "" {
		// ADAPTIVE ROUTING: High confidence path - return latent answer directly
		// Skip expensive LLM refinement (saves 40-60 seconds)

		logging.Logger.Sugar().Infow("FAST PATH: Returning direct latent answer (high confidence)",
			"confidence", latentResult.Confidence,
			"answer_length", len(latentResult.FinalAnswer),
			"latency_savings", "40-60s",
		)

		// Format latent answer with confidence metadata
		directAnswer := fmt.Sprintf(`%s

---
*[Latent Space Reasoning: Confidence %.0f%% • %s • Ultra-fast computation]*`,
			latentResult.FinalAnswer,
			latentResult.Confidence*100,
			latentResult.EvidenceNote,
		)

		// Return immediately without LLM generation
		return &pb.QueryResponse{
			AnswerText: directAnswer,
			SessionId:  sessionID,
		}, nil

	} else if useLatent && latentResult != nil {
		// TWO-STAGE REASONING PIPELINE:
		// Stage 1 (Latent): Compressed reasoning in latent space (done)
		// Stage 2 (Small Model): Refine and expand latent output with full language model

		// Build refinement prompt with latent reasoning as scaffold
		// Note: Trace is latent vector path (float32[]), not text reasoning steps
		traceInfo := ""
		if len(latentResult.Trace) > 0 {
			traceInfo = fmt.Sprintf("\n[LATENT_TRACE_LENGTH: %d vectors]\n", len(latentResult.Trace))
		}

		enhancedContext := fmt.Sprintf(`The following is compressed reasoning from latent space computing. Your task is to refine and expand this reasoning into a clear, well-structured answer.

[LATENT_REASONING_OUTPUT]
%s
%s
[CONFIDENCE: %.2f | STRATEGY: two-stage-refinement]

Your refinement instructions:
1. Preserve the logical flow from latent reasoning
2. Expand compressed concepts into full explanations
3. Add supporting details from the context below
4. Verify reasoning steps and correct any errors
5. Format as clear, natural language

[RETRIEVED_CONTEXT]
%s

Now refine the latent reasoning above into a comprehensive answer for: %s`,
			latentResult.FinalAnswer,
			traceInfo,
			latentResult.Confidence,
			s.renderPromptFromDocs(preparedQuery, docs, PromptOptions{Plan: plan, Guidance: variant.Guidance, Variant: variant.Name + "_latent"}),
			preparedQuery,
		)

		promptText = enhancedContext

		logging.Logger.Sugar().Infow("two-stage prompt assembled",
			"latent_output_chars", len(latentResult.FinalAnswer),
			"trace_vectors", len(latentResult.Trace),
			"context_docs", len(docs),
			"total_prompt_chars", len(enhancedContext),
		)
	} else {
		// Use classical RAG approach
		promptText = s.renderPromptFromDocs(preparedQuery, docs, PromptOptions{Plan: plan, Guidance: variant.Guidance, Variant: variant.Name})
	}

	// ========== WORKER CASCADE ROUTING (FrugalGPT-style) ==========
	// Evaluate query complexity to determine optimal worker tier
	complexity := evaluateQueryComplexity(preparedQuery, contextCount)

	logging.Logger.Sugar().Infow("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")
	logging.Logger.Sugar().Infow("🎯 QUERY COMPLEXITY EVALUATION",
		"query", preparedQuery,
		"complexity", complexity.String(),
		"initial_tier", complexity.WorkerTier(),
		"confidence_threshold", complexity.ConfidenceThreshold(),
		"timeout_sec", complexity.TimeoutSeconds(),
		"context_docs", contextCount,
	)
	logging.Logger.Sugar().Infow("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")

	// Correlate client progress HUDs via metadata (optional)
	var clientID string
	if md, ok := metadata.FromIncomingContext(ctx); ok {
		vals := md.Get("x-client-id")
		if len(vals) > 0 {
			clientID = strings.TrimSpace(vals[0])
		}
	}
	mode := s.CurrentMode()
	backend := s.selectBackend(mode)
	if vb := strings.TrimSpace(variant.BackendHint); vb != "" {
		backend = vb
	}

	// Extract temperature and adapters from variant
	temperature := variant.Temperature
	if temperature == 0 {
		temperature = 0.7 // Default
	}
	adapters := variant.Adapters

	// Execute worker cascade (micro → small → big based on complexity & confidence)
	cascadeResult, err := s.executeWorkerCascade(
		ctx,
		jobID,
		preparedQuery,
		promptText,
		complexity,
		backend,
		clientID,
		temperature,
		adapters,
	)

	if err != nil {
		logging.Logger.Sugar().Errorw("worker cascade failed",
			"job_id", jobID,
			"session_id", sessionID,
			"complexity", complexity.String(),
			"error", err,
		)
		return nil, err
	}

	// Log cascade telemetry
	logging.Logger.Sugar().Infow("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")
	logging.Logger.Sugar().Infow("🏁 WORKER CASCADE COMPLETED",
		"final_tier", cascadeResult.WorkerTier,
		"escalated", cascadeResult.Escalated,
		"escalation_reason", cascadeResult.EscalationReason,
		"attempts", cascadeResult.Attempts,
		"confidence", cascadeResult.Confidence,
		"total_latency_ms", cascadeResult.TotalLatency.Milliseconds(),
	)
	logging.Logger.Sugar().Infow("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")

	// Publish cascade telemetry
	s.publishStatus(ctx, jobID, "CASCADE_COMPLETE", map[string]any{
		"tier":              cascadeResult.WorkerTier,
		"escalated":         cascadeResult.Escalated,
		"escalation_reason": cascadeResult.EscalationReason,
		"attempts":          cascadeResult.Attempts,
		"confidence":        cascadeResult.Confidence,
		"latency_ms":        cascadeResult.TotalLatency.Milliseconds(),
	})

	if contextPayload != nil {
		contextPayload["cascade_tier"] = cascadeResult.WorkerTier
		contextPayload["cascade_confidence"] = cascadeResult.Confidence
		s.publishStatus(ctx, jobID, "CONTEXT", contextPayload)
	}

	answer := cascadeResult.AnswerText
	// Pass docs (with web research) instead of retrievedOriginal (without web research)
	// so that web sources appear in the final output
	logging.Logger.Sugar().Infow("calling enforceVerification", "docs_count", len(docs), "has_web_docs", func() bool {
		for _, d := range docs {
			if strings.HasPrefix(d.GetDocId(), "web:") {
				return true
			}
		}
		return false
	}())
	finalAnswer, finalDocs, retried, variantLabel := s.enforceVerification(ctx, preparedQuery, plan, variant, workerRole, backend, docs, answer)
	if retried {
		logging.Logger.Sugar().Infow("rag answer regenerated after self-verify", "job_id", jobID, "session_id", sessionID)
	}
	logging.Logger.Sugar().Infow("after enforceVerification", "final_docs_count", len(finalDocs), "has_web_docs", func() bool {
		for _, d := range finalDocs {
			if strings.HasPrefix(d.GetDocId(), "web:") {
				return true
			}
		}
		return false
	}())
	docIDs := extractDocIDs(finalDocs)
	logging.Logger.Sugar().Infow("extracted docIDs", "count", len(docIDs), "ids", docIDs)
	answerInline := ensureInlineDocIDs(finalAnswer, docIDs)
	answerForSelfVerify := answerInline
	answerWithSources := appendSourcesWithURLs(answerInline, docIDs, finalDocs)
	retrieved := make([]*pb.Document, 0, len(finalDocs))
	for _, d := range finalDocs {
		retrieved = append(retrieved, &pb.Document{
			DocId:    d.GetDocId(),
			Content:  strings.TrimSpace(d.GetContent()),
			Metadata: d.GetMetadata(),
		})
	}
	if sessionID != "" && s.sessionMem != nil {
		go s.sessionMem.store(context.Background(), sessionID, query, answerWithSources, finalDocs)
		if selfVerifyEnabled() {
			go s.selfVerify(sessionID, answerForSelfVerify, variantLabel, tuningRole)
		}
	}

	// Comprehensive request summary for observability
	totalDuration := time.Since(requestStart)
	warpDocCount := 0
	webDocCount := 0
	for _, d := range finalDocs {
		if strings.HasPrefix(d.GetDocId(), "web:") || strings.HasPrefix(d.GetDocId(), "http") {
			webDocCount++
		} else {
			warpDocCount++
		}
	}
	logging.Logger.Sugar().Infow("orchestrator request summary",
		"job_id", jobID,
		"session_id", sessionID,
		"total_duration_ms", totalDuration.Milliseconds(),
		"query_length", len(query),
		"docs_warp", warpDocCount,
		"docs_web", webDocCount,
		"docs_total", len(finalDocs),
		"answer_length", len(finalAnswer),
		"verification_retried", retried,
		"worker_role", workerRole,
		"variant", variantLabel,
	)

	return &pb.QueryResponse{AnswerText: answerWithSources, RetrievedDocs: retrieved, SessionId: sessionID}, nil
}

func (s *Server) Generate(ctx context.Context, req *pb.GenerateRequest) (*pb.GenerateResponse, error) {
	jobID := uuid.NewString()
	role := strings.TrimSpace(req.GetRole())
	combined := s.assemblePrompt(ctx, req.GetPrompt(), req.GetTranslate(), PromptOptions{Role: role, Variant: "default"})
	mode := s.CurrentMode()
	if n := utf8.RuneCountInString(combined); n > 0 {
		metrics.PromptChars.WithLabelValues(mode).Observe(float64(n))
	}
	maxTok := int(req.GetMaxTokens())
	if maxTok <= 0 {
		maxTok = config.DefaultMaxTokens()
	}
	metrics.RequestedMaxTokens.WithLabelValues(mode).Observe(float64(maxTok))
	metrics.ActiveGenerations.WithLabelValues(mode).Inc()
	defer metrics.ActiveGenerations.WithLabelValues(mode).Dec()
	temp := req.GetTemperature()
	if temp < 0 {
		temp = 0
	}
	backend := s.selectBackend(mode)
	j := job{
		JobID:         jobID,
		Prompt:        combined,
		Timeout:       int(s.JobTimeout.Seconds()),
		PreferBackend: backend,
		MaxTokens:     maxTok,
		Temperature:   temp,
		Role:          role,
	}
	node := s.SelectWorker(role, backend)
	queue, err := s.enqueueJob(ctx, j, node)
	if err != nil {
		return nil, err
	}
	s.publishStatus(ctx, jobID, "QUEUED", map[string]any{"queue": queue, "node": node})
	logging.Logger.Sugar().Infow("job enqueued",
		"job_id", jobID,
		"node", node,
		"queue", queue,
		"max_tokens", maxTok,
		"temperature", temp,
		"role", role,
	)
	c, cancel := context.WithTimeout(ctx, s.JobTimeout)
	defer cancel()
	out, err := s.awaitResult(c, jobID)
	if err != nil {
		jobstatus.Publish(ctx, s.RDB, jobID, "FAILED", map[string]any{
			"node":  node,
			"error": err.Error(),
		})
		logging.Logger.Sugar().Errorw("job failed",
			"job_id", jobID,
			"node", node,
			"error", err,
		)
		return nil, err
	}
	s.publishStatus(ctx, jobID, "RESULT_READY", map[string]any{"node": node})
	if n := utf8.RuneCountInString(out); n > 0 {
		metrics.ResponseChars.WithLabelValues(mode).Observe(float64(n))
	}
	logging.Logger.Sugar().Infow("job completed",
		"job_id", jobID,
		"node", node,
	)
	return &pb.GenerateResponse{OutputText: out, Eos: true}, nil
}

func (s *Server) GenerateStream(req *pb.GenerateRequest, stream pb.LLMService_GenerateStreamServer) error {
	ctx, cancel := context.WithTimeout(stream.Context(), s.JobTimeout)
	defer cancel()
	jobID := uuid.NewString()
	role := strings.TrimSpace(req.GetRole())
	combined := s.assemblePrompt(ctx, req.GetPrompt(), req.GetTranslate(), PromptOptions{Role: role, Variant: "default"})
	mode := s.CurrentMode()
	if n := utf8.RuneCountInString(combined); n > 0 {
		metrics.PromptChars.WithLabelValues(mode).Observe(float64(n))
	}
	maxTok := int(req.GetMaxTokens())
	if maxTok <= 0 {
		maxTok = config.DefaultMaxTokens()
	}
	metrics.RequestedMaxTokens.WithLabelValues(mode).Observe(float64(maxTok))
	metrics.ActiveGenerations.WithLabelValues(mode).Inc()
	defer metrics.ActiveGenerations.WithLabelValues(mode).Dec()
	var emittedRunes int
	temp := req.GetTemperature()
	if temp < 0 {
		temp = 0
	}
	backend := s.selectBackend(mode)
	j := job{
		JobID:         jobID,
		Prompt:        combined,
		Timeout:       int(s.JobTimeout.Seconds()),
		PreferBackend: backend,
		MaxTokens:     maxTok,
		Temperature:   temp,
		Role:          role,
	}
	node := s.SelectWorker(role, backend)
	queue, err := s.enqueueJob(ctx, j, node)
	if err != nil {
		logging.Logger.Sugar().Errorw("enqueue failed",
			"job_id", jobID,
			"node", node,
			"error", err,
		)
		return err
	}
	s.publishStatus(ctx, jobID, "QUEUED", map[string]any{"queue": queue, "node": node})
	logging.Logger.Sugar().Infow("job enqueued",
		"job_id", jobID,
		"node", node,
		"queue", queue,
		"max_tokens", maxTok,
		"temperature", temp,
		"role", role,
	)
	pubsub := s.RDB.Subscribe(ctx, "stream:"+jobID)
	if _, err := pubsub.ReceiveTimeout(ctx, config.RedisPubSubTimeout()); err != nil {
		logging.Logger.Sugar().Errorw("stream subscribe failed",
			"job_id", jobID,
			"node", node,
			"error", err,
		)
		return err
	}
	defer pubsub.Close()
	ch := pubsub.Channel()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	defer func() {
		if emittedRunes > 0 {
			metrics.ResponseChars.WithLabelValues(mode).Observe(float64(emittedRunes))
		}
	}()
	for {
		select {
		case msg := <-ch:
			if msg != nil {
				if payload := msg.Payload; payload != "" {
					emittedRunes += utf8.RuneCountInString(payload)
				}
				if err := stream.Send(&pb.GenerateResponse{OutputText: msg.Payload, Eos: false}); err != nil {
					logging.Logger.Sugar().Errorw("stream send failed",
						"job_id", jobID,
						"node", node,
						"error", err,
					)
					return err
				}
			}
		case <-ticker.C:
			exists, _ := s.RDB.Exists(ctx, "result:"+jobID).Result()
			if exists == 1 {
				if err := stream.Send(&pb.GenerateResponse{OutputText: "", Eos: true}); err != nil {
					logging.Logger.Sugar().Errorw("stream send failed",
						"job_id", jobID,
						"node", node,
						"error", err,
					)
					return err
				}
				logging.Logger.Sugar().Infow("job completed",
					"job_id", jobID,
					"node", node,
				)
				return nil
			}
		case <-ctx.Done():
			logging.Logger.Sugar().Errorw("job cancelled",
				"job_id", jobID,
				"node", node,
				"error", ctx.Err(),
			)
			return ctx.Err()
		}
	}
}

func (s *Server) Transcribe(ctx context.Context, req *pb.TranscribeRequest) (*pb.TranscribeResponse, error) {
	if req.GetAudioPath() == "" {
		return nil, status.Error(codes.InvalidArgument, "audio_path required")
	}
	jobID := uuid.NewString()
	job := voice.Job{
		JobID:      jobID,
		AudioPath:  req.GetAudioPath(),
		Language:   req.GetLanguage(),
		SampleRate: int(req.GetSampleRate()),
		Channels:   int(req.GetChannels()),
		Prompt:     req.GetPrompt(),
		TimeoutSec: int(s.JobTimeout.Seconds()),
	}
	if err := s.enqueueVoiceJob(ctx, job); err != nil {
		return nil, err
	}
	wCtx, cancel := context.WithTimeout(ctx, s.JobTimeout)
	defer cancel()
	res, err := s.awaitJobResult(wCtx, jobID)
	if err != nil {
		return nil, err
	}
	resp := &pb.TranscribeResponse{Transcript: res.Output}
	if len(res.Segments) > 0 {
		segments := make([]*pb.TranscriptSegment, len(res.Segments))
		for i, seg := range res.Segments {
			segments[i] = &pb.TranscriptSegment{Start: float32(seg.Start), End: float32(seg.End), Text: seg.Text}
		}
		resp.Segments = segments
	}
	return resp, nil
}

func (s *Server) WakeWorker(ctx context.Context, req *pb.WakeWorkerRequest) (*pb.WakeWorkerReply, error) {
	err := wol.SendMagicPacket(req.GetMac(), req.GetIp(), s.WolPort)
	return &pb.WakeWorkerReply{Awake: err == nil}, err
}

func (s *Server) SetEnergyMode(ctx context.Context, req *pb.SetEnergyModeRequest) (*pb.SetEnergyModeReply, error) {
	mode := strings.TrimSpace(req.GetMode())
	if mode == "" {
		return nil, status.Error(codes.InvalidArgument, "mode required")
	}
	profile := energy.ParseProfile(mode)
	energy.SetCurrent(profile)
	s.Mode.Store(profile)
	return &pb.SetEnergyModeReply{Ok: true}, nil
}

// ensureConsumerGroups initializes Redis consumer groups for all job queues.
// This function is idempotent and safe to call multiple times - if a group
// already exists, the BUSYGROUP error is silently ignored.
//
// Best practices applied:
// - Uses MKSTREAM to automatically create the stream if it doesn't exist
// - Handles BUSYGROUP error gracefully (group already exists)
// - Creates groups starting from "$" (only new messages after group creation)
// - Logs success for operational visibility
func ensureConsumerGroups(rdb *redis.Client) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	type queueDef struct {
		stream string
		group  string
	}

	queues := []queueDef{
		{config.JobQueueBig(), "wrk-big"},
		{config.JobQueueSmall(), "wrk-small"},
		{config.JobQueueMicro(), "wrk-micro"},
		{config.JobQueueVoice(), "wrk-voice"},
	}

	for _, q := range queues {
		// XGROUP CREATE <stream> <group> $ MKSTREAM
		// $ = start consuming from end (only new messages)
		// MKSTREAM = create stream if it doesn't exist
		err := rdb.XGroupCreateMkStream(ctx, q.stream, q.group, "$").Err()
		if err != nil {
			// BUSYGROUP means the group already exists - this is fine
			if strings.Contains(err.Error(), "BUSYGROUP") {
				logging.Logger.Sugar().Debugf("consumer group %s for stream %s already exists (OK)", q.group, q.stream)
				continue
			}
			return fmt.Errorf("create consumer group %s for stream %s: %w", q.group, q.stream, err)
		}
		logging.Logger.Sugar().Infof("✓ created consumer group %s for stream %s", q.group, q.stream)
	}

	return nil
}
