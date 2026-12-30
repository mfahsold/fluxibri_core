# Fluxibri Agent Guidelines

Fluxibri is a solar-powered inference layer for dynamic local model systems.
Powergate routes requests to configured workers on heterogeneous hardware.
Fluxibri Voice composes separate speech recognition, language, and speech
synthesis stages. The workstation can coordinate these stages and run its own
model worker. The household clients are the reference deployment.
Read [docs/vision.md](docs/vision.md) and [docs/decisions.md](docs/decisions.md)
before changing the system.

## Shape

- `rust-gate/` (`fluxibri-gate`) is the single Powergate decision authority on
  loopback `:8091`. It owns serving (`--production`), isolated drills
  (`--experimental` on a non-8091 loopback port), config validation
  (`--check --json --env-only`), and direct Lean 4 parity evaluation
  (`--eval-policy`, `--eval-fleet`). The workstation LaunchAgent runs
  `fluxibri-gate --production`.
- `fluxibri/network_profile.py` owns host URL substitution and thin
  `fluxibri/gate_config.py` delegates env validation to `fluxibri-gate`.
  `bridges/energy-exporter-rust/` (`fluxibri-energy-exporter`) is the single
  bare-metal `/energy` v2 renewable-grid exporter outside `rust-gate/`.
- `harness/` holds ask, memory and the solar scheduler; it calls, never overrides.
- `workers/` holds replaceable model services; `bridges/` holds external seams.
- `deploy/hosts/` describes machines, not application logic; `deploy/harness/` describes harness wiring.
- `voice/` holds the active Fluxibri Voice ASR → brain → TTS runtime and
  its native audio client. Optional local CPU turn detection
  (`voice/turn_worker_process.py`, supporting `smart_turn_v3` and `atd_nano`)
  runs as an isolated workstation sidecar behind the local voice audio socket
  (default `"dsp"`, fail-closed; Powergate and Pi 5 room audio stay unchanged;
  zero new network ports). `archive/` holds the retired Haru end-to-end
  model and its upstream `haru`, `haru_mlx` and `haru_vllm` implementations;
  nothing in the productive path may import or start them. The default voice persona is
  configured separately in `prompts/personas/default.txt`. `fluxibri voice` is the direct voice entry
  point; `fluxibri talk` is a compatibility alias.
- `fluxibri` opens the voice-first terminal menu. The TUI is a client, not an
  integration requirement: keep OpenAI, energy, worker, harness and ACP
  contracts usable without it, and keep host adaptation below those
  contracts. Managed voice sessions are owned by `fluxibri-sessiond`; Powergate
  alone decides grants. The menu-bar frontend uses the same local API.
- Project documentation and fixed display text use English. Python product
  strings and the default persona's German spoken messages live in
  `fluxibri/ui_strings.py`. The native clients use English labels.
  `scripts/check_strings.py` checks display text. What a model reads
  (tool answers, prompts) stays in the household language. Update the docs
  with the code and add a record to `docs/decisions.md` for a shape change.

## Operating model

- **One authority.** Powergate owns admission, capacity and routing. The
  harness owns its queue and tools; the session service owns durable
  conversations and voice leases; workers own their local runtimes and
  hardware. Do not duplicate another owner's decision in a client, worker or
  deployment script.
- **Contracts before implementations.** OpenAI HTTP, the JSON energy
  contracts, worker health/model endpoints, the session socket API and ACP
  are integration seams. Host adaptation and model names stay behind them.
  Keep clients usable without the TUI or menu-bar app.
- **Fail closed, degrade explicitly.** Missing, stale or invalid telemetry,
  unknown draw, exhausted budgets and unavailable capacity produce a concrete
  refusal or bounded retry guidance. Never substitute a cloud route, a silent
  model downgrade or a guessed default. Optional experiments stay off by
  default and must fall back safely; graduating any optional neural turn
  detector from opt-in experiment to default requires passing the offline
  German qualification gate (`scripts/bench_turn_detection.py`).
