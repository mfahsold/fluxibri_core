---
title: Voice Pipeline Status
summary: Inspect and steer the hardened voice pathway across CLI, API, and TUI.
updated: 2027-05-09
---

*A shimmering hum threads readiness lights through the canopy.*

## Voice Pipeline Snapshot
*A curious hummingbird tilts its head toward the audio perch.*
The `voice.StatusFromEnv` probe now validates the Whisper binary, GGML model, FFmpeg helper, wake-word watcher, and transcript corrector before any job leaves the queue. Surface the full report from the shell with `fluxibri voice status`, export it as JSON for dashboards, or watch it refresh live via the `--watch` flag. The summary lists the resolved binary path, detected version string, active sample rate/channels, optional thread pinning, selected STT backend, LLM corrector mode, wake source, and the timestamp of the last wake-word event—so operators can answer “is the model loaded and waiting for wake events?” without tailing logs.

**Takeaway:** One command reveals whether the hummingbird’s voice stack can lift off or needs a missing binary or model corrected.

## API Integration
*A soft trill spirals through the OpenAI bridge.*
The API server now advertises the voice model via `/v1/models` and exposes `/v1/audio/status` alongside the existing `/v1/audio/transcriptions` POST. Clients can sanity-check readiness before queueing work, match Fluxibri’s `owned_by` metadata, and keep parity with OpenAI tooling. Example:

```bash
curl http://localhost:8100/v1/audio/status | jq
curl http://localhost:8100/v1/audio/transcriptions \
  -H 'Content-Type: application/json' \
  -d '{"audio_path":"/tmp/sample.wav","language":"en"}'
```

**Takeaway:** The bridge now speaks back with voice status so external callers know which model the hummingbird will sing through before streaming transcripts.

## TUI Operation
*A darting wingbeat lands on the TUI roost.*
Launch `fluxibri voice status --watch` to open the new Bubble Tea pane that mirrors the CLI status report. The view highlights readiness with the familiar green check, shows the resolved binary/model, and streams issue lists. Press `r` to force a refresh or `q` to close; the footer legend keeps shortcuts visible. This keeps the Quick Up operator flow consistent—no terminal hopping required to confirm the voice worker’s launch.

**Takeaway:** The hummingbird’s TUI now perches a live voice dashboard beside other operational panels for at-a-glance assurance.

## Worker Logging And Local Runs
*A bright chirp echoes from the worker nest.*
The voice worker logs its resolved binary, model, FFmpeg helper, corrector, and wake watcher on boot, including warnings when prerequisites are missing. Operators can drive ad-hoc checks or smoke tests with `fluxibri voice transcribe <audio.wav>` to route a local file through the orchestrator and receive a transcript (segments included when available). The result payload now includes `wake_unix_ms` and `wake_latency_ms`, and Prometheus exports `voice_wake_latency_seconds` so latency regressions surface quickly. These hooks double as regression sentinels during deployments: pair a CLI run with the status output to verify end-to-end readiness.

**Takeaway:** Hardened logging plus a direct CLI transcribe path let the team prove the voice circuit end-to-end before user traffic arrives.
