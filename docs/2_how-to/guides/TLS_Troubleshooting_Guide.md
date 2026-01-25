---
title: "TLS/mTLS Troubleshooting Guide"
updated: 2026-01-09
---

# TLS/mTLS Troubleshooting Guide

This guide helps diagnose and fix TLS/mTLS connection issues in Fluxibri
services.

# # Quick Diagnosis Checklist

When you see connection timeouts or TLS failures:

-   [ ] **Verify certificates exist** - Check all required `.crt` and
    `.key` files in `certs/`
-   [ ] **Check Extended Key Usage** - Ensure client certs have
    `clientAuth`, server certs have `serverAuth`
-   [ ] **Validate ServerName** - Ensure it matches certificate CN or
    SAN entries
-   [ ] **Test TCP connectivity** - Verify port is reachable before
    diagnosing TLS
-   [ ] **Check logs** - Look for TLS handshake attempts vs TCP
    connection accepts
-   [ ] **Verify environment variables** - Ensure TLS paths are absolute
    and container-accessible

# # Common Symptoms & Fixes

# ## Symptom: "context deadline exceeded" after 15 seconds

**Likely Causes**: 1. Certificate Extended Key Usage mismatch 2.
ServerName doesn't match certificate CN/SAN 3. Client certificate not
being sent 4. Certificate chain incomplete (missing CA)

**Diagnosis**:

``` bash
# Check orchestrator logs for credential loading
docker logs compose-orchestrator-1 2>&1 | grep -E "(🔑|TLS credentials|ServerName)"

# Check retriever logs for incoming connections
docker logs compose-retriever-1 2>&1 | grep -E "(🔌 TCP|🔐 TLS handshake)"
```

**Fix Pattern**: - **TCP connections arriving but NO TLS handshake** →
Certificate ExtKeyUsage mismatch - **No TCP connections** → Network/DNS
issue - **TLS handshake fails** → ServerName mismatch or certificate
validation error

# ## Symptom: TLS handshake fails - "no client certificate"

**Cause**: Server configured with `RequireAndVerifyClientCert` but
client not sending certificate.

**Diagnosis**:

``` bash
# Check if client cert is being loaded
docker logs compose-orchestrator-1 2>&1 | grep "Client certificate loaded"
```

**Fix**:

``` yaml
# Ensure client cert environment variables are set
environment:
  TLS_CERT: "/app/certs/worker.crt"  # Must have clientAuth ExtKeyUsage
  TLS_KEY: "/app/certs/worker.key"
  GRPC_CA_FILE: "/app/certs/ca.crt"
```

# ## Symptom: "certificate signed by unknown authority"

**Cause**: CA certificate not loaded or path incorrect.

**Diagnosis**:

``` bash
# Verify CA cert exists and is readable
docker exec compose-orchestrator-1 ls -l /app/certs/ca.crt

# Check if CA is being loaded
docker logs compose-orchestrator-1 2>&1 | grep "CA certificate loaded"
```

**Fix**:

``` yaml
environment:
  GRPC_CA_FILE: "/app/certs/ca.crt"  # Must be absolute path in container
```

# ## Symptom: "x509: certificate is valid for X, not Y"

**Cause**: ServerName in TLS config doesn't match certificate's CN or
SAN entries.

**Diagnosis**:

``` bash
# Check certificate SANs
openssl x509 -in certs/retriever.crt -noout -text | grep -A2 "Subject Alternative Name"

# Check ServerName being used
docker logs compose-orchestrator-1 2>&1 | grep "ServerName"
```

**Fix**: Ensure ServerName matches one of the certificate's SAN entries:

``` go
// In grpcutil or main.go
tlsConfig.ServerName = "retriever"  // Must match SAN in retriever.crt
```

# # Certificate Verification Commands

# ## 1. Check Extended Key Usage

``` bash
# Server certificate (should have serverAuth)
openssl x509 -in certs/orchestrator.crt -noout -text | grep -A1 "Extended Key Usage"
# Expected: TLS Web Server Authentication

# Client certificate (should have clientAuth)
openssl x509 -in certs/worker.crt -noout -text | grep -A1 "Extended Key Usage"
# Expected: TLS Web Client Authentication
```

