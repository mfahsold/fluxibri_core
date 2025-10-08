// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package redisutil

import (
	"context"
	"reflect"
	"testing"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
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
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	fc := &fakeClient{}
	t.Setenv("RS_DISTANCE_METRIC", "L2")
	if err := EnsureIndex(context.Background(), fc, "idx"); err != nil {
		testutil.AssertNoError(t, err, "EnsureIndex")
	}
	want := []interface{}{"FT.CREATE", "idx", "ON", "HASH", "PREFIX", "1", "doc:", "SCHEMA", "text", "TEXT", "content", "VECTOR", "HNSW", "12", "TYPE", "FLOAT32", "DIM", "384", "DISTANCE_METRIC", "L2", "INITIAL_CAP", "1000", "M", "16", "EF_CONSTRUCTION", "200"}
	testutil.AssertTrue(t, reflect.DeepEqual(fc.calls[1], want), "unexpected args")
}

func TestInfoToMapNestedRESP2(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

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
		testutil.AssertNoError(t, err, "InfoToMap")
	}
	want := map[string]any{
		"index_name": "idx",
		"attributes": []any{
			map[string]any{"identifier": "text"},
			map[string]any{"identifier": "content"},
		},
	}
	testutil.AssertTrue(t, reflect.DeepEqual(got, want), "unexpected map")
}

func TestInfoToMapNestedRESP3(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	resp := map[string]any{
		"index_name": "idx",
		"attributes": []any{
			[]any{"identifier", "text"},
			[]any{"identifier", "content"},
		},
	}
	got, err := InfoToMap(resp)
	if err != nil {
		testutil.AssertNoError(t, err, "InfoToMap")
	}
	want := map[string]any{
		"index_name": "idx",
		"attributes": []any{
			map[string]any{"identifier": "text"},
			map[string]any{"identifier": "content"},
		},
	}
	testutil.AssertTrue(t, reflect.DeepEqual(got, want), "unexpected map")
}
