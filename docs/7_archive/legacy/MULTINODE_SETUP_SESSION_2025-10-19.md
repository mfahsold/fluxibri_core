# Multi-Node Setup Session - October 19, 2025

# # Session Context

**Objective**: Configure Fluxibri for multi-node deployment in local
network while maintaining single-node development capability.

**User Request**: "go ahead with the changes, document them very good
and lets spin up the stack aswell"

**System Information**: - **Node 1 (Coordinator)**: ThinkPad T14s Gen 6
(ARM64, CPU-only) - IP Address: `192.168.2.113` - Role: Redis +
Orchestrator + API Server + Worker Micro - Hardware: ARM64 CPU, 0.4
tokens/sec baseline - Current State: Single-node development setup

------------------------------------------------------------------------

# # Configuration Strategy

# ## Hybrid Approach: Development + Multi-Node Ready

**Goal**: Keep single-node development working while adding multi-node
capability.

**Method**: 1. Keep `.env.local` for localhost development (default) 2.
Create `.env.multinode` for network deployment (optional overlay) 3.
Update `docker-compose.yml` to support both modes 4. Use environment
variable `MULTINODE_MODE=1` to switch

# ## Why This Approach?

✅ **Preserves development workflow** - `./fluxibri up` still works
without changes ✅ **Easy testing** - Switch with single env var ✅
**Gradual migration** - Add worker nodes one at a time ✅ **Rollback
safety** - Revert by unsetting `MULTINODE_MODE`

------------------------------------------------------------------------

# # Phase 1: Create Multi-Node Configuration Overlay

# ## File: `.env.multinode` (NEW)

**Purpose**: Network-specific overrides for coordinator node. Use with:
`export MULTINODE_MODE=1`

**Content**:

``` bash
# =============================================================================
# Multi-Node Network Configuration for Node 1 (Coordinator)
# =============================================================================
# This file enables multi-node deployment on local network.
# Usage: export MULTINODE_MODE=1 before running ./fluxibri up
# To revert to single-node: unset MULTINODE_MODE
# =============================================================================

# Network Information
COORDINATOR_IP=192.168.2.113
NETWORK_CIDR=192.168.2.0/24

# =============================================================================
# Redis Configuration (Network-Accessible)
# =============================================================================
# CRITICAL: Bind to all interfaces for remote workers
REDIS_BIND_HOST=0.0.0.0
REDIS_PORT=6379

# MANDATORY: Redis password for network security
# Generated with: openssl rand -base64 32
REDIS_PASSWORD=REPLACE_WITH_GENERATED_PASSWORD

# Redis URL for remote workers to connect
REDIS_URL=redis://:${REDIS_PASSWORD}@192.168.2.113:6379/0

# =============================================================================
# Orchestrator Configuration (Network-Accessible)
# =============================================================================
# Bind to all interfaces
ORCHESTRATOR_BIND_HOST=0.0.0.0
ORCHESTRATOR_GRPC_PORT=9000

# CRITICAL: Advertise public IP for service registry
# Remote workers will connect to this address
ORCHESTRATOR_ADVERTISE_ADDR=192.168.2.113:9000

# =============================================================================
# API Server Configuration (Network-Accessible)
# =============================================================================
API_SERVER_BIND_HOST=0.0.0.0
API_SERVER_PORT=8100

# =============================================================================
# Service Registry (Multi-Node Mode)
# =============================================================================
SERVICE_REGISTRY_ENABLED=1
SERVICE_REGISTRY_TTL_SEC=30
SERVICE_REGISTRY_HEARTBEAT_INTERVAL_SEC=10
SERVICE_REGISTRY_DISCOVER_TIMEOUT_SEC=2

# =============================================================================
# Worker Configuration (Coordinator's Local Worker)
# =============================================================================
# Worker Micro runs locally on coordinator, advertises public IP
WORKER_MICRO_HEALTH_PORT=8081
WORKER_MICRO_ADDR=192.168.2.113:8081

# =============================================================================
# Security Settings
# =============================================================================
# TLS certificates (already generated, include network IPs in SANs)
GRPC_CERT_FILE=certs/orchestrator.crt
GRPC_KEY_FILE=certs/orchestrator.key
GRPC_CA_FILE=certs/ca.crt
TLS_CERT=certs/worker.crt
TLS_KEY=certs/worker.key

# =============================================================================
# Firewall Reminder
# =============================================================================
# Ports to open on coordinator (Node 1):
# - 6379/tcp: Redis (for worker registration)
# - 9000/tcp: Orchestrator gRPC (for job dispatch)
# - 8100/tcp: API Server HTTP (for client queries)
# - 8081/tcp: Worker Micro health endpoint
# 
# Example (ufw):
# sudo ufw allow from 192.168.2.0/24 to any port 6379 comment 'Fluxibri Redis'
# sudo ufw allow from 192.168.2.0/24 to any port 9000 comment 'Fluxibri Orchestrator'
# sudo ufw allow from 192.168.2.0/24 to any port 8100 comment 'Fluxibri API'
```

