# Multi-Node Deployment in Local Network

# # Executive Summary

This guide explains how to configure Fluxibri for **multi-node
deployment** across multiple physical machines in your local network.
The current architecture already supports distributed workers through
**Redis-based service discovery** - you just need the right network
configuration.

**Current Capability**: ✅ Workers can run on separate machines and
auto-register with the orchestrator **What's Missing**: Network
addresses, Redis accessibility, TLS certificate distribution
**Timeline**: \~1-2 hours for a 3-machine setup

------------------------------------------------------------------------

# # Architecture Overview

# ## Single-Node vs Multi-Node

**Current (Single Node)**:

    ┌─────────────────────────────────────┐
    │      ThinkPad T14s (192.168.1.100) │
    │  ┌──────────┐  ┌────────────────┐  │
    │  │ Redis    │  │ Orchestrator   │  │
    │  │ :6379    │  │ :9000          │  │
    │  └────▲─────┘  └────────┬───────┘  │
    │       │                 │           │
    │  ┌────┴─────────────────▼───────┐  │
    │  │  Workers (pico/micro/small)  │  │
    │  └──────────────────────────────┘  │
    └─────────────────────────────────────┘

**Target (Multi-Node Local Network)**:

    ┌─────────────────────────────────────────────────────────────────┐
    │                   Local Network (192.168.1.0/24)                │
    ├─────────────────────────────────────────────────────────────────┤
    │                                                                  │
    │  ┌────────────────────────────────────────────────────────┐    │
    │  │  Node 1: ThinkPad T14s (192.168.1.100) - COORDINATOR  │    │
    │  ├────────────────────────────────────────────────────────┤    │
    │  │  • Redis (exposed on 192.168.1.100:6379)              │    │
    │  │  • Orchestrator (exposed on 192.168.1.100:9000)       │    │
    │  │  • API Server (exposed on 192.168.1.100:8100)         │    │
    │  │  • Worker Micro (local, registers to Redis)           │    │
    │  └────────────────────────────────────────────────────────┘    │
    │                           ▲                                      │
    │                           │ Service Discovery via Redis          │
    │          ┌────────────────┴────────────────┐                    │
    │          │                                  │                    │
    │  ┌───────▼──────────────────┐  ┌───────────▼────────────────┐  │
    │  │  Node 2: Desktop AMD GPU │  │  Node 3: Laptop Intel      │  │
    │  │  (192.168.1.101)         │  │  (192.168.1.102)           │  │
    │  ├──────────────────────────┤  ├────────────────────────────┤  │
    │  │  • Worker Small (GPU)    │  │  • Worker Pico (CPU-only)  │  │
    │  │  • REDIS_URL=            │  │  • REDIS_URL=              │  │
    │  │    192.168.1.100:6379    │  │    192.168.1.100:6379      │  │
    │  │  • ORCHESTRATOR_ADDR=    │  │  • ORCHESTRATOR_ADDR=      │  │
    │  │    192.168.1.100:9000    │  │    192.168.1.100:9000      │  │
    │  └──────────────────────────┘  └────────────────────────────┘  │
    └─────────────────────────────────────────────────────────────────┘

------------------------------------------------------------------------

# # Configuration Strategy

# ## Key Principle: Host vs Container Addresses

**CRITICAL**: You need **different addresses** for host-to-host
communication vs Docker container networking.

  -----------------------------------------------------------------------------
  Context             Redis Address           Orchestrator Address
  ------------------- ----------------------- ---------------------------------
  **Container →       `redis:6379`            `orchestrator:9000`
  Container (same                             
  host)**                                     

  **Host tool →       `localhost:6379`        `localhost:9000`
  Container (same                             
  host)**                                     

  **Host → Host       `192.168.1.100:6379`    `192.168.1.100:9000`
  (cross-network)**                           

  **Container → Host  `192.168.1.100:6379`    `192.168.1.100:9000`
  (cross-network)**                           
  -----------------------------------------------------------------------------

# ## Configuration Files by Node

# ### Quickstart Checklist (Coordinator + 2 Workers)

