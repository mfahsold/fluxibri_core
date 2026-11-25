// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !webrtc

package webrtc

import (
	"testing"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

func TestNewIngestStub(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.SectionStart("Test WebRTC Ingest Stub")
	ing, err := NewIngest(IngestConfig{SampleRate: 16000, Channels: 1}, func([]byte) error { return nil })
	testutil.AssertEqual(t, ErrNotSupported, err, "expected ErrNotSupported when WebRTC not available")
	testutil.AssertNil(t, ing, "ingest should be nil when not supported")
	logger.Metric("sample_rate", 16000, "hz")
	logger.Metric("channels", 1, "count")
	logger.Success("WebRTC ingest correctly returns ErrNotSupported without WebRTC build tag")
	logger.SectionEnd("Test WebRTC Ingest Stub")
}
