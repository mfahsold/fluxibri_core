package simpleworker

import (
	"context"
	json "github.com/goccy/go-json"
	"testing"

	miniredis "github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

type stubService struct{ tokens []string }

func (s stubService) Generate(_ string, _ int, cb func(string) bool) error {
	for _, t := range s.tokens {
		if !cb(t) {
			break
		}
	}
	return nil
}

func (stubService) Embed(string) ([]float64, error) { return nil, nil }

func TestHandleJobAnswer(t *testing.T) {
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatalf("miniredis: %v", err)
	}
	defer mr.Close()

	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer rdb.Close()

	j := job{JobID: "1", Prompt: "p"}
	cfg := config{}

	handleJob(context.Background(), rdb, stubService{tokens: []string{"foo", "bar"}}, cfg, j)

	res, err := rdb.LPop(context.Background(), "result:"+j.JobID).Result()
	if err != nil {
		t.Fatalf("redis result: %v", err)
	}
	var m map[string]string
	if err := json.Unmarshal([]byte(res), &m); err != nil {
		t.Fatalf("json: %v", err)
	}
	if m["output"] != "foobar" {
		t.Fatalf("expected foobar, got %q", m["output"])
	}
}
