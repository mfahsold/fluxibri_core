// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !webrtc

package webrtc

// NewIngest constructs a WebRTC ingest session.
// The default build (without 'webrtc' tag) returns ErrNotSupported.
func NewIngest(cfg IngestConfig, handler PCMChunkHandler) (Ingest, error) {
	return nil, ErrNotSupported
}
