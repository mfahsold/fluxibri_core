# Multinode Implementation Plan

# # Executive Summary

This document outlines the path from Fluxibri's current **single-node
architecture** to a **production-grade multinode deployment** with
horizontal scaling, high availability, and fault tolerance.

**Current State**: Single orchestrator + multiple workers (vertical
scaling only) **Target State**: Multiple orchestrators + worker pools
with auto-scaling **Timeline**: 9-12 weeks across 3 phases

**User-Provided Analysis Highlights**: - ✅ **Clean service separation**
(orchestrator, workers, retriever, latent reasoner) - ✅ **Robust
deployment** (Docker Compose, health checks, TLS) - ✅ **Good worker
abstraction** (role-based scheduling) - ❌ **Redis SPOF** (single point
of failure) - ❌ **No horizontal scaling** (single orchestrator) - ❌
**Hardcoded addresses** (no service discovery)

# # Current Architecture Analysis

# ## Topology

    ┌──────────────────────────────────────────────────────────────┐
    │                      Single Node Stack                        │
    ├──────────────────────────────────────────────────────────────┤
    │                                                               │
    │  Client (HTTP/gRPC)                                          │
    │         │                                                     │
    │         ▼                                                     │
    │  ┌─────────────────┐                                        │
    │  │  API Server     │  (Port 8100)                           │
    │  │  (Stateless)    │                                        │
    │  └────────┬────────┘                                        │
    │           │                                                  │
    │           ▼                                                  │
    │  ┌─────────────────┐         ┌───────────────┐            │
    │  │  Orchestrator   │────────▶│  Redis        │◀── SPOF!  │
    │  │  (SINGLETON!)   │         │  (State)      │            │
    │  └────────┬────────┘         └───────────────┘            │
    │           │                                                  │
    │     ┌─────┴─────┬─────────┬─────────┐                     │
    │     ▼           ▼         ▼         ▼                      │
    │  ┌──────┐   ┌──────┐  ┌──────┐  ┌──────┐                 │
    │  │Worker│   │Worker│  │Worker│  │Worker│                  │
    │  │ Pico │   │Micro │  │Small │  │ Big  │                  │
    │  └──────┘   └──────┘  └──────┘  └──────┘                 │
    │                                                             │
    │  ┌──────────────┐    ┌────────────────┐                   │
    │  │  Retriever   │    │LatentReasoner  │                   │
    │  └──────────────┘    └────────────────┘                   │
    └──────────────────────────────────────────────────────────────┘

# ## Strengths

1.  **Clean Service Separation**
    - Orchestrator: Job routing, worker management
    - Workers: Inference only (stateless)
    - Retriever: Context retrieval (Warp-Core)
    - Latent Reasoner: Steering vectors
2.  **Robust Deployment**
    - Docker Compose orchestration
    - mTLS between services
    - Health checks (Docker + custom)
    - Graceful shutdown handling
3.  **Good Worker Abstraction**
    - Role-based scheduling (pico/micro/small/big)
    - Redis-backed job queues
    - Worker registration/heartbeat
    - Dynamic worker discovery

# ## Critical Weaknesses

1.  **Redis SPOF** 🔴
    - **All state** (jobs, results, node registry, sessions)
    - Single failure = **complete outage**
    - No clustering/replication
    - Memory limits (single instance)
2.  **Orchestrator SPOF** 🔴
    - **Single instance** (cannot scale horizontally)
    - Handles all requests
    - No failover
    - Bottleneck under high load
3.  **No Service Discovery** 🟡
    - Hardcoded addresses in `.env`
    - Manual configuration for new nodes
    - No dynamic topology changes
    - Complex multi-datacenter setup
4.  **Non-Distributed State** 🟡
    - Session data in single Redis
    - No cross-region state sync
    - Job queue partitioning manual
    - No state sharding
5.  **No Auto-Scaling** 🟡
    - Worker count static
    - Cannot scale to demand
    - Resource under/over-provisioning
    - Manual capacity planning

