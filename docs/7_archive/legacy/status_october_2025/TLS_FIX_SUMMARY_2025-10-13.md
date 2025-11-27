---
title: "Latent Reasoner TLS Fix Summary (2025-10-13)"
summary: Summary of TLS remediation steps executed on October 13, 2025.
updated: 2025-10-13
---

# Latent Reasoner TLS Fix - October 13, 2025

# # Problem

    rpc error: code = Unavailable desc = connection error: desc = "error reading server preface: EOF"

**Impact**: All prompts skipped latent reasoning, falling back to worker
cascade

# # Root Cause

**TLS Configuration Mismatch**: - **Orchestrator client**: Used
`grpc.WithTransportCredentials(insecure.NewCredentials())` - NO TLS -
**Latent reasoner server**: Required mTLS with certificates

# # Solution

**File**: `pkg/orchestrator/server.go` (lines 386-428)

**Implementation** (48 lines):

``` go
// Load TLS credentials for latent reasoner connection
var latentDialOpts []grpc.DialOption

tlsCertFile := viper.GetString("GRPC_CERT_FILE")
tlsKeyFile := viper.GetString("GRPC_KEY_FILE")
tlsCAFile := viper.GetString("GRPC_CA_FILE")

if tlsCertFile != "" && tlsKeyFile != "" && tlsCAFile != "" {
    cert, err := tls.LoadX509KeyPair(tlsCertFile, tlsKeyFile)
    if err != nil {
        logging.Logger.Sugar().Warnf("Failed to load TLS cert/key: %v (fallback)", err)
        latentDialOpts = append(latentDialOpts, grpc.WithTransportCredentials(insecure.NewCredentials()))
    } else {
        caCert, err := os.ReadFile(tlsCAFile)
        if err != nil {
            logging.Logger.Sugar().Warnf("Failed to load CA cert: %v (fallback)", err)
            latentDialOpts = append(latentDialOpts, grpc.WithTransportCredentials(insecure.NewCredentials()))
        } else {
            caPool := x509.NewCertPool()
            if !caPool.AppendCertsFromPEM(caCert) {
                logging.Logger.Sugar().Warn("Failed to parse CA cert (fallback to insecure)")
                latentDialOpts = append(latentDialOpts, grpc.WithTransportCredentials(insecure.NewCredentials()))
            } else {
                tlsConfig := &tls.Config{
                    Certificates: []tls.Certificate{cert},
                    RootCAs:      caPool,
                    ServerName:   "latentreasoner",
                }
                latentDialOpts = append(latentDialOpts, grpc.WithTransportCredentials(credentials.NewTLS(tlsConfig)))
                logging.Logger.Sugar().Info("TLS enabled for latent reasoner connection")
            }
        }
    }
} else {
    logging.Logger.Sugar().Warn("TLS credentials not fully configured, using insecure connection to latent reasoner")
    latentDialOpts = append(latentDialOpts, grpc.WithTransportCredentials(insecure.NewCredentials()))
}

// Add other dial options
latentDialOpts = append(latentDialOpts,
    grpc.WithKeepaliveParams(keepalive.ClientParameters{
        Time:                30 * time.Second,
        Timeout:             10 * time.Second,
        PermitWithoutStream: true,
    }),
    grpc.WithDefaultCallOptions(
        grpc.MaxCallRecvMsgSize(50*1024*1024),
        grpc.MaxCallSendMsgSize(50*1024*1024),
    ),
)

latentConn, err := grpc.DialContext(latentCtx, latentAddr, latentDialOpts...)
```

**Key Features**: - Loads certificates from viper config (ENV vars or
.env files) - Creates mTLS config with client cert + CA validation -
Sets `ServerName: "latentreasoner"` for SNI - Graceful fallback to
insecure if certificates unavailable - Informative logging at each step

# # Verification

**Build**:

``` bash
./scripts/quickstart.sh --build-only
# ✅ Build successful, tag: 5f40754d
```

**Deploy**:

``` bash
cd deploy/compose && docker compose up -d
# ✅ All 10 services started
```

**Logs** (orchestrator startup):

``` json
{"level":"info","timestamp":"2025-10-13T09:26:29Z",
 "msg":"Successfully connected to latent reasoner service at latentreasoner:9105"}

{"level":"info","timestamp":"2025-10-13T09:26:29Z",
 "msg":"Latent reasoner initialized","hidden_size":4096,"max_layers":32}

{"level":"info","timestamp":"2025-10-13T09:26:29Z",
 "msg":"Loading steering vector from file","filepath":"/models/cot_steering_vector.bin"}

{"level":"info","timestamp":"2025-10-13T09:26:29Z",
 "msg":"Steering vector loaded","size":4096,"norm":0.9999991}
```

# # Results

  Metric              Before            After
  ------------------- ----------------- -----------------------
  Connection          ❌ EOF error      ✅ Success
  TLS Mode            None (insecure)   ✅ mTLS
  Service Init        ❌ Failed         ✅ Initialized
  Steering Vector     ❌ Not loaded     ✅ Loaded (4096 dims)
  Ready for Phase 2   ❌ Blocked        ✅ Ready

# # Timeline

-   **Debug**: 15 minutes
    - Container check (running)
    - Log analysis (TLS enabled on server)
    - Code review (insecure on client)
    - Root cause identified
-   **Implementation**: 20 minutes
    - Code TLS credential loading
    - Add fallback logic
    - Add informative logging
    - Rebuild stack
-   **Testing**: 10 minutes
    - Stack startup
    - Log verification
    - Connection confirmation
    - Steering vector load validation

**Total**: 45 minutes

# # Impact

-   ✅ **Unblocks Phase 2**: Can now wire steering through gRPC
-   ✅ **Production-ready**: mTLS security with graceful degradation
-   ✅ **Well-logged**: Clear feedback on TLS status
-   ✅ **Maintainable**: Standard viper config pattern

# # Next Steps

1.  ✅ **TLS Fix**: COMPLETE
2.  🔧 **Worker Registration**: Debug why workers not in Redis (separate
    issue)
3.  📋 **Phase 2**: gRPC wiring (orchestrator → worker steering)
4.  📋 **End-to-end test**: Once workers functional

# # References

-   **Detailed debug session**: `latent_reasoner_debug_2025-10-13.md`
-   **Implementation plan**: `Latent_Steering_Implementation_Plan.md`
    (Phase 2)
-   **Session summary**: `SESSION_SUMMARY_2025-10-13.md`
-   **CHANGELOG**: See LLM-27 section

------------------------------------------------------------------------

**Status**: ✅ **Fix verified and deployed** **Build**: `5f40754d`
**Date**: October 13, 2025, 11:30 CEST
