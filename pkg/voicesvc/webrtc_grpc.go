// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build webrtc
// +build webrtc

package voicesvc

import (
	"context"
	"strings"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	voicepb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/voice"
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
	cfg := webrtcSessionConfig{
		Offer:          req.GetSdp(),
		ConversationID: req.GetConversationId(),
		SessionID:      req.GetSessionId(),
		Source:         req.GetSource(),
		AgentID:        req.GetAgentId(),
		MimeType:       req.GetMimeType(),
		Metadata:       cloneMetadata(req.GetMetadata()),
	}
	session, err := s.startWebRTCSession(ctx, cfg)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "webrtc negotiation failed: %v", err)
	}
	convID := strings.TrimSpace(cfg.ConversationID)
	sessID := session.SessionID
	if convID == "" {
		convID = strings.TrimSpace(cfg.SessionID)
	}
	if convID == "" {
		convID = sessID
	}
	return &voicepb.WebRTCAnswer{
		Sdp:               session.AnswerSDP,
		SessionId:         sessID,
		ConversationId:    convID,
		Metadata:          buildEventMetadata(cfg.Metadata, cfg.Source, cfg.MimeType),
		UseLegacyPipeline: false,
	}, nil
}