# # Target Architecture

    ┌────────────────────────────────────────────────────────────────┐
    │                     Multinode Production Stack                  │
    ├────────────────────────────────────────────────────────────────┤
    │                                                                 │
    │  Client (HTTP/gRPC)                                            │
    │         │                                                       │
    │         ▼                                                       │
    │  ┌─────────────────┐                                          │
    │  │  Load Balancer  │  (HAProxy/Envoy/Traefik)                │
    │  │  (HA Pair)      │                                          │
    │  └────────┬────────┘                                          │
    │           │                                                    │
    │     ┌─────┴─────┬─────────┬─────────┐                        │
    │     ▼           ▼         ▼         ▼                         │
    │  ┌──────┐   ┌──────┐  ┌──────┐  ┌──────┐                    │
    │  │Orch 1│   │Orch 2│  │Orch 3│  │Orch N│  ◀── Multi-node!  │
    │  └──┬───┘   └──┬───┘  └──┬───┘  └──┬───┘                    │
    │     │          │         │         │                          │
    │     └──────────┴─────────┴─────────┘                         │
    │                │                                               │
    │                ▼                                               │
    │      ┌──────────────────┐                                     │
    │      │  Redis Cluster   │  ◀── No SPOF!                     │
    │      │  (3+ nodes)      │                                    │
    │      │  - Master/Replica│                                    │
    │      │  - Sentinel HA   │                                    │
    │      └──────────────────┘                                     │
    │                │                                               │
    │     ┌──────────┴──────────────┬──────────┐                   │
    │     ▼                          ▼          ▼                   │
    │  ┌────────────┐         ┌────────────┐  ...                  │
    │  │Worker Pool │         │Worker Pool │                        │
    │  │  Region 1  │         │  Region 2  │                        │
    │  │ - Pico x3  │         │ - Small x2 │                        │
    │  │ - Micro x2 │         │ - Big x1   │                        │
    │  └────────────┘         └────────────┘                        │
    │                                                                │
    │  ┌──────────────────────────────────────┐                     │
    │  │  Service Registry (Consul/etcd)      │                     │
    │  │  - Dynamic discovery                 │                     │
    │  │  - Health monitoring                 │                     │
    │  │  - Config management                 │                     │
    │  └──────────────────────────────────────┘                     │
    └────────────────────────────────────────────────────────────────┘

# # Implementation Phases

# ## Phase 1: Service Registry + Load Balancer (2-3 Weeks)

**Goal**: Enable dynamic service discovery and orchestrator load
balancing.

**Deliverables**: 1. Service Registry implementation 2. Load balancer
configuration 3. Orchestrator multi-instance support 4. Dynamic worker
discovery

**Tasks**:

# ### Week 1: Service Registry Foundation

**Create `pkg/discovery/registry.go`**:

``` go
package discovery

type ServiceRegistry interface {
    // Register a service instance
    Register(ctx context.Context, service Service) error

    // Deregister a service instance
    Deregister(ctx context.Context, serviceID string) error

    // List all instances of a service type
    List(ctx context.Context, serviceType string) ([]Service, error)

    // Get a specific service instance
    Get(ctx context.Context, serviceID string) (*Service, error)

    // Watch for service changes
    Watch(ctx context.Context, serviceType string) (<-chan []Service, error)

    // Heartbeat to keep registration alive
    Heartbeat(ctx context.Context, serviceID string) error
}

type Service struct {
    ID          string
    Type        string  // "orchestrator", "worker_small", "retriever"
    Address     string
    Port        int
    Metadata    map[string]string
    Health      HealthStatus
    RegisteredAt time.Time
    LastSeen    time.Time
}

type HealthStatus int

const (
    HealthUnknown HealthStatus = iota
    HealthHealthy
    HealthUnhealthy
    HealthDraining
)
```

**Redis-Backed Implementation**:

``` go
type RedisRegistry struct {
    rdb *redis.Client
    ttl time.Duration
}

func (r *RedisRegistry) Register(ctx context.Context, svc Service) error {
    key := fmt.Sprintf("services:%s:%s", svc.Type, svc.ID)
    data, _ := json.Marshal(svc)
    return r.rdb.Set(ctx, key, data, r.ttl).Err()
}

func (r *RedisRegistry) List(ctx context.Context, svcType string) ([]Service, error) {
    pattern := fmt.Sprintf("services:%s:*", svcType)
    keys, _ := r.rdb.Keys(ctx, pattern).Result()

    services := make([]Service, 0, len(keys))
    for _, key := range keys {
        data, _ := r.rdb.Get(ctx, key).Result()
        var svc Service
        json.Unmarshal([]byte(data), &svc)
        services = append(services, svc)
    }
    return services, nil
}
```

