// SPDX-FileCopyrightText: 2025 The Fluxibri Authorspackage job

//
// SPDX-License-Identifier: AGPL-3.0-or-later

package job

import "github.com/mfahsold/fluxibri_core/pkg/workerutil"

// Job represents a generation task to be processed by a worker.
type Job struct {
	JobID              string                   `json:"job_id"`
	Prompt             string                   `json:"prompt"`
	Timeout            int                      `json:"timeout"`
	PreferBackend      string                   `json:"prefer_backend,omitempty"`
	Role               string                   `json:"role,omitempty"`
	Attempts           int                      `json:"attempts,omitempty"`
	Temperature        float32                  `json:"temperature,omitempty"`
	Adapters           []string                 `json:"adapters,omitempty"`
	Queue              string                   `json:"queue,omitempty"`
	ClientID           string                   `json:"client_id,omitempty"`
	MaxTokens          int                      `json:"max_tokens,omitempty"`
	LatentAdvice       *workerutil.LatentAdvice `json:"latent_advice,omitempty"`
	QueryType          string                   `json:"query_type,omitempty"`
	SystemPromptSuffix string                   `json:"system_prompt_suffix,omitempty"`
	MinP               float32                  `json:"min_p,omitempty"`
	FrequencyPenalty   float32                  `json:"frequency_penalty,omitempty"`
	PresencePenalty    float32                  `json:"presence_penalty,omitempty"`
	RepeatPenalty      float32                  `json:"repeat_penalty,omitempty"`
	TopK               int                      `json:"top_k,omitempty"`
	TopP               float32                  `json:"top_p,omitempty"`
	GrammarRules       string                   `json:"grammar_rules,omitempty"` // GBNF grammar for constrained decoding
	Model              string                   `json:"model,omitempty"`         // Explicit model override
}

// Result is the payload returned by a worker.
type Result struct {
	Output           string      `json:"output"`
	PromptTokens     int         `json:"prompt_tokens"`
	CompletionTokens int         `json:"completion_tokens"`
	TotalTokens      int         `json:"total_tokens"`
	TokensPerSecond  float64     `json:"tokens_per_second"`
	GenerationMS     float64     `json:"generation_ms"`
	SourceDocuments  []SourceDoc `json:"source_documents,omitempty"`
}

// SourceDoc captures citation metadata for a single source document
type SourceDoc struct {
	DocID    string  `json:"doc_id"`
	Title    string  `json:"title,omitempty"`
	URL      string  `json:"url,omitempty"`
	Provider string  `json:"provider,omitempty"`
	Score    float32 `json:"score,omitempty"`
	Type     string  `json:"type"`
}
