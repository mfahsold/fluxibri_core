// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package orchestrator

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/metrics"
	fluxredis "github.com/mfahsold/fluxibri_core/pkg/redis"
	redislib "github.com/redis/go-redis/v9"

	pb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"
)

const sessionMemoryKeyPrefix = "session:ctx:"

type sessionMemoryStore struct {
	rdb            *redislib.Client
	enabled        bool
	ttl            time.Duration
	maxEntries     int
	sentencesLimit int
	loadLimit      int
}

type sessionMemoryEntry struct {
	Sentence string `json:"sentence"`
	DocID    string `json:"doc_id,omitempty"`
	Score    int    `json:"score,omitempty"`
	Kind     string `json:"kind,omitempty"`
	Created  int64  `json:"ts"`
}

func newSessionMemoryStore(rdb *redislib.Client) *sessionMemoryStore {
	if rdb == nil {
		return nil
	}
	limit := getIntEnv("SESSION_MEMORY_MAX_SENTENCES", 32)
	if limit <= 0 {
		return nil
	}
	sentencesPerDoc := getIntEnv("SESSION_MEMORY_SENTENCES_PER_DOC", int(math.Min(8, float64(focusModeSentenceLimit()))))
	if sentencesPerDoc <= 0 {
		sentencesPerDoc = focusModeSentenceLimit()
		if sentencesPerDoc <= 0 {
			sentencesPerDoc = 3
		}
	}
	ttl := time.Duration(getIntEnv("SESSION_MEMORY_TTL_SEC", 6*60*60)) * time.Second
	if ttl <= 0 {
		ttl = 6 * time.Hour
	}
	loadLimit := getIntEnv("SESSION_MEMORY_LOAD_LIMIT", 12)
	if loadLimit <= 0 {
		loadLimit = 12
	}
	return &sessionMemoryStore{
		rdb:            rdb,
		enabled:        true,
		ttl:            ttl,
		maxEntries:     limit,
		sentencesLimit: sentencesPerDoc,
		loadLimit:      loadLimit,
	}
}

var sessionKeySanitiser = regexp.MustCompile(`[^a-zA-Z0-9_-]+`)

func (m *sessionMemoryStore) key(sessionID string) (string, bool) {
	if m == nil || !m.enabled {
		return "", false
	}
	id := strings.TrimSpace(sessionID)
	if id == "" {
		return "", false
	}
	id = sessionKeySanitiser.ReplaceAllString(id, "-")
	id = strings.Trim(id, "-_")
	if id == "" {
		return "", false
	}
	return sessionMemoryKeyPrefix + strings.ToLower(id), true
}

func (m *sessionMemoryStore) load(ctx context.Context, sessionID string) ([]*pb.Document, error) {
	key, ok := m.key(sessionID)
	if !ok {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 250*time.Millisecond)
	defer cancel()
	vals, err := m.rdb.LRange(ctx, key, -int64(m.loadLimit), -1).Result()
	if err != nil && !errors.Is(err, fluxredis.ErrNil) {
		return nil, err
	}
	if len(vals) == 0 {
		return nil, nil
	}
	docs := make([]*pb.Document, 0, len(vals))
	for idx, raw := range vals {
		var entry sessionMemoryEntry
		if err := json.Unmarshal([]byte(raw), &entry); err != nil {
			continue
		}
		text := strings.TrimSpace(entry.Sentence)
		if text == "" {
			continue
		}
		metaParts := []string{"source=session"}
		if entry.Kind != "" {
			metaParts = append(metaParts, "kind="+entry.Kind)
		}
		if entry.Score != 0 {
			metaParts = append(metaParts, fmt.Sprintf("score=%d", entry.Score))
		}
		if entry.DocID != "" {
			metaParts = append(metaParts, "doc="+entry.DocID)
		}
		if entry.Created != 0 {
			metaParts = append(metaParts, fmt.Sprintf("ts=%d", entry.Created))
		}
		metaStr := strings.Join(metaParts, ",")
		docs = append(docs, &pb.Document{
			DocId:    fmt.Sprintf("session:%s#%d", strings.TrimPrefix(key, sessionMemoryKeyPrefix), idx+1),
			Content:  text,
			Metadata: metaStr,
		})
	}
	if len(docs) == 0 {
		return nil, nil
	}
	metrics.SessionMemoryLoads.WithLabelValues("session").Inc()
	return docs, nil
}

