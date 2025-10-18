// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build cgo

package simpleworker

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/logging"

	json "github.com/goccy/go-json"

	"github.com/mfahsold/fluxibri_core/pkg/backends"
	"github.com/mfahsold/fluxibri_core/pkg/grpcutil"
	llmservice "github.com/mfahsold/fluxibri_core/pkg/llm_service"
	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"

	"github.com/mfahsold/fluxibri_core/pkg/metrics"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/mfahsold/fluxibri_core/pkg/flightrecorder"
	"github.com/mfahsold/fluxibri_core/pkg/jobstatus"
	"github.com/mfahsold/fluxibri_core/pkg/lora"

	cfgpkg "github.com/mfahsold/fluxibri_core/pkg/config"

	"github.com/mfahsold/fluxibri_core/pkg/backchannel"
	"github.com/mfahsold/fluxibri_core/pkg/warpstore/energy"
	"github.com/mfahsold/fluxibri_core/pkg/workerregistry"
	"github.com/mfahsold/fluxibri_core/pkg/workerutil"
	"github.com/spf13/viper"

	pb "github.com/mfahsold/fluxibri_core/proto/fluxibri/orchestrator"
)

// Fatalf is used for unrecoverable errors and can be replaced in tests.
var Fatalf = func(format string, args ...any) {
	logging.Logger.Sugar().Fatalf(format, args...)
}

// ServiceNew abstracts service creation for tests.
var ServiceNew = llmservice.NewFromEnv

// metaMix abstracts adapter mixing for tests and future error handling.
var metaMix = func(base lora.Adapter, adapters []lora.Adapter, weights []float32) (lora.Adapter, error) {
	return lora.MetaMix(base, adapters, weights), nil
}

var (
	bcClient    *backchannel.Client
	builderPool = &sync.Pool{
		New: func() any {
			return &strings.Builder{}
		},
	}
)

// newRedisClient abstracts redis.NewClient for testing.
var newRedisClient = redis.NewClient

var workerName string

// jobTimeoutUnit allows tests to scale timeout durations without introducing
// multi-second sleeps. Production code uses seconds.
var jobTimeoutUnit = time.Second

// Options configures a simple llama worker.
type Options struct {
	Name            string
	ModelEnv        string
	AltModelEnv     string
	QueueEnv        string
	DefaultQueue    string
	Creds           credentials.TransportCredentials
	Tier            string
	Models          []string
	WarmCache       bool
	Backends        []string
	EnableStreaming bool
}

type nodeMetadata struct {
	tier     string
	models   []string
	warm     bool
	backends []string
	zone     string // Availability zone for zone-aware routing
}

type config struct {
	redisAddr        string
	redisDB          int
	modelPath        string
	threads          int
	consumer         string
	queue            string
	llamaEndpoint    string
	maxRetries       int
	deadStream       string
	stopSeqs         []string
	claimMinIdle     time.Duration
	tier             string
	streamingEnabled bool
}

// WaitClient blocks until the backchannel finished cleaning up.
func WaitClient() {
	if bcClient != nil {
		bcClient.Wait()
		bcClient.Close()
		bcClient = nil
	}
}

// SendRequest forwards a context request to the backchannel.
func SendRequest(jobID, q string, k int) {
	if bcClient != nil {
		bcClient.Request(context.Background(), jobID, q, k)
	}
}

func checkModelPath(env, path string) {
	if env == "" {
		return
	}
	if path == "" {
		Fatalf("%s is unset; see docs/technical/guides/Environment.md", env)
	}
}

func loadConfig(opt Options) config {
	host := viper.GetString("REDIS_HOST")
	port := viper.GetString("REDIS_PORT")
	db := 0
	if u := viper.GetString("REDIS_URL"); u != "" {
		if opts, err := redis.ParseURL(u); err == nil {
			// Robustly parse host:port, including IPv6 forms like [::1]:6379
			h, p, err := net.SplitHostPort(opts.Addr)
			if err == nil {
				host = h
				port = p
			} else {
				// If no port present, keep existing port and treat full Addr as host
				host = opts.Addr
			}
			db = opts.DB
		}
	}
	if host == "" {
		host = "localhost"
	}
	if port == "" {
		port = "6379"
	}
	if v := viper.GetString("REDIS_DB"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			db = n
		}
	}
	threads, explicitThreads := workerutil.WorkerThreadCount("WORKER_THREADS")
	profile := energy.FromEnv()
	if !explicitThreads && profile.Mode != energy.Performance {
		cpus := runtime.NumCPU()
		if threads < cpus {
			logging.Logger.Sugar().Infow("energy mode capped worker threads",
				"mode", profile.String(),
				"threads", threads,
				"cpus", cpus,
			)
		}
	}
	consumer := viper.GetString("CONSUMER_NAME")
	if consumer == "" {
		consumer = strconv.Itoa(os.Getpid())
	}
	queue := viper.GetString(opt.QueueEnv)
	if queue == "" {
		queue = opt.DefaultQueue
	}
	path := viper.GetString(opt.ModelEnv)
	if path == "" && opt.AltModelEnv != "" {
		path = viper.GetString(opt.AltModelEnv)
	}
	// Use viper.SetDefault("LLAMA_SERVER_ENDPOINT", "http://localhost:8081") in config.LoadAll()
	endpoint := viper.GetString("LLAMA_SERVER_ENDPOINT")
	minIdle := 500 * time.Millisecond
	if v := strings.TrimSpace(viper.GetString("WORKER_CLAIM_MIN_IDLE_MS")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			minIdle = time.Duration(n) * time.Millisecond
		}
	}
	streamingEnabled := opt.EnableStreaming
	if raw := strings.TrimSpace(viper.GetString("WORKER_ENABLE_STREAMING")); raw != "" {
		if val, err := strconv.ParseBool(raw); err == nil {
			streamingEnabled = val
		} else {
			logging.Logger.Sugar().Warnw("invalid WORKER_ENABLE_STREAMING value", "value", raw, "error", err)
		}
	}
	return config{
		redisAddr:        host + ":" + port,
		redisDB:          db,
		modelPath:        path,
		threads:          threads,
		consumer:         consumer,
		queue:            queue,
		llamaEndpoint:    endpoint,
		maxRetries:       cfgpkg.WorkerMaxRetries(),
		deadStream:       cfgpkg.JobDeadLetterStream(),
		stopSeqs:         cfgpkg.StreamStopSequences(),
		claimMinIdle:     minIdle,
		tier:             strings.TrimSpace(opt.Tier),
		streamingEnabled: streamingEnabled,
	}
}

func preflightChecks(ctx context.Context, rdb *redis.Client) error {
	if viper.GetString("HF_TOKEN") == "" {
		logging.Logger.Sugar().Warnf("HF_TOKEN not set – private models may fail to download")
	}
	pingCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if err := rdb.Ping(pingCtx).Err(); err != nil {
		return fmt.Errorf("redis ping: %w", err)
	}
	if err := rdb.Set(ctx, "_probe", "1", time.Second).Err(); err != nil {
		logging.Logger.Sugar().Warnf("redis write probe failed: %v", err)
	}
	mods, err := rdb.Do(ctx, "MODULE", "LIST").Result()
	if err != nil {
		logging.Logger.Sugar().Warnf("redis module list: %v", err)
		return nil
	}
	if !strings.Contains(fmt.Sprint(mods), "search") {
		logging.Logger.Sugar().Warn("RediSearch module not loaded")
	}
	return nil
}

