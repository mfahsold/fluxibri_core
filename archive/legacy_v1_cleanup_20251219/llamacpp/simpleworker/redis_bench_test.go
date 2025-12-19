// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package simpleworker

import (
	"context"
	"testing"

	miniredis "github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func benchmarkPublish(b *testing.B, usePipe bool) {
	ctx := context.Background()
	mr := miniredis.RunT(b)
	defer mr.Close()
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	tokens := make([]string, 100)
	for i := range tokens {
		tokens[i] = "tok"
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if usePipe {
			pipe := rdb.Pipeline()
			for _, t := range tokens {
				pipe.Publish(ctx, "stream:id", t)
			}
			pipe.Exec(ctx)
		} else {
			for _, t := range tokens {
				rdb.Publish(ctx, "stream:id", t)
			}
		}
	}
}

func BenchmarkPublishDirect(b *testing.B)   { benchmarkPublish(b, false) }
func BenchmarkPublishPipeline(b *testing.B) { benchmarkPublish(b, true) }
