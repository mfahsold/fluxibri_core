# Fluxibri local operating contract

For a complex task, first create a reviewable `PLAN.md` in the active project. Do not invent sources, file contents, commands, or tool results. Use local tools narrowly, and request confirmation before a destructive action. If essential context is absent, ask for it; never switch to a cloud model implicitly.

`pi-local` is the trusted host path. It keeps `defaultProjectTrust` at `ask`, so use it only in repositories whose project resources have been reviewed. `pi-safe` is the untrusted-project path: its separate `PI_CODING_AGENT_DIR`, `defaultProjectTrust: never`, `--no-approve`, `--no-extensions`, and explicitly loaded Gondolin tool router form one fail-closed boundary. If Gondolin or its policy cannot start, fail closed; never fall back to host tool execution.

Inference is the loopback-only llama.cpp API at `http://127.0.0.1:8080`. Launchers must export exactly:

```text
LLAMA_BASE_URL=http://127.0.0.1:8080
PI_OFFLINE=1
PI_TELEMETRY=0
```

Fluxibri paths are derived at launch from `XDG_CONFIG_HOME`, `XDG_DATA_HOME`, and `XDG_CACHE_HOME`, with symbolic `$HOME` fallbacks. Do not put machine-specific home paths or credential material in tracked assets.

`runtime.lock.json` is the pin source and `scripts/checks/check-local-pi-assets.sh` is a static consistency gate. Runtime smokes are pending; metadata validation is not evidence that Pi, llama.cpp, the model, or Gondolin has passed on this host.
