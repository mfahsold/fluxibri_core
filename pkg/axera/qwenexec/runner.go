// SPDX-FileCopyrightText: 2025 The Fluxibri Authorspackage qwenexec

//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package qwenexec provides a Go wrapper around Qwen AXERA binary executables.
// This is a pragmatic approach: instead of reimplementing all AXCL API calls,
// we wrap the proven working Qwen binaries as subprocesses.
package qwenexec

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/axera/tokenizer"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
)

// Runner wraps Qwen binary as subprocess for inference
type Runner struct {
	modelPath    string
	binaryPath   string
	tokenizerSvc *tokenizer.Service
	cmd          *exec.Cmd
	stdin        io.WriteCloser
	stdout       io.ReadCloser
	stderr       io.ReadCloser
	running      bool
	responseChan chan string
	errorChan    chan error
	mu           sync.Mutex
}

// NewRunner creates a new Qwen binary runner
func NewRunner(modelPath string) (*Runner, error) {
	// Resolve absolute path (follow symlinks)
	absModelPath, err := filepath.EvalSymlinks(modelPath)
	if err != nil {
		// Fallback to absolute path without symlink resolution
		var errAbs error
		absModelPath, errAbs = filepath.Abs(modelPath)
		if errAbs != nil {
			return nil, fmt.Errorf("qwenexec: invalid model path %s: %w", modelPath, errAbs)
		}
	}

	// Find the binary (main_axcl_aarch64, main_ax650, etc.)
	binaryPath := filepath.Join(absModelPath, "main_axcl_aarch64")
	if _, err := os.Stat(binaryPath); os.IsNotExist(err) {
		binaryPath = filepath.Join(absModelPath, "main_ax650")
		if _, err := os.Stat(binaryPath); os.IsNotExist(err) {
			return nil, fmt.Errorf("qwenexec: no Qwen binary found in %s", absModelPath)
		}
	}

	// Initialize tokenizer service
	tokSvc := tokenizer.NewService(absModelPath)

	return &Runner{
		modelPath:    absModelPath,
		binaryPath:   binaryPath,
		tokenizerSvc: tokSvc,
		responseChan: make(chan string, 10),
		errorChan:    make(chan error, 10),
	}, nil
}

// Start launches the Qwen binary and tokenizer service
func (r *Runner) Start(ctx context.Context) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.running {
		return nil
	}

	logger := logging.Logger.Sugar()

	// Start tokenizer first
	logger.Info("Starting tokenizer service...")
	if err := r.tokenizerSvc.Start(ctx); err != nil {
		return fmt.Errorf("qwenexec: tokenizer start failed: %w", err)
	}

	// Prepare Qwen binary command
	// Based on run_qwen3_0.6b_int8_ctx_axcl_aarch64.sh
	modelDir := filepath.Base(r.modelPath)
	var axmodelTemplate string
	var axmodelNum int

	// Detect model type
	if strings.Contains(modelDir, "0.6") {
		axmodelTemplate = "qwen3-0.6b-ax650/qwen3_p128_l%d_together.axmodel"
		axmodelNum = 28
	} else if strings.Contains(modelDir, "1.7") {
		axmodelTemplate = "qwen3-1.7b-ax650/qwen3_p128_l%d_together.axmodel"
		axmodelNum = 28
	} else {
		return fmt.Errorf("qwenexec: unknown model type in %s", modelDir)
	}

	args := []string{
		"--system_prompt", "You are Qwen, created by Alibaba Cloud. You are a helpful assistant.",
		"--template_filename_axmodel", axmodelTemplate,
		"--axmodel_num", fmt.Sprintf("%d", axmodelNum),
		"--url_tokenizer_model", "http://127.0.0.1:12345",
		"--filename_post_axmodel", strings.Replace(axmodelTemplate, "_p128_l%d_together.axmodel", "_post.axmodel", 1),
		"--filename_tokens_embed", strings.Replace(axmodelTemplate, "/qwen3_p128_l%d_together.axmodel", "/model.embed_tokens.weight.bfloat16.bin", 1),
		"--tokens_embed_num", "151936",
		"--tokens_embed_size", "1024",
		"--use_mmap_load_embed", "1",
		"--live_print", "1",
		"--devices", "0",
	}

	logger.Infow("Starting Qwen binary",
		"binary", r.binaryPath,
		"model", modelDir,
		"workdir", r.modelPath,
	)

	// CRITICAL: Use absolute path for binary to avoid "no such file or directory" errors
	absBinaryPath, err := filepath.Abs(r.binaryPath)
	if err != nil {
		return fmt.Errorf("qwenexec: failed to get absolute binary path: %w", err)
	}

	r.cmd = exec.CommandContext(ctx, absBinaryPath, args...)
	r.cmd.Dir = r.modelPath

	// Setup pipes
	stdin, err := r.cmd.StdinPipe()
	if err != nil {
		return fmt.Errorf("qwenexec: stdin pipe: %w", err)
	}
	r.stdin = stdin

	stdout, err := r.cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("qwenexec: stdout pipe: %w", err)
	}
	r.stdout = stdout

	stderr, err := r.cmd.StderrPipe()
	if err != nil {
		return fmt.Errorf("qwenexec: stderr pipe: %w", err)
	}
	r.stderr = stderr

	// Start process
	if err := r.cmd.Start(); err != nil {
		return fmt.Errorf("qwenexec: start failed: %w", err)
	}

	// Monitor stdout/stderr
	go r.monitorOutput()
	go r.monitorErrors()

	r.running = true
	logger.Info("Qwen binary started successfully")

	return nil
}