func handleJob(ctx context.Context, rdb *redis.Client, l llmservice.Service, cfg config, j job) {
	baseCtx := context.WithoutCancel(ctx)
	jobCtx := baseCtx
	var cancel context.CancelFunc
	var timeout time.Duration

	if j.Timeout > 0 {
		timeout = time.Duration(j.Timeout) * jobTimeoutUnit
		jobCtx, cancel = context.WithTimeoutCause(baseCtx, timeout, fmt.Errorf("job timeout %v exceeded", timeout))
	} else {
		// Use tier-specific timeout based on job role to match orchestrator expectations
		timeout = cfgpkg.JobTimeout()
		switch strings.ToLower(j.Role) {
		case "micro":
			timeout = cfgpkg.JobTimeoutMicro()
		case "small":
			timeout = cfgpkg.JobTimeoutSmall()
		case "big":
			timeout = cfgpkg.JobTimeoutBig()
		}

		// Optional auto-scaling of job timeout based on requested max_tokens
		// and a target tokens/sec hint. Enable by setting JOB_TIMEOUT_AUTO=1.
		if viper.GetString("JOB_TIMEOUT_AUTO") == "1" {
			// default targets: 15 tps, +5s overhead
			tps := 15.0
			if v := strings.TrimSpace(viper.GetString("WORKER_TARGET_TPS")); v != "" {
				if f, err := strconv.ParseFloat(v, 64); err == nil && f > 0 {
					tps = f
				}
			}
			tokens := j.MaxTokens
			if tokens <= 0 {
				tokens = cfgpkg.DefaultMaxTokens()
			}
			// Compute seconds required and add small overhead
			secs := (float64(tokens) / tps) + 5.0
			d := time.Duration(secs*1000.0) * time.Millisecond
			if d > timeout {
				timeout = d
			}
		}
		jobCtx, cancel = context.WithTimeoutCause(baseCtx, timeout, fmt.Errorf("role-based timeout %v exceeded for role=%s", timeout, j.Role))
	}
	defer cancel()

	// DEBUG: Log context timeout configuration
	if deadline, ok := jobCtx.Deadline(); ok {
		logging.Logger.Sugar().Infow("🔧 JOB_CONTEXT_CREATED",
			"job_id", j.JobID,
			"timeout_seconds", timeout.Seconds(),
			"deadline", deadline.Format(time.RFC3339),
			"role", j.Role,
		)
	}

	start := time.Now()
	if j.Queue == "" {
		j.Queue = cfg.queue
	}
	attempt := j.Attempts
	maxRetries := cfg.maxRetries
	generatingFields := map[string]any{
		"queue":       j.Queue,
		"worker":      cfg.consumer,
		"max_tokens":  j.MaxTokens,
		"temperature": j.Temperature,
		"role":        j.Role,
		"start_ts":    start.UTC().Format(time.RFC3339Nano),
		"attempt":     attempt,
	}
	if maxRetries > 0 {
		generatingFields["max_retries"] = maxRetries
	}
	jobstatus.Publish(jobCtx, rdb, j.JobID, "GENERATING", generatingFields)
	logging.Logger.Sugar().Infow("generation started",
		"job_id", j.JobID,
		"queue", j.Queue,
		"max_tokens", j.MaxTokens,
		"temperature", j.Temperature,
		"role", j.Role,
	)

	timer := prometheus.NewTimer(metrics.JobDuration.WithLabelValues(workerName))
	defer timer.ObserveDuration()

	// load optional adapters before generation
	if len(j.Adapters) > 0 {
		var ads []lora.Adapter
		for _, p := range j.Adapters {
			ad, err := loadAdapter(p)
			if err != nil {
				logging.Logger.Sugar().Warnf("load adapter %s: %v", p, err)
				continue
			}
			ads = append(ads, ad)
		}
		if len(ads) > 0 {
			w := make([]float32, len(ads))
			for i := range w {
				w[i] = 1
			}
			if _, err := metaMix(nil, ads, w); err != nil {
				logging.Logger.Sugar().Errorf("mix adapters: %v", err)
			}
		}
	}

	builder := builderPool.Get().(*strings.Builder)
	builder.Reset()
	defer builderPool.Put(builder)

	builder.Grow(len(j.Prompt) + 512)
	flushInterval := cfgpkg.StreamFlushInterval()
	flushChars := cfgpkg.StreamFlushChars()
	progressInterval := cfgpkg.StreamProgressInterval()
	progressTokens := cfgpkg.StreamProgressTokens()
	logTokens := viper.GetBool("LOG_TOKEN_STREAM")
	// Mini-optimization: coalesce tiny token publishes to reduce Pub/Sub overhead.
	var pubBuf strings.Builder
	lastFlush := time.Now()
	lastProgressLog := start
	lastProgressTokens := 0
	var emittedTokens int
	streamingEnabled := cfg.streamingEnabled
	flush := func() {
		if !streamingEnabled || pubBuf.Len() == 0 {
			return
		}
		s := pubBuf.String()
		pubBuf.Reset()
		// Publish with a short timeout to avoid wedging on stalled connections
		pubCtx, pubCancel := context.WithTimeout(jobCtx, cfgpkg.RedisPubSubTimeout())
		defer pubCancel()
		if err := rdb.Publish(pubCtx, "stream:"+j.JobID, s).Err(); err != nil {
			logging.Logger.Sugar().Warnf("publish: %v", err)
		}
	}
	stopSeqs := cfg.stopSeqs
	maxStopLen := 0
	for _, seq := range stopSeqs {
		if l := len(seq); l > maxStopLen {
			maxStopLen = l
		}
	}
	pendingTail := ""
	emitText := func(text string) {
		if text == "" {
			return
		}
		if logTokens {
			logging.Logger.Sugar().Infow("token emit",
				"job_id", j.JobID,
				"chunk", text,
			)
		}
		builder.WriteString(text)
		if streamingEnabled {
			pubBuf.WriteString(text)
			if needsImmediateFlush(text) || pubBuf.Len() >= flushChars || time.Since(lastFlush) >= flushInterval {
				flush()
				lastFlush = time.Now()
			}
		}
	}

	// Parse grammar rules if provided for constrained decoding
	var grammar *llmservice.Grammar
	if j.GrammarRules != "" {
		grammar = &llmservice.Grammar{
			Name:  "job_grammar",
			Rules: j.GrammarRules,
		}
		logging.Logger.Sugar().Infow("[GRAMMAR] Using constrained decoding for job",
			"job_id", j.JobID,
			"rules_length", len(j.GrammarRules),
		)
	}

	opts := llmservice.GenerateOptions{
		Threads:       cfg.threads,
		MaxTokens:     j.MaxTokens,
		Temperature:   j.Temperature,
		Role:          j.Role,
		StopSequences: cfg.stopSeqs,
		Grammar:       grammar,
	}
	// DEBUG: Log actual stop sequences being used
	logging.Logger.Sugar().Infow("🔍 DEBUG_STOP_SEQUENCES",
		"job_id", j.JobID,
		"stop_sequences", cfg.stopSeqs,
		"stop_count", len(cfg.stopSeqs),
		"max_stop_len", maxStopLen,
	)
	var steeringSvc llmservice.SteeringService
	if advice := j.LatentAdvice; advice != nil && len(advice.Vector) > 0 {
		if svc, ok := l.(llmservice.SteeringService); ok {
			steerCfg := llmservice.SteeringConfig{
				LayerStart: advice.LayerStart,
				LayerEnd:   advice.LayerEnd,
				Gain:       advice.Gain,
				Vector:     advice.Vector,
				Payload:    llmservice.NewDenseSteeringPayload(advice.Vector),
			}
			if err := svc.ApplySteering(steerCfg); err != nil {
				logging.Logger.Sugar().Warnw("[WORKER_STEERING_FAILED] Failed to apply steering vector",
					"job_id", j.JobID,
					"error", err,
				)
			} else {
				steeringSvc = svc
				tier := cfg.tier
				if tier == "" {
					tier = "unknown"
				}
				steeringMetrics := metrics.PrepareLatentSteeringBatch(tier)
				steeringMetrics.IncApplied()
				steeringMetrics.ObserveGain(float64(advice.Gain))
				logging.Logger.Sugar().Infow("[WORKER_STEERING_APPLIED] Steering vector applied successfully",
					"job_id", j.JobID,
					"layer_start", steerCfg.LayerStart,
					"layer_end", steerCfg.LayerEnd,
					"gain", steerCfg.Gain,
					"vec_dim", len(steerCfg.Vector),
				)
			}
		}
	}
	defer func() {
		if steeringSvc != nil {
			steeringSvc.DisableSteering()
			logging.Logger.Sugar().Infow("[WORKER_STEERING_REMOVED] Steering disabled after generation",
				"job_id", j.JobID,
			)
		}
	}()

	// DEBUG: Log before generation starts
	logging.Logger.Sugar().Infow("🚀 STARTING_GENERATION",
		"job_id", j.JobID,
		"prompt_length", len(j.Prompt),
		"prompt_preview", truncatePreview(j.Prompt, 300),
		"max_tokens", opts.MaxTokens,
		"temperature", opts.Temperature,
		"role", opts.Role,
		"threads", opts.Threads,
		"stop_sequences", opts.StopSequences,
		"ctx_valid", jobCtx.Err() == nil,
		"service_type", fmt.Sprintf("%T", l),
	)

	// TIMING: Track Time-to-First-Token (TTFT) and token generation rate
	genStart := time.Now()
	var ttft time.Duration
	ttftRecorded := false
	var tokenTimes []time.Time

	err := l.Generate(jobCtx, j.Prompt, opts, func(tok string) bool {
		// TIMING: Record TTFT on first token
		if !ttftRecorded {
			ttft = time.Since(genStart)
			ttftRecorded = true
			logging.Logger.Sugar().Infow("⏱️ TIMING_TTFT",
				"job_id", j.JobID,
				"ttft_ms", ttft.Milliseconds(),
				"prompt_length", len(j.Prompt),
			)
			logging.Logger.Sugar().Infow("🔍 FIRST_TOKEN_CALLBACK",
				"job_id", j.JobID,
				"token", tok,
				"ctx_err", jobCtx.Err(),
				"ctx_cause", context.Cause(jobCtx),
			)
		}

		// TIMING: Track token generation times for windowed rate calculation
		tokenTimes = append(tokenTimes, time.Now())

		if jobCtx.Err() != nil {
			logging.Logger.Sugar().Warnw("🔴 CALLBACK_STOPPED_BY_CONTEXT",
				"job_id", j.JobID,
				"ctx_err", jobCtx.Err(),
				"ctx_cause", context.Cause(jobCtx),
				"emitted_tokens", emittedTokens,
				"token_was", tok,
			)
			return false
		}
		if logTokens {
			logging.Logger.Sugar().Infow("token stream",
				"job_id", j.JobID,
				"piece", tok,
			)
		}
		pendingTail += tok
		emittedTokens++

		// TIMING: Log windowed token generation rate every 10 tokens
		if len(tokenTimes) >= 10 && len(tokenTimes)%10 == 0 {
			window := tokenTimes[len(tokenTimes)-10:]
			windowDuration := window[len(window)-1].Sub(window[0])
			if windowDuration > 0 {
				windowRate := float64(len(window)-1) / windowDuration.Seconds()
				logging.Logger.Sugar().Infow("⏱️ TIMING_TOKEN_RATE",
					"job_id", j.JobID,
					"tokens_emitted", emittedTokens,
					"window_tokens", len(window)-1,
					"window_duration_ms", windowDuration.Milliseconds(),
					"window_rate_tps", windowRate,
				)
			}
		}

		logNow := time.Since(lastProgressLog) >= progressInterval
		if !logNow && emittedTokens-lastProgressTokens >= progressTokens {
			logNow = true
		}
		if logNow {
			elapsed := time.Since(start)
			deltaTokens := emittedTokens - lastProgressTokens
			deltaMs := time.Since(lastProgressLog).Milliseconds()
			var rate float64
			if deltaMs > 0 && deltaTokens >= 0 {
				rate = float64(deltaTokens) * 1000 / float64(deltaMs)
			}
			logging.Logger.Sugar().Infow("generation streaming",
				"job_id", j.JobID,
				"tokens", emittedTokens,
				"elapsed_ms", elapsed.Milliseconds(),
				"delta_tokens", deltaTokens,
				"rate_tps", rate,
			)
			progressFields := map[string]any{
				"queue":        j.Queue,
				"worker":       cfg.consumer,
				"tokens":       emittedTokens,
				"elapsed_ms":   elapsed.Milliseconds(),
				"delta_tokens": deltaTokens,
				"rate_tps":     rate,
				"max_tokens":   j.MaxTokens,
				"temperature":  j.Temperature,
				"role":         j.Role,
				"attempt":      attempt,
			}
			if maxRetries > 0 {
				progressFields["max_retries"] = maxRetries
			}
			jobstatus.Publish(jobCtx, rdb, j.JobID, "PROGRESS", progressFields)
			lastProgressLog = time.Now()
			lastProgressTokens = emittedTokens
		}
		stopIdx := -1
		if len(stopSeqs) > 0 {
			for _, stop := range stopSeqs {
				if stop == "" {
					continue
				}
				if idx := strings.Index(pendingTail, stop); idx >= 0 {
					if stopIdx == -1 || idx < stopIdx {
						stopIdx = idx
					}
				}
			}
		}
		if stopIdx >= 0 {
			safe := pendingTail[:stopIdx]
			if safe != "" {
				emitText(safe)
			}
			pendingTail = ""
			if pubBuf.Len() > 0 {
				flush()
				lastFlush = time.Now()
			}
			return false
		}
		if maxStopLen > 0 {
			if len(pendingTail) > maxStopLen {
				emitLen := len(pendingTail) - maxStopLen
				safe := pendingTail[:emitLen]
				if safe != "" {
					emitText(safe)
				}
				pendingTail = pendingTail[emitLen:]
			}
		} else if pendingTail != "" {
			emitText(pendingTail)
			pendingTail = ""
		}
		return true
	})

	// DEBUG: Log generation completion WITH builder state
	genEnd := time.Now()
	totalGenDuration := genEnd.Sub(genStart)
	tokenGenDuration := totalGenDuration - ttft
	currentBuilderContent := builder.String()

	// TIMING: Log comprehensive latency breakdown
	var avgTokenRate float64
	if emittedTokens > 0 && tokenGenDuration > 0 {
		avgTokenRate = float64(emittedTokens) / tokenGenDuration.Seconds()
	}
	logging.Logger.Sugar().Infow("⏱️ TIMING_BREAKDOWN",
		"job_id", j.JobID,
		"ttft_ms", ttft.Milliseconds(),
		"token_gen_ms", tokenGenDuration.Milliseconds(),
		"total_gen_ms", totalGenDuration.Milliseconds(),
		"tokens_emitted", emittedTokens,
		"avg_rate_tps", avgTokenRate,
		"breakdown_pct", map[string]float64{
			"ttft":      float64(ttft) / float64(totalGenDuration) * 100,
			"token_gen": float64(tokenGenDuration) / float64(totalGenDuration) * 100,
		},
	)

	logging.Logger.Sugar().Infow("🏁 GENERATION_COMPLETED",
		"job_id", j.JobID,
		"error", err,
		"emitted_tokens", emittedTokens,
		"builder_length", len(currentBuilderContent),
		"builder_preview", truncatePreview(currentBuilderContent, 200),
		"pending_tail_length", len(pendingTail),
		"pending_tail", pendingTail,
		"ctx_err", jobCtx.Err(),
		"ctx_cause", context.Cause(jobCtx),
		"duration_ms", time.Since(start).Milliseconds(),
	)

	if pendingTail != "" {
		logging.Logger.Sugar().Infow("🔧 EMITTING_PENDING_TAIL",
			"job_id", j.JobID,
			"pending_tail_length", len(pendingTail),
			"pending_tail", pendingTail,
		)
		emitText(pendingTail)
		pendingTail = ""
	}
	if err != nil {
		logging.Logger.Sugar().Errorf("predict error: %v", err)
		durationMs := time.Since(start).Milliseconds()
		queueName := j.Queue
		if queueName == "" {
			queueName = cfg.queue
		}
		if maxRetries > 0 && attempt < maxRetries {
			retryJob := j
			retryJob.Attempts = attempt + 1
			retryJob.Queue = queueName
			retryFields := map[string]any{
				"queue":       queueName,
				"worker":      cfg.consumer,
				"error":       err.Error(),
				"attempt":     retryJob.Attempts,
				"max_retries": maxRetries,
				"duration_ms": durationMs,
			}
			jobstatus.Publish(baseCtx, rdb, j.JobID, "RETRYING", retryFields)
			if payload, marshalErr := json.Marshal(retryJob); marshalErr == nil {
				retryCtx, cancelRetry := context.WithTimeout(baseCtx, cfgpkg.RedisPubSubTimeout())
				retryErr := rdb.XAdd(retryCtx, &redis.XAddArgs{Stream: queueName, Values: map[string]any{"data": string(payload)}}).Err()
				cancelRetry()
				if retryErr == nil {
					logging.Logger.Sugar().Infow("job scheduled for retry",
						"job_id", j.JobID,
						"queue", queueName,
						"attempt", retryJob.Attempts,
					)
					return
				}
				logging.Logger.Sugar().Errorw("job retry enqueue failed",
					"job_id", j.JobID,
					"queue", queueName,
					"attempt", retryJob.Attempts,
					"error", retryErr,
				)
			} else {
				logging.Logger.Sugar().Errorw("job retry marshal failed",
					"job_id", j.JobID,
					"error", marshalErr,
				)
			}
		}
		logging.Logger.Sugar().Infow("generation finished",
			"job_id", j.JobID,
			"status", "error",
			"duration_ms", durationMs,
			"tokens", emittedTokens,
		)
		failureFields := map[string]any{
			"queue":       queueName,
			"worker":      cfg.consumer,
			"error":       err.Error(),
			"duration_ms": durationMs,
			"tokens":      emittedTokens,
			"end_ts":      time.Now().UTC().Format(time.RFC3339Nano),
			"attempt":     attempt,
		}
		if maxRetries > 0 {
			failureFields["max_retries"] = maxRetries
		}
		failureFields["dead_letter"] = true
		jobstatus.Publish(baseCtx, rdb, j.JobID, "FAILED", failureFields)

		// ENHANCEMENT: Include partial output in error result for cascade escalation
		// This allows orchestrator to use partial results when escalating to higher tier
		errPayload, _ := json.Marshal(map[string]any{
			"error":  err.Error(),
			"output": builder.String(), // Include partial result for cascade
		})
		resultCtx, cancelResult := context.WithTimeout(baseCtx, 2*time.Second)
		if pushErr := rdb.RPush(resultCtx, "result:"+j.JobID, string(errPayload)).Err(); pushErr != nil {
			logging.Logger.Sugar().Errorf("rpush error result: %v", pushErr)
		}
		cancelResult()
		deadData := map[string]any{
			"error":    err.Error(),
			"queue":    queueName,
			"attempts": attempt,
		}
		if payload, marshalErr := json.Marshal(j); marshalErr == nil {
			deadData["data"] = string(payload)
		} else {
			logging.Logger.Sugar().Errorw("dead-letter marshal failed",
				"job_id", j.JobID,
				"error", marshalErr,
			)
		}
		deadCtx, cancelDead := context.WithTimeout(baseCtx, cfgpkg.RedisPubSubTimeout())
		if err := rdb.XAdd(deadCtx, &redis.XAddArgs{Stream: cfg.deadStream, Values: deadData}).Err(); err != nil {
			logging.Logger.Sugar().Errorw("dead-letter enqueue failed",
				"job_id", j.JobID,
				"stream", cfg.deadStream,
				"error", err,
			)
		}
		cancelDead()
		return
	}
	// final flush
	flush()
	answer := builder.String()

	// DEBUG: Log answer extraction and validation
	logging.Logger.Sugar().Infow("📝 ANSWER_EXTRACTED",
		"job_id", j.JobID,
		"answer_length", len(answer),
		"answer_preview", truncatePreview(answer, 500),
		"answer_is_empty", answer == "",
		"emitted_tokens_total", emittedTokens,
	)

	// Extract token metrics from LLM service if available
	tokenMetrics := l.GetLastMetrics()

	// Build result with token metrics if available
	resultData := map[string]any{"output": answer}
	if tokenMetrics != nil {
		resultData["prompt_tokens"] = tokenMetrics.PromptTokens
		resultData["completion_tokens"] = tokenMetrics.CompletionTokens
		resultData["total_tokens"] = tokenMetrics.TotalTokens
		resultData["tokens_per_second"] = tokenMetrics.TokensPerSecond
		resultData["generation_ms"] = tokenMetrics.GenerationMS

		// DEBUG: Log token metrics
		logging.Logger.Sugar().Infow("📊 TOKEN_METRICS",
			"job_id", j.JobID,
			"prompt_tokens", tokenMetrics.PromptTokens,
			"completion_tokens", tokenMetrics.CompletionTokens,
			"total_tokens", tokenMetrics.TotalTokens,
			"tokens_per_second", tokenMetrics.TokensPerSecond,
			"generation_ms", tokenMetrics.GenerationMS,
		)
	} else {
		logging.Logger.Sugar().Warnw("⚠️ NO_TOKEN_METRICS",
			"job_id", j.JobID,
			"service_type", fmt.Sprintf("%T", l),
		)
	}

	res, marshalErr := json.Marshal(resultData)
	if marshalErr != nil {
		logging.Logger.Sugar().Errorw("❌ RESULT_MARSHAL_FAILED",
			"job_id", j.JobID,
			"error", marshalErr,
			"result_data_keys", getMapKeys(resultData),
		)
	}

	// DEBUG: Log serialized result
	logging.Logger.Sugar().Infow("📦 RESULT_MARSHALED",
		"job_id", j.JobID,
		"result_bytes", len(res),
		"result_preview", truncatePreview(string(res), 300),
		"marshal_error", marshalErr,
	)
	// use the parent context so the partial result is stored even when the
	// job times out
	saveCtx, cancelSave := context.WithTimeout(baseCtx, 2*time.Second)
	defer cancelSave()
	resultKey := "result:" + j.JobID
	logging.Logger.Sugar().Debugw("storing result",
		"job_id", j.JobID,
		"result_key", resultKey,
		"result_bytes", len(res),
	)
	if err := rdb.RPush(saveCtx, resultKey, string(res)).Err(); err != nil {
		logging.Logger.Sugar().Errorf("rpush failed: %v", err)
	} else {
		logging.Logger.Sugar().Infow("result stored successfully",
			"job_id", j.JobID,
			"result_key", resultKey,
		)
	}
	metrics.JobsProcessed.WithLabelValues(workerName).Inc()
	durationMs := time.Since(start).Milliseconds()
	logging.Logger.Sugar().Infow("generation finished",
		"job_id", j.JobID,
		"status", "ok",
		"queue", j.Queue,
		"duration_ms", durationMs,
		"tokens", emittedTokens,
	)
	completedFields := map[string]any{
		"queue":       j.Queue,
		"worker":      cfg.consumer,
		"duration_ms": durationMs,
		"tokens":      emittedTokens,
		"end_ts":      time.Now().UTC().Format(time.RFC3339Nano),
		"attempt":     attempt,
	}
	if maxRetries > 0 {
		completedFields["max_retries"] = maxRetries
	}
	jobstatus.Publish(baseCtx, rdb, j.JobID, "COMPLETED", completedFields)
}

