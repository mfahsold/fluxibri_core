// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !webrtc
// +build !webrtc

package voicesvc

import (
	"context"

	voicepb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/voice"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// NegotiateWebRTC returns an error when the binary is built without the
// `webrtc` tag.
func (s *Server) NegotiateWebRTC(context.Context, *voicepb.WebRTCOffer) (*voicepb.WebRTCAnswer, error) {
	return nil, status.Error(codes.Unimplemented, "webrtc support not compiled in")
}
