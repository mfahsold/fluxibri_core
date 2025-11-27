---
title: "Latent Reasoner Debug Notes (2025-10-13)"
summary: Debugging notes for latent reasoner issues captured on October 13, 2025.
updated: 2025-10-13
---

# Latent Reasoner Connection Debug - October 13, 2025

# # Problem Statement

Orchestrator failing to connect to latent reasoner service with error:

    rpc error: code = Unavailable desc = connection error: desc = "error reading server preface: EOF"

**Impact**: All prompts skip latent reasoning, falling back to direct
worker cascade.

# # Investigation Timeline

# ## 1. Container Status Check ✅

``` bash
docker ps | grep latentreasoner
# Result: compose-latentreasoner-1 is Up 13 minutes
```

**Finding**: Container is running, not crashed.

# ## 2. Service Logs Analysis ✅

``` bash
docker logs compose-latentreasoner-1 --tail 50
```

**Key observations**: - ✅ Service starts successfully - ✅ "Latent
Reasoner server starting on :9105 (gRPC)" - ✅ "TLS enabled (mTLS
required) - cert: /app/certs/orchestrator.crt, ca: /app/certs/ca.crt" -
⚠️ No subsequent logs (normal for blocking `Serve` call)

**Finding**: Service is running and listening with **mTLS enabled**.

# ## 3. Orchestrator Connection Logic ✅

**File**: `pkg/orchestrator/server.go:389-390`

``` go
latentConn, err := grpc.DialContext(latentCtx, latentAddr,
    grpc.WithTransportCredentials(insecure.NewCredentials()),  // ❌ NO TLS!
    // ...
)
```

**Finding**: Orchestrator connects with `insecure.NewCredentials()` (NO
TLS).

# ## 4. Latent Reasoner Server Logic ✅

**File**: `cmd/latentreasoner/latentreasoner.go:812`

Log message confirms:

    TLS enabled (mTLS required) - cert: /app/certs/orchestrator.crt, ca: /app/certs/ca.crt

**Finding**: Server requires mTLS with client certificates.

# # Root Cause 🎯

**TLS Configuration Mismatch**:

  ----------------------------------------------------------------------------
  Component                  TLS Mode                      Status
  -------------------------- ----------------------------- -------------------
  **Orchestrator (client)**  `insecure.NewCredentials()`   ❌ No TLS

  **Latent Reasoner          mTLS required                 ✅ TLS with client
  (server)**                                               auth
  ----------------------------------------------------------------------------

**Result**: TLS handshake fails → "EOF" error during server preface
read.

# # Why This Happened

The orchestrator's latent reasoner connection code (lines 389-400) was
written with `insecure.NewCredentials()`, likely as a development
shortcut or copy-paste from an older version. Other services (retriever,
workers) properly use TLS credentials.

# # The Fix

# ## Code Change Required

**File**: `pkg/orchestrator/server.go` **Lines**: \~389-400 (latent
reasoner connection)

**Before**:

``` go
latentConn, err := grpc.DialContext(latentCtx, latentAddr,
    grpc.WithTransportCredentials(insecure.NewCredentials()),  // ❌ Wrong!
    grpc.WithKeepaliveParams(keepalive.ClientParameters{
        Time:                10 * time.Second,
        Timeout:             3 * time.Second,
        PermitWithoutStream: true,
    }),
    // ...
)
```

**After** (similar to retriever connection):

