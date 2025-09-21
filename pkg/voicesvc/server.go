package voicesvc

import (
    "context"
    "io"
    "net"
    "os"
    "path/filepath"
    "time"

    "github.com/google/uuid"
    voice "github.com/mfahsold/llm_local/pkg/voice"
    voicepb "github.com/mfahsold/llm_local/proto/fluxibri/voice"
    "google.golang.org/grpc"
    "google.golang.org/grpc/codes"
    "google.golang.org/grpc/status"
)

// Server implements the VoiceService gRPC API.
type Server struct {
    voicepb.UnimplementedVoiceServiceServer

    // PipelineFactory builds a Pipeline instance on demand.
    // Defaults to voice.NewPipelineFromEnv.
    PipelineFactory func() (*voice.Pipeline, error)
}

// NewServer returns a VoiceService server.
func NewServer() *Server {
    return &Server{PipelineFactory: voice.NewPipelineFromEnv}
}

// Health reports readiness and probes environment configuration.
func (s *Server) Health(ctx context.Context, _ *voicepb.HealthRequest) (*voicepb.HealthResponse, error) {
    st := voice.StatusFromEnv()
    // Consider STT ready when backend resolves and binary+model are valid.
    sttReady := st.BackendError == "" && st.BinaryError == "" && st.ModelError == ""
    var msg string
    if issues := st.Issues(); len(issues) > 0 {
        // Simple summary concatenation; callers can surface status via CLI/TUI.
        for i, it := range issues {
            if i > 0 {
                msg += "; "
            }
            msg += it
        }
    }
    return &voicepb.HealthResponse{
        Ready:           st.Ready,
        SttReady:        sttReady,
        VadReady:        false,
        TtsReady:        false,
        TranslateReady:  false,
        Message:         msg,
    }, nil
}

// TranscribeAudio accepts a single audio blob (WAV/LINEAR16) and runs the pipeline.
func (s *Server) TranscribeAudio(ctx context.Context, req *voicepb.TranscribeAudioRequest) (*voicepb.TranscribeAudioResponse, error) {
    if req == nil || req.Audio == nil || len(req.Audio.Data) == 0 {
        return nil, status.Error(codes.InvalidArgument, "audio blob required")
    }
    // Persist to a temp WAV so the existing pipeline can normalise via ffmpeg when needed.
    tmpDir := os.TempDir()
    if v := os.Getenv("FLUXIBRI_TMP"); v != "" {
        tmpDir = v
    }
    // Use .wav extension to allow Pipeline.normalise short-circuit when already suitable.
    f, err := os.CreateTemp(tmpDir, "voice-*.wav")
    if err != nil {
        return nil, status.Errorf(codes.Internal, "create temp: %v", err)
    }
    tmpPath := f.Name()
    if _, err := f.Write(req.Audio.Data); err != nil {
        _ = f.Close()
        _ = os.Remove(tmpPath)
        return nil, status.Errorf(codes.Internal, "write temp wav: %v", err)
    }
    if err := f.Close(); err != nil {
        _ = os.Remove(tmpPath)
        return nil, status.Errorf(codes.Internal, "close temp wav: %v", err)
    }
    defer func() { _ = os.Remove(tmpPath) }()

    // Build pipeline lazily per call (simple and robust).
    factory := s.PipelineFactory
    if factory == nil {
        factory = voice.NewPipelineFromEnv
    }
    pipe, err := factory()
    if err != nil {
        return nil, status.Errorf(codes.FailedPrecondition, "pipeline: %v", err)
    }
    defer func() { _ = pipe.Close() }()

    start := time.Now()
    jobID := uuid.NewString()
    res, err := pipe.Process(ctx, voice.Job{
        JobID:      jobID,
        AudioPath:  tmpPath,
        Language:   req.GetHintLanguage(),
        SampleRate: int(req.Audio.GetSampleRateHz()),
        Channels:   int(req.Audio.GetChannels()),
    })
    if err != nil {
        return nil, status.Errorf(codes.Internal, "process: %v", err)
    }
    latency := time.Since(start).Milliseconds()
    return &voicepb.TranscribeAudioResponse{
        Transcript:       res.Transcript,
        DetectedLanguage: req.GetHintLanguage(),
        Confidence:       0, // unknown for whisper-mini path today
        LatencyMs:        latency,
    }, nil
}

// Register attaches the service to a gRPC server.
func (s *Server) Register(gs *grpc.Server) {
    voicepb.RegisterVoiceServiceServer(gs, s)
}

// Serve starts a gRPC server on the given listener.
func (s *Server) Serve(lis net.Listener) error {
    gs := grpc.NewServer()
    s.Register(gs)
    return gs.Serve(lis)
}