1.  **Reserve LAN IPs**

    - Coordinator (orchestrator + Redis + API): `192.168.2.10`
    - Worker #1 (Raspberry Pi): `192.168.2.11`
    - Worker #2 (Laptop): `192.168.2.12`

2.  **Coordinator `.env.local`** (create if absent)

    ``` bash
    echo "REDIS_HOST=192.168.2.10" >> .env.local
    echo "REDIS_URL=redis://:change_me_now@192.168.2.10:6379/0" >> .env.local
    echo "REDIS_PASSWORD=change_me_now" >> .env.local
    echo "ORCHESTRATOR_ADVERTISE_ADDR=192.168.2.10:9000" >> .env.local
    echo "API_SERVER_HOST=192.168.2.10" >> .env.local
    echo "API_SERVER_PORT=8100" >> .env.local
    echo "SERVICE_REGISTRY_ENABLED=1" >> .env.local
    ```

    Use the same strong password in every worker's `REDIS_URL`.

3.  **Generate TLS bundle with LAN SANs**

    ``` bash
    ./scripts/setup_tls.sh --hosts "orchestrator.local,192.168.2.10"
    ```

    Copies appear in `certs/` (CA + orchestrator + worker certificates).
    Distribute `ca.crt` plus each worker's signed cert/key to the remote
    machines.

4.  **Worker `.env.local` template** (run on each worker)

    ``` bash
    cat <<'EOF' > .env.local
    REDIS_URL=redis://:change_me_now@192.168.2.10:6379/0
    REDIS_PASSWORD=change_me_now
    ORCHESTRATOR_ADDR=192.168.2.10:9000
    SERVICE_REGISTRY_ENABLED=1
    GRPC_CA_FILE=/opt/fluxibri/certs/ca.crt
    GRPC_CERT_FILE=/opt/fluxibri/certs/worker.crt
    GRPC_KEY_FILE=/opt/fluxibri/certs/worker.key
    EOF
    ```

    Adjust cert paths if you place them elsewhere.

5.  **Start services**

    - Coordinator:
        `./scripts/quickstart.sh --skip-tests && ./fluxibri devstack --non-interactive`
    - Workers:
        `./scripts/quickstart.sh --prepare-only && ./worker --tier=micro`
        (or `small`)
    - Validate registry: `./fluxibri nodes list` (should show both
        workers with LAN IPs)

# ### Node 1 (Coordinator): `.env.local`

``` bash
# =============================================================================
# Node 1: Coordinator (192.168.1.100)
# =============================================================================
# This node runs: Redis, Orchestrator, API Server, 1x Worker Micro
# Other nodes connect to this coordinator's services
# =============================================================================

# Redis Configuration (exposed to network)
REDIS_HOST=0.0.0.0  # Bind to all interfaces (allow remote connections)
REDIS_PORT=6379
REDIS_URL=redis://192.168.1.100:6379/0  # Advertise public IP
REDIS_PASSWORD=your_secure_password_here  # MANDATORY for network exposure

# Orchestrator Configuration (exposed to network)
ORCHESTRATOR_HOST=0.0.0.0  # Bind to all interfaces
ORCHESTRATOR_GRPC_PORT=9000
ORCHESTRATOR_ADVERTISE_ADDR=192.168.1.100:9000  # Public address for service registry

# API Server Configuration (exposed to network)
API_SERVER_HOST=0.0.0.0  # Bind to all interfaces
API_SERVER_PORT=8100

# Service Registry (enabled for multi-node)
SERVICE_REGISTRY_ENABLED=1
SERVICE_REGISTRY_TTL_SEC=30
SERVICE_REGISTRY_HEARTBEAT_INTERVAL_SEC=10

# TLS Configuration (CRITICAL for network deployment)
# Generate certificates with SANs for all node IPs
GRPC_CERT_FILE=/home/matthias/fluxibri_core/certs/coordinator.crt
GRPC_KEY_FILE=/home/matthias/fluxibri_core/certs/coordinator.key
GRPC_CA_FILE=/home/matthias/fluxibri_core/certs/ca.crt

# Worker Configuration (local worker on coordinator)
WORKER_MICRO_HEALTH_PORT=8081
WORKER_MICRO_ADDR=192.168.1.100:8081  # Advertise to service registry

# Machine-Specific Hardware (ThinkPad T14s ARM64)
LLAMA_N_GPU_LAYERS=0  # CPU-only
MAKE_JOBS=8
```

