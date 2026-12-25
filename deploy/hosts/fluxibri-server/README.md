# ROCm GPU server deployment (`fluxibri-server`)

The dedicated x86_64 ROCm server (AMD Ryzen 7 7800X3D, Radeon RX 7900 XT 20 GiB
GDDR6 VRAM, Ubuntu 24.04 LTS + ROCm 7.1) serves as the high-throughput burst
`llama-server` worker on `:8088`, routed behind the sole workstation Powergate
(`:8091`).

At idle, `fluxibri-on-demand` answers `/healthz` directly without keeping the
model resident (~6 W GPU idle draw). On the first admitted request, it wakes
`llama-server` (`AMDGPU_TARGETS=gfx1100`) on loopback `:18088`, offloading all
layers of `gemma-4-12B-it-Q8_0.gguf` (`12 GiB`) plus two `16,384`-token `q8_0`
KV slots (`--ctx-size 32768 --parallel 2`) into VRAM, and unloads the backend
after 15 minutes of inactivity.

## 1. Base account

```bash
sudo adduser --system --group --home /opt/fluxibri fluxibri
sudo usermod -aG render,video fluxibri
sudo install -d -o fluxibri -g fluxibri /opt/fluxibri/models /opt/fluxibri/lib /opt/fluxibri/src
```

## 2. ROCm-enabled `llama-server` (`gfx1100`)

Build `llama-server` against `/opt/rocm` targeting `gfx1100`:

```bash
cmake -B build -G Ninja \
  -DGGML_HIP=ON \
  -DAMDGPU_TARGETS=gfx1100 \
  -DGGML_NATIVE=ON \
  -DCMAKE_BUILD_TYPE=Release \
  -DCMAKE_C_COMPILER=/opt/rocm/llvm/bin/clang \
  -DCMAKE_CXX_COMPILER=/opt/rocm/llvm/bin/clang++
cmake --build build --config Release --target llama-server -j
sudo install -m 0755 -o fluxibri -g fluxibri build/bin/llama-server /opt/fluxibri/llama-server
sudo cp -a build/bin/*.so* /opt/fluxibri/lib/ 2>/dev/null || true
```

Verify that ROCm enumerates the GPU:

```bash
/opt/fluxibri/llama-server --list-devices
```

## 3. Model weights

Place `gemma-4-12B-it-Q8_0.gguf` at
`/opt/fluxibri/models/gemma-4-12B-it-Q8_0.gguf` (owned by `fluxibri:fluxibri`).
Model weights stay outside Git and must never be committed.

## 4. Deploy & verify

Add `"fluxibri-server": "<operator>@<host>"` to `~/.fluxibri/hosts.json` on the
workstation, then deploy:

```bash
make install-fluxibri-server RESTART=1
make release-audit
```

Verify worker standby on the server and routed inference through Powergate:

```bash
curl -fsS http://127.0.0.1:8088/healthz
curl -fsS http://127.0.0.1:8091/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model":"rocm:gemma-4-12b","messages":[{"role":"user","content":"ping"}],"max_tokens":16}'
```
