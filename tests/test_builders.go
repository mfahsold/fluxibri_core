// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package tests

import (
	orchestratorpb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"
)

// QueryBuilder offers a fluent helper for constructing GenerateRequest payloads
// in tests without repeating literal strings everywhere.
type QueryBuilder struct {
	prompt string
	role   string
}

// NewQueryBuilder returns a builder with sensible defaults.
func NewQueryBuilder() *QueryBuilder {
	return &QueryBuilder{
		prompt: "Hello, world!",
		role:   "",
	}
}

// WithPrompt sets the request prompt.
func (qb *QueryBuilder) WithPrompt(prompt string) *QueryBuilder {
	qb.prompt = prompt
	return qb
}

// WithRole sets the optional request role.
func (qb *QueryBuilder) WithRole(role string) *QueryBuilder {
	qb.role = role
	return qb
}

// WithSimpleMath configures a low-complexity arithmetic prompt.
func (qb *QueryBuilder) WithSimpleMath() *QueryBuilder {
	return qb.WithPrompt("What is 2 + 2?")
}

// Build returns a GenerateRequest ready for use in orchestrator tests.
func (qb *QueryBuilder) Build() *orchestratorpb.GenerateRequest {
	return &orchestratorpb.GenerateRequest{
		Prompt: qb.prompt,
		Role:   qb.role,
	}
}
