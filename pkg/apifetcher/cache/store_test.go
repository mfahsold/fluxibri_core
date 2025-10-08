// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package cache

import (
	"context"
	"testing"
	"time"

	miniredis "github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

func TestRedisStoreSetGetWithTTL(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	mr := miniredis.RunT(t)
	defer mr.Close()
	cli := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	s := NewRedisStore(cli)

	ctx := context.Background()
	key := "k"
	val := []byte("v")
	if err := s.Set(ctx, key, val, 10*time.Millisecond); err != nil {
		testutil.AssertNoError(t, err, "set")
	}
	got, err := s.Get(ctx, key)
	if err != nil {
		testutil.AssertNoError(t, err, "get")
	}
	testutil.AssertEqual(t, string(got), string(val), "value mismatch")
	// expire (advance miniredis clock)
	mr.FastForward(20 * time.Millisecond)
	if _, err := s.Get(ctx, key); err == nil {
		testutil.AssertTrue(t, false, "expected missing key after TTL")
	}
}