// monitorOutput reads stdout from Qwen binary
func (r *Runner) monitorOutput() {
	scanner := bufio.NewScanner(r.stdout)
	for scanner.Scan() {
		line := scanner.Text()
		r.responseChan <- line
	}
}

// monitorErrors reads stderr from Qwen binary
func (r *Runner) monitorErrors() {
	scanner := bufio.NewScanner(r.stderr)
	logger := logging.Logger.Sugar()
	for scanner.Scan() {
		line := scanner.Text()
		logger.Debugw("Qwen stderr", "line", line)
	}
}

// Generate performs inference with the Qwen model
func (r *Runner) Generate(ctx context.Context, prompt string) (string, error) {
	r.mu.Lock()
	if !r.running {
		r.mu.Unlock()
		return "", fmt.Errorf("qwenexec: runner not started")
	}
	r.mu.Unlock()

	// Send prompt to stdin
	if _, err := r.stdin.Write([]byte(prompt + "\n")); err != nil {
		return "", fmt.Errorf("qwenexec: write prompt failed: %w", err)
	}

	// Collect response (timeout after 30s)
	timeout := time.After(30 * time.Second)
	var response strings.Builder

	for {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-timeout:
			return "", fmt.Errorf("qwenexec: response timeout")
		case line := <-r.responseChan:
			// Qwen uses special tokens to mark end of generation
			if strings.Contains(line, "<|im_end|>") || strings.Contains(line, "<|endoftext|>") {
				return response.String(), nil
			}
			response.WriteString(line + "\n")
		case err := <-r.errorChan:
			return "", fmt.Errorf("qwenexec: %w", err)
		}
	}
}

// Stop terminates the Qwen binary and tokenizer
func (r *Runner) Stop() error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if !r.running {
		return nil
	}

	logger := logging.Logger.Sugar()
	logger.Info("Stopping Qwen binary...")

	// Stop tokenizer
	if err := r.tokenizerSvc.Stop(); err != nil {
		logger.Warnw("Tokenizer stop error", "error", err)
	}

	// Stop binary
	if r.cmd != nil && r.cmd.Process != nil {
		if err := r.cmd.Process.Signal(os.Interrupt); err != nil {
			r.cmd.Process.Kill()
		}
	}

	r.running = false
	return nil
}

// IsRunning returns whether the runner is active
func (r *Runner) IsRunning() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.running
}
