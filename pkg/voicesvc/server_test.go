// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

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

	voicepb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/voice"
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
		byteRate             = sampleRate * uint32(numChannels) * uint32(bitsPerSample/8)
		blockAlign    uint16 = numChannels * (bitsPerSample / 8)
	)
	dataSize := uint32(samples) * uint32(bitsPerSample/8) * uint32(numChannels)
	riffSize := 36 + dataSize

	buf := &bytes.Buffer{}
	buf.WriteString("RIFF")
	_ = binary.Write(buf, binary.LittleEndian, riffSize)
	buf.WriteString("WAVE")
	buf.WriteString("fmt ")
	_ = binary.Write(buf, binary.LittleEndian, uint32(16)) // Subchunk1Size for PCM
	_ = binary.Write(buf, binary.LittleEndian, uint16(1))  // AudioFormat PCM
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
	client, cleanup := startTestVoiceService(t)
	defer cleanup()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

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
		LanguageHint: "en",
	})
	if err != nil {
		t.Fatalf("transcribe: %v", err)
	}
	if got := resp.GetTranscript(); got == "" {
		t.Fatalf("empty transcript, want non-empty")
	}
}

func TestVoiceService_TranscribeStreamJitter(t *testing.T) {
	client, cleanup := startTestVoiceService(t)
	defer cleanup()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	stream, err := client.TranscribeStream(ctx)
	if err != nil {
		t.Fatalf("TranscribeStream: %v", err)
	}

	convID := "conv-jitter"
	pcm := make([]byte, 3200) // 1600 samples of silence
	if err := stream.Send(&voicepb.AudioChunk{Seq: 1, Data: pcm[:1600], SampleRateHz: 16000, Channels: 1, ConversationId: convID, LanguageHint: "en"}); err != nil {
		t.Fatalf("send chunk1: %v", err)
	}
	time.Sleep(5 * time.Millisecond)
	if err := stream.Send(&voicepb.AudioChunk{Seq: 2, Data: pcm[1600:], SampleRateHz: 16000, Channels: 1}); err != nil {
		t.Fatalf("send chunk2: %v", err)
	}
	time.Sleep(5 * time.Millisecond)
	if err := stream.Send(&voicepb.AudioChunk{Seq: 3, Last: true, SampleRateHz: 16000, Channels: 1}); err != nil {
		t.Fatalf("send last: %v", err)
	}

	deadline := time.Now().Add(2 * time.Second)
	var final *voicepb.TranscriptEvent
	for time.Now().Before(deadline) {
		ev, err := stream.Recv()
		if err != nil {
			t.Fatalf("recv: %v", err)
		}
		if ev.GetFinal() {
			final = ev
			break
		}
	}
	if final == nil {
		t.Fatalf("did not receive final transcript event")
	}
	if final.GetConversationId() != convID {
		t.Fatalf("conversation id mismatch: got %q want %q", final.GetConversationId(), convID)
	}
	if final.GetLanguage() != "en" {
		t.Fatalf("language mismatch: got %q want en", final.GetLanguage())
	}
	if final.GetText() == "" {
		t.Fatalf("final transcript empty")
	}
}

func startTestVoiceService(t *testing.T) (voicepb.VoiceServiceClient, func()) {
	t.Helper()
	bin := filepath.Join("scripts", "testbin", "whisper-dummy")
	if _, err := os.Stat(bin); err != nil {
		t.Skip("whisper dummy missing")
	}
	t.Setenv("WHISPER_BIN", bin)
	tmpModel := filepath.Join(t.TempDir(), "ggml-tiny.en.bin")
	if err := os.WriteFile(tmpModel, []byte("fake-model"), 0o644); err != nil {
		t.Fatalf("write model: %v", err)
	}
	t.Setenv("WHISPER_MODEL_PATH", tmpModel)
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

	dialCtx, cancelDial := context.WithTimeout(context.Background(), 5*time.Second)
	conn, err := grpc.DialContext(dialCtx, lis.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		cancelDial()
		lis.Close()
		t.Fatalf("dial: %v", err)
	}
	client := voicepb.NewVoiceServiceClient(conn)

	cleanup := func() {
		cancelDial()
		_ = conn.Close()
		_ = lis.Close()
	}
	return client, cleanup
}
