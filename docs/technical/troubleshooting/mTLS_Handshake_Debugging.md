---
title: "mTLS Handshake Debugging Guide"
summary: Step-by-step debugging guide for TLS/mTLS handshake failures between gRPC services
updated: 2025-10-30
---

## Problem Statement

**Symptom**: API server → orchestrator gRPC connection fails with "EOF"

```text
❌ [GRPC_CALL] orchClient.Ask() failed: rpc error: code = Unavailable desc = error reading from server: EOF
```

**Context**: All services healthy, stack running, but mTLS handshake fails silently

## Current Investigation Status

### ✅ Verified Working

- **Stack Startup**: All services "Up" and healthy
- **Orchestrator**: gRPC server listening on 0.0.0.0:9000
- **API Server**: Responds to `/v1/models` endpoint (returns 6 models)
- **Direct Ollama**: Code generation works perfectly

### ✅ Certificates Validated

- **Client Certificate** (`certs/worker.crt`):
  - CN: `worker`
  - Issuer: `CN=fluxibri-local-CA`
  - ExtKeyUsage: `TLS Web Client Authentication` ✅
  - Subject Alternative Name: `DNS:worker`

- **Server Certificate** (`certs/orchestrator.crt`):
  - CN: `orchestrator.fluxibri.internal`
  - Issuer: `CN=fluxibri-local-CA`
  - DNS: `localhost`, `orchestrator`

- **CA Certificate** (`certs/ca.crt`):
  - CN: `fluxibri-local-CA`
  - Same issuer for both client and server certs

### ✅ TLS Configuration

- **Orchestrator** (`cmd/orchestrator/main.go:231-241`):

  ```go
  creds = credentials.NewTLS(&tls.Config{
      Certificates: []tls.Certificate{cert},
      ClientCAs:    pool,
      ClientAuth:   tls.RequireAndVerifyClientCert,  // Strict mTLS
      NextProtos:   []string{"h2"},
  })
  ```

- **API Server** (`pkg/grpcutil/credentials.go`):
  - Loads CA cert: `/app/certs/ca.crt`
  - Loads client cert: `/app/certs/worker.crt`
  - Loads client key: `/app/certs/worker.key`
  - ServerName: `orchestrator` (extracted from addr)
  - Logs: "✅ TLS credentials configured: ServerName=orchestrator, CA=true, ClientCert=true"

### ❌ Known Issue

- **Error Location**: TLS handshake fails BEFORE application-level request
- **Evidence**: Orchestrator logs show NO incoming Ask requests (handshake rejected)
- **Pattern**: EOF suggests handshake starts but fails (not a network issue)

### ⚠️ Anti-Patterns Identified

- **WORKER_INSECURE=1**: Made things WORSE (startup deadlocks, connection failures)
- **GRPC_SKIP_VERIFY=1**: Didn't help, potentially masked real issues
- **Both removed** from `.env.local` by `scripts/fix_stack.sh`

## Debugging Steps

### Step 1: Check Certificate Expiry

**Why**: Expired certificates cause silent handshake failures

```bash
# Client certificate
openssl x509 -in certs/worker.crt -noout -dates
# Expected: notBefore/notAfter dates in valid range

# Server certificate  
openssl x509 -in certs/orchestrator.crt -noout -dates

# CA certificate
openssl x509 -in certs/ca.crt -noout -dates
```

**Success Criteria**: All certificates have `notAfter` date in the future

### Step 2: Verify Certificate Chain

**Why**: Client must trust server's CA, server must trust client's CA

```bash
# Verify server cert signed by CA
openssl verify -CAfile certs/ca.crt certs/orchestrator.crt
# Expected: certs/orchestrator.crt: OK

# Verify client cert signed by CA
openssl verify -CAfile certs/ca.crt certs/worker.crt
# Expected: certs/worker.crt: OK
```

**Success Criteria**: Both certs verify successfully against CA

### Step 3: Enable Go TLS Debug Logging

**Why**: Go's TLS library can show detailed handshake failures

```bash
# Edit docker-compose.yml or .env.local
GODEBUG="x509roots=1,tls13=1"
GRPC_VERBOSITY="DEBUG"
GRPC_TRACE="all"

# Restart orchestrator with debug logging
docker compose restart orchestrator

# Watch logs
docker logs fluxibri-orchestrator-1 -f --tail=100
```

