# Phase 3: Metrics & Integration Testing - Research-Backed Plan

# # Research Foundation (October 2025)

# ## Key Papers Analyzed

1.  **BanaServe: Unified KV Cache and Dynamic Module Migration**
    (arXiv:2510.13223)
    - **Relevance**: Disaggregated LLM serving with module migration
    - **Key Insight**: Dynamic resource allocation reduces latency by
        29-69%
    - **Application**: Session state migration strategies, cache-aware
        routing
2.  **Adaptive Rescheduling in Prefill-Decode Disaggregated LLM
    Inference** (arXiv:2510.13668)
    - **Relevance**: Dynamic input handling for LLM workloads
    - **Key Insight**: Adaptive batching improves throughput 2.3×
    - **Application**: Orchestrator request batching, worker
        allocation
3.  **Service-Level Energy Modeling for Cloud-Native Microservices**
    (arXiv:2510.13447)
    - **Relevance**: Energy-efficient service monitoring
    - **Key Insight**: Per-service energy tracking reduces costs
        15-30%
    - **Application**: Worker energy metrics, cost optimization
4.  **Dodoor: Efficient Randomized Decentralized Scheduling**
    (arXiv:2510.12889)
    - **Relevance**: Load caching for heterogeneous clusters
    - **Key Insight**: Cache-aware scheduling improves locality 40%
    - **Application**: Session affinity, worker locality optimization
5.  **FlexPipe: Adapting Dynamic LLM Serving Through Inflight Pipeline
    Refactoring** (arXiv:2510.11938)
    - **Relevance**: Dynamic pipeline adaptation for fragmented
        clusters
    - **Key Insight**: Runtime refactoring reduces tail latency 60%
    - **Application**: Orchestrator dynamic worker reassignment

# ## Industry Best Practices (2025)

-   **Prometheus Best Practices**: Cardinality limits (\<1M time
    series), label best practices
-   **gRPC Health Protocol**: Standardized health checking
    (grpc.health.v1.Health/Check)
-   **Redis Sentinel**: Production failover patterns (quorum=2,
    down-after=30s)
-   **Consistent Hashing**: Virtual nodes (replicas=160) for balanced
    distribution

# # KISS Principles Applied

# ## What NOT to Build

❌ **Avoid Over-Engineering**: - Custom metrics aggregation (use
Prometheus native) - Complex dashboard frameworks (use Grafana
templates) - Reinventing health checks (use gRPC health protocol) -
Custom distributed tracing (defer to Phase 4+ if needed)

✅ **Keep Simple**: - Single metrics endpoint per service (`/metrics`) -
Standard Prometheus counters/histograms - Existing gRPC health checks
(already in HAProxy) - Shell-based integration tests (no test framework
overhead)

# ## DRY Principles Applied

**Reuse Existing Code**: 1. **pkg/discovery/client.go**: Already has
health check logic → reuse for metrics 2.
**pkg/session/sharded_store.go**: Thread-safe patterns → apply to
metrics 3. **HAProxy health checks**: Already configured → extend for
metrics scraping 4. **Redis Sentinel**: Already designed → use for
failover tests

**Shared Patterns**: - Prometheus metrics registration (single helper
function) - gRPC interceptors (common middleware for all services) -
Test fixtures (global TestMain pattern from `orchestrator_test.go`)

# # Phase 3.1: Multinode Metrics (Streamlined)

# ## Goals

1.  **Observability**: Track session distribution, service discovery
    events, orchestrator load
2.  **Performance**: \<1ms metric collection overhead
3.  **Cardinality**: \<10K time series total (prevent explosion)
4.  **Integration**: Drop-in Prometheus scraping (no custom exporters)

# ## Implementation (KISS Approach)

# ### 3.1.1: Prometheus Metrics Helper (DRY)

**File**: `pkg/metrics/prometheus.go` (100 lines, reusable)

