# Local Pi runtime assets

These files define the tracked, credential-free contract for the native Pi and llama.cpp workstation path. They do not install packages, download a model, start a process, or claim a successful runtime verification.

## Trust paths

`pi-local` is the trusted host path. Pi and the deliberately configured seven built-in tools run with the invoking user's host permissions, while `defaultProjectTrust: ask` gates project-local Pi resources. Use this path only after reviewing the repository.

`pi-safe` is the untrusted-project path. Its launcher derives a separate, initially empty `PI_CODING_AGENT_DIR`, uses `defaultProjectTrust: never`, and passes `--no-approve --no-extensions`. It then loads only the pinned Gondolin router explicitly. Packages, extensions, themes, and skills stay empty in the safe settings. Gondolin routes the same deliberately configured seven-tool set into its guest with network disabled and an empty HTTP allowlist. A guest or policy failure must fail closed; there is no host-execution fallback.

## Loopback API and launcher environment

llama.cpp is reachable only through the loopback API at `http://127.0.0.1:8080`. Both launchers export:

```text
LLAMA_BASE_URL=http://127.0.0.1:8080
PI_OFFLINE=1
PI_TELEMETRY=0
```

The tracked Env example contains runtime knobs, not filesystem locations or credentials. The operations layer later derives Fluxibri state from `${XDG_CONFIG_HOME:-$HOME/.config}`, `${XDG_DATA_HOME:-$HOME/.local/share}`, and `${XDG_CACHE_HOME:-$HOME/.cache}` without writing those paths into the Env example.

## Pins, profiles, and verification

`runtime.lock.json` pins Pi, the source-matched Gondolin example and package, the ARM64 guest, llama.cpp, and the GGUF artifact by immutable versions, commits, sizes, and digests. npm installation must retain `--ignore-scripts`.

`pi-agent-profiles.json` keeps `stable` as the 16K profile. `extended` is typed but disabled until it passes the same memory and load checks. The Pi settings use upstream fields only; no custom provider is declared before `/props` and `pi --list-models` demonstrate a need.

Run the static gate with:

```bash
bash scripts/checks/check-local-pi-assets.sh
```

The checker proves tracked-file consistency only. Runtime smokes are pending, and `verifiedAt` remains unset until the actual Pi, llama.cpp, model, and isolation checks complete on the target host.
