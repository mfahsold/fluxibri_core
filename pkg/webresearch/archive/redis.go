// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package archive

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/metrics"
	"github.com/mfahsold/fluxibri_core/pkg/webresearch"
	"github.com/mfahsold/fluxibri_core/pkg/webresearch/ranker"
	"github.com/redis/go-redis/v9"
)

// RedisArchive persists web research snippets inside Redis for reuse.
type RedisArchive struct {
	client   *redis.Client
	ttl      time.Duration
	maxDocs  int
	clock    func() time.Time
	keyDocs  string
	keyDoc   string
	keyQuery string
}

// NewRedisArchive constructs a Redis-backed archive. When ttl is zero the
// stored documents do not expire automatically. maxDocs trims the archive to a
// bounded size (values <=0 disable trimming).
func NewRedisArchive(client *redis.Client, ttl time.Duration, maxDocs int) *RedisArchive {
	if client == nil {
		return nil
	}
	return &RedisArchive{
		client:   client,
		ttl:      ttl,
		maxDocs:  maxDocs,
		clock:    time.Now,
		keyDocs:  "webresearch:docs",
		keyDoc:   "webresearch:doc:",
		keyQuery: "webresearch:q:",
	}
}

// Store persists the snippets contained in the context pack. Documents are
// deduplicated by canonical URL when available.
func (a *RedisArchive) Store(ctx context.Context, query string, pack webresearch.ContextPack) error {
	if a == nil || a.client == nil {
		return nil
	}
	now := a.clock().UTC()
	pipe := a.client.TxPipeline()
	seen := make(map[string]struct{}, len(pack.Snippets))
	for idx, sn := range pack.Snippets {
		key := canonicalKey(sn.SourceURL, pack.Query, idx)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}

		payload := archivedDoc{
			Title:       sn.Title,
			Text:        sn.Text,
			URL:         sn.SourceURL,
			Provider:    pack.Provider,
			Retrieved:   now.Format(time.RFC3339),
			Query:       pack.Query,
			Tier:        pack.Notes["tier"],
			Score:       float64(sn.Score),
			Citations:   nil,
			SiteName:    "",
			PublishedAt: "",
		}
		if idx < len(pack.Citations) {
			cite := pack.Citations[idx]
			payload.SiteName = cite.SiteName
			if cite.PublishedAt != nil {
				payload.PublishedAt = cite.PublishedAt.Format(time.RFC3339)
			}
			payload.Citations = []citation{{
				URL:    cite.URL,
				Title:  cite.Title,
				Source: cite.SiteName,
			}}
		}

		data, err := json.Marshal(payload)
		if err != nil {
			continue
		}
		docKey := a.keyDoc + key
		pipe.Set(ctx, docKey, data, a.ttl)
		pipe.ZAdd(ctx, a.keyDocs, redis.Z{Score: float64(now.Unix()), Member: docKey})
		queryKey := a.keyQuery + hashString(query)
		pipe.SAdd(ctx, queryKey, docKey)
		if a.ttl > 0 {
			pipe.Expire(ctx, queryKey, a.ttl)
		}
	}
	if a.maxDocs > 0 {
		trim := int64(-1 * a.maxDocs)
		pipe.ZRemRangeByRank(ctx, a.keyDocs, 0, trim-1)
	}
	if _, err := pipe.Exec(ctx); err != nil && err != redis.Nil {
		return err
	}
	if metrics.WebResearchArchiveDocs != nil {
		if count, err := a.client.ZCard(ctx, a.keyDocs).Result(); err == nil {
			metrics.WebResearchArchiveDocs.Set(float64(count))
		}
	}
	return nil
}

// Search returns the best matching documents stored in the archive.
func (a *RedisArchive) Search(ctx context.Context, query string, limit int) ([]webresearch.Document, error) {
	if a == nil || a.client == nil {
		return nil, nil
	}
	keys, err := a.client.ZRevRange(ctx, a.keyDocs, 0, int64(a.maxDocs)-1).Result()
	if err != nil && err != redis.Nil {
		return nil, err
	}
	if len(keys) == 0 {
		metrics.WebResearchCacheHits.WithLabelValues("miss").Inc()
		return nil, nil
	}
	tokens := ranker.Tokenize(query)
	type scored struct {
		doc   webresearch.Document
		score float32
	}
	results := make([]scored, 0, len(keys))
	for _, key := range keys {
		raw, err := a.client.Get(ctx, key).Bytes()
		if err != nil {
			continue
		}
		var stored archivedDoc
		if err := json.Unmarshal(raw, &stored); err != nil {
			continue
		}
		doc := webresearch.Document{
			URL:       stored.URL,
			Canonical: stored.URL,
			Title:     stored.Title,
			Excerpt:   stored.Text,
			Content:   stored.Text,
			SiteName:  stored.SiteName,
			Meta: map[string]string{
				"provider": stored.Provider,
				"tier":     stored.Tier,
				"query":    stored.Query,
			},
		}
		if stored.PublishedAt != "" {
			if t, err := time.Parse(time.RFC3339, stored.PublishedAt); err == nil {
				doc.PublishedAt = &t
			}
		}
		score := lexicalScore(tokens, stored.Text)
		if score <= 0 {
			continue
		}
		results = append(results, scored{doc: doc, score: score})
	}
	if len(results) == 0 {
		metrics.WebResearchCacheHits.WithLabelValues("miss").Inc()
		return nil, nil
	}
	metrics.WebResearchCacheHits.WithLabelValues("hit").Inc()
	sort.SliceStable(results, func(i, j int) bool {
		if results[i].score == results[j].score {
			return strings.Compare(results[i].doc.Title, results[j].doc.Title) < 0
		}
		return results[i].score > results[j].score
	})
	if limit > 0 && len(results) > limit {
		results = results[:limit]
	}
	docs := make([]webresearch.Document, len(results))
	for i := range results {
		docs[i] = results[i].doc
	}
	return docs, nil
}

func lexicalScore(tokens []string, text string) float32 {
	if len(tokens) == 0 {
		return 0
	}
	lower := strings.ToLower(text)
	score := float32(0)
	for _, token := range tokens {
		score += float32(strings.Count(lower, token))
	}
	return score
}

type archivedDoc struct {
	Title       string     `json:"title"`
	Text        string     `json:"text"`
	URL         string     `json:"url"`
	Provider    string     `json:"provider"`
	Retrieved   string     `json:"retrieved"`
	Query       string     `json:"query"`
	Tier        string     `json:"tier"`
	Score       float64    `json:"score"`
	SiteName    string     `json:"site_name"`
	PublishedAt string     `json:"published_at"`
	Citations   []citation `json:"citations,omitempty"`
}

type citation struct {
	URL    string `json:"url"`
	Title  string `json:"title"`
	Source string `json:"source"`
}

func canonicalKey(url string, query string, idx int) string {
	if strings.TrimSpace(url) != "" {
		return hashString(url)
	}
	return hashString(query + "#" + strconv.Itoa(idx))
}

func hashString(s string) string {
	sum := sha1.Sum([]byte(s))
	return hex.EncodeToString(sum[:])
}