- **Local and privacy-preserving.** Models, sessions, notes and audio stay on
  the installation unless a user explicitly invokes a web tool. Keep
  credentials, operator data and live inventories out of Git and out of
  diagnostics. Do not print or pass secrets in command arguments, logs or chat;
  use the app or OS privacy prompt and rotate any credential that was exposed.
- **Single Rust Powergate authority.** `rust-gate/` is the sole Powergate
  implementation and production authority on loopback `:8091` (legacy Python
  `powergate/` is retired). Keep `--experimental` isolated on a non-8091
  loopback port for drills, verify policy and fleet dispatch directly against
  `fluxibri-gate` (`--eval-policy`, `--eval-fleet`, `tests/gate_fixture.py`),
  and roll back via git revert to the last known-good revision or pinned
  release binary.

## Development strategy

1. **Start with the contract and the risk.** Read `docs/vision.md`,
   `docs/prd.md`, `docs/architecture.md`, `docs/operations.md` and
   `docs/decisions.md`. Identify the owning process, state transition, failure
   mode and observable outcome before changing code. A change to a port,
   contract, runtime, authority or deployment shape needs a dated decision
   record; small fixes need a focused test.
2. **Build vertical slices.** Prefer one complete behavior (config → decision →
   HTTP/CLI → failure path → documentation) over broad scaffolding. Keep pure
   policy/parsing code free of I/O and clocks, and inject time/transport at
   boundaries so parity and failure tests are deterministic.
3. **Prove contract and failure behavior.** Verify `rust-gate/` golden cases
   and Lean 4 direct checks (`--eval-policy`, `--eval-fleet`) for policy,
   telemetry, config, routing, fleet scheduling, and leases. Inject expected
   failures at the nearest suite: stale signal, backend timeout, malformed
   input, missing model, disconnected lease, failed save. Assert the client
   outcome, persisted state, and retry path, not only a status code.
4. **Measure claims on the named host and pack.** Separate warm from cold-start
   timings and simulated from real-plant power. Record host, model/quantization,
   supply mode, request workload and concurrency. On a 16 GB workstation do not
   benchmark or run two large resident local workers together (for example
   Gemma 12B MLX plus a 9B GGUF): unload one first and account for the memory
   ceiling. State evidence gaps instead of inferring throughput, energy or
   NPU execution from an HTTP 200.
5. **Use temporary modes cleanly.** `make dev-on` and `make dev-off` are for
   tests and benchmarks only. Check `make dev-status`; restore production mode
   with `make dev-off` after the run and verify `POWERGATE_MODE=on` on the
   configured gate. Never leave a development override or stale marker behind.
6. **Keep documentation current.** Update the relevant docs in the same change:
   architecture for boundaries/flows, operations for runbooks/recovery,
   models for measurements, PRD for acceptance, vision for direction, decisions
   for shape changes and CHANGELOG for user-visible behavior. Archive superseded
   working papers under `archive/working-papers/` instead of letting stale
   claims sit in `docs/`.
7. **Treat model files as operator artifacts.** Never commit weights, caches,
   tokens or live inventories. Keep active, legacy and experimental packs
   documented in an ignored local inventory before deleting anything; retain
   packs other measurements may need and delete only disposable logs, stale
   download locks or clearly temporary files. Keep the tracked
   `models/README.md` generic.
8. **Release and roll back deliberately.** Commit/push the verified revision,
   roll out with the host profile, confirm readiness and installed revision,
   then run `make doctor` and live smoke tests. Roll back by deploying the last
   known-good revision; do not hand-edit deployed service units. Report every
   unreachable host and any pre-existing dirty operator state left untouched.

## Teams

A task with several independent pieces is a team; a task with one piece is
not. The harness decides: it starts a team when the request names two or
more files, and refuses one file as a single agent's job.

```bash
python3 -m harness.swarm run --goal "<task>" --folder . --budget 1800
```

The coordinator plans the run, the members take one file each in their own
worktree, and a verifier signs the result off. When the pieces share a
file or an interface, work alone — two members would fight over the same
lines, and one agent is the cheaper answer.

The gate stays the routing authority in a team as well: every member sends
the `fleet` alias and Powergate picks the worker. A member never names a
model.

