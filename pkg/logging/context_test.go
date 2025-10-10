// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package logging

import (
	"context"
	"testing"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

func TestEnsureRequestIDPreservesExisting(t *testing.T) {
	ctx := context.Background()
	ctx = WithRequestIDValue(ctx, "req-existing")

	newCtx, id := EnsureRequestID(ctx)
	testutil.AssertEqual(t, "req-existing", id, "EnsureRequestID should preserve existing value")
	testutil.AssertEqual(t, "req-existing", RequestID(newCtx), "context should carry preserved ID")

	freshCtx, generatedID := EnsureRequestID(context.Background())
	testutil.AssertNotEqual(t, "", generatedID, "EnsureRequestID should create an ID when missing")
	testutil.AssertEqual(t, generatedID, RequestID(freshCtx), "generated ID should be stored in context")
}

func TestLoggerFromContextAddsCorrelation(t *testing.T) {
	core, logs := observer.New(zapcore.DebugLevel)
	original := Logger
	Logger = zap.New(core)
	t.Cleanup(func() { Logger = original })

	ctx := context.Background()
	ctx = WithRequestIDValue(ctx, "req-123")

	traceID, _ := trace.TraceIDFromHex("0123456789abcdef0123456789abcdef")
	spanID, _ := trace.SpanIDFromHex("0123456789abcdef")
	spanCtx := trace.NewSpanContext(trace.SpanContextConfig{
		TraceID:    traceID,
		SpanID:     spanID,
		TraceFlags: trace.FlagsSampled,
	})
	ctx = trace.ContextWithSpanContext(ctx, spanCtx)

	LoggerFromContext(ctx).Info("correlated log")

	entries := logs.All()
	testutil.AssertEqual(t, 1, len(entries), "one log entry should be recorded")

	enc := zapcore.NewMapObjectEncoder()
	for _, field := range entries[0].Context {
		field.AddTo(enc)
	}
	fields := enc.Fields

	testutil.AssertEqual(t, "req-123", fields["request_id"], "request id field present")
	testutil.AssertEqual(t, spanCtx.TraceID().String(), fields["trace_id"], "trace id field present")
	testutil.AssertEqual(t, spanCtx.SpanID().String(), fields["span_id"], "span id field present")
}
