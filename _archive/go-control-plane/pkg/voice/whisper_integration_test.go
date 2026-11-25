// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package voice

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

func TestWhisperMiniIntegration(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.SectionStart("Check Environment Variables")
	bin := os.Getenv("WHISPER_INTEGRATION_BIN")
	model := os.Getenv("WHISPER_INTEGRATION_MODEL")
	audio := os.Getenv("WHISPER_INTEGRATION_AUDIO")

	if bin == "" || model == "" || audio == "" {
		logger.SectionStart("Environment Check")
		logger.Success("Skipping test: WHISPER_INTEGRATION_BIN, WHISPER_INTEGRATION_MODEL, and WHISPER_INTEGRATION_AUDIO must be set")
		logger.SectionEnd("Environment Check")
		t.Skip("set WHISPER_INTEGRATION_BIN, WHISPER_INTEGRATION_MODEL, and WHISPER_INTEGRATION_AUDIO to run")
	}
	logger.Metric("whisper_bin", bin, "path")
	logger.Metric("whisper_model", model, "path")
	logger.Metric("audio_file", audio, "path")
	logger.SectionEnd("Check Environment Variables")

	logger.SectionStart("Initialize Whisper Mini")
	cfg := WhisperMiniConfig{BinPath: bin, ModelPath: model}
	w, err := NewWhisperMini(cfg)
	testutil.AssertNoError(t, err, "create WhisperMini instance")
	logger.Success("WhisperMini initialized successfully")
	logger.SectionEnd("Initialize Whisper Mini")

	logger.SectionStart("Transcribe Audio")
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	res, err := w.Transcribe(ctx, Request{AudioPath: audio})
	testutil.AssertNoError(t, err, "transcribe audio")
	testutil.AssertNotEqual(t, "", res.Transcript, "transcript should not be empty")
	logger.Metric("transcript_length", len(res.Transcript), "characters")
	logger.Success("Audio transcription completed successfully")
	logger.SectionEnd("Transcribe Audio")
}

func TestWhisperMiniIntegrationWithPrompt(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.SectionStart("Check Environment Variables")
	bin := os.Getenv("WHISPER_INTEGRATION_BIN")
	model := os.Getenv("WHISPER_INTEGRATION_MODEL")
	audio := os.Getenv("WHISPER_INTEGRATION_AUDIO")
	prompt := os.Getenv("WHISPER_INTEGRATION_PROMPT")

	if bin == "" || model == "" || audio == "" || prompt == "" {
		logger.SectionStart("Environment Check")
		logger.Success("Skipping test: all WHISPER_INTEGRATION_* env variables must be set")
		logger.SectionEnd("Environment Check")
		t.Skip("set WHISPER_INTEGRATION_* env variables to run prompt test")
	}
	logger.Metric("whisper_bin", bin, "path")
	logger.Metric("whisper_model", model, "path")
	logger.Metric("audio_file", audio, "path")
	logger.Metric("prompt_provided", true, "bool")
	logger.SectionEnd("Check Environment Variables")

	logger.SectionStart("Initialize Whisper Mini")
	cfg := WhisperMiniConfig{BinPath: bin, ModelPath: model}
	w, err := NewWhisperMini(cfg)
	testutil.AssertNoError(t, err, "create WhisperMini instance with prompt")
	logger.Success("WhisperMini initialized successfully")
	logger.SectionEnd("Initialize Whisper Mini")

	logger.SectionStart("Transcribe Audio with Prompt")
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	res, err := w.Transcribe(ctx, Request{AudioPath: audio, Prompt: prompt})
	testutil.AssertNoError(t, err, "transcribe audio with prompt")
	testutil.AssertNotEqual(t, "", res.Transcript, "transcript with prompt should not be empty")
	logger.Metric("transcript_length", len(res.Transcript), "characters")
	logger.Success("Audio transcription with prompt completed successfully")
	logger.SectionEnd("Transcribe Audio with Prompt")
}