**Success Criteria**: Logs show detailed TLS handshake steps and errors

### Step 4: Test TLS Connection with OpenSSL

**Why**: Test handshake outside of gRPC to isolate application vs TLS issues

```bash
# Test from API server container
docker exec fluxibri-api_server-1 sh -c '
  openssl s_client -connect orchestrator:9000 \
    -cert /app/certs/worker.crt \
    -key /app/certs/worker.key \
    -CAfile /app/certs/ca.crt \
    -showcerts
'

# Expected success: "Verify return code: 0 (ok)"
# Expected failure: Shows specific TLS error (bad certificate, unknown CA, etc.)
```

**Success Criteria**: Connection establishes, handshake completes, server cert verified

### Step 5: Capture TLS Handshake with tcpdump

**Why**: See actual TLS packets and identify where handshake fails

```bash
# On host (Docker uses bridge networking)
sudo tcpdump -i docker0 -w /tmp/mtls_handshake.pcap port 9000

# In another terminal, trigger API call
curl -X POST http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model":"llmd-coding","messages":[{"role":"user","content":"test"}]}'

# Stop tcpdump (Ctrl+C), analyze with Wireshark
wireshark /tmp/mtls_handshake.pcap
```

**Look For**:

- ClientHello: Client initiates handshake
- ServerHello: Server responds
- Certificate: Server sends cert
- **CertificateRequest**: Server requests client cert (mTLS)
- Certificate: Client sends worker.crt
- **CertificateVerify**: Client proves ownership of private key
- **Alert**: Handshake failure messages (bad_certificate, unknown_ca, etc.)

**Success Criteria**: Identify exact TLS alert or error message

### Step 6: Compare Working vs Broken Connection

**Why**: Isolate what's different between direct Ollama (works) and orchestrator (fails)

```bash
# Working: Direct Ollama (no TLS)
curl http://localhost:11434/api/generate -d '{
  "model": "qwen2.5-coder-cline",
  "prompt": "test"
}'

# Broken: API → Orchestrator (mTLS)
curl http://localhost:8100/v1/chat/completions -d '{
  "model": "llmd-coding",
  "messages": [{"role":"user","content":"test"}]
}'
```

**Comparison**:

- Ollama: HTTP, no authentication, port 11434
- Orchestrator: gRPC, mTLS, port 9000
- **Key Difference**: mTLS requirement is the ONLY variable

### Step 7: Test Without mTLS (Temporary)

**Why**: Confirm TLS is the issue, not gRPC or application logic

```bash
# Edit cmd/orchestrator/main.go (temporarily)
# Change line 237:
#   ClientAuth:   tls.RequireAndVerifyClientCert,
# To:
#   ClientAuth:   tls.NoClientCert,

# Rebuild and test
./scripts/quickstart.sh --force-build
./scripts/fix_stack.sh

# Test inference
curl http://localhost:8100/v1/chat/completions -d '{
  "model":"llmd-coding",
  "messages":[{"role":"user","content":"test"}]
}'

# If this works: Confirms client cert validation is failing
# If this still fails: Deeper issue (server cert, network, etc.)
```

**Success Criteria**: Inference works without mTLS → confirms client cert issue

### Step 8: Regenerate Certificates (Last Resort)

**Why**: Certificates may have subtle corruption or config errors

```bash
# Backup existing certs
mkdir certs_backup
cp certs/* certs_backup/

# Regenerate with setup script
./scripts/setup_tls.sh

# Restart stack
./scripts/fix_stack.sh

# Test
curl http://localhost:8100/v1/chat/completions -d '{
  "model":"llmd-coding",
  "messages":[{"role":"user","content":"test"}]
}'
```

**Success Criteria**: New certs resolve handshake failure

## Common Root Causes

### 1. Certificate Expiry

**Symptoms**: Silent handshake failure, no specific errors

**Fix**: Regenerate certificates with longer validity

```bash
# Check expiry
openssl x509 -in certs/worker.crt -noout -enddate

# Regenerate if expired
./scripts/setup_tls.sh
```

### 2. Missing ExtKeyUsage

**Symptoms**: `bad_certificate` TLS alert

**Fix**: Ensure certs have correct ExtKeyUsage

