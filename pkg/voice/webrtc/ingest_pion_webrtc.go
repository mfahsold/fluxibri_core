// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build webrtc

package webrtc

import (
	"context"
	"errors"
	"io"
	"strings"

	pionwebrtc "github.com/pion/webrtc/v3"
	// rtp imported in audio_dsp.go helpers
	gopus "layeh.com/gopus"
)

// pionIngest implements Ingest using pion/webrtc.
type pionIngest struct {
	api    *pionwebrtc.API
	pc     *pionwebrtc.PeerConnection
	cfg    IngestConfig
	handle PCMChunkHandler
	dc     *pionwebrtc.DataChannel
}

// NewIngest constructs a pion/webrtc-backed ingest when built with the 'webrtc' tag.
func NewIngest(cfg IngestConfig, handler PCMChunkHandler) (Ingest, error) {
	s := &pionIngest{cfg: cfg, handle: handler}
	m := pionwebrtc.MediaEngine{}
	// Register minimal audio codecs (Opus for transport; we will decode to PCM via RTP depay if needed)
	if err := m.RegisterDefaultCodecs(); err != nil {
		return nil, err
	}
	api := pionwebrtc.NewAPI(pionwebrtc.WithMediaEngine(&m))
	s.api = api
	return s, nil
}

// Offer accepts a remote SDP offer (as text) and returns a local SDP answer (as text reader).
func (s *pionIngest) Offer(ctx context.Context, remote io.Reader) (io.Reader, error) {
	// Create a new PeerConnection per session
	pc, err := s.api.NewPeerConnection(pionwebrtc.Configuration{})
	if err != nil {
		return nil, err
	}
	s.pc = pc

	if cfg := s.cfg.DataChannel; cfg != nil && cfg.Label != "" {
		dc, err := pc.CreateDataChannel(cfg.Label, nil)
		if err != nil {
			return nil, err
		}
		s.dc = dc
		sender := &pionDataChannelSender{dc: dc}
		dc.OnOpen(func() {
			if cfg.OnOpen != nil {
				cfg.OnOpen(sender)
			}
		})
		dc.OnClose(func() {
			if cfg.OnError != nil {
				cfg.OnError(errors.New("data channel closed"))
			}
		})
		dc.OnError(func(err error) {
			if cfg.OnError != nil {
				cfg.OnError(err)
			}
		})
	}

	// On incoming tracks, decode Opus → PCM16 and feed handler in small chunks.
	pc.OnTrack(func(track *pionwebrtc.TrackRemote, _ *pionwebrtc.RTPReceiver) {
		if track.Kind() != pionwebrtc.RTPCodecTypeAudio {
			return
		}
		codec := track.Codec()
		// Default WebRTC Opus clock is 48 kHz
		srcRate := int(codec.ClockRate)
		if srcRate == 0 {
			srcRate = 48000
		}
		// Assume mono from mic unless SDP signals stereo explicitly.
		srcChannels := 1
		// Create Opus decoder
		dec, err := gopus.NewDecoder(48000, srcChannels)
		if err != nil {
			// Can't surface to caller easily here; drop track
			return
		}
		// Use ReadRTP to obtain payloads in order; keep a small buffer for PCM
		// and forward after resampling to target cfg.
		for ctx.Err() == nil {
			pkt, _, err := track.ReadRTP()
			if err != nil {
				return
			}
			// Only handle Opus
			if !strings.EqualFold(codec.MimeType, pionwebrtc.MimeTypeOpus) {
				continue
			}
			pcm, err := decodeOpusPacket(dec, pkt)
			if err != nil {
				// skip corrupt packet
				continue
			}
			// Resample/mix to desired output
			out := resampleMixPCM16(pcm, srcRate, srcChannels, s.cfg.SampleRate, s.cfg.Channels)
			if len(out) == 0 {
				continue
			}
			// Fire-and-forget; handler decides on aggregation/cadence
			_ = s.handle(out)
		}
	})

	// Read remote SDP
	var b strings.Builder
	if _, err := io.Copy(&b, remote); err != nil {
		return nil, err
	}
	offer := pionwebrtc.SessionDescription{Type: pionwebrtc.SDPTypeOffer, SDP: b.String()}
	if err := pc.SetRemoteDescription(offer); err != nil {
		return nil, err
	}
	answer, err := pc.CreateAnswer(nil)
	if err != nil {
		return nil, err
	}
	if err := pc.SetLocalDescription(answer); err != nil {
		return nil, err
	}
	return strings.NewReader(answer.SDP), nil
}

func (s *pionIngest) Close() error {
	if s.pc != nil {
		_ = s.pc.Close()
	}
	return nil
}

type pionDataChannelSender struct {
	dc *pionwebrtc.DataChannel
}

func (s *pionDataChannelSender) SendText(msg string) error {
	if s.dc == nil {
		return errors.New("data channel closed")
	}
	return s.dc.SendText(msg)
}

func (s *pionDataChannelSender) Close() error {
	if s.dc == nil {
		return nil
	}
	return s.dc.Close()
}