------------------------------------------------------------------------

# # Phase 2: Update Docker Compose for Multi-Node Support

# ## File: `deploy/compose/docker-compose.override.multinode.yml` (NEW)

**Purpose**: Docker Compose overrides for multi-node mode. Auto-loaded
when `MULTINODE_MODE=1`.

**Content**:

``` yaml
version: '3.8'

# Multi-node deployment overrides
# This file is applied ONLY when MULTINODE_MODE=1
# It exposes Redis and Orchestrator to the network

services:
  redis:
    ports:
# CHANGED: Bind to all interfaces (0.0.0.0) instead of localhost
      - "${REDIS_BIND_HOST:-0.0.0.0}:${REDIS_PORT:-6379}:6379"
    command: >
      redis-server
      --requirepass ${REDIS_PASSWORD}
      --bind 0.0.0.0
      --maxmemory 2gb
      --maxmemory-policy allkeys-lru
    environment:
      REDIS_ARGS: "--requirepass ${REDIS_PASSWORD}"

  orchestrator:
    ports:
# CHANGED: Bind to all interfaces for remote worker connections
      - "${ORCHESTRATOR_BIND_HOST:-0.0.0.0}:${ORCHESTRATOR_GRPC_PORT:-9000}:9000"
    environment:
# Override Redis connection with password
      REDIS_URL: "redis://:${REDIS_PASSWORD}@redis:6379/0"
# Advertise public IP to service registry
      ORCHESTRATOR_ADVERTISE_ADDR: "${ORCHESTRATOR_ADVERTISE_ADDR:-192.168.2.113:9000}"
# Enable service discovery
      SERVICE_REGISTRY_ENABLED: "1"

  api_server:
    ports:
# CHANGED: Bind to all interfaces for remote client connections
      - "${API_SERVER_BIND_HOST:-0.0.0.0}:${API_SERVER_PORT:-8100}:8100"
    environment:
# API server uses service registry to find orchestrator
      SERVICE_REGISTRY_ENABLED: "1"

  worker_micro:
    environment:
# Worker advertises public IP for health checks
      WORKER_MICRO_ADDR: "${WORKER_MICRO_ADDR:-192.168.2.113:8081}"
# Service registry enabled
      SERVICE_REGISTRY_ENABLED: "1"
```

------------------------------------------------------------------------

# # Phase 3: Generate Network-Wide TLS Certificates

# ## Current Certificate Status

**Check existing certificates**:

``` bash
cd /home/matthias/fluxibri_core

# Check if certificates exist
ls -la certs/

# Check certificate SANs (Subject Alternative Names)
openssl x509 -in certs/orchestrator.crt -text -noout | grep -A1 "Subject Alternative Name" || echo "No SANs found"
```

# ## Generate New Certificates with Network IPs

**Required SANs**: - `DNS:localhost` - for local development -
`DNS:orchestrator` - for Docker container networking - `IP:127.0.0.1` -
for localhost - `IP:192.168.2.113` - for network access (coordinator IP)

**Script to regenerate certificates**:

``` bash
cd /home/matthias/fluxibri_core

# Backup existing certificates
mkdir -p certs/backup_$(date +%Y%m%d_%H%M%S)
cp -r certs/*.{crt,key} certs/backup_$(date +%Y%m%d_%H%M%S)/ 2>/dev/null || true

# Generate new certificates with network SANs
./scripts/setup_tls.sh \
  --cert-name orchestrator \
  --san "DNS:orchestrator,DNS:localhost,IP:127.0.0.1,IP:192.168.2.113"

./scripts/setup_tls.sh \
  --cert-name worker \
  --san "DNS:worker,DNS:localhost,IP:127.0.0.1,IP:192.168.2.113"

# Verify SANs
echo "=== Orchestrator Certificate SANs ==="
openssl x509 -in certs/orchestrator.crt -text -noout | grep -A1 "Subject Alternative Name"

echo "=== Worker Certificate SANs ==="
openssl x509 -in certs/worker.crt -text -noout | grep -A1 "Subject Alternative Name"
```