``` go
package metrics

import (
    "github.com/prometheus/client_golang/prometheus"
    "github.com/prometheus/client_golang/prometheus/promauto"
)

// Registry is a shared Prometheus registry for all Fluxibri metrics
var Registry = prometheus.NewRegistry()

// Namespace for all Fluxibri metrics
const Namespace = "fluxibri"

// Common label names (DRY - reused across all metrics)
const (
    LabelService   = "service"
    LabelNode      = "node"
    LabelOperation = "operation"
    LabelStatus    = "status"
)

// RegisterCounter creates a counter with standard labels
func RegisterCounter(subsystem, name, help string, labels []string) *prometheus.CounterVec {
    return promauto.With(Registry).NewCounterVec(
        prometheus.CounterOpts{
            Namespace: Namespace,
            Subsystem: subsystem,
            Name:      name,
            Help:      help,
        },
        labels,
    )
}

// RegisterHistogram creates a histogram with standard buckets
func RegisterHistogram(subsystem, name, help string, labels []string) *prometheus.HistogramVec {
    return promauto.With(Registry).NewHistogramVec(
        prometheus.HistogramOpts{
            Namespace: Namespace,
            Subsystem: subsystem,
            Name:      name,
            Help:      help,
            Buckets:   prometheus.ExponentialBuckets(0.001, 2, 10), // 1ms to 512ms
        },
        labels,
    )
}

// RegisterGauge creates a gauge with standard labels
func RegisterGauge(subsystem, name, help string, labels []string) *prometheus.GaugeVec {
    return promauto.With(Registry).NewGaugeVec(
        prometheus.GaugeOpts{
            Namespace: Namespace,
            Subsystem: subsystem,
            Name:      name,
            Help:      help,
        },
        labels,
    )
}
```

**Key Design Decisions (KISS)**: - Single registry for all metrics
(avoid fragmentation) - Standard buckets (1ms-512ms covers most LLM
latencies) - Minimal label cardinality (service, node, operation, status
only)

# ### 3.1.2: Session Metrics (Extend Existing Code)

**File**: `pkg/session/metrics.go` (50 lines)

``` go
package session

import (
    "github.com/mfahsold/fluxibri_core/pkg/metrics"
    "github.com/prometheus/client_golang/prometheus"
)

var (
    sessionOperations = metrics.RegisterCounter(
        "session", "operations_total",
        "Total session operations by type",
        []string{metrics.LabelOperation, metrics.LabelStatus},
    )

    sessionSizeBytes = metrics.RegisterHistogram(
        "session", "size_bytes",
        "Session size distribution in bytes",
        []string{metrics.LabelOperation},
    )

    sessionDistribution = metrics.RegisterGauge(
        "session", "distribution",
        "Current session count per Redis node",
        []string{metrics.LabelNode},
    )
)

// InstrumentOperation wraps session operations with metrics (DRY)
func (s *ShardedStore) InstrumentOperation(operation string, fn func() error) error {
    err := fn()
    status := "success"
    if err != nil {
        status = "error"
    }
    sessionOperations.WithLabelValues(operation, status).Inc()
    return err
}
```

**Integration** (modify existing code, minimal changes):

``` go
// In pkg/session/sharded_store.go
func (s *ShardedStore) Get(ctx context.Context, sessionID string) (*Session, error) {
    return s.InstrumentOperation("get", func() error {
        // Existing Get logic (unchanged)
        return nil
    })
}
```

# ### 3.1.3: Orchestrator Metrics (Minimal Addition)

**File**: `pkg/orchestrator/metrics.go` (40 lines)

``` go
package orchestrator

import "github.com/mfahsold/fluxibri_core/pkg/metrics"

var (
    requestsTotal = metrics.RegisterCounter(
        "orchestrator", "requests_total",
        "Total orchestrator requests by worker tier",
        []string{"tier", metrics.LabelStatus},
    )

    requestDuration = metrics.RegisterHistogram(
        "orchestrator", "request_duration_seconds",
        "Request duration by worker tier",
        []string{"tier"},
    )
)
```

