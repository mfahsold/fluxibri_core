---
title: "Decisions"
summary: "The choices that shape this repository, and what each one costs"
updated: 2026-11-25
---

# Decisions

Short records, newest first. Each one exists because the alternative was
proposed and rejected; the cost column is the part that gets forgotten.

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

**Decision.** Removed `scripts/local-llm/inkling/` (Colab, GCP L4, IAP tunnel)
and the optional Open WebUI Compose file.

**Why.** Both were exceptions to rules this repository already had: run on the
plant's own power, and keep no UI here. An exception that is never exercised
rots — the L4 path needed a billing account and a tunnel nobody maintains.

**Cost.** No "try it on a free T4" path any more. If the local host is busy,
there is no second place to run.

## 2026-11-25 — The editor integration is an ACP bridge

**Decision.** `scripts/local-llm/bonsai/acp_bridge.py` speaks Agent Client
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
