---
title: "TLS Configuration Architecture & Flow Analysis"
updated: 2026-01-09
---

# TLS Configuration Architecture & Flow Analysis

# # Problem Statement

Worker_big returns empty output. Investigation revealed complex TLS
misconfiguration causing service communication failures before we could
even test the stop sequence fix.

# # System Architecture Overview

    ┌─────────────────────────────────────────────────────────────────────────┐
    │                         HOST MACHINE                                     │
    │                                                                          │
    │  ┌──────────────────┐                                                   │
    │  │  CLI Client      │  Loads: .env, .env.local, config.toml            │
    │  │  ./fluxibri ask  │  TLS Config: viper.GetString("GRPC_INSECURE")    │
    │  └────────┬─────────┘                                                   │
    │           │ gRPC (localhost:9000)                                       │
    │           │ Credentials: grpcutil.ClientTransportCredentials()         │
    │           ▼                                                             │
    └───────────┼─────────────────────────────────────────────────────────────┘
                │
                │ Docker Network Bridge (compose_fluxibri_net)
                │
    ┌───────────┼─────────────────────────────────────────────────────────────┐
    │           │              DOCKER CONTAINERS                               │
    │           ▼                                                             │
    │  ┌────────────────────┐                                                │
    │  │   Orchestrator     │  Port: 9000 (exposed to host)                  │
    │  │  (compose-orch-1)  │  Env: .env.runtime                             │
    │  │                    │  TLS Logic: orchestrator/main.go:197-212       │
    │  └──┬──────────────┬──┘                                                │
    │     │              │                                                    │
    │     │ gRPC         │ gRPC Node Registry (registration)                 │
    │     │              │                                                    │
    │     ▼              ▼                                                    │
    │  ┌──────────┐  ┌──────────────────┐                                   │
    │  │Retriever │  │  Worker_Big      │  Port: ephemeral                   │
    │  │:9001     │  │ (compose-worker  │  Env: .env.runtime                 │
    │  │          │  │  _big-1)         │  TLS: grpcutil.ClientTransport...  │
    │  └──────────┘  └──────┬───────────┘                                   │
    │                       │                                                 │
    │                       │ gRPC Job Execution                              │
    │                       │ (via Redis queue)                               │
    │                       │                                                 │
    │  ┌────────────────────┴───────────────────┐                           │
    │  │         Redis (compose-redis-1)         │  Port: 6379              │
    │  │  - Job queues: jobs.big, jobs.small     │                          │
    │  │  - Node registry: fluxibri:nodes:*      │                          │
    │  └─────────────────────────────────────────┘                           │
    │                                                                          │
    └─────────────────────────────────────────────────────────────────────────┘

# # Configuration Flow Analysis

# ## 1. Environment Variable Loading Priority

    ┌─────────────────────────────────────────────────────────────┐
    │  Configuration Loading Order (Viper)                        │
    │                                                              │
    │  1. Runtime ENV vars        (highest priority)              │
    │     ├─ Set by: shell export, docker-compose environment     │
    │     └─ Example: GRPC_INSECURE=1                             │
    │                                                              │
    │  2. .env.local              (user overrides)                │
    │     ├─ Location: /home/matthias/fluxibri_core/.env.local   │
    │     └─ Used by: CLI client (host)                           │
    │                                                              │
    │  3. config.toml             (optional)                       │
    │                                                              │
    │  4. .env.runtime            (container defaults)            │
    │     ├─ Location: deploy/compose/.env.runtime               │
    │     └─ Used by: docker-compose services                     │
    │                                                              │
    │  5. .env                    (project defaults)              │
    │                                                              │
    │  6. viper.SetDefault()      (code defaults)                 │
    │     └─ Example: config.go:1307                              │
    │                                                              │
    └─────────────────────────────────────────────────────────────┘

# ## 2. TLS Decision Logic

# ### Orchestrator (pkg/orchestrator/main.go:197-212)

