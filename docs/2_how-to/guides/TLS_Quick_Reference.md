---
title: "TLS Quick Reference Card"
updated: 2026-01-09
---

# TLS Quick Reference Card

# # Certificate Roles

  ------------------------------------------------------------------------
  Certificate            ExtKeyUsage            Role       Used By
  ---------------------- ---------------------- ---------- ---------------
  `worker.crt`           **clientAuth**         Client     Workers →
                                                           Orchestrator,
                                                           Orchestrator →
                                                           Retriever

  `orchestrator.crt`     **serverAuth**         Server     Orchestrator
                                                           accepting
                                                           connections on
                                                           :9000

  `retriever.crt`        **serverAuth**         Server     Retriever
                                                           accepting
                                                           connections on
                                                           :9001

  `embed_server.crt`     **serverAuth**         Server     Embedding
                                                           server on :8125

  `ca.crt`               CA                     Root       Verify all
                                                           certificates
  ------------------------------------------------------------------------

# # Environment Variables (Critical)

# ## Orchestrator

``` yaml
# SERVER role (orchestrator's gRPC server)
GRPC_CERT_FILE: "/app/certs/orchestrator.crt"  # serverAuth
GRPC_KEY_FILE: "/app/certs/orchestrator.key"
GRPC_CA_FILE: "/app/certs/ca.crt"

# CLIENT role (orchestrator → retriever)
TLS_CERT: "/app/certs/worker.crt"  # clientAuth ← MUST USE WORKER CERT!
TLS_KEY: "/app/certs/worker.key"
```

# ## Retriever

``` yaml
# SERVER role only
GRPC_CERT_FILE: "/app/certs/retriever.crt"
GRPC_KEY_FILE: "/app/certs/retriever.key"
GRPC_CA_FILE: "/app/certs/ca.crt"
```

# ## Workers

``` yaml
# CLIENT role only
GRPC_CERT_FILE: "/app/certs/worker.crt"
GRPC_KEY_FILE: "/app/certs/worker.key"
GRPC_CA_FILE: "/app/certs/ca.crt"
```

# # Quick Diagnostics

# ## 1. Check ExtKeyUsage

``` bash
openssl x509 -in certs/worker.crt -noout -text | grep -A1 "Extended Key Usage"
# Expected: TLS Web Client Authentication
```

# ## 2. Verify Connection

``` bash
# Check logs
docker logs compose-orchestrator-1 2>&1 | grep "Connected to retriever"

# Expected: ✅ Connected to retriever at retriever:9001 (attempt 1/5)
```

# ## 3. Test TLS Handshake

``` bash
openssl s_client -connect localhost:9001 \
  -CAfile certs/ca.crt \
  -cert certs/worker.crt \
  -key certs/worker.key \
  -servername retriever

# Expected: Verify return code: 0 (ok)
```

# # Common Errors

  ---------------------------------------------------------------------------------------------------
  Error                                 Cause                      Fix
  ------------------------------------- -------------------------- ----------------------------------
  `context deadline exceeded`           ExtKeyUsage mismatch       Use `worker.crt` for client
                                                                   connections

  `no client certificate`               Client cert not sent       Set
                                                                   `TLS_CERT=/app/certs/worker.crt`

  `unknown authority`                   CA not loaded              Set
                                                                   `GRPC_CA_FILE=/app/certs/ca.crt`

  `certificate is valid for X, not Y`   ServerName mismatch        Use `ServerName: "retriever"`
  ---------------------------------------------------------------------------------------------------

# # Success Pattern

**Orchestrator logs**:

    ✅ Client certificate loaded: 1 certificates in chain
    📋 Client certificate details: Subject=worker, ExtKeyUsage=[2]
    ✅ Connected to retriever at retriever:9001 (attempt 1/5)

**Retriever logs**:

    🔌 TCP connection accepted: remote=10.80.1.5:55900
    🔐 TLS handshake incoming: server_name="retriever", cipher=TLS_AES_128_GCM_SHA256
    ✅ TLS handshake successful: client_cn=worker

# # Key Rules

1.  **SERVER certificates** → `serverAuth` ExtKeyUsage
2.  **CLIENT certificates** → `clientAuth` ExtKeyUsage
3.  **Orchestrator** needs BOTH (server cert for :9000, client cert for
    retriever)
4.  Use `GRPC_*` for server role, `TLS_*` for client role
5.  ServerName must match certificate SAN
6.  All paths must be absolute container paths (`/app/certs/...`)

# # Full Documentation

-   **Complete Fix Analysis**:
    `CHANGELOG_tls_orchestrator_retriever_fix.md`
-   **Troubleshooting Guide**:
    `docs/2_how-to/guides/TLS_Troubleshooting_Guide.md`
-   **Main Changelog**: `CHANGELOG.md` (search for "TLS/mTLS")

------------------------------------------------------------------------

**Performance**: Connection time \< 1 second (vs 15s timeout before fix)
**Success Rate**: 100% (vs 0% before fix) **Last Updated**: 2025-10-15
