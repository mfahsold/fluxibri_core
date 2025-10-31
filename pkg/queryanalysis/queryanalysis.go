// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package queryanalysis

import (
	"context"
	"strings"
)

// Type represents the category of a query.
type Type int

const (
	// TypeGeneral is for general questions.
	TypeGeneral Type = iota
	// TypeFactual is for questions seeking factual answers.
	TypeFactual
)

// String returns the string representation of a query type.
func (t Type) String() string {
	return [...]string{"general", "factual"}[t]
}

// Result holds the analysis of a query.
type Result struct {
	IsComplex bool
	Type      Type
	Language  string
}

// Analyze performs a basic analysis of the query.
// This is a stub implementation.
func Analyze(ctx context.Context, query string) (*Result, error) {
	return &Result{
		IsComplex: IsComplex(query),
		Type:      TypeGeneral,
		Language:  "en",
	}, nil
}

// IsComplex is a stub function to determine if a query is complex.
func IsComplex(query string) bool {
	return len(strings.Fields(query)) > 10
}
