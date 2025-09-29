// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package orchestrator

import (
	"context"
	"encoding/json"
	"math"
	"math/rand"
	"strings"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

type promptVariant struct {
	Name        string
	Guidance    string
	RoleHint    string
	BackendHint string
	Adapters    []string
	Temperature float32
	Exploration float64
}

type promptStats struct {
	Trials         int       `json:"trials"`
	TotalDocs      int       `json:"total_docs"`
	TotalTokens    int       `json:"total_tokens"`
	Hallucinations int       `json:"hallucinations"`
	LastUpdated    time.Time `json:"last_updated"`
}

func (s *promptStats) averageDocs() float64 {
	if s == nil || s.Trials == 0 {
		return 0
	}
	return float64(s.TotalDocs) / float64(s.Trials)
}

func (s *promptStats) score() float64 {
	if s == nil {
		return 0
	}
	if s.Trials == 0 {
		return math.Inf(1)
	}
	docs := s.averageDocs()
	penalty := float64(s.Hallucinations) / float64(s.Trials)
	tokenPenalty := float64(s.TotalTokens) / math.Max(float64(s.Trials), 1)
	return docs - penalty*0.75 - tokenPenalty*0.0005
}

type promptFeedback struct {
	Docs         int
	Tokens       int
	Hallucinated bool
}

type promptTuner struct {
	mu        sync.Mutex
	variants  []promptVariant
	stats     map[string]*promptStats
	rdb       *redis.Client
	epsilon   float64
	decay     float64
	minTrials int
	rng       *rand.Rand
}

func newPromptTuner(rdb *redis.Client) *promptTuner {
	variants := []promptVariant{
		{
			Name:     "default",
			Guidance: "",
		},
		{
			Name:        "cot",
			Guidance:    "Think step by step, cite document IDs inline, and keep the final answer concise.",
			Exploration: 0.1,
		},
		{
			Name:        "micro_focus",
			Guidance:    "Summarize the top supporting facts succinctly and list doc IDs in brackets.",
			RoleHint:    "micro",
			BackendHint: "llama",
			Exploration: 0.2,
		},
	}
	t := &promptTuner{
		variants:  variants,
		stats:     make(map[string]*promptStats, len(variants)*2),
		rdb:       rdb,
		epsilon:   0.25,
		decay:     0.95,
		minTrials: 1,
		rng:       rand.New(rand.NewSource(time.Now().UnixNano())),
	}
	t.loadState()
	return t
}

func (t *promptTuner) Select(role string) promptVariant {
	if t == nil {
		return promptVariant{Name: "default"}
	}
	roleKey := normalizeTunerRole(role)
	t.mu.Lock()
	defer t.mu.Unlock()
	ensureStats(t.stats, roleKey, t.variants)

	// Explore untried variants first for a role.
	for _, variant := range t.variants {
		stat := t.stats[scoreKey(roleKey, variant.Name)]
		if stat.Trials == 0 {
			return variant
		}
	}

	// Optional epsilon-greedy exploration.
	if t.rng.Float64() < t.epsilon {
		idx := t.rng.Intn(len(t.variants))
		return t.variants[idx]
	}

	// Upper Confidence Bound selection.
	totalTrials := 0
	for _, variant := range t.variants {
		totalTrials += t.stats[scoreKey(roleKey, variant.Name)].Trials
	}
	best := t.variants[0]
	bestScore := ucbScore(t.stats[scoreKey(roleKey, best.Name)], totalTrials, best.Exploration)
	for _, variant := range t.variants[1:] {
		score := ucbScore(t.stats[scoreKey(roleKey, variant.Name)], totalTrials, variant.Exploration)
		if score > bestScore {
			best = variant
			bestScore = score
		}
	}
	return best
}

func (t *promptTuner) Record(role, name string, fb promptFeedback) {
	if t == nil {
		return
	}
	roleKey := normalizeTunerRole(role)
	variant := strings.TrimSpace(name)
	if variant == "" {
		variant = "default"
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	ensureStats(t.stats, roleKey, t.variants)
	key := scoreKey(roleKey, variant)
	stat, ok := t.stats[key]
	if !ok {
		stat = &promptStats{}
		t.stats[key] = stat
	}
	stat.Trials++
	if fb.Docs > 0 {
		stat.TotalDocs += fb.Docs
	}
	if fb.Tokens > 0 {
		stat.TotalTokens += fb.Tokens
	}
	if fb.Hallucinated {
		stat.Hallucinations++
	}
	stat.LastUpdated = time.Now().UTC()
	t.persistLocked(key, stat)

	// Decay epsilon slowly but keep a small exploration window.
	t.epsilon = math.Max(0.05, t.epsilon*t.decay)
}

func (t *promptTuner) persistLocked(key string, stat *promptStats) {
	if t.rdb == nil || stat == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	payload, err := json.Marshal(stat)
	if err != nil {
		return
	}
	_ = t.rdb.Set(ctx, key, payload, 0).Err()
}

func (t *promptTuner) loadState() {
	if t.rdb == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	iter := t.rdb.Scan(ctx, 0, "prompt:tuner:*", 0).Iterator()
	for iter.Next(ctx) {
		key := iter.Val()
		raw, err := t.rdb.Get(ctx, key).Result()
		if err != nil {
			continue
		}
		var stat promptStats
		if json.Unmarshal([]byte(raw), &stat) != nil {
			continue
		}
		if t.stats == nil {
			t.stats = make(map[string]*promptStats)
		}
		statCopy := stat
		t.stats[key] = &statCopy
	}
	_ = iter.Err()
}

func ensureStats(stats map[string]*promptStats, role string, variants []promptVariant) {
	if stats == nil {
		return
	}
	for _, variant := range variants {
		key := scoreKey(role, variant.Name)
		if _, ok := stats[key]; !ok {
			stats[key] = &promptStats{}
		}
	}
}

func normalizeTunerRole(role string) string {
	role = strings.ToLower(strings.TrimSpace(role))
	if role == "" {
		return "default"
	}
	return role
}

func scoreKey(role, variant string) string {
	if variant == "" {
		variant = "default"
	}
	return "prompt:tuner:" + role + ":" + strings.ToLower(variant)
}

func ucbScore(stat *promptStats, totalTrials int, exploration float64) float64 {
	if stat == nil {
		return math.Inf(1)
	}
	if stat.Trials == 0 {
		return math.Inf(1)
	}
	base := stat.score()
	if totalTrials <= 0 {
		return base
	}
	bonus := math.Sqrt(2 * math.Log(float64(totalTrials)) / float64(stat.Trials))
	if exploration > 0 {
		bonus *= 1 + exploration
	}
	return base + bonus
}