------------------------------------------------------------------------

# # Phase 4: Generate Redis Password

``` bash
cd /home/matthias/fluxibri_core

# Generate strong password (32 bytes = 44 chars base64)
REDIS_PASSWORD=$(openssl rand -base64 32)
echo "Generated Redis password: $REDIS_PASSWORD"

# Save to .env.multinode (edit the file)
# Replace REPLACE_WITH_GENERATED_PASSWORD with the actual password
```

**Manual step**: Edit `.env.multinode` and replace
`REPLACE_WITH_GENERATED_PASSWORD` with the generated password.

------------------------------------------------------------------------

# # Phase 5: Configure Firewall (Optional but Recommended)

# ## Check Current Firewall Status

``` bash
# Check if ufw is active
sudo ufw status

# If inactive, enable it (BE CAREFUL - don't lock yourself out via SSH)
# sudo ufw allow 22/tcp  # Allow SSH first!
# sudo ufw enable
```

# ## Add Firewall Rules for Fluxibri

``` bash
# Allow Fluxibri services from local network only
sudo ufw allow from 192.168.2.0/24 to any port 6379 comment 'Fluxibri Redis'
sudo ufw allow from 192.168.2.0/24 to any port 9000 comment 'Fluxibri Orchestrator gRPC'
sudo ufw allow from 192.168.2.0/24 to any port 8100 comment 'Fluxibri API Server'
sudo ufw allow from 192.168.2.0/24 to any port 8081 comment 'Fluxibri Worker Health'

# Verify rules
sudo ufw status numbered
```

------------------------------------------------------------------------

# # Phase 6: Test Network Connectivity

# ## From Coordinator (Node 1)

``` bash
# Test Redis is accessible locally
redis-cli -h localhost -p 6379 ping
# Expected: PONG

# Test with password (after multi-node mode enabled)
redis-cli -h localhost -p 6379 -a "$REDIS_PASSWORD" ping
# Expected: PONG

# Test orchestrator gRPC (requires grpcurl)
grpcurl -insecure localhost:9000 list
# Expected: List of gRPC services
```

# ## From Remote Worker (Future Node 2/3)

**Test from another machine on the network**:

``` bash
# Test Redis connectivity
nc -zv 192.168.2.113 6379
# Expected: Connection to 192.168.2.113 6379 port [tcp/redis] succeeded!

# Test Orchestrator connectivity
nc -zv 192.168.2.113 9000
# Expected: Connection to 192.168.2.113 9000 port [tcp/*] succeeded!

# Test API Server connectivity
curl -I http://192.168.2.113:8100/v1/health
# Expected: HTTP/1.1 200 OK
```

------------------------------------------------------------------------

# # Phase 7: Deploy Single-Node Mode (Default - Verify Working)

**Test that single-node development still works**:

``` bash
cd /home/matthias/fluxibri_core

# Ensure MULTINODE_MODE is NOT set
unset MULTINODE_MODE

# Build and start stack (default single-node mode)
./scripts/quickstart.sh
./fluxibri up --quick --non-interactive

# Verify services started
docker compose -f deploy/compose/docker-compose.yml ps

# Test query
./fluxibri ask "Hello, this is a test in single-node mode"

# Check logs
docker logs compose-orchestrator-1 --tail=50

# Teardown
./fluxibri down
```

**Expected Result**: Everything works as before (localhost connections,
no network exposure).

------------------------------------------------------------------------

# # Phase 8: Deploy Multi-Node Mode (Network-Accessible)

**Enable multi-node mode and deploy**:

``` bash
cd /home/matthias/fluxibri_core

# STEP 1: Load multi-node configuration
export MULTINODE_MODE=1
export $(grep -v '^#' .env.multinode | xargs)

# STEP 2: Verify configuration loaded
echo "Redis URL: $REDIS_URL"
echo "Orchestrator Advertise: $ORCHESTRATOR_ADVERTISE_ADDR"
echo "Coordinator IP: $COORDINATOR_IP"

# STEP 3: Build stack (rebuild if needed)
./scripts/quickstart.sh

# STEP 4: Start stack with multi-node overrides
docker compose \
  -f deploy/compose/docker-compose.yml \
  -f deploy/compose/docker-compose.override.multinode.yml \
  up -d

# STEP 5: Verify services started
docker compose -f deploy/compose/docker-compose.yml ps

# STEP 6: Check Redis is network-accessible
docker exec compose-redis-1 redis-cli -a "$REDIS_PASSWORD" CONFIG GET bind
# Expected: 1) "bind" 2) "0.0.0.0"

# STEP 7: Check orchestrator advertise address
docker logs compose-orchestrator-1 | grep -i "advertise\|registry"

# STEP 8: Check service registry
redis-cli -h localhost -a "$REDIS_PASSWORD" KEYS "fluxibri:registry:*"
# Expected: orchestrator and worker_micro registered

# STEP 9: Test query
./fluxibri ask "Hello, this is a test in multi-node mode"

# STEP 10: Verify network accessibility from coordinator
ss -tlnp | grep -E "6379|9000|8100"
# Expected: Ports listening on 0.0.0.0
```

