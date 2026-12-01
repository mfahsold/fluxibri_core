# Pi 5 deployment (CPU tier + Axera NPU hat)

The Pi 5 contributes two channels: a cheap CPU text model (background work,
summaries, notes) and the Axera AX650 NPU hat for fast detection passes. One
box, two ports, one gate above it. RAM here is plentiful (16 GB) but the
memory bus is the ceiling: pick small ternary packs and short contexts.

## 1. Base

Ubuntu 24.04 / Raspberry Pi OS (trixie) with the `axclhost` package
(`axcl_host` kernel module loaded, libs in `/usr/lib/axcl` — check
`ldconfig -p | grep axcl` after every package change: the shipped `.so`
symlinks pointed at missing `.so.1.0` files and needed relinking).

## 2. CPU llama

```bash
sudo mkdir -p /opt/llama && sudo chown $USER /opt/llama
git clone --depth 1 https://github.com/ggml-org/llama.cpp /opt/llama/llama.cpp
cmake -S /opt/llama/llama.cpp -B /opt/llama/llama.cpp/build \
  -DCMAKE_BUILD_TYPE=Release -DGGML_NATIVE=ON -DLLAMA_CURL=OFF
cmake --build /opt/llama/llama.cpp/build -j4 --target llama-server

curl -L -o /opt/llama/bonsai-4b.gguf \
  https://huggingface.co/prism-ml/Ternary-Bonsai-2-4B-gguf/resolve/main/Ternary-Bonsai-2-4B-Q2_0.gguf
```

`Q2_0` needs upstream llama.cpp b11556 or newer; the other packings need the
PrismML fork (see `docs/models.md`). Then install `llama.service`.

## 3. NPU hat

`npu-vision.py` is not in this repository: it wraps the vendor samples and
lives with the box. The unit is here so the channel contract stays
reviewable. Detection answers in ~1 s per image, mostly model load; the
AX650 itself takes 8 ms.

## 4. Prove it

```bash
curl -s localhost:8083/v1/models | python3 -m json.tool   # bonsai-4b
curl -s localhost:8082/v1/models                              # ax-vision
python3 ~/fluxibri_core/scripts/doctor.py --url http://127.0.0.1:8083
```

From the workstation gate:

```bash
curl -s localhost:8091/v1/chat/completions -H "Content-Type: application/json" \
  -d '{"model":"bonsai-4b","messages":[{"role":"user","content":"ping"}]}'
```

## Second slot: Inkling-2-Mini parked from the Mac (`pi-inkling`)

`pi-inkling.service` (installed, **not** enabled) runs
`/opt/llama/inkling-iq2.gguf` on `:8084` — `--ctx-size 8192 --threads 8
--jinja`, `MemoryMax=10G`. The weights came from the Mac's pilot
(unsloth UD-IQ2_XXS, 8.49 GB): on the Pi the model answers **1.4 tok/s**
(160 tokens in 114 s, `reasoning_effort low`, 2026-12-01) — batch class,
never the voice path; the interactive slot stays `pi-llama` (4.8 tok/s).

```bash
ssh codeai@<pi> sudo systemctl start pi-inkling    # load
ssh codeai@<pi> sudo systemctl stop  pi-inkling    # unload, RAM back
```

Channel `pi-inkling` in the workstation gate routes by name
(`make ask MOD="pi-inkling:inkling-iq2"` — answered *Mars* end to end).
