# Multi-Node Local Network Configuration Summary

# # TL;DR

**You already have multi-node capability!** The service registry
architecture (`pkg/registry/service_registry.go`) is production-ready.
You just need to:

1.  **Expose Redis and Orchestrator** to your local network (bind to
    0.0.0.0 instead of 127.0.0.1)
2.  **Configure worker nodes** with coordinator IP addresses
3.  **Distribute TLS certificates** across nodes
4.  **Start workers** - they auto-register via Redis

**Complete Guide**: See
`docs/deployment/Multinode_Local_Network_Setup.md`

------------------------------------------------------------------------

# # Key Configuration Changes

# ## Current Single-Node Setup

``` bash
# .env.local (current)
REDIS_HOST=localhost
REDIS_PORT=6379
ORCHESTRATOR_ADDR=localhost:9000
```

**All services run on one machine, use localhost.**

# ## Multi-Node Setup (Example: 3 Machines)

# ### Node 1: Coordinator (192.168.1.100)

``` bash
# .env.local
REDIS_HOST=0.0.0.0  # ← CHANGED: Accept remote connections
REDIS_PORT=6379
REDIS_PASSWORD=secure_password_here  # ← REQUIRED for network exposure
ORCHESTRATOR_ADVERTISE_ADDR=192.168.1.100:9000  # ← CHANGED: Public IP
SERVICE_REGISTRY_ENABLED=1
```

# ### Node 2: GPU Worker (192.168.1.101)

``` bash
# .env.local
REDIS_HOST=192.168.1.100  # ← CHANGED: Connect to coordinator
REDIS_PORT=6379
REDIS_PASSWORD=secure_password_here  # ← Must match Node 1
ORCHESTRATOR_ADDR=192.168.1.100:9000  # ← CHANGED: Coordinator IP
WORKER_SMALL_ADDR=192.168.1.101:8082  # ← CHANGED: Advertise public IP
SERVICE_REGISTRY_ENABLED=1
GGML_ATTACH_OPENCL=1  # GPU acceleration
```

# ### Node 3: CPU Worker (192.168.1.102)

``` bash
# .env.local
REDIS_HOST=192.168.1.100  # ← CHANGED: Connect to coordinator
REDIS_PORT=6379
REDIS_PASSWORD=secure_password_here  # ← Must match Node 1
ORCHESTRATOR_ADDR=192.168.1.100:9000  # ← CHANGED: Coordinator IP
WORKER_PICO_ADDR=192.168.1.102:8080  # ← CHANGED: Advertise public IP
SERVICE_REGISTRY_ENABLED=1
LLAMA_N_GPU_LAYERS=0  # CPU-only
```

------------------------------------------------------------------------

# # Critical Differences: Single vs Multi-Node

  ----------------------------------------------------------------------
  Aspect           Single-Node                Multi-Node
  ---------------- -------------------------- --------------------------
  **Redis          `localhost:6379`           `192.168.1.100:6379`
  Address**                                   

  **Redis          `127.0.0.1` (local only)   `0.0.0.0` (all interfaces)
  Binding**                                   

  **Redis          Optional                   **MANDATORY**
  Password**                                  

  **Orchestrator   `localhost:9000`           `192.168.1.100:9000`
  Address**                                   

  **Worker         `:8081` (Docker internal)  `192.168.1.10X:808X`
  Advertise                                   (public IP)
  Address**                                   

  **TLS            localhost SANs only        **All node IPs in SANs**
  Certificates**                              

  **Service        Enabled (works locally)    Enabled (works
  Registry**                                  cross-network)

  **Firewall**     Not needed                 **Ports 6379, 9000, 8100
                                              must be open**
  ----------------------------------------------------------------------

------------------------------------------------------------------------

# # Architecture Pattern