// Run starts the worker loop with the given options.
func Run(ctx context.Context, opt Options, ready chan<- struct{}) error {
	workerName = opt.Name
	flightrecorder.Start()
	if _, err := metrics.Start(":"+cfgpkg.PrometheusPort(), nil); err != nil {
		logging.Logger.Sugar().Errorf("metrics listen: %v", err)
	}
	defer metrics.Stop(context.Background())
	metrics.JobDuration.WithLabelValues(workerName)
	metrics.JobsProcessed.WithLabelValues(workerName)
	cfg := loadConfig(opt)
	checkModelPath(opt.ModelEnv, cfg.modelPath)

	// Bare-metal tuning: cap Go scheduler threads and propagate thread hints to
	// native backends. This helps CPU-first backends (bitnet/llama.cpp) run with
	// predictable core usage on small edge nodes.
	workerutil.ApplyThreadHints(cfg.threads)

	streamBlock := cfgpkg.RedisStreamBlock()
	if streamBlock <= 0 {
		streamBlock = time.Second
	}
	readTimeout := streamBlock + cfgpkg.RedisPubSubTimeout()
	if readTimeout < streamBlock {
		readTimeout = streamBlock + time.Second
	}
	claimInterval := streamBlock / 2
	if claimInterval < 500*time.Millisecond {
		claimInterval = 500 * time.Millisecond
	}

	if ctx.Err() != nil {
		return ctx.Err()
	}

	rdb := newRedisClient(&redis.Options{
		Addr:        cfg.redisAddr,
		DB:          cfg.redisDB,
		Password:    viper.GetString("REDIS_PASSWORD"),
		PoolSize:    cfgpkg.RedisPoolSize(),
		PoolTimeout: cfgpkg.RedisPoolTimeout(),
	})
	defer rdb.Close()
	cancelPool := metrics.ExportRedisPoolStats(workerName, rdb)
	defer cancelPool()
	if err := preflightChecks(ctx, rdb); err != nil {
		return err
	}

	orchHost := viper.GetString("ORCHESTRATOR_HOST")
	if orchHost == "" {
		orchHost = "localhost"
	}
	orchPort := viper.GetString("ORCHESTRATOR_GRPC_PORT")
	if orchPort == "" {
		orchPort = "9000"
	}
	var dialCreds credentials.TransportCredentials
	if opt.Creds != nil {
		dialCreds = opt.Creds
	} else {
		dialCreds = insecure.NewCredentials()
	}
	opts := grpcutil.DefaultDialOptions(dialCreds)
	if logging.GRPCEnabled() {
		opts = append(opts,
			grpc.WithUnaryInterceptor(logging.UnaryClientInterceptor),
			grpc.WithStreamInterceptor(logging.StreamClientInterceptor),
		)
	}
	conn, err := grpc.Dial(orchHost+":"+orchPort, opts...)
	if err != nil {
		return fmt.Errorf("grpc dial: %w", err)
	}
	defer conn.Close()
	nrClient := pb.NewNodeRegistryClient(conn)
	bcEnabled := strings.ToLower(viper.GetString("ENABLE_BACKCHANNEL")) == "true"
	if bcEnabled {
		stub := pb.NewBackchannelServiceClient(conn)
		c, err := backchannel.StartClient(ctx, stub, rdb, logging.Logger)
		if err != nil {
			logging.Logger.Sugar().Errorf("backchannel init: %v", err)
		} else {
			bcClient = c
		}
	}
	meta := registerNode(ctx, nrClient, opt)
	if viper.GetString("HW_INIT_UPDATE") != "1" {
		nrClient.UpdateHardwareInfo(ctx, &pb.UpdateHardwareInfoRequest{
			Name: opt.Name,
			Info: workerutil.CollectHardwareInfo(),
		})
	}
	hb := workerutil.EnvDuration("HEARTBEAT_INTERVAL_SEC", 30*time.Second)
	hw := workerutil.EnvDuration("HW_UPDATE_INTERVAL_SEC", 5*time.Minute)
	workerutil.StartHardwareUpdate(ctx, nrClient, opt.Name, hw)
	workerutil.StartHeartbeat(ctx, nrClient, opt.Name, hb)

	ip := viper.GetString("NODE_IP")
	if ip == "" {
		ip = workerutil.DetectIP()
	}
	ttl := cfgpkg.NodeTTL()
	// Mirror NodeRegistry metadata into WorkerRegistry so routing can rely on a single source.
	workerregistry.Register(ctx, rdb, opt.Name, workerregistry.Worker{
		Addr:      ip,
		Tier:      meta.tier,
		Models:    meta.models,
		Backends:  meta.backends,
		WarmCache: meta.warm,
	}, ttl)
	go func() {
		t := time.NewTicker(hb)
		defer t.Stop()
		for {
			select {
			case <-t.C:
				workerregistry.Heartbeat(ctx, rdb, opt.Name, ttl)
			case <-ctx.Done():
				return
			}
		}
	}()

	group := "wrk-" + strings.TrimPrefix(opt.Name, "worker_")
	if err := rdb.XGroupCreateMkStream(ctx, cfg.queue, group, "0").Err(); err != nil {
		// treat cancelled contexts as graceful exit during short test runs
		if errors.Is(err, context.Canceled) || strings.Contains(strings.ToLower(err.Error()), "deadline exceeded") {
			return err
		}
		if !strings.Contains(err.Error(), "BUSYGROUP") {
			logging.Logger.Sugar().Fatal(err)
		}
	}
	// Claim any orphaned jobs before entering the main loop.
	claimPending(ctx, rdb, cfg.queue, group, cfg.consumer, cfg.claimMinIdle, readTimeout)
	if ctx.Err() != nil {
		return ctx.Err()
	}

	cacheSetting := viper.GetString("ENABLE_KV_CACHE")
	if cacheSetting == "" {
		cacheSetting = strings.TrimSpace(os.Getenv("ENABLE_KV_CACHE"))
	}
	useCache := cacheSetting == "1"
	var l llmservice.Service
	if useCache {
		l, err = ServiceNew(cfg.modelPath)
		if err != nil {
			return fmt.Errorf("model load %s: %w", cfg.modelPath, err)
		}
		defer l.Close()
	}
	svcMu := sync.Mutex{}
	svcPool := make(map[string]llmservice.Service)
	defer func() {
		svcMu.Lock()
		for key, svc := range svcPool {
			if svc != nil {
				_ = svc.Close()
			}
			delete(svcPool, key)
		}
		svcMu.Unlock()
	}()
	getService := func(pref string) (llmservice.Service, error) {
		norm := strings.ToLower(strings.TrimSpace(pref))
		// Check if FLUXIBRI_BACKEND forces a specific backend (e.g., llama-server, onnx, vllm)
		// If so, don't use the cached CGO llama service
		backendEnv := strings.ToLower(viper.GetString("FLUXIBRI_BACKEND"))
		forceHTTPBackend := backendEnv == "llama-server" || backendEnv == "vllm" || backendEnv == "tensorrt" || backendEnv == "onnx"

		logging.Logger.Sugar().Debugf("getService: pref=%s norm=%s backendEnv=%s forceHTTPBackend=%v useCache=%v",
			pref, norm, backendEnv, forceHTTPBackend, useCache)

		if useCache && (norm == "" || norm == "llama" || norm == "llama.cpp") && !forceHTTPBackend {
			logging.Logger.Sugar().Debugf("getService: returning cached CGO llama service")
			return l, nil
		}
		key := norm
		if key == "" || key == "llama.cpp" {
			key = "llama"
		}
		svcMu.Lock()
		existing, ok := svcPool[key]
		svcMu.Unlock()
		if ok && existing != nil {
			return existing, nil
		}
		var created llmservice.Service
		var createErr error
		switch key {
		case "bitnet":
			logging.Logger.Sugar().Debugf("getService: creating BitNet service for %s", cfg.modelPath)
			created, createErr = llmservice.NewBitNetService(cfg.modelPath)
			if createErr != nil {
				logging.Logger.Sugar().Infof("bitnet backend unavailable, falling back to default: %v", createErr)
				created, createErr = ServiceNew(cfg.modelPath)
			}
		case "llama":
			logging.Logger.Sugar().Debugf("getService: calling ServiceNew (will respect FLUXIBRI_BACKEND=%s) for %s", backendEnv, cfg.modelPath)
			created, createErr = ServiceNew(cfg.modelPath)
		default:
			logging.Logger.Sugar().Debugf("getService: default case, calling ServiceNew for %s", cfg.modelPath)
			created, createErr = ServiceNew(cfg.modelPath)
		}
		if createErr != nil {
			return nil, createErr
		}
		svcMu.Lock()
		svcPool[key] = created
		svcMu.Unlock()
		return created, nil
	}

	idCh := make(chan string, 100)
	// Optional oneshot mode: process exactly one job, then exit.
	oneShot := strings.TrimSpace(viper.GetString("WORKER_ONESHOT")) == "1" || strings.TrimSpace(viper.GetString("WORKER_EXIT_AFTER_JOB")) == "1"
	// Optional idle shutdown: exit after being idle for the configured duration.
	idleExit := cfgpkg.WorkerIdleExit()
	lastActivity := time.Now()
	go autoClaim(ctx, rdb, cfg.queue, group, cfg.consumer, idCh, readTimeout, claimInterval, cfg.claimMinIdle)
	go func() {
		t := time.NewTicker(claimInterval)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				claimPendingXA(ctx, rdb, cfg.queue, group, cfg.consumer, idCh, readTimeout, cfg.claimMinIdle)
			}
		}
	}()
	if ready != nil {
		select {
		case ready <- struct{}{}:
		default:
		}
	}

	maxBackoff := cfgpkg.RedisStreamBackoff()
	if streamBlock > 0 && (maxBackoff <= 0 || maxBackoff > streamBlock) {
		maxBackoff = streamBlock
	}
	if maxBackoff < 200*time.Millisecond {
		maxBackoff = 200 * time.Millisecond
	}
	readBackoff := workerutil.NewExponentialBackoff(200*time.Millisecond, maxBackoff)
	pending := true
	logJobClaim := func(source string, j job) {
		logging.Logger.Sugar().Infow("job claimed",
			"job_id", j.JobID,
			"queue", cfg.queue,
			"source", source,
		)
	}
	ackMessages := func(ids ...string) {
		if len(ids) == 0 {
			return
		}
		ackCtx, cancelAck := context.WithTimeout(context.Background(), cfgpkg.RedisPubSubTimeout())
		defer cancelAck()
		if _, err := rdb.XAck(ackCtx, cfg.queue, group, ids...).Result(); err != nil {
			logging.Logger.Sugar().Warnw("ack failed",
				"queue", cfg.queue,
				"ids", ids,
				"error", err,
			)
		}
	}
	for {
		select {
		case <-ctx.Done():
			WaitClient()
			_ = metrics.Stop(context.Background())
			return nil
		case id, ok := <-idCh:
			if !ok {
				idCh = nil
				continue
			}
			// Skip if the entry is no longer pending for this group (already ACKed).
			if idleExit > 0 && time.Since(lastActivity) > idleExit {
				logging.Logger.Sugar().Infof("worker idle for %v — exiting", time.Since(lastActivity))
				WaitClient()
				_ = metrics.Stop(context.Background())
				return nil
			}
			// Guard against duplicate processing by verifying the ID is still pending.
			ctxPend, cancelPend := context.WithTimeout(ctx, cfgpkg.RedisPubSubTimeout())
			pendings, err := rdb.XPendingExt(ctxPend, &redis.XPendingExtArgs{Stream: cfg.queue, Group: group, Start: id, End: id, Count: 1}).Result()
			cancelPend()
			if err == nil && len(pendings) == 0 {
				// Already ACKed elsewhere; skip.
				continue
			}
			ctxMsg, cancelMsg := context.WithTimeout(ctx, cfgpkg.RedisPubSubTimeout())
			msgs, err := rdb.XRange(ctxMsg, cfg.queue, id, id).Result()
			cancelMsg()
			if err != nil {
				logging.Logger.Sugar().Debugw("pending range error",
					"queue", cfg.queue,
					"id", id,
					"error", err,
				)
				continue
			}
			if len(msgs) == 0 {
				logging.Logger.Sugar().Debugw("pending range empty",
					"queue", cfg.queue,
					"id", id,
				)
				continue
			}
			msg := msgs[0]
			var val string
			if raw, ok := msg.Values["data"]; ok {
				switch v := raw.(type) {
				case string:
					val = v
				case []byte:
					val = string(v)
				default:
					logging.Logger.Sugar().Warnw("pending entry unexpected data type",
						"queue", cfg.queue,
						"entry_id", msg.ID,
						"type", fmt.Sprintf("%T", raw),
					)
				}
			}
			if val == "" {
				ackMessages(id)
				logging.Logger.Sugar().Warnw("pending entry missing data",
					"queue", cfg.queue,
					"entry_id", msg.ID,
				)
				continue
			}
			var j job
			if json.Unmarshal([]byte(val), &j) != nil || j.JobID == "" {
				ackMessages(id)
				continue
			}
			if j.Queue == "" {
				j.Queue = cfg.queue
			}
			logJobClaim("claim-pending", j)
			claimedFields := map[string]any{
				"queue":   j.Queue,
				"worker":  cfg.consumer,
				"attempt": j.Attempts,
			}
			if cfg.maxRetries > 0 {
				claimedFields["max_retries"] = cfg.maxRetries
			}
			jobstatus.Publish(ctx, rdb, j.JobID, "CLAIMED", claimedFields)
			_ = workerregistry.IncActiveJobs(ctx, rdb, opt.Name)
			pref := strings.ToLower(strings.TrimSpace(j.PreferBackend))
			svc, svcErr := getService(pref)
			if svcErr != nil {
				logging.Logger.Sugar().Errorf("model load: %v", svcErr)
				ackMessages(id)
				_ = workerregistry.DecActiveJobs(ctx, rdb, opt.Name)
				continue
			}
			handleJob(ctx, rdb, svc, cfg, j)
			lastActivity = time.Now()
			_ = workerregistry.DecActiveJobs(ctx, rdb, opt.Name)
			ackMessages(id)
			logging.Logger.Sugar().Debugw("job ack",
				"job_id", j.JobID,
				"queue", cfg.queue,
			)
			readBackoff.Reset()
			if oneShot {
				logging.Logger.Sugar().Info("oneshot mode: processed one job, exiting")
				WaitClient()
				_ = metrics.Stop(context.Background())
				return nil
			}
			continue
		default:
		}
		id := ">"
		if pending {
			id = "0"
		}
		if idleExit > 0 && time.Since(lastActivity) > idleExit {
			logging.Logger.Sugar().Infof("worker idle for %v — exiting", time.Since(lastActivity))
			WaitClient()
			_ = metrics.Stop(context.Background())
			return nil
		}
		ctxRead, cancel := context.WithTimeout(ctx, readTimeout)
		res, err := rdb.XReadGroup(ctxRead, &redis.XReadGroupArgs{
			Group:    group,
			Consumer: cfg.consumer,
			Streams:  []string{cfg.queue, id},
			Count:    1,
			Block:    streamBlock,
		}).Result()
		cancel()
		if err != nil {
			if errors.Is(err, context.DeadlineExceeded) {
				readBackoff.Reset()
				pending = false
				continue
			}
			if ctx.Err() != nil {
				WaitClient()
				_ = metrics.Stop(context.Background())
				return nil
			}
			if err == redis.Nil {
				readBackoff.Reset()
				if pending {
					pending = false
				}
				continue
			}
			logging.Logger.Sugar().Errorf("read error: %v", err)
			delay := readBackoff.Next()
			time.Sleep(delay)
			continue
		}
		readBackoff.Reset()
		if len(res) == 0 {
			pending = false
			continue
		}
		totalMessages := 0
		for _, strm := range res {
			totalMessages += len(strm.Messages)
		}
		if totalMessages == 0 {
			pending = false
			continue
		}
		logging.Logger.Sugar().Debugw("stream read",
			"queue", cfg.queue,
			"streams", len(res),
			"messages", totalMessages,
			"pending", pending,
		)
		for _, strm := range res {
			if len(strm.Messages) == 0 {
				continue
			}
			logging.Logger.Sugar().Debugw("stream batch",
				"queue", cfg.queue,
				"stream", strm.Stream,
				"message_count", len(strm.Messages),
			)
			// batch acknowledgements for this page to reduce round-trips
			var ackIDs []string
			for _, msg := range strm.Messages {
				var val string
				if raw, ok := msg.Values["data"]; ok {
					switch v := raw.(type) {
					case string:
						val = v
					case []byte:
						val = string(v)
					default:
						logging.Logger.Sugar().Warnw("stream entry unexpected data type",
							"queue", cfg.queue,
							"entry_id", msg.ID,
							"type", fmt.Sprintf("%T", raw),
						)
					}
				}
				if val == "" {
					logging.Logger.Sugar().Warnw("stream entry missing data",
						"queue", cfg.queue,
						"entry_id", msg.ID,
					)
					ackIDs = append(ackIDs, msg.ID)
					continue
				}
				var j job
				if err := json.Unmarshal([]byte(val), &j); err != nil {
					logging.Logger.Sugar().Warnw("invalid job payload",
						"queue", cfg.queue,
						"entry_id", msg.ID,
						"error", err,
					)
					ackIDs = append(ackIDs, msg.ID)
					continue
				}
				if j.JobID == "" {
					logging.Logger.Sugar().Warnw("missing job id",
						"queue", cfg.queue,
						"entry_id", msg.ID,
					)
					ackIDs = append(ackIDs, msg.ID)
					continue
				}
				logging.Logger.Sugar().Debugw("job payload parsed",
					"job_id", j.JobID,
					"queue", cfg.queue,
				)
				if j.Queue == "" {
					j.Queue = cfg.queue
				}
				logJobClaim("stream", j)
				claimedFields := map[string]any{
					"queue":   j.Queue,
					"worker":  cfg.consumer,
					"attempt": j.Attempts,
				}
				if cfg.maxRetries > 0 {
					claimedFields["max_retries"] = cfg.maxRetries
				}
				jobstatus.Publish(ctx, rdb, j.JobID, "CLAIMED", claimedFields)
				_ = workerregistry.IncActiveJobs(ctx, rdb, opt.Name)
				pref := strings.ToLower(strings.TrimSpace(j.PreferBackend))
				svc, svcErr := getService(pref)
				if svcErr != nil {
					logging.Logger.Sugar().Errorf("model load: %v", svcErr)
					_ = workerregistry.DecActiveJobs(ctx, rdb, opt.Name)
					ackMessages(msg.ID)
					continue
				}
				handleJob(ctx, rdb, svc, cfg, j)
				lastActivity = time.Now()
				_ = workerregistry.DecActiveJobs(ctx, rdb, opt.Name)
				ackIDs = append(ackIDs, msg.ID)
			}
			if len(ackIDs) > 0 {
				// Acknowledge all processed messages in one call
				ackMessages(ackIDs...)
				logging.Logger.Sugar().Debugw("job ack",
					"job_ids", ackIDs,
					"queue", cfg.queue,
				)
			}
			if oneShot {
				logging.Logger.Sugar().Info("oneshot mode: processed one job, exiting")
				WaitClient()
				_ = metrics.Stop(context.Background())
				return nil
			}
		}
	}
}

