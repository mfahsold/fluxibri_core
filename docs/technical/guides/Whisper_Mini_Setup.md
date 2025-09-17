---
title: Whisper Mini Setup
summary: Prepare a lightweight Whisper bundle for the voice worker
updated: 2027-05-07
---

*A bright hum guides our tiny bird toward whispered waves.*

## Bundle Overview
The voice worker expects a local `whisper.cpp` build plus a compact GGML model. The recommended combination is the `whisper.cpp` `main` binary together with the `ggml-small.en-q5_1.bin` weights (≈480 MB). Both assets live under the [ggerganov/whisper.cpp](https://github.com/ggerganov/whisper.cpp) releases and can be downloaded once, cached, and then reused by every node.

## Prepare The Binary
A nimble hop readies the executable.

1. Fetch the latest release asset for your platform, e.g.
   ```bash
   curl -L -o whisper.tar.gz \
     https://github.com/ggerganov/whisper.cpp/releases/download/v1.5.0/whisper-v1.5.0-linux-x86_64.tar.gz
   tar -xf whisper.tar.gz
   mv whisper-v1.5.0-linux-x86_64/bin/whisper ~/models/whisper/bin
   chmod +x ~/models/whisper/bin/whisper
   ```
2. Ensure `~/models/whisper/bin` is on `PATH` or export `WHISPER_BIN=~/models/whisper/bin/whisper` before starting the stack.

## Download The Model
A quick flutter pulls the light GGML weights.

1. Choose the quantised English model for CPU inference:
   ```bash
   curl -L -o ~/models/whisper/ggml-small.en-q5_1.bin \
     https://huggingface.co/ggerganov/whisper.cpp/resolve/main/ggml-small.en-q5_1.bin
   ```
2. Set `WHISPER_MODEL_PATH=~/models/whisper/ggml-small.en-q5_1.bin` so the worker can locate it.

## Wire Up Fluxibri
With nectar ready, we connect the stems.

- Export the following environment variables before launching `fluxibri up`:
  ```bash
  export WHISPER_BIN=~/models/whisper/bin/whisper
  export WHISPER_MODEL_PATH=~/models/whisper/ggml-small.en-q5_1.bin
  export VOICE_SAMPLE_RATE=16000
  export VOICE_CHANNELS=1
  ```
- Run the voice worker locally with `go run ./cmd/worker_voice` or let the TUI start it once the orchestrator is up.
- Optional: set `WHISPER_THREADS=<n>` to tune CPU usage per node.

## Integration Test
*A soft trill confirms the bundle sings correctly.*

Set the integration environment variables to exercise the real binary during `go test`:
```bash
export WHISPER_INTEGRATION_BIN=$WHISPER_BIN
export WHISPER_INTEGRATION_MODEL=$WHISPER_MODEL_PATH
export WHISPER_INTEGRATION_AUDIO=~/models/whisper/samples/jfk.wav
```
Running `go test ./pkg/voice -run Integration` now executes the full transcribe path. Clearing the variables reverts the tests to the dummy stub.

## Takeaway
With a prebuilt `whisper` binary, a quantised GGML model, and the matching environment variables, the voice worker glides into action and Fluxibri can transcribe audio alongside its text prompts.
