package redisutil

import (
	"context"
	"reflect"
	"testing"

	"github.com/redis/go-redis/v9"
)

type fakeClient struct{ calls [][]interface{} }

func (f *fakeClient) Do(ctx context.Context, args ...interface{}) *redis.Cmd {
	f.calls = append(f.calls, args)
	if args[0] == "FT._LIST" {
		return redis.NewCmdResult([]interface{}{}, nil)
	}
	return redis.NewCmdResult(nil, nil)
}

func TestEnsureIndexUsesMetric(t *testing.T) {
	fc := &fakeClient{}
	t.Setenv("RS_DISTANCE_METRIC", "L2")
	if err := EnsureIndex(context.Background(), fc, "idx"); err != nil {
		t.Fatalf("EnsureIndex: %v", err)
	}
	want := []interface{}{"FT.CREATE", "idx", "ON", "HASH", "PREFIX", "1", "doc:", "SCHEMA", "text", "TEXT", "content", "VECTOR", "HNSW", "12", "TYPE", "FLOAT32", "DIM", "384", "DISTANCE_METRIC", "L2", "INITIAL_CAP", "1000", "M", "16", "EF_CONSTRUCTION", "200"}
	if !reflect.DeepEqual(fc.calls[1], want) {
		t.Fatalf("unexpected args %v", fc.calls[1])
	}
}
