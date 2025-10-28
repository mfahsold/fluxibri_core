# Multi-Node Setup Plan - 1 Orchestrator + 2 Workers

# # Architecture Overview

    ┌─────────────────────────────────────────────────────────────────┐
    │  Laptop (192.168.2.113) - COORDINATOR NODE                     │
    ├─────────────────────────────────────────────────────────────────┤
    │  ✅ Redis (6379) - Service Registry + Job Queue                │
    │  ✅ Orchestrator (9000) - Job Routing + Worker Management      │
    │  ✅ API Server (8100) - HTTP/REST Interface                     │
    │  ✅ Retriever (9001) - RAG/Warp-Core Index                      │
    │  ✅ SearxNG (8888) - Web Research                               │
    │  ✅ Latent Reasoner (9105) - Latent Reasoning                   │
    │  ⚠️  Worker Micro (optional - local inference)                  │
    └─────────────────────────────────────────────────────────────────┘
                  ↓ (Redis pub/sub, gRPC)
    ┌─────────────────────────────────────────────────────────────────┐
    │  Worker Node 1 (192.168.2.XXX) - WORKER ONLY                   │
    ├─────────────────────────────────────────────────────────────────┤
    │  🔧 Worker Small (port TBD)                                     │
    │  🔧 Worker Big (optional - large model)                         │
    │  📊 Health Endpoint (8080) - Service Registry                   │
    └─────────────────────────────────────────────────────────────────┘
                  ↑ (Redis connection, gRPC response)
    ┌─────────────────────────────────────────────────────────────────┐
    │  Worker Node 2 (192.168.2.YYY) - WORKER ONLY                   │
    ├─────────────────────────────────────────────────────────────────┤
    │  🔧 Worker Small (port TBD)                                     │
    │  🔧 Worker Big (optional - large model)                         │
    │  📊 Health Endpoint (8080) - Service Registry                   │
    └─────────────────────────────────────────────────────────────────┘

# # Current Status (2025-10-20)

# ## ✅ COMPLETED (Foundation Ready)

1.  **Service Discovery Infrastructure**
    - `pkg/discovery/redis_registry.go` - Redis-backed service
        registry
    - `pkg/discovery/client.go` - Dynamic instance resolution
    - Load balancing strategies: RoundRobin, Random, PreferFreshest
    - Tests: 85% coverage (client_test.go)
2.  **Configuration**
    - `.env.multinode` - Network configuration template
        (192.168.2.113)
    - Redis password authentication (`REDIS_PASSWORD`)
    - Orchestrator advertise address (`ORCHESTRATOR_ADVERTISE_ADDR`)
3.  **Docker Compose**
    - `docker-compose.multinode.yml` - HAProxy + 2x orchestrator (HA
        setup)
    - CAVEAT: This is for **local HA** (2 orchestrators on 1 machine)
    - NOT suitable for **distributed workers** (needs separate compose
        for workers)

# ## ⚠️ GAPS (Work Required)

# ### GAP 1: Remote Worker Docker Compose ❌ MISSING

**Problem**: `docker-compose.multinode.yml` assumes all services on same
host. **Need**: Separate `docker-compose.worker.yml` for worker nodes.

**Required File**: `deploy/compose/docker-compose.worker.yml`

``` yaml
# Worker-only compose for remote nodes
# Usage on Worker Node 1/2:
# docker compose -f docker-compose.worker.yml up
services:
  worker_small:
    image: "${REGISTRY}/fluxibri-worker_small:${TAG}"
    environment:
# Connect to REMOTE Redis
      REDIS_URL: "redis://:${REDIS_PASSWORD}@192.168.2.113:6379/0"
# Connect to REMOTE Orchestrator (for initial registration)
      ORCHESTRATOR_ADDR: "192.168.2.113:9000"
# Advertise THIS node's IP (not localhost!)
      NODE_IP: "${WORKER_NODE_IP}"  # e.g., 192.168.2.114
# Health endpoint for service discovery
      WORKER_HEALTH_PORT: "8080"
      WORKER_HEALTH_ADDR: "${WORKER_NODE_IP}:8080"
# Service registry
      SERVICE_REGISTRY_ENABLED: "1"
# TLS certificates (sync from coordinator)
      GRPC_CERT_FILE: "/app/certs/worker.crt"
      GRPC_KEY_FILE: "/app/certs/worker.key"
      GRPC_CA_FILE: "/app/certs/ca.crt"
    ports:
      - "8080:8080"  # Health endpoint (must be accessible from coordinator)
    volumes:
      - ./certs:/app/certs:ro  # TLS certificates
      - ./models:/models:ro    # Model storage (must be synced or NFS)
```