// TranscribeStream implements duplex streaming STT by buffering PCM chunks into a
// temporary WAV file and returning a single final transcript event. Partial
// results are not emitted yet; this preserves API compatibility and enables
// WebRTC clients to stream audio without blocking on a single blob.
func (s *Server) TranscribeStream(stream voicepb.VoiceService_TranscribeStreamServer) error {
    ctx := stream.Context()
    // Create temp WAV with default 16 kHz mono unless client specifies
    sampleRate := 16000
    channels := 1
    // temp file path (ensure cleanup)
    tmpDir := os.TempDir()
    if v := os.Getenv("FLUXIBRI_TMP"); v != "" {
        tmpDir = v
    }
    f, err := os.CreateTemp(tmpDir, "voice-stream-*.wav")
    if err != nil {
        return status.Errorf(codes.Internal, "create temp wav: %v", err)
    }
    tmpPath := f.Name()
    // WAV writer handles header and size bookkeeping
    ww, err := NewWAVWriter(f, sampleRate, channels)
    if err != nil {
        _ = f.Close()
        _ = os.Remove(tmpPath)
        return status.Errorf(codes.Internal, "wav init: %v", err)
    }
    var gotAny bool
    for {
        if ctx.Err() != nil {
            _ = ww.Close()
            _ = os.Remove(tmpPath)
            return ctx.Err()
        }
        chunk, err := stream.Recv()
        if err == io.EOF {
            break
        }
        if err != nil {
            _ = ww.Close()
            _ = os.Remove(tmpPath)
            return err
        }
        if sr := int(chunk.GetSampleRateHz()); sr > 0 && sr != sampleRate {
            sampleRate = sr
            ww.SetFormat(sampleRate, channels)
        }
        if ch := int(chunk.GetChannels()); ch > 0 && ch != channels {
            channels = ch
            ww.SetFormat(sampleRate, channels)
        }
        if data := chunk.GetData(); len(data) > 0 {
            if _, err := ww.Write(data); err != nil {
                _ = ww.Close()
                _ = os.Remove(tmpPath)
                return status.Errorf(codes.Internal, "wav write: %v", err)
            }
            gotAny = true
        }
        if chunk.GetLast() {
            break
        }
    }
    if err := ww.Close(); err != nil {
        _ = os.Remove(tmpPath)
        return status.Errorf(codes.Internal, "wav close: %v", err)
    }
    defer func() { _ = os.Remove(tmpPath) }()
    if !gotAny {
        return status.Error(codes.InvalidArgument, "no audio received")
    }
    factory := s.PipelineFactory
    if factory == nil {
        factory = voice.NewPipelineFromEnv
    }
    pipe, err := factory()
    if err != nil {
        return status.Errorf(codes.FailedPrecondition, "pipeline: %v", err)
    }
    defer func() { _ = pipe.Close() }()
    res, err := pipe.Process(ctx, voice.Job{JobID: "stream", AudioPath: tmpPath, SampleRate: sampleRate, Channels: channels})
    if err != nil {
        return status.Errorf(codes.Internal, "process: %v", err)
    }
    // Emit a single final transcript event (partial streaming to follow)
    ev := &voicepb.TranscriptEvent{Text: res.Transcript, Final: true}
    if err := stream.Send(ev); err != nil {
        return err
    }
    return nil
}

// SynthesizeSpeech is not yet implemented; TTS pipeline (Piper) integration pending.
func (s *Server) SynthesizeSpeech(ctx context.Context, req *voicepb.SynthesizeSpeechRequest) (*voicepb.SynthesizeSpeechResponse, error) {
    return nil, status.Error(codes.Unimplemented, "tts not implemented")
}

// SynthesizeStream is not yet implemented.
func (s *Server) SynthesizeStream(req *voicepb.SynthesizeSpeechRequest, stream voicepb.VoiceService_SynthesizeStreamServer) error {
    return status.Error(codes.Unimplemented, "tts stream not implemented")
}

// WakeEvents streams wake-word events when a watcher is configured via env.
func (s *Server) WakeEvents(req *voicepb.WakeEventsRequest, stream voicepb.VoiceService_WakeEventsServer) error {
    ctx := stream.Context()
    watcher, err := voice.NewWakeWatcherFromEnv()
    if err != nil {
        return status.Errorf(codes.FailedPrecondition, "wake watcher: %v", err)
    }
    if watcher == nil {
        return status.Error(codes.FailedPrecondition, "wake watcher disabled")
    }
    // Emit current (last) when not since_last
    if !req.GetSinceLast() {
        if ts := watcher.LastWake(); !ts.IsZero() {
            _ = stream.Send(&voicepb.WakeEvent{UnixMs: ts.UnixMilli(), Source: watcher.Source(), Kind: watcher.Kind()})
        }
    }
    // Run watcher in background and forward events
    cctx, cancel := context.WithCancel(ctx)
    defer cancel()
    go func() { _ = watcher.Run(cctx) }()
    for {
        select {
        case <-ctx.Done():
            return ctx.Err()
        case ts, ok := <-watcher.Events():
            if !ok {
                return nil
            }
            if err := stream.Send(&voicepb.WakeEvent{UnixMs: ts.UnixMilli(), Source: watcher.Source(), Kind: watcher.Kind()}); err != nil {
                return err
            }
        }
    }
}

// AddrFromEnv returns the listening address for the service.
// VOICE_SERVICE_ADDR takes precedence; VOICE_SERVICE_HOST/PORT are fallback; default ":59052".
func AddrFromEnv() string {
    if v := os.Getenv("VOICE_SERVICE_ADDR"); v != "" {
        return v
    }
    host := os.Getenv("VOICE_SERVICE_HOST")
    if host == "" {
        host = "0.0.0.0"
    }
    port := os.Getenv("VOICE_SERVICE_PORT")
    if port == "" {
        port = "59052"
    }
    return net.JoinHostPort(host, port)
}

// TempWAVPath returns a path hint for tests; not used by production.
func TempWAVPath(dir string) string { return filepath.Join(dir, "voice-test.wav") }
