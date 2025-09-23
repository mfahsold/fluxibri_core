// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !webrtc

package webrtc

import "testing"

func TestNewIngestStub(t *testing.T) {
	ing, err := NewIngest(IngestConfig{SampleRate: 16000, Channels: 1}, func([]byte) error { return nil })
	if err == nil || err != ErrNotSupported {
		t.Fatalf("expected ErrNotSupported, got ing=%v err=%v", ing, err)
	}
}