# ## 2. Check Subject Alternative Names (SANs)

``` bash
openssl x509 -in certs/retriever.crt -noout -text | grep -A2 "Subject Alternative Name"
# Should include: DNS:retriever, DNS:retriever.fluxibri.internal
```

# ## 3. Verify Certificate Chain

``` bash
# Verify certificate against CA
openssl verify -CAfile certs/ca.crt certs/retriever.crt
# Expected: certs/retriever.crt: OK

openssl verify -CAfile certs/ca.crt certs/worker.crt
# Expected: certs/worker.crt: OK
```

# ## 4. Check Certificate Dates

``` bash
openssl x509 -in certs/worker.crt -noout -dates
# notBefore=... notAfter=...
# Ensure current date is within validity period
```

# # UNIX Socket Configuration (Recommended for Local Communication)

For local gRPC communication, UNIX sockets provide better performance
and security compared to TCP/TLS:

# ## Benefits of UNIX Sockets

-   **No TLS overhead** - Direct filesystem communication
-   **Better performance** - No network stack, lower latency
-   **Enhanced security** - Filesystem permissions instead of network
    exposure
-   **No port conflicts** - No need to manage port allocation

# ## Configuration Example

**Docker Compose with UNIX Sockets**:

``` yaml
services:
  orchestrator:
    volumes:
      - /tmp/fluxibri:/tmp/fluxibri  # Shared socket directory
    environment:
# Use UNIX socket instead of TCP
      ORCHESTRATOR_ADDR: "unix:///tmp/fluxibri/orchestrator.sock"
      RETRIEVER_ADDR: "unix:///tmp/fluxibri/retriever.sock"

  retriever:
    volumes:
      - /tmp/fluxibri:/tmp/fluxibri  # Shared socket directory
    environment:
# Server binds to UNIX socket
      GRPC_ADDR: "unix:///tmp/fluxibri/retriever.sock"
```

**Go Client Configuration**:

``` go
// Use UNIX socket for local communication
addr := "unix:///tmp/fluxibri/orchestrator.sock"

// grpc.Dial automatically detects unix:// scheme
conn, err := grpc.Dial(addr,
    grpc.WithTransportCredentials(insecure.NewCredentials()),
    grpc.WithContextDialer(func(ctx context.Context, addr string) (net.Conn, error) {
        return net.Dial("unix", addr)
    }),
)
```

# ## Socket Path Management

**Recommended Socket Locations**:

``` bash
# Container sockets (shared volume)
SOCKET_DIR="/tmp/fluxibri"
ORCHESTRATOR_SOCKET="$SOCKET_DIR/orchestrator.sock"
RETRIEVER_SOCKET="$SOCKET_DIR/retriever.sock"

# Host sockets (for CLI tools)
HOST_SOCKET_DIR="/tmp/fluxibri-host"
CLI_ORCHESTRATOR_SOCKET="$HOST_SOCKET_DIR/orchestrator.sock"
```

**Socket Cleanup**:

``` bash
# Clean up orphaned sockets
find /tmp/fluxibri* -name "*.sock" -delete

# Or use in Docker healthcheck
docker exec compose-orchestrator-1 rm -f /tmp/fluxibri/orchestrator.sock
```

# ## Migration from TCP to UNIX Sockets

**Step 1: Update Docker Compose**

``` yaml
# Before (TCP)
environment:
  ORCHESTRATOR_ADDR: "orchestrator:9000"
  GRPC_ADDR: "0.0.0.0:9000"

# After (UNIX)
volumes:
  - fluxibri_sockets:/tmp/fluxibri
environment:
  ORCHESTRATOR_ADDR: "unix:///tmp/fluxibri/orchestrator.sock"
  GRPC_ADDR: "unix:///tmp/fluxibri/orchestrator.sock"
```

**Step 2: Update Client Code**

