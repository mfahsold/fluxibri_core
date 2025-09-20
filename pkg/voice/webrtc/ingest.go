package webrtc

import (
    "context"
    "errors"
    "io"
)

// ErrNotSupported is returned when WebRTC support is not compiled in.
var ErrNotSupported = errors.New("webrtc: not supported (build without 'webrtc' tag)")

// IngestConfig configures a WebRTC audio ingress.
type IngestConfig struct {
    // Target sample rate/channels for downstream STT pipeline
    SampleRate int
    Channels   int
}

// PCMChunkHandler receives raw PCM frames (16-bit LE) for further processing.
// size and cadence are implementation-dependent; handlers should aggregate.
type PCMChunkHandler func(pcm []byte) error

// Ingest represents a WebRTC audio session that delivers PCM to a handler.
type Ingest interface {
    // Serve answers or ICE candidates to the remote peer as needed.
    // Implementations may expose SDP via returned Reader (e.g., a JSON blob).
    Offer(ctx context.Context, remote io.Reader) (local io.Reader, err error)
    // Close tears down the underlying transports.
    Close() error
}

// NewIngest constructs a WebRTC ingest session.
// The default (no build tag) returns ErrNotSupported.
func NewIngest(cfg IngestConfig, handler PCMChunkHandler) (Ingest, error) {
    return nil, ErrNotSupported
}

