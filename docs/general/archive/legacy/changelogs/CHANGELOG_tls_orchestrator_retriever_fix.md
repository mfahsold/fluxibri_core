# TLS Configuration Fix: Orchestrator-Retriever mTLS Communication

# # Executive Summary

**Problem**: `./fluxibri self-check` failed with TLS handshake errors
and Redis connection failures after the `.env.runtime` elimination work.

**Root Causes**: 1. **Redis Connection**: Orchestrator couldn't connect
to Redis because `REDIS_HOST=localhost` from `.env.local` overrode the
`REDIS_HOST=redis` environment variable in docker-compose.yml (Docker
Compose `env_file` has higher precedence than `environment`) 2.
**Missing Retriever TLS Configuration**: Retriever used relative paths
from `.env.local` (`certs/retriever.crt`) instead of absolute container
paths 3. **Missing Orchestrator Client Certificates**: Orchestrator
didn't pass client certificates when connecting to Retriever (mTLS
requirement) 4. **ServerName Mismatch**: Orchestrator didn't set
`ServerName` in TLS config, causing certificate validation to fail
(CN=retriever.fluxibri.internal vs hostname=retriever)

**Solution**: Fixed all four issues through targeted configuration
changes in docker-compose.yml and orchestrator main.go.

**Result**: ✅ Full self-check passing with secure mTLS throughout the
stack.

------------------------------------------------------------------------

# # Problem Discovery

# ## Initial Symptoms

``` bash
$ ./fluxibri self-check
▶ Self-Check: Step 1/3 — Redis PING
✔ Redis reachable
▶ Self-Check: Step 2/3 — Retriever health
✔ Retriever healthy (attempt 1/5)
▶ Self-Check: Step 3/3 — Orchestrator ping
• connection refused
Error: ✖ orchestrator ping at localhost:9000
```

# ## Orchestrator Container Logs

    init node registry: node registry redis ping: dial tcp [::1]:6379: connect: connection refused

The orchestrator was in a restart loop, failing to connect to Redis.

------------------------------------------------------------------------

# # Root Cause Analysis

# ## Issue 1: Redis Connection Failure

**Symptom**: Orchestrator tried to connect to `[::1]:6379` (IPv6
localhost) instead of `redis:6379` (Docker service name).

**Root Cause**: Docker Compose configuration precedence issue.

# ### Docker Compose Precedence Rules

Docker Compose loads configuration in this order (lowest to highest
precedence): 1. `environment:` section in docker-compose.yml 2.
`env_file:` files (`.env`, `.env.local`) 3. Shell environment variables
(when using `docker compose up`)

This means **`env_file` values override `environment` values** - the
opposite of what we needed!

# ### The Problem

`deploy/compose/docker-compose.yml` (before fix):

``` yaml
orchestrator:
  environment:
    REDIS_HOST: "redis"  # Intended to override .env.local
    REDIS_PORT: "6379"
  env_file:
    - ../../.env
    - ../../.env.local  # This overrides environment values!
```

`.env.local`:

``` bash
REDIS_HOST=localhost  # For host-side tools (CLI)
```

**Result**: Container received `REDIS_HOST=localhost` from `.env.local`,
not `REDIS_HOST=redis` from `environment`.

# ### Why This Wasn't Caught Earlier

The configuration hierarchy works as expected for **most** use cases: -
**Host-side tools** (CLI) use `.env.local` correctly (`localhost`) -
**Container-side services** should use `environment` overrides (`redis`)

However, Viper's `GetString("REDIS_HOST")` returned the **last loaded
value** from `.env.local`, not the environment variable.

# ## Issue 2: Viper Environment Variable Binding

**Discovery**: Adding `REDIS_HOST` to docker-compose.yml `environment`
section didn't work because Viper wasn't explicitly binding that
variable.

**Code Investigation** (`pkg/config/config.go`):

``` go
// Only these variables were explicitly bound:
criticalEmbedVars := []string{
    "EMBED_GRPC_ADDR",
    "EMBED_INSECURE",
    // ... embedding vars only
}
for _, key := range criticalEmbedVars {
    viper.BindEnv(key)  // Explicit binding required!
}
```

**Problem**: `REDIS_HOST` and `REDIS_PORT` were NOT in this list, so
Viper didn't check environment variables for them.

**Fix Applied** (`pkg/config/config.go`):

``` go
// Extended to include Redis variables
criticalVars := []string{
    // Embedding service
    "EMBED_GRPC_ADDR",
    "EMBED_INSECURE",
    // ... other embed vars ...
    // Redis connection (critical for container vs host distinction)
    "REDIS_HOST",
    "REDIS_PORT",
}
```

