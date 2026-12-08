# Omarchy as a host, Fluxibri as the gate

Fluxibri does not compete with Omarchy — Omarchy is the OS, agent launchers
and model servers; Powergate is the energy-aware decision point in front of
configured channels. This guide describes a reusable integration pattern, not
a live host inventory. Omarchy installers and command names change quickly;
verify current upstream documentation before installing or upgrading.

## Reference deployment and headless installation notes

A historical test used an aarch64 headless Omarchy guest under QEMU/HVF. The
following are reproducible setup observations, not live support guarantees:

- The unattended installer uses a `cidata` NoCloud drive with
  `user_configuration.json`, `user_credentials.json` and `authorized_keys`,
  following <https://omarchy.org/manual/unattended-installs/>. Check the
  current upstream image for the kernel entry it expects and ensure the
  configured user receives the required administrative access.
- The installer UI may be available only on a virtual console. For a headless
  installation, seed an SSH key and inspect the install log/state files using
  the paths documented by the current image.

Two integration paths from Powergate to a configured Omarchy channel:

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

**3. The engine — on demand, behind the gate's ledger (next section).**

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
   `sudo loginctl enable-linger <user>` — without linger the engine's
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

The pairing and channel routes must be tested on the target installation.
A successful gated response verifies only that specific route and time; it
does not imply current host availability or a supported Tailscale plan. Check
that the chosen distribution path is reachable and authenticated before
adding it to `CHANNELS_JSON`.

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

**Host and guest guardrails:** the lease checks reclaimable memory and free
swap before booting, and releases a guest that falls below the configured
keep threshold. The engine may also impose a minimum memory size. These
values are conservative defaults, not universal hardware limits; measure
headroom and check the upstream admission policy on the target host before
enabling the lease.

**The lease owns the port-forward (2026-12-01).** While a lease is open
it holds the `ssh -L 127.0.0.1:11435` that the channel base names
(pidfile `~/.fluxibri/omarchy/tunnel.pid`, so any later
`--force-close` — even from another process — takes it down); release
closes it before the guest powers off, and a listener the lease did not
open is left alone. One owner for the whole omarchy path: VM, model,
tunnel, share offer.

**Verification scope:** the lease's decision logic is unit-tested in
`scripts/test_omarchy_lease.py`. A deployment should separately validate boot,
SSH reachability, engine discovery, gated routing, release behavior and the
selected sharing/authentication path. Record current evidence locally; do not
publish logs, host inventories, keys, or household energy readings.

## Why not `omarchy-local-ai` as the standing channel (their engine, their hardware)

Still true on today's guest, and the reason the standing channel is Ollama:

- A dated check of the upstream recipe list on a GPU-less ARM64 host found no
  compatible CPU recipe. The engine's runtime requirements and recipe
  availability can change; consult current upstream documentation.
- Accelerator support is host- and kernel-specific; do not infer support for
  integrated GPUs from support for another NVIDIA/AMD device class.
- RAM admission and minimum guest sizes depend on the current engine release
  and host profile; check upstream policy before allocating a VM.

Ollama is one possible Omarchy channel; select and validate the route that
fits the target host. Powergate accepts only the configured local endpoint.

### Staying current (the freshness protocol)

Omarchy moves quickly. The following dated interface notes are historical;
check current release documentation before relying on them:

- `omarchy agent local …` **renamed to `omarchy models …`**; the engine is
  a package now (`omarchy-local-ai` → `/usr/share/omarchy-local-ai`,
  wrapper `omarchy-models`). The lease's engine probe above exists for this.
- New standard verbs our lease may later use directly:
  `omarchy models memory --json`, `harness [pi|opencode|qwen]`, `share`
  (tailnet), `update --detach`.
- ISOs: x86_64, **aarch64** and **Snapdragon** (rc2, sha256 on the release
  page); Pi 4 work is visible in the changelog but no release promise yet.

For a VM deployment, track the supported release channel:

```bash
ssh -i ~/.fluxibri/id_omarchy -p 2202 <user>@127.0.0.1
omarchy update -y                        # the supported path; do NOT pacman -Su directly
```

**Historical headless-update caveat:**

- `omarchy update` in a headless ssh session dies early: its transcript
  wrapper and the i18n helper disagree about `OMARCHY_PATH` under `set -u`
  (`omarchy-i18n: line 47: unbound variable`), and the TUI box draws into
  nothing. Workaround until fixed: `sudo env OMARCHY_ALLOW_DIRECT_PACMAN=1
  pacman -Syu` plus a manual `systemctl --user start ollama` — the guard hook
  documents this escape hatch itself.
- After any update, check Ollama: it runs as a **user** unit here, and the
  update restarts it only sometimes.

The compatibility observations above may no longer apply to current
releases; verify upstream behavior before relying on them.

## Fluxibri integration

`plugin-fluxibri/` contains an optional Quickshell bar widget displaying tier,
surplus, energy ledger and window countdown from `/power`. Validation and
visual checks should be repeated against the target Quickshell version.

## Platform compatibility notes

Host compatibility changes with Omarchy releases, kernels and accelerator
support. Do not treat historical device names or model measurements as a
current compatibility matrix. For a new host, verify the upstream installer,
architecture and supported accelerator classes, then test the worker and
Powergate route independently. A future host can be targeted directly over
SSH; the lease does not require QEMU.

## What this does not change

Rule 7 stays: all of this is local. The gate refuses when the sun is
gone, whether the channel is a Jetson, a Pi, or an Omarchy VM.
