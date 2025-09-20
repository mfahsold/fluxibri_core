//go:build webrtc

package webrtc

import (
    "context"
    "io"
    "strings"

    pionwebrtc "github.com/pion/webrtc/v3"
)

// pionIngest implements Ingest using pion/webrtc.
type pionIngest struct {
    api    *pionwebrtc.API
    pc     *pionwebrtc.PeerConnection
    cfg    IngestConfig
    handle PCMChunkHandler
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

    // On incoming tracks, gather audio and invoke handler.
    pc.OnTrack(func(track *pionwebrtc.TrackRemote, _ *pionwebrtc.RTPReceiver) {
        // Note: A full implementation would depay/opus-decode and resample to cfg.SampleRate/Channels.
        // Here we just drain RTP for skeleton completeness.
        buf := make([]byte, 1500)
        for ctx.Err() == nil {
            _, _, err := track.Read(buf)
            if err != nil { return }
            // Decoding to PCM intentionally omitted in this scaffold.
        }
    })

    // Read remote SDP
    var b strings.Builder
    if _, err := io.Copy(&b, remote); err != nil { return nil, err }
    offer := pionwebrtc.SessionDescription{Type: pionwebrtc.SDPTypeOffer, SDP: b.String()}
    if err := pc.SetRemoteDescription(offer); err != nil { return nil, err }
    answer, err := pc.CreateAnswer(nil)
    if err != nil { return nil, err }
    if err := pc.SetLocalDescription(answer); err != nil { return nil, err }
    return strings.NewReader(answer.SDP), nil
}

func (s *pionIngest) Close() error {
    if s.pc != nil { _ = s.pc.Close() }
    return nil
}