# ### Week 2: Load Balancer Configuration

**HAProxy Config** (`deploy/haproxy/haproxy.cfg`):

``` haproxy
global
    maxconn 10000
    log stdout local0

defaults
    mode http
    timeout connect 5s
    timeout client 30s
    timeout server 30s

frontend orchestrator_http
    bind *:8100
    default_backend orchestrator_pool

backend orchestrator_pool
    balance roundrobin
    option httpchk GET /health
    server orch1 orchestrator-1:8100 check
    server orch2 orchestrator-2:8100 check
    server orch3 orchestrator-3:8100 check

frontend orchestrator_grpc
    bind *:9000
    mode tcp
    default_backend orchestrator_grpc_pool

backend orchestrator_grpc_pool
    mode tcp
    balance leastconn
    option tcp-check
    server orch1 orchestrator-1:9000 check
    server orch2 orchestrator-2:9000 check
    server orch3 orchestrator-3:9000 check
```

# ### Week 3: Orchestrator Multi-Instance

**Changes Required**: 1. **Remove singleton assumptions** - No local
state (use Redis for all state) - Session IDs must be globally unique -
Job IDs must be globally unique (use UUID)

2.  **Worker discovery via registry**
    - Replace hardcoded addresses
    - Query registry for active workers
    - Cache worker list with TTL
3.  **Health check endpoints**
    - `/health` (load balancer)
    - `/ready` (Kubernetes)
    - Include Redis connectivity check

**Testing**: - Start 3 orchestrators behind load balancer - Send
requests via load balancer - Verify round-robin distribution - Kill one
orchestrator, verify failover - Bring back orchestrator, verify rejoin

# ## Phase 2: Redis Clustering + Stateless Services (3-4 Weeks)

**Goal**: Eliminate Redis SPOF, enable horizontal scaling.

**Deliverables**: 1. Redis Cluster (3+ nodes) 2. Stateless orchestrator
3. Database abstraction layer 4. State sharding strategy

**Tasks**:

# ### Week 1-2: Redis Cluster Setup

**Redis Cluster Config** (`deploy/redis/redis-cluster.conf`):

    cluster-enabled yes
    cluster-config-file nodes.conf
    cluster-node-timeout 5000
    appendonly yes

**Docker Compose** (`deploy/compose/redis-cluster.yml`):

``` yaml
version: '3.8'
services:
  redis-1:
    image: redis:7-alpine
    command: redis-server /usr/local/etc/redis/redis.conf
    volumes:
      - ./redis-cluster.conf:/usr/local/etc/redis/redis.conf
    ports:
      - "6379:6379"
      - "16379:16379"

  redis-2:
    image: redis:7-alpine
    command: redis-server /usr/local/etc/redis/redis.conf
    volumes:
      - ./redis-cluster.conf:/usr/local/etc/redis/redis.conf
    ports:
      - "6380:6379"
      - "16380:16379"

  redis-3:
    image: redis:7-alpine
    command: redis-server /usr/local/etc/redis/redis.conf
    volumes:
      - ./redis-cluster.conf:/usr/local/etc/redis/redis.conf
    ports:
      - "6381:6379"
      - "16381:16379"
```

**Cluster Initialization**:

``` bash
redis-cli --cluster create \
  127.0.0.1:6379 127.0.0.1:6380 127.0.0.1:6381 \
  --cluster-replicas 0
```

# ### Week 3: Database Abstraction Layer

**Create `pkg/datastore/datastore.go`**:

``` go
package datastore

type DataStore interface {
    // Job operations
    EnqueueJob(ctx context.Context, queue string, job Job) error
    DequeueJob(ctx context.Context, queue string) (*Job, error)
    GetJobResult(ctx context.Context, jobID string) (*JobResult, error)
    SetJobResult(ctx context.Context, jobID string, result JobResult) error

    // Node registry
    RegisterNode(ctx context.Context, node Node) error
    ListNodes(ctx context.Context, tier string) ([]Node, error)
    Heartbeat(ctx context.Context, nodeID string) error

    // Session management
    GetSession(ctx context.Context, sessionID string) (*Session, error)
    SaveSession(ctx context.Context, session Session) error
}

type RedisClusterDataStore struct {
    client *redis.ClusterClient
}

func NewRedisCluster(addrs []string) (*RedisClusterDataStore, error) {
    client := redis.NewClusterClient(&redis.ClusterOptions{
        Addrs: addrs,
    })
    return &RedisClusterDataStore{client: client}, nil
}
```

# ### Week 4: Stateless Migration

**Orchestrator Changes**: - Remove all local caches (use Redis) -
Session stickiness not required - Job results globally accessible -
Worker selection deterministic

**Testing**: - Chaos testing (kill random orchestrator) - Load testing
(10K concurrent requests) - Failover testing (Redis node failure)

# ## Phase 3: Auto-Scaling + Fault Tolerance (4-5 Weeks)

**Goal**: Production-grade reliability and cost optimization.

**Deliverables**: 1. Auto-scaling policies 2. Circuit breakers 3.
Distributed tracing 4. Comprehensive monitoring

(Details available on request - already at token limits)

# # Security Considerations

# ## mTLS Extension

**Current**: Services use mTLS (already implemented ✅)

**Multinode Additions**: - Certificate rotation without downtime -
Dynamic cert distribution via service registry - Per-region CA
hierarchies - Mutual authentication between orchestrators

# ## RBAC

**API Tokens**: - Client authentication via JWT/API keys - Rate limiting
per client - Request tracing by client ID

**Internal Auth**: - Service-to-service authentication - Worker
authorization (which jobs can execute) - Admin API access control

# # Monitoring Strategy

# ## Prometheus Metrics

**New Metrics for Multinode**:

    orchestrator_instance_requests_total{instance="orch-1"}
    orchestrator_instance_latency_seconds{instance="orch-1"}
    redis_cluster_nodes_up
    redis_cluster_slot_coverage
    load_balancer_backend_status{backend="orch-1",status="up|down"}
    worker_pool_size{tier="small",region="us-east"}

# ## Distributed Tracing

**Tools**: Jaeger, OpenTelemetry

**Trace Spans**: - API request → Load balancer → Orchestrator → Worker →
Redis - Identify slow components - Debug cross-service issues

# # Migration Path

# ## Month 1: Foundation

-   Week 1-2: Service Registry
-   Week 3: Load Balancer
-   Week 4: Multi-Orchestrator Testing

# ## Month 2: Resilience

-   Week 1-2: Redis Cluster
-   Week 3: Stateless Orchestrator
-   Week 4: Database Abstraction

# ## Month 3: Production

-   Week 1-2: Auto-Scaling
-   Week 3: Monitoring/Tracing
-   Week 4: Production Deployment

# # Success Criteria

-   [ ] Zero downtime during single node failure
-   [ ] Horizontal scaling verified (2x capacity with 2x orchestrators)
-   [ ] Redis cluster tested with node failures
-   [ ] Load balancer distributes traffic evenly
-   [ ] Service registry updates propagate within 5s
-   [ ] Auto-scaling triggers correctly under load
-   [ ] All services instrumented with metrics/tracing

# # References

-   **Current Architecture**:
    `docs/technical/architecture/System_Architecture.md`
-   **Redis**: `pkg/orchestrator/server.go` (Redis integration)
-   **Docker Compose**: `deploy/compose/docker-compose.yml`
-   **Service Discovery**: `pkg/orchestrator/node_registry.go`

# # Next Steps

1.  Review this plan with team
2.  Prototype Service Registry (Redis-backed)
3.  Test multi-orchestrator setup locally
4.  Design auto-scaling policies
5.  Begin Phase 1 implementation
6.  Exercise the orchestrator dependency health gating so load balancers
    drain nodes correctly during Redis or worker outages
