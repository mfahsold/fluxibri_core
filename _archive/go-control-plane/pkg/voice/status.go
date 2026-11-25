// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package voice

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/workerutil"
	"github.com/spf13/viper"
)

// Status captures the readiness of the voice pipeline components.
type Status struct {
	Ready          bool     `json:"ready"`
	BinaryPath     string   `json:"binary_path"`
	BinaryExec     string   `json:"binary_exec"`
	BinaryError    string   `json:"binary_error,omitempty"`
	BinaryName     string   `json:"binary_name,omitempty"`
	BinaryVersion  string   `json:"binary_version,omitempty"`
	ModelPath      string   `json:"model_path"`
	ModelName      string   `json:"model_name,omitempty"`
	ModelSize      int64    `json:"model_size_bytes,omitempty"`
	ModelError     string   `json:"model_error,omitempty"`
	Threads        int      `json:"threads"`
	SampleRate     int      `json:"sample_rate"`
	Channels       int      `json:"channels"`
	FFmpegPath     string   `json:"ffmpeg_path"`
	FFmpegError    string   `json:"ffmpeg_error,omitempty"`
	ExtraArgs      []string `json:"extra_args,omitempty"`
	TempDir        string   `json:"temp_dir,omitempty"`
	Backend        string   `json:"backend"`
	BackendError   string   `json:"backend_error,omitempty"`
	Corrector      string   `json:"corrector"`
	CorrectorError string   `json:"corrector_error,omitempty"`
	WakeKind       string   `json:"wake_kind,omitempty"`
	WakeSource     string   `json:"wake_source,omitempty"`
	WakeLastUnix   int64    `json:"wake_last_unix,omitempty"`
	WakeError      string   `json:"wake_error,omitempty"`
}

// Issues returns a slice with any blocking problems discovered while building the status.
func (s Status) Issues() []string {
	var issues []string
	if s.BinaryError != "" {
		issues = append(issues, s.BinaryError)
	}
	if s.ModelError != "" {
		issues = append(issues, s.ModelError)
	}
	if s.FFmpegError != "" {
		issues = append(issues, s.FFmpegError)
	}
	if s.BackendError != "" {
		issues = append(issues, s.BackendError)
	}
	if s.CorrectorError != "" {
		issues = append(issues, s.CorrectorError)
	}
	if s.WakeSource != "" && s.WakeError != "" {
		issues = append(issues, s.WakeError)
	}
	return issues
}

func (s *Status) markReady() {
	issues := s.Issues()
	s.Ready = len(issues) == 0
}

