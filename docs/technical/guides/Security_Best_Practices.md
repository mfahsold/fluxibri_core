---
title: Security Best Practices
summary: TLS setup, environment management and secret storage.
updated: 2025-07-11
---

# Security Best Practices

A vigilant hummingbird spots every gap before danger takes flight.

## TLS and mTLS Setup

Fluxibri communicates over gRPC. Use TLS certificates to encrypt traffic between services. For local testing the orchestrator accepts plain HTTP, but production deployments should enable TLS with the `--tls-cert` and `--tls-key` flags. To verify clients as well, supply `--client-ca` and turn on mTLS.

For quick local tests run `scripts/ops/setup_tls.sh [dir]` (set `DAYS` to adjust the
validity period). It creates temporary certificates under `dir` (default
`certs/`). Generate a private CA and sign both server and client certificates for
real deployments. Distribute the public certificate to all nodes and keep the
private key secure. The orchestrator and workers then present their certificates
on startup.

## Environment Variable Management

Load configuration from a `.env` file and keep secrets out of version control. The Go CLI reads this file via `config.LoadAll()` using the `godotenv` library, so manual `source .env` commands are rarely needed. Set paths like `SMALL_MODEL_PATH` here so every node uses the same layout. For container builds define variables in the Compose or Kubernetes files instead of hardcoding them.

## Secret Storage

Store API tokens in a secrets vault such as HashiCorp Vault or the Kubernetes secret store. Reference them via environment variables at runtime. Avoid committing credentials to the repository. When running locally you can export them in your shell:

```bash
export HF_TOKEN="your-token"
```

## Takeaway

Secure channels and a clean environment keep our hummingbird stack safe without adding heavy weight.
