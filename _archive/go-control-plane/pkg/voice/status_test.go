// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package voice

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

func TestStatusFromEnvMissing(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.SectionStart("Setup Missing Environment")
	t.Setenv("WHISPER_BIN", "")
	t.Setenv("WHISPER_MODEL_PATH", "")
	t.Setenv("FFMPEG_BIN", "")
	t.Setenv("VOICE_STT_BACKEND", "")
	t.Setenv("VOICE_CORRECTOR", "")
	logger.SectionEnd("Setup Missing Environment")

	logger.SectionStart("Get Status from Environment")
	status := StatusFromEnv()
	logger.SectionEnd("Get Status from Environment")

	logger.SectionStart("Validate Status Not Ready")
	testutil.AssertFalse(t, status.Ready, "status should not be ready")
	testutil.AssertNotEqual(t, "", status.BinaryError, "binary error should be present")
	testutil.AssertNotEqual(t, "", status.ModelError, "model error should be present")
	testutil.AssertEqual(t, backendWhisper, status.Backend, "backend")
	testutil.AssertEqual(t, correctorNone, status.Corrector, "corrector")
	testutil.AssertEqual(t, "", status.WakeSource, "wake source")
	testutil.AssertEqual(t, "", status.WakeError, "wake error")
	logger.Success("Status correctly reports missing dependencies")
	logger.SectionEnd("Validate Status Not Ready")
}

func TestStatusFromEnvReady(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.SectionStart("Setup Test Environment")
	bin := filepath.Join("scripts", "testbin", "whisper-dummy")
	if _, err := os.Stat(bin); err != nil {
		t.Skip("whisper dummy missing")
	}
	model, err := os.CreateTemp(t.TempDir(), "model-*.bin")
	testutil.AssertNoError(t, err, "create temp model")
	testutil.AssertNoError(t, model.Close(), "close model file")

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
	logger.SectionEnd("Setup Test Environment")

	logger.SectionStart("Get Status from Environment")
	status := StatusFromEnv()
	logger.SectionEnd("Get Status from Environment")

	logger.SectionStart("Validate Status Ready")
	testutil.AssertTrue(t, status.Ready, "status should be ready")
	testutil.AssertEqual(t, bin, status.BinaryExec, "binary exec")
	testutil.AssertNotEqual(t, "", status.ModelName, "model name")
	testutil.AssertEqual(t, 22050, status.SampleRate, "sample rate")
	testutil.AssertEqual(t, 2, status.Channels, "channels")
	testutil.AssertEqual(t, ffmpeg, status.FFmpegPath, "ffmpeg path")
	testutil.AssertEqual(t, backendWhisper, status.Backend, "backend")
	testutil.AssertEqual(t, correctorNone, status.Corrector, "corrector")
	testutil.AssertEqual(t, "", status.BackendError, "backend error")
	testutil.AssertEqual(t, "", status.CorrectorError, "corrector error")
	testutil.AssertEqual(t, "", status.WakeSource, "wake source")
	logger.Success("Voice system status correctly reports ready")
	logger.SectionEnd("Validate Status Ready")
}

func TestStatusFromEnvBackendGranite(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.SectionStart("Setup Granite Backend Environment")
	t.Setenv("VOICE_STT_BACKEND", "granite")
	t.Setenv("WHISPER_BIN", "")
	t.Setenv("WHISPER_MODEL_PATH", "")
	logger.SectionEnd("Setup Granite Backend Environment")

	logger.SectionStart("Get Status with Granite Backend")
	status := StatusFromEnv()
	logger.SectionEnd("Get Status with Granite Backend")

	logger.SectionStart("Validate Granite Backend Status")
	testutil.AssertEqual(t, backendGranite, status.Backend, "backend")
	testutil.AssertNotEqual(t, "", status.BackendError, "backend error should be present")
	logger.Success("Granite backend correctly reports error when not configured")
	logger.SectionEnd("Validate Granite Backend Status")
}

func TestStatusFromEnvCorrectorLLMNoModel(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.SectionStart("Setup LLM Corrector Environment")
	t.Setenv("VOICE_CORRECTOR", "llm")
	t.Setenv("VOICE_CORRECTOR_MODEL_PATH", "")
	t.Setenv("SMALL_MODEL_PATH", "")
	logger.SectionEnd("Setup LLM Corrector Environment")

	logger.SectionStart("Get Status with LLM Corrector")
	status := StatusFromEnv()
	logger.SectionEnd("Get Status with LLM Corrector")

	logger.SectionStart("Validate LLM Corrector Status")
	testutil.AssertEqual(t, correctorLLM, status.Corrector, "corrector")
	testutil.AssertNotEqual(t, "", status.CorrectorError, "corrector error should be present")
	logger.Success("LLM corrector correctly reports error when model missing")
	logger.SectionEnd("Validate LLM Corrector Status")
}

func TestStatusFromEnvWakeFile(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.SectionStart("Setup Wake File")
	dir := t.TempDir()
	path := filepath.Join(dir, "wake.flag")
	err := os.WriteFile(path, []byte{}, 0o644)
	testutil.AssertNoError(t, err, "write wake file")
	err = os.Chtimes(path, time.Unix(1234, 0), time.Unix(1234, 0))
	testutil.AssertNoError(t, err, "set file times")
	t.Setenv("VOICE_WAKE_FILE", path)
	logger.SectionEnd("Setup Wake File")

	logger.SectionStart("Get Status with Wake File")
	status := StatusFromEnv()
	logger.SectionEnd("Get Status with Wake File")

	logger.SectionStart("Validate Wake File Status")
	testutil.AssertEqual(t, path, status.WakeSource, "wake source")
	testutil.AssertEqual(t, "file", status.WakeKind, "wake kind")
	testutil.AssertEqual(t, int64(1234), status.WakeLastUnix, "wake last unix")
	testutil.AssertEqual(t, "", status.WakeError, "wake error")
	logger.Success("Wake file status correctly configured")
	logger.SectionEnd("Validate Wake File Status")
}
