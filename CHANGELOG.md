---
title: "Changelog"
summary: "What changed in the inference layer, newest first"
updated: 2026-12-02
---

# Changelog

All notable changes to this project will be documented in this file.

<!-- markdownlint-disable MD007 MD025 MD030 -->

# Unreleased

- **The Pi's voice moves to tiny-voca-de 0.1.2 with the current 0.1.1 speech
  model.** The existing worker was still on the original v0.1.0 ONNX graph;
  its synthesized audio had no detectable AI-generated mark. The new pinned
  pair uses the v0.1.1 graph, where the mark is part of the model, and the
  v0.1.2 code release. `scripts/install_pi_tts.sh` verifies the published
  SHA-256 digests, installs the ONNX/frontend runtime and post-filter
  artifacts, keeps one rollback model and restarts `pi-tts`; `/health` now
  reports the code and model versions.

- **Vocos big is now the voice's active post-filter.** The release's
  resynthesis stage reduces the metallic 2–5 kHz edge that small speakers
  bring forward. On the Pi 5 its filter stage measures about **24× realtime**
  (small: **96×**, plain ONNX path: **22×** in the earlier test), and both generated
  voices passed an ASR round trip and the upstream watermark check after
  filtering. The worker applies it once to the joined utterance and scales
  rare peaks instead of clipping them. `TINY_VOCA_VOCOS=small` and `off`
  remain explicit service-level alternatives; the active choice is visible
  in `/health`.

- **A current web question now gets an answer, not a comment on the search
  results.** The field utterance `Ich wollte fragen, wie viele
  Weihnachtsmärkte ...` was sent to Bing nearly verbatim. The index answered
  the filler words (`ich`, `welcher`, `ist`), the model received irrelevant
  snippets, and correctly refused to invent a count. Query extraction now
  removes conversational preambles, empty question syntax and the duplicated
  half of a compound question; the useful query is `Weihnachtsmärkte Hamburg
  2026`. The web tool also reads the first real result (3.5 KB of page text)
  so it can answer follow-up parts such as which market is worth visiting,
  while a bot wall or fetch failure leaves the ordinary search results
  intact. A synthetic-speech run of the exact field utterance now answers
  "über 24" and names the historic Rathausmarkt and Weißer Zauber, with the
  query, source fetch and answer under one `turn_id`.

- **A voice failure now names its stage instead of looking like silence.**
  The server writes correlated text (`voice-server.log`) and JSONL
  (`voice-server.jsonl`) records with `session_id`, `turn_id`, stable event
  names, durations and technical details. ASR, brain, TTS, power and protocol
  failures produce an `ERROR` frame with a code, a safe German message and a
  next step; the Swift client shows it, logs it to `voice-client.jsonl`, and
  stops pretending that "bereit" is a diagnosis. Empty ASR, local-ear
  fallback, disconnected sockets, oversized frames and client write failures
  are explicit events. `talk.sh` no longer hides the client's exit status and
  prints all three log paths on failure; `--debug` enables verbose audio and
  protocol diagnostics. `scripts/voice_probe.py` follows the current
  ASSETS → START → HELLO handshake again and returns an error status for a
  structured server failure. The old stale-model-year search defect is now
  handled at the tool boundary: current requests get the current year, a
  model's stale year is corrected, and a year named by the user is never
  changed. `make verify` now also rebuilds the Swift client; client argument
  errors carry a stable code instead of silently using defaults.

- **A field web question now reaches the index without the polite wrapper.**
  The voice log showed `web_search query='mich Wie viele Weihnachtsmärkte
  denn Hamburg'`; Bing correctly returned dictionary entries for "mich",
  which the model could not turn into an answer. Query extraction now drops
  the leading accusative/greeting, follows a second question after the
  polite wrapper, and keeps the topic. A controlled rerun sent
  `Weihnachtsmärkte Hamburg` (1,495 chars in 0.22 s) and the real gated
  answer model replied "über 24 verschiedene Weihnachtsmärkte" in 2.80 s.
  Direct tool logs now split search and answer-model time. `Ctrl+C` in
  `fluxibri voice` / `fluxibri talk` exits with status 130 instead of a
  Python `KeyboardInterrupt` traceback. Session cleanup now runs on every
  exit path (goodbye, disconnect, broken pipe, refused start), fixing a
  field-found "one voice session at a time" grant leak after Ctrl+C.

- **Haru leaves the productive voice path; the chain is now `voice/`.** The
  active runtime moved from `haru_mlx.guenther` to `voice.fluxibri_voice`,
  with its ASR worker, gate client and Swift audio client beside it. Haru-4B
  and the upstream PyTorch, MLX and vLLM implementations moved to `archive/`;
  the old `talk.sh --native` fallback, editable Haru install and PyPI release
  workflow are gone. `fluxibri voice` has one mode: ASR → power-gated brain →
  TTS. Historical entries below name the old paths because they describe the
  migration, not the current runtime. The first optimization pass adds a 60 s
  cooldown after local-ASR failure, separate local/Pi ASR timing, and an
  equivalent fast path for 24 kHz → 48 kHz TTS conversion (5 s sample: 134.6 ms
  → 35.1 ms on this Mac, 5-run mean).

- **Development energy is one command, not a hidden production default.**
  `make dev-on` temporarily uses `POWERGATE_MODE=off`, grants 120 minutes per
  voice session and removes the background Wh cap; `make dev-off` restores
  the previous mode and policy from a private marker. Other env edits made
  meanwhile survive. `fluxibri talk` during development no longer stops at
  the night-time 300 W / 10-minute production grant.