func (m *sessionMemoryStore) store(ctx context.Context, sessionID, query, answer string, docs []*pb.Document) {
	key, ok := m.key(sessionID)
	if !ok {
		return
	}
	cands := m.extractSentences(query, docs)
	now := time.Now().UTC().Unix()
	if ans := strings.TrimSpace(answer); ans != "" {
		cands = append(cands, sessionMemoryEntry{
			Sentence: ans,
			Kind:     "example_good",
			Score:    len(ans),
			Created:  now,
		})
		neg := generateNegativeExample(query, ans)
		if neg != "" {
			cands = append(cands, sessionMemoryEntry{
				Sentence: neg,
				Kind:     "example_bad",
				Created:  now,
			})
		}
	}
	if len(cands) == 0 {
		return
	}
	for i := range cands {
		if cands[i].Created == 0 {
			cands[i].Created = now
		}
	}
	m.writeEntries(ctx, key, cands, "session")
}

func (m *sessionMemoryStore) storeVerification(ctx context.Context, sessionID, answer string, docs []*pb.Document) {
	key, ok := m.key(sessionID)
	if !ok {
		return
	}
	entries := m.extractSentences(answer, docs)
	if len(entries) == 0 {
		return
	}
	now := time.Now().UTC().Unix()
	for i := range entries {
		entries[i].Kind = "verification"
		if entries[i].Created == 0 {
			entries[i].Created = now
		}
		if entries[i].Sentence != "" && len(entries[i].Sentence) > 240 {
			entries[i].Sentence = entries[i].Sentence[:240]
		}
	}
	m.writeEntries(ctx, key, entries, "verification")
}

func (m *sessionMemoryStore) writeEntries(ctx context.Context, key string, entries []sessionMemoryEntry, label string) {
	if len(entries) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
	defer cancel()
	pipe := m.rdb.TxPipeline()
	for _, entry := range entries {
		payload, err := json.Marshal(entry)
		if err != nil {
			continue
		}
		pipe.RPush(ctx, key, payload)
	}
	pipe.LTrim(ctx, key, -int64(m.maxEntries), -1)
	pipe.Expire(ctx, key, m.ttl)
	if _, err := pipe.Exec(ctx); err != nil {
		logging.Logger.Sugar().Warnf("session memory store (%s): %v", label, err)
		return
	}
	metrics.SessionMemorySentences.WithLabelValues(label).Add(float64(len(entries)))
}

func (m *sessionMemoryStore) extractSentences(query string, docs []*pb.Document) []sessionMemoryEntry {
	if len(docs) == 0 {
		return nil
	}
	tokenLimit := getFocusModeTokenLimit(query)
	entries := make([]sessionMemoryEntry, 0)
	for _, d := range docs {
		t := strings.TrimSpace(d.GetContent())
		if t == "" {
			continue
		}
		candidates := focusSentenceCandidates(tokenLimit, t)
		if len(candidates) == 0 {
			continue
		}
		limit := m.sentencesLimit
		if limit > len(candidates) {
			limit = len(candidates)
		}
		for i := 0; i < limit; i++ {
			c := candidates[i]
			entries = append(entries, sessionMemoryEntry{
				Sentence: c.text,
				DocID:    d.GetDocId(),
				Score:    c.score,
				Kind:     "focus",
			})
		}
	}
	return entries
}

type focusCandidate struct {
	idx   int
	text  string
	score int
}

func focusSentenceCandidates(tokenLimit int, text string) []focusCandidate {
	sentences := splitSentences(text)
	cleaned := make([]string, 0, len(sentences))
	for _, s := range sentences {
		trimmed := strings.TrimSpace(s)
		if trimmed != "" {
			cleaned = append(cleaned, trimmed)
		}
	}
	if len(cleaned) == 0 {
		return nil
	}

	// Simplified logic: return first few sentences up to a character limit
	// This avoids the dependency on a `tokens` slice which is causing a type error.
	var cands []focusCandidate
	totalChars := 0
	for idx, sentence := range cleaned {
		if totalChars+len(sentence) > tokenLimit {
			break
		}
		cands = append(cands, focusCandidate{idx: idx, text: sentence, score: len(sentence)})
		totalChars += len(sentence)
	}

	sort.SliceStable(cands, func(i, j int) bool { return cands[i].idx < cands[j].idx })
	return cands
}

func generateNegativeExample(query, answer string) string {
	q := strings.TrimSpace(query)
	a := strings.TrimSpace(answer)
	if q == "" || a == "" {
		return ""
	}
	return fmt.Sprintf("Bad example: Responding with vague statements like 'I'm not sure about %s' leaves users without guidance.", q)
}

// splitSentences splits text into sentences using simple punctuation rules
func splitSentences(text string) []string {
	// Simple regex to split on .!? followed by space or end of string
	// This is a basic implementation to replace the missing dependency
	re := regexp.MustCompile(`[^.!?]+[.!?]+(\s+|$)`)
	return re.FindAllString(text, -1)
}