- Client cert: `TLS Web Client Authentication` (clientAuth)
- Server cert: `TLS Web Server Authentication` (serverAuth)

```bash
# Verify
openssl x509 -in certs/worker.crt -text -noout | grep -A 5 "Extended Key Usage"
```

### 3. CA Mismatch

**Symptoms**: `unknown_ca` TLS alert

**Fix**: Ensure both certs signed by same CA

```bash
# Verify CA
openssl x509 -in certs/worker.crt -noout -issuer
openssl x509 -in certs/orchestrator.crt -noout -issuer
# Both should show: issuer=CN = fluxibri-local-CA
```

### 4. ServerName Mismatch

**Symptoms**: `bad_certificate` or `certificate_unknown` alert

**Fix**: Ensure ServerName matches cert CN or SAN

```bash
# Check API server's ServerName config
docker logs fluxibri-api_server-1 | grep "ServerName"
# Should show: ServerName=orchestrator

# Check orchestrator cert DNS names
openssl x509 -in certs/orchestrator.crt -text -noout | grep "DNS:"
# Should include: DNS:orchestrator
```

### 5. TLS Version Mismatch

**Symptoms**: Handshake fails at version negotiation

**Fix**: Ensure both use compatible TLS versions

```go
// In orchestrator/api_server TLS config
MinVersion: tls.VersionTLS12,  // Or TLS13
MaxVersion: tls.VersionTLS13,
```

## Workaround (Current)

While debugging, use **direct Ollama API**:

```bash
# API endpoint (no authentication)
curl http://localhost:11434/api/generate -d '{
  "model": "qwen2.5-coder-cline",
  "prompt": "Write a Python factorial function",
  "stream": false
}' | jq -r '.response'
```

**Advantages**:

- ✅ Works perfectly (tested, generates code)
- ✅ No TLS/authentication overhead
- ✅ Direct access to model

**Disadvantages**:

- ❌ Bypasses orchestrator (no energy tracking, no cascade)
- ❌ Manual model selection (no tier-based routing)
- ❌ No Warp-Core integration (no context compression)

## Success Criteria

Fix is complete when:

1. **Stack starts reliably**: `./scripts/fix_stack.sh` → all services healthy ✅
2. **API health check works**: `curl http://localhost:8100/v1/models` → returns 6 models ✅
3. **mTLS connection succeeds**: No EOF errors in API server logs
4. **Inference request works**: API → orchestrator → Ollama → response
5. **End-to-end test passes**: Cline can use Fluxibri for code generation

## References

- **Session Summary**: `STACK_FIX_SUMMARY.md`
- **Emergency Fix Script**: `scripts/fix_stack.sh`
- **TLS Setup Script**: `scripts/setup_tls.sh`
- **Orchestrator Code**: `cmd/orchestrator/main.go:215-241` (TLS config)
- **API Server Code**: `cmd/api_server/main.go:280-293` (gRPC client)
- **TLS Utilities**: `pkg/grpcutil/credentials.go` (credential loading)
- **CHANGELOG**: `CHANGELOG.md` (INVESTIGATION: mTLS Handshake Failure)

## Next Steps for Debugging Session

1. **Quick wins** (5 minutes):
   - Check certificate expiry dates
   - Verify certificate chain with openssl
   - Enable `GRPC_VERBOSITY=DEBUG` logging

2. **Deep investigation** (30 minutes):
   - Test TLS connection with openssl s_client
   - Capture handshake with tcpdump/Wireshark
   - Analyze TLS alert messages

3. **Fixes** (variable time):
   - Based on findings: regenerate certs, adjust TLS config, fix ServerName, etc.
   - Test end-to-end inference
   - Document solution in CHANGELOG
   - Update AGENTS.md with lessons learned

## Notes

- **All services running**: Stack is healthy, only gRPC mTLS link is broken
- **Direct Ollama works**: Backend infrastructure is fine
- **Certificates look correct**: Structure/fields are valid on inspection
- **Silent failure pattern**: EOF suggests orchestrator rejects handshake without logging why
- **No firewall issues**: Services on same Docker network, can reach each other
- **Insecure mode failed**: `WORKER_INSECURE=1` made things worse (removed)

The EOF during handshake is the ONLY remaining blocker for Cline integration.