``` go
// Before (TCP/TLS)
addr := "orchestrator:9000"
creds, _ := grpcutil.ClientTransportCredentials(addr)

// After (UNIX socket)
addr := "unix:///tmp/fluxibri/orchestrator.sock"
conn, _ := grpc.Dial(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
```

**Step 3: Test Connectivity**

``` bash
# Check socket exists
ls -la /tmp/fluxibri/orchestrator.sock

# Test connection (from container)
grpcurl -plaintext unix:///tmp/fluxibri/orchestrator.sock list
```

# ## Troubleshooting UNIX Socket Issues

**Symptom: "no such file or directory"**

``` bash
# Check socket path
ls -la /tmp/fluxibri/orchestrator.sock

# Verify volume mount
docker inspect compose-orchestrator-1 | grep -A5 "/tmp/fluxibri"

# Check socket creation logs
docker logs compose-orchestrator-1 2>&1 | grep "socket"
```

**Symptom: "connection refused"**

``` bash
# Check socket permissions
stat /tmp/fluxibri/orchestrator.sock

# Verify server is listening
ss -lnx | grep orchestrator.sock

# Check if another process is using socket
lsof /tmp/fluxibri/orchestrator.sock
```

**Symptom: "permission denied"**

``` bash
# Fix socket permissions
chmod 666 /tmp/fluxibri/orchestrator.sock

# Or run as same user
docker exec --user $(id -u) compose-orchestrator-1 ...
```

# # Connection Testing

# ## 1. Test TCP Connectivity

``` bash
# From host to retriever container
nc -zv 10.80.1.4 9001

# From orchestrator to retriever (using Docker DNS)
docker exec compose-orchestrator-1 nc -zv retriever 9001
```

# ## 2. Test TLS Handshake with OpenSSL

``` bash
# Basic TLS test (server auth only)
openssl s_client -connect retriever:9001 -CAfile certs/ca.crt -servername retriever

# mTLS test (with client certificate)
openssl s_client -connect retriever:9001 \
  -CAfile certs/ca.crt \
  -cert certs/worker.crt \
  -key certs/worker.key \
  -servername retriever
```

**Expected output**:

    Verify return code: 0 (ok)

# ## 3. Test gRPC Connection with grpcurl

``` bash
# From inside orchestrator container
docker exec compose-orchestrator-1 grpcurl \
  -cacert /app/certs/ca.crt \
  -cert /app/certs/worker.crt \
  -key /app/certs/worker.key \
  -servername retriever \
  retriever:9001 list

# Expected: List of gRPC services
```

# # Log Analysis Patterns

# ## Successful Connection Pattern

**Orchestrator logs**:

    🔍 Starting retriever credentials initialization...
    📜 Loading CA certificate from: /app/certs/ca.crt
    🔑 Loading client certificate: cert=/app/certs/worker.crt
    ✅ Client certificate loaded: 1 certificates in chain
    📋 Client certificate details: Subject=worker, ExtKeyUsage=[2], KeyUsage=5
    ✅ TLS credentials configured: ServerName=retriever, CA=true, ClientCert=true
    🔐 Attempting gRPC dial: addr=retriever:9001, tls=enabled, protocol=tls
    ✅ Connected to retriever at retriever:9001 (attempt 1/5)

**Retriever logs**:

    📡 Listening on 0.0.0.0:9001 (wrapped with connection logging)
    🔌 TCP connection accepted: remote=10.80.1.5:55900, local=10.80.1.4:9001
    🔐 TLS handshake incoming: server_name="retriever", peer_certs=1, cipher=TLS_AES_128_GCM_SHA256, version=TLS1.3, alpn="h2"
    ✅ TLS handshake successful: client_cn=worker, issuer_cn=fluxibri-local-CA

# ## Failed Connection Patterns

# ### Pattern 1: ExtKeyUsage Mismatch

# Orchestrator
    ✅ Client certificate loaded: 1 certificates in chain
    📋 Client certificate details: Subject=orchestrator, ExtKeyUsage=[1], KeyUsage=5  ← serverAuth only!
    🔐 Attempting gRPC dial: addr=retriever:9001
    ❌ gRPC dial failed: error_type=context.deadlineExceededError

