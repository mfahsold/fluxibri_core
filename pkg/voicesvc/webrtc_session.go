// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build webrtc
// +build webrtc

package voicesvc

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/google/uuid"
	"github.com/mfahsold/fluxibri_core/pkg/metrics"
	"github.com/mfahsold/fluxibri_core/pkg/voice/webrtc"
	voicepb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/voice"
)

// WebRTCSession captures the negotiated SDP answer and diagnostic session ID.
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

// startWebRTCSession accepts a browser SDP offer, sets up the WebRTC ingest pipeline, and returns
// the SDP answer alongside a session identifier. Incoming audio is streamed through the existing
// TranscribeStream/SynthesizeStream implementation so downstream behaviour stays consistent with
// gRPC clients.
func (s *Server) startWebRTCSession(ctx context.Context, cfg webrtcSessionConfig) (*WebRTCSession, error) {
	offer := strings.TrimSpace(cfg.Offer)
	if offer == "" {
		return nil, errors.New("webrtc: offer SDP required")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	sessionID := strings.TrimSpace(cfg.SessionID)
	if sessionID == "" {
		sessionID = uuid.NewString()
	}
	sampleRate := 16000
	channels := 1
	conversationID := strings.TrimSpace(cfg.ConversationID)
	if conversationID == "" {
		conversationID = sessionID
	}

	sessionCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	messenger := newSessionMessenger(sessionCtx)
	metrics.VoiceWebRTCPeersActive.Inc()
	defer func() {
		messenger.Close()
		metrics.VoiceWebRTCPeersActive.Dec()
	}()

	// Feed transcript events into the kiosk via the data channel (JSON payloads).
	rs := newLocalTranscribeStream(sessionCtx, func(ev *voicepb.TranscriptEvent) error {
		payload := transcriptPayload{
			Type:           "transcript",
			ConversationID: conversationID,
			SessionID:      ev.GetSessionId(),
			Text:           ev.GetText(),
			Final:          ev.GetFinal(),
			Language:       ev.GetLanguage(),
			AgentID:        cfg.AgentID,
		}
		if len(ev.GetMetadata()) > 0 {
			payload.Metadata = cloneMetadata(ev.GetMetadata())
		}
		if err := messenger.SendJSON(payload); err != nil {
			return err
		}
		if ev.GetFinal() && strings.TrimSpace(ev.GetText()) != "" {
			go s.streamTTS(sessionCtx, messenger, ev.GetText(), ev.GetLanguage(), sessionID, conversationID, cfg)
		}
		return nil
	})

	transcribeDone := make(chan error, 1)
	go func() {
		transcribeDone <- s.TranscribeStream(rs)
	}()

	var seq int64
	pcmHandler := func(pcm []byte) error {
		if len(pcm) == 0 {
			return nil
		}
		chunk := &voicepb.AudioChunk{
			Data:           append([]byte(nil), pcm...),
			Seq:            atomic.AddInt64(&seq, 1),
			SampleRateHz:   int32(sampleRate),
			Channels:       int32(channels),
			ConversationId: conversationID,
			SessionId:      sessionID,
			Source:         cfg.Source,
			AgentId:        cfg.AgentID,
			MimeType:       cfg.MimeType,
			Metadata:       cloneMetadata(cfg.Metadata),
		}
		return rs.Push(chunk)
	}

	ingest, err := webrtc.NewIngest(webrtc.IngestConfig{
		SampleRate: sampleRate,
		Channels:   channels,
		DataChannel: &webrtc.DataChannelConfig{
			Label: "events",
			OnOpen: func(sender webrtc.DataChannelSender) {
				messenger.Attach(sender)
			},
			OnError: func(err error) {
				if err == nil {
					return
				}
				messenger.SendJSON(errorPayload{Type: "error", Code: "data_channel", Message: err.Error()})
				cancel()
			},
		},
	}, pcmHandler)
	if err != nil {
		return nil, err
	}

	answerReader, err := ingest.Offer(sessionCtx, strings.NewReader(offer))
	if err != nil {
		_ = ingest.Close()
		return nil, err
	}
	answerBytes, err := io.ReadAll(answerReader)
	if err != nil {
		_ = ingest.Close()
		return nil, err
	}

	result := &WebRTCSession{SessionID: sessionID, AnswerSDP: string(answerBytes)}

	// Monitor the transcribe loop: any error should be surfaced to the kiosk.
	go func() {
		if err := <-transcribeDone; err != nil {
			messenger.SendJSON(errorPayload{Type: "error", Code: "transcribe", Message: err.Error()})
			cancel()
		}
	}()

	go func() {
		<-sessionCtx.Done()
		finalChunk := &voicepb.AudioChunk{
			Seq:            atomic.AddInt64(&seq, 1),
			Last:           true,
			SampleRateHz:   int32(sampleRate),
			Channels:       int32(channels),
			ConversationId: conversationID,
			SessionId:      sessionID,
			Source:         cfg.Source,
			AgentId:        cfg.AgentID,
			MimeType:       cfg.MimeType,
			Metadata:       cloneMetadata(cfg.Metadata),
		}
		_ = rs.Push(finalChunk)
		rs.CloseSend(nil)
		_ = ingest.Close()
	}()

	return result, nil
}

// StartWebRTCSession exposes the WebRTC negotiation flow to in-process callers such as the
// standalone voice_service HTTP bridge. It is only available in builds that include WebRTC.
func (s *Server) StartWebRTCSession(ctx context.Context, offer string) (*WebRTCSession, error) {
	return s.startWebRTCSession(ctx, webrtcSessionConfig{Offer: offer})
}

func (s *Server) streamTTS(ctx context.Context, messenger *sessionMessenger, text, language, sessionID, conversationID string, cfg webrtcSessionConfig) {
	if ctx.Err() != nil {
		return
	}
	req := &voicepb.SynthesizeSpeechRequest{Text: text, Language: language, SampleRateHz: 16000}
	stream := newLocalSynthesizeStream(ctx, func(chunk *voicepb.AudioChunk) error {
		if chunk == nil {
			return nil
		}
		payload := ttsPayload{
			Type:           "tts",
			ConversationID: conversationID,
			SessionID:      sessionID,
			Last:           chunk.GetLast(),
			SampleRateHz:   chunk.GetSampleRateHz(),
			Channels:       chunk.GetChannels(),
			Data:           base64.StdEncoding.EncodeToString(chunk.GetData()),
			AgentID:        cfg.AgentID,
		}
		if len(cfg.Metadata) > 0 {
			payload.Metadata = cloneMetadata(cfg.Metadata)
		}
		return messenger.SendJSON(payload)
	})
	if err := s.SynthesizeStream(req, stream); err != nil {
		messenger.SendJSON(errorPayload{Type: "error", Code: "tts", Message: err.Error()})
	}
}

type transcriptPayload struct {
	Type           string            `json:"type"`
	ConversationID string            `json:"conversation_id"`
	SessionID      string            `json:"session_id,omitempty"`
	Text           string            `json:"text"`
	Final          bool              `json:"final"`
	Language       string            `json:"language,omitempty"`
	AgentID        string            `json:"agent_id,omitempty"`
	Metadata       map[string]string `json:"metadata,omitempty"`
}

type ttsPayload struct {
	Type           string            `json:"type"`
	ConversationID string            `json:"conversation_id"`
	SessionID      string            `json:"session_id,omitempty"`
	Last           bool              `json:"last"`
	SampleRateHz   int32             `json:"sample_rate_hz"`
	Channels       int32             `json:"channels"`
	Data           string            `json:"data"`
	AgentID        string            `json:"agent_id,omitempty"`
	Metadata       map[string]string `json:"metadata,omitempty"`
}

func cloneMetadata(src map[string]string) map[string]string {
	if len(src) == 0 {
		return nil
	}
	out := make(map[string]string, len(src))
	for k, v := range src {
		out[k] = v
	}
	return out
}

type errorPayload struct {
	Type    string `json:"type"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

type sessionMessenger struct {
	ctx     context.Context
	mu      sync.Mutex
	sender  webrtc.DataChannelSender
	pending []string
	closed  bool
}

func newSessionMessenger(ctx context.Context) *sessionMessenger {
	return &sessionMessenger{ctx: ctx, pending: make([]string, 0, 16)}
}

func (m *sessionMessenger) Attach(sender webrtc.DataChannelSender) {
	if sender == nil {
		return
	}
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		_ = sender.Close()
		return
	}
	m.sender = sender
	pending := append([]string(nil), m.pending...)
	m.pending = nil
	m.mu.Unlock()
	for _, msg := range pending {
		_ = sender.SendText(msg)
	}
}

func (m *sessionMessenger) SendJSON(payload any) error {
	if payload == nil {
		return nil
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	msg := string(data)
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return context.Canceled
	}
	if m.sender == nil {
		m.pending = append(m.pending, msg)
		return nil
	}
	return m.sender.SendText(msg)
}

func (m *sessionMessenger) Close() {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	m.closed = true
	sender := m.sender
	m.sender = nil
	m.pending = nil
	m.mu.Unlock()
	if sender != nil {
		_ = sender.Close()
	}
}
