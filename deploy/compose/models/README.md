# Models for the Compose compatibility profile

This directory is a bind-mount input for the temporary Compose llama-box. The
manifest currently expects:

```text
qwen2.5-3b-instruct-q4_k_m.gguf
```

Qwen2.5-3B is a compatibility artifact for legacy application smokes. It is
not the canonical local quality model, and this document does not make a
freshness, digest, or runtime-verification claim for it.

The native workstation contract is
[`integrations/pi/runtime.lock.json`](../../../integrations/pi/runtime.lock.json).
It pins the selected model, repository revision, filename, size, SHA-256, and
llama.cpp commit. Use `scripts/ops/local-pi.sh` for that runtime; Pi does not read
this Compose model directory.

Do not make an ad-hoc filename change in `docker-compose.yml`. If an application
smoke must use another compatibility model, update the manifest, documentation,
and verification evidence together in a reviewed change. Do not commit GGUF
artifacts to Git.