# ### Node 2 (GPU Worker): `.env.local`

``` bash
# =============================================================================
# Node 2: GPU Worker (192.168.1.101)
# =============================================================================
# This node runs: 1x Worker Small (GPU-accelerated)
# Connects to Node 1's Redis and Orchestrator
# =============================================================================

# Redis Configuration (connect to coordinator)
REDIS_HOST=192.168.1.100
REDIS_PORT=6379
REDIS_URL=redis://192.168.1.100:6379/0
REDIS_PASSWORD=your_secure_password_here  # Must match Node 1

# Orchestrator Configuration (connect to coordinator)
ORCHESTRATOR_HOST=192.168.1.100
ORCHESTRATOR_GRPC_PORT=9000
ORCHESTRATOR_ADDR=192.168.1.100:9000

# Service Registry (enabled for auto-registration)
SERVICE_REGISTRY_ENABLED=1
SERVICE_REGISTRY_TTL_SEC=30
SERVICE_REGISTRY_HEARTBEAT_INTERVAL_SEC=10

# TLS Configuration (use coordinator's CA)
GRPC_CERT_FILE=/opt/fluxibri/certs/worker_gpu.crt
GRPC_KEY_FILE=/opt/fluxibri/certs/worker_gpu.key
GRPC_CA_FILE=/opt/fluxibri/certs/ca.crt  # Copy from Node 1

# Worker Configuration (GPU worker advertises to registry)
WORKER_SMALL_HEALTH_PORT=8082
WORKER_SMALL_ADDR=192.168.1.101:8082  # Public IP for health checks

# Machine-Specific Hardware (AMD GPU)
GGML_ATTACH_OPENCL=1  # AMD GPU via OpenCL
LLAMA_N_GPU_LAYERS=32  # Offload to GPU
MAKE_JOBS=12
```

# ### Node 3 (CPU Worker): `.env.local`

``` bash
# =============================================================================
# Node 3: CPU Worker (192.168.1.102)
# =============================================================================
# This node runs: 1x Worker Pico (CPU-only, lightweight)
# Connects to Node 1's Redis and Orchestrator
# =============================================================================

# Redis Configuration (connect to coordinator)
REDIS_HOST=192.168.1.100
REDIS_PORT=6379
REDIS_URL=redis://192.168.1.100:6379/0
REDIS_PASSWORD=your_secure_password_here  # Must match Node 1

# Orchestrator Configuration (connect to coordinator)
ORCHESTRATOR_HOST=192.168.1.100
ORCHESTRATOR_GRPC_PORT=9000
ORCHESTRATOR_ADDR=192.168.1.100:9000

# Service Registry (enabled for auto-registration)
SERVICE_REGISTRY_ENABLED=1
SERVICE_REGISTRY_TTL_SEC=30
SERVICE_REGISTRY_HEARTBEAT_INTERVAL_SEC=10

# TLS Configuration (use coordinator's CA)
GRPC_CERT_FILE=/opt/fluxibri/certs/worker_cpu.crt
GRPC_KEY_FILE=/opt/fluxibri/certs/worker_cpu.key
GRPC_CA_FILE=/opt/fluxibri/certs/ca.crt  # Copy from Node 1

# Worker Configuration (CPU worker advertises to registry)
WORKER_PICO_HEALTH_PORT=8080
WORKER_PICO_ADDR=192.168.1.102:8080  # Public IP for health checks

# Machine-Specific Hardware (Intel CPU)
LLAMA_N_GPU_LAYERS=0  # CPU-only
MAKE_JOBS=4
```

------------------------------------------------------------------------

# # Step-by-Step Setup

# ## 1. Prepare Coordinator (Node 1)

**Goal**: Set up Redis and Orchestrator to accept remote connections.

