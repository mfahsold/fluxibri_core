// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package orchestrator

import (
	"math"
	"regexp"
	"strings"
	"time"

	redislib "github.com/redis/go-redis/v9"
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
