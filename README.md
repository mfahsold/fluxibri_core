# Fluxibri

Inference on the power a balcony solar plant actually produces. One gate in
front of the household's local model servers — text requests, vision turns,
voice sessions, across a workstation (MLX), a Jetson Orin (llama.cpp CUDA)
and a Pi 5 (CPU + NPU), plus the Omarchy machine (Ollama as the standing
channel, its model engine occupied only on demand) — and a budget that says
*not now* when the sun is down and the battery is empty.

```text
PV + house + battery ──► /energy JSON ──► powergate ──► model server ──► client
                                             │
                                             └── 503 + Retry-After
```

The gate is the product. The model is replaceable, the client speaks OpenAI,
and the only thing that must be true is that a request never quietly pulls
power from the grid.

## Try it

**Einfache Anleitung (Deutsch, für Nicht-Techniker):**
[docs/anleitung.md](docs/anleitung.md) — zwei Befehle zur Installation
(`bash install.sh`), dann per Sonnensymbol in der Menüleiste oder
`fluxibri "..."` fragen. Keine Web-UI, keine Cloud: eine kleine native
Mac-App und ein Befehl, der von jedem Ordner aus funktioniert.

No dependencies beyond Python 3.9. `make help` lists every target.

```bash
make verify-local                     # gate tests, script tests, ACP tests, links
make up                               # simulated plant + gate on :8091, backgrounded
curl -s localhost:8091/power | python3 -m json.tool
make down
```

For the model path, `make status` shows what is missing and `make setup`
installs it (venv, pinned dependencies, LaunchAgent). Both are described in
[install.md](docs/install.md).

### The gate, without a model

Two terminals: a synthetic plant on `:9100`, the gate reading it on `:8090`.

```bash
# terminal 1
make plant                            # JSON snapshot, half-day curve

# terminal 2, from the repository root
ENERGY_ENDPOINT=http://127.0.0.1:9100/energy python3 powergate/server.py

curl -s localhost:8090/power | python3 -m json.tool
```

`/power` shows what the plant reports, the surplus arithmetic, and the
decision. When the curve dips, a request to `/v1/chat/completions` returns
`503` with `Retry-After` and the same reasoning in the body — that refusal is
the product working. `make powergate` is the same gate with the budget off, for
debugging only.

### The gate in front of a model

`make up` starts plant_sim on :9123 and the gate on :8091 in one step
(`make down` stops them, logs in `.run/`). With the real MLX server on
`:8090`, the same gate fronts it:

```bash
make serve                            # model server on :8090

python3 powergate/server.py --env-file deploy/workstation/powergate.env.example
curl -s localhost:8091/v1/chat/completions -H 'content-type: application/json' \
  -d '{"messages":[{"role":"user","content":"ping"}]}'
```

Against a real plant, point `ENERGY_ENDPOINT` at your exporter
([contract](docs/power-signals.md)); with no endpoint the gate fails closed on
purpose. `make doctor` reports which service answers and what the gate would
decide right now.

For prompts from an editor, register the ACP bridge as a provider:
[docs/harness-acp-bridge.md](docs/harness-acp-bridge.md). It targets `:8090`
by default; with a workstation gate, point `BONSAI_BASE_URL` at `:8091/v1`
and the editor rides through the same decision as everything else. Pi
connects the same way ([docs/harness-contract.md](docs/harness-contract.md)).

### Voice is a session, not a request

A voice conversation asks the gate for a **grant** first, not a completion:

```bash
curl -s -X POST localhost:8091/v1/session \
  -H 'content-type: application/json' -d '{"capability":"voice"}'
```

The answer carries `grant_id`, `seconds_left` and the socket/URL the granted
client talks to — audio never crosses the gate. A grant renews at turn
boundaries and dies with a spoken goodbye when the plant withdraws; there is
exactly one voice slot in the house, and a dead microphone reports itself as
an error, not as silence. The client and the chain that answers it live in
`~/Projects/haru-4b` (`./talk.sh` starts `haru_mlx.chain`: Vosk ear and
tiny-voca mouth on the Pi, brain over the gate; `--native` still selects the
retired end-to-end model), outside this repository on purpose: the gate
meters watts, the voice stack stays swappable. Server-side debugging of
the same socket — no microphone involved, saves the spoken reply as a wav —
is `scripts/voice_probe.py`.

## Repository map

