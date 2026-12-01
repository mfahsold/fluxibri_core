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

## The house's German voice: `pi-tts` on :8085 (tiny-voca-de)

`pi-tts.service` (installed, **enabled** — it is 20 MB of model and ~300 MB
of RSS) serves [marselnenaj/tiny-voca-de](https://github.com/marselnenaj/tiny-voca-de)
(Apache-2.0, released 2026-12-01): 4.5 M parameters, two voices, no GPU, no
cloud. On this Pi one measured round: **4.5 s of audio in 0.20 s (22× real
time)**, short sentence 21 ms — faster than speech can arrive, which is what
the voice chain needs from its mouth.

```bash
curl -s localhost:8085/tts -H "Content-Type: application/json" \
  -d '{"text":"Das Haus spricht jetzt mit einer kleinen deutschen Stimme.","voice":"DE-F"}' \
  -o stimme.wav   # voices: DE-F, DE-M; optional "speed": 0.8..1.3
```

The worker imports the repo's own phonemizer and sentence splitter
(`TINY_VOCA_FRONTEND=de`), so a word cannot drift from the numbers the
project reports. Weights live outside Git (rule): `/opt/voice/tiny-voca-de/`
(cloned repo + downloaded release ONNX), torch CPU only for the helpers.

Part of the split voice chain (2026-12-01): Haru-4B end-to-end speech is
retired from the path — **ASR worker → brain over the gate → TTS worker**,
placed per machine the way omarchy places recipes (see
docs/decisions.md, "the voice chain splits").