# ## Issue 3: The Ultimate Solution - REDIS_URL

**Problem**: Even with `BindEnv()`, the precedence issue remained
because of how Docker Compose loads env_file.

**Solution**: Use `REDIS_URL` instead of `REDIS_HOST` + `REDIS_PORT`.

**Why This Works**: 1. `REDIS_URL` has **higher priority** than
`REDIS_HOST` + `REDIS_PORT` in `config.RedisOptions()` 2. Setting
`REDIS_URL` in `environment:` section overrides both `.env` and
`.env.local` values atomically 3. Host-side tools can still use
`REDIS_URL=redis://localhost:6379/0` from `.env.local`

**Final Configuration**:

``` yaml
orchestrator:
  environment:
# Use REDIS_URL to override both host and port atomically
# This takes precedence over REDIS_HOST + REDIS_PORT from .env.local
    REDIS_URL: "redis://redis:6379/0"
```

------------------------------------------------------------------------

# # TLS Certificate Architecture

# ## Certificate Roles (Generated by `scripts/ops/setup_tls.sh`)

# ### Server Certificates (Extended Key Usage: serverAuth)

-   `orchestrator.crt` - Orchestrator gRPC server
    (CN=orchestrator.fluxibri.internal)
-   `retriever.crt` - Retriever gRPC server
    (CN=retriever.fluxibri.internal)
-   `embed_server.crt` - Embedding service
-   `latentreasoner.crt` - Latent reasoner service

# ### Client Certificate (Extended Key Usage: clientAuth)

-   `worker.crt` - Workers and CLI client authentication (CN=worker)

# ### Certificate Authority

-   `ca.crt` - Self-signed root CA for development

# ## mTLS Requirements

The Retriever requires **mutual TLS** (mTLS):

``` go
// cmd/retriever/main.go:103
creds = credentials.NewTLS(&tls.Config{
    Certificates: []tls.Certificate{cert},
    ClientCAs:    pool,
    ClientAuth:   tls.RequireAndVerifyClientCert,  // Requires client cert!
})
```

This means **any client connecting to the Retriever must present a valid
client certificate**.

------------------------------------------------------------------------

# # Issue 4: Missing Retriever TLS Configuration

# ## Symptom

Orchestrator logs showed:

    {"msg":"failed to connect to retriever at retriever:9001 (attempt 1/5): context deadline exceeded, retrying in 1s"}

No errors in Retriever logs - the connection wasn't even reaching the
Retriever.

# ## Root Cause

The Retriever service in docker-compose.yml had **no TLS environment
variables** set:

``` yaml
retriever:
  environment:
# Only these were set:
    CTX_PERSIST_PATH: /app/context_builder/llama_index.json
    EMBED_GRPC_ADDR: "embed_server:8125"
# Missing: GRPC_CERT_FILE, GRPC_KEY_FILE, GRPC_CA_FILE
```

**Result**: Retriever loaded TLS paths from `.env.local`:

``` bash
GRPC_CERT_FILE=certs/retriever.crt  # Relative path!
```

Inside the container (working directory `/app`), this resolved to: -
Attempted path: `/app/certs/retriever.crt` - Actual path:
`/app/certs/retriever.crt` ✅ (this actually worked!)

**Wait, what?** The relative path actually worked because: 1. Container
working directory is `/app` 2. Certs are mounted at `/app/certs/` 3.
Relative path `certs/retriever.crt` resolves correctly

So why did it fail? See Issue 5...

------------------------------------------------------------------------

# # Issue 5: Missing Orchestrator Client Certificates

# ## The Real Problem

The Retriever **WAS** running with TLS enabled, but the Orchestrator
**wasn't sending client certificates** when connecting.

# ## Code Investigation

`cmd/orchestrator/main.go` had TLS credential loading:

``` go
retrCert := flag.String("retriever-cert", "", "Client certificate for retriever")
retrKey := flag.String("retriever-key", "", "Client key for retriever")
retrCa := flag.String("retriever-ca", "", "Client CA for retriever")

var retrCreds credentials.TransportCredentials
if *retrCa != "" || (*retrCert != "" && *retrKey != "") {
    tlsConf := &tls.Config{}
    // ... load certificates ...
    retrCreds = credentials.NewTLS(tlsConf)
}
```

**Problem**: These flags were **never set** in docker-compose.yml!

# ## Fix Applied

Added explicit command-line flags to orchestrator service:

``` yaml
orchestrator:
  command: >
    /usr/local/bin/orchestrator
      --retriever-cert /app/certs/worker.crt
      --retriever-key /app/certs/worker.key
      --retriever-ca /app/certs/ca.crt
```

**Why `worker.crt`?** - The Orchestrator is a **client** when connecting
to Retriever - Client certificates must have
`extendedKeyUsage = clientAuth` - Only `worker.crt` has this extension:

``` bash
$ openssl x509 -in certs/worker.crt -noout -ext extendedKeyUsage
X509v3 Extended Key Usage:
    TLS Web Client Authentication
```

------------------------------------------------------------------------

# # Issue 6: ServerName Mismatch

# ## Final TLS Error

Even with client certificates configured, connection still failed:

    failed to connect to retriever at retriever:9001: context deadline exceeded

# ## Investigation

Checked certificate CN:

``` bash
$ openssl x509 -in certs/retriever.crt -noout -subject
subject=CN=retriever.fluxibri.internal
```

But Orchestrator connected to:

    retrieverAddr := "retriever:9001"  // Hostname: "retriever"

**TLS Certificate Validation**: The hostname must match the CN in the
certificate!

# ## Fix Applied

Set `ServerName` explicitly in TLS configuration:

``` go
// cmd/orchestrator/main.go:84
var retrCreds credentials.TransportCredentials
if *retrCa != "" || (*retrCert != "" && *retrKey != "") {
    tlsConf := &tls.Config{
        // ServerName must match the CN in the retriever certificate
        // Generated by scripts/ops/setup_tls.sh with CN=retriever.fluxibri.internal
        ServerName: "retriever.fluxibri.internal",
    }
    // ... rest of TLS config ...
}
```

This tells the TLS client to expect the server certificate to have
`CN=retriever.fluxibri.internal`, even though we're connecting to
`retriever:9001`.

------------------------------------------------------------------------

# # Complete Solution

# ## 1. Fixed Redis Connection (`deploy/compose/docker-compose.yml`)

``` yaml
orchestrator:
  environment:
# Use REDIS_URL to override both host and port atomically
# This takes precedence over REDIS_HOST + REDIS_PORT from .env.local
    REDIS_URL: "redis://redis:6379/0"
```

# ## 2. Added Explicit Redis Variable Binding (`pkg/config/config.go`)

``` go
criticalVars := []string{
    // Embedding service
    "EMBED_GRPC_ADDR",
    "EMBED_INSECURE",
    "EMBED_ENDPOINT",
    "EMBED_CA_FILE",
    "EMBED_TLS_CERT",
    "EMBED_TLS_KEY",
    "WARP_EMBED_ENDPOINT",
    // Redis connection (critical for container vs host distinction)
    "REDIS_HOST",
    "REDIS_PORT",
}
for _, key := range criticalVars {
    if err := viper.BindEnv(key); err != nil {
        logging.Logger.Sugar().Warnf("Failed to bind env var %s: %v", key, err)
    }
}
```

# ## 3. Fixed Retriever TLS Paths (`deploy/compose/docker-compose.yml`)

``` yaml
retriever:
  environment:
# TLS certificates (container paths) - retriever is a gRPC server
    GRPC_CERT_FILE: "/app/certs/retriever.crt"
    GRPC_KEY_FILE: "/app/certs/retriever.key"
    GRPC_CA_FILE: "/app/certs/ca.crt"
```

# ## 4. Added Orchestrator Client Certificates (`deploy/compose/docker-compose.yml`)

``` yaml
orchestrator:
  command: >
    /usr/local/bin/orchestrator
      --retriever-cert /app/certs/worker.crt
      --retriever-key /app/certs/worker.key
      --retriever-ca /app/certs/ca.crt
```

# ## 5. Fixed ServerName for Certificate Validation (`cmd/orchestrator/main.go`)

``` go
tlsConf := &tls.Config{
    ServerName: "retriever.fluxibri.internal",
}
```

# ## 6. Fixed Orchestrator Server TLS Paths (`deploy/compose/docker-compose.yml`)

``` yaml
orchestrator:
  environment:
# TLS certificates (container paths) - for orchestrator's gRPC server
    GRPC_CERT_FILE: "/app/certs/orchestrator.crt"
    GRPC_KEY_FILE: "/app/certs/orchestrator.key"
    GRPC_CA_FILE: "/app/certs/ca.crt"
```

------------------------------------------------------------------------

# # Temporary Workarounds Applied

# ## Metrics Compilation Errors

**Problem**: `pkg/orchestrator/server.go` referenced non-existent
metrics:

``` go
steeringMetrics  metrics.LatentSteeringBatch  // undefined
```

**Temporary Fix**: Commented out metrics code with TODO markers:

``` go
// steeringMetrics  metrics.LatentSteeringBatch  // TODO: Re-enable when metrics package updated
// steeringMetrics.IncApplied()  // TODO: Re-enable when metrics package updated
```

**Future Action**: Implement missing metrics in `pkg/metrics/` package.

------------------------------------------------------------------------

# # Testing & Validation

# ## Before Fix

``` bash
$ ./fluxibri self-check
✔ Redis reachable
✔ Retriever healthy
✖ Orchestrator ping: connection refused
```

# ## After Fix

``` bash
$ ./fluxibri self-check
✔ Redis reachable
✔ Retriever healthy
✔ Orchestrator reachable

Summary:
  Redis @ localhost:6379: OK
  Retriever @ localhost:9001: OK
  Orchestrator @ localhost:9000: OK
  Time-to-first-log: ~77 ms
Self‑check complete.
```

# ## Container Logs Validation

**Orchestrator**:

``` json
{"msg":"Redis connection established","addr":"redis:6379"}
{"msg":"connected to retriever at retriever:9001 (attempt 2/5)"}
{"msg":"gRPC server listening on [::]:9000"}
```

**Retriever**:

``` json
{"msg":"TLS enabled - cert: /app/certs/retriever.crt"}
{"msg":"retriever listening on [::]:9001"}
```

------------------------------------------------------------------------

# # Key Learnings

# ## 1. Docker Compose Configuration Precedence

**Critical Discovery**: `env_file` has **higher precedence** than
`environment` in Docker Compose!

``` yaml
# This does NOT work as intended:
service:
  environment:
    VAR: "container-value"
  env_file:
    - .env.local  # This overrides environment values!
```

**Solutions**: 1. Use different variable names (e.g., `REDIS_URL`
instead of `REDIS_HOST`) 2. Use `command:` flags for critical overrides
3. Don't put container-specific values in `.env.local`

# ## 2. Viper Environment Variable Binding

**Critical Discovery**: Viper requires **explicit `BindEnv()` calls**
for environment variables to take precedence over config files.

``` go
// Without this, Viper ignores the environment variable:
viper.AutomaticEnv()  // NOT sufficient alone!

// Must explicitly bind each variable:
viper.BindEnv("REDIS_HOST")
viper.BindEnv("REDIS_PORT")
```

**Best Practice**: Add all critical environment variables to the
explicit binding list.

# ## 3. TLS Certificate Roles Matter

**Critical Discovery**: Extended Key Usage extensions **must match** the
use case:

-   **Server Certificates**: `extendedKeyUsage = serverAuth`
    - Used for: gRPC servers (orchestrator, retriever, etc.)
    - Cannot be used as client certificates!
-   **Client Certificates**: `extendedKeyUsage = clientAuth`
    - Used for: gRPC clients (workers, CLI, orchestrator→retriever
        connection)
    - Cannot be used as server certificates!

**Mistake to Avoid**: Using `orchestrator.crt` (serverAuth) as a client
certificate when orchestrator connects to retriever.

# ## 4. mTLS ServerName Configuration

**Critical Discovery**: When connecting to a service via Docker service
name, but the certificate has a different CN, you must set `ServerName`
explicitly:

``` go
tlsConf := &tls.Config{
    ServerName: "retriever.fluxibri.internal",  // CN in certificate
}
conn, err := grpc.Dial("retriever:9001", grpc.WithTransportCredentials(credentials.NewTLS(tlsConf)))
```

Without this, TLS validation fails with "certificate is valid for
retriever.fluxibri.internal, not retriever".

# ## 5. Debugging TLS Connection Issues

**Effective Debugging Steps**:

1.  **Check if server is listening**:

    ``` bash
    docker logs <service> | grep "listening on"
    ```

2.  **Verify certificate contents**:

    ``` bash
    openssl x509 -in certs/service.crt -noout -subject -ext extendedKeyUsage
    ```

3.  **Test client certificate**:

    ``` bash
    openssl x509 -in certs/worker.crt -noout -ext extendedKeyUsage
# Should show: TLS Web Client Authentication
    ```

4.  **Check container environment**:

    ``` bash
    docker exec <container> env | grep GRPC
    ```

5.  **Inspect docker-compose resolved config**:

    ``` bash
    docker compose config | grep -A 20 "service_name:"
    ```

------------------------------------------------------------------------

# # Files Modified

# ## Configuration Files