# ### 3.1.4: Service Discovery Metrics (Extend Existing)

**File**: `pkg/discovery/metrics.go` (30 lines)

``` go
package discovery

import "github.com/mfahsold/fluxibri_core/pkg/metrics"

var (
    discoveryEvents = metrics.RegisterCounter(
        "discovery", "events_total",
        "Service discovery events by type",
        []string{metrics.LabelService, "event_type"},
    )

    instanceCount = metrics.RegisterGauge(
        "discovery", "instances",
        "Current count of healthy instances",
        []string{metrics.LabelService},
    )
)
```

# ### 3.1.5: HTTP Metrics Endpoint (Reuse Prometheus Handler)

**File**: `pkg/metrics/server.go` (30 lines)

``` go
package metrics

import (
    "net/http"
    "github.com/prometheus/client_golang/prometheus/promhttp"
)

// ServeMetrics starts a simple HTTP server on :9090/metrics
func ServeMetrics(port string) error {
    http.Handle("/metrics", promhttp.HandlerFor(Registry, promhttp.HandlerOpts{}))
    return http.ListenAndServe(":"+port, nil)
}
```

**Integration** (add to each service's main.go):

``` go
// In cmd/orchestrator/main.go
go metrics.ServeMetrics("9090")
```

# ## Testing Strategy (KISS)

**File**: `pkg/metrics/metrics_test.go` (100 lines)

``` go
// Test 1: Verify metrics registration (no explosions)
func TestMetricsRegistration(t *testing.T) {
    counter := metrics.RegisterCounter("test", "counter", "Test counter", []string{"label"})
    counter.WithLabelValues("value").Inc()

    // Verify no panic, metric exists
    assert.NotNil(t, counter)
}

// Test 2: Verify cardinality limits
func TestMetricsCardinality(t *testing.T) {
    // Simulate 1000 sessions across 3 nodes
    for i := 0; i < 1000; i++ {
        sessionDistribution.WithLabelValues(fmt.Sprintf("node-%d", i%3)).Set(float64(i))
    }

    // Verify <10K time series
    families, _ := metrics.Registry.Gather()
    totalSeries := 0
    for _, family := range families {
        totalSeries += len(family.Metric)
    }
    assert.Less(t, totalSeries, 10000, "Cardinality explosion detected")
}
```

# ## Deployment (No New Infrastructure)

**Prometheus Config** (`deploy/prometheus/prometheus.yml`):

``` yaml
global:
  scrape_interval: 15s

scrape_configs:
  - job_name: 'fluxibri'
    static_configs:
      - targets:
          - 'orchestrator-1:9090'
          - 'orchestrator-2:9090'
          - 'api-server-1:9090'
          - 'api-server-2:9090'
          - 'retriever:9090'
```

**Grafana Dashboard** (JSON template, auto-import):

``` json
{
  "title": "Fluxibri Multi-Node Overview",
  "panels": [
    {
      "title": "Session Distribution",
      "targets": [{
        "expr": "fluxibri_session_distribution"
      }],
      "type": "piechart"
    },
    {
      "title": "Orchestrator Request Rate",
      "targets": [{
        "expr": "rate(fluxibri_orchestrator_requests_total[5m])"
      }],
      "type": "graph"
    }
  ]
}
```

# ## Success Criteria

  ------------------------------------------------------------------------
  Metric               Target               Validation
  -------------------- -------------------- ------------------------------
  Collection Overhead  \<1ms/request        Benchmark
                                            `InstrumentOperation()`

  Cardinality          \<10K series         Test with 1000 sessions, 10
                                            services

  Scrape Latency       \<100ms              Prometheus
                                            scrape_duration_seconds

  Dashboard Load Time  \<2s                 Grafana query performance
  ------------------------------------------------------------------------

# # Phase 3.2: Integration Tests (Shell-Based, KISS)

# ## Goals

1.  **Failover Testing**: Validate HAProxy + Sentinel automatic failover
2.  **Session Persistence**: Verify session survives orchestrator
    restart
3.  **Service Discovery**: Confirm dynamic instance resolution
4.  **Regression Prevention**: Catch breaking changes pre-deployment

# ## Implementation (DRY - Reuse Existing Scripts)

# ### 3.2.1: Integration Test Runner

**File**: `scripts/tests/run_multinode_integration.sh` (200 lines)

``` bash
# !/usr/bin/env bash
# Multi-node integration tests (shell-based, no framework)

set -euo pipefail

# KISS: Reuse existing Docker Compose setup
COMPOSE_FILE="deploy/compose/docker-compose.multinode.yml"
TEST_SESSION_ID="test-session-$(date +%s)"

# DRY: Shared test helpers
source "$(dirname "$0")/test_helpers.sh"

# Test 1: HAProxy Load Balancer Failover
test_haproxy_failover() {
    echo "==> Test 1: HAProxy Failover"

# Send request through HAProxy
    response1=$(curl -s http://localhost:8100/v1/chat/completions \
        -H "Content-Type: application/json" \
        -d '{"messages":[{"role":"user","content":"test"}]}')

# Kill orchestrator-1
    docker rm -f compose-orchestrator-1

# Verify request routes to orchestrator-2
    response2=$(curl -s http://localhost:8100/v1/chat/completions \
        -H "Content-Type: application/json" \
        -d '{"messages":[{"role":"user","content":"test"}]}')

    assert_not_empty "$response2" "Failover failed: no response from orchestrator-2"

# Cleanup: Restart orchestrator-1
    docker compose -f $COMPOSE_FILE up -d orchestrator-1
    sleep 5

    echo "✅ HAProxy failover successful"
}

# Test 2: Session Persistence Across Orchestrator Restart
test_session_persistence() {
    echo "==> Test 2: Session Persistence"

# Create session
    response1=$(curl -s http://localhost:8100/v1/chat/completions \
        -H "Content-Type: application/json" \
        -H "X-Session-ID: $TEST_SESSION_ID" \
        -d '{"messages":[{"role":"user","content":"Hello"}]}')

# Restart orchestrator-1
    docker restart compose-orchestrator-1
    sleep 10

# Verify session still exists
    response2=$(curl -s http://localhost:8100/v1/sessions/$TEST_SESSION_ID)
    assert_contains "$response2" "Hello" "Session lost after restart"

    echo "✅ Session persistence verified"
}

# Test 3: Service Discovery Resolution
test_service_discovery() {
    echo "==> Test 3: Service Discovery"

# Query Redis for registered instances
    instances=$(docker exec compose-redis-1 redis-cli KEYS "services:*")

    assert_not_empty "$instances" "No services registered"
    assert_contains "$instances" "orchestrator" "Orchestrator not registered"

    echo "✅ Service discovery working"
}

# Test 4: Redis Sentinel Failover
test_redis_failover() {
    echo "==> Test 4: Redis Sentinel Failover"

# Get current master
    master=$(docker exec compose-redis-sentinel-1 redis-cli -p 26379 \
        SENTINEL get-master-addr-by-name mymaster | head -1)

# Stop master
    docker stop "compose-redis-$master"

# Wait for Sentinel failover (30-60s)
    sleep 45

# Verify new master elected
    new_master=$(docker exec compose-redis-sentinel-1 redis-cli -p 26379 \
        SENTINEL get-master-addr-by-name mymaster | head -1)

    assert_not_equal "$master" "$new_master" "Sentinel failover failed"

# Cleanup
    docker start "compose-redis-$master"

    echo "✅ Redis Sentinel failover successful"
}

# Run all tests
main() {
    echo "Starting multi-node integration tests..."

# Ensure stack is running
    docker compose -f $COMPOSE_FILE up -d
    sleep 15

    test_haproxy_failover
    test_session_persistence
    test_service_discovery
    test_redis_failover

    echo "All tests passed! ✅"
}

main "$@"
```

# ### 3.2.2: Test Helpers (DRY)

**File**: `scripts/tests/test_helpers.sh` (80 lines)

``` bash
# !/usr/bin/env bash
# Shared test helpers (DRY principle)

# Color output
RED='\033[0;31m'
GREEN='\033[0;32m'
NC='\033[0m'

# Assertions
assert_not_empty() {
    if [ -z "$1" ]; then
        echo -e "${RED}❌ Assertion failed: $2${NC}"
        exit 1
    fi
}

assert_contains() {
    if ! echo "$1" | grep -q "$2"; then
        echo -e "${RED}❌ Assertion failed: $3${NC}"
        exit 1
    fi
}

assert_not_equal() {
    if [ "$1" == "$2" ]; then
        echo -e "${RED}❌ Assertion failed: $3${NC}"
        exit 1
    fi
}

# Docker helpers
wait_for_service() {
    local service=$1
    local max_wait=30
    local count=0

    while [ $count -lt $max_wait ]; do
        if docker ps | grep -q "$service"; then
            return 0
        fi
        sleep 1
        count=$((count + 1))
    done

    echo -e "${RED}❌ Service $service failed to start${NC}"
    exit 1
}
```

# ## CI/CD Integration (GitHub Actions)

**File**: `.github/workflows/multinode_tests.yml`

``` yaml
name: Multi-Node Integration Tests

on:
  pull_request:
    paths:
      - 'pkg/session/**'
      - 'pkg/orchestrator/**'
      - 'deploy/compose/**'
  push:
    branches: [main]

jobs:
  integration:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v3

      - name: Build Docker images
        run: ./scripts/quickstart.sh --force-build --prebuild-all

      - name: Run integration tests
        run: ./scripts/tests/run_multinode_integration.sh

      - name: Upload logs
        if: failure()
        uses: actions/upload-artifact@v3
        with:
          name: docker-logs
          path: logs/
```

# # Refactoring Opportunities (DRY)

# ## 1. Consolidate Health Checks

**Current**: Duplicate health check logic in multiple services

**Refactored**: `pkg/health/check.go` (50 lines)

``` go
package health

import (
    "context"
    "google.golang.org/grpc/health/grpc_health_v1"
)

// StandardHealthServer implements grpc.health.v1.Health
type StandardHealthServer struct {
    checks map[string]func() bool
}

func NewHealthServer() *StandardHealthServer {
    return &StandardHealthServer{
        checks: make(map[string]func() bool),
    }
}

func (h *StandardHealthServer) RegisterCheck(service string, check func() bool) {
    h.checks[service] = check
}

func (h *StandardHealthServer) Check(ctx context.Context, req *grpc_health_v1.HealthCheckRequest) (*grpc_health_v1.HealthCheckResponse, error) {
    if check, ok := h.checks[req.Service]; ok {
        if check() {
            return &grpc_health_v1.HealthCheckResponse{
                Status: grpc_health_v1.HealthCheckResponse_SERVING,
            }, nil
        }
    }
    return &grpc_health_v1.HealthCheckResponse{
        Status: grpc_health_v1.HealthCheckResponse_NOT_SERVING,
    }, nil
}
```

**Apply to all services** (orchestrator, retriever, api_server):

``` go
// In cmd/orchestrator/main.go
healthServer := health.NewHealthServer()
healthServer.RegisterCheck("orchestrator", func() bool {
    return redisClient.Ping(ctx).Err() == nil
})
grpc_health_v1.RegisterHealthServer(grpcServer, healthServer)
```

# ## 2. Shared gRPC Interceptors (DRY)

**File**: `pkg/grpcutil/interceptors.go` (100 lines)

``` go
package grpcutil

import (
    "context"
    "time"
    "google.golang.org/grpc"
    "github.com/mfahsold/fluxibri_core/pkg/metrics"
)

// MetricsInterceptor adds Prometheus metrics to all gRPC calls (DRY)
func MetricsInterceptor(subsystem string) grpc.UnaryServerInterceptor {
    requests := metrics.RegisterCounter(
        subsystem, "grpc_requests_total",
        "Total gRPC requests",
        []string{"method", metrics.LabelStatus},
    )

    duration := metrics.RegisterHistogram(
        subsystem, "grpc_duration_seconds",
        "gRPC request duration",
        []string{"method"},
    )

    return func(ctx context.Context, req interface{}, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (interface{}, error) {
        start := time.Now()
        resp, err := handler(ctx, req)

        status := "success"
        if err != nil {
            status = "error"
        }

        requests.WithLabelValues(info.FullMethod, status).Inc()
        duration.WithLabelValues(info.FullMethod).Observe(time.Since(start).Seconds())

        return resp, err
    }
}
```

**Apply to all services** (single line per service):

``` go
// In cmd/orchestrator/main.go
grpcServer := grpc.NewServer(
    grpc.UnaryInterceptor(grpcutil.MetricsInterceptor("orchestrator")),
)
```

# # Implementation Timeline (KISS)

# ## Week 1: Metrics Foundation

-   **Day 1-2**: Create `pkg/metrics/prometheus.go` + tests
-   **Day 3**: Add session metrics (`pkg/session/metrics.go`)
-   **Day 4**: Add orchestrator + discovery metrics
-   **Day 5**: Testing + validation (cardinality, overhead)

# ## Week 2: Integration Tests

-   **Day 1-2**: Write `run_multinode_integration.sh` + helpers
-   **Day 3**: Test failover scenarios (HAProxy, Sentinel)
-   **Day 4**: Session persistence tests
-   **Day 5**: CI/CD integration + documentation

# ## Week 3: Refactoring (Optional)

-   **Day 1**: Consolidate health checks
-   **Day 2**: Shared gRPC interceptors
-   **Day 3**: Update all services
-   **Day 4-5**: Regression testing

# # Success Metrics

  Phase         Metric                Target         Validation
  ------------- --------------------- -------------- ---------------------
  3.1 Metrics   Collection Overhead   \<1ms          Benchmark tests
  3.1 Metrics   Cardinality           \<10K series   Prometheus query
  3.1 Metrics   Dashboard Load        \<2s           Grafana performance
  3.2 Tests     Failover Time         \<10s          Integration tests
  3.2 Tests     Session Survival      100%           Restart tests
  3.2 Tests     Test Runtime          \<5min         CI/CD logs

# # References

# ## 2025 Research Papers

-   **BanaServe** (arXiv:2510.13223) - KV cache migration patterns
-   **FlexPipe** (arXiv:2510.11938) - Dynamic pipeline refactoring
-   **Dodoor** (arXiv:2510.12889) - Load-aware scheduling
-   **Service Energy Modeling** (arXiv:2510.13447) - Energy metrics

# ## Industry Standards

-   **Prometheus Best Practices** -
    https://prometheus.io/docs/practices/
-   **gRPC Health Protocol** -
    https://github.com/grpc/grpc/blob/master/doc/health-checking.md
-   **Redis Sentinel** -
    https://redis.io/docs/latest/operate/oss_and_stack/management/sentinel/

# ## Internal Docs

-   `PHASE2_SESSION_SHARDING_SUMMARY.md` - Session architecture
-   `docs/technical/architecture/Multinode_Architecture.md` - System
    overview
-   `pkg/orchestrator/server_test.go` - Global test infrastructure
    pattern

------------------------------------------------------------------------

**Document Version**: 1.0 **Last Updated**: 2025-10-16 **Status**: Ready
for Phase 3.1 kickoff **Estimated Effort**: 2-3 weeks (metrics + tests +
refactoring)
