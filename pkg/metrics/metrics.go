package metrics

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/mfahsold/llm_local/pkg/config"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/redis/go-redis/v9"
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
	// Redis connection metrics
	RedisPoolSize = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "redis_pool_size",
		Help: "Total connections in the Redis pool",
	}, []string{"service"})
	RedisPoolInUse = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "redis_pool_in_use",
		Help: "Connections currently in use",
	}, []string{"service"})
	startOnce sync.Once
	srv       *http.Server
	addr      string
)

// Start registers the /metrics handler on PROM_PORT (default 8000).
func Start() {
	startOnce.Do(func() {
		port := config.PrometheusPort()
		if _, pattern := http.DefaultServeMux.Handler(&http.Request{URL: &url.URL{Path: "/metrics"}}); pattern == "" {
			http.Handle("/metrics", promhttp.Handler())
		}
		l, err := net.Listen("tcp", ":"+port)
		if err != nil {
			log.Printf("metrics listen: %v", err)
			return
		}
		addr = l.Addr().String()
		srv = &http.Server{Addr: addr}
		go func() {
			log.Printf("prometheus exporter on %s", addr)
			if err := srv.Serve(l); err != nil && !errors.Is(err, http.ErrServerClosed) {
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
	if srv != nil {
		_ = srv.Close()
		srv = nil
	}
	addr = ""
	startOnce = sync.Once{}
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