// helper types below remain unexported

type job struct {
	JobID         string                   `json:"job_id"`
	Prompt        string                   `json:"prompt"`
	Adapters      []string                 `json:"adapters,omitempty"`
	Timeout       int                      `json:"timeout,omitempty"`
	PreferBackend string                   `json:"prefer_backend,omitempty"`
	MaxTokens     int                      `json:"max_tokens,omitempty"`
	Temperature   float32                  `json:"temperature,omitempty"`
	Role          string                   `json:"role,omitempty"`
	Queue         string                   `json:"queue,omitempty"`
	Attempts      int                      `json:"attempts,omitempty"`
	LatentAdvice  *workerutil.LatentAdvice `json:"latent_advice,omitempty"`
	GrammarRules  string                   `json:"grammar_rules,omitempty"` // GBNF grammar for constrained decoding
}

// loraCache stores loaded adapters to avoid repeated file I/O.
var loraCache = make(map[string]lora.Adapter)
var loraMutex sync.RWMutex

// loadAdapter parses a whitespace separated list of floats from path.
// It now uses a cache to avoid reading and parsing the same file multiple times.
func loadAdapter(path string) (lora.Adapter, error) {
	loraMutex.RLock()
	if adapter, ok := loraCache[path]; ok {
		loraMutex.RUnlock()
		return adapter, nil
	}
	loraMutex.RUnlock()

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	fields := strings.Fields(string(data))
	out := make(lora.Adapter, len(fields))
	for i, f := range fields {
		v, err := strconv.ParseFloat(f, 32)
		if err != nil {
			return nil, err
		}
		out[i] = float32(v)
	}

	loraMutex.Lock()
	loraCache[path] = out
	loraMutex.Unlock()

	return out, nil
}

