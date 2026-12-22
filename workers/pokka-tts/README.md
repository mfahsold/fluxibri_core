# Pokka TTS experiment

This optional worker adapts [Pokka](https://github.com/bgub/pokka) to the
existing Fluxibri `/health` and `/tts` WAV contract. It requires Python
3.12 or later and `pokka-tts==1.0.4` in its own environment. The model is
an operator-provisioned local artifact, not part of this repository.

Provision either `pokka-mini-q8/` or `pokka-q8/` from the
[`bgub/pokka` model repository](https://huggingface.co/bgub/pokka) at a
reviewed revision. Pass the actual bundle directory, containing `config.json`,
`model.safetensors`, tokenizer, frontend assets and voices. The worker
checks the bundle before loading and forces offline Hugging Face mode;
it will not fetch missing models on a request.

For an isolated loopback test, substitute the Python environment and local
bundle paths:

```sh
/path/to/venv/bin/python workers/pokka-tts/server.py \
  --model-dir /path/to/pokka-mini-q8 --backend cpu --port 8297
```

On a supported Mac, `--backend metal` selects Metal explicitly. The worker
returns 24-kHz mono PCM16 WAV. Pokka currently supplies one German preset,
`de`, exposed as `DE-M`; `DE-F` returns HTTP 400. A synthesis reporting a
model output cap is rejected instead of returning partial speech. A request
must explicitly select `DE-M`: the shared worker contract defaults a missing
voice to `DE-F`. Neither
voice cloning nor request-controlled voice paths are exposed.

The source and model weights are Apache-2.0 to the extent of the authors'
rights. The bundled Mimi component and the German preset have separate
CC-BY-4.0 attribution requirements: the German `de` preset is Thorsten
Müller's [Thorsten-Voice](https://www.thorsten-voice.de/) / TV-24kHz-Neutral.
See Pokka's [voice attribution](https://github.com/bgub/pokka/blob/main/docs/voice-attribution.md)
and the notices distributed with the bundle.

This test server is not registered with Powergate or the session runtime.
Before a voice rollout, qualify the selected hardware, loading/unloading,
voice grant and power accounting, and compare actual German audio with the
existing voice. Do not configure this male-only worker as a female voice.
