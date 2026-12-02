---
title: "Decisions"
summary: "The choices that shape this repository, and what each one costs"
updated: 2026-12-02
---

# Decisions

Short records, newest first. Each one exists because the alternative was
proposed and rejected; the cost column is the part that gets forgotten.

## 2026-12-02 — The Pi voice uses Vocos big by default

**Decision.** `pi-tts` now runs the tiny-voca-de **v0.1.2 Vocos big**
post-filter after the v0.1.1 ONNX speech model. The filter and both size
variants are release artifacts outside Git, pinned by SHA-256 in
`scripts/install_pi_tts.sh`. `/health` reports the active choice.
`TINY_VOCA_VOCOS=small` is the lower-latency alternative and
`TINY_VOCA_VOCOS=off` restores the plain ONNX path.

**Why.** The filter targets a concrete audible defect in the source-filter
vocoder: regular overtones between 2 and 5 kHz become metallic on small
speakers. On the Pi 5, measured over three German utterances in both voices,
Vocos big's filter stage ran about 24× realtime (small: 96×); a complete
two-sentence LAN request took 0.55 s for 7.36 s of audio. Its release measurements also
show lower word error than small. ASR round trips were exact on our test
utterances, and the upstream watermark detector found the mark in every
filtered clip. The big filter's roughly 0.2–0.45 s per reply is acceptable
for a voice chain that already spends 1.6–2.8 s in the brain; the small
filter's small extra word-error rate is the wrong trade for the house voice.

**Cost.** The Pi worker now imports PyTorch and holds roughly 0.4 GB RSS
instead of 0.1 GB. This reverses the previous "no torch on the serving path"
decision for this specific, optional post-filter; the plain ONNX path still
avoids the import. Vocos is upstream-experimental and has no ONNX export.
The worker applies it once per joined utterance and uses peak scaling rather
than clipping; the service environment is the one switch to go back.

## 2026-12-02 — The Pi voice is pinned to tiny-voca-de 0.1.2 + model 0.1.1

**Decision.** The productive TTS worker runs upstream code tag **v0.1.2**
with the **v0.1.1 ONNX speech model**. The v0.1.2 release adds optional
Vocos post-filters but no new base model, so "latest" is a pair, not one
version string. `scripts/install_pi_tts.sh` pins both and verifies the
published SHA-256 digests before replacing anything. `/health` reports the
pair. The old v0.1.0 model remains only as one local rollback artifact.

**Why.** The Pi was still serving the v0.1.0 graph. Its output was audibly
useful, but a local check found no AI-generated mark; the v0.1.1 graph adds
it inside the model, and v0.1.2's optional post-filter preserves it. A
released model should not be replaced by a mutable `main`: pinning makes the
running voice reproducible and lets an upgrade be measured. The worker also
loads `tiny_voca.text` without executing the package initializer, avoiding an
accidental PyTorch import in a process that only runs ONNX.

**Cost.** The experimental Vocos post-filter stays out of the productive
path: it needs PyTorch, has no ONNX export, and is slower. On the Pi its
quality/latency trade-off is unmeasured, so it is not enabled by default.
The installer needs root on the Pi because it replaces `/opt/voice` artifacts
and restarts the system service; the workstation cannot do that without the
Pi's SSH authorization.

## 2026-12-02 — Haru is archived; the productive voice runtime is `voice/`

**Decision.** The active speech runtime moves from `haru_mlx.guenther` to
`voice.fluxibri_voice`, with `voice/asr_worker_process.py`, `voice/gate.py`
and the native Swift client under `voice/client/`. Haru-4B and the upstream
`haru`, `haru_mlx` and `haru_vllm` implementations move to `archive/` and
become research material. `talk.sh` no longer has a `--native` mode, the
installer no longer installs an end-to-end model package, and the active
package has no Haru import. The only productive speech path is ASR → brain →
TTS. `fluxibri voice` remains the command; `fluxibri talk` remains an alias.

**Why.** The split had already won on measurements: Haru's fused model cost
7.75 GB resident plus swap, starved ASR, and produced frame times far above
the 75 ms target, while the split chain answered in about 2.5 s with no model
bytes on the workstation. Keeping the old runtime importable and launchable
as "fallback" preserved the failure mode that the split was built to remove,
and made every voice change ambiguous. Haru remains valuable as an upstream
model implementation, but not as a second production mode.

**Cost.** Historical decision records below retain their old paths as
history; this record supersedes their fallback language. The archive remains
large and is not tested by the productive suite. The voice CLI is now named
`fluxibri-voice-client`; the old `haru-client` path and any old `haru_mlx.*`
launch commands must be refreshed after install. The archive is for upstream
comparison, not deployment; the Haru PyPI release workflow is archived too
(`archive/release-haru-pypi.yml`).

**Optimization direction.** The remaining chain is where latency and quality
work belongs: bounded ASR work and honest deadlines, a silent tool-decision
round, direct execution of explicit searches, streaming brain output and
sentence-by-sentence TTS. The first optimization pass after the archive
makes local-ASR failures back off for 60 s instead of taxing every turn,
logs local/Pi ASR time separately, and fast-paths the common 24 kHz → 48 kHz
TTS conversion. On this Mac, five seconds of 24 kHz audio took 134.6 ms with
the generic interpolator and 35.1 ms through the verified equivalent fast
path (5-run mean). No small benchmark gain is a claim of general intelligence.

