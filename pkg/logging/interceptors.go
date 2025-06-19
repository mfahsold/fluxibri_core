package logging

import (
	"context"
	"log"
	"os"
	"strings"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
)

func logf(err error, format string, args ...interface{}) {
	if Logger != nil {
		if err != nil {
			Logger.Sugar().Errorf(format, args...)
		} else {
			Logger.Sugar().Infof(format, args...)
		}
	} else {
		if err != nil {
			log.Printf("ERROR: "+format, args...)
		} else {
			log.Printf(format, args...)
		}
	}
}

// GRPCEnabled checks whether gRPC interceptors should log requests.
func GRPCEnabled() bool {
	v := strings.ToLower(os.Getenv("GRPC_LOGGING"))
	return v != "0" && v != "false"
}

// UnaryServerInterceptor logs the method name and duration for unary RPCs.
func UnaryServerInterceptor(ctx context.Context, req interface{}, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (interface{}, error) {
	start := time.Now()
	resp, err := handler(ctx, req)
	code := status.Code(err)
	remote := peerAddr(ctx)
	logf(err, "%s finished in %s (code=%s remote=%s)", info.FullMethod, time.Since(start), code, remote)
	return resp, err
}

// StreamServerInterceptor logs the method name and duration for streaming RPCs.
func StreamServerInterceptor(srv interface{}, ss grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
	start := time.Now()
	err := handler(srv, ss)
	code := status.Code(err)
	remote := peerAddr(ss.Context())
	logf(err, "%s stream finished in %s (code=%s remote=%s)", info.FullMethod, time.Since(start), code, remote)
	return err
}

// UnaryClientInterceptor logs outgoing unary RPC calls.
func UnaryClientInterceptor(ctx context.Context, method string, req, reply interface{}, cc *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {
	start := time.Now()
	err := invoker(ctx, method, req, reply, cc, opts...)
	code := status.Code(err)
	logf(err, "%s finished in %s (code=%s target=%s)", method, time.Since(start), code, cc.Target())
	return err
}

// StreamClientInterceptor logs outgoing streaming RPC calls.
func StreamClientInterceptor(ctx context.Context, desc *grpc.StreamDesc, cc *grpc.ClientConn, method string, streamer grpc.Streamer, opts ...grpc.CallOption) (grpc.ClientStream, error) {
	start := time.Now()
	cs, err := streamer(ctx, desc, cc, method, opts...)
	code := status.Code(err)
	logf(err, "%s stream started in %s (code=%s target=%s)", method, time.Since(start), code, cc.Target())
	return cs, err
}

func peerAddr(ctx context.Context) string {
	if p, ok := peer.FromContext(ctx); ok {
		return p.Addr.String()
	}
	return ""
}