| Path | Purpose |
|---|---|
| `powergate/` | The gate and its policy: read the plant, decide, proxy or refuse |
| `install.sh` | The non-technical installer (macOS): model server, demo plant, gate as LaunchAgents, German output, ends with the doctor's verdict |
| `tasks/` | Queue for the agent loop; `tasks/examples/` shows the shape |
| `deploy/workstation/` | LaunchAgent templates + `powergate.env.example` (the seven-channel household table) |
| `deploy/jetson/` | systemd units and an env template for the Jetson |
| `deploy/pi5/` | systemd units for the Pi 5 (CPU llama.cpp, Axera NPU vision) |
| `deploy/pi/` | Pi provider template: the gate as a model in Pi, the reference harness |
| `deploy/omarchy/` | The Omarchy host: VM recipe, bar widget, upstream PR stack, and the on-demand lease service |
| `scripts/local-llm/` | MLX model server, vision server, the ACP bridge, and a micro tier for the workstation |
| `scripts/setup.py` | `make status` / `make setup`: check and install the workstation path; `make omarchy-lease` adds the optional lease service |
| `app/`, `scripts/build_app.py` | Native menu-bar front end, built with `swiftc`; no Xcode project and no runtime dependency |
| `bin/fluxibri.py` | Installed as `fluxibri`: ask, status, doctor, queue a task, start voice — from any directory |
| `scripts/doctor.py` | `make doctor`: check the whole chain, end with a plain-language verdict |
| `scripts/omarchy_lease.py` | The on-demand lease: occupy the Omarchy engine only while the gate allows a background run |
| `scripts/agent_loop.py` | The ambient scheduler: runs queued tasks as one-shot Pi sessions (or single calls) when `/power` allows, sleeps the `Retry-After` when not |
| `scripts/memory.py` | The harness memory: episodic journal, bi-temporal facts, TF-IDF recall — what survives a context window |
| `scripts/exporter_check.py` | `make check-exporter`: apply the signal contract to a real endpoint |
| `scripts/plant_sim.py` | One simulated household-day (PV curve, clouds, kettle, battery target) on the exporter contract |
| `scripts/fake_plant.py` | The simpler `make plant` snapshot curve for the two-terminal gate demo (`:9100`) |
| `scripts/voice_probe.py` | Drive the voice socket directly (probe + `afplay`), isolating client bugs from server bugs |
| `scripts/install_remote.sh` | `make install-jetson` / `make install-pi`: bundle, unpack, units, probe — the remote path in one command |
| `models/` | Pack layout; weights are gitignored |
| `docs/` | [Vision](docs/vision.md), [Anleitung (Deutsch)](docs/anleitung.md), [install](docs/install.md), [operations](docs/operations.md), [decisions](docs/decisions.md), [architecture](docs/architecture.md), [signals](docs/power-signals.md), [models](docs/models.md), [harness contract](docs/harness-contract.md), [ACP bridge](docs/harness-acp-bridge.md), [licenses](docs/licenses.md) |

## The Omarchy host

[Omarchy](https://omarchy.org) is a supported host shape for this house, with
two entries, both behind the same ledger:

- **standing:** Ollama's loopback endpoint as one more channel (`omarchy`,
  `qwen3:4b`, draw_w estimated) — measured the fastest text channel in the
  house — published host-side through a manual `ssh -L` tunnel (plumbing
  we own; omarchy's own tailnet sharing replaces it for the engine model,
  see [deploy/omarchy](deploy/omarchy/README.md));
- **on demand:** `scripts/omarchy_lease.py` (service: `make omarchy-lease`)
  occupies the machine's own model engine only while `/power` allows a
  background run — boot, `use`/`start` their standard verbs, and on refusal,
  stale energy or an unreachable gate: `stop` + `poweroff`. It holds no
  config of its own and never touches `powergate.env`, and it will not boot
  the guest while the host itself is short on RAM.

Everything learned while building it lives in
[deploy/omarchy/README.md](deploy/omarchy/README.md):

- the headless VM recipe (gpg-verified ISO, cidata seed, two undocumented
  gotchas), reusable for a bare-metal install;
- the bar widget (`deploy/omarchy/plugin-fluxibri/`) that shows the gate's
  verdict in Omarchy's status bar;
- the upstream contribution stack (`deploy/omarchy/contribute/`): the
  CPU-runtime class and the Pi-5 and Jetson measurements their catalog
  currently cannot express, PR text included.

## Acting without being asked

`scripts/agent_loop.py` is the pattern for an agent that acts only on
sunlight: it polls the gate's `/power` as a background job, runs the
oldest queued task (plain JSON files) when the answer is yes, honours
every `Retry-After`, and treats a gate it cannot reach as a "no". The
agentic work above that question belongs to a harness — by default Pi,
started one-shot with the model the gate just named
(`deploy/pi/models.json.example`, [docs/harness-contract.md](docs/harness-contract.md));
`--runner chat` keeps a single-call path for machines without Pi. The
model behind the gate stays swappable (llama.cpp, MLX, tomorrow's pack);
the refusal never is.

```bash
mkdir -p tasks && echo '{"prompt":"Fasse die Notizen von heute zusammen","min_tier":"small"}' > tasks/001.json
make agent FLUXIBRI_URL=http://127.0.0.1:8090
```

To see it work against a whole day without waiting for one:
`make plant-day` (a simulated 24 h in 48 real seconds, deterministic by
seed) with the gate pointed at `:9123/energy`.

## Status

Running as a house installation: the gate fronts seven channels across a
workstation (MLX text and vision), a Jetson Orin Nano (llama.cpp CUDA, rail
metered) and a Pi 5 (CPU llama.cpp, Axera NPU vision, and the reference
harness Pi); voice sessions run through the same gate as a grant, and the
Omarchy machine is occupiable on demand behind the budget. `make doctor`
ends every pass with a plain-language verdict — the German anleitung's
promise: the doctor says what to do. A real exporter for
the plant is not part of this repository — that is one JSON endpoint per
household, see [power-signals.md](docs/power-signals.md); until then
`make plant` / `make up` feed the gate a synthetic day.

Measured numbers — watts, tok/s, tok/J per host and pack — are in
[docs/models.md](docs/models.md). They come from the machines named there,
M2 Pro, Orin Nano Super and Pi 5, not from guesses.

Every component and its license: [docs/licenses.md](docs/licenses.md) —
the gate is AGPL, the models and engines behind it are Apache/MIT and are
reached over open interfaces only.

Earlier incarnations — K3s fleet, Go control plane, an in-house Pi agent
framework, Cognee ingestion — are in the git history only;
[docs/decisions.md](docs/decisions.md) records why they are not coming
back. The harness today is external Pi, connected through its documented
provider configuration — the seam, not a framework, lives here.
