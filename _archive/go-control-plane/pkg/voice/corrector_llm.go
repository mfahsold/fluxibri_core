// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package voice

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"

	"github.com/mfahsold/fluxibri_core/pkg/llm_service"
	"github.com/spf13/viper"
)

const (
	correctorModeEnv       = "VOICE_CORRECTOR"
	correctorModelPathEnv  = "VOICE_CORRECTOR_MODEL_PATH"
	correctorPromptEnv     = "VOICE_CORRECTOR_PROMPT"
	correctorMaxTokensEnv  = "VOICE_CORRECTOR_MAX_TOKENS"
	correctorNone          = "none"
	correctorLLM           = "llm"
	defaultCorrectorPrompt = "You are Fluxibri's transcript corrector. Clean up ASR output for short home automation commands. Return only the corrected command text. Keep numbers in digit form when appropriate. If the input cannot be recovered, reply with UNCERTAIN."
)

// newCorrectorFromEnv selects the transcript corrector based on environment variables.
func newCorrectorFromEnv() (Corrector, error) {
	mode := strings.ToLower(strings.TrimSpace(viper.GetString(correctorModeEnv)))
	if mode == "" {
		mode = correctorNone
	}
	switch mode {
	case correctorNone:
		return NoopCorrector{}, nil
	case correctorLLM:
		return newLLMCorrectorFromEnv()
	default:
		return nil, fmt.Errorf("voice: unsupported %s %q", correctorModeEnv, mode)
	}
}

type llmCorrector struct {
	svc       llm_service.Service
	prompt    string
	maxTokens int
	once      sync.Once
	closed    bool
}

var _ Corrector = (*llmCorrector)(nil)

func newLLMCorrectorFromEnv() (Corrector, error) {
	prompt := strings.TrimSpace(viper.GetString(correctorPromptEnv))
	if prompt == "" {
		prompt = defaultCorrectorPrompt
	}

	maxTokens := 64
	if v := strings.TrimSpace(viper.GetString(correctorMaxTokensEnv)); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			maxTokens = n
		} else {
			return nil, fmt.Errorf("voice: invalid %s %q", correctorMaxTokensEnv, v)
		}
	}

	modelPath := strings.TrimSpace(viper.GetString(correctorModelPathEnv))
	svc, err := llm_service.NewFromEnv(modelPath)
	if err != nil {
		return nil, fmt.Errorf("voice: init llm corrector: %w", err)
	}

	return &llmCorrector{svc: svc, prompt: prompt, maxTokens: maxTokens}, nil
}

// Close releases the underlying LLM resources. Currently invoked when the worker shuts down.
func (c *llmCorrector) Close() error {
	c.once.Do(func() {
		if c.svc != nil {
			_ = c.svc.Close()
			c.closed = true
		}
	})
	return nil
}

func (c *llmCorrector) Correct(ctx context.Context, job Job, result Result) (Result, error) {
	if c.closed {
		return result, fmt.Errorf("voice: llm corrector closed")
	}
	if strings.TrimSpace(result.Transcript) == "" {
		return result, nil
	}
	if ctx.Err() != nil {
		return result, ctx.Err()
	}

	var promptBuilder strings.Builder
	promptBuilder.WriteString(c.prompt)
	promptBuilder.WriteString("\n\n")
	if job.Language != "" {
		promptBuilder.WriteString("Language: ")
		promptBuilder.WriteString(job.Language)
		promptBuilder.WriteString("\n")
	}
	promptBuilder.WriteString("Original transcript:\n")
	promptBuilder.WriteString(result.Transcript)
	promptBuilder.WriteString("\n\nRespond with the corrected command only.")
	promptText := promptBuilder.String()

	var buf strings.Builder
	err := c.svc.Generate(ctx, promptText, llm_service.GenerateOptions{MaxTokens: c.maxTokens}, func(tok string) bool {
		if ctx.Err() != nil {
			return false
		}
		buf.WriteString(tok)
		return true
	})
	if err != nil {
		return result, err
	}
	if ctx.Err() != nil {
		return result, ctx.Err()
	}

	corrected := strings.TrimSpace(buf.String())
	if corrected == "" || strings.EqualFold(corrected, "uncertain") {
		return result, nil
	}
	result.Transcript = corrected
	return result, nil
}