# Retriever
    🔌 TCP connection accepted: remote=10.80.1.5:55900
    ← NO TLS handshake log follows (handshake rejected before VerifyConnection)

# ### Pattern 2: Certificate Not Found

# Orchestrator
    🔑 Loading client certificate: cert=/app/certs/worker.crt
    ❌ Failed to load client certificate: open /app/certs/worker.crt: no such file or directory

# ### Pattern 3: ServerName Mismatch

# Orchestrator
    ✅ TLS credentials configured: ServerName=retriever.fluxibri.internal
    ❌ gRPC dial failed: x509: certificate is valid for retriever, not retriever.fluxibri.internal

# # Environment Variable Reference

# ## Orchestrator TLS Configuration

``` yaml
orchestrator:
  environment:
# Server certificates (orchestrator's own gRPC server on :9000)
    GRPC_CERT_FILE: "/app/certs/orchestrator.crt"  # serverAuth
    GRPC_KEY_FILE: "/app/certs/orchestrator.key"
    GRPC_CA_FILE: "/app/certs/ca.crt"

# Client certificates (for connecting to retriever/other services)
    TLS_CERT: "/app/certs/worker.crt"  # MUST have clientAuth!
    TLS_KEY: "/app/certs/worker.key"

# Optional: Override ServerName for specific service
    GRPC_SERVER_NAME: "retriever"  # Must match cert SAN
```

# ## Retriever TLS Configuration

``` yaml
retriever:
  environment:
# Server certificates (retriever's gRPC server on :9001)
    GRPC_CERT_FILE: "/app/certs/retriever.crt"  # serverAuth
    GRPC_KEY_FILE: "/app/certs/retriever.key"
    GRPC_CA_FILE: "/app/certs/ca.crt"  # For verifying client certs
```

# ## Worker TLS Configuration

``` yaml
worker_small:
  environment:
# Client certificates (workers connect to orchestrator)
    GRPC_CERT_FILE: "/app/certs/worker.crt"  # clientAuth
    GRPC_KEY_FILE: "/app/certs/worker.key"
    GRPC_CA_FILE: "/app/certs/ca.crt"
```

# # Certificate Role Matrix

  ----------------------------------------------------------------------------------
  Service        Role     Certificate          ExtKeyUsage        Used For
  -------------- -------- -------------------- ------------------ ------------------
  Orchestrator   Server   `orchestrator.crt`   `serverAuth`       Accepting worker
                                                                  connections on
                                                                  :9000

  Orchestrator   Client   `worker.crt`         `clientAuth`       Connecting to
                                                                  retriever/latent
                                                                  reasoner

  Retriever      Server   `retriever.crt`      `serverAuth`       Accepting
                                                                  orchestrator
                                                                  connections on
                                                                  :9001

  Worker         Client   `worker.crt`         `clientAuth`       Connecting to
                                                                  orchestrator on
                                                                  :9000

  Embed Server   Server   `embed_server.crt`   `serverAuth`       Accepting
                                                                  embedding requests
                                                                  on :8125
  ----------------------------------------------------------------------------------

**Key Insight**: Services often need **both** server and client
certificates: - Use `GRPC_*` variables for **server** role (accepting
connections) - Use `TLS_*` variables for **client** role (making
connections)

# # Regenerating Certificates

If you need certificates with different ExtKeyUsage:

# ## Generate Dual-Purpose Certificate (serverAuth + clientAuth)

``` bash
cd certs/

# Generate key
openssl genrsa -out orchestrator_dual.key 2048

# Create CSR
openssl req -new -key orchestrator_dual.key -out orchestrator_dual.csr \
  -subj "/CN=orchestrator.fluxibri.internal/O=Fluxibri"

# Sign with both usages
openssl x509 -req -in orchestrator_dual.csr -CA ca.crt -CAkey ca.key \
  -out orchestrator_dual.crt -days 365 -CAcreateserial \
  -extfile <(echo "
extendedKeyUsage = serverAuth, clientAuth
subjectAltName = DNS:localhost,DNS:orchestrator,IP:127.0.0.1
keyUsage = digitalSignature, keyEncipherment
")

# Verify
openssl x509 -in orchestrator_dual.crt -noout -text | grep -A1 "Extended Key Usage"
# Should show: TLS Web Server Authentication, TLS Web Client Authentication
```

