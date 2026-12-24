# T14s Hexagon NPU & ARM64 Workers (`:8087`, `:8098`, `:8089`, `:8096`)

ThinkPad T14s Gen 6 (Snapdragon X Elite, Ubuntu ARM64) running
`LFM3-1.7B-QAD-Q4_0` and optional `Qwen3-8B` on the Qualcomm Hexagon HTP v73
NPU plus optional `Qwen4-35B-A3B` and `Dust` CPU lanes behind the workstation
Powergate (`:8091`).

## Role in the Fleet

- **Channel:** `t14s-lfm3` (`http://<t14s-host>:8087/v1`, `draw_w: 15.0`)
- **Model alias:** `lfm3-1.7b`
- **Performance:** ~45 tok/s on Hexagon HTP v73, ~15 W package draw

## Install / Update

From the workstation checkout:

```bash
make install-t14s HOST=user@t14s-host
```

The SSH target can be kept once in `~/.fluxibri/hosts.json` (operator data,
never committed) instead of passing `HOST` every time:

```json
{"t14s": "user@t14s-host"}
```

Then `make install-t14s` alone resolves the host from that file.

This syncs the committed tree to `~/fluxibri_core`, streams the static
`aarch64-unknown-linux-musl` bare-metal binaries (`fluxibri-on-demand`,
`fluxibri-ax-vision`, `fluxibri-control`) into
`~/fluxibri_core/build/cargo.noindex/release/` (falling back to native Cargo on
the host if cross-compilation is skipped), writes `.fluxibri-release`, installs
the user-level systemd units (`fluxibri-cdsprpcd.service`,
`fluxibri-lfm3.service`, `fluxibri-npu-8b.service`, `fluxibri-qwen4.service`,
and `fluxibri-dust.service`), reloads `systemctl --user`, and probes
`http://127.0.0.1:8087/health`.

All four worker units invoke
`%h/fluxibri_core/build/cargo.noindex/release/fluxibri-on-demand` directly as
their primary process — no Python interpreter or shell wrapper sits in front of
the standby ports.

Prepare the Linux ARM64 Hexagon build, model and launcher on the T14s before
starting the unit. By default `fluxibri-lfm3.service` uses
`~/llama.cpp/abmod/lfm3-npu-server.sh` in the service user's home. To select a
launcher in another directory, put its absolute path in that user's
`~/.fluxibri/t14s.env`.

```ini
FLUXIBRI_HEXAGON_LAUNCHER="/path/to/hexagon/lfm3-npu-server.sh"
```

The reference launcher passes `FLUXIBRI_HEXAGON_CONTEXT` to llama.cpp's
`-c` flag and `FLUXIBRI_HEXAGON_PORT` to `--port` (default `8087`; the unit
sets the loopback backend port to `18087` behind `fluxibri-on-demand`). For an
existing launcher, replace the fixed context and port arguments with
`-c "${FLUXIBRI_HEXAGON_CONTEXT:-16384}"` and
`--port "${FLUXIBRI_HEXAGON_PORT:-8087}"`. The reference T14s qualified
24,576 tokens. To use that profile, set `FLUXIBRI_HEXAGON_CONTEXT=24576` in
the same environment file and confirm the worker's `n_ctx` at `/slots`.

The named launcher must be executable and serve the configured channel on
port 8087. This file is separate from the deployed checkout. Restart the
unit with `systemctl --user restart fluxibri-lfm3` after editing it. If the
launcher is missing, the unit records the setting to fix in the journal and
waits for a manual restart.

Both NPU units (`fluxibri-lfm3.service` and `fluxibri-npu-8b.service`) declare
`Wants=fluxibri-cdsprpcd.service` and `After=fluxibri-cdsprpcd.service`, so one
dedicated user systemd unit (`fluxibri-cdsprpcd.service`) supervises the shared
Qualcomm FastRPC CDSP daemon (`cdsprpcd`) cleanly under `journald` rather than
ad-hoc `pgrep`/`setsid` shell backgrounding. Keep any legacy `pgrep -x cdsprpcd`
check in custom launchers as a no-op guard, and never `pkill cdsprpcd` from a
worker launcher.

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

After the fix a fresh LFM3/Qwen3-8B start and shutdown produced no FastRPC
errors or warnings, both models returned HTTP 200, and the long comparison
measured LFM3 at 3.07 s for 128 tokens versus Qwen3-8B at 16.04 s for 125
tokens through Powergate.

## On-demand second NPU lane: `Qwen3-8B` (`:8098`)