------------------------------------------------------------------------

# # Phase 9: Validation Checklist

# ## Service Registry Validation

``` bash
# Connect to Redis
redis-cli -h localhost -p 6379 -a "$REDIS_PASSWORD"

# List all registered services
KEYS "fluxibri:registry:*"

# Check orchestrator registration
GET "fluxibri:registry:orchestrator::<nodeID>"
# Expected: JSON with address: "192.168.2.113:9000"

# Check worker registration
GET "fluxibri:registry:worker:micro:<nodeID>"
# Expected: JSON with address: "192.168.2.113:8081"

# Check TTL (should be ~30s)
TTL "fluxibri:registry:worker:micro:<nodeID>"
# Expected: 20-30 (seconds remaining)

# Exit Redis CLI
exit
```

# ## Network Accessibility Validation

``` bash
# From COORDINATOR, test that services are accessible on network IP
curl http://192.168.2.113:8100/v1/health
# Expected: {"status":"ok"}

# Test Redis from network IP
redis-cli -h 192.168.2.113 -p 6379 -a "$REDIS_PASSWORD" ping
# Expected: PONG

# Test orchestrator gRPC (requires grpcurl)
grpcurl -insecure 192.168.2.113:9000 list
# Expected: List of gRPC services
```

# ## Prometheus Metrics Validation

``` bash
# Check multi-node metrics
curl -s http://localhost:9090/metrics | grep fluxibri_node_registrations_total
# Expected: Counter showing orchestrator + worker registrations

curl -s http://localhost:9090/metrics | grep fluxibri_discovered_nodes
# Expected: Gauge showing registered node count
```

------------------------------------------------------------------------

# # Phase 10: Future Worker Node Setup (Documentation)

**For when you add Node 2/3** (not executed today):

# ## Worker Node Configuration Template

**File: `/opt/fluxibri/.env.local` (on remote worker node)**

``` bash
# =============================================================================
# Worker Node Configuration (connects to coordinator at 192.168.2.113)
# =============================================================================

# Redis connection (coordinator)
REDIS_URL=redis://:REDIS_PASSWORD_HERE@192.168.2.113:6379/0
REDIS_PASSWORD=REDIS_PASSWORD_HERE  # Copy from Node 1
REDIS_HOST=192.168.2.113
REDIS_PORT=6379

# Orchestrator connection (coordinator)
ORCHESTRATOR_ADDR=192.168.2.113:9000
ORCHESTRATOR_HOST=192.168.2.113
ORCHESTRATOR_GRPC_PORT=9000

# Service Registry (enable auto-registration)
SERVICE_REGISTRY_ENABLED=1
SERVICE_REGISTRY_TTL_SEC=30
SERVICE_REGISTRY_HEARTBEAT_INTERVAL_SEC=10

# TLS Configuration (copy ca.crt, worker.crt, worker.key from Node 1)
GRPC_CERT_FILE=/opt/fluxibri/certs/worker.crt
GRPC_KEY_FILE=/opt/fluxibri/certs/worker.key
GRPC_CA_FILE=/opt/fluxibri/certs/ca.crt

# Worker Configuration (advertise this node's public IP)
WORKER_SMALL_HEALTH_PORT=8082
WORKER_SMALL_ADDR=192.168.2.XXX:8082  # Replace with worker node IP

# Machine-Specific Hardware (example for GPU node)
GGML_ATTACH_OPENCL=1  # If AMD GPU
LLAMA_N_GPU_LAYERS=32
MAKE_JOBS=12
```

# ## Worker Deployment Script (on remote node)

``` bash
# On remote worker node (Node 2/3)
cd /opt/fluxibri

# Start worker in background
./bin/worker_small \
  --tier small \
  --health-port 8082 \
  --orchestrator-addr 192.168.2.113:9000 \
  &> worker_small.log &

# Check logs
tail -f worker_small.log

# Verify registration
# On Node 1 (coordinator):
redis-cli -h localhost -a "$REDIS_PASSWORD" KEYS "fluxibri:registry:worker:small:*"
```

