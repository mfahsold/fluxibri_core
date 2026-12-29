# T14s Hexagon NPU & ARM64 Workers (`:8087`, `:8089`, `:8096`)

ThinkPad T14s Gen 6 (Snapdragon X Elite, Ubuntu ARM64) running
`Qwen3.5-4B-Q4_0` (`:8087`, 3-HTP) on the Qualcomm Hexagon HTP v73 NPU plus
on-demand `Qwen4-35B-A3B-AD-IQ2-Quality-v3` (`:8089`) and `Dust` 3D (`:8096`)
Oryon CPU lanes behind the workstation Powergate (`:8091`). (The earlier 4-HTP
9B lane `:8098` was retired as Pareto-dominated by `t14s-npu` + `t14s-cpu`.)

## Role in the Fleet

- **Fast NPU channel:** `t14s-npu` (`http://<t14s-host>:8087/v1`, `draw_w: 15.0`,
  model `qwen3.5-4b`, 3-HTP `HTP0,HTP1,HTP2`, ~11.1 tok/s decode, ~148–204 tok/s prefill)
- **35B MoE CPU channel:** `t14s-cpu` (`http://<t14s-host>:8089/v1`, `draw_w: 35.0`,
  model `qwen4-35b-a3b` / `AD-IQ2-Quality-v3`, ~12.9 tok/s decode with thinking enabled)
- **3D model generation channel:** `t14s-3d` (tunneled loopback `:8097` -> `:8096`,
  `host_group: "t14s"`, `draw_w: 35.0`, model `dust-research-v1-9b`, `llama-cpp`)

## Install / Update

From the workstation checkout:

```bash
make install-t14s HOST=user@t14s-host RESTART=1
```

The SSH target can be kept once in `~/.fluxibri/hosts.json` (operator data,
never committed) instead of passing `HOST` every time:

```json
{"t14s": "user@t14s-host"}
```

Then `make install-t14s RESTART=1` resolves the host from that file.

This syncs the committed tree to `~/fluxibri_core`, streams the static
`aarch64-unknown-linux-musl` bare-metal binaries (`fluxibri-on-demand`,
`fluxibri-ax-vision`, `fluxibri-control`) into
`~/fluxibri_core/build/cargo.noindex/release/` (falling back to native Cargo on
the host if cross-compilation is skipped), writes `.fluxibri-release`, installs
the user-level systemd units (`fluxibri-cdsprpcd.service` and the shared
`deploy/templates/fluxibri-worker@.service` template) plus the single-source
declarative JSON worker profiles from `deploy/hosts/t14s/workers/*.json`
(`fluxibri-worker@{npu,cpu,3d}.service`), stops and disables any retired legacy
`fluxibri-worker@{lfm3,npu-8b,qwen4,dust}.service` units before restarting
`fluxibri-cdsprpcd.service`, reloads
`systemctl --user`, and probes `http://127.0.0.1:8087/healthz`.

All three worker instances run through `scripts/worker_profile.py exec`, which
validates the JSON profile under `~/.config/fluxibri/workers/<name>.json` and
directly `exec`s `%h/fluxibri_core/build/cargo.noindex/release/fluxibri-on-demand`
and `llama-server` without untracked `~/llama.cpp/abmod/*.sh` wrapper scripts —
no Python interpreter or shell wrapper stays in front of the standby ports.
Per-instance environment overrides can be placed in
`~/.config/fluxibri/workers/<name>.env` (and `~/.fluxibri/t14s.env` for
`fluxibri-cdsprpcd.service`).

One dedicated user systemd unit (`fluxibri-cdsprpcd.service`) supervises the
shared Qualcomm FastRPC CDSP daemon (`cdsprpcd`) cleanly under `journald` and
declares `Wants=fluxibri-worker@npu.service`. The 3-HTP 4B lane occupies 3 of
the CDSP's 11 non-secure 32-bit SMMU context banks (`3,968 MiB` IOVA per bank)
without IOVA collision.

Ensure user lingering is enabled once on the host so the service stays up
across SSH logouts:

```bash
loginctl enable-linger "$USER"
```

## Known Platform Behaviour

The CDSP firmware (`qcom/x1e80100/LENOVO/21N1`, build `00078`) raises a
`sleep_statsi.c:537` assertion when it first enters sleep after a boot. On
every boot that outlasts the first minutes, the kernel logs one
`crash detected in cdsp` within the first nine minutes, recovers the DSP in
under a second, and the DSP then runs for days. The crash precedes the NPU
service, which is why it does not reach Fluxibri. Confirm the DSP before
NPU work, and expect a service restart if a crash ever lands mid-session:

```bash
cat /sys/class/remoteproc/remoteproc*/state   # adsp and cdsp: running
journalctl -k -b | grep -E "cdsp|sleep_stats"
```

`gcc-x1e80100`/`gpucc` `sync_state() pending due to 3d6a000.gmu` about 20 s
after boot is a missing GMU driver binding, not a Fluxibri problem.

## FastRPC fork fixes (`~/llama.cpp/abmod/fastrpc-qm`)

The Hexagon lanes use a locally built FastRPC fork at
`~/llama.cpp/abmod/fastrpc-qm` with Queue Monitor support. Apply
`patches/fastrpc-qm-root-cause-fix.patch` from this directory before rebuilding
it, then install the library and daemon with:

```bash
make -C ~/llama.cpp/abmod/fastrpc-qm/src -j"$(nproc)"
make -C ~/llama.cpp/abmod/fastrpc-qm/src install
```

A full top-level `make install` also tries to install a sysusers file into
`/usr/lib`, which fails without root. The patch addresses the FastRPC log
errors and warnings:

- `dspqueue` now tries `create_queue2` with the current header version first.
  It previously probed `create_queue` with an invalid version and expected
  `AEE_EUNSUPPORTED`, which the FastRPC stub logged as a method-3 error before
  `create_queue2` succeeded.
- `get_non_preload_lib_names` skips missing default search directories (such
  as `/usr/lib/rfsa/adsp`) and treats an empty optional `DSP_LIBRARY_PATH` as
  normal instead of logging `Error 0xe`.
- Missing optional `.farf` log configuration and normal watcher shutdown are
  no longer emitted as warnings.
- Search-path cache setup resolves effective domains (`11`, `19`) to their
  base CDSP domain (`3`) instead of rejecting valid HTP sessions.
- The listener thread exits quietly when a domain is already deinitialised
  during shutdown, and unsupported PM QoS is logged only at RPC-high verbosity.

`fluxibri-cdsprpcd.service` runs the patched `fastrpc-qm-install/sbin/cdsprpcd`
directly in the foreground with `LD_LIBRARY_PATH` pointing at
`fastrpc-qm-install/lib` so the daemon loads the same patched library as
`llama-server`. Unload or stop both NPU units before restarting
`fluxibri-cdsprpcd.service`; stopping the daemon under an active backend can
leave CDSP IOVA mappings allocated. If a later start fails with
`fastrpc_mmap failed ... Cannot allocate memory`, stop the units and reset CDSP
once:

```bash
echo stop  | sudo tee /sys/class/remoteproc/remoteproc1/state
echo start | sudo tee /sys/class/remoteproc/remoteproc1/state
```

## Declarative Multi-Session Hexagon NPU Lane (`:8087`)

The Hexagon NPU lane (`fluxibri-worker@npu.service` on `:8087` -> `:18087`)
declares all `GGML_HEXAGON_*` variables and `llama-server` flags in its
single-source JSON profile under `deploy/hosts/t14s/workers/`:

- `fluxibri-worker@npu.service` (`workers/npu.json`): `Qwen3.5-4B-Q4_0.gguf`
  (2.5 GiB) sharded across 3 HTP sessions (`GGML_HEXAGON_DEVICES=3`,
  `--device HTP0,HTP1,HTP2 -ts 3,3,2 -sm layer`) with 16,384 context and
  `--reasoning-budget 0`.

