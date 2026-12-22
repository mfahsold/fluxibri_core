# T14s Hexagon NPU Worker (`:8087`)

ThinkPad T14s Gen 6 (Snapdragon X Elite, Ubuntu ARM64) running
`LFM3-1.7B-QAD-Q4_0` on the Qualcomm Hexagon HTP v73 NPU as an
OpenAI-compatible `llama-server` channel behind the workstation Powergate
(`:8091`).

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

This syncs the committed tree to `~/fluxibri_core`, writes a
`.fluxibri-release` stamp, installs the user-level systemd unit
`~/.config/systemd/user/fluxibri-lfm3.service`, reloads `systemctl --user`,
and probes `http://127.0.0.1:8087/health`.

Prepare the Linux ARM64 Hexagon build, model and launcher on the T14s before
starting the unit. By default the unit uses
`~/llama.cpp/abmod/lfm3-npu-server.sh` in the service user's home. To select a
launcher in another directory, put its absolute path in that user's
`~/.fluxibri/t14s.env`.

```ini
FLUXIBRI_HEXAGON_LAUNCHER="/path/to/hexagon/lfm3-npu-server.sh"
```

The reference launcher passes `FLUXIBRI_HEXAGON_CONTEXT` to llama.cpp's
`-c` flag and `FLUXIBRI_HEXAGON_PORT` to `--port` (default `8087`; the unit
sets the loopback backend port to `18087` behind the on-demand proxy). For an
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

## Health & Logs

```bash
systemctl --user status fluxibri-lfm3
journalctl --user -u fluxibri-lfm3 -f
curl -s http://127.0.0.1:8087/health
curl -s http://127.0.0.1:8087/v1/models
```

## On-demand CPU lane: `Qwen4-35B-A3B` (`:8089`)

`fluxibri-qwen4.service` runs the 35B MoE on the Oryon CPU with the engram
shard lazy-mapped from NVMe. Its unit wraps `~/llama.cpp-vulkan/qwen4-server.sh`
in `workers/on_demand.py`: the public `:8089` port stays as the proxy, the
backend wakes on the first admitted request and stops after 900 s idle. The
reference script should honor `QWEN4_PORT` (default `8089`) so the unit can
pass the loopback backend port `18089`. The T14s installer manages the NPU
service. Operators who have provisioned the optional CPU unit can start it
on demand.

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