``` go
// Decision tree for orchestrator TLS configuration:

1. Check GRPC_CERT_FILE, GRPC_KEY_FILE, GRPC_CA_FILE
   ├─ ALL present? → Enable mTLS
   │  └─ log: "TLS enabled (mTLS required)"
   │
   └─ ANY missing? → Check GRPC_INSECURE / WORKER_INSECURE
      ├─ GRPC_INSECURE=1? → Disable TLS
      │  └─ log: "TLS disabled — running insecure gRPC"
      │
      └─ Otherwise → Enable TLS with self-signed
         └─ log: "TLS enabled (self-signed)"
```

**CRITICAL ISSUE**: Cert file paths take precedence over
`GRPC_INSECURE`!

# ### Worker (pkg/grpcutil/credentials.go:26-63)

``` go
// Decision tree for worker/client TLS configuration:

func ClientTransportCredentials(addr string) (credentials.TransportCredentials, error) {
        1. Check WORKER_INSECURE or GRPC_INSECURE env vars
       └─ If "1", "true", "yes", "on" → return insecure.NewCredentials()

        2. Load cert paths from env:
       ├─ CA:   GRPC_CA_FILE or CA_CERT
       ├─ Cert: TLS_CERT or GRPC_CERT_FILE
       └─ Key:  TLS_KEY or GRPC_KEY_FILE

        3. If ALL cert paths are empty AND skipVerify=false
       └─ return insecure.NewCredentials()  // Default to insecure

        4. If ANY cert path is set
       └─ Build TLS config with certs
          └─ return credentials.NewTLS(tlsConf)
}
```

**CRITICAL ISSUE**: Cert paths override `GRPC_INSECURE` check!

# ## 3. Current Configuration State (October 15, 2025)

# ### .env.runtime (Containers)

``` bash
# Status: MIXED (some TLS paths commented, some active)
GRPC_INSECURE=1                      # ✅ Set
# GRPC_CERT_FILE=/app/certs/...      # ✅ Commented
# GRPC_KEY_FILE=/app/certs/...       # ✅ Commented
# GRPC_CA_FILE=/app/certs/...        # ✅ Commented

# PROBLEM: Worker cert paths may still be active!
TLS_CERT=/app/certs/worker.crt       # ❌ ACTIVE - overrides GRPC_INSECURE!
TLS_KEY=/app/certs/worker.key        # ❌ ACTIVE - overrides GRPC_INSECURE!
CA_CERT=/app/certs/ca.crt            # ❌ ACTIVE - overrides GRPC_INSECURE!
```

# ### .env.local (CLI Client)

``` bash
# Status: PARTIALLY UPDATED
GRPC_INSECURE=1                      # ✅ Set (after manual sed edit)

# PROBLEM: These paths may still be active!
GRPC_CERT_FILE=certs/orchestrator.crt
GRPC_KEY_FILE=certs/orchestrator.key
TLS_CERT=certs/worker.crt
TLS_KEY=certs/worker.key
```

# # Communication Flow Diagram

# ## Expected Flow (Insecure Mode)

    ┌──────────┐    Insecure gRPC     ┌──────────────┐
    │   CLI    ├──────────────────────►  Orchestrator│
    │  Client  │    TCP (no TLS)      │   (port 9000)│
    └──────────┘                       └──────┬───────┘
                                              │
                                              │ Insecure gRPC
                                              │
                                              ▼
                                       ┌──────────────┐
                                       │  Worker_Big  │
                                       │(RegisterNode)│
                                       └──────────────┘
                                              │
                                              │ Job via Redis
                                              │
                                              ▼
                                       ┌──────────────┐
                                       │ Generate     │
                                       │ Response     │
                                       └──────────────┘