# ### GAP 2: TLS Certificate Distribution ❌ MISSING

**Problem**: Workers need valid TLS certificates to authenticate with
orchestrator. **Need**: Certificate sync mechanism.

**Options**: - **A) Manual rsync** (simple, works for 2 nodes):
`bash   # On coordinator:   rsync -avz certs/ worker1:/path/to/fluxibri/certs/   rsync -avz certs/ worker2:/path/to/fluxibri/certs/` -
**B) NFS mount** (shared certs/ directory):
`bash   # On coordinator: export /home/matthias/fluxibri_core/certs   # On workers: mount 192.168.2.113:/path/to/certs /app/certs` -
**C) Ansible playbook** (automated, scalable):
`yaml   # deploy/ansible/sync-certs.yml   - hosts: workers     tasks:       - copy: src=certs/ dest=/opt/fluxibri/certs/`

**RECOMMENDATION**: Start with **A) rsync** (simplest for 2 nodes).

# ### GAP 3: Model Storage Strategy ❌ NEEDS DECISION

**Problem**: Workers need access to model files (2-7 GB each). **Need**:
Decide how to distribute models.

**Options**: - **A) NFS/Samba mount** (shared `/models` from
coordinator): - ✅ PRO: Single source of truth, no duplication - ❌ CON:
Network latency, single point of failure - **Use case**: Small cluster
(2-3 nodes), fast LAN (1 Gbps+)

-   **B) Local copy on each worker** (rsync models to each node):
    - ✅ PRO: No network dependency during inference
    - ❌ CON: Storage duplication (14-28 GB per worker for 2 tiers)
    - **Use case**: Workers have sufficient disk space
-   **C) Docker registry** (pre-baked models in worker images):
    - ✅ PRO: Self-contained images, no runtime sync
    - ❌ CON: Large images (5-10 GB), slow rebuild on model changes
    - **Use case**: Immutable infrastructure, infrequent model updates

**RECOMMENDATION**: Start with **B) Local copy** (fastest inference, no
network dependency).

# ### GAP 4: Worker Registration Flow ❌ NEEDS IMPLEMENTATION

**Problem**: Workers must register with service registry on startup.
**Current State**: Worker code has health endpoint
(`WORKER_HEALTH_PORT`) but **registration logic may be incomplete**.

**Need**: Verify worker registration in `cmd/worker_*/main.go`.

**Expected Flow**: 1. Worker starts, initializes model 2. Worker
registers with Redis:
`HSET services:worker_small:{node_id} address={ip}:{port} last_seen={timestamp}`
3. Worker sends periodic heartbeats (every 10s) 4. Orchestrator
discovers workers via `pkg/discovery/client.go` 5. Orchestrator routes
jobs to workers via Redis pub/sub

**TODO**: Audit `cmd/worker_small/main.go` for service registry
integration.

# ### GAP 5: Firewall Configuration ❌ NOT AUTOMATED

**Problem**: Firewall rules needed on coordinator for remote worker
connections. **Need**: ufw/iptables rules.

**Required Ports** (on coordinator 192.168.2.113):

