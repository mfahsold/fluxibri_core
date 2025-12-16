// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package preprocess

// PromptPreprocessor is a stub for preprocessing prompts.
type PromptPreprocessor struct{}

// Process is a stub method that returns the query as is.
func (p *PromptPreprocessor) Process(query string) (string, error) {
	return query, nil
}

// NewPromptPreprocessorFromEnv creates a new PromptPreprocessor.
func NewPromptPreprocessorFromEnv() *PromptPreprocessor {
	return &PromptPreprocessor{}
}
