package latent

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// Prometheus metrics for latent panel operations.
var (
	// latentPanelSize tracks the number of vectors in each session panel.
	latentPanelSize = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "fluxibri_latent_panel_size",
			Help: "Number of vectors in latent panel per session",
		},
		[]string{"session_id"},
	)

	// latentPanelOpsTotal counts operations on latent panels.
	latentPanelOpsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "fluxibri_latent_panel_ops_total",
			Help: "Total number of latent panel operations",
		},
		[]string{"operation"}, // "add", "summarize", "project", "export"
	)

	// latentCacheHitRate tracks the hit rate of the panel store cache.
	latentCacheHitRate = promauto.NewGauge(
		prometheus.GaugeOpts{
			Name: "fluxibri_latent_cache_hit_rate",
			Help: "Cache hit rate for latent panel store (0.0-1.0)",
		},
	)

	// latentCacheSize tracks current number of panels in the store.
	latentCacheSize = promauto.NewGauge(
		prometheus.GaugeOpts{
			Name: "fluxibri_latent_cache_size",
			Help: "Current number of panels in the latent panel store",
		},
	)

	// latentCacheEvictionsTotal counts LRU evictions from the panel store.
	latentCacheEvictionsTotal = promauto.NewCounter(
		prometheus.CounterOpts{
			Name: "fluxibri_latent_cache_evictions_total",
			Help: "Total number of LRU evictions from latent panel store",
		},
	)

	// latentProjectionDurationSeconds measures JL projection performance.
	latentProjectionDurationSeconds = promauto.NewHistogram(
		prometheus.HistogramOpts{
			Name:    "fluxibri_latent_projection_duration_seconds",
			Help:    "Duration of JL random projections in seconds",
			Buckets: prometheus.ExponentialBuckets(0.0001, 2, 10), // 100us to 51ms
		},
	)

	// latentSummarizeDurationSeconds measures summarization performance.
	latentSummarizeDurationSeconds = promauto.NewHistogram(
		prometheus.HistogramOpts{
			Name:    "fluxibri_latent_summarize_duration_seconds",
			Help:    "Duration of panel summarization (centroid) in seconds",
			Buckets: prometheus.ExponentialBuckets(0.00001, 2, 10), // 10us to 5ms
		},
	)

	latentPanelDecayDurationSeconds = promauto.NewHistogram(
		prometheus.HistogramOpts{
			Name:    "fluxibri_latent_panel_decay_duration_seconds",
			Help:    "Duration of panel decay operations in seconds",
			Buckets: prometheus.ExponentialBuckets(0.00001, 2, 10),
		},
	)

	latentReasoningTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "fluxibri_latent_reasoning_total",
			Help: "Latent reasoning operations executed by the micro worker",
		},
		[]string{"operation"},
	)

	latentReasoningFallbackTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "fluxibri_latent_reasoning_fallback_total",
			Help: "Latent reasoning operations that fell back to the heuristic runner",
		},
		[]string{"operation"},
	)

	latentInferenceLatencySeconds = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "fluxibri_latent_inference_latency_seconds",
			Help:    "Latency of latent model inference",
			Buckets: prometheus.ExponentialBuckets(0.0005, 2, 12), // 0.5ms → ~2s
		},
		[]string{"operation"},
	)

	latentConfidenceScore = promauto.NewHistogram(
		prometheus.HistogramOpts{
			Name:    "fluxibri_latent_confidence_score",
			Help:    "Confidence scores reported by latent decoding",
			Buckets: []float64{0.0, 0.25, 0.5, 0.75, 0.9, 0.95, 1.0},
		},
	)
)

// instrumentAdd increments the "add" operation counter and updates panel size metric.
func (p *LatentPanel) instrumentAdd() {
	latentPanelOpsTotal.WithLabelValues("add").Inc()
	latentPanelSize.WithLabelValues(p.SessionID).Set(float64(len(p.Vectors)))
}

// instrumentSummarize increments the "summarize" operation counter.
func instrumentSummarize() {
	latentPanelOpsTotal.WithLabelValues("summarize").Inc()
}

// instrumentProject increments the "project" operation counter.
func instrumentProject() {
	latentPanelOpsTotal.WithLabelValues("project").Inc()
}

// instrumentExport increments the "export" operation counter.
func instrumentExport() {
	latentPanelOpsTotal.WithLabelValues("export").Inc()
}

// instrumentCacheStats updates cache size and hit rate metrics.
// Call this with computed values, NOT Stats() to avoid recursion.
func instrumentCacheStats(size int, hitRate float64) {
	latentCacheSize.Set(float64(size))
	latentCacheHitRate.Set(hitRate)
}

// instrumentEviction increments the eviction counter.
func instrumentEviction() {
	latentCacheEvictionsTotal.Inc()
}

// RecordReasoningSuccess tracks a latent reasoning invocation and its latency.
func RecordReasoningSuccess(operation string, duration time.Duration) {
	latentReasoningTotal.WithLabelValues(operation).Inc()
	latentInferenceLatencySeconds.WithLabelValues(operation).Observe(duration.Seconds())
}

// RecordReasoningFallback increments the fallback counter for the operation.
func RecordReasoningFallback(operation string) {
	latentReasoningFallbackTotal.WithLabelValues(operation).Inc()
}

// RecordConfidence logs the decode confidence histogram.
func RecordConfidence(confidence float64) {
	latentConfidenceScore.Observe(confidence)
}