- **The demo plant now feeds every gate in the house.** The LaunchAgent
  listens on the LAN (`FLUXIBRI_PLANT_BIND` overrides this), so the Jetson's
  configured `ENERGY_ENDPOINT=http://192.168.1.208:9123/energy` receives a
  fresh signal instead of failing closed forever. Installer restarts now
  unload and re-bootstrap the rendered plist with a retry: `kickstart` kept
  old program arguments, so a changed bind or port could look installed but
  stay stale. Reinstalling twice preserves the household env.

- **Product names follow responsibilities.** The voice capability is now
  **Fluxibri Voice**; **Günther** is its default German persona, and Haru-4B
  remains only the upstream model family. `fluxibri voice` is the direct
  command, while `fluxibri talk` remains a compatibility alias. The target
  target interactive entry point is a voice-first `fluxibri` TUI with mode
  switching (not yet implemented); integration contracts stay independent of
  the TUI, with Omarchy adapted as a host below those contracts. All project documentation is now English and
  the household guide moves from `docs/anleitung.md` to `docs/guide.md`.

- **One checkout for the whole house.** The Haru fork now lives under
  `guenther/` with its complete Git history, so Fluxibri, Fluxibri Voice, the
  native client and the upstream model implementations are cloned, tested and
  installed together. `make setup-guenther` creates the voice environment,
  `make verify-guenther` checks it, and `fluxibri voice` no longer needs
  `~/Projects/haru-4b`. Package and model names stay upstream; weights,
  recordings and build products stay outside Git.

- **The repository names its parts.** Product and voice were first separated:
  Fluxibri is the system, Günther the German voice assistant, Haru-4B the
  upstream model. The follow-up naming record refines this further: the
  runtime is Fluxibri Voice and Günther is its persona. Core moves active
  code into `harness/`, `workers/` and `bridges/acp/`, host profiles into
  `deploy/hosts/`, Pi harness wiring into `deploy/harness/`, and the pure
  decision half into `powergate/policy.py`.
  The Haru fork's live runtime is `haru_mlx.guenther`; the upstream model
  server and ASR child have explicit names too. A PRD now owns product
  requirements; README and architecture own entry and system shape.

- **Auto tool rounds stay silent.** A model may emit friendly prose beside
  an automatically selected tool call. The voice runtime now holds every
  tool-round text until the round's outcome is known: prose beside a call is
  never spoken, while the fixed network line follows a real web call only.

- **One live kitchen session, five field bugs, five regressions**
  (voice-server.log 09:19–09:21): the grant-release handler had been
  deleted by the streaming refactor (leaked slot, “1 min Freigabe”);
  a 9B tool-shopped note_write×2 through one web question (menu now closes
  after the forced round); “kannst du im Internet recherchieren?” forced a
  search (capability questions answered from the persona — but “kannst du
  DIR MERKEN, dass…” is an order, two-tier intents, name in facts.jsonl);
  four transcripts of one sentence (reverb) — 10 s echo window drops them;
  live policy back to voice_max_minutes=10, the SIGTERM release is proven.

- **The gate passes SSE through** (`"stream": true` on chat requests):
  line-wise forwarding of a granted stream, tier headers intact, refusals
  still JSON-503 before any byte, upstream closed when the listener leaves.
  Two timing-bound tests; decision record "Streaming is a pass-through,
  the verdict stays the gate's". The voice chain answers with the first
  audible sentence after **2.0–3.3 s** now — it speaks while thinking.

- **The voice brain got hands.** `haru_mlx.guenther` now runs an OpenAI-shaped
  tool loop over the gate: `power_status` (reads /power — nested structure,
  units spelled: the model once called 9900 W "119 Watt" through a flat
  guess, then "9,9 kWh" without units), `memory_save`/`memory_search`
  (the same journal harness/ask.py and harness/scheduler.py use — `tasks/memory`),
  `note_write/note_read/note_list` (sandbox `~/.fluxibri/notes`,
  sanitised names), `web_search` (Bing RSS after DDG turned a 202-challenge
  page) + `web_fetch`. Because a 9B happily *claims* it remembered
  (measured: nothing on disk), intent verbs **name the exact tool** in
  `tool_choice` — models lie, routing does not. Session history landed too
  (last 8 exchanges), the ear warms at boot, SIGTERM releases the voice
  grant (a dev-loop pkill had been stealing the slot for minutes), and the
  Jetson moved to `--jinja --ctx-size 16384 --parallel 1` for tool-calling.
  Pi TTS: inference lock + emoji filter after a real 30 s wedge. Voice
  grants are 120 min→**2 min** with per-turn renew: abandon a conversation
  and the house gets its slot back, not you holding it for an hour.

- **Naming follows the machine** (decision record in docs/decisions.md):
  the gate's voice key is `VOICE_ALIAS` (`MODEL_VOICE` keeps working and
  warns — running household files are never broken from underneath);
  the alias is `voice:chain`, the voice channel's base is the chain's
  mouth (`:8085`), and the workstation-side names drop the retired model:
  `voice.sock`, `CHAIN_*` env (legacy `HARU_*` accepted), `talk.sh` runs
  the chain by default, `--native` selects the fallback. docs/models.md
  now lists the three workers with their Pi measurements; haru-4b
  appears there as the retired tier it is.

