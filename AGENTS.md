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
- `rust-gate/` is the experimental incremental Rust Powergate port tested
  against Python contracts; Python `powergate/` remains the production
  authority until full contract, failure and interoperability parity is proven.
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
  alone decides grants. The menu-bar frontend uses the same local API.
- Project documentation and fixed display text use English. Python product
  strings and the default persona's German spoken messages live in
  `fluxibri/ui_strings.py`. The native clients use English labels.
  `scripts/check_strings.py` checks display text. What a model reads
  (tool answers, prompts) stays in the household language. Update the docs
  with the code and add a record to `docs/decisions.md` for a shape change.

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

1. `powergate/` stays dependency-free and stdlib-only: it is the piece a
   household must be able to read and audit, and it must run before
   anything is installed. A feature that needs a library belongs elsewhere,
   behind the gate contract. This rule is about the decision authority, not
   about the fleet: a worker or bridge may bring its own toolchain as long
   as it speaks the channel contract and starts from `deploy/` (see the
   decision on distributed MoE workers, 2026-12-11).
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

## Verification

```bash
make verify-local     # gate, harness/tool, session/config, ACP, Rust gate
                      # parity tests, strings, links and anchors
make verify-rust      # experimental Rust gate unit and Python parity tests
make verify-voice     # voice runtime tests and imports
make verify           # both, on the Mac
make doctor-dev       # isolated runtime, simulated plant and fixture worker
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