`fluxibri-npu-8b.service` fronts `~/llama.cpp/abmod/qwen3-8b-npu-server.sh`
directly with `fluxibri-on-demand`: the public `:8098` proxy starts the backend
on `:18098` on the first admitted request and stops it after 900 s idle. The
pack is operator-provisioned at
`~/models/qwen3-8b-q4_k_m/Qwen3-8B-Q4_K_M.gguf` (4.68 GiB); the installer
does not download weights and the first request fails until the file and
launcher exist.

The reference launcher uses three virtual HTP sessions with layer split (while
`fluxibri-cdsprpcd.service` already owns `cdsprpcd`):

```bash
#!/bin/bash
set -euo pipefail
export GGML_HEXAGON_BACKEND=1 GGML_HEXAGON_HTP_ARCH=v73
export GGML_HEXAGON_OPPOLL=1 GGML_HEXAGON_OPBATCH=512
export GGML_HEXAGON_POWER_MODE=sustained_high_performance
export GGML_HEXAGON_FA_SELECT=3
export GGML_HEXAGON_MBUF=",256M"
export GGML_HEXAGON_HOSTBUF=0
export GGML_HEXAGON_DEVICES=3
export ADSP_LIBRARY_PATH="$HOME/llama.cpp/lib"
export LD_LIBRARY_PATH="$HOME/llama.cpp/abmod/fastrpc-qm-install/lib:$HOME/llama.cpp/lib:/usr/local/lib"
exec "$HOME/llama.cpp/bin/llama-server" \
  -m "$HOME/models/qwen3-8b-q4_k_m/Qwen3-8B-Q4_K_M.gguf" \
  --alias qwen3-8b --host 127.0.0.1 --port "${FLUXIBRI_HEXAGON_QWEN8_PORT:-18098}" \
  --device HTP0,HTP1,HTP2 -ts 3,3,2 -sm layer \
  --no-host --jinja -fit off -fa on -ub 128 \
  -ctk q8_0 -ctv q8_0 -c "${FLUXIBRI_HEXAGON_QWEN8_CONTEXT:-16384}" \
  -ngl 99 -t 2 --parallel 1
```

`--no-host` plus `GGML_HEXAGON_HOSTBUF=0` keeps CPU-assigned tensors out of
the 32-bit FastRPC IOVA window; without it even 4B hits
`ggml-hex: fastrpc_mmap failed`. Qwen3-8B Q4_K_M measured 7.79 tok/s decode
and 352 tok/s `pp128` with 16k context (7.1 s cold start); Q3_K_M reached
8.80 tok/s and 390 tok/s with 32k context. A single-session Qwen3-4B Q4_K_M
worked at 18.31 tok/s decode and 601 tok/s `pp128` with 8k context, but 16k
failed mapping. The 8B lane stays explicit; use model `qwen3-8b` or
`t14s-npu:qwen3-8b` through Powergate.

```bash
systemctl --user status fluxibri-cdsprpcd fluxibri-npu-8b
curl -s http://127.0.0.1:8098/healthz
```

If `fastrpc_mmap failed` occurs, stop/start `remoteproc1` before retrying;
a failed map can leave the DSP or memory unavailable until reset or reboot.

## Health & Logs

```bash
systemctl --user status fluxibri-cdsprpcd fluxibri-lfm3
journalctl --user -u fluxibri-lfm3 -f
curl -s http://127.0.0.1:8087/health
curl -s http://127.0.0.1:8087/v1/models
```

## On-demand CPU lane: `Qwen4-35B-A3B` (`:8089`)

`fluxibri-qwen4.service` runs the 35B MoE on the Oryon CPU with the engram
shard lazy-mapped from NVMe (`--no-mmap` keeps experts lazy-paged). The unit
invokes `fluxibri-on-demand` on `:8089` directly and launches
`~/llama.cpp-vulkan/build-cpu/bin/llama-server` on loopback `:18089` (`QWEN4_BIN`,
`QWEN4_MODEL`, `QWEN4_CONTEXT`, and `QWEN4_THREADS` can be overridden via
`~/.fluxibri/t14s.env`) without an intermediate shell script. The backend wakes
on the first admitted request and stops after 900 s idle.

```bash
systemctl --user start fluxibri-qwen4     # stop / status likewise
curl -s http://127.0.0.1:8089/healthz
```

Build flags, memory notes and measured rates are in
[../../../docs/operations.md](../../../docs/operations.md) and
[../../../docs/models.md](../../../docs/models.md).

For short, output-limited requests, the coordinator's `t14s-cpu` and
`t14s-lfm3` channels can set `params.chat_template_kwargs.enable_thinking`
to `false`. A caller can pass its own `chat_template_kwargs` to opt in to
reasoning. Keep the CPU slot at its qualified 8,192 tokens. The NPU is the
qualified 24,576-token route for workloads that fit the smaller LFM3 model.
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
