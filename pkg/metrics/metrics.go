package metrics

import (
	"context"
	"errors"
	"log"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/mfahsold/llm_local/pkg/config"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

var (
	JobsProcessed = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "worker_jobs_total",
		Help: "Number of jobs processed by the worker",
	}, []string{"worker"})
	JobDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "worker_job_duration_seconds",
		Help:    "Time spent processing a job",
		Buckets: prometheus.DefBuckets,
	}, []string{"worker"})
	JobsScheduled = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "orchestrator_jobs_scheduled_total",
		Help: "Jobs assigned to workers by the orchestrator",
	}, []string{"worker"})
	ModelSyncs = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "orchestrator_model_sync_total",
		Help: "Number of successful model syncs",
	}, []string{"model"})

	// Scheduler metrics track background task execution.
	TasksScheduled = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "scheduler_tasks_total",
		Help: "Number of tasks scheduled for execution",
	}, []string{"scheduler"})
	TaskDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "scheduler_task_duration_seconds",
		Help:    "Time spent executing a scheduled task",
		Buckets: prometheus.DefBuckets,
	}, []string{"scheduler"})
	startOnce sync.Once
	srv       *http.Server
)

// Start registers the /metrics handler on PROM_PORT (default 8000).
func Start() {
	startOnce.Do(func() {
		port := config.PrometheusPort()
		if _, pattern := http.DefaultServeMux.Handler(&http.Request{URL: &url.URL{Path: "/metrics"}}); pattern == "" {
			http.Handle("/metrics", promhttp.Handler())
		}
		srv = &http.Server{Addr: ":" + port}
		go func() {
			log.Printf("prometheus exporter on %s", srv.Addr)
			if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				log.Printf("metrics server: %v", err)
			}
		}()
		// Give the server a moment to start in tests
		time.Sleep(10 * time.Millisecond)
	})
}

// Stop shuts down the metrics HTTP server.
// Stop shuts down the metrics HTTP exporter.
func Stop() {
	if srv == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Printf("metrics shutdown: %v", err)
	}
	srv = nil
	startOnce = sync.Once{}
}
