# Omarchy as a host, Fluxibri as the gate

Fluxibri does not compete with Omarchy — Omarchy is the OS, the agent
launchers and the model servers; the gate is the one in front of them that
says *now* or *not now* from the sun. This directory records the measured
state of that seam (2026-11-30).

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

The VM serves models through **Ollama 0.35** (`pacman -S ollama` from the
`omarchy` repository, loopback `:11434`). A host-side `ssh -L` tunnel
publishes it at `127.0.0.1:11435`, and the gate routes it as a normal
channel:

```json
"omarchy": {"base": "http://127.0.0.1:11435/v1", "capability": "text",
            "models": ["qwen3:4b"], "draw_w": 10.0}
```

Measured through the gate (2026-11-30, QEMU/HVF, 4 vCPU of an Apple
Silicon core, qwen3:4b Q4, 120-token completion): **25–29 tok/s** —
fastest text channel in the house, and still only an *estimate* of watts
(the VM shares the host; `draw_w: 10` marked estimated like the Pi row).

## Why not `omarchy-local-ai` (their engine, our hardware)

Their engine — the digest-pinned Podman runtimes with per-chip
### Staying current (the freshness protocol)

Omarchy moves fast: the community lands fixes daily, and the 4.6 line is in
release candidates (rc1 shipped 27.11.2026, ~1100 commits over 4.5.0; GA is
expected mid-December on the 4.5 rc→GA cadence — no aarch64/Pi/Jetson
support yet, that is the 4.6 territory). The VM tracks the channel:

```bash
ssh -i /tmp/omarchy/id_omarchy -p 2202 codeai@127.0.0.1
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

Version truths checked live: upstream `omarchy-local-ai` was 0 commits
behind their master on our checkout (fresh as of today); the omarchy repo's
latest stable is **4.5.0-3** (channel `pkgs.omarchy.org/stable` serves only
the stable line), releases `v4.6.0-rc1` are prerelease-only on GitHub.

measurements — is the better long-term seam. Evidence from the VM session:

- `./omarchy-local-ai list --json --experimental --retired` on a
  GPU-less aarch64 machine: **17/17 recipes report
  “No supported GPU found on this machine”**; there is no CPU recipe,
  retired or experimental. The engine itself must be installed from its
  checkout (`python3 ≥ 3.11` + `podman` + `crun`); no package exists in
  the 4.5 `omarchy` repo yet.
- That means: nothing for the Pi 5 (no GPU), nothing for the VM, and the
  supported `gpus` classes are DGX/RTX Spark and discrete NVIDIA/AMD —
  **not** the Jetson Orin (T234 iGPU on a downstream kernel).

So on this hardware Ollama is the way *into* the Omarchy product — the
route their own manual recommends for local models — and the gate simply
eats its loopback OpenAI endpoint.

## The two contributions (2026-11-30, prepared and hardware-verified)

- `plugin-fluxibri/` — the bar widget: tier dot, surplus, Wh ledger and
  window countdown from `/power`. `omarchy plugin validate` passes (rc=0),
  qmllint has no errors beyond the Quickshell alias warnings the build
  resolves at runtime. Visual smoke needs a graphical session.
- `contribute/` — the PR stack for `omarchy-local-ai` (upstream checked
  2026-12-06: no conflicting commits since our base 5767575; master stays
  current): an exclusive `gpus = ["cpu"]` runtime (mixed classes are
  rejected by their own validator), a Qwen3-4B recipe, and measurements in
  `contribute/measurements/` that their `list --json` renders on the
  boards: Pi 5 `available: true`, decode 1.40 tok/s long-context, prefill
  14.95, cold load 39 s; Jetson Orin CUDA 18.26 tok/s decode, 660 prefill
  as capability evidence for a tegra runtime they do not ship yet.
  `PR_BODY.md` holds the open questions (multi-arch image, `best` skipped
  for cpu runtimes, review reuse) plus the second finding: the engine
  *runs* on L4T (Python 3.11), but its RAM policy adds a hardcoded
  "+8 GiB for the desktop", which excludes headless 8 GB boards wholesale.
  Submission needs the user's GitHub fork; everything is staged in the
  VM's `~/omarchy-local-ai` and mirrored here.

## Bare-metal status per platform

| platform | Omarchy | local-ai engine | Fluxibri channel |
|---|---|---|---|
| workstation Mac | VM only (Asahi bare-metal is 4.6 territory) | n/a in VM | ollama/qwen3:4b via tunnel ✓ |
| Raspberry Pi 5 | no boot target in 4.5/4.6-rc1 | 0 CPU recipes | native llama.cpp :8083 (4.4 tok/s) |
| Jetson Orin Nano | not supported (downstream kernel) | T234 not a gpu class | native llama.cpp CUDA :8080 (17.4 tok/s) |
| Snapdragon laptop | “soon”, 4.6 GA expected | unknown | — candidate: first real Omarchy host |

When the Snapdragon laptop joins: write the ISO + this directory’s cidata
recipe to USB, install unattended, attach the `omarchy` channel to its
Ollama — the gate side needs no changes.

## What this does not change

Rule 7 stays: all of this is local. The gate refuses when the sun is
gone, whether the channel is a Jetson, a Pi, or an Omarchy VM.