# ### 1.1 Update Docker Compose for Network Exposure

Edit `deploy/compose/docker-compose.yml` on Node 1:

``` yaml
services:
  redis:
    image: redis/redis-stack-server:7.2.0-v9
    ports:
      - "0.0.0.0:6379:6379"  # Bind to all interfaces (CHANGED from 127.0.0.1)
    command: >
      redis-server
      --requirepass ${REDIS_PASSWORD}
      --bind 0.0.0.0  # Accept connections from any IP
    environment:
      REDIS_ARGS: "--requirepass ${REDIS_PASSWORD}"
    networks:
      - fluxibri

  orchestrator:
    image: localhost:5000/fluxibri-orchestrator:${TAG:-auto}
    ports:
      - "0.0.0.0:9000:9000"  # Bind to all interfaces (CHANGED)
    environment:
      REDIS_URL: "redis://:${REDIS_PASSWORD}@redis:6379/0"  # Add password
      ORCHESTRATOR_ADVERTISE_ADDR: "192.168.1.100:9000"  # Public address
      SERVICE_REGISTRY_ENABLED: "1"
    networks:
      - fluxibri

  api_server:
    image: localhost:5000/fluxibri-api_server:${TAG:-auto}
    ports:
      - "0.0.0.0:8100:8100"  # Bind to all interfaces (CHANGED)
    environment:
      ORCHESTRATOR_ADDR: "orchestrator:9000"  # Local container name
      SERVICE_REGISTRY_ENABLED: "1"
    networks:
      - fluxibri
```

# ### 1.2 Generate Network-Wide TLS Certificates

``` bash
# On Node 1 (Coordinator)
cd /home/matthias/fluxibri_core

# Generate CA for all nodes
./scripts/setup_tls.sh --ca-only

# Generate coordinator certificate with SANs for all IPs
./scripts/setup_tls.sh \
  --cert-name coordinator \
  --san "DNS:orchestrator,DNS:localhost,IP:192.168.1.100"

# Generate worker certificates for remote nodes
./scripts/setup_tls.sh \
  --cert-name worker_gpu \
  --san "DNS:worker-small,IP:192.168.1.101"

./scripts/setup_tls.sh \
  --cert-name worker_cpu \
  --san "DNS:worker-pico,IP:192.168.1.102"

# Verify certificates include all SANs
openssl x509 -in certs/coordinator.crt -text -noout | grep -A1 "Subject Alternative Name"
```

# ### 1.3 Configure Firewall

``` bash
# On Node 1 (if using ufw/firewalld)
sudo ufw allow from 192.168.1.0/24 to any port 6379 comment 'Redis for Fluxibri workers'
sudo ufw allow from 192.168.1.0/24 to any port 9000 comment 'Orchestrator gRPC'
sudo ufw allow from 192.168.1.0/24 to any port 8100 comment 'API Server HTTP'
```

# ### 1.4 Start Coordinator Stack

``` bash
# Set Redis password in .env.local
echo "REDIS_PASSWORD=$(openssl rand -base64 32)" >> .env.local

# Build and start stack
./scripts/quickstart.sh
./fluxibri up --quick --non-interactive

# Verify services are accessible from network
./fluxibri status
```

# ## 2. Prepare Worker Nodes (Node 2 & 3)

**Goal**: Install workers that auto-register with the coordinator.

# ### 2.1 Copy Fluxibri Binaries

``` bash
# On Node 1: Build worker binaries
./scripts/quickstart.sh --build-only

# Package binaries and certificates
tar -czf fluxibri-worker.tar.gz \
  bin/worker_small \
  bin/worker_pico \
  certs/ca.crt \
  certs/worker_gpu.crt \
  certs/worker_gpu.key \
  certs/worker_cpu.crt \
  certs/worker_cpu.key

# Transfer to worker nodes
scp fluxibri-worker.tar.gz user@192.168.1.101:/opt/fluxibri/
scp fluxibri-worker.tar.gz user@192.168.1.102:/opt/fluxibri/
```

# ### 2.2 Extract and Configure on Worker Nodes

