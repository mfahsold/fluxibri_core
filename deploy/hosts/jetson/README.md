# Jetson deployment

The Jetson serves purely as a CUDA `llama-server` worker on `:8080` (the voice
brain and CUDA small-tier text worker), routed behind the workstation Powergate
(`:8091`). The legacy standalone Jetson Powergate (`powergate.service` on
`:8090`) is retired and disabled; the workstation gate is the sole decision
authority. (Legacy `powergate.service` and `powergate.env.example` remain in
this directory only for historical and test compatibility and must not be
enabled.)

This assumes JetPack 6, a Jetson Orin Nano Super (7.4 GiB usable unified RAM)
or larger, and a service account named `fluxibri`.

## 1. Base

```bash
sudo adduser --system --group --home /opt/fluxibri fluxibri
sudo -u fluxibri mkdir -p /opt/fluxibri/models
```

## 2. CUDA-enabled llama.cpp

Build or install a CUDA-enabled `llama-server` with Qwen 3.5 support (verify
with `/opt/fluxibri/llama-server --list-devices` that `CUDA0` is listed;
ensure `/etc/ld.so.conf.d/fluxibri-llama.conf` includes `/opt/fluxibri` and
the JetPack CUDA library directory containing `libcublas.so.12`, then run
`sudo ldconfig`):

```bash
sudo -u fluxibri cp llama-server /opt/fluxibri/llama-server
sudo -u fluxibri chmod +x /opt/fluxibri/llama-server
```

## 3. Model

Install **Qwen 3.5 4B** (`unsloth/Qwen3.5-4B-GGUF:UD-Q4_K_XL`,
2.8 GiB, Apache-2.0) at `/opt/fluxibri/models/qwen3.5-4b-ud-q4_k_xl.gguf` (the
pack wired into `llama.service` under alias `qwen3.5-4b`). Model weights stay
outside Git and must never be committed. The native CUDA service uses continuous
batching with Flash Attention (`-fa on`), two separate 16,384-token slots
(`--ctx-size 32768 --parallel 2`), `q8_0` KV, and `--reasoning off` for fast
small-tier and voice responses (measured 15.4–17.7 tok/s decode, ~58.8 tok/s
prefill, ~920 MiB free RAM with 0 swap). Use `draw_w: 20.0` for the Jetson
channel in workstation Powergate. See the
[dated load test](../../../docs/models.md#jetson-native-concurrency-2026-12-10)
and [long-context qualification](../../../docs/models.md#long-context-qualification-2026-12-16).

## 4. Unit

```bash
# The unit lives inside the checkout, so clone first.
sudo -u fluxibri git clone <this repo> /opt/fluxibri/src
sudo cp /opt/fluxibri/src/deploy/hosts/jetson/llama.service /etc/systemd/system/
sudo systemctl daemon-reload && sudo systemctl enable --now llama
```

`make install-jetson RESTART=1` cross-compiles the static
`aarch64-unknown-linux-musl` `fluxibri-on-demand` binary on the workstation and
installs it at `/opt/fluxibri/fluxibri-on-demand` alongside
`/opt/fluxibri/on_demand.py` (rollback reference), without requiring a Rust
toolchain on JetPack. `llama.service` runs two `ExecStartPre` guards before
binding `:8080` directly with `/opt/fluxibri/fluxibri-on-demand` (zero resident
Python process on the Jetson): it checks that
`/opt/fluxibri/models/qwen3.5-4b-ud-q4_k_xl.gguf` exists and waits up to 60 s
for `--list-devices` to report CUDA, then wakes `/opt/fluxibri/llama-server` on
loopback `:18080` on demand. A missing weight or driver race fails cleanly
instead of silently falling back to CPU.

For an existing deployment, update the channel estimate on the workstation,
then run `make install-jetson RESTART=1` from the workstation after committing
the unit. This replaces the active configuration and interrupts any requests
still running on the worker.

The worker listens on `0.0.0.0:8080` so the workstation gate can reach it over
the trusted household LAN. Restrict `:8080` with the host firewall; worker
ports carry no energy policy and must never be called directly to bypass
Powergate.

## 5. Prove it

On the Jetson (worker health only):

```bash
curl -s http://127.0.0.1:8080/healthz
curl -s http://127.0.0.1:8080/v1/models | python3 -m json.tool
python3 /opt/fluxibri/src/scripts/doctor.py --url http://127.0.0.1:8080
```

From the workstation, through the sole Powergate (`:8091`):

```bash
fluxibri hosts
curl -s http://127.0.0.1:8091/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model":"jetson:qwen3.5-4b","messages":[{"role":"user","content":"ping"}]}'
```

At night with a low battery the last call must answer `503` with a
`Retry-After` header. If it does not, the energy gate is not wired up.

There is no UI in this repository on purpose. Any OpenAI-compatible client
works against the workstation gate at `http://127.0.0.1:8091/v1`.
