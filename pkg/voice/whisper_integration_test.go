// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package voice

import (
	"context"
	"os"
	"testing"
	"time"
)

func TestWhisperMiniIntegration(t *testing.T) {
	bin := os.Getenv("WHISPER_INTEGRATION_BIN")
	model := os.Getenv("WHISPER_INTEGRATION_MODEL")
	audio := os.Getenv("WHISPER_INTEGRATION_AUDIO")
	if bin == "" || model == "" || audio == "" {
		t.Skip("set WHISPER_INTEGRATION_BIN, WHISPER_INTEGRATION_MODEL, and WHISPER_INTEGRATION_AUDIO to run")
	}
	cfg := WhisperMiniConfig{BinPath: bin, ModelPath: model}
	w, err := NewWhisperMini(cfg)
	if err != nil {
		t.Fatalf("NewWhisperMini: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	res, err := w.Transcribe(ctx, Request{AudioPath: audio})
	if err != nil {
		t.Fatalf("Transcribe: %v", err)
	}
	if res.Transcript == "" {
		t.Fatal("expected transcript text")
	}
}

func TestWhisperMiniIntegrationWithPrompt(t *testing.T) {
	bin := os.Getenv("WHISPER_INTEGRATION_BIN")
	model := os.Getenv("WHISPER_INTEGRATION_MODEL")
	audio := os.Getenv("WHISPER_INTEGRATION_AUDIO")
	prompt := os.Getenv("WHISPER_INTEGRATION_PROMPT")
	if bin == "" || model == "" || audio == "" || prompt == "" {
		t.Skip("set WHISPER_INTEGRATION_* env variables to run prompt test")
	}
	cfg := WhisperMiniConfig{BinPath: bin, ModelPath: model}
	w, err := NewWhisperMini(cfg)
	if err != nil {
		t.Fatalf("NewWhisperMini: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	res, err := w.Transcribe(ctx, Request{AudioPath: audio, Prompt: prompt})
	if err != nil {
		t.Fatalf("Transcribe with prompt: %v", err)
	}
	if res.Transcript == "" {
		t.Fatal("expected transcript text with prompt applied")
	}
}
