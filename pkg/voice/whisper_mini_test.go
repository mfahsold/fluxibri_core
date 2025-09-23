// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package voice

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestWhisperMiniTranscribe(t *testing.T) {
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
	cfg := WhisperMiniConfig{
		BinPath:   bin,
		ModelPath: model.Name(),
	}
	w, err := NewWhisperMini(cfg)
	if err != nil {
		t.Fatalf("NewWhisperMini: %v", err)
	}
	ctx := context.Background()
	res, err := w.Transcribe(ctx, Request{AudioPath: "fake.wav", Language: "en"})
	if err != nil {
		t.Fatalf("Transcribe: %v", err)
	}
	if res.Transcript != "hello from whisper" {
		t.Fatalf("unexpected transcript %q", res.Transcript)
	}
}

func TestPipelineProcess(t *testing.T) {
	called := false
	stub := TranscriberFunc(func(ctx context.Context, req Request) (Result, error) {
		called = true
		if req.AudioPath != "file.wav" {
			t.Fatalf("unexpected audio path %s", req.AudioPath)
		}
		return Result{Transcript: "ok"}, nil
	})
	p, err := NewPipeline(PipelineConfig{Transcriber: stub})
	if err != nil {
		t.Fatalf("NewPipeline: %v", err)
	}
	res, err := p.Process(context.Background(), Job{JobID: "1", AudioPath: "file.wav"})
	if err != nil {
		t.Fatalf("Process: %v", err)
	}
	if !called {
		t.Fatalf("transcriber not called")
	}
	if res.Transcript != "ok" {
		t.Fatalf("unexpected transcript %q", res.Transcript)
	}
}

// TranscriberFunc helps mock the Transcriber in tests.
type TranscriberFunc func(context.Context, Request) (Result, error)

func (f TranscriberFunc) Transcribe(ctx context.Context, req Request) (Result, error) {
	return f(ctx, req)
}
