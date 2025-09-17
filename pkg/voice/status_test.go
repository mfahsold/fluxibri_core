package voice

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStatusFromEnvMissing(t *testing.T) {
	t.Setenv("WHISPER_BIN", "")
	t.Setenv("WHISPER_MODEL_PATH", "")
	t.Setenv("FFMPEG_BIN", "")
	status := StatusFromEnv()
	if status.Ready {
		t.Fatalf("expected status not ready")
	}
	if status.BinaryError == "" {
		t.Fatalf("expected binary error, got none")
	}
	if status.ModelError == "" {
		t.Fatalf("expected model error, got none")
	}
}

func TestStatusFromEnvReady(t *testing.T) {
	bin := filepath.Join("scripts", "testbin", "whisper-dummy")
	if _, err := os.Stat(bin); err != nil {
		t.Skip("whisper dummy missing")
	}
	model, err := os.CreateTemp(t.TempDir(), "model-*.bin")
	if err != nil {
		t.Fatalf("Temp model: %v", err)
	}
	if err := model.Close(); err != nil {
		t.Fatalf("Close model: %v", err)
	}
	ffmpeg := filepath.Join("scripts", "testbin", "ffmpeg-dummy")
	if _, err := os.Stat(ffmpeg); err != nil {
		t.Skip("ffmpeg dummy missing")
	}
	t.Setenv("WHISPER_BIN", bin)
	t.Setenv("WHISPER_MODEL_PATH", model.Name())
	t.Setenv("FFMPEG_BIN", ffmpeg)
	t.Setenv("WHISPER_THREADS", "4")
	t.Setenv("VOICE_SAMPLE_RATE", "22050")
	t.Setenv("VOICE_CHANNELS", "2")
	status := StatusFromEnv()
	if !status.Ready {
		t.Fatalf("expected status ready, got %+v", status)
	}
	if status.BinaryExec != bin {
		t.Fatalf("unexpected binary exec %q", status.BinaryExec)
	}
	if status.ModelName == "" {
		t.Fatalf("expected model name")
	}
	if status.SampleRate != 22050 {
		t.Fatalf("unexpected sample rate %d", status.SampleRate)
	}
	if status.Channels != 2 {
		t.Fatalf("unexpected channels %d", status.Channels)
	}
	if status.FFmpegPath != ffmpeg {
		t.Fatalf("unexpected ffmpeg path %q", status.FFmpegPath)
	}
}