``` bash
# Allow Redis from worker subnet
sudo ufw allow from 192.168.2.0/24 to any port 6379 comment 'Fluxibri Redis'

# Allow Orchestrator gRPC from worker subnet
sudo ufw allow from 192.168.2.0/24 to any port 9000 comment 'Fluxibri Orchestrator'

# Optional: API access from workers (if workers need to query API)
sudo ufw allow from 192.168.2.0/24 to any port 8100 comment 'Fluxibri API'

# Verify rules
sudo ufw status numbered
```

**Required Ports** (on each worker node):

``` bash
# Allow health endpoint checks from coordinator
sudo ufw allow from 192.168.2.113 to any port 8080 comment 'Fluxibri Health'

# Verify rules
sudo ufw status numbered
```

# ### GAP 6: Network Discovery ❌ NOT IMPLEMENTED

**Problem**: Orchestrator needs to discover worker IPs dynamically.
**Current State**: Workers register in Redis, but **orchestrator may not
poll registry**.

**Need**: Verify orchestrator uses `pkg/discovery/client.go` for worker
resolution.

**Expected Code** (in `pkg/orchestrator/server.go`):

``` go
// Worker discovery client
workerDiscovery := discovery.NewRedisClient(redisClient, "worker_small", discovery.RoundRobin)

// Resolve worker address
workerAddr, err := workerDiscovery.GetNextAddress()
if err != nil {
    return fmt.Errorf("no workers available: %w", err)
}

// Connect to worker via gRPC
conn, err := grpc.Dial(workerAddr, grpcOpts...)
```

**TODO**: Audit `pkg/orchestrator/server.go` for discovery integration.

# # Implementation Plan (DRY/KISS Approach)

# ## Phase 1: Coordinator Setup (this laptop) - 30 minutes

**Goal**: Get coordinator services running and accessible from network.

1.  **Update `.env.local` with network config**:

    ``` bash
# Append multinode settings to .env.local
    cat .env.multinode >> .env.local

# Verify REDIS_BIND_HOST=0.0.0.0
    grep REDIS_BIND_HOST .env.local
    ```

2.  **Generate TLS certificates with network IPs**:

    ``` bash
# Regenerate certs with SAN entries for network access
# TODO: Update scripts/setup_tls.sh to include ${COORDINATOR_IP}
    scripts/setup_tls.sh --san "192.168.2.113"
    ```

3.  **Configure firewall** (coordinator):

    ``` bash
    sudo ufw allow from 192.168.2.0/24 to any port 6379 comment 'Fluxibri Redis'
    sudo ufw allow from 192.168.2.0/24 to any port 9000 comment 'Fluxibri Orchestrator'
    sudo ufw reload
    ```

4.  **Start coordinator services**:

    ``` bash
# Use standard docker-compose (NOT multinode.yml yet)
    ./fluxibri up --quick

# Verify Redis accessible from network
    redis-cli -h 192.168.2.113 -a "${REDIS_PASSWORD}" PING
    ```

5.  **Verify service registry**:

    ``` bash
# Check orchestrator registered itself
    docker exec compose-redis-1 redis-cli -a "${REDIS_PASSWORD}" KEYS "services:*"
    ```

# ## Phase 2: Worker Node Preparation - 45 minutes (per node)

**Goal**: Prepare worker nodes with Docker, models, and certificates.

1.  **Install Docker on worker nodes** (if not present):

    ``` bash
# On Worker Node 1/2:
    curl -fsSL https://get.docker.com | sh
    sudo usermod -aG docker $USER
    ```

2.  **Create fluxibri directory structure**:

    ``` bash
# On Worker Node 1/2:
    mkdir -p ~/fluxibri_worker/{certs,models,logs}
    cd ~/fluxibri_worker
    ```

3.  **Copy TLS certificates from coordinator**:

    ``` bash
# On coordinator:
    rsync -avz certs/ worker1:~/fluxibri_worker/certs/
    rsync -avz certs/ worker2:~/fluxibri_worker/certs/
    ```

