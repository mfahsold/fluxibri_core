package webrtc

import (
    "context"
    "io"
)

// This file provides a minimal stub when the 'webrtc' build tag is not enabled.

type stubIngest struct{}

func (s *stubIngest) Offer(_ context.Context, _ io.Reader) (io.Reader, error) { return nil, ErrNotSupported }
func (s *stubIngest) Close() error { return nil }

