package orchestrator

import (
	"encoding/json"
	"testing"

	miniredis "github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func TestPromptTunerSelectExploresVariants(t *testing.T) {
	mr := miniredis.RunT(t)
	defer mr.Close()
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})

	tuner := newPromptTuner(client)
	tuner.epsilon = 0

	v1 := tuner.Select("chat")
	if v1.Name != "default" {
		t.Fatalf("expected default variant first, got %s", v1.Name)
	}
	tuner.Record("chat", v1.Name, promptFeedback{Docs: 2})

	v2 := tuner.Select("chat")
	if v2.Name != "cot" {
		t.Fatalf("expected cot variant second, got %s", v2.Name)
	}
	tuner.Record("chat", v2.Name, promptFeedback{Docs: 3})

	v3 := tuner.Select("chat")
	if v3.Name != "micro_focus" {
		t.Fatalf("expected micro_focus variant third, got %s", v3.Name)
	}
}

func TestPromptTunerPersistsStats(t *testing.T) {
	mr := miniredis.RunT(t)
	defer mr.Close()
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})

	tuner := newPromptTuner(client)
	tuner.epsilon = 0
	tuner.Record("chat", "cot", promptFeedback{Docs: 4, Tokens: 120})

	key := scoreKey("chat", "cot")
	raw, err := mr.Get(key)
	if err != nil {
		t.Fatalf("expected stats in redis: %v", err)
	}
	var stored promptStats
	if err := json.Unmarshal([]byte(raw), &stored); err != nil {
		t.Fatalf("unmarshal stored stats: %v", err)
	}
	if stored.Trials != 1 || stored.TotalDocs != 4 {
		t.Fatalf("unexpected persisted stats: %+v", stored)
	}

	tuner2 := newPromptTuner(client)
	tuner2.epsilon = 0
	stats := tuner2.stats[key]
	if stats == nil || stats.Trials != stored.Trials {
		t.Fatalf("expected stats to load from redis")
	}
}

func TestPromptTunerSelectChoosesBestScore(t *testing.T) {
	mr := miniredis.RunT(t)
	defer mr.Close()
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})

	tuner := newPromptTuner(client)
	tuner.epsilon = 0

	role := "chat"
	ensureStats(tuner.stats, role, tuner.variants)
	tuner.stats[scoreKey(role, "default")] = &promptStats{Trials: 10, TotalDocs: 10}
	tuner.stats[scoreKey(role, "cot")] = &promptStats{Trials: 8, TotalDocs: 32}
	tuner.stats[scoreKey(role, "micro_focus")] = &promptStats{Trials: 9, TotalDocs: 9}

	pick := tuner.Select(role)
	if pick.Name != "cot" {
		t.Fatalf("expected cot to have highest score, got %s", pick.Name)
	}
}
