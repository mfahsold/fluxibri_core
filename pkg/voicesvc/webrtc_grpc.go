// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build webrtc
// +build webrtc

package voicesvc

import (
	"context"
	"strings"

	"github.com/mfahsold/llm_local/pkg/config"
	voicepb "github.com/mfahsold/llm_local/proto/fluxibri/voice"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// NegotiateWebRTC implements the optional gRPC signaling bridge that accepts a
// browser SDP offer and returns the SDP answer alongside a session identifier.
func (s *Server) NegotiateWebRTC(ctx context.Context, req *voicepb.WebRTCOffer) (*voicepb.WebRTCAnswer, error) {
	if !config.VoiceWebRTCEnabled() {
		return nil, status.Error(codes.FailedPrecondition, "webrtc disabled via config")
	}
	if req == nil || strings.TrimSpace(req.GetSdp()) == "" {
		return nil, status.Error(codes.InvalidArgument, "offer SDP required")
	}
	session, err := s.startWebRTCSession(ctx, req.GetSdp())
	if err != nil {
		return nil, status.Errorf(codes.Internal, "webrtc negotiation failed: %v", err)
	}
	return &voicepb.WebRTCAnswer{Sdp: session.AnswerSDP, SessionId: session.SessionID}, nil
}