``` bash
# On Node 2 (192.168.1.101)
ssh user@192.168.1.101
cd /opt/fluxibri
tar -xzf fluxibri-worker.tar.gz

# Create .env.local (see Node 2 config above)
cat > .env.local <<'EOF'
REDIS_URL=redis://192.168.1.100:6379/0
REDIS_PASSWORD=your_secure_password_here  # Copy from Node 1
ORCHESTRATOR_ADDR=192.168.1.100:9000
SERVICE_REGISTRY_ENABLED=1
WORKER_SMALL_HEALTH_PORT=8082
WORKER_SMALL_ADDR=192.168.1.101:8082
GRPC_CERT_FILE=/opt/fluxibri/certs/worker_gpu.crt
GRPC_KEY_FILE=/opt/fluxibri/certs/worker_gpu.key
GRPC_CA_FILE=/opt/fluxibri/certs/ca.crt
GGML_ATTACH_OPENCL=1
LLAMA_N_GPU_LAYERS=32
EOF

# Repeat similar steps for Node 3 (worker_pico)
```

# ### 2.3 Start Workers

``` bash
# On Node 2 (GPU Worker)
./bin/worker_small \
  --tier small \
  --health-port 8082 \
  --orchestrator-addr 192.168.1.100:9000

# On Node 3 (CPU Worker)
./bin/worker_pico \
  --tier pico \
  --health-port 8080 \
  --orchestrator-addr 192.168.1.100:9000
```

**Systemd Service Example** (Node 2):

``` ini
[Unit]
Description=Fluxibri Worker Small (GPU)
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
User=fluxibri
WorkingDirectory=/opt/fluxibri
EnvironmentFile=/opt/fluxibri/.env.local
ExecStart=/opt/fluxibri/bin/worker_small \
  --tier small \
  --health-port 8082 \
  --orchestrator-addr 192.168.1.100:9000
Restart=on-failure
RestartSec=10s

[Install]
WantedBy=multi-user.target
```

# ## 3. Verify Multi-Node Deployment

# ### 3.1 Check Service Registry

``` bash
# On Node 1 (Coordinator)
redis-cli -h localhost -p 6379 -a your_password KEYS "fluxibri:registry:*"

# Expected output:
# fluxibri:registry:worker:micro:worker-micro-1729267890123456789
# fluxibri:registry:worker:small:worker-small-1729267890234567890
# fluxibri:registry:worker:pico:worker-pico-1729267890345678901
# fluxibri:registry:orchestrator::orchestrator--1729267890456789012
```

# ### 3.2 Check Worker Health Endpoints

``` bash
# From Node 1, check remote workers
curl http://192.168.1.101:8082/health  # Node 2 (GPU)
curl http://192.168.1.102:8080/health  # Node 3 (CPU)

# Expected: {"status":"healthy","tier":"small","uptime":"120s"}
```

# ### 3.3 Run Test Query

``` bash
# On Node 1 (Coordinator)
./fluxibri ask "What is the capital of France?"

# Check logs to see which worker handled the job
docker logs compose-orchestrator-1 | grep "Dispatched job"
# Expected: Job dispatched to worker at 192.168.1.101:8082 (small tier)
```

------------------------------------------------------------------------

# # Docker Compose Override Pattern

**Alternative**: Use Docker Compose override files for cleaner
separation.

# ## `deploy/compose/docker-compose.override.yml` (Node 1)

``` yaml
version: '3.8'

services:
  redis:
    ports:
      - "0.0.0.0:6379:6379"  # Network-wide exposure
    command: >
      redis-server
      --requirepass ${REDIS_PASSWORD}
      --bind 0.0.0.0

  orchestrator:
    ports:
      - "0.0.0.0:9000:9000"
    environment:
      ORCHESTRATOR_ADVERTISE_ADDR: "${COORDINATOR_IP}:9000"
      REDIS_URL: "redis://:${REDIS_PASSWORD}@redis:6379/0"

  api_server:
    ports:
      - "0.0.0.0:8100:8100"
```

**Usage**:

