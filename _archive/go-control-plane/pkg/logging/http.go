// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package logging

import (
	"context"
	"net"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/valyala/fasthttp"
	"go.uber.org/zap"
)

type httpCtxKey string

const (
	httpContextKey  httpCtxKey = "fluxibri-logging-http-context"
	requestIDHeader            = "X-Request-ID"
)

// FasthttpLoggingMiddleware wraps a fasthttp handler with structured request logging.
// It ensures every request receives a request ID, propagates that ID via the
// logging context, and emits a structured log entry once the handler completes.
func FasthttpLoggingMiddleware(next fasthttp.RequestHandler) fasthttp.RequestHandler {
	return func(ctx *fasthttp.RequestCtx) {
		start := time.Now()
		requestID := strings.TrimSpace(string(ctx.Request.Header.Peek(requestIDHeader)))
		base := context.Background()
		if requestID != "" {
			base = WithRequestIDValue(base, requestID)
		} else {
			base, requestID = EnsureRequestID(base)
			ctx.Request.Header.Set(requestIDHeader, requestID)
		}
		ctx.Response.Header.Set(requestIDHeader, requestID)
		ctx.SetUserValue(string(httpContextKey), base)

		logger := LoggerFromContext(base)

		// Recover from panics to log them and rethrow so upstream handlers can deal with them.
		defer func() {
			if r := recover(); r != nil {
				logger.With(zap.Any("panic", r)).Error("http request panic")
				panic(r)
			}
		}()

		next(ctx)

		duration := time.Since(start)
		fields := []zap.Field{
			zap.String("request_id", requestID),
			zap.String("method", string(ctx.Method())),
			zap.String("path", string(ctx.Path())),
			zap.Int("status", ctx.Response.StatusCode()),
			zap.Duration("duration", duration),
			zap.Int("bytes_in", len(ctx.PostBody())),
			zap.Int("bytes_out", len(ctx.Response.Body())),
		}
		if remote := ctx.RemoteAddr(); remote != nil {
			fields = append(fields, zap.String("remote_ip", remoteAddrString(remote)))
		}
		logger.With(fields...).Info("http request completed")
	}
}

// HTTPContext extracts the logging-aware context for the current fasthttp request.
// When the middleware has not been applied it returns a new context with a request ID.
func HTTPContext(ctx *fasthttp.RequestCtx) context.Context {
	if ctx == nil {
		base, _ := EnsureRequestID(context.Background())
		return base
	}
	if v := ctx.UserValue(string(httpContextKey)); v != nil {
		if c, ok := v.(context.Context); ok {
			return c
		}
	}
	base, _ := EnsureRequestID(context.Background())
	ctx.SetUserValue(string(httpContextKey), base)
	return base
}

func remoteAddrString(addr net.Addr) string {
	if addr == nil {
		return ""
	}
	return strings.TrimSpace(addr.String())
}

// GenerateRequestID returns a new UUID string.
func GenerateRequestID() string {
	return uuid.NewString()
}