# ## Actual Flow (Observed Failures)

    ┌──────────┐                       ┌──────────────┐
    │   CLI    │───┐                   │ Orchestrator │
    │  Client  │   │                   │              │
    └──────────┘   │                   └──────────────┘
                   │
                   ├─ Attempt 1: TLS handshake (20s timeout)
                   │  └─ Error: "authentication handshake failed:
                   │             context deadline exceeded"
                   │
                   ├─ Attempt 2: Switch to insecure (after GRPC_INSECURE=1)
                   │  └─ Error: "first record does not look like a TLS handshake"
                   │             (Server expects TLS, client sends plain)
                   │
                   └─ Attempt 3: After removing cert paths
                      └─ Error: "connection refused" or "use of closed connection"
                                 (Service crashed/restarting)
    ┌──────────────┐                   ┌──────────────┐
    │ Worker_Big   │───┐               │ Orchestrator │
    │              │   │               │ (RegisterNode│
    └──────────────┘   │               │  endpoint)   │
                       │               └──────────────┘
                       │
                       ├─ Attempt 1-5: TLS handshake failures
                       │  └─ Error: "tls: first record does not look like
                       │             a TLS handshake"
                       │             (Worker uses TLS, orchestrator insecure)
                       │
                       └─ Result: Never registers
                          └─ Orchestrator: "no active workers for tier big"

# # Root Cause Analysis

# ## Problem 1: Configuration Precedence Mismatch

    Decision Flow Bug:

    grpcutil.ClientTransportCredentials():
    ┌────────────────────────────────────────┐
    │ 1. Check GRPC_INSECURE=1?              │ ← Should exit here
    │    └─ YES → return insecure            │
    │                                         │
    │ 2. Load cert paths from env            │ ← But this runs instead!
    │    ├─ TLS_CERT found? YES              │
    │    ├─ TLS_KEY found? YES               │
    │    └─ CA_CERT found? YES               │
    │                                         │
    │ 3. Build TLS config                    │ ← Overrides GRPC_INSECURE!
    │    └─ return TLS credentials           │
    └────────────────────────────────────────┘

    FIX: Check GRPC_INSECURE BEFORE loading cert paths

**CODE BUG**: `pkg/grpcutil/credentials.go:26-30` checks `GRPC_INSECURE`
at the START, but then lines 32-38 load cert paths that override the
insecure decision!

# ## Problem 2: Multiple Configuration Sources

    Service Startup:
    ├─ Orchestrator reads .env.runtime
    │  ├─ GRPC_INSECURE=1 → logs "insecure gRPC"
    │  └─ Starts listening without TLS
    │
    └─ Worker reads .env.runtime
       ├─ GRPC_INSECURE=1 (ignored!)
       ├─ TLS_CERT=/app/certs/worker.crt (used!)
       ├─ TLS_KEY=/app/certs/worker.key (used!)
       └─ Attempts TLS handshake → FAILS

    Mismatch: Orchestrator=insecure, Worker=TLS

# ## Problem 3: Container Recreation Doesn't Pick Up Env Changes

    Docker Compose Behavior:

    docker-compose restart worker_big
    └─ Restarts existing container
       └─ Uses ORIGINAL environment from creation time
          └─ TLS_CERT=/app/certs/... (from first `up`)

    docker-compose up -d --force-recreate worker_big
    └─ Destroys and recreates container
       └─ Re-reads env_file and environment sections
          └─ Should pick up new GRPC_INSECURE=1

    BUT: If .env.runtime was edited AFTER compose up,
         need to explicitly reference it again!

# # Solution Architecture

# ## Short-term Fix (For Testing)

1.  **Clean environment files**:

``` bash
# .env.runtime - COMPLETE insecure config
GRPC_INSECURE=1
# GRPC_CERT_FILE=...  # All TLS paths commented
# GRPC_KEY_FILE=...
# GRPC_CA_FILE=...
# TLS_CERT=...
# TLS_KEY=...
# CA_CERT=...
# RETRIEVER_CERT=...
# RETRIEVER_KEY=...
# RETRIEVER_CA=...
# EMBED_TLS_CERT=...
# EMBED_TLS_KEY=...
# EMBED_CA_FILE=...
```

