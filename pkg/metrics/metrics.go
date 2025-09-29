// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package metrics

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/redis/go-redis/v9"
)

var (
	JobsProcessed = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "worker_jobs_total",
		Help: "Number of jobs processed by the worker",
	}, []string{"worker"})
	JobDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "worker_job_duration_seconds",
		Help:    "Time spent processing a job",
		Buckets: prometheus.DefBuckets,
	}, []string{"worker"})
	VoiceWakeEvents = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "voice_wake_events_total",
		Help: "Wake-word activations observed by the voice worker",
	}, []string{"worker"})
	VoiceWakeTimestamp = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "voice_wake_last_timestamp",
		Help: "Unix timestamp (seconds) of the last wake-word event per worker",
	}, []string{"worker"})
	VoiceWakeLatency = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "voice_wake_latency_seconds",
		Help:    "Latency between wake-word activation and completed transcript",
		Buckets: []float64{0.25, 0.5, 0.75, 1, 1.5, 2, 3, 5, 8, 13},
	}, []string{"worker"})
	VoiceStreamsActive = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "voice_streams_active",
		Help: "Active duplex voice streams by transport",
	}, []string{"transport"})
	VoiceWebRTCPeersActive = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "voice_webrtc_peers_active",
		Help: "Current active WebRTC peers handled by the voice service",
	})
	VoiceStreamFirstPartialLatency = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "voice_stream_first_partial_seconds",
		Help:    "Time from stream start until first transcript is emitted",
		Buckets: []float64{0.1, 0.25, 0.5, 1, 1.5, 2, 3, 5},
	}, []string{"transport"})
	VoiceStreamCompletionLatency = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "voice_stream_completion_seconds",
		Help:    "Time from stream start until final transcript delivery",
		Buckets: []float64{0.25, 0.5, 1, 1.5, 2, 3, 5, 8, 13},
	}, []string{"transport"})
	VoiceFallbacks = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "voice_stream_fallback_total",
		Help: "Count of voice streaming fallbacks by reason",
	}, []string{"reason"})
	JobsScheduled = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "orchestrator_jobs_scheduled_total",
		Help: "Jobs assigned to workers by the orchestrator",
	}, []string{"worker"})
	ModelSyncs = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "orchestrator_model_sync_total",
		Help: "Number of successful model syncs",
	}, []string{"model"})
	PromptChars = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "orchestrator_prompt_chars",
		Help:    "Rune-length of prompts sent to workers",
		Buckets: []float64{32, 64, 128, 256, 512, 1024, 2048, 4096, 8192},
	}, []string{"mode"})
	ResponseChars = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "orchestrator_response_chars",
		Help:    "Rune-length of responses returned by workers",
		Buckets: []float64{32, 64, 128, 256, 512, 1024, 2048, 4096, 8192},
	}, []string{"mode"})
	RequestedMaxTokens = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "orchestrator_requested_max_tokens",
		Help:    "Max token caps requested per generation",
		Buckets: []float64{32, 64, 128, 256, 512, 768, 1024, 1536, 2048},
	}, []string{"mode"})
	ActiveGenerations = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "orchestrator_active_generations",
		Help: "Concurrent generation jobs handled by the orchestrator",
	}, []string{"mode"})
	SessionMemorySentences = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "session_memory_sentences_total",
		Help: "Number of session sentences persisted for chat memory",
	}, []string{"store"})
	SessionMemoryLoads = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "session_memory_loads_total",
		Help: "Number of session memory loads performed",
	}, []string{"store"})
	SelfVerifyDocs = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "self_verify_docs",
		Help:    "Document hits returned during post-answer self verification",
		Buckets: []float64{0.5, 1.5, 2.5, 3.5, 5.5, 8.5},
	}, []string{"variant"})

	LLMTokenRate = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "llm_generation_tokens_per_second",
		Help:    "Observed tokens per second reported by the backend",
		Buckets: []float64{5, 10, 20, 30, 40, 60, 80, 120, 160, 220, 320},
	}, []string{"backend"})
	LLMGenerationLatency = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "llm_generation_latency_seconds",
		Help:    "End-to-end generation latency reported by the backend",
		Buckets: []float64{0.25, 0.5, 0.75, 1, 1.5, 2, 3, 5, 8, 13, 21},
	}, []string{"backend"})
	LLMSpecAcceptance = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "llm_speculative_acceptance_ratio",
		Help:    "Ratio of accepted speculative tokens over drafted tokens",
		Buckets: []float64{0.25, 0.5, 0.65, 0.8, 0.9, 0.95, 0.98, 0.995, 1},
	}, []string{"backend"})

	MemvidOperationEnergy = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "memvid_operation_energy_joules",
		Help:    "Energy consumed per memvid operation",
		Buckets: []float64{1e-5, 5e-5, 1e-4, 5e-4, 1e-3, 5e-3, 1e-2, 5e-2, 0.1, 0.5, 1, 2, 5},
	}, []string{"operation", "status"})
	MemvidOperationDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "memvid_operation_duration_seconds",
		Help:    "Wall-clock time spent per memvid operation when monitoring is enabled",
		Buckets: []float64{1e-3, 5e-3, 1e-2, 5e-2, 0.1, 0.25, 0.5, 1, 2, 5, 10, 30},
	}, []string{"operation", "status"})

	WarpDecodeDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "warp_decode_seconds",
		Help:    "Latency of chroma refinement by mode",
		Buckets: []float64{5e-4, 1e-3, 2.5e-3, 5e-3, 1e-2, 2.5e-2, 5e-2, 0.1, 0.2},
	}, []string{"mode"})
	WarpRefineCandidates = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "warp_refine_candidates_total",
		Help: "Total candidates refined per mode",
	}, []string{"mode"})
	WarpEnergyJoules = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "warp_energy_joules_total",
		Help: "Estimated joules consumed by Warp-Core retrieval by mode",
	}, []string{"mode"})
	WarpGPURefineDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "warp_gpu_refine_seconds",
		Help:    "Latency of Warp-Core GPU refinement attempts by mode/outcome",
		Buckets: []float64{5e-4, 1e-3, 2.5e-3, 5e-3, 1e-2, 2.5e-2, 5e-2, 0.1, 0.2, 0.5},
	}, []string{"mode", "outcome"})
	WarpGPURefineFallbacks = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "warp_gpu_refine_fallback_total",
		Help: "Count of Warp-Core GPU refine fallbacks by reason",
	}, []string{"reason"})
	WarpTauAdjust = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "warp_tau_adjust_total",
		Help: "Count of adaptive tau adjustments grouped by energy mode and direction",
	}, []string{"energy_mode", "direction"})

	// Scheduler metrics track background task execution.
	TasksScheduled = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "scheduler_tasks_total",
		Help: "Number of tasks scheduled for execution",
	}, []string{"scheduler"})
	TaskDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "scheduler_task_duration_seconds",
		Help:    "Time spent executing a scheduled task",
		Buckets: prometheus.DefBuckets,
	}, []string{"scheduler"})
	// Redis connection metrics
	RedisPoolSize = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "redis_pool_size",
		Help: "Total connections in the Redis pool",
	}, []string{"service"})
	RedisPoolInUse = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "redis_pool_in_use",
		Help: "Connections currently in use",
	}, []string{"service"})
	RedisClaimIdle = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "worker_claim_pending_idle_seconds",
		Help:    "Observed idle duration of Redis stream entries before claim",
		Buckets: []float64{0.005, 0.01, 0.05, 0.1, 0.2, 0.5, 1, 2, 5, 10},
	}, []string{"worker"})
	RedisClaimRetries = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "worker_claim_retries_total",
		Help: "Count of Redis claim retries by reason",
	}, []string{"worker", "reason"})

	// Build pipeline metrics
	BuildJobs = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "build_jobs_total",
		Help: "Number of build jobs by outcome",
	}, []string{"result"})
	BuildDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "build_duration_seconds",
		Help:    "Total duration of docker buildx bake runs",
		Buckets: prometheus.DefBuckets,
	}, []string{"builder"})
	CacheExportDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "build_cache_export_seconds",
		Help:    "Duration of cache export phases",
		Buckets: prometheus.DefBuckets,
	}, []string{"target", "kind"})

	// Power budget configured via Honey Badger negotiation API
	PowerBudget = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "power_budget",
		Help: "Current configured global power budget (units as configured)",
	})
	once sync.Once
	srv  *http.Server
	addr string
	reg  *prometheus.Registry
	stop func(context.Context) error

	// StartServer launches the HTTP server. It can be replaced in tests.
	StartServer = func(addr string, h http.Handler) (*http.Server, string, func(context.Context) error, error) {
		ln, err := net.Listen("tcp", addr)
		if err != nil {
			return nil, "", nil, err
		}
		srv := &http.Server{Handler: h}
		a := ln.Addr().String()
		go func() {
			log.Printf("prometheus exporter on %s", a)
			if e := srv.Serve(ln); e != nil && !errors.Is(e, http.ErrServerClosed) {
				log.Printf("metrics server: %v", e)
			}
		}()
		return srv, a, srv.Shutdown, nil
	}
	// DefaultStartServer exposes the default implementation for tests.
	DefaultStartServer = StartServer
)

