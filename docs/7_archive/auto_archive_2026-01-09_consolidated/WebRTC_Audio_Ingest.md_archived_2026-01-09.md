---
title: "# Overview"
updated: 2026-01-09
---

*A swift link carries song from browser to nest.*

# # Overview

A minimal WebRTC ingress accepts microphone audio from browsers/devices,
decodes to PCM, and streams chunks into `pkg/voice` for STT. We gate
finalization via VAD and aggregate partials for responsive UX.

**Takeaway:** Use WebRTC for transport, keep decoding/light DSP local,
and forward normalized PCM into the existing pipeline.

# # Package Layout

-   `pkg/voice/webrtc`
    - `ingest.go` -- public API and stubs (no build tag).
    - `ingest_pion_webrtc.go` -- Pion implementation behind `webrtc`
        build tag.

Build without WebRTC by default. Enable with `-tags webrtc` when the
binary needs WebRTC support.

``` bash
go build -tags webrtc ./cmd/voice_service
```

# # API Sketch

``` go
type IngestConfig struct { SampleRate int; Channels int }
type PCMChunkHandler func(pcm []byte) error
type Ingest interface {
  Offer(ctx context.Context, remote io.Reader) (io.Reader, error) // SDP in, SDP out
  Close() error
}
// NewIngest(IngestConfig, handler) (Ingest, error)
```

**Takeaway:** The handler receives 16‑bit PCM chunks, which the voice
pipeline already handles via ffmpeg normalization.

# # Next Steps

-   Opus depay/decoder to turn RTP → PCM and resample to `16 kHz` mono.
    \[DONE\]
-   Gate segments via Silero/WebRTC VAD and stream partial transcripts
    over gRPC (`TranscribeStream`).
-   TUI/CLI: add `voice webrtc` subcommand that prints the local SDP
    answer and copies candidates to clipboard.

**Takeaway:** Keep transport and decoding orthogonal to STT; evolve in
small steps without touching the existing worker.

# # Status

-   Build with `-tags webrtc` enables a Pion-backed ingest that decodes
    Opus → PCM16 and forwards 16 kHz mono chunks to a handler. A minimal
    energy-based VAD segments utterances; Silero VAD remains a
    follow-up.
-   `cmd/voice_service` exposes a simple signaling endpoint at
    `/webrtc/offer` (set `VOICE_SIGNAL_ADDR`) and serves a tiny browser
    demo at `/demo` for quick manual tests.
-   The voice gRPC service also exposes
    `NegotiateWebRTC(WebRTCOffer→WebRTCAnswer)` for internal/server
    uses. The API server can bridge HTTP offers to gRPC when
    `VOICE_SIGNAL_URL` is configured.

# # Hardening Plan: WebRTC ↔ gRPC Event Spine

*A coordinated flight keeps the flock in sync.* The current path works
for demos, but production traffic requires higher resilience and
observability.

1.  **Connection Robustness**
    - Add SDP fingerprint validation and turn/stun fallback list in
        configuration.
    - Promote ICE restart support: surface `/webrtc/ice` API that
        feeds new candidates into ongoing sessions.
    - Implement watchdog heartbeats (DTLS state + audio level) and
        auto-teardown idle peers.
2.  **Pipeline Backpressure & Batching**
    - Introduce bounded PCM ring buffers with priority draining toward
        Silero/energy VAD.
    - Expose configurable chunk and debounce windows; propagate flow
        control feedback to the browser (set `RTCPeerConnection`
        datachannel for pacing).
    - Upgrade gRPC streaming handlers to acknowledge processed audio
        frames so the ingest can throttle instead of dropping.
3.  **Performance Optimisations**
    - Reuse resampler and Opus decoder pools to avoid per-session
        allocations.
    - Enable optional SIMD paths via `gonum.org/v1/gonum/dsp/fourier`
        or compiled WASM filters for energy/VAD smoothing.
    - Add metrics (`voice_webrtc_pcm_queue_depth`,
        `voice_stream_partial_latency`) and traces around chunk
        emission.
4.  **Functional Enhancements**
    - Support multi-speaker diarisation hints by tagging gRPC
        `TranscriptEvent` with `speaker_id` derived from WebRTC track
        metadata.
    - Surface partial transcripts and noise events via Server-Sent
        Events in `cmd/api_server` so kiosk UIs can display live state
        without WebRTC.
    - Persist session manifests (ingest config, browser UA, energy
        budget) to Redis for post-run diagnostics and auto-replay.
5.  **Test & Tooling**
    - Expand smoke tests to spin up headless WebRTC clients (Pion +
        synthetic audio) and verify partial/final transcript ordering.
    - Add chaos hooks that inject jitter/packet loss, ensuring the
        pipeline keeps latency under budget.

**Takeaway:** Treat the WebRTC ingress and gRPC streaming path as a
single event spine---observability, controlled backpressure, and richer
semantics keep the hummingbird responsive even under load.

# # Troubleshooting

-   401/403 on `/webrtc/offer`:
    - Check `VOICE_SIGNAL_TOKEN` on both producer and consumer. The
        API server forwards the token when bridging.
-   No audio / empty transcripts:
    - Verify browser track is mono 16 kHz or allow resampler to
        convert; check the decoder logs for Opus depay failures.
    - Confirm `SILERO_VAD_MODEL_PATH` when using Silero; energy VAD is
        the default.
-   Peer disconnects soon after answer:
    - Validate STUN/TURN reachability; for LAN, STUN can be omitted.
        Enable ICE restart support in kiosk.
-   High latency on partials:
    - Monitor
        `voice_stream_first_partial_seconds{transport="webrtc"}`; tune
        VAD window and partial debounce interval in config.

# # Environment variables (voice/WebRTC)

-   `VOICE_WEBRTC_ENABLED` --- enable WebRTC features in the service
    stack (`1`/`true`)
-   `VOICE_SIGNAL_ADDR` --- HTTP listen address for signaling
    (voice_service)
-   `VOICE_SIGNAL_URL` --- base URL of the signaling endpoint used by
    the API server bridge
-   `VOICE_SIGNAL_TOKEN` --- shared bearer token for signaling endpoints
-   `SILERO_VAD_MODEL_PATH` --- optional ONNX model path to enable
    Silero VAD

See the Environment guide for the complete list.
