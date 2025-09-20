package voicesvc

import (
    "bytes"
    "context"
    "encoding/binary"
    "net"
    "os"
    "path/filepath"
    "testing"
    "time"

    voicepb "github.com/mfahsold/llm_local/proto/fluxibri/voice"
    "google.golang.org/grpc"
    "google.golang.org/grpc/credentials/insecure"
)

// makeSilenceWAV generates a small mono 16-bit PCM WAV at 16kHz.
func makeSilenceWAV(samples int) []byte {
    // WAV header for PCM: RIFF chunk, fmt subchunk, data subchunk.
    var (
        numChannels   uint16 = 1
        sampleRate    uint32 = 16000
        bitsPerSample uint16 = 16
        byteRate              = sampleRate * uint32(numChannels) * uint32(bitsPerSample/8)
        blockAlign    uint16 = numChannels * (bitsPerSample / 8)
    )
    dataSize := uint32(samples) * uint32(bitsPerSample/8) * uint32(numChannels)
    riffSize := 36 + dataSize

    buf := &bytes.Buffer{}
    buf.WriteString("RIFF")
    _ = binary.Write(buf, binary.LittleEndian, riffSize)
    buf.WriteString("WAVE")
    buf.WriteString("fmt ")
    _ = binary.Write(buf, binary.LittleEndian, uint32(16))        // Subchunk1Size for PCM
    _ = binary.Write(buf, binary.LittleEndian, uint16(1))         // AudioFormat PCM
    _ = binary.Write(buf, binary.LittleEndian, numChannels)
    _ = binary.Write(buf, binary.LittleEndian, sampleRate)
    _ = binary.Write(buf, binary.LittleEndian, byteRate)
    _ = binary.Write(buf, binary.LittleEndian, blockAlign)
    _ = binary.Write(buf, binary.LittleEndian, bitsPerSample)
    buf.WriteString("data")
    _ = binary.Write(buf, binary.LittleEndian, dataSize)
    // Write silence samples (all zeros)
    buf.Grow(int(dataSize))
    buf.Write(bytes.Repeat([]byte{0, 0}, samples))
    return buf.Bytes()
}

func TestVoiceService_HealthAndTranscribe(t *testing.T) {
    // Prepare env for whisper-mini stub.
    bin := filepath.Join("scripts", "testbin", "whisper-dummy")
    if _, err := os.Stat(bin); err != nil {
        t.Skip("whisper dummy missing")
    }
    t.Setenv("WHISPER_BIN", bin)
    // Model file placeholder
    tmpModel := filepath.Join(t.TempDir(), "ggml-tiny.en.bin")
    if err := os.WriteFile(tmpModel, []byte("fake-model"), 0o644); err != nil {
        t.Fatalf("write model: %v", err)
    }
    t.Setenv("WHISPER_MODEL_PATH", tmpModel)
    // Consistent pipeline defaults
    t.Setenv("VOICE_SAMPLE_RATE", "16000")
    t.Setenv("VOICE_CHANNELS", "1")

    lis, err := net.Listen("tcp", "127.0.0.1:0")
    if err != nil {
        t.Fatalf("listen: %v", err)
    }

    srv := NewServer()
    go func() {
        _ = srv.Serve(lis)
    }()
    defer func() { _ = lis.Close() }()

    ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
    defer cancel()

    conn, err := grpc.DialContext(ctx, lis.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
    if err != nil {
        t.Fatalf("dial: %v", err)
    }
    defer func() { _ = conn.Close() }()

    client := voicepb.NewVoiceServiceClient(conn)

    // Health should be queryable even if not fully ready on some envs.
    if h, err := client.Health(ctx, &voicepb.HealthRequest{}); err != nil {
        t.Fatalf("health: %v", err)
    } else if h == nil {
        t.Fatalf("health: nil response")
    }

    // Build a small silent wav blob.
    wav := makeSilenceWAV(1600) // 0.1s at 16kHz
    resp, err := client.TranscribeAudio(ctx, &voicepb.TranscribeAudioRequest{
        Audio: &voicepb.AudioBlob{
            Data:         wav,
            Encoding:     voicepb.AudioEncoding_AUDIO_ENCODING_LINEAR16,
            SampleRateHz: 16000,
            Channels:     1,
        },
        HintLanguage: "en",
    })
    if err != nil {
        t.Fatalf("transcribe: %v", err)
    }
    if got := resp.GetTranscript(); got == "" {
        t.Fatalf("empty transcript, want non-empty")
    }
}

