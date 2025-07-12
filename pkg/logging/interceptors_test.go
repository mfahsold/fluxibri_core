package logging

import (
	"context"
	"testing"

	"go.uber.org/zap"
	"google.golang.org/grpc"
)

func TestUnaryServerInterceptorAddsID(t *testing.T) {
	Logger = zap.NewNop()
	ctx := context.Background()
	_, err := UnaryServerInterceptor(ctx, nil, &grpc.UnaryServerInfo{FullMethod: "test"}, func(ctx context.Context, req interface{}) (interface{}, error) {
		if RequestID(ctx) == "" {
			t.Errorf("missing request id")
		}
		return nil, nil
	})
	if err != nil {
		t.Fatalf("handler: %v", err)
	}
}
