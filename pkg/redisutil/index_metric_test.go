// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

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

func TestInfoToMapNestedRESP2(t *testing.T) {
	// Simulate FT.INFO response encoded with RESP2 containing nested lists.
	resp := []any{
		"index_name", "idx",
		"attributes", []any{
			[]any{"identifier", "text"},
			[]any{"identifier", "content"},
		},
	}
	got, err := InfoToMap(resp)
	if err != nil {
		t.Fatalf("InfoToMap: %v", err)
	}
	want := map[string]any{
		"index_name": "idx",
		"attributes": []any{
			map[string]any{"identifier": "text"},
			map[string]any{"identifier": "content"},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("unexpected map %v", got)
	}
}

func TestInfoToMapNestedRESP3(t *testing.T) {
	resp := map[string]any{
		"index_name": "idx",
		"attributes": []any{
			[]any{"identifier", "text"},
			[]any{"identifier", "content"},
		},
	}
	got, err := InfoToMap(resp)
	if err != nil {
		t.Fatalf("InfoToMap: %v", err)
	}
	want := map[string]any{
		"index_name": "idx",
		"attributes": []any{
			map[string]any{"identifier": "text"},
			map[string]any{"identifier": "content"},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("unexpected map %v", got)
	}
}