# ## Generate Client-Only Certificate

``` bash
openssl genrsa -out client.key 2048
openssl req -new -key client.key -out client.csr -subj "/CN=client/O=Fluxibri"
openssl x509 -req -in client.csr -CA ca.crt -CAkey ca.key \
  -out client.crt -days 365 -CAcreateserial \
  -extfile <(echo "
extendedKeyUsage = clientAuth
keyUsage = digitalSignature, keyEncipherment
")
```

# # Debug Workflow

1.  **Check service health**:

    ``` bash
    docker ps | grep -E "(orchestrator|retriever)"
    docker logs compose-orchestrator-1 2>&1 | tail -50
    docker logs compose-retriever-1 2>&1 | tail -50
    ```

2.  **Verify certificates**:

    ``` bash
    ls -lh certs/*.crt certs/*.key
    openssl verify -CAfile certs/ca.crt certs/worker.crt
    openssl x509 -in certs/worker.crt -noout -text | grep -A1 "Extended Key Usage"
    ```

3.  **Test network**:

    ``` bash
    docker network inspect compose_fluxibri-net
    docker exec compose-orchestrator-1 nc -zv retriever 9001
    ```

4.  **Test TLS handshake**:

    ``` bash
    openssl s_client -connect localhost:9001 -CAfile certs/ca.crt \
      -cert certs/worker.crt -key certs/worker.key -servername retriever
    ```

5.  **Analyze logs**:

    ``` bash
# Look for credential loading
    docker logs compose-orchestrator-1 2>&1 | grep -E "(🔑|📜|✅|❌)"

# Look for TLS handshakes
    docker logs compose-retriever-1 2>&1 | grep -E "(🔌|🔐)"
    ```

6.  **Test gRPC**:

    ``` bash
    docker exec compose-orchestrator-1 grpcurl -plaintext localhost:9000 list
    docker exec compose-retriever-1 grpcurl -plaintext localhost:9001 list
    ```

# # Prevention Checklist

Before deploying TLS changes:

-   [ ] Verify all certificates exist in `certs/` directory
-   [ ] Check Extended Key Usage matches intended role (server vs
    client)
-   [ ] Validate Subject Alternative Names include all service hostnames
-   [ ] Test certificate verification:
    `openssl verify -CAfile ca.crt <cert>`
-   [ ] Confirm certificate dates are valid
-   [ ] Review environment variables for absolute container paths
-   [ ] Test TLS handshake with `openssl s_client`
-   [ ] Verify gRPC connectivity with `grpcurl`
-   [ ] Check logs for successful credential loading
-   [ ] Monitor first connection attempt (should succeed in \< 1 second)

# # Related Documentation

-   **Complete TLS Fix Analysis**:
    `CHANGELOG_tls_orchestrator_retriever_fix.md`
-   **Certificate Generation**: `scripts/ops/setup_tls.sh`
-   **gRPC Utilities**: `pkg/grpcutil/credentials.go`
-   **Docker Compose Config**: `deploy/compose/docker-compose.yml`

# # Support

If issues persist after following this guide:

1.  Enable debug logging: Set `LOG_LEVEL=debug` in environment
2.  Collect full logs:
    `docker logs compose-orchestrator-1 > orch.log 2>&1`
3.  Include certificate info:
    `openssl x509 -in certs/worker.crt -noout -text`
4.  Check GitHub issues for similar problems
5.  Create detailed bug report with logs and certificate details (redact
    sensitive data)

------------------------------------------------------------------------

**Last Updated**: 2025-10-15 **Status**: Active **Maintainer**: Fluxibri
Team