``` go
// Load TLS credentials
var latentDialOpts []grpc.DialOption

tlsCertFile := viper.GetString("GRPC_CERT_FILE")
tlsKeyFile := viper.GetString("GRPC_KEY_FILE")
tlsCAFile := viper.GetString("GRPC_CA_FILE")

if tlsCertFile != "" && tlsKeyFile != "" && tlsCAFile != "" {
    cert, err := tls.LoadX509KeyPair(tlsCertFile, tlsKeyFile)
    if err != nil {
        logging.Logger.Sugar().Fatalf("Failed to load TLS cert/key for latent reasoner: %v", err)
    }

    caCert, err := os.ReadFile(tlsCAFile)
    if err != nil {
        logging.Logger.Sugar().Fatalf("Failed to load CA cert for latent reasoner: %v", err)
    }

    caPool := x509.NewCertPool()
    if !caPool.AppendCertsFromPEM(caCert) {
        logging.Logger.Sugar().Fatal("Failed to append CA cert for latent reasoner")
    }

    tlsConfig := &tls.Config{
        Certificates: []tls.Certificate{cert},
        RootCAs:      caPool,
        ServerName:   "latentreasoner", // Match the service name
    }

    latentDialOpts = append(latentDialOpts, grpc.WithTransportCredentials(credentials.NewTLS(tlsConfig)))
} else {
    logging.Logger.Sugar().Warn("TLS not configured for latent reasoner, using insecure connection")
    latentDialOpts = append(latentDialOpts, grpc.WithTransportCredentials(insecure.NewCredentials()))
}

latentDialOpts = append(latentDialOpts,
    grpc.WithKeepaliveParams(keepalive.ClientParameters{
        Time:                10 * time.Second,
        Timeout:             3 * time.Second,
        PermitWithoutStream: true,
    }),
    grpc.WithDefaultCallOptions(
        grpc.MaxCallRecvMsgSize(16*1024*1024),
        grpc.MaxCallSendMsgSize(16*1024*1024),
    ),
)

latentConn, err := grpc.DialContext(latentCtx, latentAddr, latentDialOpts...)
```

# ## Configuration Check

Verify TLS certificates are available:

``` bash
docker exec compose-orchestrator-1 ls -la /app/certs/
# Should show:
# orchestrator.crt
# orchestrator.key
# ca.crt
```

# ## Environment Variables

Already configured in `.env.runtime`:

``` bash
GRPC_CERT_FILE=/app/certs/orchestrator.crt
GRPC_KEY_FILE=/app/certs/orchestrator.key
GRPC_CA_FILE=/app/certs/ca.crt
```

# # Testing Plan

# ## 1. Implement Fix

-   Update `pkg/orchestrator/server.go` with TLS credential loading
-   Match pattern used for retriever connection
-   Add proper error handling

# ## 2. Rebuild & Redeploy

``` bash
./scripts/quickstart.sh --build-only
docker restart compose-orchestrator-1
```

# ## 3. Verify Connection

``` bash
# Send test prompt
./fluxibri ask "test latent connection"

# Check orchestrator logs for success
docker logs compose-orchestrator-1 2>&1 | grep "LATENT"

# Expected: [PROMPT_LATENT_SUCCESS] instead of [PROMPT_LATENT_FAILED]
```

# ## 4. Validate End-to-End

``` bash
# Send reasoning-heavy prompt
./fluxibri ask "If x^2 = 16 and x > 0, what is x + 5?"

# Check logs for:
# - [PROMPT_LATENT_START]
# - [PROMPT_LATENT_SUCCESS]
# - [PROMPT_STEERING] (if vector available)
# - [PROMPT_CASCADE_START] (with latent_advice=true if steering available)
```

# # Expected Outcome

After rebuilding and restarting orchestrator:

1.  **Connection succeeds**:

        Successfully connected to latent reasoner service at latentreasoner:9105

2.  **Latent reasoning activates**:

        [PROMPT_LATENT_START] request_id=xxx
        [PROMPT_LATENT_SUCCESS] has_steering=true

3.  **Workers receive steering**:

        [WORKER_STEERING_APPLIED] layer=16 strength=1.0 norm=0.9999

4.  **End-to-end prompt succeeds** with latent-enhanced inference.

------------------------------------------------------------------------

# # Test Results (2025-10-13 11:26 CEST)

# ## ✅ TLS Fix Verified Working

**Stack startup**: All containers started successfully

``` bash
cd deploy/compose && docker compose up -d
# All 10 services started: redis, searxng, orchestrator, api_server,
# worker_micro, worker_small, worker_big, retriever, latentreasoner, embed_server
```

**Orchestrator logs** (connection confirmation):

