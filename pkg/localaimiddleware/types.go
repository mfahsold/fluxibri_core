// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package localaimiddleware

// OpenAI-compatible request/response types

// OpenAIChatCompletionRequest represents OpenAI's chat completions API format
type OpenAIChatCompletionRequest struct {
	Model       string          `json:"model"`
	Messages    []OpenAIMessage `json:"messages"`
	Temperature float32         `json:"temperature,omitempty"`
	TopP        float32         `json:"top_p,omitempty"`
	MaxTokens   int             `json:"max_tokens,omitempty"`
	Stream      bool            `json:"stream,omitempty"`
	Stop        []string        `json:"stop,omitempty"`
	User        string          `json:"user,omitempty"`
}

// OpenAIMessage represents a single message in the conversation
type OpenAIMessage struct {
	Role    string `json:"role"`    // "system", "user", "assistant"
	Content string `json:"content"` // Message text
}

// OpenAIChatCompletionResponse is the complete response from OpenAI API
type OpenAIChatCompletionResponse struct {
	ID      string              `json:"id"`
	Object  string              `json:"object"` // "chat.completion"
	Created int64               `json:"created"`
	Model   string              `json:"model"`
	Choices []OpenAIChatChoice  `json:"choices"`
	Usage   OpenAIUsage         `json:"usage"`
}

// OpenAIChatChoice represents one completion option
type OpenAIChatChoice struct {
	Index        int           `json:"index"`
	Message      OpenAIMessage `json:"message"`
	FinishReason string        `json:"finish_reason"` // "stop", "length", "function_call", "content_filter"
}

// OpenAIUsage tracks token consumption
type OpenAIUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

// Streaming types

// OpenAIChatCompletionStreamChunk is a single SSE chunk during streaming
type OpenAIChatCompletionStreamChunk struct {
	ID      string               `json:"id"`
	Object  string               `json:"object"` // "chat.completion.chunk"
	Created int64                `json:"created"`
	Model   string               `json:"model"`
	Choices []OpenAIStreamChoice `json:"choices"`
}

// OpenAIStreamChoice represents a streaming delta
type OpenAIStreamChoice struct {
	Index        int         `json:"index"`
	Delta        OpenAIDelta `json:"delta"`
	FinishReason *string     `json:"finish_reason"` // null during stream, set at end
}

// OpenAIDelta contains incremental content
type OpenAIDelta struct {
	Role    string `json:"role,omitempty"`    // Only in first chunk
	Content string `json:"content,omitempty"` // Token content
}
