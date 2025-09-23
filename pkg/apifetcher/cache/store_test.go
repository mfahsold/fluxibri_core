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
)

func TestRedisStoreSetGetWithTTL(t *testing.T) {
	mr := miniredis.RunT(t)
	defer mr.Close()
	cli := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	s := NewRedisStore(cli)

	ctx := context.Background()
	key := "k"
	val := []byte("v")
	if err := s.Set(ctx, key, val, 10*time.Millisecond); err != nil {
		t.Fatalf("set: %v", err)
	}
	got, err := s.Get(ctx, key)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if string(got) != string(val) {
		t.Fatalf("got %q, want %q", got, val)
	}
	// expire (advance miniredis clock)
	mr.FastForward(20 * time.Millisecond)
	if _, err := s.Get(ctx, key); err == nil {
		t.Fatalf("expected missing key after TTL")
	}
}