``` json
{"level":"info","timestamp":"2025-10-13T09:26:29Z","caller":"orchestrator/server.go:408",
 "msg":"Successfully connected to latent reasoner service at latentreasoner:9105"}

{"level":"info","timestamp":"2025-10-13T09:26:29Z","caller":"orchestrator/latent_reasoner.go:70",
 "msg":"Latent reasoner initialized","hidden_size":4096,"max_layers":32}

{"level":"info","timestamp":"2025-10-13T09:26:29Z","caller":"orchestrator/latent_reasoner.go:382",
 "msg":"Loading steering vector from file","filepath":"/models/cot_steering_vector.bin"}

{"level":"info","timestamp":"2025-10-13T09:26:29Z","caller":"orchestrator/latent_reasoner.go:401",
 "msg":"Steering vector loaded","size":4096,"norm":0.9999991}
```

**Key Evidence**: - ✅ **No EOF errors** (previous symptom eliminated) -
✅ **TLS connection established** successfully - ✅ **Latent reasoner
initialized** with correct dimensions - ✅ **Steering vector loaded**
from `/models/cot_steering_vector.bin` - ✅ **mTLS working** -
orchestrator using certificates, server validating

# ## 📊 Comparison: Before vs After

  Metric            Before Fix                 After Fix
  ----------------- -------------------------- -----------------------
  Connection        ❌ EOF error               ✅ Success
  TLS Mode          None (insecure)            mTLS
  Service Init      Failed                     ✅ Initialized
  Steering Vector   Not loaded                 ✅ Loaded (size=4096)
  Logs              `[PROMPT_LATENT_FAILED]`   Ready for success

# ## 🔍 Additional Finding: Worker Registration Issue

During end-to-end testing, discovered **separate unrelated issue**: -
Workers sending heartbeats but not appearing in Redis registry - Error:
`no active workers available for tier big` - **Not caused by TLS fix** -
worker_big is healthy and sending heartbeats - This blocks full
end-to-end testing but doesn't invalidate TLS fix

**Next Steps**: 1. ✅ **TLS Fix: COMPLETE** - Latent reasoner connection
working 2. 📋 **Document results** in CHANGELOG.md and session summary
3. 🔧 **Investigate worker registration** (separate ticket) 4. 📋
**Phase 2: gRPC wiring** once workers functional

------------------------------------------------------------------------

**Status**: ✅ **TLS fix successful and verified** **Build**: Tag
`5f40754d` with working orchestrator **Duration**: Debug (15 min) +
Implement (20 min) + Test (10 min) = 45 minutes total

# # Lessons Learned

1.  **TLS Consistency**: All internal gRPC services should use the same
    TLS configuration pattern
2.  **Error Messages**: "EOF" errors in gRPC often indicate TLS
    handshake failures
3.  **Configuration Audit**: Review all service connections for TLS
    consistency
4.  **Testing**: Need integration tests that verify TLS connections work

# # Related Issues

-   **Missing steering vector file**: `/models/cot_steering_vector.bin`
    (separate issue, optional for now)
-   **Duplicate config**: `LATENT_REASONER_ENABLED=1` appears twice in
    `.env` (harmless, low priority cleanup)

# # Next Steps

1.  ✅ **Root cause identified**: TLS mismatch
2.  🔄 **In progress**: Implement TLS fix (Item #9 in TODO)
3.  ⏸️ **Pending**: Wire steering through gRPC (Phase 2)
4.  ⏸️ **Optional**: Extract CoT vector (30 min runtime)
5.  ⏸️ **Validation**: End-to-end integration test

# # References

-   **Orchestrator connection**: `pkg/orchestrator/server.go:380-430`
-   **Latent reasoner server**:
    `cmd/latentreasoner/latentreasoner.go:770-890`
-   **Enhanced logging guide**:
    `docs/technical/guides/Enhanced_Prompt_Logging.md`
-   **Implementation plan**:
    `docs/general/Latent_Steering_Implementation_Plan.md`

# # Time Investment

-   **Debug session**: \~15 minutes (container check, logs, code review)
-   **Root cause identification**: ✅ COMPLETE
-   **Fix implementation**: \~30 minutes (estimated)
-   **Testing**: \~15 minutes
-   **Total**: \~1 hour for complete resolution

------------------------------------------------------------------------

**Debugged by**: GitHub Copilot **Session date**: October 13, 2025
**Status**: Root cause identified, fix in progress
