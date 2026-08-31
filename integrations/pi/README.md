# Local Pi runtime assets

These files define the tracked, secret-free contract for the native Pi and llama.cpp workstation path. `models.json` contains exactly one non-secret provider-availability marker, `apiKey: "local"`; it is not a credential and is valid only for the local loopback provider. These source assets do not install packages, download a model, start a process, or claim a successful runtime verification.

## Trust paths

`pi-local` is the trusted host path. Pi and the deliberately configured seven built-in tools run with the invoking user's host permissions, while `defaultProjectTrust: ask` gates project-local Pi resources. Its tracked launcher forces the loopback provider/model only after the router lifecycle has converged. The Task 5 source contract requires the verified committed local/safe catalog-pair gate before any service or Pi invocation. Immediately before `systemctl --user start`, and again before invoking Pi after that start, it verifies the managed runtime-file, user-unit, and llama-launcher ledgers; `UnitPath`, `LoadState`, `FragmentPath`, and `DropInPaths`; and the exact typed D-Bus `ExecStart` argv, environment/path arrays, lifecycle/resource, hardening, syscall-filter, output, and `PrivateDevices=no` values. This two-observation check does not claim atomicity against a malicious same-UID user-manager mutation. Source presence is not host-installation evidence: use this path only after reviewing the repository and explicitly installing the service and runtime environment.

`pi-safe` is the untrusted-project path. Its settings keep `defaultProjectTrust: never` and packages, extensions, themes, and skills empty. The public Phase-A launcher accepts no user arguments and does not invoke Pi before Task 12 produces a complete external activation receipt for the pinned Gondolin release. Receipt and passed report are each exactly one JSON object with semantically valid UTC RFC3339 timestamps; a failed release-tree traversal is also fail closed. Until then it must fail closed; there is no host-execution fallback.

## Loopback API and launcher environment

llama.cpp is reachable only through the loopback API at `http://127.0.0.1:8080`. Every router request uses `curl --noproxy '*'`, so an inherited proxy configuration cannot redirect that loopback lifecycle. After it has succeeded, `pi-local` exports:

```text
LLAMA_BASE_URL=http://127.0.0.1:8080
PI_OFFLINE=1
PI_TELEMETRY=0
PI_CODING_AGENT_DIR=$HOME/.pi/agent
```

The tracked Env example contains runtime knobs, not filesystem locations or credentials. During installation, the operations layer derives Fluxibri state from `${XDG_CONFIG_HOME:-$HOME/.config}`, `${XDG_DATA_HOME:-$HOME/.local/share}`, and `${XDG_CACHE_HOME:-$HOME/.cache}` and records canonical roots in the sanitized runtime environment. It creates and verifies the cache root privately before publishing the service, which grants only that root write access while data and state remain read-only. `fluxibri-local-llama` consumes only those bound roots and never re-derives `HOME` or `XDG_*` at launch. `pi-local` separately validates canonical `$HOME` only to locate its upstream-compatible agent directory and rejects inherited agent-directory overrides.

## Pins, profiles, and verification

`runtime.lock.json` pins Pi, the source-matched Gondolin example and package, the ARM64 guest, llama.cpp, and the GGUF artifact by immutable versions, commits, sizes, and digests. npm installation must retain `--ignore-scripts`.

`pi-agent-profiles.json` keeps `stable` as the 16K profile. `extended` is typed but disabled until it passes the same memory and load checks. `integrations/pi/models.json` is the tracked static first-start catalog: it declares exactly one `llama.cpp` provider at the loopback `/v1` endpoint and exactly `Qwen3.8-27B-UD-Q4_K_M`. Its literal `apiKey: "local"` is a Pi provider-availability requirement, never a reusable secret. Task 4 deliberately validates only this source asset; the Task 5 installer builds the local and safe host copies in a private staging directory and publishes a sealed `prepared` pair before its committed marker, so no partial catalog is launchable. A sealed prepared pair blocks launch until its current source and ownership evidence validate. Changing the tracked catalog while a committed pair exists also fails closed rather than replacing it automatically; a controlled catalog upgrade/recovery contract remains future work.

Run the static gate with:

```bash
bash scripts/checks/check-local-pi-assets.sh
```

The checker proves tracked-file consistency only. Runtime smokes are pending, and `verifiedAt` remains unset until the actual Pi, llama.cpp, model, and isolation checks complete on the target host.
