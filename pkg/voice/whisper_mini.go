// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package voice

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"

	"github.com/mfahsold/fluxibri_core/pkg/workerutil"
)

// WhisperMiniConfig configures the whisper-mini transcriber.
type WhisperMiniConfig struct {
	BinPath   string
	ModelPath string
	Threads   int
	ExtraArgs []string
}

// WhisperMini invokes a whisper.cpp-compatible binary to obtain transcripts.
type WhisperMini struct {
	binPath   string
	binExec   string
	modelPath string
	modelName string
	threads   int
	extraArgs []string
}

var bufPool = sync.Pool{New: func() any { return new(bytes.Buffer) }}

// NewWhisperMini constructs a new WhisperMini transcriber.
func NewWhisperMini(cfg WhisperMiniConfig) (*WhisperMini, error) {
	if cfg.BinPath == "" {
		return nil, fmt.Errorf("voice: WHISPER_BIN not configured")
	}
	if cfg.ModelPath == "" {
		return nil, fmt.Errorf("voice: WHISPER_MODEL_PATH not configured")
	}
	resolvedBin, err := resolveExecutable(cfg.BinPath)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(cfg.ModelPath)
	if err != nil {
		return nil, fmt.Errorf("voice: model not reachable: %w", err)
	}
	if info.IsDir() {
		return nil, fmt.Errorf("voice: model path points to directory")
	}
	return &WhisperMini{
		binPath:   cfg.BinPath,
		binExec:   resolvedBin,
		modelPath: cfg.ModelPath,
		modelName: info.Name(),
		threads:   cfg.Threads,
		extraArgs: cfg.ExtraArgs,
	}, nil
}

// NewWhisperMiniFromEnv creates a WhisperMini using environment variables.
func NewWhisperMiniFromEnv() (*WhisperMini, error) {
	threads, explicit := workerutil.WorkerThreadCount("WHISPER_THREADS")
	if !explicit {
		if alt, altExplicit := workerutil.WorkerThreadCount("WORKER_THREADS"); altExplicit {
			threads = alt
		}
	}
	cfg := WhisperMiniConfig{
		BinPath:   os.Getenv("WHISPER_BIN"),
		ModelPath: os.Getenv("WHISPER_MODEL_PATH"),
		Threads:   threads,
	}
	if v := os.Getenv("WHISPER_ARGS"); v != "" {
		cfg.ExtraArgs = strings.Fields(v)
	}
	return NewWhisperMini(cfg)
}

// Transcribe executes the whisper binary and collects the transcript.
func (w *WhisperMini) Transcribe(ctx context.Context, req Request) (Result, error) {
	if req.AudioPath == "" {
		return Result{}, fmt.Errorf("voice: audio path missing")
	}
	args := []string{"--model", w.modelPath, "--output-format", "plain", "--print-progress", "false"}
	if req.Language != "" {
		args = append(args, "--language", req.Language)
	}
	if req.Prompt != "" {
		args = append(args, "--prompt", req.Prompt)
	}
	if w.threads > 0 {
		args = append(args, "--threads", strconv.Itoa(w.threads))
	}
	args = append(args, w.extraArgs...)
	args = append(args, req.AudioPath)

	cmd := exec.CommandContext(ctx, w.binExec, args...)
	if w.threads > 0 {
		thread := strconv.Itoa(w.threads)
		env := append(os.Environ(),
			"WHISPER_THREADS="+thread,
			"OMP_NUM_THREADS="+thread,
			"GGML_N_THREADS="+thread,
		)
		cmd.Env = env
	}
	// Reuse buffers to reduce allocations across repeated transcribes
	stdout := bufPool.Get().(*bytes.Buffer)
	stderr := bufPool.Get().(*bytes.Buffer)
	stdout.Reset()
	stderr.Reset()
	defer func() {
		stdout.Reset()
		stderr.Reset()
		bufPool.Put(stdout)
		bufPool.Put(stderr)
	}()
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return Result{}, fmt.Errorf("voice: whisper-mini: %s", msg)
	}
	text := strings.TrimSpace(stdout.String())
	if text == "" {
		return Result{}, fmt.Errorf("voice: whisper-mini returned empty transcript")
	}
	return Result{Transcript: text}, nil
}
