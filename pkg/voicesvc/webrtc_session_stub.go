// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !webrtc
// +build !webrtc

package voicesvc

import (
	"context"
	"errors"
)

// WebRTCSession mirrors the structure returned in webrtc-enabled builds.
type WebRTCSession struct {
	SessionID string
	AnswerSDP string
}

type webrtcSessionConfig struct {
	Offer          string
	ConversationID string
	SessionID      string
	Source         string
	AgentID        string
	MimeType       string
	Metadata       map[string]string
}

// startWebRTCSession is unavailable when the binary is built without the
// `webrtc` build tag.
func (s *Server) startWebRTCSession(context.Context, webrtcSessionConfig) (*WebRTCSession, error) {
	return nil, errors.New("webrtc: build without 'webrtc' tag")
}

func (s *Server) StartWebRTCSession(ctx context.Context, offer string) (*WebRTCSession, error) {
	return s.startWebRTCSession(ctx, webrtcSessionConfig{Offer: offer})
}
