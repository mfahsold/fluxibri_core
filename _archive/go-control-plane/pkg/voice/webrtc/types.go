// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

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
	// Optional data channel configuration. When provided, the ingest implementation
	// will attempt to create a data channel with the peer and invoke callbacks as
	// soon as the channel becomes ready.
	DataChannel *DataChannelConfig
}

// PCMChunkHandler receives raw PCM frames (16-bit LE) for further processing.
// size and cadence are implementation-dependent; handlers should aggregate.
type PCMChunkHandler func(pcm []byte) error

// DataChannelConfig describes the server-initiated data channel used for control
// messages (e.g., transcripts, errors, telemetry).
type DataChannelConfig struct {
	Label   string
	OnOpen  func(DataChannelSender)
	OnError func(error)
}

// DataChannelSender exposes a minimal surface for sending text payloads over
// the established WebRTC data channel.
type DataChannelSender interface {
	SendText(string) error
	Close() error
}

// Ingest represents a WebRTC audio session that delivers PCM to a handler.
type Ingest interface {
	// Serve answers or ICE candidates to the remote peer as needed.
	// Implementations may expose SDP via returned Reader (e.g., a JSON blob).
	Offer(ctx context.Context, remote io.Reader) (local io.Reader, err error)
	// Close tears down the underlying transports.
	Close() error
}
