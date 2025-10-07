// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build bitnet

package llm_service

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"

	bnet "github.com/mfahsold/fluxibri_core/pkg/bitnet"
	"github.com/spf13/viper"
)

// bitnetService wraps either an underlying llama Service (CPU path) or an
// external BitNet CLI when BITNET_CLI is set. This keeps the CPU-first
// workflow usable while we wire a native bitnet.cpp binding.
type bitnetService struct {
	Service               // optional fallback (llama CPU)
	cli     string        // optional external CLI path
	ctx     *bnet.Context // native context when cli == ""
}

// NewBitNetService loads the CPU-friendly BitNet backend.
// Behaviour:
// - When BITNET_CLI is set: use external executable (streams stdout).
// - Otherwise: fallback to llama.cpp CPU path (already optimized for CPU).
// TODO: replace with native bitnet.cpp wrapper and proper model loader.
func NewBitNetService(path string) (Service, error) {
	cli := "bitnet-lut"
	if cli := viper.GetString("BITNET_CLI"); cli != "" {
		return &bitnetService{cli: cli}, nil
	}
	if path == "" {
		return nil, fmt.Errorf("model path not specified; set SMALL_MODEL_PATH")
	}
	// Try native bitnet first.
	if ctx, err := bnet.Init(path); err == nil {
		return &bitnetService{ctx: ctx}, nil
	}
	// Fallback to llama CPU if native init failed.
	s, err := NewLLama(path)
	if err != nil {
		return nil, err
	}
	return &bitnetService{Service: s}, nil
}

func (b *bitnetService) Generate(ctx context.Context, prompt string, opts GenerateOptions, cb func(string) bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if b.cli == "" {
		if b.ctx != nil {
			return b.ctx.Generate(prompt, func(tok string) bool {
				if ctx.Err() != nil {
					return false
				}
				return cb(tok)
			})
		}
		// delegate to fallback llama Service
		return b.Service.Generate(ctx, prompt, opts, cb)
	}
	// External CLI mode. Convention: bitnet-cli --prompt <text>
	// If the CLI expects stdin, set BITNET_STDIN=1 and we will write the prompt to stdin.
	stdinMode := strings.TrimSpace(viper.GetString("BITNET_STDIN")) == "1"
	var cmd *exec.Cmd
	if stdinMode {
		cmd = exec.CommandContext(ctx, b.cli)
	} else {
		cmd = exec.CommandContext(ctx, b.cli, "--prompt", prompt)
	}
	cmd.Env = os.Environ()
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	cmd.Stderr = os.Stderr
	var stdinW *os.File
	if stdinMode {
		stdin, err := cmd.StdinPipe()
		if err != nil {
			return err
		}
		stdinW = stdin.(*os.File)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	if stdinMode && stdinW != nil {
		if _, err := stdinW.WriteString(prompt); err != nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			return err
		}
		_ = stdinW.Close()
	}
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 0, 64*1024), 512*1024)
	for scanner.Scan() {
		if ctx.Err() != nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			return ctx.Err()
		}
		line := scanner.Text()
		if !cb(line + "\n") {
			break
		}
	}
	if err := scanner.Err(); err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return err
	}
	return cmd.Wait()
}

func (b *bitnetService) Embed(string) ([]float64, error) {
	if b.cli == "" && b.Service != nil {
		return b.Service.Embed("")
	}
	return nil, fmt.Errorf("bitnet: embedding not implemented")
}

func (b *bitnetService) Close() error {
	if b.model != nil {
		c.Bitnet_free_model(b.model)
	}
	return nil
}

// GetLastMetrics returns nil (BitNet backend doesn't provide token metrics)
func (b *bitnetService) GetLastMetrics() *TokenMetrics { return nil }
