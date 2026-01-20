---
title: "TLS Documentation Hub"
summary: "Central index for all TLS/mTLS documentation"
updated: 2026-01-20
---

# TLS Documentation Hub

This hub links to all TLS-related documentation. There are two distinct TLS systems in Fluxibri:

1. **Internal mTLS** - gRPC communication between orchestrator, workers, and retriever
2. **Ingress TLS** - HTTPS endpoints via Traefik ingress controller

---

## Quick Decision Guide

| I need to... | Go to |
|--------------|-------|
| Set up HTTPS for web endpoints | [Traefik TLS Certificate Setup](../dev/Traefik_TLS_Certificate_Setup.md) |
| Troubleshoot internal service connections | [TLS Troubleshooting Guide](../guides/TLS_Troubleshooting_Guide.md) |
| Check certificate roles and env vars | [TLS Quick Reference](../guides/TLS_Quick_Reference.md) |
| Manage Traefik TLS operationally | [Traefik TLS Quick Reference](../../3_reference/Traefik_TLS_Quick_Reference.md) |
| Debug complex TLS configuration issues | [TLS Configuration Architecture](../troubleshooting/TLS_Configuration_Architecture.md) |
| Debug mTLS handshake failures | [mTLS Handshake Debugging](../troubleshooting/mTLS_Handshake_Debugging.md) |
| Understand security model | [Security Model](../../4_explanation/Security_Model.md) |

---

## Internal mTLS (gRPC Services)

For secure communication between orchestrator, workers, retriever, and embedding server.

### Quick Reference
- **[TLS Quick Reference Card](../guides/TLS_Quick_Reference.md)** - Certificate roles, environment variables, quick diagnostics

### Troubleshooting
- **[TLS Troubleshooting Guide](../guides/TLS_Troubleshooting_Guide.md)** - Common symptoms and fixes, verification commands
- **[TLS Configuration Architecture](../troubleshooting/TLS_Configuration_Architecture.md)** - Deep dive into config flow, root cause analysis
- **[mTLS Handshake Debugging](../troubleshooting/mTLS_Handshake_Debugging.md)** - Detailed handshake debugging

### Key Files
- Certificate generation: `scripts/ops/setup_tls.sh`
- gRPC credentials: `pkg/grpcutil/credentials.go`
- Certificates: `certs/` directory

---

## Ingress TLS (Traefik/HTTPS)

For HTTPS endpoints exposed to users (web UI, APIs).

### Setup
- **[Traefik TLS Certificate Setup](../dev/Traefik_TLS_Certificate_Setup.md)** - Initial certificate generation and deployment

### Operations
- **[Traefik TLS Quick Reference](../../3_reference/Traefik_TLS_Quick_Reference.md)** - Operational commands, renewal, troubleshooting

### Key Files
- Wildcard certificate: `certs/fluxibri-wildcard.crt`
- Kubernetes secret: `fluxibri-wildcard-tls` (in default, search namespaces)
- Ingress configs: `deploy/k3s/apps/*/ingress-*.yaml`

---

## Security Overview

- **[Security Model](../../4_explanation/Security_Model.md)** - Overall security architecture
- **[Security Best Practices](../guides/Security_Best_Practices.md)** - Operational security guidelines

---

## Common Patterns

### Disable TLS for Development
```bash
# In .env.local or .env.runtime
GRPC_INSECURE=1
# Comment out all TLS_*, GRPC_CERT_*, GRPC_KEY_*, CA_* variables
```

### Enable mTLS for Production
```yaml
environment:
  GRPC_CERT_FILE: "/app/certs/server.crt"
  GRPC_KEY_FILE: "/app/certs/server.key"
  GRPC_CA_FILE: "/app/certs/ca.crt"
  TLS_CERT: "/app/certs/client.crt"  # For client connections
  TLS_KEY: "/app/certs/client.key"
```

### Test TLS Handshake
```bash
# Internal mTLS
openssl s_client -connect localhost:9001 \
  -CAfile certs/ca.crt \
  -cert certs/worker.crt \
  -key certs/worker.key

# Traefik HTTPS
curl -k https://your-service.fluxibri.lan/
```

---

*Last updated: 2026-01-20*