## 2026-12-02 — Fluxibri Voice is a capability, not a persona or model name

**Decision.** The voice runtime and product function are named **Fluxibri
Voice**. **Günther** is the default German-speaking persona, **Haru-4B** is
only the original end-to-end model and its upstream implementation family,
and `haru`, `haru_mlx` and `haru_vllm` remain technical package names. The
direct command is `fluxibri voice`; `fluxibri talk` remains a compatibility
alias. `fluxibri` is the target TUI entry point with voice selected by
default and switching between voice, text, status and tasks.

**Why.** Naming the runtime after a persona hides which layer can be
configured; naming it after Haru falsely implies that the split ASR → brain →
TTS chain is the retired end-to-end model. The product boundary must match
the already split implementation. TUI-first operation must not make other
systems launch or embed a terminal UI: OpenAI HTTP, energy, workers, harness
and ACP contracts stay independent, and Omarchy integration stays below
those contracts as a host adapter.

**Cost.** The runtime move is recorded separately in "Haru is archived; the
productive voice runtime is `voice/`". The unified default-voice TUI is a
declared target, not something the CLI provides today. Documentation must not
claim otherwise.

## 2026-12-02 — Project documentation is English only

**Decision.** README, AGENTS, PRD, architecture, operations, install guides,
changelogs, host documentation and new decision records are written in
English. German remains valid for user-facing product strings, the Günther
persona, voice transcripts and test fixtures. The plain-language guide moves
from `docs/anleitung.md` to `docs/guide.md`.

**Why.** The repository now serves as the contract surface for people and
tools beyond the household. Mixed-language documents made architecture and
operating instructions harder to search, review and integrate. Keeping
product localization is different from keeping the project documentation
bilingual.

**Cost.** Existing German documentation is translated in one broad pass.
Historical record text can be normalized where it is documentation rather
than a literal measurement or user-facing quotation; protocol names, code,
and runtime strings do not change because of a documentation rule.

## 2026-12-02 — One checkout for Fluxibri and Fluxibri Voice

**Decision.** The Haru fork is imported into this repository under
`guenther/`, preserving its complete Git history. The whole household system
now clones, tests and installs from one checkout. `guenther/` contains the
productive MLX voice chain, the native client and the upstream PyTorch/vLLM
implementations; package names and the model identity remain `haru`,
`haru_mlx`, `haru_vllm` and Haru-4B. At that time
`scripts/setup_voice.py` created `guenther/.venv`, `make verify-guenther`
ran the Haru-tree tests, and `fluxibri voice` started `guenther/talk.sh`.
The later archive record moves the live runtime to `voice/` and removes the
productive Haru fallback. The
TUI target is voice-first; it is a client of the open contracts, not a new
integration dependency.

**Why.** Two working copies and an absolute `~/Projects/haru-4b` fallback
made the product look complete while leaving a fresh clone unable to speak.
The earlier separation was useful while the voice chain was changing daily;
after the naming and installer work, keeping the repositories apart would
only preserve a historical accident. A subtree import keeps the upstream
history reviewable instead of copying a flat snapshot.

**Naming correction.** The checkout was unified before the product boundary
was fully corrected. The later record "Fluxibri Voice is a capability, not a
persona or model name" makes Fluxibri Voice the runtime name and Günther the
persona; the historical references to the old product naming are retained
only where they explain the migration.

**Cost.** The checkout is larger and carries the upstream PyTorch, vLLM and
web-client code even though the household runs the MLX chain. Model weights,
voice recordings, virtualenvs and Swift build products remain outside Git.
The old standalone fork is no longer the place to edit; its remote is kept as
an upstream source, not as a second deployment truth.

## 2026-12-02 — Fluxibri is the system, Günther the persona, Haru-4B a model

**Superseded in part.** The later record "Fluxibri Voice is a capability, not a
persona or model name" replaces the product-level voice naming below.

**Decision.** Names follow responsibility, and directory layout follows the
same names. Fluxibri is the product; the Powergate decides; Fluxibri Voice is
the voice interface; Günther is its default German persona; a worker serves
one model; Haru-4B remains the upstream end-to-end model and fallback.
Project documentation is English-only. German remains valid for product
strings, persona content and test fixtures. Core code therefore lives in
`powergate/`, `harness/`, `workers/` and `bridges/`; host profiles live in
`deploy/hosts/`, harness wiring in `deploy/harness/`; the pure decision half
is `powergate/policy.py`. In the Haru fork the live runtime is
`haru_mlx.guenther`, the fallback server is `haru_mlx.haru_server`, and the
ASR child is `haru_mlx.asr_worker_process`.

**Why.** The repository had outgrown names from its first experiment. A
root README that called everything Haru, an agent loop named after a generic
framework, and a voice chain named after a retired fused model each taught
the next reader the wrong ownership. Renames are useful only when imports,
service templates, tests and links move together; that is part of the same
change, not follow-up work.

**Cost.** Out-of-tree scripts and existing launchd/systemd units with old
paths need one refreshed install. The upstream package name `haru_mlx` and
the fork repository stay unchanged to keep upstream diffs cheap; the
household env file is not migrated automatically. This is a real cost, and
the doctor plus idempotent installers are the mechanism that pays it down.