# ## How Workers Discover Orchestrator

        1. Worker starts → reads ORCHESTRATOR_ADDR from .env.local
        2. Worker connects to REDIS_URL (coordinator's Redis)
        3. Worker calls registry.RegisterWorker(ctx, "worker", tier, PUBLIC_IP:port)
        4. Redis stores: "fluxibri:registry:worker:{tier}:{nodeID}" → {address, metadata}
        5. Worker starts heartbeat loop (refreshes TTL every 10s)

    Meanwhile:
        6. Orchestrator calls registry.DiscoverWorkers(ctx, "worker", tier)
        7. Redis returns all registered workers for that tier
        8. Orchestrator dispatches jobs to workers via gRPC

**Key Insight**: Workers don't need to know other workers' addresses.
Only the coordinator (Redis + Orchestrator) needs network visibility.

------------------------------------------------------------------------

# # Docker Compose Changes

# ## Before (Single-Node)

``` yaml
services:
  redis:
    ports:
      - "127.0.0.1:6379:6379"  # Only accessible from localhost
    command: redis-server  # No password

  orchestrator:
    ports:
      - "127.0.0.1:9000:9000"  # Only accessible from localhost
    environment:
      REDIS_URL: "redis://redis:6379/0"  # No password
```

# ## After (Multi-Node Coordinator)

``` yaml
services:
  redis:
    ports:
      - "0.0.0.0:6379:6379"  # ← CHANGED: Network-accessible
    command: >
      redis-server
      --requirepass ${REDIS_PASSWORD}  # ← ADDED: Authentication
      --bind 0.0.0.0  # ← ADDED: Accept remote connections

  orchestrator:
    ports:
      - "0.0.0.0:9000:9000"  # ← CHANGED: Network-accessible
    environment:
      REDIS_URL: "redis://:${REDIS_PASSWORD}@redis:6379/0"  # ← ADDED: Password
      ORCHESTRATOR_ADVERTISE_ADDR: "192.168.1.100:9000"  # ← ADDED: Public IP
```

------------------------------------------------------------------------

# # TLS Certificate Requirements

# ## Single-Node (Current)

``` bash
# SANs only need localhost
./scripts/setup_tls.sh --cert-name worker \
  --san "DNS:localhost,IP:127.0.0.1"
```

# ## Multi-Node (Required)

``` bash
# SANs must include ALL node IPs
./scripts/setup_tls.sh --cert-name coordinator \
  --san "DNS:orchestrator,DNS:localhost,IP:192.168.1.100"

./scripts/setup_tls.sh --cert-name worker_gpu \
  --san "DNS:worker-small,IP:192.168.1.101"

./scripts/setup_tls.sh --cert-name worker_cpu \
  --san "DNS:worker-pico,IP:192.168.1.102"

# All workers need a copy of certs/ca.crt
```

**Why**: TLS ServerName validation checks that the certificate matches
the hostname/IP you're connecting to.

------------------------------------------------------------------------

# # Security Checklist

-   [ ] **Redis Password**: Set strong password (32+ chars,
    `openssl rand -base64 32`)
-   [ ] **Firewall Rules**: Only allow trusted IPs to access
    Redis/Orchestrator
-   [ ] **TLS Certificates**: Ensure all node IPs are in SANs
-   [ ] **Certificate Distribution**: Securely copy CA cert to all nodes
    (use SCP, not plain HTTP)
-   [ ] **Network Isolation**: Consider VLAN or VPN for production
    deployments
-   [ ] **Monitoring**: Track failed authentication attempts via
    Prometheus metrics

------------------------------------------------------------------------

# # Testing Multi-Node Setup

# ## 1. Verify Network Connectivity

``` bash
# From Node 2/3, test coordinator reachability
nc -zv 192.168.1.100 6379  # Redis
nc -zv 192.168.1.100 9000  # Orchestrator

# Expected: "Connection to 192.168.1.100 6379 port [tcp/redis] succeeded!"
```

# ## 2. Check Service Registry

``` bash
# On Node 1 (coordinator)
redis-cli -h localhost -p 6379 -a your_password KEYS "fluxibri:registry:*"

# Expected output (with all workers registered):
# "fluxibri:registry:worker:micro:worker-micro-1729..."
# "fluxibri:registry:worker:small:worker-small-1729..."
# "fluxibri:registry:worker:pico:worker-pico-1729..."
```

# ## 3. Check Worker Health

``` bash
# From Node 1, check remote workers
curl http://192.168.1.101:8082/health  # Node 2 (GPU worker)
curl http://192.168.1.102:8080/health  # Node 3 (CPU worker)

# Expected: {"status":"healthy","tier":"small","uptime":"120s"}
```

# ## 4. Run Distributed Query

``` bash
# On Node 1
./fluxibri ask "Explain quantum entanglement"

# Check orchestrator logs to see which worker handled it
docker logs compose-orchestrator-1 | grep "Dispatched job"
# Expected: "Dispatched job job-123 to worker 192.168.1.101:8082 (tier=small)"
```

# ## 5. Monitor Prometheus Metrics

``` bash
# Check multi-node metrics
curl http://localhost:9090/metrics | grep fluxibri_node_registrations_total
# Expected: counter increments for each worker registration

curl http://localhost:9090/metrics | grep fluxibri_discovered_nodes
# Expected: gauge showing total workers per tier
```

------------------------------------------------------------------------

# # Troubleshooting Quick Reference

  --------------------------------------------------------------------------------------------
  Symptom          Likely Cause         Solution
  ---------------- -------------------- ------------------------------------------------------
  Worker:          Firewall blocking    `sudo ufw allow from 192.168.1.101 to any port 6379`
  "connection      6379                 
  refused" to                           
  Redis                                 

  Worker: "NOAUTH  Redis password       Check `REDIS_PASSWORD` matches on all nodes
  Authentication   mismatch             
  required"                             

  Worker: "x509:   TLS SAN missing IP   Regenerate cert with `--san IP:192.168.1.100`
  certificate is                        
  valid for                             
  localhost, not                        
  192.168.1.100"                        

  Worker appears   Worker advertising   Check `WORKER_*_ADDR` uses **public IP**, not
  in registry but  wrong address        localhost
  gRPC fails                            

  Orchestrator:    Service registry     Set `SERVICE_REGISTRY_ENABLED=1`, check Redis keys
  "no workers      disabled or workers  
  available"       not registered       
  --------------------------------------------------------------------------------------------

------------------------------------------------------------------------

# # Migration Strategy

# ## Development Phase (Current)

``` bash
# Single machine, all services
./fluxibri up --quick --non-interactive
```

# ## Testing Phase (Multi-Node Local Network)

``` bash
# Node 1: Coordinator
./fluxibri up --quick --non-interactive

# Node 2/3: Workers only
./bin/worker_small --tier small --health-port 8082
```

# ## Production Phase (Kubernetes)

``` bash
# See docs/architecture/Multinode_Implementation_Plan.md
kubectl apply -f deploy/k8s/redis-cluster.yaml
kubectl apply -f deploy/k8s/orchestrator-statefulset.yaml
kubectl apply -f deploy/k8s/worker-daemonset.yaml
```

------------------------------------------------------------------------

# # Performance Expectations

# ## Single-Node Baseline (Your ThinkPad T14s)

-   **Workers**: 1x micro (local)
-   **Throughput**: \~0.4 tokens/sec (CPU-only, ARM64)
-   **TTFT**: 69s (cold start)
-   **Max Concurrent Queries**: 1 (single worker)

# ## Multi-Node (3 Machines)

-   **Workers**: 1x pico (Node 3) + 1x micro (Node 1) + 1x small (Node
    2)  
-   **Throughput**: \~2-10 tokens/sec (depending on Node 2's GPU)
-   **TTFT**: 5-15s (GPU worker warm start)
-   **Max Concurrent Queries**: 3 (parallel workers)

# ## Expected Improvement

-   **3-10× throughput** (GPU acceleration + parallelism)
-   **5-10× lower latency** (GPU vs CPU)
-   **3× concurrent capacity** (3 workers vs 1)

------------------------------------------------------------------------

# # Next Steps

1.  **Read Full Guide**:
    `docs/deployment/Multinode_Local_Network_Setup.md`
2.  **Inventory Hardware**: List available machines, IP addresses, GPU
    capabilities
3.  **Plan Network Layout**: Decide which node is coordinator, which are
    workers
4.  **Generate Certificates**: Create TLS certs with correct SANs for
    all nodes
5.  **Configure Firewall**: Open ports 6379, 9000 on coordinator
6.  **Deploy Coordinator**: Start Redis + Orchestrator + API Server on
    Node 1
7.  **Deploy Workers**: Copy binaries, start worker services on Node 2/3
8.  **Validate Setup**: Run service registry checks, test distributed
    query
9.  **Monitor Performance**: Compare single-node vs multi-node
    throughput

------------------------------------------------------------------------

# # References

-   **Complete Setup Guide**:
    `docs/deployment/Multinode_Local_Network_Setup.md` (2300+ lines)
-   **Service Registry Implementation**:
    `pkg/registry/service_registry.go`
-   **Network Topology Documentation**:
    `docs/technical/architecture/Network_Topology_And_Node_Discovery_2025-10-18.md`
-   **Multi-Node Roadmap**:
    `docs/architecture/Multinode_Implementation_Plan.md`
-   **Configuration Patterns**: `AGENTS.md` (Environment Configuration
    section)
-   **TLS Setup**: `scripts/setup_tls.sh`

------------------------------------------------------------------------

# # Key Takeaway

**You don't need to rewrite anything.** The multi-node architecture is
already implemented via Redis-based service discovery. Just:

1.  Change `localhost` → `192.168.1.100` (coordinator IP)
2.  Change `127.0.0.1` → `0.0.0.0` (bind to all interfaces)
3.  Add `REDIS_PASSWORD` (secure Redis)
4.  Regenerate TLS certs (with network IPs in SANs)
5.  Copy worker binaries to other machines
6.  Start workers → they auto-register

**Total effort**: \~1-2 hours for a 3-machine setup.
