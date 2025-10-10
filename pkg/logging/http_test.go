// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package logging

import (
	"net"
	"testing"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
	"github.com/valyala/fasthttp"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

func TestFasthttpLoggingMiddlewareGeneratesRequestID(t *testing.T) {
	core, logs := observer.New(zapcore.InfoLevel)
	original := Logger
	Logger = zap.New(core)
	t.Cleanup(func() { Logger = original })

	middleware := FasthttpLoggingMiddleware(func(ctx *fasthttp.RequestCtx) {
		reqCtx := HTTPContext(ctx)
		id := RequestID(reqCtx)
		testutil.AssertNotEqual(t, "", id, "generated request id should not be empty")
		ctx.Response.SetStatusCode(fasthttp.StatusAccepted)
	})

	ctx, cleanup := newTestRequestCtx("GET", "/api/test")
	defer cleanup()

	middleware(ctx)

	respID := string(ctx.Response.Header.Peek(requestIDHeader))
	testutil.AssertNotEqual(t, "", respID, "response must include request id header")

	entries := logs.All()
	testutil.AssertEqual(t, 1, len(entries), "expected a single log entry")

	enc := zapcore.NewMapObjectEncoder()
	for _, field := range entries[0].Context {
		field.AddTo(enc)
	}
	fields := enc.Fields

	testutil.AssertEqual(t, respID, fields["request_id"], "log entry should contain request id")
	testutil.AssertEqual(t, "GET", fields["method"], "method logged")
	testutil.AssertEqual(t, "/api/test", fields["path"], "path logged")
	testutil.AssertEqual(t, int64(fasthttp.StatusAccepted), fields["status"], "status logged")
}

func TestFasthttpLoggingMiddlewareHonorsExistingRequestID(t *testing.T) {
	core, logs := observer.New(zapcore.InfoLevel)
	original := Logger
	Logger = zap.New(core)
	t.Cleanup(func() { Logger = original })

	middleware := FasthttpLoggingMiddleware(func(ctx *fasthttp.RequestCtx) {
		reqCtx := HTTPContext(ctx)
		testutil.AssertEqual(t, "incoming-id", RequestID(reqCtx), "existing request id should propagate")
		ctx.Response.SetStatusCode(fasthttp.StatusOK)
	})

	ctx, cleanup := newTestRequestCtx("POST", "/submit")
	defer cleanup()
	ctx.Request.Header.Set(requestIDHeader, "incoming-id")

	middleware(ctx)

	testutil.AssertEqual(t, "incoming-id", string(ctx.Response.Header.Peek(requestIDHeader)), "response should echo request id")

	entries := logs.All()
	testutil.AssertEqual(t, 1, len(entries), "expected a single log entry")

	enc := zapcore.NewMapObjectEncoder()
	for _, field := range entries[0].Context {
		field.AddTo(enc)
	}
	fields := enc.Fields

	testutil.AssertEqual(t, "incoming-id", fields["request_id"], "log entry should keep provided request id")
	testutil.AssertEqual(t, "POST", fields["method"], "method logged")
}

func newTestRequestCtx(method, path string) (*fasthttp.RequestCtx, func()) {
	req := fasthttp.AcquireRequest()
	req.Header.SetMethod(method)
	req.SetRequestURI("http://localhost" + path)
	var ctx fasthttp.RequestCtx
	ctx.Init(req, &net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: 9000}, nil)
	cleanup := func() {
		fasthttp.ReleaseRequest(req)
	}
	return &ctx, cleanup
}