// Start launches the exporter on the given address. Pass ":0" to listen on an
// ephemeral port. The function is idempotent and returns the actual address the
// server bound to.
func Start(listenAddr string, customReg *prometheus.Registry) (string, error) {
	var err error
	once.Do(func() {
		if customReg == nil {
			reg = prometheus.NewRegistry()
			reg.MustRegister(collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))
			reg.MustRegister(collectors.NewGoCollector())
		} else {
			reg = customReg
		}
		reg.MustRegister(
			JobsProcessed,
			JobDuration,
			VoiceWakeEvents,
			VoiceWakeTimestamp,
			VoiceWakeLatency,
			VoiceStreamsActive,
			VoiceWebRTCPeersActive,
			VoiceStreamFirstPartialLatency,
			VoiceStreamCompletionLatency,
			VoiceFallbacks,
			JobsScheduled,
			ModelSyncs,
			PromptChars,
			ResponseChars,
			RequestedMaxTokens,
			ActiveGenerations,
			SessionMemorySentences,
			SessionMemoryLoads,
			SelfVerifyDocs,
			LLMTokenRate,
			LLMGenerationLatency,
			LLMSpecAcceptance,
			MemvidOperationEnergy,
			MemvidOperationDuration,
			WarpDecodeDuration,
			WarpRefineCandidates,
			WarpEnergyJoules,
			WarpGPURefineDuration,
			WarpGPURefineFallbacks,
			WarpTauAdjust,
			TasksScheduled,
			TaskDuration,
			RedisPoolSize,
			RedisPoolInUse,
			RedisClaimIdle,
			RedisClaimRetries,
			BuildJobs,
			BuildDuration,
			CacheExportDuration,
			PowerBudget,
		)
		var ctrl func(context.Context) error
		var laddr string
		srv, laddr, ctrl, err = StartServer(listenAddr, promhttp.HandlerFor(reg, promhttp.HandlerOpts{}))
		if err != nil {
			return
		}
		addr = laddr
		stop = ctrl
	})
	return addr, err
}

// Stop shuts down the metrics HTTP server.
// Stop shuts down the metrics HTTP exporter.
// Stop shuts down the metrics HTTP exporter and resets the global state so a
// new exporter can be started in the same process.
func Stop(ctx context.Context) error {
	if stop == nil {
		return nil
	}
	err := stop(ctx)
	srv, reg = nil, nil
	addr = ""
	stop = nil
	once = sync.Once{}
	return err
}

// Addr returns the metrics server address or an empty string when the server
// is not running.
func Addr() string {
	return addr
}

// ExportRedisPoolStats updates Redis connection gauges at the given interval.
// The returned cancel function stops the updater.
func ExportRedisPoolStats(name string, rdb interface{ PoolStats() *redis.PoolStats }) context.CancelFunc {
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		t := time.NewTicker(5 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				s := rdb.PoolStats()
				RedisPoolSize.WithLabelValues(name).Set(float64(s.TotalConns))
				inUse := float64(s.TotalConns - s.IdleConns)
				RedisPoolInUse.WithLabelValues(name).Set(inUse)
			}
		}
	}()
	return cancel
}
