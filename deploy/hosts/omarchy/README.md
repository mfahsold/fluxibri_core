# Omarchy as a host, Fluxibri as the gate

Fluxibri does not compete with Omarchy — Omarchy is the OS, the agent
launchers and the model servers; the gate is the one in front of them that
says *now* or *not now* from the sun. This directory records the measured
state of that seam (last verified 2026-12-01).

## What was installed and how it runs today

An Omarchy 4.5.0 (aarch64, gpg-verified against the Omarchy key) headless
VM on the workstation Mac via QEMU/HVF:

- Unattended install through a `cidata` NoCloud drive (`user_configuration.json`
  + `user_credentials.json` + `authorized_keys`, per
  <https://omarchy.org/manual/unattended-installs/>). Two findings the
  official docs do not mention:
  - the kernel entry must be `linux-omarchy`, not the generic `linux`
    (`/root/omarchy_kernel` on the live image carries the right name);
  - `"groups": []` in the credentials installs a user that cannot sudo:
    the ISO's `07_<user>` sudoers rule needs a password, and the installer
    leaves the account locked unless the group list matches what it expects.
    Boot the live ISO, chroot, `chpasswd` (or add a dev NOPASSWD drop-in).
- The installer UI draws on tty1 only; serial shows kernel/systemd. For a
  headless run, seed cloud-init with an SSH key and watch the install
  through SSH — including `/var/log/omarchy-install.log` and
  `/run/omarchy-install/state.json` (phases, errors).

Two entry paths from the gate into that machine:

**1. The engine's model — omarchy's own distribution (2026-12-01).**
The engine publishes a shared recipe behind omarchy's standard verbs —
`omarchy models share qwen3-4b-llamacpp` answers
`https://<guest-tailnet-name>/local-ai/qwen3-4b-llamacpp/v1` — so no
host plumbing of ours stays in the path. The recipe key only leaves the
guest over ssh, and `scripts/omarchy_pair.py` fetches it and prints the
channel ready to paste:

```json
"omarchy": {"base": "https://…ts.net/local-ai/qwen3-4b-llamacpp/v1",
            "capability": "text", "timeout_s": 600, "draw_w": 10,
            "headers": {"Authorization": "Bearer …"}}
```

Full bring-up sequence in
[Distribution omarchy's way](#distribution-omarchys-way-share-pair-network-2026-12-01)
below.

**2. Ollama — the standing channel (fallback).** Ollama 0.35
(`pacman -S ollama`, loopback `:11434`) with qwen3:4b, published host-side
through an `ssh -L` tunnel at `127.0.0.1:11435` — since 2026-12-01 the
lease opens and closes that forward itself while it is open:

```json
"omarchy": {"base": "http://127.0.0.1:11435/v1", "capability": "text",
            "models": ["qwen3:4b"], "draw_w": 10.0}
```

Measured through the gate (2026-11-30, QEMU/HVF, 4 vCPU of an Apple
Silicon core, qwen3:4b Q4, 120-token completion): **25–29 tok/s** —
fastest text channel in the house, and still only an *estimate* of watts
(the VM shares the host; `draw_w: 10` marked estimated like the Pi row).

**2. The engine — on demand, behind the gate's ledger (next section).**

## Distribution omarchy's way: share, pair, network (2026-12-01)

Omarchy 4.6 distributes models itself, and that is the whole scope of
"other machines use my model" in this house — driven, not replaced:

- `omarchy models share <recipe>` puts the running model on the tailnet
  (`http://tailscale serve` route at `/local-ai/<recipe>`, plus a public
  listing at `/local-ai/models.json` a peer fetches to discover it);
- the recipe key has exactly **one** exit: `share --export` over ssh,
  which is what `omarchy models pair <host>` runs from the other side.
  We do the same fetch (`scripts/omarchy_pair.py`) because the gate is
  not an omarchy app;
- a machine that is *asking* counts as using the model
  (`ACTIVE_CLIENT_MS`, `clients.json`), which is the same lock
  `stop --unless-used` already honours — the engine's accounting and the
  lease's release agree without us arbitrating.

What Fluxibri wired around it:

- **`--share` on the lease** (on in the LaunchAgent template): the moment
  the sun pays for the running model, it is listed on the tailnet.
  `shares.json` keeps the registration across runs; without a signed-in
  tailscaled it costs one honest log line.
- **`scripts/omarchy_pair.py`** prints the paste-ready CHANNELS_JSON
  channel (base + key in `headers`) and probes the listing, so the key
  is transcribed once, by a tool, rather than by hand.
- **The gate reads a channel's key from the channel**, not from callers:
  `headers` are merged in `forward()` and a header the caller sent
  themselves wins (the engine plays the same trick with `params` in the
  body). `/channels` never echoes `headers` — the key exists in exactly
  one place, `~/.fluxibri/powergate.env`.
- **Everything durable now lives under `~/.fluxibri/`**: guest disk, OVMF
  vars and serial logs (`omarchy/`), the ssh key (`id_omarchy`). It all
  sat in `/tmp` — one reboot and the Mac would have lost the guest and
  the only key into it. Found while wiring share; fixed in the same pass.

Bring it up in this order:

1. Guest, once: `tailscale up` (sign-in URL in a browser) **and**
   `sudo loginctl enable-linger codeai` — without linger the engine's
   model dies with every ssh session (found live 2026-12-01: the unit
   reached `active`, then `systemd-exit.service` took the container and
   its ports down with the login).
2. Acquire: `scripts/omarchy_lease.py --once --share` (first run also
   does the engine's `use` download; expect the host guards on a busy
   Mac — reclaimable *and* free swap must pass, see the guard note).
3. Mac: `scripts/omarchy_pair.py > /tmp/omarchy-channel.json`, paste the
   printed object into `CHANNELS_JSON` in `~/.fluxibri/powergate.env`.
4. `launchctl kickstart -k gui/$(id -u)/com.fluxibri.powergate`, then
   `python3 scripts/doctor.py --url http://127.0.0.1:8091` (it TCP-probes
   every channel; plain `make doctor` checks the model server instead)
   and `make ask Q=… MOD="omarchy:qwen3-4b-llamacpp" T=300` while the
   lease is open (`MOD` routes, `T` is the wait — a thinking model on a
   loaded host needs both).

A request routed to the omarchy channel while the lease is closed
answers 502 upstream and says so — the gate does not open the guest
to answer one prompt; that is what `class=background` decides first.

Status (2026-12-01, full chain walked end to end): tailscaled signed
in, engine recipe set up and running, the key fetched by
`omarchy_pair`, and one real answer walked the whole route — gate →
channel → forward → container: `make ask MOD="omarchy:qwen3-4b-llamacpp"`
answered *Sommer* in 47 s. `models share` registers (`share --export`
lists the recipe) but **HTTPS serve is an account plan limit**: a
manual `tailscale cert` answers "your Tailscale account does not
support getting TLS certs". Until the plan carries certificates the
tailnet listing stays empty and the lease's port-forward is the way
in; the pairing script probes exactly that listing and says which
state it found.

## On-demand: occupying CPU/GPU only while the sun pays

`scripts/omarchy_lease.py` is the actuator that makes the gate's
background refusal physical. It polls `GET /power?class=background`
(every 30 s, standard library only) and drives Omarchy's own standard
verbs over SSH — no queue, no database, no server of its own:

| gate says | lease does |
|---|---|
| allowed (surplus + Wh ledger room) | if the guest is down, boot it; if the recipe is not set up, `use <recipe> --detach` (first time downloads image + weights); wait with `status --json` until the unit is `active` — start time is irrelevant by design |
| refused once | keeps the lease (a cloud crossing the panel is not a state change) |
| refused twice, stale answer, or gate unreachable | `stop --unless-used <recipe>`, then `poweroff` — the model leaves RAM and the guest stops holding host RAM, too. Unknown answers release *immediately*: fail closed, like the gate |
| `--force-close` | release on the first cycle (operator lever) |

Commands:

```bash
python3 scripts/omarchy_lease.py --once           # one cycle, prints its state
python3 scripts/omarchy_lease.py --dry-run        # print ssh/boot actions, touch nothing
python3 scripts/omarchy_lease.py --force-close --once   # release now, then exit
python3 scripts/setup.py --install-omarchy-lease  # as a LaunchAgent (optional!)
```

The service is deliberately *not* part of `install.sh` / `--install-gate`:
it only makes sense where an Omarchy machine exists, and it holds no
configuration — the gate is all the knowledge it needs; `~/.fluxibri/powergate.env`
is never touched.

**Standards followed (picked up without changes):**

- The engine's standard verbs are *their* verbs: `use` / `start` /
  `stop --unless-used` / `status --json`. On 4.6 the surface is
  `omarchy models …` (engine packaged as `omarchy-local-ai` →
  `/usr/bin/omarchy-models`); on today's 4.5-era guest it is the engine
  checkout at `~/omarchy-local-ai`. The lease probes which spelling the
  guest offers (`--engine auto|product|checkout`) — the 4.6 upgrade moves
  it over by itself, with no code change here.
- The status vocabulary is `unit`/`sub_state` exactly as the panel maps it
  (`active` → running, `activating` → loading, …).
- `hold` is deliberately unused: it exists so `stop --unless-used` spares
  a model *an app* keeps — here the lease itself is the keeper.

**Three live guardrails (found on the bench, 2026-12-01):**

- *Host RAM guard.* The coding environment alone can hold 10+ GiB of a
  16 GB Mac. The lease refuses to boot the guest while the host has under
  **3 GiB reclaimable** (`vm_stat` free+inactive+speculative+purgeable)
  and says so in its log — the session that is already there keeps the RAM.
- *Host swap guard.* Reclaimable lies when swap is already full: measured
  a healthy guest answering at **14 tokens in 30 s** because its pages sat
  in used swap (host 19.9/20.5 GB used). Boot needs **≥ 1 GiB free swap**;
  an open lease gives the guest back below **512 MiB** — a model that
  answers at thinking speed helps the sun budget and the ledger, not
  either, at 0.5 tok/s.
- *Guest size is the engine's floor, not a preference.* The engine's RAM
  policy reserves 8 GiB "for the desktop"; `qwen3-4b-llamacpp` reports
  3.5 GiB peak, so the guest must start with **13 GiB** (`OMARCHY_VM_MEM`)
  or `use` is refused before anything is downloaded. That hard floor is
  the second open question in `contribute/PR_BODY.md` (headless VMs and SBCs
  should not pay a desktop reserve).

**The lease owns the port-forward (2026-12-01).** While a lease is open
it holds the `ssh -L 127.0.0.1:11435` that the channel base names
(pidfile `~/.fluxibri/omarchy/tunnel.pid`, so any later
`--force-close` — even from another process — takes it down); release
closes it before the guest powers off, and a listener the lease did not
open is left alone. One owner for the whole omarchy path: VM, model,
tunnel, share offer.

**Proof state (2026-12-01):** release path live-proven end to end (force-close →
tunnel down → stop attempt → `poweroff`, guest down); boot at 13 GiB +
ssh + engine discovery proven; `use` downloaded and ran on the real
guest; **one full question walked gate → channel → tunnel → container**
(`make ask MOD="omarchy:qwen3-4b-llamacpp"` → *Sommer*, 47 s under host
memory pressure); `models share` registers but HTTPS serve waits on
account TLS certificates (plan limit, see status above). The lease
LaunchAgent is installed and refused its first boot honestly ("2751
MiB reclaimable < 3072") — the guard works as a service, not only by
hand. 37 unit tests in `scripts/test_omarchy_lease.py` cover the decision core.

## Why not `omarchy-local-ai` as the standing channel (their engine, their hardware)

Still true on today's guest, and the reason the standing channel is Ollama:

- `./omarchy-local-ai list` on a GPU-less aarch64 machine: **17/17 recipes
  report "No supported GPU found on this machine"** — there is no CPU
  recipe upstream (retired or experimental). The engine otherwise needs
  `python3 ≥ 3.11` + `podman` + `crun`, which the guest now has.
- The supported `gpus` classes are DGX/RTX Spark and discrete NVIDIA/AMD —
  **not** the Jetson Orin (T234 iGPU on a downstream kernel).
- Its RAM admission adds a hardcoded `+8 GiB for the desktop`, which
  excludes headless 8 GB boards wholesale and forces the 13 GiB VM floor
  above (filed in the PR).

So on this hardware Ollama is the way *into* the Omarchy product — the
route their own manual recommends for local models — and the gate eats its
loopback OpenAI endpoint as a normal channel. Our CPU-class contribution
(`contribute/`, PR #151, open) is what turns the engine into a standing
option for SBCs; until it merges, the engine path stays on-demand only.

### Staying current (the freshness protocol)

Omarchy moves fast: the community lands fixes daily. The 4.6 line is in
release candidates (**rc2 shipped 2026-12-01**, GA expected mid-December on
the 4.5 rc→GA cadence). What 4.6 changes for us, verified 2026-12-01:

- `omarchy agent local …` **renamed to `omarchy models …`**; the engine is
  a package now (`omarchy-local-ai` → `/usr/share/omarchy-local-ai`,
  wrapper `omarchy-models`). The lease's engine probe above exists for this.
- New standard verbs our lease may later use directly:
  `omarchy models memory --json`, `harness [pi|opencode|qwen]`, `share`
  (tailnet), `update --detach`.
- ISOs: x86_64, **aarch64** and **Snapdragon** (rc2, sha256 on the release
  page); Pi 4 work is visible in the changelog but no release promise yet.

The VM tracks the channel:

```bash
ssh -i ~/.fluxibri/id_omarchy -p 2202 codeai@127.0.0.1
omarchy update -y                        # the supported path; do NOT pacman -Su directly
```

**Gotchas found live (worth a PR upstream):**

- `omarchy update` in a headless ssh session dies early: its transcript
  wrapper and the i18n helper disagree about `OMARCHY_PATH` under `set -u`
  (`omarchy-i18n: line 47: unbound variable`), and the TUI box draws into
  nothing. Workaround until fixed: `sudo env OMARCHY_ALLOW_DIRECT_PACMAN=1
  pacman -Syu` plus a manual `systemctl --user start ollama` — the guard hook
  documents this escape hatch itself.
- After any update, check Ollama: it runs as a **user** unit here, and the
  update restarts it only sometimes.

Version truths checked live (2026-12-01): upstream default branch still
`master`, our `contribute/` base `5767575` still mergeable; omarchy stable
line 4.5.0-3, 4.6 prerelease-only.

## The two contributions (2026-11-30, prepared and hardware-verified)

- `plugin-fluxibri/` — the bar widget: tier dot, surplus, Wh ledger and
  window countdown from `/power`. `omarchy plugin validate` passes (rc=0),
  qmllint has no errors beyond the Quickshell alias warnings the build
  resolves at runtime. Visual smoke needs a graphical session.
- `contribute/` — the PR stack for `omarchy-local-ai` (**open** as
  `omacom/omarchy-local-ai#151`, checked against upstream master
  2026-12-01: no conflicts since our base `5767575`): an exclusive `gpus = ["cpu"]` runtime (mixed classes are rejected by
  their own validator), a Qwen3-4B recipe, and measurements in
  `contribute/measurements/` that their `list --json` renders on the
  boards: Pi 5 `available: true` (at 16 GB), decode 1.40 tok/s long-context,
  prefill 14.95, cold load 39 s; Jetson Orin CUDA 18.26 tok/s decode, 660
  prefill as capability evidence for a tegra runtime they do not ship yet.
  `PR_BODY.md` holds the open questions (multi-arch image, `best` skipped
  for cpu runtimes, review reuse) plus the second finding: the engine
  *runs* on L4T (Python 3.11), but its RAM policy adds a hardcoded
  "+8 GiB for the desktop", which excludes headless 8 GB boards wholesale.
  Everything is staged in the VM's `~/omarchy-local-ai` and mirrored in
  `contribute/`.

## Bare-metal status per platform

| platform | Omarchy | local-ai engine | Fluxibri channel |
|---|---|---|---|
| workstation Mac | VM only; Apple Silicon bare metal = `omacom/omarchy-mac` on Asahi Alarm (**M1/M2**, community, no M3/M4 route; upstream aarch64 support request #7960 unanswered) | n/a in VM | ollama/qwen3:4b via tunnel ✓ (standing) + engine lease (on demand) |
| Raspberry Pi 5 | no boot target in 4.5/4.6-rc2 yet (Pi 4 work in progress upstream) | 0 CPU recipes until PR #151 | native llama.cpp :8083 (4.4 tok/s) |
| Jetson Orin Nano | not supported (downstream kernel) | T234 not a gpu class | native llama.cpp CUDA :8080 (17.4 tok/s) |
| Snapdragon laptop | rc2 ships `omarchy-4.6.0-rc2-snapdragon.iso` — first official non-x86 line | unknown even on 4.6 | — candidate: first real Omarchy host |

When the Snapdragon laptop joins: write the ISO + this directory's cidata
recipe to USB, install unattended, attach the `omarchy` channel to its
Ollama — the gate side needs no changes, and the lease points at the metal
instead of a guest (its SSH target is a flag, not a VM assumption).

## What this does not change

Rule 7 stays: all of this is local. The gate refuses when the sun is
gone, whether the channel is a Jetson, a Pi, or an Omarchy VM.