``` bash
# Automatically merges with docker-compose.yml
docker compose -f deploy/compose/docker-compose.yml \
               -f deploy/compose/docker-compose.override.yml \
               up -d
```

------------------------------------------------------------------------

# # Security Considerations

# ## 1. Redis Password (MANDATORY)

**Never expose Redis without authentication in a network deployment.**

``` bash
# Generate strong password
openssl rand -base64 32

# Add to .env.local on ALL nodes
REDIS_PASSWORD=your_generated_password_here
```

# ## 2. TLS Certificate Validation

**Ensure all worker certificates are signed by the same CA:**

``` bash
# Verify certificate chain
openssl verify -CAfile certs/ca.crt certs/worker_gpu.crt
# Expected: certs/worker_gpu.crt: OK
```

# ## 3. Firewall Rules

**Restrict access to trusted IPs only:**

``` bash
# Node 1: Only allow specific worker IPs
sudo ufw allow from 192.168.1.101 to any port 6379
sudo ufw allow from 192.168.1.102 to any port 6379
sudo ufw deny from any to any port 6379  # Deny others
```

# ## 4. Network Isolation

**Use VLANs or VPNs for production:**

-   Option 1: Dedicated VLAN (192.168.100.0/24)
-   Option 2: WireGuard mesh network
-   Option 3: Kubernetes with NetworkPolicies

------------------------------------------------------------------------

# # Troubleshooting

# ## Issue: Workers can't connect to Redis

**Symptoms**: Worker logs show "dial tcp: connection refused"

**Diagnosis**:

``` bash
# On worker node, test Redis connectivity
telnet 192.168.1.100 6379
# Or:
nc -zv 192.168.1.100 6379

# If fails, check firewall on Node 1
sudo ufw status | grep 6379
```

**Solution**: Ensure Redis is bound to 0.0.0.0 (not 127.0.0.1) and
firewall allows traffic.

# ## Issue: Workers register but orchestrator can't connect

**Symptoms**: Worker appears in registry but gRPC calls fail

**Diagnosis**:

``` bash
# Check registered address
redis-cli -h 192.168.1.100 -a password GET "fluxibri:registry:worker:small:*"

# Verify worker is reachable
grpcurl -insecure 192.168.1.101:8082 list
```

**Solution**: Ensure `WORKER_SMALL_ADDR` uses public IP
(192.168.1.101:8082), not localhost.

# ## Issue: TLS handshake failures

**Symptoms**: "x509: certificate is valid for localhost, not
192.168.1.100"

**Diagnosis**:

``` bash
# Check certificate SANs
openssl x509 -in certs/coordinator.crt -text -noout | grep -A1 "Subject Alternative Name"
```

**Solution**: Regenerate certificates with all node IPs in SANs:

``` bash
./scripts/setup_tls.sh --cert-name coordinator \
  --san "DNS:orchestrator,DNS:localhost,IP:192.168.1.100,IP:192.168.1.101,IP:192.168.1.102"
```

# ## Issue: Service registry shows stale nodes

**Symptoms**: Worker node is offline but still appears in discovery

**Diagnosis**:

``` bash
# Check TTL on registry keys
redis-cli -h localhost -a password TTL "fluxibri:registry:worker:small:worker-small-123"
# If returns -1: key has no expiration (bug)
# If returns -2: key expired and removed (correct)
```

**Solution**: Wait for TTL expiration (30s default) or manually delete:

``` bash
redis-cli -h localhost -a password DEL "fluxibri:registry:worker:small:worker-small-123"
```

------------------------------------------------------------------------

# # Performance Optimization

# ## 1. Redis Connection Pooling

**For high-throughput deployments, increase pool size:**

``` bash
# Node 1 .env.local
REDIS_POOL_SIZE=200  # Default: 100
```

# ## 2. Service Discovery Caching

**Workers cache discovery results for 1s to reduce Redis load.**

Monitor cache hit rate:

``` bash
# Check Prometheus metrics
curl http://192.168.1.100:9090/metrics | grep discovery_cache_hits
```

# ## 3. Heartbeat Interval Tuning

**Trade-off: Faster failover detection vs Redis load**