4.  **Copy or download models**:

    ``` bash
# Option A: rsync from coordinator (slow, 2-7 GB per model)
    rsync -avz models/tinyllama-1.1b-chat/ worker1:~/fluxibri_worker/models/tinyllama-1.1b-chat/

# Option B: Download directly on worker (faster if internet > LAN)
    huggingface-cli download TinyLlama/TinyLlama-1.1B-Chat-v1.0 \
      --local-dir ~/fluxibri_worker/models/tinyllama-1.1b-chat/
    ```

5.  **Create `.env.worker` configuration**:

    ``` bash
# On Worker Node 1:
    cat > .env.worker << 'EOF'
# Worker Node 1 Configuration
    WORKER_NODE_IP=192.168.2.114  # Replace with actual IP
    COORDINATOR_IP=192.168.2.113
    REDIS_PASSWORD=fyKH+cCdIuF0jTZorujndUDRCr0wmRWLQ1bDpimsDVA=
    REDIS_URL=redis://:${REDIS_PASSWORD}@${COORDINATOR_IP}:6379/0
    MODEL_CACHE=/home/user/fluxibri_worker/models
    SMALL_MODEL_PATH=/models/tinyllama-1.1b-chat/tinyllama-1.1b-chat-v1.0.Q4_0.gguf
    REGISTRY=localhost:5000
    TAG=latest
    EOF
    ```

6.  **Configure firewall** (worker nodes):

    ``` bash
# On Worker Node 1/2:
    sudo ufw allow from 192.168.2.113 to any port 8080 comment 'Fluxibri Health'
    sudo ufw reload
    ```

# ## Phase 3: Create Worker Compose File - 20 minutes

**Goal**: Create reusable docker-compose file for worker-only
deployments.

1.  **Create `deploy/compose/docker-compose.worker.yml`**:

    - See GAP 1 above for template
    - Use `env_file: .env.worker` instead of hardcoded values
    - Expose health endpoint on port 8080
    - Mount models and certs from local paths

2.  **Test worker compose locally** (on coordinator first):

    ``` bash
# Dry-run on coordinator to validate syntax
    docker compose -f deploy/compose/docker-compose.worker.yml config
    ```

# ## Phase 4: Deploy Workers - 15 minutes (per node)

**Goal**: Start worker containers and verify registration.

1.  **Copy worker compose to worker nodes**:

    ``` bash
# On coordinator:
    scp deploy/compose/docker-compose.worker.yml worker1:~/fluxibri_worker/
    scp deploy/compose/docker-compose.worker.yml worker2:~/fluxibri_worker/
    ```

2.  **Start worker containers**:

    ``` bash
# On Worker Node 1:
    cd ~/fluxibri_worker
    docker compose -f docker-compose.worker.yml up -d

# Check logs
    docker logs -f fluxibri-worker_small-1
    ```

3.  **Verify worker registration** (on coordinator):

    ``` bash
# Check Redis for worker entries
    docker exec compose-redis-1 redis-cli -a "${REDIS_PASSWORD}" \
      KEYS "services:worker_small:*"

# Should show:
# services:worker_small:192.168.2.114:8080
# services:worker_small:192.168.2.115:8080
    ```

4.  **Test worker health endpoint** (from coordinator):

    ``` bash
# Curl health endpoint
    curl http://192.168.2.114:8080/health
# Expected: {"status":"healthy","model_loaded":true}
    ```

# ## Phase 5: Integration Testing - 30 minutes

**Goal**: Verify end-to-end inference across coordinator + workers.

1.  **Test query routing**:

    ``` bash
# On coordinator:
    ./fluxibri ask "What is the capital of France?" --tier small

# Should route to remote worker via Redis
    ```

2.  **Monitor Redis job queue**:

    ``` bash
# Watch job queue in real-time
    docker exec compose-redis-1 redis-cli -a "${REDIS_PASSWORD}" \
      MONITOR | grep "jobs.small"
    ```

3.  **Check worker logs** (on worker node):

    ``` bash
# Should see job received and processed
    docker logs -f fluxibri-worker_small-1 | grep "JOB_RECEIVED"
    ```

