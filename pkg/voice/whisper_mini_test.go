// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package voice

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

func TestWhisperMiniTranscribe(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Check Prerequisites")
	bin := filepath.Join("scripts", "testbin", "whisper-dummy")
	if _, err := os.Stat(bin); err != nil {
		logger.SectionStart("Skip Test")
		t.Skip("whisper dummy missing")
		logger.SectionEnd("Skip Test")
		return
	}
	logger.SectionEnd("Check Prerequisites")

	logger.SectionStart("Create Temp Model")
	model, err := os.CreateTemp(t.TempDir(), "model-*.bin")
	testutil.AssertNoError(t, err, "temp model creation")
	testutil.AssertNoError(t, model.Close(), "close model file")
	logger.SectionEnd("Create Temp Model")

	logger.SectionStart("Setup WhisperMini")
	cfg := WhisperMiniConfig{
		BinPath:   bin,
		ModelPath: model.Name(),
	}
	w, err := NewWhisperMini(cfg)
	testutil.AssertNoError(t, err, "NewWhisperMini creation")
	logger.SectionEnd("Setup WhisperMini")

	logger.SectionStart("Transcribe Audio")
	ctx := context.Background()
	res, err := w.Transcribe(ctx, Request{AudioPath: "fake.wav", Language: "en"})
	testutil.AssertNoError(t, err, "transcription")
	testutil.AssertEqual(t, "hello from whisper", res.Transcript, "transcript content")
	logger.Success("WhisperMini transcription completed successfully")
	logger.SectionEnd("Transcribe Audio")
}

func TestPipelineProcess(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Stub Transcriber")
	called := false
	stub := TranscriberFunc(func(ctx context.Context, req Request) (Result, error) {
		called = true
		testutil.AssertEqual(t, "file.wav", req.AudioPath, "audio path")
		return Result{Transcript: "ok"}, nil
	})
	logger.SectionEnd("Setup Stub Transcriber")

	logger.SectionStart("Create Pipeline")
	p, err := NewPipeline(PipelineConfig{Transcriber: stub})
	testutil.AssertNoError(t, err, "NewPipeline creation")
	logger.SectionEnd("Create Pipeline")

	logger.SectionStart("Process Job")
	res, err := p.Process(context.Background(), Job{JobID: "1", AudioPath: "file.wav"})
	testutil.AssertNoError(t, err, "pipeline processing")
	testutil.AssertTrue(t, called, "transcriber was called")
	testutil.AssertEqual(t, "ok", res.Transcript, "transcript content")
	logger.Success("Pipeline processing completed successfully")
	logger.SectionEnd("Process Job")
}

// TranscriberFunc helps mock the Transcriber in tests.
type TranscriberFunc func(context.Context, Request) (Result, error)

func (f TranscriberFunc) Transcribe(ctx context.Context, req Request) (Result, error) {
	return f(ctx, req)
}
