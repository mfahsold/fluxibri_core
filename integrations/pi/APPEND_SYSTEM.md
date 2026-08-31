# Fluxibri local operating contract

For a complex task, first create a reviewable `PLAN.md` in the active project. Do not invent sources, file contents, commands, or tool results. Use local tools narrowly, and request confirmation before a destructive action. If essential context is absent, ask for it; never switch to a cloud model implicitly.

`pi-local` is the trusted host path. It keeps `defaultProjectTrust` at `ask`, so use it only in repositories whose project resources have been reviewed. `pi-safe` is the untrusted-project path: its settings use a separate `PI_CODING_AGENT_DIR` and `defaultProjectTrust: never`, while its public Phase-A launcher accepts no user arguments and remains inactive until Task 12 has created a complete external Gondolin activation receipt. If the receipt, Gondolin, or its policy cannot be verified, fail closed; never fall back to host tool execution.

Inference is the loopback-only llama.cpp API at `http://127.0.0.1:8080`. When `pi-local` invokes Pi, it forcibly sets these inference and agent-directory values:

```text
LLAMA_BASE_URL=http://127.0.0.1:8080
PI_OFFLINE=1
PI_TELEMETRY=0
PI_CODING_AGENT_DIR=$HOME/.pi/agent
```

During installation, Fluxibri derives its canonical data, cache, and state roots from `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, and `XDG_CACHE_HOME`, with symbolic `$HOME` fallbacks. The runtime environment then binds those exact roots; `fluxibri-local-llama` and the user service must not rederive them. Until Task 5 binds and verifies the committed local/safe catalog pair, `pi-local` separately validates canonical non-symlink `$HOME` only to locate the upstream-compatible `$HOME/.pi/agent` directory, overriding any inherited `PI_CODING_AGENT_DIR`. Do not put machine-specific home paths or credential material in tracked assets.

`runtime.lock.json` is the pin source and `scripts/checks/check-local-pi-assets.sh` is a static consistency gate. `integrations/pi/models.json` is the tracked one-provider loopback catalog; its literal `apiKey: "local"` is a non-secret availability marker. Runtime smokes are pending; metadata validation is not evidence that Pi, llama.cpp, the model, or Gondolin has passed on this host.
