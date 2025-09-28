// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package logging

import (
	"context"
	"strings"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/envutil"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
)

func logf(ctx context.Context, err error, format string, args ...interface{}) {
	// Logger is set up by each main package before any interceptors run.
	id := RequestID(ctx)
	l := Logger.With(zap.String("request_id", id))
	if err != nil {
		l.Sugar().Errorf(format, args...)
	} else {
		l.Sugar().Infof(format, args...)
	}
}

// GRPCEnabled checks whether gRPC interceptors should log requests.
func GRPCEnabled() bool {
    // Silence logs during smoke harness to keep golden outputs stable
    if s := strings.ToLower(envutil.Get("RUN_SMOKE_TESTS", "")); s == "1" || s == "true" {
        return false
    }
    v := strings.ToLower(envutil.Get("GRPC_LOGGING", ""))
    return v != "0" && v != "false"
}

// UnaryServerInterceptor logs the method name and duration for unary RPCs.
func UnaryServerInterceptor(ctx context.Context, req interface{}, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (interface{}, error) {
	ctx, _ = WithRequestID(ctx)
	start := time.Now()
	resp, err := handler(ctx, req)
    if GRPCEnabled() {
        code := status.Code(err)
        remote := peerAddr(ctx)
        logf(ctx, err, "%s finished in %s (code=%s remote=%s)", info.FullMethod, time.Since(start), code, remote)
    }
    return resp, err
}

// StreamServerInterceptor logs the method name and duration for streaming RPCs.
func StreamServerInterceptor(srv interface{}, ss grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
	ctx, _ := WithRequestID(ss.Context())
	ws := &wrappedStream{ServerStream: ss, ctx: ctx}
	start := time.Now()
	err := handler(srv, ws)
    if GRPCEnabled() {
        code := status.Code(err)
        remote := peerAddr(ss.Context())
        logf(ctx, err, "%s stream finished in %s (code=%s remote=%s)", info.FullMethod, time.Since(start), code, remote)
    }
    return err
}

// UnaryClientInterceptor logs outgoing unary RPC calls.
func UnaryClientInterceptor(ctx context.Context, method string, req, reply interface{}, cc *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {
	ctx, _ = WithRequestID(ctx)
	start := time.Now()
	err := invoker(ctx, method, req, reply, cc, opts...)
    if GRPCEnabled() {
        code := status.Code(err)
        logf(ctx, err, "%s finished in %s (code=%s target=%s)", method, time.Since(start), code, cc.Target())
    }
    return err
}

// StreamClientInterceptor logs outgoing streaming RPC calls.
func StreamClientInterceptor(ctx context.Context, desc *grpc.StreamDesc, cc *grpc.ClientConn, method string, streamer grpc.Streamer, opts ...grpc.CallOption) (grpc.ClientStream, error) {
	ctx, _ = WithRequestID(ctx)
	start := time.Now()
	cs, err := streamer(ctx, desc, cc, method, opts...)
    if GRPCEnabled() {
        code := status.Code(err)
        logf(ctx, err, "%s stream started in %s (code=%s target=%s)", method, time.Since(start), code, cc.Target())
    }
    return cs, err
}

type wrappedStream struct {
	grpc.ServerStream
	ctx context.Context
}

func (w *wrappedStream) Context() context.Context { return w.ctx }

func peerAddr(ctx context.Context) string {
	if p, ok := peer.FromContext(ctx); ok {
		return p.Addr.String()
	}
	return ""
}