## Rules

1. The single Rust Powergate (`rust-gate/`) keeps its crates locked in
   `Cargo.lock`, builds with `cargo --locked`, stays loopback-only, and
   contains no cloud or model-runtime SDKs. Never duplicate Powergate policy or
   routing in Python; a feature that needs public-web fetching or another
   library belongs outside `rust-gate/` behind the gate contract (for example
   `bridges/energy-exporter-rust/`).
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
10. Catch expected failures around the operation that can fail. A handler
    at an RPC, process, or worker boundary may catch unexpected failures to
    contain them and preserve the cause in local diagnostics. Confirm saves,
    tool effects, and lease changes with the owning service before reporting
    success. Use existing error codes and states where they fit.

## Operational safety

- Back up the operator env/marker before temporary changes and never overwrite
  unrelated dirty files in another checkout. Preserve existing
  `~/.fluxibri/powergate.env`, `config.json` and household data on install.
- Shared processes and hardware need a drain step. On the T14s, stop both NPU
  units before stopping the shared `cdsprpcd` or resetting `remoteproc`; on the
  Mac, stop/unload an on-demand backend before replacing a wrapper so no orphan
  worker keeps memory or a port. Check the process/port before concluding a
  restart worked.
- Keep diagnostics bounded and secret-free. Gate logs record decisions,
  counts, statuses and fingerprints, never prompts, credentials or live
  sessions. Use explicit error types/codes and `Retry-After`; confirm lease
  release and writes with the owning service.
- Voice barge-in cancellation (`INTERRUPT 0x05`) may abort TTS playback or
  brain generation, **never** mid-write during durable tool execution
  (`note_write`, `work_checkpoint`). Optional neural turn-detector weights are
  staged offline with SHA-256 verification (`HF_HUB_OFFLINE=1`) and are never
  auto-downloaded.
- Treat public-repository hygiene as a functional requirement: no LAN
  addresses, host keys, user paths, household telemetry, live model
  inventories, or local env files in Git. `.gitignore`/`.gitattributes` and
  `scripts/check_strings.py` are part of the review.

## Verification

```bash
make verify-local     # Rust gate & exporter, harness/tool, session/config,
                      # ACP, theme, strings, links, and ports
make verify-rust      # Rust Powergate, on-demand proxy, and energy exporter tests
make verify-voice     # voice runtime tests and imports
make verify           # verify-local + voice checks, on the Mac
make doctor-dev       # isolated runtime, simulated plant and real Rust gate
make doctor           # live installation and configured worker health
```

Run `make verify` before committing and `make doctor-dev` before pushing
source. On a non-Mac host use `make verify-local` in place of `make verify`.
Create `voice/.venv` with `make setup-voice`. Run live `make doctor` and
the target readiness checks for a rollout. Report each unreachable target
and verify the installed revision on each updated target.

When changing a failure path, inject the failure in the nearest existing
test suite. Verify the client outcome, persisted state and retry behavior
where applicable. Review changed code for unused or undefined names and
check which inputs can reach file, command and network operations.
[Research on AI-generated technical debt](https://arxiv.org/html/2603.28592v3#S6.SS1)

Run routine verification and model comparisons locally. GitHub Actions
publishes Pages when site sources change. Use a clean local macOS VM for
installation checks when available. The hosted macOS release check runs
only by manual dispatch.

## Definition of done

- [ ] The owning process and failure semantics are unchanged or recorded in
  `docs/decisions.md`.
- [ ] Focused tests (including a failure path when one exists) and the
  applicable parity checks pass.
- [ ] Docs, runbook, PRD/vision and changelog match the behavior; stale papers
  are archived rather than left as guidance.
- [ ] No secrets, operator inventories, model weights or local paths entered
  Git; `git diff --check` is clean.
- [ ] Temporary modes are restored (`make dev-off`, services healthy), model
  directories are inventoried, and rollout stamps match the verified commit.
- [ ] Performance/energy claims name host, pack, workload, concurrency, warm or
  cold state and power source; unmeasured claims are marked open.
