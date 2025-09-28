// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package orchestrator

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/mfahsold/fluxibri_core/pkg/logging"

	gtranslate "github.com/bregydoc/gtranslate"
	json "github.com/goccy/go-json"
	"github.com/google/uuid"
	"sort"
	"github.com/mfahsold/fluxibri_core/pkg/backends"
	"github.com/mfahsold/fluxibri_core/pkg/config"
	deepresearch "github.com/mfahsold/fluxibri_core/pkg/deepresearch"
	"github.com/mfahsold/fluxibri_core/pkg/jobstatus"
	"github.com/mfahsold/fluxibri_core/pkg/metrics"
	"github.com/mfahsold/fluxibri_core/pkg/noderegistry"
	"github.com/mfahsold/fluxibri_core/pkg/scheduler"
	"github.com/mfahsold/fluxibri_core/pkg/voice"
	"github.com/mfahsold/fluxibri_core/pkg/wol"
	pb "github.com/mfahsold/fluxibri_core/proto/fluxibri/orchestrator"
	"github.com/redis/go-redis/v9"
	"github.com/spf13/viper"
	"google.golang.org/grpc"
	"google.golang.org/grpc/backoff"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/keepalive"
	"google.golang.org/grpc/status"
)

// retrieverCredsFromEnv loads TLS credentials for the retriever connection when
// RETRIEVER_CA or RETRIEVER_CERT/RETRIEVER_KEY are set. When no credentials are
// configured the function returns nil.
func retrieverCredsFromEnv() (credentials.TransportCredentials, error) {
	ca := os.Getenv("RETRIEVER_CA")
	certFile := os.Getenv("RETRIEVER_CERT")
	keyFile := os.Getenv("RETRIEVER_KEY")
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
	RDB         *redis.Client
	Retriever   pb.RetrieverClient
	RetrConn    *grpc.ClientConn
	WolPort     int
	Registry    noderegistry.Registry
	JobTimeout  time.Duration
	RetrTimeout time.Duration
	QueueMicro  string
	QueueSmall  string
	QueueBig    string
	QueueVoice  string
	Mode        atomic.Value
	Decorators  PromptDecorators
	poolCancel  context.CancelFunc
}

// NewServer creates a Server using environment configuration.
func NewServer(reg noderegistry.Registry, creds credentials.TransportCredentials) (*Server, error) {
	opts, err := config.RedisOptions()
	if err != nil {
		return nil, err
	}
	rdb := redis.NewClient(opts)
	c, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	if err := rdb.Ping(c).Err(); err != nil {
		cancel()
		return nil, err
	}
	cancel()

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
	}
	m := viper.GetString("ENERGY_MODE")
	if m == "" {
		m = "eco"
	}
	s.Mode.Store(m)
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

func sanitizeText(s string) string {
    s = strings.ReplaceAll(s, "{", "")
    s = strings.ReplaceAll(s, "}", "")
    return s
}

func getIntEnv(key string, def int) int {
    v := strings.TrimSpace(os.Getenv(key))
    if v == "" {
        return def
    }
    if n, err := strconv.Atoi(v); err == nil {
        return n
    }
    return def
}

func (s *Server) retrieveDocuments(ctx context.Context, query string, topK int, allowTranslate bool) ([]*pb.Document, error) {
	if topK <= 0 {
		topK = ctxTopK()
	}
	c, cancel := context.WithTimeout(ctx, s.RetrTimeout)
	resp, err := s.Retriever.Retrieve(c, &pb.RetrievalRequest{QueryText: query, TopK: int32(topK)})
	cancel()
	if err != nil {
		return nil, err
	}
	docs := resp.GetResults()
	if allowTranslate && len(docs) == 0 && translate != nil {
		if eng, tErr := translate(query); tErr == nil && eng != query {
			c2, cancel2 := context.WithTimeout(ctx, s.RetrTimeout)
			resp, err = s.Retriever.Retrieve(c2, &pb.RetrievalRequest{QueryText: eng, TopK: int32(topK)})
			cancel2()
			if err != nil {
				return nil, err
			}
			docs = resp.GetResults()
		}
	}
    // Optional cross-encoder reranking (lightweight overlap ranker)
    if os.Getenv("RERANK_ENABLE") == "1" && len(docs) > 1 {
        type scored struct{ d *pb.Document; s float32 }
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
    }
    return docs, nil
}

