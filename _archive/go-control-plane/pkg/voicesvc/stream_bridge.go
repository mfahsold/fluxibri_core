// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build webrtc
// +build webrtc

package voicesvc

import (
	"context"
	"io"
	"sync"

	"google.golang.org/grpc/metadata"

	voicepb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/voice"
)

// localTranscribeStream bridges an in-process producer with the gRPC server implementation so
// WebRTC sessions can reuse TranscribeStream without a network hop.
type localTranscribeStream struct {
	ctx      context.Context
	sendFn   func(*voicepb.TranscriptEvent) error
	recvCh   chan *voicepb.AudioChunk
	closeMu  sync.Mutex
	closed   bool
	closeErr error
}

func newLocalTranscribeStream(ctx context.Context, send func(*voicepb.TranscriptEvent) error) *localTranscribeStream {
	if ctx == nil {
		ctx = context.Background()
	}
	return &localTranscribeStream{
		ctx:    ctx,
		sendFn: send,
		recvCh: make(chan *voicepb.AudioChunk, 32),
	}
}

// Push enqueues an audio chunk so TranscribeStream can consume it via Recv.
func (s *localTranscribeStream) Push(chunk *voicepb.AudioChunk) error {
	if chunk == nil {
		return nil
	}
	select {
	case <-s.ctx.Done():
		return s.ctx.Err()
	case s.recvCh <- chunk:
		return nil
	}
}

// CloseSend signals no further audio chunks will arrive. An optional error can be recorded and
// returned on the next Recv call (useful for surfacing ingest failures).
func (s *localTranscribeStream) CloseSend(err error) {
	s.closeMu.Lock()
	if s.closed {
		s.closeMu.Unlock()
		return
	}
	s.closed = true
	s.closeErr = err
	close(s.recvCh)
	s.closeMu.Unlock()
}

// Context implements the gRPC stream interface.
func (s *localTranscribeStream) Context() context.Context { return s.ctx }

// Implement grpc.ServerStream minimal methods
func (s *localTranscribeStream) SetHeader(metadata.MD) error  { return nil }
func (s *localTranscribeStream) SendHeader(metadata.MD) error { return nil }
func (s *localTranscribeStream) SetTrailer(metadata.MD)       {}
func (s *localTranscribeStream) SendMsg(any) error            { return nil }
func (s *localTranscribeStream) RecvMsg(any) error            { return io.EOF }

// Send forwards transcript events to the provided callback.
func (s *localTranscribeStream) Send(ev *voicepb.TranscriptEvent) error {
	if s.sendFn == nil {
		return nil
	}
	return s.sendFn(ev)
}

// Recv delivers audio chunks previously queued via Push. When the producer closes the channel,
// Recv returns io.EOF (or the provided close error when present).
func (s *localTranscribeStream) Recv() (*voicepb.AudioChunk, error) {
	select {
	case <-s.ctx.Done():
		return nil, s.ctx.Err()
	case chunk, ok := <-s.recvCh:
		if !ok {
			s.closeMu.Lock()
			err := s.closeErr
			s.closeMu.Unlock()
			if err != nil {
				return nil, err
			}
			return nil, io.EOF
		}
		return chunk, nil
	}
}

// localSynthesizeStream adapts the server-streaming TTS RPC so we can capture audio chunks.
type localSynthesizeStream struct {
	ctx    context.Context
	sendFn func(*voicepb.AudioChunk) error
}

func newLocalSynthesizeStream(ctx context.Context, send func(*voicepb.AudioChunk) error) *localSynthesizeStream {
	if ctx == nil {
		ctx = context.Background()
	}
	return &localSynthesizeStream{ctx: ctx, sendFn: send}
}

func (s *localSynthesizeStream) Context() context.Context { return s.ctx }

func (s *localSynthesizeStream) Send(chunk *voicepb.AudioChunk) error {
	if s.sendFn == nil {
		return nil
	}
	return s.sendFn(chunk)
}

func (s *localSynthesizeStream) SetHeader(metadata.MD) error { return nil }

func (s *localSynthesizeStream) SendHeader(metadata.MD) error { return nil }

func (s *localSynthesizeStream) SetTrailer(metadata.MD) {}

func (s *localSynthesizeStream) SendMsg(any) error { return nil }

func (s *localSynthesizeStream) RecvMsg(any) error { return io.EOF }
