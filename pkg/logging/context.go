// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package logging

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"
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

// WithRequestIDValue attaches the given request ID to the context when non-empty.
func WithRequestIDValue(ctx context.Context, id string) context.Context {
	id = strings.TrimSpace(id)
	if id == "" {
		return ctx
	}
	return context.WithValue(ctx, requestIDKey, id)
}

// EnsureRequestID returns a context carrying a request ID, preserving an
// existing ID when already present.
func EnsureRequestID(ctx context.Context) (context.Context, string) {
	if current := RequestID(ctx); current != "" {
		return ctx, current
	}
	return WithRequestID(ctx)
}

// RequestID extracts the request ID from the context.
func RequestID(ctx context.Context) string {
	if v, ok := ctx.Value(requestIDKey).(string); ok {
		return v
	}
	return ""
}

// LoggerFromContext returns the global logger enriched with request and trace identifiers.
func LoggerFromContext(ctx context.Context) *zap.Logger {
	fields := make([]zap.Field, 0, 3)
	if id := RequestID(ctx); id != "" {
		fields = append(fields, zap.String("request_id", id))
	}
	if span := trace.SpanContextFromContext(ctx); span.IsValid() {
		if tid := span.TraceID(); tid.IsValid() {
			fields = append(fields, zap.String("trace_id", tid.String()))
		}
		if sid := span.SpanID(); sid.IsValid() {
			fields = append(fields, zap.String("span_id", sid.String()))
		}
	}
	if len(fields) == 0 {
		return Logger
	}
	return Logger.With(fields...)
}