2.  **Complete stack restart**:

``` bash
# Force complete recreation with clean env
docker compose -f deploy/compose/docker-compose.yml -p compose down -v
docker compose -f deploy/compose/docker-compose.yml -p compose up -d
```

3.  **Verify configuration**:

``` bash
# Check orchestrator logs
docker logs compose-orchestrator-1 | grep "TLS disabled"

# Check worker logs
docker logs compose-worker_big-1 | grep -E "registered successfully|TLS"
```

# ## Long-term Fix (Proper Architecture)

# ### 1. Fix Configuration Precedence Bug

``` go
// pkg/grpcutil/credentials.go

func ClientTransportCredentials(addr string) (credentials.TransportCredentials, error) {
    // FIRST: Check explicit insecure flag
    if isEnabled(viper.GetString("WORKER_INSECURE")) ||
       isEnabled(viper.GetString("GRPC_INSECURE")) {
        return insecure.NewCredentials(), nil
    }

    // SECOND: Load cert paths
    caPath := firstNonEmpty(viper.GetString("GRPC_CA_FILE"), viper.GetString("CA_CERT"))
    certPath := firstNonEmpty(viper.GetString("TLS_CERT"), viper.GetString("GRPC_CERT_FILE"))
    keyPath := firstNonEmpty(viper.GetString("TLS_KEY"), viper.GetString("GRPC_KEY_FILE"))

    // THIRD: If no certs configured, default to insecure
    if caPath == "" && certPath == "" && keyPath == "" {
        return insecure.NewCredentials(), nil
    }

    // FOURTH: Build TLS config only if certs present
    // ... rest of TLS setup
}
```

**This already exists in the code!** The bug is that we have cert paths
set in env files.

# ### 2. Environment File Strategy

    Development (.env.local):
    ├─ GRPC_INSECURE=1
    └─ All TLS paths commented or removed

    Production (.env.prod):
    ├─ GRPC_INSECURE=0 (or unset)
    ├─ GRPC_CERT_FILE=/app/certs/orchestrator.crt
    ├─ GRPC_KEY_FILE=/app/certs/orchestrator.key
    ├─ GRPC_CA_FILE=/app/certs/ca.crt
    └─ TLS_CERT/TLS_KEY/CA_CERT for workers

    Testing (.env.test):
    └─ Same as development (insecure for speed)

# ### 3. Documentation Updates

-   Add `docs/operations/TLS_Configuration.md`
-   Update `README.md` with "Development vs Production" section
-   Create `.env.dev.example` with all TLS commented
-   Add validation to quickstart: warn if GRPC_INSECURE=1 AND cert paths
    set

# # Debug Checklist

When debugging TLS issues, check:

-   [ ] Orchestrator logs: "TLS enabled" or "TLS disabled"?
-   [ ] Worker logs: TLS handshake errors?
-   [ ] Env files: `GRPC_INSECURE` value?
-   [ ] Env files: Any TLS cert paths set?
-   [ ] Container env: `docker exec <container> env | grep GRPC`
-   [ ] Actual TLS handshake: `openssl s_client -connect localhost:9000`
-   [ ] Service communication: `docker logs` for connection errors
-   [ ] Configuration loading: Add debug logging to `config.LoadAll()`

# # Next Steps

1.  **Immediate**: Comment out ALL TLS cert paths in `.env.runtime`
2.  **Immediate**: Complete stack down/up cycle
3.  **Immediate**: Test worker registration
4.  **Short-term**: Test stop sequence fix with debug logging
5.  **Long-term**: Create proper env file templates
6.  **Long-term**: Add configuration validation to quickstart

# # References

-   Configuration code: `pkg/config/config.go`
-   TLS credentials: `pkg/grpcutil/credentials.go`
-   Orchestrator startup: `cmd/orchestrator/main.go:197-212`
-   Worker registration: `pkg/simpleworker/simpleworker.go:1329`
