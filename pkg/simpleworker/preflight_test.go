package simpleworker

import (
	"context"
	"testing"

	miniredis "github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func TestPreflightChecks(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	if err := preflightChecks(context.Background(), rdb); err != nil {
		t.Fatalf("preflight %v", err)
	}
	if !mr.Exists("_probe") {
		t.Fatalf("probe missing")
	}
}