// registerNode sends node details to the orchestrator. Set NODE_IP to
// override the detected address when auto-detection fails.
func registerNode(ctx context.Context, client pb.NodeRegistryClient, opt Options) nodeMetadata {
	ip := viper.GetString("NODE_IP")
	if ip == "" {
		ip = workerutil.DetectIP()
	}
	meta := nodeMetadataFromEnv(opt)
	// Retry with exponential backoff until registration succeeds or the
	// context is cancelled. This helps when the orchestrator starts slightly
	// later or experiences a brief restart.
	bo := workerutil.NewExponentialBackoff(500*time.Millisecond, 30*time.Second)
	for {
		if ctx.Err() != nil {
			return meta
		}
		c, cancel := context.WithTimeout(ctx, 10*time.Second)
		_, err := client.RegisterNode(c, &pb.RegisterNodeRequest{
			Name:      opt.Name,
			Ip:        ip,
			Mac:       workerutil.DetectMAC(),
			Tier:      meta.tier,
			Models:    meta.models,
			WarmCache: meta.warm,
			Backends:  meta.backends,
			Zone:      meta.zone,
		})
		cancel()
		if err == nil {
			return meta
		}
		d := bo.Next()
		logging.Logger.Sugar().Warnf("node registration retry in %s: %v", d, err)
		select {
		case <-time.After(d):
		case <-ctx.Done():
			return meta
		}
	}
}