## 2026-12-01 — Omarchy distributes its own models: share over the tailnet, one keyed channel

**Decision.** The omarchy channel speaks omarchy's distribution protocol,
not plumbing of ours. The guest runs `omarchy models share <recipe>` (the
lease's `--share`, on in the LaunchAgent), which publishes the running
engine model behind `tailscale serve`; the recipe key leaves that machine
on exactly one path, `share --export` over ssh. We fetch it once with
`scripts/omarchy_pair.py` and paste the resulting channel — key in a
channel `headers`, like `params` in the body: what a caller sends
themselves wins, what they do not send gets filled in, and `/channels`
never echoes a header. The manual `ssh -L` tunnel for the standing Ollama
entry is kept only as a fallback and is no longer the documented path.

**Why.** The tunnel was host plumbing nobody owned: it was simply dead for
an unobserved stretch until the share work probed the port. Omarchy
maintains their side — listing, serve routes, active-client accounting
(the same lock `stop --unless-used` honours), discovery by peers — and
their engine already refuses an unauthenticated request, so we gain real
distribution without weakening anything. Rule 7 stays intact: everything
is tailnet-local, and the tailnet is the house's existing one.

**Cost.** Two things change hands. First, a new dependency on Tailscale's
coordination for this channel — accepted because the household already
runs that tailnet; without a signed-in guest the share exists nowhere and
the channel 502s (doctor sees it as one TCP probe, warning). Second, the
rediscovery that everything durable — guest disk, OVMF vars, the ssh key
— had been living in `/tmp`, one reboot from vanishing: it all moved
under `~/.fluxibri/` in the same pass, and the pairing must complete once
per Mac/Guest pair (a copy of `powergate.env` carries the key, nothing
else does).

## 2026-12-01 — Omarchy is occupyable on demand: a lease behind the gate, not a standing VM

**Decision.** The Omarchy machine is not a permanently installed channel;
it is a resource the gate's `class=background` decision *leases*: when the
sun pays (surplus + the 40 Wh ledger), `scripts/omarchy_lease.py` boots the
guest and drives their own standard verbs (`use`/`start`/
`stop --unless-used`/`status --json` — `omarchy models …` on 4.6) until
the unit is active; on
refusal, stale energy data, or an unreachable gate it stops the model and
powers the guest off. Nothing but the gate decides, the lease holds no
config of its own, and start time is irrelevant (first use downloads
inside the guest and the lease just polls).

**Why.** The alternative — a machine holding ~13 GiB and ~10 W because it
*might* be asked — is exactly the borrowing the gate refuses everywhere
else. A lease keeps the occupation equal to the surplus, picks up the 4.6
rename (`omarchy agent local` → `omarchy models`) by probing the guest
instead of hardcoding it, and is portable to bare metal because its target
is an ssh destination, not "the VM".

**Cost.** Two failure modes are now ours to watch: the engine's hardcoded
`+8 GiB desktop reserve` forces a 13 GiB guest floor (until our upstream
PR #151 question is answered), and a 13 GiB guest on a 16 GB Mac fights
the coding environment for RAM — so the lease fails closed on host
headroom (< 3 GiB reclaimable ⇒ no boot) and the full acquire path still
awaits one quiet RAM window for its live proof. The two-refusal grace so a
passing cloud does not restart the guest is also policy, not physics: it
is in the code now, not in a doc.

## 2026-11-30 — Omarchy as a host: enter through Ollama, not through their engine

**Decision.** The gate consumes Omarchy machines via their manual's
recommended local-model route (Ollama, loopback OpenAI endpoint, channel
entry with estimated `draw_w`), documented in `deploy/hosts/omarchy/`.
`omarchy-local-ai` — their measured, digest-pinned engine — is the
preferred seam *where its hardware exists*, but was not forked, patched
or waited on for ours.

**Why.** Evidence from a 4.5.0 GA install (gpg-verified ISO, headless
QEMU/HVF VM, unattended via cidata): `list --json --experimental
--retired` on this GPU-less aarch64 machine returns 17/17 recipes
unavailable, “No supported GPU found on this machine” — the catalog has
no CPU recipe, and its supported `gpus` classes (DGX/RTX Spark, discrete
NVIDIA/AMD) exclude the Pi 5, this VM, and the Orin's T234 iGPU on a
downstream kernel. Rebuilding their engine for CPUs would be
maintaining a fork of someone else's product; the seam that exists
today is Ollama's, and through it the Omarchy VM became the house's
fastest text channel (25–29 tok/s measured through the gate, 2026-11-30).

**Cost.** The tunnel is host plumbing we own (an `ssh -L` line, a
`draw_w` estimate); the moment their engine supports CPU-class hardware
or the Snapdragon laptop arrives, the channel base changes and nothing
else does.

## 2026-11-30 — Feasibility windows: shift what can finish, not just what can start

**Decision.** `/power` gains `window_len_s`: under the retained trend, the
seconds an affordable bar is expected to hold once open. `next_window_s`
becomes its companion (when it opens), and the estimator switched from
least squares to Theil–Sen — median of pairwise slopes. `agent_loop`
dispatches a task only when its declared `est_s` fits the named window,
and `--once` reports the owed sleep instead of taking it.
Literature: interval-shifting schedules prove jobs belong *inside* windows
(arXiv 2312.16964); renewable-dispatch work calls the same check
execution feasibility (arXiv 2610.13047); quantile forecasting is the
carbon-scheduling state of the art (arXiv 2602.05660).

**Why.** "Can it start" was a half-question: a 900-second digest that
loses its sun at second 300 either burns grid through a restart or gets
killed mid-write. Measured: 8 synthetic cloudy days, point-slope horizon
promises break 67 % of the time — a cloud is a regime change, not an
outlier, so no slope estimator fixes that, and the *honest* response is
naming the window plus re-checking on wake, not pretending precision.
Median-of-slopes was kept because the one glitched inverter reading it
absorbs for free is real (unit test: a 900 W spike off-centre moves OLS
61 %, Theil–Sen not at all; its breakdown point is 29 %). A
quantile-pessimistic variant was measured and rejected: it did not repair
the day (see harness-contract).

**Cost.** `est_s` is only as honest as its typist — a task without one
gets no feasibility check, which is the same half-question as before.
Two more `/power` fields a harness may ignore and one more rule the
harness may not: `window_len_s` is an estimate, never a reservation.

## 2026-11-30 — Energy, not just power: the Wh budget (codecarbon's math, stdlib)

**Decision.** `POLICY_JSON.background_energy_budget_wh` puts a hard stop
on background traffic's accumulated energy: every completed background
request charges `channel.draw_w × duration` (Wh), the counter resets at
midnight, and an empty budget refuses with `Retry-After` until the next
midnight. Channels carry a measured `draw_w` for this; with a budget set,
a background request aimed at a channel without one is refused rather
than guessed. `/power?class=background` reports the ledger, proxied
responses carry `X-Power-Wh-Remaining`.

**Why.** The thresholds answer "can it start?" — watts, instantaneous.
The sun pays in watt-hours. OSS prior art made the gap visible and solved
it arithmetically: codecarbon (mlco2/codecarbon, ★2k) budgets cumulative
energy with warn/stop semantics, the GreenMetrics line of work
(LM-SYS) decomposes serving power per component and multiplies by time,
and the GSF SCI spec makes E the base term of every honest carbon
number. Those are Python packages with dependencies; the gate's rule 1
forbids them — so this integrates the *math* (E = Σ P·t, day ledger, hard
stop), not the code.

**Cost.** `draw_w` is a third measured number per channel that can drift
(thermal, batch size); a stale value miscounts quietly in one direction or
the other. The budget only gates `background` — interactive stays purely
power-gated, or the ledger would evict a human mid-thought. And midnight
is local wall-clock: across DST boundaries one day is 23 or 25 hours long;
for a household that is noise, stated rather than smoothed.

## 2026-11-30 — Three hosts, one table: naming is routing

**Decision.** A channel entry may carry `"models": ["name", …]`: extra
model names that route to that channel verbatim. And when a client names a
model the table knows, the gate keeps that name — text and vision alike —
after the verdict. Tier selection (`MODEL_SMALL`/`MODEL_LARGE`) applies
only to requests that leave the model to the gate. Live: the workstation
serves `bonsai-27b` (MLX), the Jetson `bonsai-9b` (llama.cpp, the bound
`MODEL_SMALL`), the Pi 5 `bonsai-4b` (llama.cpp, CPU) and `ax-vision`
(AX650 hat, detection), plus MLX vision and Haru voice — six channels,
one gate on `:8091`.

**Why.** The small packs measured 17 tok/s on the Orin and 4.4 tok/s on
the Pi's CPU: cheap enough that leaving those boxes idle while the 27 B
earns every watt is waste. And a harness that explicitly asks for the
costliest-cheap model wants it *there*: without name retention the verdict
would rewrite the request to a tier alias and send it back to the same
machine it came from.

**Cost.** Routing now has two sources (alias bindings and channel model
lists) — the config collision check keeps them honest. An explicit name
bypasses the tier's quality choice but never the power verdict or the
token cap. And model traffic crossed the LAN: `llama-server` binds
`0.0.0.0` without an API key, so the trust boundary of this deployment is
the home network, stated here rather than implied.

## 2026-11-30 — Consolidation at the seam: gated editors, window sleeps, micro channels

**Decision.** Three follow-throughs on the job-class change. (1) The ACP
bridge on the workstation should point at the gate (`BONSAI_BASE_URL=
http://127.0.0.1:8091/v1`) when one runs; "the workstation has no gate"
is retired — the gate is a first-class workstation process now, and the
editor path was the last door bypassing it. (2) `Retry-After` times model
requests; polling `/power` may wake sooner when `next_window_s` names an
earlier window (floored at 60 s) — the sampler dedupes plant fetches by
`ENERGY_TTL`, so the control channel cannot hammer the inverter, while a
blind 900-second sleep would miss a window that opened at 300. (3) The
asm micro tier becomes a documented small tier behind the gate
(`MODEL_SMALL=micro:asm-qwen3-0.6b` on a text-capability channel). The
doctor names the bare-model-server case instead of silently failing
`/power`, and lists the workstation gate under port conventions.

**Why.** Each gap was an inconsistency the contract document made
visible: a harness contract that says "the queue is the harness's" while
the harness slept past the window it was told about; an architecture that
says "one gate in front of N channels" with one channel (the editor)
standing outside; a tier table with a measured 0.6 B model not reachable
from the budget.

**Cost.** One more port convention to keep straight (`:8090` means the
model server on the workstation, the gate on the Jetson), a second
meaning attached to `Retry-After` (floor for model requests, advisory for
polls) that the contract now states in one row, and asm deployments where
the relay's 2000-character budget makes the small tier feel smaller than
`bonsai-9b` — documented in models.md, not fixed here.

## 2026-11-30 — Job classes, `/power` as control channel, Pi as the harness

**Decision.** Three things at the seam, one record because they are one
shape: (1) `X-Job-Class: interactive|background` on proxied requests and
`?class=` on `/power`. Background is paid for only by the batch threshold
— the battery buffer and cheap tariff are allowances for work someone is
waiting on. `background_retry_after_s` (default 900) replaces the 120 s
interactive wait on background refusals. (2) `/power` grows a trend:
least-squares `w_per_min` over retained surplus samples and
`next_window_s`, the earliest moment the class's bar looks reachable —
`null` whenever the gate does not genuinely know. (3) The reference
harness is Pi, connected through its documented `models.json`
OpenAI-compatible provider (`deploy/harness/pi/models.json.example`);
`harness/scheduler.py` schedules one-shot `pi --print` runs in solar
windows (`--runner pi`, default; `--runner chat` stays for machines
without Pi). The contract itself is written down in
[harness-contract.md](harness-contract.md).

**Why.** `batch_threshold_w` existed but nothing used it — the gate could
not tell a nightly digest from a question with a human behind it, so one
household number had to serve both. Job classes make the surplus
thresholds honest. The old ambient agent made one chat call per task;
real agentic work needs tools, retries, sessions — and the repository
already refused to be an agent framework ("reduce the repository to a
power-aware inference layer", ac13340). Building it again in-repo would
reverse that; adopting Pi reverses nothing: the in-house Pi-agent
incarnation stays gone, Pi sits above the seam as an external process,
and Fluxibri remains "bring your own agent, we make the watts out of it".

**Cost.** One header to validate (400 on unknown classes, never a silent
default), the sampler now retains surplus history in memory (512 samples,
900 s), `next_window_s` can be wrong in fast weather and is documented as
poetry rather than a reservation, and a second runtime (Pi) in the loop
means a second failure mode: a mid-run refusal loses what the harness had
in memory — which is why background tasks are written as one-shots. The
gate still keeps no queue; the retry math moved to the harness.

## 2026-11-30 — One gate, N channels

**Decision.** `UPSTREAM_BASE` becomes a channel table: `CHANNELS_JSON` maps
a name to `{base, capability, timeout_s?, session_base?}` with capability in
{text, vision, voice}. The energy class is derived from the capability
(burst / forward / continuous), never configured, because a channel that
could claim to be text while drawing frame-loop watts would break the
policy. `MODEL_SMALL`/`MODEL_LARGE` accept a `channel:name` prefix; a bare
name rides the default text channel. A vision-capable channel requires
`MODEL_VISION`, a voice one `MODEL_VOICE` — a door with no room behind it
is a config error, not a runtime surprise. Without `CHANNELS_JSON` the
single `UPSTREAM_BASE` is the whole table, so every existing deployment
reads and runs unchanged. Rule 7 stands: channels are local processes.
There is no cloud channel and no way to declare one.

**Why.** The modalities already run as separate local processes: Haru-4B
on the workstation MLX path (133 ms frame loop, 52–57 ms steps, measured
2026-11-30), a text server, and vision as a forward pass rather than a
token stream. The old gate could proxy exactly one upstream, so the two
model aliases pointed at one server and a second modality needed a second
gate — two doors in front of one plant reading, each with its own stale
window. That is the control plane this repository refuses to build.

**Cost.** One config surface more to validate (`CHANNELS_JSON` reuses the
reject-unknown-keys discipline of `POLICY_JSON`), a routing axis in the
decision (`decide_vision`, `route_for`), and the failure mode "channel
configured but nothing listens" — which `make doctor` now probes per
channel. The docs that said "one gate in front of one model"
([vision.md](vision.md)) are amended with this change, not after it.

## 2026-11-30 — Voice is a session, not a request

**Decision.** The voice channel is never proxied frame-by-frame. A client
asks for a session grant (`POST /v1/session`, capability=voice); the gate
answers with a grant (id, model, voice-server URL, seconds) or a 503 with
`Retry-After`. While the grant lives, audio flows directly between client
and voice server; the client renews at turn boundaries or on expiry, and
the extension is capped at the grant's hard end. A stale signal, a dark
plant, or a gate restart revokes: the voice server ends the conversation
at the next turn boundary with a spoken goodbye — never a dead microphone.
One concurrent voice session. Battery buffer and cheap grid do not fund
sessions; minutes of continuous watts come only from live surplus
(`voice_min_surplus_w`, `voice_draw_w`, `voice_max_minutes` in the policy).

**Why.** `decide()` is a pure function per request, but a full-duplex
voice model runs on a 133 ms frame cadence — about 7.5 decision points per
second, each behind an HTTP round trip the audio path would wait for.
Measured on this host, the model leaves no slack to give away: steps run
52–57 ms inside a 133 ms budget. The plant does not change within one
frame; the honest unit of decision is the conversation, which matches the
product sentence "now there is surplus, here is a budget".

**Cost.** The gate holds state for the first time (active grants, lives
in memory, gone on restart — by design, and clients must tolerate a 410).
The voice server gains an obligation it can fail: it must check the grant
and speak the teardown. A grant reserves watts for minutes, a sunnier
number than one completion, so the caps belong in `policy` and the
revocation path needs its own tests. `GET /v1/session/<id>` and
`POST /v1/session/end` exist only to make the state inspectable.

## 2026-11-29 — The micro tier gets one conversation and the newest turn

**Decision.** The relay forwards only the newest user message to
`asm-llm --chat`; history stays in the engine's KV cache. The ACP provider
registers with `--max-steps 1 --max-tokens 256 --reset-on-new-session`, so a
new editor session starts from an empty engine and a turn cannot spiral
through a tool loop.

**Why.** The first version joined every system and user message into one
prompt. The chat REPL reads one line per turn, so a multi-line prompt became
several turns, and re-sending the system prompt plus history grew the context
on every request. In the editor that showed up as a turn that never returned
(the bridge waited its full 900 s) and as one-token answers once the engine
state had degraded. Flattening to the newest turn fixed both: 0.7–1.1 s per
short turn through the ACP bridge on this host.

**Cost.** The bridge's own message history no longer reaches the model, so a
tool result is invisible to the engine; a 0.6B model is not trusted with the
tool loop anyway. A new session costs ~2 s of model load. Two editor windows
still share one conversation, because there is one engine and one KV cache.

## 2026-11-29 — The assembly micro tier lives behind a relay, not in the gate

**Decision.** `--model asm` in the workstation CLI talks to an optional
OpenAI-compatible relay (`workers/asm-relay/relay.py`, standard library
only) that wraps `asm-llm --chat` (Qwen3-0.6B, pure x86-64 assembly) inside a
dedicated Lima VM. The gate, the bridge and the MLX server are untouched; the
tier has no alias in `MODEL_SMALL`/`MODEL_LARGE` and is not part of the gate's
policy surface.

**Why.** Measured, the tier decodes at 34 tok/s on this host (3–4× the 27B MLX
pack) at 647 MB RSS — a cheap slot for short, deterministic answers. But its
prefill is token-by-token (~44 tok/s), so it cannot carry the gate's request
profile (long prompts), and its 0.6B quality does not replace either pack.
Putting it behind a relay keeps the experiment reversible and the gate small;
the CLI, not the gate, decides when this tier is the right tool.

**Cost.** One VM to keep (Lima + Rosetta share on macOS 27, binary and
`.asmbin` as out-of-Git artifacts in the guest), one more surface in
[models.md](models.md), and a hard usability ceiling at ~1k prompt tokens that
the docs state up front. If the tier ever needs gate treatment, that is a new
decision, not this one.

## 2026-11-25 — Installation is a command, configuration is checked first

**Decision.** The workstation is installed by `scripts/setup.py` (`make setup`)
from a plist template in this repository, not by a hand-written file in a home
directory. The gate validates its environment in `powergate/config.py` and
exposes that as `server.py --check`; systemd runs the same check as
`ExecStartPre`. Third-party exporters get `scripts/exporter_check.py`.

**Why.** The manual path drifted: the plist contained absolute paths nobody
reviewed, a typo in the env file surfaced as a restart loop with a stack trace,
and the gate's tolerance for exporter variations made a broken field look like
a quiet night. Each failure now happens once, at install time, with the field
named.

**Cost.** Two more scripts and one more module to keep in step with the docs.
The Jetson still has a second, systemd-shaped path; a single installer for both
hosts would have to know about CUDA builds and would hide the unit files that
operators need to read.

## 2026-11-25 — A changelog describes this product only

**Decision.** `CHANGELOG.md` starts at the reduction commit. Earlier
incarnations live in git, not in the file.

**Why.** 3 500 lines about a K3s fleet and a Cognee pipeline describe software
that does not exist here. A reader cannot tell which entries still apply.

**Cost.** Someone browsing the file no longer sees the full lineage. `git log
--before=2026-11-25` answers that better anyway.

## 2026-11-25 — No cloud fallback, no web UI

**Decision.** Removed `workers/inkling/` (Colab, GCP L4, IAP tunnel)
and the optional Open WebUI Compose file.

**Why.** Both were exceptions to rules this repository already had: run on the
plant's own power, and keep no UI here. An exception that is never exercised
rots — the L4 path needed a billing account and a tunnel nobody maintains.

**Cost.** No "try it on a free T4" path any more. If the local host is busy,
there is no second place to run.

## 2026-11-25 — The editor integration is an ACP bridge

**Decision.** `bridges/acp/bridge.py` speaks Agent Client
Protocol over stdio so DeepAI Code can list the gate as a provider.

**Why.** The editor has no generic OpenAI-compatible driver, but it does spawn
ACP agents. A bridge is a file in this repository; a plugin would be a fork of
someone else's app.

**Cost.** ACP does not advertise models, so the provider needs `customModels`
in its instance config — a hidden field, and an empty picker when it is
missing. The bridge must also stay silent on stdout apart from JSON-RPC.

## 2026-11-25 — One model server surface, two runtimes

**Decision.** MLX (`mlx_server.py`) on the workstation, llama.cpp on the
Jetson, both speaking OpenAI on port 8090. The ACP bridge does not care which.

**Why.** The 27B pack cannot be served by Ollama (silent corruption) and the
Jetson needs its own aarch64 build. Keeping the *interface* identical means
the gate, the bridge and the docs do not fork per host.

**Cost.** Two runtimes to keep working, and port 8090 means different things
on the two hosts — documented, but a predictable source of confusion.

## 2026-11-25 — The gate fails closed

**Decision.** A missing, stale or unparsable signal refuses the request.

**Why.** The only failure mode that costs money is a silent "yes". A refusal
is visible, recoverable, and cheap.

**Cost.** A broken exporter takes the whole layer down, including the case
where the sun is obviously shining. `X-Power-Bypass` exists for the operator
and is deliberately awkward to use.

## 2026-11-25 — Standard library only in `powergate/`

**Decision.** No dependency in the gate, not even a small one.

**Why.** It runs on a Jetson that may be offline for months; `python3
server.py` must work on a fresh install. Every dependency is a thing to
upgrade on a host nobody logs into.

**Cost.** No framework niceties: the proxy, the cache and the JSON plumbing
are hand-written (about 250 lines) and tested here rather than upstream.

## 2026-11-25 — One gate, not a scheduler

**Decision.** The gate answers one question per request: may this run now, and
with how many tokens.

**Why.** There is nothing to schedule: one GPU, one model, one household. A
queue would add latency and hide the refusal.

**Cost.** No fairness between clients, no batching, no priority. Two parallel
chat windows fight over one generation lock.

## 2026-11-25 — Weights stay outside Git

**Decision.** `models/` is ignored; `models/README.md` describes the layout.

**Why.** 7–11 GB of binary artifacts do not belong in a repository that is
mostly text, and licenses differ per pack.

**Cost.** Every clone needs a download step, documented in [models.md](models.md).

## 2026-12-05 — Memory lives in the harness, context has two tiers

The agent's memory does not belong behind the gate. It is a harness module
(`harness/memory.py`): journal and facts are files, and the gate never stores
words, only watts. The design follows what current agent-memory work settled
on, reduced to what a stdlib-only house can hold:

- **Two tiers** (MemGPT/Letta): a *global* context of durable facts plus
  *recalled* episodes is injected above every task within a token budget; the
  task's own words (local context) always survive the budget. What a model can
  hold shrinks per channel (Pi 2048 and Orin 4096 at the time of writing;
both windows were raised to 32768/8192 on 2026-12-01, KV cost measured
first at 34.3 KB per context token); what the agent can know should
  not. That is the whole argument for the split.
- **Bi-temporal facts** (Zep's core idea without the graph): a new fact
  supersedes a live fact of the same topic — the retired one keeps
  `valid_from`/`valid_to`. Nothing is overwritten; the past stays auditable.
- **Episodic journal**: every finished run appends one row (task, kind,
  summary, model, tier, seconds). Recall is TF-IDF with recency decay (two-week
  half-life), length-normalized, and refuses to truncate an entry to fit a
  budget — half a summary is a lie.
- **Reflection is a background task**: a `kind: "reflect"` job digests today's
  episodes into proposed facts and runs *through the gate* in the background
  class. Remembering is scheduled like everything else; when the sun is gone,
  the house remembers less that day.

Consequences: a channel swap never loses memory, because memory was never in
the context window — the window is only ever the working set — and the eternal
part is exactly as durable as the files we back up. Retrieval is honestly
crude next to embedding stores; that is the price of stdlib-only, and the
interface keeps it swappable.


## 2026-12-01 — Cross-host channels are LAN-open, one listener per port

**Decision.** Model servers on remote hosts (Jetson llama.cpp, Pi llama.cpp,
Pi NPU) bind `0.0.0.0` and are reached by the workstation's gate over the
household LAN; the gate is the client that decides, the server is the
listener. Loopback-only bindings on those hosts are wrong for a multi-host
channel table — a fresh install exposed the drift: the repo's Jetson unit
said `127.0.0.1` while the running house had been hand-edited to `0.0.0.0`.

**Why.** The gate's own env template keeps the Jetson *gate* on loopback —
that gate protects a local llama for whoever sits at the Jetson. But the
workstation's channel table is the household's routing surface, and a
channel that cannot be reached is a lie in the table. Protection on the LAN
is the household's job (no TLS, no credentials — like every other local
inference port in this house), not the listener's.

## 2026-12-01 — `channel:model` is routing, not decoration; the neighbours take the overflow

**Decision.** Three shapes settle in one pass, all measured before claimed:

- **The gate honours the spelled form.** A body `"model": "worker:big-pack"`
  (any channel name, any model name, listed or not) routes to that channel
  and the upstream receives the bare name; unknown channels still ride the
  default. Found the hard way: `make ask MOD="omarchy:qwen3-4b-llamacpp"`
  had *silently* run the workstation 27b — the answer's `model` field said
  so. Docs had promised the spelled form since the pairing round; the
  contract now matches the docs, with gate tests both ways (90 tests).
- **Port 8084 joins the fleet**: `pi-inkling.service` on the Pi 5 parks
  Inkling-2-Mini UD-IQ2 (8.49 GB, the Mac cannot hold it resident),
  installed but *not* enabled — `systemctl start|stop` is the free
  load/unlock switch the household wanted; measured 1.4 tok/s, batch class.
- **The demo plant answers on the LAN.** `make demo-hold BIND=0.0.0.0`
  exposes `:9123` (loopback stays the default); the Jetson's local gate,
  wired to a dead `:9100` for weeks, now reads the plant and refuses or
  allows on its own verdict. Energy data is not a secret on this LAN —
  same ruling as the cross-host channels it feeds.

**Why.** Fail-closed means the *documented* path is the *executed* path —
a promise in a README that a stub answers with a silent fallback teaches
the human to distrust the gate. And the 16 GB Mac was the last bottleneck
of the fleet; yesterday's pilot weights now do work on the box that has
room, where `draw_w` (8 W, estimate) makes their cost visible.

## 2026-12-01 — The voice chain splits

- **Decision.** The end-to-end speech model (Haru-4B, full-duplex MLX) leaves
  the voice path. A spoken turn is now three decoupled workers:
  ASR (`vosk-model-de-0.21` on the Pi 5, :8086) → brain over the gate
  (`jetson:bonsai-9b` today, Caveling-2-Mini when a small quant lands) →
  TTS (`tiny-voca-de` on the Pi 5, :8085). `haru_mlx.guenther` orchestrates
  behind the unchanged Swift-client socket protocol.
- **Why.** The measured case, not taste: on the 16 GB workstation the model
  was 7.75 GB resident plus swap, frame p95 was 327 ms against a 75 ms
  target, ASR starved, and every restart of the conversation cost seconds of
  model load. The split chain: ear 0.5–0.78 s, brain 1.6–2.8 s, mouth
  0.11–0.20 s — a 2.5 s spoken round trip, **zero model bytes on the
  workstation**, and each hop fails alone (a refused brain leaves the ear
  and mouth working; that was never true of one fused model).
- **Worker placement** follows the omarchy recipe logic — the machine where
  a worker measurably belongs: TTS ran 22× realtime on the Pi (270× on the
  vendor's machine, ours is ours), Vosk 1.4 s/6 s speech with 0 % word
  difference where whisper-base needs 4.5 s; the Jetson's GPU is the only
  place the brain decodes >15 tok/s. The workstation orchestrates only.
- **What is kept.** The fork and its model stay reachable:
  `python -m haru_mlx.haru_server` remains the end-to-end fallback on the
  workstation (same client, same socket), parked not deleted. The client's
  turn machine, noise floors and word gate are load-bearing and untouched.

## 2026-12-01 — Naming follows the machine, not the marketing

- **Wording audit.** With the split, several names became lies: the gate
  variable `MODEL_VOICE` bound a *session* (no model), its alias was
  `voice:haru`, `talk.sh` announced "One Haru conversation" while running
  the chain, and `docs/models.md` still presented Haru-4B as the active
  voice model. Rule 8 applies to words as much as ports: a contract that
  describes a retired machine trains the next reader wrong.
- **Renamed, with a door left open for old files.**
  - Gate: `VOICE_ALIAS` is the new key for the voice-session alias;
    `MODEL_VOICE` still works and warns — household env files are sacred,
    we never break a running gate by renaming underneath it. The alias
    value moves to `voice:chain` (the metered thing is the session; the
    channel url for `voice` stays nominal because doctor treats voice as
    grant-controlled, not probed).
  - Harness: `guenther.py` reads `CHAIN_SOCKET`/`CHAIN_MODEL`/`GATE_MODEL`
    with `HARU_*` accepted as legacy; the default socket becomes
    `voice.sock` in `$TMPDIR`. `talk.sh` runs the chain by default and
    `--native` selects the retired end-to-end server.
  - Docs: Haru-4B appears as *retired fallback* with numbers; models.md
    lists the three chain workers instead; licenses.md gains vosk,
    tiny-voca-de and espeak-ng (GPL — it runs only inside the Pi worker,
    never linked into the gate).
- **Not renamed.** The fork's repo/package names (`haru-4b`,
  `haru_mlx`): upstream identity, changing it would cost every future
  diff for zero household truth.

## 2026-12-01 — Streaming is a pass-through, the verdict stays the gate's

- **Shape.** `/v1/chat/completions` with `"stream": true` is answered as
  `text/event-stream` and forwarded line by line (`readline`, not a block
  read — buffered reading would deliver the hurry of a voice at EOF). The
  `X-Power-*` headers and background Wh-accounting behave exactly as in the
  buffered path; refusals never become streams — 503 JSON before the first
  byte. A vanished listener closes the upstream: the house does not keep
  generating for an empty room.
- **Why.** The voice chain speaks sentence by sentence while the engine is
  still emitting tokens: measured first audible audio 2.0–3.3 s into a
  normal turn. Without pass-through the gate would buffer and the mouth
  would still wait for the whole answer. Clients that stream must not gain
  a cheaper trip through the gate: the decision sits in front of the
  transport, so streaming is latency, not authority.
- **Tests.** `test_stream_is_forwarded_event_by_event` asserts the timing
  (first event arrives while the upstream still owes the second; a
  buffering gate would fail both bounds) and
  `test_refusal_stays_json_even_when_streaming` pins the dark-hour case.
