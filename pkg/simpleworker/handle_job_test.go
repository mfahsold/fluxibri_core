package simpleworker

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	miniredis "github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

type echoSvc struct{}

func (echoSvc) Generate(p string, _ int, cb func(string) bool) error {
	for _, tok := range strings.Split(p, " ") {
		cb(tok + " ")
	}
	return nil
}
func (echoSvc) Embed(string) ([]float64, error) { return nil, nil }
func (echoSvc) Close() error                    { return nil }

func TestHandleJob(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	cfg := config{threads: 1}
	j := job{JobID: "1", Prompt: "hi there"}
	handleJob(context.Background(), rdb, echoSvc{}, cfg, j)
	vals, err := rdb.LRange(context.Background(), "result:"+j.JobID, 0, -1).Result()
	if err != nil || len(vals) != 1 {
		t.Fatalf("no result: %v %v", vals, err)
	}
	var m map[string]string
	if err := json.Unmarshal([]byte(vals[0]), &m); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if m["output"] != "hi there " {
		t.Fatalf("got %q", m["output"])
	}
}