func nodeMetadataFromEnv(opt Options) nodeMetadata {
	tier := strings.TrimSpace(viper.GetString("NODE_TIER"))
	if tier == "" {
		tier = strings.TrimSpace(opt.Tier)
	}
	models := parseModelList(viper.GetString("NODE_MODELS"))
	if len(models) == 0 && len(opt.Models) > 0 {
		models = parseModelSlice(opt.Models)
	}
	warm := opt.WarmCache
	if raw := viper.GetString("NODE_WARM_CACHE"); raw != "" {
		if parsed, err := strconv.ParseBool(raw); err == nil {
			warm = parsed
		}
	}
	backends := parseBackendList(viper.GetString("NODE_BACKENDS"))
	if len(backends) == 0 && len(opt.Backends) > 0 {
		backends = parseBackendSlice(opt.Backends)
	}
	if len(backends) == 0 {
		backends = defaultBackendList()
	}
	zone := strings.TrimSpace(viper.GetString("NODE_ZONE"))
	if zone == "" {
		zone = "default" // Default zone for backward compatibility
	}
	return nodeMetadata{
		tier:     strings.ToLower(tier),
		models:   models,
		warm:     warm,
		backends: backends,
		zone:     zone,
	}
}

func parseModelList(raw string) []string {
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	return normalizeModels(parts)
}

