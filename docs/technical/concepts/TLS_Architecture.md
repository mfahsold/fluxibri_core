---
title: TLS Architecture
summary: Secure connections among the hummingbird services using TLS and optional mTLS.
updated: 2025-07-01
---

# TLS Architecture

The colony guards its nectar behind shimmering wings. Every gRPC call can fly through an encrypted tunnel so no outsider steals a drop.

Below is a simplified view of how certificates secure each path:

```
                +---------------+
                |   Clients     |
                +---------------+
                        |
                        |  TLS (optionally mTLS)
                        v
             +----------------------+
             |    Orchestrator      |
             +----------------------+
               |          |
   TLS/mTLS    |          |  TLS/mTLS
               v          v
        +-----------+  +-----------+
        | Retriever |  |  Workers  |
        +-----------+  +-----------+
```

- **Orchestrator**: run with `--tls-cert`, `--tls-key` and optionally `--client-ca`.
- **Retriever and Workers**: start with their own certificate via `--tls-cert` and `--tls-key`.
- Use `scripts/ops/setup_tls.sh` to generate self-signed certs for quick tests.

Certificates signed by a private CA ensure that only trusted nodes join the cluster. Distribute the CA certificate to every service when enabling mutual TLS.

## Takeaway

A small effort in certificate management gives our hummingbirds a sturdy, encrypted nest for their conversations.