4.  **Verify load balancing**:

    ``` bash
# Send 10 queries and check distribution
    for i in {1..10}; do
      ./fluxibri ask "Query $i" --tier small &
    done
    wait

# Check which workers handled jobs
    docker exec compose-redis-1 redis-cli -a "${REDIS_PASSWORD}" \
      HGETALL "metrics:worker_small:192.168.2.114:8080"
    ```

# # Known Issues & Workarounds

# ## Issue 1: Docker Image Registry Access

**Problem**: Worker nodes need access to Docker images. **Workaround
Options**: - **A) Push to Docker Hub/GHCR** (public/private registry) -
**B) Export/import tar files** (scp fluxibri-worker_small.tar to
workers) - **C) Run local registry on coordinator** (port 5000, already
available)

**RECOMMENDATION**: Use **C) Local registry** (already running at
localhost:5000).

``` bash
# On coordinator: Tag and push images
docker tag fluxibri-worker_small:latest localhost:5000/fluxibri-worker_small:latest
docker push localhost:5000/fluxibri-worker_small:latest

# Make registry accessible from network
# Update deploy/compose/docker-compose.yml:
# flux-registry:
# ports:
# - "0.0.0.0:5000:5000"  # Bind to all interfaces

# On workers: Pull from coordinator registry
docker pull 192.168.2.113:5000/fluxibri-worker_small:latest
```

# ## Issue 2: Model File Sync Performance

**Problem**: Rsync 2-7 GB models over LAN is slow (5-10 min per model).
**Workaround**: Use parallel downloads on workers directly from Hugging
Face.

# ## Issue 3: Redis Single Point of Failure

**Problem**: If Redis crashes, entire cluster stops. **Workaround**: Use
Redis Sentinel (3-node cluster for HA). Deferred to Phase 6.

# ## Issue 4: TLS Certificate SANs

**Problem**: Self-signed certs may not include network IPs in Subject
Alternative Names. **Workaround**: Regenerate certs with `--san` flag or
use `--insecure` mode for testing.

# # Security Considerations (Local Network)

**You mentioned**: "ignore some security stuff as we are here in a
secure local network"

**Acceptable Simplifications** (for 192.168.2.0/24 private network): 1.
✅ Use `--insecure` flag for gRPC (skip TLS validation) 2. ✅ Single
Redis password (no per-node auth) 3. ✅ Self-signed certificates (no CA
verification) 4. ✅ Firewall rules limited to /24 subnet (no public
access)

**DO NOT SKIP** (even on private network): 1. ❌ Redis password (prevent
accidental access) 2. ❌ Basic firewall (ufw/iptables) 3. ❌ Service
registry TTL (prevent zombie workers)

# # Next Steps (Priority Order)

1.  **\[HIGH\] Create `docker-compose.worker.yml`** - 30 min
2.  **\[HIGH\] Update `.env.local` with multinode settings** - 5 min
3.  **\[HIGH\] Test coordinator accessibility from network** - 10 min
4.  **\[MEDIUM\] Sync certificates to worker nodes** - 10 min
5.  **\[MEDIUM\] Deploy worker on Node 1 and verify registration** - 20
    min
6.  **\[MEDIUM\] Deploy worker on Node 2 and test load balancing** - 20
    min
7.  **\[LOW\] Document worker node setup guide** - 30 min
8.  **\[LOW\] Create Ansible playbook for automated deployment** - 2
    hours

**Total Estimated Time**: 2-3 hours for fully operational 3-node
cluster.

# # Questions for User

1.  **Worker Node IPs**: What are the IP addresses of Worker Node 1 and
    Worker Node 2?
2.  **Model Strategy**: Do worker nodes have sufficient disk space for
    local model copies (5-10 GB each)?
3.  **Docker Access**: Are worker nodes already running Docker, or do we
    need to install it?
4.  **Testing Mode**: Should we start with `--insecure` gRPC to skip TLS
    complexity initially?
5.  **Worker Tiers**: Should both workers run the same tier (small), or
    different tiers (small + big)?