- **The chain got its ear.** `pi-asr.service` on the Pi 5 (:8086,
  vosk-model-de-0.21, Kaldi/Apache-2.0): round-trip bench chose it over
  whisper int8 on this board — **1.4 s & 0% word diff** where whisper-base
  needs 4.5 s (~10%) and whisper-small 10.8 s. Full spoken round trip now:
  ear 0.78 s -> gate -> jetson brain 1.60 s -> mouth 0.11 s -> **2.5 s
  end to end**, played from the workstation. ASR worker: stdlib http.server,
  mono-16 WAV in, text out.

- **The voice chain splits; the Pi becomes the house's mouth.** Haru-4B
  (end-to-end speech) leaves the path: ASR worker → brain over the gate →
  TTS worker, placed per machine. `pi-tts.service` on the Pi 5 (:8085,
  tiny-voca-de, Apache-2.0, 20 MB ONNX): **22× realtime** here, first demo
  played gate→jetson→Pi→Mac speakers. Both text services got
  `--reasoning off` after measurement: short answers arrived as *empty*
  content with all tokens parked in `reasoning_content` — the house paid
  watts for invisible thinking.

- **The neighbours take the overflow; the gate honours the spelled name.**
  `pi-inkling.service` parks Inkling-2-Mini UD-IQ2 on the Pi (:8084, load/
  unload by hand, 1.4 tok/s batch class — the Mac's 16 GB never held it);
  the demo plant gained `BIND=0.0.0.0` and the Jetson's local gate now
  decides on a real sun (:9100 → :9123, was dead for weeks); `make ask`
  learned `MOD=`/`T=` for real — and the body form `channel:model` finally
  routes where it says (it had silently fallen back; caught by the answer's
  own `model` field). 90 gate tests, live proof via pi-inkling: *Mars*.
- **One owner for the omarchy path.** The lease now holds the guest's
  port-forward with the VM and the model (pidfile, release closes it),
  gained a free-swap guard (boot ≥ 1 GiB, keep ≥ 512 MiB — measured:
  a healthy guest at 0.5 tok/s when host swap was full), and the guest
  got `loginctl enable-linger` so the engine survives ssh logins. Full
  chain proven through the gate (`make ask MOD="omarchy:…"` → 47 s).
  `ask` learned `--model`/`--timeout` (`make ask Q=… MOD=… T=…`); tailnet
  HTTPS serve waits on account TLS certs (plan limit) — documented.
- **Wider windows, one memory.** The Pi's context went 2048 → 32768 and
  the Jetson's 4096 → 8192 (4096 per slot), measured first: KV costs
  34.3 KB per context token (VmSize probe 1471 vs 2500 MB), both channels
  re-benched at 4.8 / 17.2 tok/s — same as their documented baselines.
  The harness memory became shared: `memory.default_dir()` is the one
  resolution ($FLUXIBRI_MEMORY or `tasks/memory`), `ask.py` now injects
  the same global context above a question and appends one episode per
  answered question, and both front doors are opt-out via `--no-memory`.
- **Omarchy distributes its own models now — share over the tailnet.**
  The manual `ssh -L` tunnel (dead for a while, only noticed when probing)
  gives way to omarchy's standard way: `models share` publishes the running
  engine model behind `tailscale serve`, the recipe key's only exit is
  `share --export` over ssh, and `scripts/omarchy_pair.py` fetches it and
  prints the paste-ready gate channel. The gate learned `headers` per
  channel (caller wins, `/channels` never echoes) — no other change needed
  there. The lease grew `--share` (on in the LaunchAgent). Found while
  wiring it: guest disk, OVMF vars and the ssh key lived in `/tmp` — one
  reboot from losing the guest and the only key into it. Everything
  durable moved under `~/.fluxibri/` (`omarchy/`, `id_omarchy`).

- **Voice: noise round closed, evidence documented centrally.**
  `docs/models.md` now carries the whole chain: the session log that
  proved zero noise turns reached the server (the leak was the client's
  turn machine), the four layered refusals — adaptive noise floor with a
  post-model hold, crest factor per window, 100 ms voice-shaped streak,
  0.25 s registered-voice commit — the single tuning block in the haru
  harness (fork `fcbbc51`, `6b52676`) and the live acceptance protocol
  (clap/type/strike while it answers; whisper to open). Hardcoded values
  shrank again: vision's port and the demo-plant port are constants now
  (`VISION_PORT`, `PLANT_PORT_DEFAULT`), said once each. A rotated server
  log had been committed in the harness repo; out of the index, rotated
  names now ignored.
- **Repository and guides cleaned up, components updated.** Root README
  updated (complete repository map including `deploy/workstation`, lease,
  voice probe and fake plant; Omarchy section now covers the standing channel
  plus on-demand lease, deduplicated; status truthful). operations.md lists
  five LaunchAgents, per-service log paths and lease runbook rows including
  the two failure modes. install.md's supervision table matches reality and
  includes the optional lease section; the guide gains a vision row and the
  install.sh introduction no longer claims "three services". Two real
  component bugs found by the audit: (1) `render_plist_generic`
  ignored `--dry-run` for gate/plant/vision/lease — dry-run wrote plists
  anyway; (2) the pack download command referenced
  `huggingface_hub.commands.huggingface_cli`, removed in huggingface-hub
  1.x — now the venv's `hf` (both the hint and the interactive prompt).
  Also: `--install-gate` no longer fails the whole gate install when the
  optional vision venv is missing (fresh installs died under `set -e`
  after the gate was already up); it prints a hint instead.

- **Omarchy occupyable on demand (lease behind the gate).**
  `scripts/omarchy_lease.py` turns the gate's `class=background` decision
  into hardware: surplus ⇒ boot guest (guard: ≥ 3 GiB host headroom),
  `use`/`start` their standard verbs until `status --json` says active;
  refusal (twice), stale data or a dead gate ⇒ `stop --unless-used` +
  `poweroff`. Engine spelling probed (`omarchy models` on 4.6 vs the
  4.5-era checkout), so the 4.6 rename needs no change here. Optional
  service `setup.py --install-omarchy-lease` (never touches
  `powergate.env`), QEMU booter `deploy/omarchy/omarchy-vm.sh`, 22 unit
  tests, decision record (2026-12-01). deploy/omarchy/README rewritten:
  lease section, 4.6-rc2 research (rename, packaged engine, aarch64 +
  Snapdragon ISOs, Apple-Silicon-brutal = omarchy-mac on M1/M2 only) and a
  truthful proof state.
- **Usability without technology language.** The doctor now ends with a
  German verdict (`Befund: alles grün / läuft, aber N Hinweise / nicht
  startklar`) — the guide promised "the doctor says at the end what to do",
  and half its readers only want to know whether it runs. Separately:
  `--force-close` on the lease now releases on the first cycle (it never
  reached its second refusal in a one-shot run), and the gate-unreachable
  case still releases immediately instead of waiting.

- **Structure and installability pass.** `make help` lists every target;
  `make up`/`make down` bring a simulated plant and the workstation gate up
  and down in one command; `scripts/install_remote.sh`
  (`make install-jetson`, `make install-pi`) formalizes the ssh install path
  — committed bundle only, existing env files never overwritten, `--dry-run`
  is honest. New: `deploy/workstation/powergate.env.example` (the real
  seven-channel table), `tasks/` with examples and a README, doctor reports
  the harness memory (`--memory-dir`), contribute files moved under
  `measurements/` to mirror the upstream layout. README status is now the
  truth: three hosts measured and running.
- **Fresh install across the whole stack** (Mac, Pi 5, Jetson — components
  wiped and rebuilt from HEAD): found and fixed three drifts only a clean
  slate exposes — the Mac venv silently depended on an old Python 3.12
  while `python3` is 3.9 (setup.py now picks the interpreter explicitly:
  uv first, it can fetch its own CPython), the Jetson unit demanded 27B
  weights the house never had (aligned with the 9B reality), and the
  Jetson llama binding had drifted to loopback-only in the repo while the
  LAN-reachable `0.0.0.0` was what the channel table actually needs
  (decision record). Vision became a proper service instead of a manual
  start. Verified end-to-end: `jetson:bonsai-9b`, `pi:bonsai-4b` and
  `omarchy:qwen3:4b` all route a real answer through a fresh gate.
  Legacy removed: Mac ollama (brew, launchd), Pi `fluxibri-models`
  (Mistral/Phi), empty `fluxibri_models`, old Pi checkout incl. the
  unpushed `pi-legacy-wip` (pushed to origin first), Jetson watchdog +
  ollama services, build trees; weights and runtime binaries kept as
  artifacts.
- **Usability pass for non-technical users.** `install.sh`: one German-
  language command that sets up model server, demo plant and gate as
  LaunchAgents (`setup.py --install-gate`, idempotent, household env at
  `~/.fluxibri/powergate.env` is created once and never overwritten).
  `scripts/ask.py` / `make ask Q="..."`: the friendly front door — one
  honest German sentence per refusal. Gate API fix found on the way: a
  plain power refusal was labelled `power_budget`; refusals are now
  `type: "power"` and the ledger keeps its own type, so a dark hour is
  distinguishable from a spent day. `docs/guide.md`: the plain-language
  guide, linked from the README's top.
- **Omarchy freshness pass + upstream bug found.** Version truths checked
  live (4.5.0-3 stable channel, 4.6.0-rc1 prerelease, local-ai 0 commits
  behind master). `omarchy update` under ssh fails on an
  `OMARCHY_PATH` unbound-variable bug in their transcript/i18n path —
  documented with the documented escape hatch (`OMARCHY_ALLOW_DIRECT_PACMAN=1`)
  in `deploy/omarchy/README.md`. VM packages upgraded to latest, Ollama
  verified serving through the tunnel.
- **License audit**: `docs/licenses.md` — every component, its license,
  and the reasoning (gate AGPL, models Apache/MIT, open interfaces only).
- **README** restructured from the root: three hosts in the intro,
  voice-session section, Omarchy section, env-file gate start.
- **New: channel `params` — request defaults at the channel, caller wins.**
  A thinking model (qwen3 on the Omarchy channel) burns its token cap on
  reasoning before the answer; the channel entry can now carry per-channel
  request defaults that the gate merges in without overriding a client's
  own fields. Found live: the same request took 42 s through the gate while
  the answer never arrived under the old cap.
- **New: harness memory — the agent's half of persistence.**
  `scripts/memory.py` (journal + bi-temporal facts, TF-IDF recall with
  recency decay, all stdlib), wired into `agent_loop` via `--memory-dir`:
  two-tier context injection above each task, one journal row per finished
  run, and `kind: "reflect"` background tasks that fold episodes into facts
  when the sun pays for it. Decision record: `docs/decisions.md`.
- **New: Omarchy reach findings — engine runs on L4T, policy excludes 8 GB
  headless boards, no NVIDIA-on-aarch64 runtime.** Measured evidence for a
  tegra runtime: 13x/44x the Pi numbers (`deploy/omarchy/contribute/`).
## Feasibility windows: Theil-Sen, window_len_s, fits-before-dispatch (from research)

### Added
- `/power` names the feasibility window: `window_len_s` beside
  `next_window_s` — the interval-shifting result that jobs belong *inside*
  windows (arXiv 2312.16964), applied to the agent loop (arXiv 2610.13047):
  a task declaring `est_s` is dispatched only when both the estimate and
  the window are known and the task fits.
- `agent_loop --once` is now a probe: it reports the owed sleep instead of
  sleeping it; a CLI cycle no longer blocks for the length of a night.

### Changed
- The trend estimator moved from least squares to Theil–Sen (median of
  pairwise slopes, strided to stay O(10^4) pairs): one glitched inverter
  reading moves OLS by its leverage; it cannot move a median.
- Evidence over assumption: 8 synthetic cloudy days and a live plant run
  measured the point-slope promise (67 % break under a cloud regime;
  439 s observed error, 1 opening) and killed the tempting quantile-
  pessimism upgrade before it shipped. harness-contract states what the
  two window fields are and what they are not.
- models.md draw table grew tok/s and tok/J columns: the Orin earns a
  token at 1.13 tok/J, the Mac 27B at 0.22 — the ratio is the design.

### Tests
- 7 window-feasibility sampler tests (Theil–Sen vs a cloud outlier, the
  four window cases, unknown-horizon, too-few-samples) and 2 agent-loop
  tests (fits-before-dispatch, --once-is-a-probe). 110 green total.

## Omarchy joins the table: host, not rival
### Phase 0+1 delivered (prepared, hardware-verified)
- `deploy/omarchy/plugin-fluxibri/`: bar-widget source — manifest passes
  `omarchy plugin validate`, lint clean; the gate's decisions now have a
  home in the Omarchy bar (tier dot, surplus, ledger, window countdown).
- `deploy/omarchy/contribute/`: the `omarchy-local-ai` PR stack —
  llamacpp-cpu runtime, qwen3-4b recipe, real Pi 5 measurements
  (their `list --json` on the board: available, 1.40/14.95 tok/s),
  best-class entry, and three open questions for the maintainers
  (multi-arch image first). Their schema forced honesty: mixed
  `gpus = ["intel", "cpu"]` is invalid — cpu is an exclusive class.


### Added
- `deploy/omarchy/README.md`: headless Omarchy 4.5.0 GA install recipe
  (verified ISO, cidata unattended, the two undocumented gotchas:
  kernel `linux-omarchy`, empty `groups` leaves an unsudoable user) and
  the measured bare-metal status per platform.
- A seventh channel: Ollama inside the Omarchy VM — 25–29 tok/s on
  qwen3:4b through the gate, the fastest text route in the house.

### Found (and wrote down instead of fixing)
- `omarchy-local-ai` serves no CPU-class hardware: 17/17 recipes
  unavailable on a GPU-less aarch64 machine, experimental and retired
  included. The integration goes through their manual's recommended
  route (Ollama), not through their engine.

## Persona round: naming cannot buy watts the verdict did not grant

### Fixed
- `keep_named` let a client bypass the energy tier by spelling the
  expensive name (a 40 W 27B ran on a 15 W battery-buffer verdict — found
  by running five personas through the live gate). Naming is now routing
  *within* the granted watts: cheaper-than-granted is kept, dearer is
  rewritten down, unknown draw does not ride on a measured verdict.

## Stabilisation round: one verdict per question, everywhere

### Changed
- `/power` and the proxy now share the same overlays — stale signal,
  budget ledger, unknown draw — through one `budget_block` and one stale
  rule. Before this, `/power` could say yes while the proxy refused on
  staleness; the fix is one condition, not two (found by walking a full
  simulated day against the live three-host stack).
- The proxy's three payload-rewrite blocks collapsed into one; the
  explicit-naming rule into `keep_named`; the `"X-Power-Tier" in headers`
  flag-as-logic is gone.
- `seconds_to_midnight` uses calendar arithmetic, so a DST day of 23 or
  25 hours gets the `Retry-After` it deserves.
- `EnergyMeter` rounds one way (4 decimals) and refuses to refund
  negative charges; documented boundary: the ledger is process state,
  restart resets it — an alarm clock, not a vault.

### Fixed
- Test file had the `unittest.main()` guard mid-file (would run the suite
  at import) — moved to the end.

## Three hosts, one ledger: channels name hosts, energy counts watts-hours

### Added
- `CHANNELS_JSON` entries accept `models` (extra names routed verbatim to
  that channel) and `draw_w` (measured watts while serving). A model the
  table knows keeps its name through the verdict in text and vision
  alike: naming is routing, the verdict is permission.
- `POLICY_JSON.background_energy_budget_wh`: a daily Wh ledger for the
  background class, charged `draw_w × duration` per completed request,
  reset at midnight, hard stop when spent — the arithmetic of
  codecarbon/GreenMetrics-style accounting, implemented in stdlib.
  `/power` shows the ledger, responses carry `X-Power-Wh-Remaining`, and
  `/power` and the proxy now refuse identically when a background route
  has no measured draw.
- Live channels across three hosts: Mac MLX (27B text, VL vision, Haru
  voice), Jetson `bonsai-9b` (17 tok/s, bound `MODEL_SMALL`), Pi 5
  `bonsai-4b` (4.4 tok/s CPU) and `ax-vision` on the Axera AX650 hat
  (1.0 s round trip, 8 ms of it on silicon).

### Docs
- Decision records for naming-is-routing and the Wh budget; a draw table
  marks measured vs estimated numbers; `deploy/pi5/` (units + README).

## Jetson stabilisation round: measured power modes, quieter host

### Changed
- Power-mode sweep on the Orin Nano Super (INA3221 board rail, fixed
  prompt): MAXN_SUPER is best on tok/J (1.13) as well as tok/s — recorded
  in `docs/models.md` instead of guessed.
- Host trimmed for the lab role: Wi-Fi radio off (Ethernet carries the
  box), `haveged` disabled (kernel 5.15 CRNG), `fwupd` masked, swap moved
  from a foreign project folder to a dedicated 8 GB file in `/etc/fstab`,
  `unattended-upgrades` installed (security pockets only).

## The Jetson comes online: measured, with CUDA enforced

### Added
- `deploy/jetson/llama.service` gained a CUDA preflight (`--list-devices`
  loop, 60 s ceiling): the server now refuses to start when the GPU is
  missing instead of decoding silently on CPU at ~5× the joules per token
  (3.1 vs 16.4 tok/s, measured on an Orin Nano Super 8 GB).

### Changed
- KV budget in the unit matches an 8 GB device: `--ctx-size 4096
  --parallel 2` (the default 8192 × 4 reserved ~4 GB of unified memory).
- `docs/models.md` carries its first Jetson Orin numbers, host and pack
  named, replacing the "treat as unknown" placeholder.

## The channels get real: voice verdict on /power, vision shipped, talk.sh pre-flight

### Added

- `/power` answers a `voice` block (`allowed, reason, seconds, busy`) when
  a voice channel exists — the session verdict without occupying the slot.
  `talk.sh` in the haru-4b harness pre-flights it before loading a model.
- `workers/apple-text/vision/start.sh`: mlx-vlm serving
  Qwen2.5-VL-3B-Instruct-4bit on `:8081`; docs/models.md carries measured
  numbers (15.3 s first turn after start, 0.64–0.69 s warm through the
  gate, M2 Pro) where the row used to say "planned".
- `make serve-gate`: the workstation gate in one command
  (`:8091 -> :8090`, env-overridable).

### Fixed

- `make doctor` no longer TCP-probes voice channels: a quiet house is not
  a broken one, and warnings that lie train operators to ignore warnings.

### Verified end-to-end (simulated plant, real services)

  - text: interactive served (tier from live surplus), night refused 503/120
  - background: deferred at ~400 W (Retry-After 900), ran through Pi at 980 W
  - vision: refused in the dark, answered in the window, model rewritten
  - voice: grant, one slot (429), renew, dark revoke (410), orphan expiry,
    and a German conversation transcribed by Qwen3-ASR (0x17 GRANT in the
    haru protocol; fixed per-conversation ASR executor teardown upstream)

## The seam: job classes, a /power trend, and Pi as the reference harness

### Added

- `X-Job-Class: interactive|background` on chat requests (omitted =
  interactive, unknown = 400) and `?class=` on `/power`. Background work
  is paid for only by `batch_threshold_w`; the battery buffer and cheap
  tariff remain interactive allowances. Background refusals carry
  `background_retry_after_s` (default 900 s, policy-validated).
- `/power` now reports `trend` (least-squares surplus slope over retained
  samples) and `next_window_s` — the earliest nameable moment this class
  gets its yes, `null` whenever the answer would be a guess.
- `deploy/pi/models.json.example`: the gate as a Pi provider through
  Pi's documented OpenAI-compatible `models.json` mechanism.
- `scripts/agent_loop.py --runner pi` (default): queued tasks run as
  one-shot `pi --provider fluxibri --model <gate's model> --print`, the
  harness above the seam; `--runner chat` keeps the single-call path.
- `docs/harness-contract.md`: the seam written down — headers, refuses,
  410s, job classes, the three records at the interface, and what the
  gate will never do.

### Changed

- Architecture and decision records updated; `batch_threshold_w` now has
  the purpose its name always claimed.

### Consolidated

- `agent_loop.py` wakes at `next_window_s` when the trend names an
  earlier window than `Retry-After` (60 s floor): sleeping the default
  would miss windows that opened sooner. `Retry-After` remains the floor
  for model requests; the contract row says so.
- ACP bridge documentation now recommends `BONSAI_BASE_URL=…:8091/v1`
  with a workstation gate — the editor path rides through the decision
  like everything else; "the workstation has no gate" is retired.
- `docs/models.md`: the asm micro tier as gate small tier
  (`MODEL_SMALL=micro:asm-qwen3-0.6b`).
- `make doctor` names the bare-model-server case on `/power` 404 (the
  workstation gate lives on 8091); operations and AGENTS verification
  notes updated.

## One gate, N channels: vision routing, voice session grants, and an ambient agent

### Added

- `CHANNELS_JSON`: a channel table (base, capability, timeout) whose energy
  class follows from the capability — text bursts, vision forward passes,
  voice continuous draw. `MODEL_*` aliases accept a `channel:name` prefix;
  without `CHANNELS_JSON` the single `UPSTREAM_BASE` remains the whole table.
- Vision routing: an image-bearing chat body is metered by
  `decide_vision` and sent to the `MODEL_VISION` channel; without one it
  fails closed instead of detouring through the text model.
- Voice session grants: `POST /v1/session`, `/renew`, `/end` and
  `GET /v1/session/<id>`. One slot, a hard end, revoke on stale or dark,
  and no audio ever proxied — the grant names the voice server directly.
- `scripts/plant_sim.py`: one simulated household-day (clear-sky bell,
  OU clouds, a passing front, kettle and dishwasher, a battery that stops
  at its target so surplus spills) served on the exporter contract.
- `scripts/agent_loop.py`: the ambient agent pattern — act when `/power`
  allows, sleep the `Retry-After` otherwise, pending tasks are plain JSON.
- `GET /channels` on the gate; `make doctor` now TCP-probes every channel.

### Changed

- `docs/vision.md`, README, `docs/architecture.md`: "one gate in front of
  one model" becomes "one gate in front of the household's channels"; the
  decision records are in [docs/decisions.md](docs/decisions.md).

## An installer, a configuration check, and a contract test for the exporter

### Added

- `scripts/setup.py` with `make setup|status|start|stop|uninstall`: creates the
  venv, installs the pinned requirements, renders the LaunchAgent from the
  repository, and waits for `/healthz`. `--dry-run` prints every command.
- `deploy/workstation/com.fluxibri.bonsai-serve.plist.template`: the agent was
  previously written by hand into `~/Library/LaunchAgents`.
- `powergate/config.py` and `server.py --check [--env-file PATH]`: every
  configuration problem is reported at once, before a port is bound. The gate
  now refuses to start with gating on and no `ENERGY_ENDPOINT`.
- `scripts/exporter_check.py` and `make check-exporter URL=...`: applies the
  signal contract to a real endpoint, prints the gate's decision, and exits 1
  on a field the gate would skip.
- `docs/install.md`: both hosts, the three third-party integration points, and
  what an install deliberately does not do.
- Both systemd units check their input first: `powergate` runs
  `server.py --check` as `ExecStartPre`, `llama` requires the weight file.
  Both now have a start-limit, and `powergate` stops on SIGTERM with a log line.

### Changed

- `POLICY_JSON` is validated: unknown keys, non-ascending thresholds, token
  caps outside 1–4096 and a `battery_floor` above `battery_buffer` are errors.
- `--check` never prints `BYPASS_TOKEN`, only its length.
- The gate's environment is read once into a `Settings` object, so tests and
  `--check` exercise the same code path as the running server.
- `make test` now includes the configuration tests; `make test-tools` runs the
  exporter contract tests; `make verify-local` runs both.

## A documentation pass that found two defects

### Fixed

- `deploy/jetson/README.md` cloned the repository to `/opt/fluxibri/powergate`
  while `powergate.service` ran `server.py` from that directory — the unit
  would have answered `can't open file 'server.py'`. The checkout is now
  `/opt/fluxibri/src` and `WorkingDirectory` matches it.
- `docs/operations.md` still promised "one optional Compose file for a UI"
  weeks after the UI was removed.
- `docs/power-signals.md` labelled the 900 W tier "batch"; the gate names it
  `large` with the batch token budget.

### Changed

- `scripts/check_links.py` now validates heading anchors, not only files. A
  link to a section that no longer exists fails `make verify-local` instead of
  silently landing at the top of the page.
- `README.md` quickstart: `make plant` blocks, so the old three-command block
  could not be followed. It is now two terminals, and the chat example puts the
  gate in front of the MLX server on a second port.
- `docs/architecture.md` said "two processes" for a chain of three, and named
  only llama.cpp as the model server.

## Direction, checks, and a proxy fix

### Added

- `docs/vision.md` states what the layer is for, what "works" means, the
  stages (gate, workstation, Jetson, exporter, calibration) and the things it
  will never be. `docs/decisions.md` records eight shape decisions with the
  cost of each, so the same debates do not return.
- `scripts/doctor.py` and `make doctor`: probe the running chain from the
  outside — which service answers, the live decision, signal age, model list —
  and with `--acp` a real prompt through the bridge. One line per check, plus
  the command that fixes it.
- `powergate/test_server.py`: seven HTTP tests that start the real gate
  against a stub plant and a stub model — allow, token caps, refusal with
  `Retry-After`, stale signal, bypass token, `/power`, and the upstream path.
  The doubled `/v1` was found by writing them.

### Changed

- `docs/models.md` is the only model page: catalog, measured numbers, install,
  text-pack derivation and serving in one place. `docs/workstation-mlx.md` is
  gone, its content merged instead of copied.
- `README.md` and `AGENTS.md` start from the direction, not the inventory: what
  the thing is for, then the map, then how to check it.

### Removed

- `workers/apple-text/inkling/` (Colab T4, GCP L4, IAP tunnel) and
  `deploy/jetson/docker-compose.yml` (Open WebUI). Both contradicted rules this
  repository already had; details in `docs/decisions.md`.
- The Kubernetes-era history in this file (169 KB, ~3 500 lines). It is one
  paragraph and a pointer to git now.

### Fixed

- `powergate/server.py` runs from the repository root; it relied on being
  started from `powergate/` to import its own sibling.
- `powergate/server.py` joined `UPSTREAM_BASE` and the client path by plain
  concatenation. With the documented base `http://127.0.0.1:8080/v1` and an
  OpenAI client path `/v1/chat/completions` the upstream saw
  `/v1/v1/chat/completions` and answered 404 — a failure that looks like the
  model is missing. The join now drops the duplicate prefix.

## ACP provider end to end

### Added

- `workers/apple-text/bonsai/mlx_server.py`: a stdlib OpenAI-compatible server
  around the MLX packs (`/v1/models`, `/v1/chat/completions`, `/healthz`,
  JSON and SSE streaming, one generation at a time). This is the endpoint the
  ACP bridge points at on the workstation; the power gate keeps port 8090 on
  the Jetson.
- `make serve` runs the server in the foreground; a LaunchAgent
  (`com.fluxibri.bonsai-serve`) keeps it up across reboots and crashes.

### Changed

- The ACP bridge caps each model reply at 512 tokens (`BONSAI_MAX_TOKENS`),
  retries a refused connection three times, and names the command that starts
  the local server when it stays down. A doc page cannot open a socket; the
  message can.
- `docs/harness-acp-bridge.md` and `docs/models.md` document the
  server, the LaunchAgent and the shared-port split between workstation and
  Jetson. Verified end to end: bridge self-test against the real 27B pack
  returns "ok"; 7 × 8 = 56 through the same endpoint.

## Third-party refresh

### Changed

- `mlx-lm` 0.31.3 → 0.32.2 in the MLX environment, reinstalled with `uv` and re-verified against both packs (9B: 1.5 tok/s on a 2-token reply, 27B text pack: 0.6 tok/s incl. 6.4 s load). `mlx`, `mlx-vlm`, `transformers`, `huggingface-hub` and `jinja2` were already current; `huggingface-hub` stays at 1.33.0 because 2.4.0 is a major bump nothing here requires.

### Added

- `workers/apple-text/bonsai/acp_bridge.py`: an Agent Client Protocol agent that exposes the gate as a provider in DeepAI Code, with a four-tool loop (read, write, list, run), permission requests, cancellation, a bounded context, and a readable answer when the gate refuses for lack of surplus. Five protocol tests run against a stub model and a stub client; `make test-acp` covers them. See `docs/harness-acp-bridge.md`.
- `scripts/fake_plant.py` plus `make plant`: serves a synthetic PV/battery snapshot (steady or half-day curve) so the gate can be exercised without hardware.
- `models/README.md` documents the expected pack directories and sizes without tracking weights.
- `.editorconfig` for consistent whitespace across Markdown, YAML and the Makefile.

## Reduction to the inference layer

The repository now contains one service and the documents around it. Everything
that served the fleet, the platform, or the business is in the git history only.

### Removed

- Deleted the cluster surface: `deploy/k3s/` (396 files), `infra/`, the registry and Tekton pipelines, the Grafana/alerting stack, and `docs/` as a published MkDocs site.
- Deleted the platform surface: `services/`, `images/`, `config/`, `examples/`, `integrations/` (MCP servers, Claude plugin, hardware adapters, application packages), `products/`, `customer-projects/`, and the CI/check harness under `scripts/`.
- Deleted the native Pi agent harness (operator script, fixture tests, static contract checks, Gondolin profile) including `integrations/pi/runtime.lock.json`. It was maintained for a T14s that is no longer part of the plan.
- Deleted `_archive/go-control-plane/`; commit `88002f59c` holds the sources and the "what replaced what" table.

### Added

- `powergate/`: a standard-library HTTP gate that turns a balcony-plant snapshot (PV watts, house load, battery) into an allow/deny decision for OpenAI-compatible requests, with a table-tested policy module and a documented JSON contract.
- `deploy/jetson/`: systemd units and an environment template.
- `docs/`: architecture, power signals, models, operations, and the Apple Silicon MLX page moved from the old how-to tree.
- `make verify-local` runs the policy tests, the ACP bridge tests, and the link check.

## Control-plane retirement

### Removed

- Archived the Go control plane (`cmd/`, `pkg/`, `internal/`, `proto/`, `hack/`, `testhelpers/`, `products/energy-scheduler/`, `go.mod`, `go.sum`) into an archive directory (since deleted; commit `88002f59c` holds it). It had not been built since March 2026 and duplicated LiteLLM, K3s, and Open WebUI.
- Removed the Go, TUI, and native Pi build lanes from the `Makefile`, together with the T14s-specific throttling and contract targets. `make verify-local` now renders Compose, runs hygiene, and runs the docs and K8s checks when `mkdocs` and `kustomize` are installed.
- Deleted root session artifacts with no inbound references: `implementation_plan.md`, `SUSTAINABLE_ARCHITECTURE_SUMMARY.md`, `HARDCODED_VALUES_AUDIT_REPORT.json`, `exclude-esprimo.yaml`, `open-webui-config-backup.yaml`, `open-webui-deploy.yaml`, `setup_webui.py`, and the unreferenced `frames/` stills.

## Local LLM on Apple Silicon

### Added

- Added the canonical how-to for running Ternary Bonsai 2.5 27B and Bonsai 2 9B on Apple Silicon via MLX, covering the text-pack derivation and the measured throughput.

## Earlier history

Before the reduction this repository was something else: a K3s fleet, a Go
control plane, an Open WebUI/Cognee ingestion stack, and a Pi agent harness.
All of it is gone from disk on purpose — commit `ac13340ca` is the cut, and
`git log --before=2026-11-25` still holds every entry. Keeping those records
here as well would describe a product this repository no longer is.