`--no-host` plus `GGML_HEXAGON_HOSTBUF=0` and `GGML_HEXAGON_MBUF=",256M"` keeps
tensors within each 32-bit FastRPC SMMU context bank (`3,968 MiB` IOVA ceiling);
without multi-HTP layer sharding, 4B+ packs overflow a single bank once KV,
repack, and compute buffers are mapped.

```bash
systemctl --user status fluxibri-cdsprpcd fluxibri-worker@npu
curl -s http://127.0.0.1:8087/healthz
```

## Health & Logs

```bash
systemctl --user status fluxibri-cdsprpcd fluxibri-worker@npu
journalctl --user -u fluxibri-worker@npu -f
curl -s http://127.0.0.1:8087/healthz
curl -s http://127.0.0.1:8087/v1/models
```

## On-demand CPU & 3D lanes (`:8089`, `:8096`)

`fluxibri-worker@cpu.service` (`deploy/hosts/t14s/workers/cpu.json`) runs
the 35B MoE (`AtomicChat AD-IQ2-Quality-v3`, 85.75 % top-1 agreement vs BF16)
on the Oryon CPU with `--load-mode mmap --lazy-mode on` keeping experts
lazy-paged. The profile execs `fluxibri-on-demand` on `:8089` directly and
launches `llama-server` on loopback `:18089` without an intermediate shell
script. The backend wakes on the first admitted request and stops after 900 s
idle.

`fluxibri-worker@3d.service` (`deploy/hosts/t14s/workers/3d.json`,
`runtime: "llama-cpp"`) serves the on-demand Dust 3D research pack on loopback
`:8096` (`:18096` backend) for Powergate's `t14s-3d` channel.

```bash
systemctl --user start fluxibri-worker@cpu       # stop / status likewise
systemctl --user start fluxibri-worker@3d        # stop / status likewise
curl -s http://127.0.0.1:8089/healthz
curl -s http://127.0.0.1:8096/healthz
```

Build flags, memory notes and measured rates are in
[../../../docs/operations.md](../../../docs/operations.md) and
[../../../docs/models.md](../../../docs/models.md).

Role-aware thinking stays enabled by default on `t14s-cpu` (`enable_thinking: true`),
while the fast Hexagon NPU lane (`t14s-npu`) disables thinking
budgets for low-latency responses. Keep the CPU slot at its qualified 8,192
tokens and the NPU lane at 16,384 tokens.
[Measured limits](../../../docs/models.md#fleet-rollout-check-2026-12-16)

## GPU Telemetry

Adreno clock and temperature come from NVTOP 3.4.0 (`MSM` backend), installed
as a user AppImage under `~/.local/bin/nvtop`; the distro package (3.2.0)
stays in `/usr/bin`. Power draw and the Hexagon NPU load are not reported:

```bash
nvtop --version          # 3.4.0
nvtop -s - | python3 -c 'import json,sys; d=json.load(sys.stdin)[0]; print(d["gpu_clock"], d["temp"], d["gpu_util"])'
```

## Self-hosted search door: SearXNG (`:8092`)

The household's web search runs against a local SearXNG container. It is
operator-managed Docker, not part of `make install-t14s`:

```bash
cd deploy/hosts/t14s/searxng
cp .env.example .env
# set SEARXNG_SECRET (openssl rand -hex 32) and the real base URL in .env
docker compose up -d
curl -s 'http://127.0.0.1:8092/search?q=Wetter+Hamburg&format=json' | head -c 200
```

Then point the household runtime at it in `~/.fluxibri/config.json`
(operator data, never committed):

```json
{"runtime": {"searxng_url": "http://<t14s-host>:8092"}}
```

`FLUXIBRI_SEARXNG_URL` overrides the config for one-off runs and tests. With
no URL configured, the legacy Bing-RSS path stays as a fallback. SearXNG's
JSON format is enabled in `settings.yml`; without it the endpoint answers 403.
Upstream engines rate-limit independently - check `unresponsive_engines` in
the JSON when a query suddenly returns nothing.
