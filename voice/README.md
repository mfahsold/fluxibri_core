# Fluxibri Voice

Fluxibri Voice connects native microphone and speaker clients to the local
**ASR → power-gated dialogue model → TTS** chain. The default household
persona is Günther.

## Run

```bash
make setup-voice          # optional local Parakeet ear; Pi ASR needs no MLX
make voice-client         # build voice/client/.build/fluxibri-voice-client
fluxibri voice            # direct entry point; `fluxibri talk` is an alias
```

Select **Start voice** in the Mac menu-bar app or use `fluxibri voice`.
`fluxibri-sessiond` manages the conversation, voice process and Powergate
grant. The native audio client sends audio over a Unix socket. Powergate
controls admission, and the Voice runtime handles audio and calls the
configured workers. For standalone development, `voice/talk.sh` starts
`python -m voice.fluxibri_voice` from the checkout.

## Layout

| Path | Role |
|---|---|
| `fluxibri_voice.py` | socket server, turn handling, tools, brain/TTS calls |
| `asr_worker_process.py` | local Parakeet worker; separate process to avoid the measured MLX/GIL stall |
| `gate.py` | voice-session grant client |
| `client/` | Swift audio code and the standalone native terminal client |
| `../app/` | Rust/AppKit menu bar with a Swift audio bridge |
| `tests/` | standard-library tests, no model weights |

On the workstation, Parakeet can recognize speech locally. The configured
Vosk worker receives the same utterance when the local recognizer is
unavailable or returns no words. To choose the recognizer for a new
conversation, set the voice profile's `voice.asr` to `"local"` or `"pi"`
and use `fluxibri voice --profile NAME`.
[Voice profile configuration](../docs/guide.md#personal-voice-settings)

The dialogue model runs through Powergate. The top-level `runtime.tts_url`
selects the synthesis worker for each new managed session. The Pi can
serve sanoTTS `de-nano` on `:8186`, Phonon on `:8185`, or tiny-voca-de on
`:8085`. `DE-F` and `DE-M` both select Thorsten with `de-nano`. Check
`/health` for the worker and voice mapping. To try a new worker, reload
the configuration and start a fresh session. A resumed conversation keeps
its saved endpoint.
[sanoTTS setup and rollback](../docs/operations.md#run-the-sanotts-speech-worker)

For the standalone runtime, `ASR_URL`, `TTS_URL` and `CHAIN_MODEL` select
the configured worker addresses and model alias. `CHAIN_ASR=pi` selects
Vosk for that path. `FLUXIBRI_VOICE_DIR` may point `fluxibri voice` at
another checkout of the runtime.

## Verification

The speech worker returns mono PCM16 WAV. The voice server converts it to
48 kHz mono float32 for the local audio socket. The 24 kHz conversion uses
a low-pass interpolation filter. The native player preserves every sample
of each buffered reply, and Core Audio converts to the output device's rate.

```bash
make -C voice verify
```

The tests cover PCM/WAV conversion, resampling, intent routing, direct search,
silent tool rounds, forced-tool release, framing and worker/session
regressions. Failure-path tests verify the client's structured error and
the correlated log record when ASR, dialogue, TTS or the power grant fails.
For a managed session with supplied audio, use the voice probe. Check the
physical microphone and speaker separately.
[Acceptance checks](../docs/operations.md#acceptance-evidence)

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
`done`) to the native clients.

## Logs and debugging

`fluxibri voice` writes `voice/voice-server.log` (readable),
`voice/voice-server.jsonl` (structured) and
`voice/voice-client.jsonl` (capture/playback/socket). Every session has a
`session_id`, every utterance a `turn_id`, and every record an event name.
Use `fluxibri voice --debug` for the microphone trigger and protocol detail.
The old `.1` file keeps the previous session's text log.
Startup dependency probes log `dependency.reachable` or
`dependency.unreachable` without delaying the listener.
