// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package voice

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStatusFromEnvMissing(t *testing.T) {
	t.Setenv("WHISPER_BIN", "")
	t.Setenv("WHISPER_MODEL_PATH", "")
	t.Setenv("FFMPEG_BIN", "")
	t.Setenv("VOICE_STT_BACKEND", "")
	t.Setenv("VOICE_CORRECTOR", "")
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
	if status.Backend != backendWhisper {
		t.Fatalf("expected backend %q, got %q", backendWhisper, status.Backend)
	}
	if status.Corrector != correctorNone {
		t.Fatalf("expected corrector %q, got %q", correctorNone, status.Corrector)
	}
	if status.WakeSource != "" {
		t.Fatalf("expected wake source empty, got %q", status.WakeSource)
	}
	if status.WakeError != "" {
		t.Fatalf("expected no wake error, got %q", status.WakeError)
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
	t.Setenv("VOICE_STT_BACKEND", "whisper")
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
	if status.Backend != backendWhisper {
		t.Fatalf("unexpected backend %q", status.Backend)
	}
	if status.Corrector != correctorNone {
		t.Fatalf("unexpected corrector %q", status.Corrector)
	}
	if status.BackendError != "" {
		t.Fatalf("unexpected backend error %q", status.BackendError)
	}
	if status.CorrectorError != "" {
		t.Fatalf("unexpected corrector error %q", status.CorrectorError)
	}
	if status.WakeSource != "" {
		t.Fatalf("unexpected wake source %q", status.WakeSource)
	}
}

func TestStatusFromEnvBackendGranite(t *testing.T) {
	t.Setenv("VOICE_STT_BACKEND", "granite")
	t.Setenv("WHISPER_BIN", "")
	t.Setenv("WHISPER_MODEL_PATH", "")
	status := StatusFromEnv()
	if status.Backend != backendGranite {
		t.Fatalf("expected backend granite, got %q", status.Backend)
	}
	if status.BackendError == "" {
		t.Fatalf("expected backend error for granite")
	}
}

func TestStatusFromEnvCorrectorLLMNoModel(t *testing.T) {
	t.Setenv("VOICE_CORRECTOR", "llm")
	t.Setenv("VOICE_CORRECTOR_MODEL_PATH", "")
	t.Setenv("SMALL_MODEL_PATH", "")
	status := StatusFromEnv()
	if status.Corrector != correctorLLM {
		t.Fatalf("expected corrector llm, got %q", status.Corrector)
	}
	if status.CorrectorError == "" {
		t.Fatalf("expected corrector error when model path missing")
	}
}

func TestStatusFromEnvWakeFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "wake.flag")
	if err := os.WriteFile(path, []byte{}, 0o644); err != nil {
		t.Fatalf("write wake file: %v", err)
	}
	if err := os.Chtimes(path, time.Unix(1234, 0), time.Unix(1234, 0)); err != nil {
		t.Fatalf("chtimes: %v", err)
	}
	t.Setenv("VOICE_WAKE_FILE", path)
	status := StatusFromEnv()
	if status.WakeSource != path {
		t.Fatalf("expected wake source %q, got %q", path, status.WakeSource)
	}
	if status.WakeKind != "file" {
		t.Fatalf("expected wake kind file, got %q", status.WakeKind)
	}
	if status.WakeLastUnix != 1234 {
		t.Fatalf("expected wake last unix 1234, got %d", status.WakeLastUnix)
	}
	if status.WakeError != "" {
		t.Fatalf("unexpected wake error %q", status.WakeError)
	}
}