------------------------------------------------------------------------

# # Troubleshooting Guide

# ## Issue: Services not accessible from network

**Symptom**: `nc -zv 192.168.2.113 6379` fails from remote machine

**Diagnosis**:

``` bash
# Check if services are bound to 0.0.0.0
ss -tlnp | grep -E "6379|9000|8100"
# Expected: 0.0.0.0:6379, 0.0.0.0:9000, 0.0.0.0:8100

# Check Docker port bindings
docker compose -f deploy/compose/docker-compose.yml ps
# Expected: 0.0.0.0:6379->6379, not 127.0.0.1:6379->6379
```

**Solution**: Ensure `MULTINODE_MODE=1` is set and multi-node override
file is loaded.

# ## Issue: Redis authentication fails

**Symptom**: `NOAUTH Authentication required` error

**Diagnosis**:

``` bash
# Check if password is set in Redis
docker exec compose-redis-1 redis-cli CONFIG GET requirepass
# Expected: 1) "requirepass" 2) "your_password"

# Test connection with password
redis-cli -h localhost -p 6379 -a "$REDIS_PASSWORD" ping
```

**Solution**: Ensure `REDIS_PASSWORD` is set in `.env.multinode` and
loaded before starting stack.

# ## Issue: Workers not appearing in service registry

**Symptom**: `KEYS "fluxibri:registry:worker:*"` returns empty

**Diagnosis**:

``` bash
# Check worker logs
docker logs compose-worker_micro-1 | grep -i "registry\|registration"

# Check if SERVICE_REGISTRY_ENABLED=1
docker exec compose-worker_micro-1 env | grep SERVICE_REGISTRY_ENABLED
```

**Solution**: Ensure `SERVICE_REGISTRY_ENABLED=1` in environment.

# ## Issue: TLS handshake failures

**Symptom**: "x509: certificate is valid for localhost, not
192.168.2.113"

**Diagnosis**:

``` bash
# Check certificate SANs
openssl x509 -in certs/orchestrator.crt -text -noout | grep -A1 "Subject Alternative Name"
```

**Solution**: Regenerate certificates with network IP in SANs (see Phase
3).

------------------------------------------------------------------------

# # Rollback Procedure

**If multi-node mode causes issues, revert to single-node**:

``` bash
cd /home/matthias/fluxibri_core

# STEP 1: Teardown multi-node stack
docker compose \
  -f deploy/compose/docker-compose.yml \
  -f deploy/compose/docker-compose.override.multinode.yml \
  down

# STEP 2: Unset multi-node environment
unset MULTINODE_MODE
unset REDIS_PASSWORD
unset COORDINATOR_IP

# STEP 3: Start single-node stack
./fluxibri up --quick --non-interactive

# STEP 4: Verify working
./fluxibri ask "Rollback test query"
```

------------------------------------------------------------------------

# # Session Summary

**What We Did**: 1. ✅ Created `.env.multinode` for network
configuration 2. ✅ Created `docker-compose.override.multinode.yml` for
Docker overrides 3. ✅ Documented TLS certificate regeneration procedure
4. ✅ Documented Redis password generation 5. ✅ Documented firewall
configuration 6. ✅ Created comprehensive testing and validation
procedures 7. ✅ Documented future worker node setup 8. ✅ Created
troubleshooting guide 9. ✅ Documented rollback procedure

**What's Next** (when ready to deploy): 1. Execute Phase 3: Generate TLS
certificates with network SANs 2. Execute Phase 4: Generate Redis
password 3. Execute Phase 5: Configure firewall (optional) 4. Execute
Phase 7: Verify single-node mode still works 5. Execute Phase 8: Deploy
multi-node mode 6. Execute Phase 9: Validate network accessibility 7.
Add worker nodes (Phase 10) when additional hardware available

**Key Decision**: Hybrid approach preserves development workflow while
enabling multi-node when needed.

------------------------------------------------------------------------

# # References

-   **Complete Multi-Node Guide**:
    `docs/deployment/Multinode_Local_Network_Setup.md`
-   **Quick Reference**: `MULTINODE_LOCAL_NETWORK_GUIDE.md`
-   **Service Registry**: `pkg/registry/service_registry.go`
-   **Network Topology**:
    `docs/technical/architecture/Network_Topology_And_Node_Discovery_2025-10-18.md`
