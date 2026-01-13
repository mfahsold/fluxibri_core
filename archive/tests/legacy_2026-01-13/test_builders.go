// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package tests

import (
	orchestratorpb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"
)

// QueryBuilder offers a fluent helper for constructing QueryRequest payloads
// in tests without repeating literal strings everywhere.
type QueryBuilder struct {
	queryText string
	sessionID string
}

// NewQueryBuilder returns a builder with sensible defaults.
func NewQueryBuilder() *QueryBuilder {
	return &QueryBuilder{
		queryText: "Hello, world!",
		sessionID: "",
	}
}

// WithPrompt sets the request query text.
func (qb *QueryBuilder) WithPrompt(prompt string) *QueryBuilder {
	qb.queryText = prompt
	return qb
}

// WithSessionID sets the optional session ID.
func (qb *QueryBuilder) WithSessionID(sessionID string) *QueryBuilder {
	qb.sessionID = sessionID
	return qb
}

// WithSimpleMath configures a low-complexity arithmetic prompt.
func (qb *QueryBuilder) WithSimpleMath() *QueryBuilder {
	return qb.WithPrompt("What is 2 + 2?")
}

// Build returns a QueryRequest ready for use in orchestrator tests.
func (qb *QueryBuilder) Build() *orchestratorpb.QueryRequest {
	return &orchestratorpb.QueryRequest{
		QueryText: qb.queryText,
		SessionId: qb.sessionID,
	}
}
