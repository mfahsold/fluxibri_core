# Fluxibri Agent Guidelines

Fluxibri is a solar-powered inference layer for dynamic local model systems.
Powergate routes requests to configured workers on heterogeneous hardware.
Fluxibri Voice composes separate speech recognition, language, and speech
synthesis stages. The workstation can coordinate these stages and run its own
model worker. The household clients are the reference deployment.
Read [docs/vision.md](docs/vision.md) and [docs/decisions.md](docs/decisions.md)
before changing the system.

## Shape

- `powergate/` is the decision authority. Standard library only, Python 3.9+.
- `harness/` holds ask, memory and the solar scheduler; it calls, never overrides.
- `workers/` holds replaceable model services; `bridges/` holds external seams.
- `deploy/hosts/` describes machines, not application logic; `deploy/harness/` describes harness wiring.
- `voice/` holds the active Fluxibri Voice ASR → brain → TTS runtime and
  its native audio client. `archive/` holds the retired Haru end-to-end
  model and its upstream `haru`, `haru_mlx` and `haru_vllm` implementations;
  nothing in the productive path may import or start them. Günther is only
  the default German persona. `fluxibri voice` is the direct voice entry
  point; `fluxibri talk` is a compatibility alias.
- `fluxibri` opens the voice-first terminal menu. The TUI is a client, not an
  integration requirement: keep OpenAI, energy, worker, harness and ACP
  contracts usable without it, and keep host adaptation below those
  contracts. Managed voice sessions are owned by `fluxibri-sessiond`; Powergate
  alone decides grants. The menu-bar frontend has not migrated to the API yet.
- All project documentation is English. German is allowed for user-facing
  product strings, the Günther persona and test fixtures. Update the docs
  with the code; add a record to `docs/decisions.md` for a shape change.

## Rules

1. No new runtime dependency in `powergate/`. If a feature needs one, it belongs elsewhere.
2. The gate fails closed. Every uncertain signal leads to "no", never to a silent allow.
3. Keep plant thresholds in `policy`, not scattered as literals.
4. Models are artifacts outside Git. Never commit weights or tokens.
5. This is a public repository: publish generic examples and reproducible
   measurements only. Keep real hostnames, LAN addresses, user/home paths,
   household telemetry, live inventories, session logs, and local `.env` files
   out of Git; `.env.local` is operator data even when it contains no secret.
6. Measure before claiming. Numbers in `docs/models.md` carry the host and the pack.
7. No cluster, no control plane, no web UI in this repository. Do not reintroduce them.
8. No hosted fallback (Colab, cloud GPU, API provider). If the sun is gone, the answer is no.
9. Changing a shape — a port, a contract, a runtime — means a record in
   `docs/decisions.md`, not a paragraph in a pull request.

## Verification

```bash
make verify-local     # gate, harness/tool, session/config, ACP tests,
                      # links and anchors
make verify-voice     # voice runtime tests and imports
make verify           # both, on the Mac
make doctor           # is the chain actually up, and what is broken if not
```

`make doctor` is for runtime problems; `make verify` is the gate before a
commit. Both must pass before you push. On a non-Mac host run
`make verify-local`; `voice/.venv` is created with `make setup-voice`.
