# Fluxibri Voice

The household's active speech runtime: a native microphone/speaker client and
a model-free **ASR → power-gated brain → TTS** server. It replaces the earlier
Günther/Haru implementation path. **Haru is not this runtime**; it is the
upstream end-to-end speech model archived under `archive/haru*`.

## Run

```bash
make setup-voice          # optional local Parakeet ear; Pi ASR needs no MLX
make voice-client         # build voice/client/.build/fluxibri-voice-client
fluxibri voice            # direct entry point; `fluxibri talk` is an alias
```

`voice/talk.sh` resolves this checkout and starts `python -m
voice.fluxibri_voice`. The native client talks to the server over a Unix
socket; audio never passes through Powergate. The server asks Powergate for a
voice grant, renews it at turn boundaries, and ends with a spoken reason when
the grant is refused or revoked.

## Layout

| Path | Role |
|---|---|
| `fluxibri_voice.py` | socket server, turn handling, tools, brain/TTS calls |
| `asr_worker_process.py` | local Parakeet worker; separate process to avoid the measured MLX/GIL stall |
| `gate.py` | voice-session grant client |
| `client/` | Swift microphone, speaker and terminal surface |
| `tests/` | standard-library tests, no model weights |

Default workers are local Parakeet with a configurable Vosk fallback
(`http://pi.local:8086/asr`), the gate-routed text model, and a configurable
TTS worker (`http://pi.local:8085/tts`, voice `DE-F`). Set `ASR_URL`,
`TTS_URL`, and `CHAIN_MODEL` for the local network. The worker pins tiny-voca-de
code **v0.1.2**, speech model **v0.1.1 ONNX** and the **v0.1.2 Vocos big**
post-filter by default. `/health` reports the active combination; speech
carries the upstream AI-generated watermark in both filtered and unfiltered
mode. `TINY_VOCA_VOCOS=small` trades some accuracy for lower latency, `off`
restores the plain ONNX path.
Vosk receives the same audio when the local ear is unavailable or returns
no words for a submitted utterance. When one recognizer repeatedly
mishears a term, you can choose the other for a new conversation: use
`fluxibri voice --profile NAME` with that profile's `voice.asr` set to
`"local"` or `"pi"`. See the [operator guide](../docs/guide.md) for voice
profile configuration. `CHAIN_ASR=pi` selects Vosk for direct runtime
launches. `FLUXIBRI_VOICE_DIR` may point `fluxibri voice` at another
checkout of this runtime.

## Verification

```bash
make -C voice verify
```

The tests cover PCM/WAV conversion, resampling, intent routing, direct search,
silent tool rounds, forced-tool release, framing and worker/session
regressions. They require no weights and never start Haru. Failure-path tests break ASR, brain, TTS and
the power grant one at a time and assert both the client's structured error
and the correlated log record.

For a direct current-information question the server builds a concise query
itself, appends the current year only when the query is temporal, and reads
the first real search result before asking the brain. Web search uses the
household's SearXNG door when `runtime.searxng_url` (or
`FLUXIBRI_SEARXNG_URL`) names one, otherwise the public fallback; a fetched
page is reduced to the passages that match the query. The model receives
read text and the page address. If no matching page can be read, the tool
reports a source read failure. Logs record the query and result under `tool.start`,
`tool.source_fetched` and `tool.complete`.

A forced tool (explicit search, weather, note, memory, time or power intent)
stays required until it succeeds or its budget runs out. An ordered plan
can then move from the confirmed source to writing its note. A standalone
prepared web lookup limits its optional follow-up round to web reads. The server
also sends language-neutral progress stages (`thinking`, `tool`, `speaking`,
`done`) that the Swift client words in German.

## Logs and debugging

`fluxibri voice` writes `voice/voice-server.log` (readable),
`voice/voice-server.jsonl` (structured) and
`voice/voice-client.jsonl` (capture/playback/socket). Every session has a
`session_id`, every utterance a `turn_id`, and every record an event name.
Use `fluxibri voice --debug` for the microphone trigger and protocol detail.
The old `.1` file keeps the previous session's text log.
Startup dependency probes log `dependency.reachable` or
`dependency.unreachable` without delaying the listener.