// StatusFromEnv inspects the current environment and reports the voice pipeline readiness.
func StatusFromEnv() Status {
	viper.AutomaticEnv()
	threads, explicit := workerutil.WorkerThreadCount("WHISPER_THREADS")
	if !explicit {
		if alt, altExplicit := workerutil.WorkerThreadCount("WORKER_THREADS"); altExplicit {
			threads = alt
		}
	}
	status := Status{
		Threads:    threads,
		SampleRate: parsePositive(viper.GetString("VOICE_SAMPLE_RATE")),
		Channels:   parsePositive(viper.GetString("VOICE_CHANNELS")),
		ExtraArgs:  fields(viper.GetString("WHISPER_ARGS")),
		TempDir:    viper.GetString("FLUXIBRI_TMP"),
	}
	if status.SampleRate == 0 {
		status.SampleRate = 16000
	}
	if status.Channels == 0 {
		status.Channels = 1
	}

	status.BinaryPath = viper.GetString("WHISPER_BIN")
	status.ModelPath = viper.GetString("WHISPER_MODEL_PATH")
	status.Backend = strings.ToLower(strings.TrimSpace(viper.GetString(transcriberBackendEnv)))
	if status.Backend == "" {
		status.Backend = backendWhisper
	}
	switch status.Backend {
	case backendWhisper:
	case backendGranite:
		status.BackendError = "voice: granite speech backend not yet implemented"
	default:
		status.BackendError = fmt.Sprintf("voice: unsupported %s %q", transcriberBackendEnv, status.Backend)
	}

	status.Corrector = strings.ToLower(strings.TrimSpace(viper.GetString(correctorModeEnv)))
	if status.Corrector == "" {
		status.Corrector = correctorNone
	}
	switch status.Corrector {
	case correctorNone:
	case correctorLLM:
		modelPath := strings.TrimSpace(viper.GetString(correctorModelPathEnv))
		if modelPath == "" {
			modelPath = strings.TrimSpace(viper.GetString("SMALL_MODEL_PATH"))
		}
		if modelPath == "" {
			status.CorrectorError = "voice: llm corrector requires SMALL_MODEL_PATH or VOICE_CORRECTOR_MODEL_PATH"
		}
	default:
		status.CorrectorError = fmt.Sprintf("voice: unsupported %s %q", correctorModeEnv, status.Corrector)
	}

	wakeFile := strings.TrimSpace(viper.GetString(wakeFileEnv))
	if wakeFile != "" {
		status.WakeKind = "file"
		status.WakeSource = wakeFile
		if info, err := os.Stat(wakeFile); err == nil {
			status.WakeLastUnix = info.ModTime().Unix()
		} else if errors.Is(err, os.ErrNotExist) {
			status.WakeError = fmt.Sprintf("voice: wake file %s missing", wakeFile)
		} else if err != nil {
			status.WakeError = fmt.Sprintf("voice: wake file %s: %v", wakeFile, err)
		}
	}

	binPath, binErr := resolveExecutable(status.BinaryPath)
	if binErr != nil {
		status.BinaryError = binErr.Error()
	} else {
		status.BinaryExec = binPath
		status.BinaryName = filepath.Base(binPath)
		status.BinaryVersion = detectBinaryVersion(binPath)
	}

	if status.ModelPath == "" {
		status.ModelError = "voice: WHISPER_MODEL_PATH not configured"
	} else {
		if info, err := os.Stat(status.ModelPath); err != nil {
			status.ModelError = fmt.Sprintf("voice: model not reachable: %v", err)
		} else if info.IsDir() {
			status.ModelError = "voice: model path points to directory"
		} else {
			status.ModelName = filepath.Base(status.ModelPath)
			status.ModelSize = info.Size()
		}
	}

	ffmpegPath := viper.GetString("FFMPEG_BIN")
	if ffmpegPath == "" {
		if resolved, err := exec.LookPath("ffmpeg"); err == nil {
			ffmpegPath = resolved
		} else {
			status.FFmpegError = "voice: ffmpeg not found in PATH"
		}
	}
	if ffmpegPath != "" {
		if resolved, err := resolveExecutable(ffmpegPath); err != nil {
			status.FFmpegError = err.Error()
		} else {
			status.FFmpegPath = resolved
		}
	}

	status.markReady()
	return status
}

func parsePositive(v string) int {
	if v == "" {
		return 0
	}
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil || n <= 0 {
		return 0
	}
	return n
}

func fields(v string) []string {
	v = strings.TrimSpace(v)
	if v == "" {
		return nil
	}
	return strings.Fields(v)
}

func resolveExecutable(bin string) (string, error) {
	if bin == "" {
		return "", errors.New("voice: WHISPER_BIN not configured")
	}
	if filepath.Base(bin) == bin {
		if resolved, err := exec.LookPath(bin); err == nil {
			bin = resolved
		}
	}
	info, err := os.Stat(bin)
	if err != nil {
		return "", fmt.Errorf("voice: binary %q not reachable: %w", bin, err)
	}
	if info.IsDir() {
		return "", fmt.Errorf("voice: binary %q is a directory", bin)
	}
	if runtime.GOOS != "windows" {
		if info.Mode()&0o111 == 0 {
			return "", fmt.Errorf("voice: binary %q not executable", bin)
		}
	}
	return bin, nil
}

func detectBinaryVersion(bin string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "--version")
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	version := strings.TrimSpace(string(out))
	// Some binaries print multi-line system info; keep first line concise
	if idx := strings.IndexByte(version, '\n'); idx != -1 {
		version = strings.TrimSpace(version[:idx])
	}
	return version
}