func (s *Server) renderPromptFromDocs(prompt string, docs []*pb.Document, opts PromptOptions) string {
    // Optional session summarisation: combine overflow docs into one short summary
    if maxDocs := getIntEnv("SUM_MAX_DOCS", 0); maxDocs > 0 && len(docs) > maxDocs {
        keep := docs[:maxDocs]
        rest := docs[maxDocs:]
        var sb strings.Builder
        budget := getIntEnv("SUM_CHAR_BUDGET", 400)
        for _, d := range rest {
            if budget <= 0 { break }
            t := strings.TrimSpace(d.GetContent())
            if t == "" { continue }
            if len(t) > 200 { t = t[:200] }
            if sb.Len() > 0 { sb.WriteString(" ") }
            if len(t) > budget { t = t[:budget] }
            sb.WriteString(t)
            budget -= len(t)
        }
        if sb.Len() > 0 {
            keep = append(keep, &pb.Document{DocId: "summary", Content: "Summary: " + sb.String()})
        }
        docs = keep
    }
    snippets := make([]string, 0, len(docs))
	for _, d := range docs {
		text := sanitizeText(strings.TrimSpace(d.GetContent()))
		if text != "" {
			snippets = append(snippets, text)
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
	return tmpl
}

func ctxTopK() int { return config.CTXTopK() }

const defaultPromptTemplate = "Answer precisely based on the documents.\n\n[CONTEXT]\n{context}\n\n[QUESTION]\n{prompt}"

// PromptOptions configure how assemblePrompt combines text snippets.
// PromptTemplate may contain the placeholders {context} and {prompt}.
// When empty, the SYSTEM_PROMPT environment variable is consulted and
// finally the defaultPromptTemplate fills in any remaining gaps.
type PromptOptions struct {
	PromptTemplate string
	Role           string
}

func (s *Server) assemblePrompt(ctx context.Context, prompt string, doTranslate bool, opts PromptOptions) string {
	docs, err := s.retrieveDocuments(ctx, prompt, ctxTopK(), doTranslate)
	if err != nil {
		logging.Logger.Sugar().Errorf("retriever error: %v", err)
	}
	return s.renderPromptFromDocs(prompt, docs, opts)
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
}

type jobResult struct {
	Output   string          `json:"output"`
	Error    string          `json:"error"`
	Segments []voice.Segment `json:"segments,omitempty"`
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
	if v, ok := s.Mode.Load().(string); ok && v != "" {
		return v
	}
	return "eco"
}

// SelectWorker chooses the target node for a job.
func (s *Server) SelectWorker(role, backend string) string {
	mode := s.CurrentMode()
	node, err := SelectWorker(s.Registry, s.RDB, s.hardwareInfo(), mode, role, backend)
	if err != nil {
		logging.Logger.Sugar().Warnf("scheduler fallback: %v", err)
		if mode == "performance" {
			return "worker_big"
		}
		return "worker_small"
	}
	metrics.JobsScheduled.WithLabelValues(node).Inc()
	return node
}

func (s *Server) Ping(ctx context.Context, req *pb.PingRequest) (*pb.PingReply, error) {
	return &pb.PingReply{Msg: "pong"}, nil
}

func (s *Server) Ask(ctx context.Context, req *pb.QueryRequest) (*pb.QueryResponse, error) {
	query := strings.TrimSpace(req.GetQueryText())
	if query == "" {
		return nil, status.Error(codes.InvalidArgument, "query_text is required")
	}
	topK := int(req.GetTopK())
	if topK <= 0 {
		topK = ctxTopK()
	}
	docs, err := s.retrieveDocuments(ctx, query, topK, true)
	if err != nil {
		logging.Logger.Sugar().Errorw("retrieval failed", "session_id", req.GetSessionId(), "error", err)
		return nil, status.Error(codes.Internal, "context retrieval failed")
	}
	promptText := s.renderPromptFromDocs(query, docs, PromptOptions{})
	jobID := uuid.NewString()
	mode := s.CurrentMode()
	backend := s.selectBackend(mode)
	j := job{
		JobID:         jobID,
		Prompt:        promptText,
		Timeout:       int(s.JobTimeout.Seconds()),
		PreferBackend: backend,
	}
	node := s.SelectWorker("", backend)
	queue, err := s.enqueueJob(ctx, j, node)
	if err != nil {
		logging.Logger.Sugar().Errorw("rag enqueue failed",
			"job_id", jobID,
			"session_id", req.GetSessionId(),
			"node", node,
			"error", err,
		)
		return nil, status.Error(codes.Internal, "rag enqueue failed")
	}
	logging.Logger.Sugar().Infow("rag job enqueued",
		"job_id", jobID,
		"session_id", req.GetSessionId(),
		"node", node,
		"queue", queue,
		"top_k", topK,
	)
	c, cancel := context.WithTimeout(ctx, s.JobTimeout)
	defer cancel()
	answer, err := s.awaitResult(c, jobID)
	if err != nil {
		code := codes.Internal
		switch {
		case errors.Is(err, context.DeadlineExceeded):
			code = codes.DeadlineExceeded
		case errors.Is(err, context.Canceled):
			code = codes.Canceled
		}
		logging.Logger.Sugar().Errorw("rag job failed",
			"job_id", jobID,
			"session_id", req.GetSessionId(),
			"node", node,
			"error", err,
		)
		return nil, status.Error(code, err.Error())
	}
	logging.Logger.Sugar().Infow("rag job completed",
		"job_id", jobID,
		"session_id", req.GetSessionId(),
		"node", node,
	)
	retrieved := make([]*pb.Document, 0, len(docs))
	for _, d := range docs {
		retrieved = append(retrieved, &pb.Document{
			DocId:    d.GetDocId(),
			Content:  strings.TrimSpace(d.GetContent()),
			Metadata: d.GetMetadata(),
		})
	}
	return &pb.QueryResponse{AnswerText: answer, RetrievedDocs: retrieved}, nil
}

func (s *Server) Generate(ctx context.Context, req *pb.GenerateRequest) (*pb.GenerateResponse, error) {
	jobID := uuid.NewString()
	role := strings.TrimSpace(req.GetRole())
	combined := s.assemblePrompt(ctx, req.GetPrompt(), req.GetTranslate(), PromptOptions{Role: role})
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
	combined := s.assemblePrompt(ctx, req.GetPrompt(), req.GetTranslate(), PromptOptions{Role: role})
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
	mode := req.GetMode()
	if mode == "" {
		return nil, status.Error(codes.InvalidArgument, "mode required")
	}
	s.Mode.Store(mode)
	os.Setenv("ENERGY_MODE", mode)
	return &pb.SetEnergyModeReply{Ok: true}, nil
}
