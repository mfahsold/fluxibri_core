// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package orchestrator

import (
	"context"
	"fmt"
	"os"

	"github.com/sashabaranov/go-openai"
	"github.com/spf13/viper"
)

// LiteLLMClient provides a CLEAN implementation of the OSS-centric inference gateway.
type LiteLLMClient struct {
	client *openai.Client
}

// NewLiteLLMClient initializes the OpenAI-compatible client for LiteLLM.
func NewLiteLLMClient() *LiteLLMClient {
	// LiteLLM address from k8s service
	endpoint := viper.GetString("orchestrator.litellm.endpoint")
	if endpoint == "" {
		endpoint = "http://litellm.llama-box-system.svc.cluster.local:4000/v1"
	}
	key := viper.GetString("orchestrator.litellm.key")
	if key == "" {
		key = os.Getenv("LITELLM_API_KEY")
	}

	config := openai.DefaultConfig(key)
	config.BaseURL = endpoint

	return &LiteLLMClient{
		client: openai.NewClientWithConfig(config),
	}
}

// GenerateAnswer calls LiteLLM and returns the response.
func (c *LiteLLMClient) GenerateAnswer(ctx context.Context, model, prompt string, maxTokens int, temperature float32) (string, int, error) {
	resp, err := c.client.CreateChatCompletion(
		ctx,
		openai.ChatCompletionRequest{
			Model: model,
			Messages: []openai.ChatCompletionMessage{
				{
					Role:    openai.ChatMessageRoleUser,
					Content: prompt,
				},
			},
			MaxTokens:   maxTokens,
			Temperature: temperature,
		},
	)

	if err != nil {
		return "", 0, fmt.Errorf("litellm request failed: %w", err)
	}

	if len(resp.Choices) == 0 {
		return "", 0, fmt.Errorf("litellm returned empty choices")
	}

	return resp.Choices[0].Message.Content, resp.Usage.TotalTokens, nil
}
