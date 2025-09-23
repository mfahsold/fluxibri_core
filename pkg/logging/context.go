// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package logging

import (
	"context"
	"github.com/google/uuid"
)

// contextKey is an unexported type for keys defined in this package.
// This prevents collisions with context keys defined in other packages.
type contextKey string

const requestIDKey contextKey = "reqID"

// WithRequestID returns a new context carrying a fresh request ID.
// The generated ID is also returned for convenience.
func WithRequestID(ctx context.Context) (context.Context, string) {
	id := uuid.NewString()
	return context.WithValue(ctx, requestIDKey, id), id
}

// RequestID extracts the request ID from the context.
func RequestID(ctx context.Context) string {
	if v, ok := ctx.Value(requestIDKey).(string); ok {
		return v
	}
	return ""
}