func parseModelSlice(values []string) []string {
	return normalizeModels(values)
}

func parseBackendList(raw string) []string {
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	return backends.Normalize(parts)
}

func parseBackendSlice(values []string) []string {
	return backends.Normalize(values)
}

func defaultBackendList() []string {
	backend := strings.TrimSpace(viper.GetString("FLUXIBRI_BACKEND"))
	if backend == "" {
		backend = "llama"
	}
	return backends.Normalize([]string{backend})
}

func needsImmediateFlush(text string) bool {
	for i := 0; i < len(text); i++ {
		switch text[i] {
		case ' ', '\n', '\t', '.':
			return true
		}
	}
	return false
}

// truncatePreview truncates a string for logging preview
func truncatePreview(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "... (truncated)"
}

// getMapKeys returns keys from a map for debugging
func getMapKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	return keys
}

func normalizeModels(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(values))
	out := make([]string, 0, len(values))
	for _, v := range values {
		if m := strings.TrimSpace(v); m != "" {
			key := strings.ToLower(m)
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			out = append(out, m)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// backends.Normalize handles canonical backend metadata. Legacy helpers removed.

func claimPending(ctx context.Context, rdb *redis.Client, stream, group, consumer string, idle, timeout time.Duration) {
	opCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	pendings, err := rdb.XPendingExt(opCtx, &redis.XPendingExtArgs{
		Stream: stream,
		Group:  group,
		Start:  "-",
		End:    "+",
		Count:  10,
		Idle:   idle,
	}).Result()
	if err != nil && err != redis.Nil {
		logging.Logger.Sugar().Warnf("xpending: %v", err)
		return
	}
	if len(pendings) == 0 && idle > 0 {
		// miniredis doesn't track idle times accurately, so retry without filter
		pendings, err = rdb.XPendingExt(opCtx, &redis.XPendingExtArgs{
			Stream: stream,
			Group:  group,
			Start:  "-",
			End:    "+",
			Count:  10,
		}).Result()
		if err != nil && err != redis.Nil {
			logging.Logger.Sugar().Warnf("xpending fallback: %v", err)
			return
		}
	}
	for _, p := range pendings {
		metrics.RedisClaimIdle.WithLabelValues(workerName).Observe(p.Idle.Seconds())
	}
	if len(pendings) == 0 {
		// retry with auto claim when no entries were returned but
		// the stream still contains messages
		if n, _ := rdb.XLen(opCtx, stream).Result(); n > 0 {
			metrics.RedisClaimRetries.WithLabelValues(workerName, "autoclaim_empty").Inc()
			claimPendingXA(ctx, rdb, stream, group, consumer, nil, timeout, idle)
		}
		return
	}
	ids := make([]string, 0, len(pendings))
	for _, p := range pendings {
		ids = append(ids, p.ID)
	}
	if _, err := rdb.XClaim(opCtx, &redis.XClaimArgs{
		Stream:   stream,
		Group:    group,
		Consumer: consumer,
		MinIdle:  idle,
		Messages: ids,
	}).Result(); err != nil {
		logging.Logger.Sugar().Warnf("xclaim: %v", err)
	}
}

func claimPendingXA(ctx context.Context, rdb *redis.Client, stream, group, consumer string, out chan<- string, timeout, minIdle time.Duration) {
	opCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	msgs, _, err := rdb.XAutoClaim(opCtx, &redis.XAutoClaimArgs{
		Stream:   stream,
		Group:    group,
		Consumer: consumer,
		Start:    "0-0",
		MinIdle:  minIdle,
		Count:    10,
	}).Result()
	if err != nil {
		if err == redis.Nil || strings.Contains(err.Error(), "unknown command") {
			metrics.RedisClaimRetries.WithLabelValues(workerName, "xautoclaim_fallback").Inc()
			claimPending(ctx, rdb, stream, group, consumer, minIdle, timeout)
		} else {
			logging.Logger.Sugar().Warnf("xautoclaim: %v", err)
		}
		return
	}
	for _, m := range msgs {
		if out == nil {
			continue
		}
		select {
		case out <- m.ID:
		case <-ctx.Done():
			return
		}
	}
}

func autoClaim(ctx context.Context, rdb *redis.Client, stream, group, consumer string, out chan<- string, timeout, interval, minIdle time.Duration) {
	if interval <= 0 {
		interval = 500 * time.Millisecond
	}
	t := time.NewTicker(interval)
	defer t.Stop()
	defer close(out)
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		for {
			opCtx, cancel := context.WithTimeout(ctx, timeout)
			ids, next, err := rdb.XAutoClaimJustID(opCtx, &redis.XAutoClaimArgs{
				Stream:   stream,
				Group:    group,
				Consumer: consumer,
				Start:    "0-0",
				MinIdle:  minIdle,
				Count:    100,
			}).Result()
			cancel()
			if err != nil {
				if err == redis.Nil || strings.Contains(err.Error(), "unknown command") {
					metrics.RedisClaimRetries.WithLabelValues(workerName, "autoclaim_recover").Inc()
					claimPending(ctx, rdb, stream, group, consumer, minIdle, timeout)
				} else {
					metrics.RedisClaimRetries.WithLabelValues(workerName, "autoclaim_error").Inc()
					logging.Logger.Sugar().Warnf("xautoclaim: %v", err)
				}
				break
			}
			for _, id := range ids {
				select {
				case out <- id:
				case <-ctx.Done():
					return
				}
			}
			if len(ids) < 100 || next == "0-0" {
				break
			}
		}
	}
}