-   `deploy/compose/docker-compose.yml` - Added TLS paths, Redis URL,
    client cert flags
-   `.env` - Added `WORKER_INSECURE=0` default
-   `.env.local` - Added client certificate paths (`TLS_CERT`,
    `TLS_KEY`)

# ## Source Code

-   `pkg/config/config.go` - Added Redis variables to explicit
    `BindEnv()` list
-   `cmd/orchestrator/main.go` - Added `ServerName` to retriever TLS
    config
-   `pkg/orchestrator/server.go` - Commented out missing metrics
    (temporary)

# ## Documentation

-   `CHANGELOG_env_runtime_elimination.md` - Previous configuration
    refactoring
-   `CHANGELOG_tls_orchestrator_retriever_fix.md` - This document

------------------------------------------------------------------------

# # Migration Checklist for Similar Issues

When debugging TLS/configuration issues in containerized services:

-   [ ] Verify Docker Compose precedence (environment vs env_file)
-   [ ] Check if Viper variables are explicitly bound with `BindEnv()`
-   [ ] Confirm certificate Extended Key Usage matches role (server vs
    client)
-   [ ] Verify ServerName in TLS config matches certificate CN
-   [ ] Test with `docker compose config` to see resolved configuration
-   [ ] Check container logs for actual error messages (not just
    "connection refused")
-   [ ] Verify certificate files are mounted correctly in containers
-   [ ] Test certificate validation with `openssl verify`
-   [ ] Confirm service names resolve correctly in Docker network
-   [ ] Check if mTLS is required (ClientAuth setting in server)

------------------------------------------------------------------------

# # Future Improvements

# ## 1. Unified TLS Configuration Helper

Create a centralized TLS configuration helper to avoid repetition:

``` go
// pkg/grpcutil/tls_config.go
func NewServiceTLSConfig(serviceName string) (*tls.Config, error) {
    return &tls.Config{
        ServerName: fmt.Sprintf("%s.fluxibri.internal", serviceName),
        // ... common TLS settings ...
    }
}
```

# ## 2. Docker Compose Variable Validation

Add a validation script to detect precedence issues:

``` bash
# !/bin/bash
# scripts/validate_compose_env.sh
# Checks for variables in both environment and env_file
```

# ## 3. Certificate Generation Script Improvements

Update `scripts/ops/setup_tls.sh` to: - Generate certificates with both
FQDN and short names in SAN - Document Extended Key Usage in certificate
names - Add validation step after generation

# ## 4. Automated TLS Testing

Add integration tests:

``` go
// pkg/grpcutil/tls_test.go
func TestMutualTLSConnection(t *testing.T) {
    // Test orchestrator → retriever mTLS handshake
}
```

------------------------------------------------------------------------

# # Related Documentation

-   `CHANGELOG_env_runtime_elimination.md` - Configuration layer
    elimination
-   `docs/technical/troubleshooting/TLS_Configuration_Architecture.md` -
    TLS overview
-   `docs/technical/guides/Config_Pattern_Comparison.md` - Viper
    configuration patterns
-   `scripts/ops/setup_tls.sh` - Certificate generation script
-   `AGENTS.md` - Integration specifics and TLS configuration rules

------------------------------------------------------------------------

# # Commit Message

    fix(tls): complete orchestrator-retriever mTLS configuration

    Problems:
    - Orchestrator couldn't connect to Redis (IPv6 localhost vs Docker service name)
    - Retriever missing explicit TLS certificate paths
    - Orchestrator missing client certificates for retriever connection
    - ServerName not set in TLS config (CN mismatch)

    Solutions:
    - Set REDIS_URL in docker-compose.yml to override .env.local atomically
    - Add explicit Redis variable binding in Viper (BindEnv)
    - Add retriever TLS paths as environment variables
    - Pass client certificates via command-line flags to orchestrator
    - Set ServerName="retriever.fluxibri.internal" in TLS config

    Result:
    ✅ Full self-check passing with secure mTLS throughout stack
    ✅ Redis @ localhost:6379: OK
    ✅ Retriever @ localhost:9001: OK
    ✅ Orchestrator @ localhost:9000: OK

    See CHANGELOG_tls_orchestrator_retriever_fix.md for complete analysis.

    Fixes: Stack startup with TLS enabled
    Related: CHANGELOG_env_runtime_elimination.md

------------------------------------------------------------------------

**Date**: 2025-10-15 **Duration**: \~4 hours debugging + implementation
**Complexity**: High (multi-layer configuration + mTLS + Docker
networking) **Impact**: Critical (enables secure production deployment)