``` bash
# Aggressive (faster failover, higher Redis load)
SERVICE_REGISTRY_TTL_SEC=15
SERVICE_REGISTRY_HEARTBEAT_INTERVAL_SEC=5

# Conservative (slower failover, lower Redis load)
SERVICE_REGISTRY_TTL_SEC=60
SERVICE_REGISTRY_HEARTBEAT_INTERVAL_SEC=20
```

------------------------------------------------------------------------

# # Migration Path to Production

# ## Phase 1: Local Network (Current Guide)

-   ✅ Manual worker deployment
-   ✅ Single Redis instance
-   ✅ Static IP addresses
-   ✅ Self-signed TLS certificates

# ## Phase 2: Kubernetes (Future)

-   ⏳ Redis Cluster (HA)
-   ⏳ Orchestrator StatefulSet (HA)
-   ⏳ Worker DaemonSet (auto-scaling)
-   ⏳ Service mesh (Istio/Linkerd)

See `docs/architecture/Multinode_Implementation_Plan.md` for full
roadmap.

------------------------------------------------------------------------

# # Configuration Reference

# ## Environment Variables for Multi-Node

  -----------------------------------------------------------------------------------------------
  Variable                        Node 1 (Coordinator)    Node 2/3 (Workers)     Description
  ------------------------------- ----------------------- ---------------------- ----------------
  `REDIS_HOST`                    `0.0.0.0`               `192.168.1.100`        Redis bind
                                                                                 address

  `REDIS_PASSWORD`                `<password>`            `<same>`               Redis
                                                                                 authentication

  `ORCHESTRATOR_ADVERTISE_ADDR`   `192.168.1.100:9000`    N/A                    Orchestrator
                                                                                 public address

  `ORCHESTRATOR_ADDR`             `localhost:9000`        `192.168.1.100:9000`   Orchestrator
                                                                                 client address

  `SERVICE_REGISTRY_ENABLED`      `1`                     `1`                    Enable
                                                                                 auto-discovery

  `WORKER_*_ADDR`                 `192.168.1.100:808X`    `192.168.1.10X:808X`   Worker advertise
                                                                                 address
  -----------------------------------------------------------------------------------------------

# ## Port Assignments

  Service             Port        Protocol   Exposed to Network?
  ------------------- ----------- ---------- --------------------------
  Redis               6379        TCP        ✅ Yes (coordinator)
  Orchestrator gRPC   9000        gRPC/TLS   ✅ Yes (coordinator)
  API Server HTTP     8100        HTTP/TLS   ✅ Yes (coordinator)
  Worker Health       8080-8082   HTTP       ✅ Yes (all workers)
  Retriever gRPC      9001        gRPC/TLS   ❌ Local only
  Prometheus          9090        HTTP       ❌ Local only (optional)

------------------------------------------------------------------------

# # References

-   **Service Discovery Architecture**:
    `docs/technical/architecture/Network_Topology_And_Node_Discovery_2025-10-18.md`
-   **Service Registry Implementation**:
    `pkg/registry/service_registry.go`
-   **Multi-Node Roadmap**:
    `docs/architecture/Multinode_Implementation_Plan.md`
-   **TLS Setup Script**: `scripts/setup_tls.sh`
-   **Configuration Hierarchy**: `AGENTS.md` (Environment Configuration
    section)

------------------------------------------------------------------------

# # Quick Start Checklist

-   [ ] **Node 1**: Generate Redis password, update `.env.local`
-   [ ] **Node 1**: Generate TLS certificates with network SANs
-   [ ] **Node 1**: Update `docker-compose.yml` to bind 0.0.0.0
-   [ ] **Node 1**: Configure firewall rules
-   [ ] **Node 1**: Start stack, verify Redis/Orchestrator accessible
-   [ ] **Node 2/3**: Copy worker binaries and certificates
-   [ ] **Node 2/3**: Create `.env.local` with coordinator IPs
-   [ ] **Node 2/3**: Start worker services
-   [ ] **All Nodes**: Verify service registry shows all workers
-   [ ] **Node 1**: Run test query, confirm distributed execution
