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
	JobsScheduled = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "orchestrator_jobs_scheduled_total",
		Help: "Jobs assigned to workers by the orchestrator",
	}, []string{"worker"})
	ModelSyncs = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "orchestrator_model_sync_total",
		Help: "Number of successful model syncs",
	}, []string{"model"})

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
	once sync.Once
	srv  *http.Server
	addr string
	reg  *prometheus.Registry
)

// Start launches the exporter on the given address. Pass ":0" to listen on an
// ephemeral port. The function is idempotent and returns the actual address the
// server bound to.
var Start = start

func start(listenAddr string, customReg *prometheus.Registry) (string, error) {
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
			JobsScheduled,
			ModelSyncs,
			TasksScheduled,
			TaskDuration,
			RedisPoolSize,
			RedisPoolInUse,
		)
		ln, lerr := net.Listen("tcp", listenAddr)
		if lerr != nil {
			err = lerr
			return
		}
		addr = ln.Addr().String()
		srv = &http.Server{Handler: promhttp.HandlerFor(reg, promhttp.HandlerOpts{})}
		server := srv
		go func(s *http.Server) {
			log.Printf("prometheus exporter on %s", addr)
			if e := s.Serve(ln); e != nil && !errors.Is(e, http.ErrServerClosed) {
				log.Printf("metrics server: %v", e)
			}
		}(server)
	})
	return addr, err
}

// Stop shuts down the metrics HTTP server.
// Stop shuts down the metrics HTTP exporter.
// Stop shuts down the metrics HTTP exporter and resets the global state so a
// new exporter can be started in the same process.
func Stop(ctx context.Context) error {
	if srv == nil {
		return nil
	}
	err := srv.Shutdown(ctx)
	srv, reg = nil, nil
	addr = ""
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
