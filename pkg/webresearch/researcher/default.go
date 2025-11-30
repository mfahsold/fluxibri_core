// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package researcher

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/metrics"
	"github.com/mfahsold/fluxibri_core/pkg/webresearch"
	"github.com/mfahsold/fluxibri_core/pkg/webresearch/ranker"
)

// DefaultResearcher orchestrates provider search, fetching, extraction, ranking,
// and optional archival of results.
type DefaultResearcher struct {
	Providers           []webresearch.SearchProvider
	Fetcher             webresearch.Fetcher
	Extractor           webresearch.Extractor
	Ranker              webresearch.Ranker
	Reranker            webresearch.Reranker
	Archive             webresearch.Archive
	Guard               webresearch.Guardrail
	MaxFetchPerProvider int
	MaxSnippets         int
	AllowRobotsBypass   bool
	SearchDefaults      webresearch.SearchOpts
	stateMu             sync.Mutex
	providerState       map[string]*providerState
}

type tierConfig struct {
	FetchCap       int
	SnippetCap     int
	FocusSentences int
	UseReranker    bool
}

// Research gathers context for a query according to the provided options.
func (r *DefaultResearcher) Research(ctx context.Context, req webresearch.QueryRequest) (webresearch.ContextPack, error) {
	query := strings.TrimSpace(req.Query)
	if query == "" {
		return webresearch.ContextPack{}, nil
	}
	topK := req.TopK
	if topK <= 0 {
		topK = 6
	}

	tier := normalizeTier(req.Tier)
	cfg := r.tierSettings(tier, topK)

	metrics.WebResearchRequests.WithLabelValues(tier).Inc()

	r.ensureState()

	opts := r.SearchDefaults
	if opts.Count <= 0 || opts.Count < cfg.FetchCap {
		opts.Count = cfg.FetchCap
	}

	combined := make([]webresearch.Document, 0, cfg.FetchCap)
	fetched := make(map[string]fetchedDoc)
	providerUsed := ""

	for _, provider := range r.Providers {
		label := providerLabel(provider)
		if r.shouldSkipProvider(label) {
			metrics.WebResearchProviderErrors.WithLabelValues(label, "cooldown").Inc()
			continue
		}
		select {
		case <-ctx.Done():
			return webresearch.ContextPack{}, ctx.Err()
		default:
		}
		start := time.Now()
		results, err := provider.Search(ctx, query, opts)
		metrics.WebResearchProviderLatency.WithLabelValues(label).Observe(time.Since(start).Seconds())
		if err != nil || len(results) == 0 {
			metrics.WebResearchProviderErrors.WithLabelValues(label, "search").Inc()
			reason := err
			if reason == nil {
				reason = fmt.Errorf("no_results")
			}
			r.recordFailure(label, reason)
			continue
		}
		r.recordSuccess(label)
		if providerUsed == "" {
			providerUsed = strings.TrimSpace(results[0].Source)
		}
		docs := r.fetchAndExtract(ctx, results, cfg.FetchCap)
		for _, d := range docs {
			combined = append(combined, d.Doc)
			if d.Key != "" {
				fetched[d.Key] = d
			}
			if len(combined) >= cfg.FetchCap {
				break
			}
		}
		if len(combined) >= cfg.FetchCap {
			break
		}
	}

	if len(combined) == 0 {
		return webresearch.ContextPack{
			Query:       query,
			GeneratedAt: time.Now().UTC(),
			Provider:    providerUsed,
			Notes: map[string]string{
				"status": "no_results",
				"tier":   tier,
			},
		}, nil
	}

	initial := r.Ranker.RankBM25(query, combined)
	ranked := initial
	if cfg.UseReranker && r.Reranker != nil {
		limit := cfg.SnippetCap * 2
		if limit <= 0 || limit > len(ranked) {
			limit = len(ranked)
		}
		docs := make([]webresearch.Document, 0, limit)
		for i := 0; i < limit; i++ {
			docs = append(docs, ranked[i].Doc)
		}
		if len(docs) > 0 {
			rr, err := r.Reranker.Rerank(ctx, query, docs, cfg.SnippetCap)
			if err == nil && len(rr) > 0 {
				ranked = rr
			} else if err != nil && metrics.WebResearchProviderErrors != nil {
				metrics.WebResearchProviderErrors.WithLabelValues("reranker", "rerank").Inc()
			}
		}
	}
	if len(ranked) > cfg.SnippetCap {
		ranked = ranked[:cfg.SnippetCap]
	}

	tokens := ranker.Tokenize(query)
	snippets := make([]webresearch.Snippet, 0, len(ranked))
	citations := make([]webresearch.Citation, 0, len(ranked))
	seen := make(map[string]struct{}, len(ranked))

	for _, sd := range ranked {
		canon := firstNonEmpty(sd.Doc.Canonical, sd.Doc.URL)
		if canon != "" {
			if _, ok := seen[canon]; ok {
				continue
			}
			seen[canon] = struct{}{}
		}

		snippetText := sd.Doc.Excerpt
		if cfg.FocusSentences > 0 {
			if focus := focusContent(sd.Doc, tokens, cfg.FocusSentences); focus != "" {
				snippetText = focus
			}
		}
		if strings.TrimSpace(snippetText) == "" {
			snippetText = clip(sd.Doc.Content, 480)
		}

		snippets = append(snippets, webresearch.Snippet{
			Text:       snippetText,
			SourceURL:  canon,
			Title:      sd.Doc.Title,
			Score:      sd.Score,
			StartIndex: 0,
		})
		citations = append(citations, webresearch.Citation{
			URL:         canon,
			Title:       sd.Doc.Title,
			Authors:     sd.Doc.Authors,
			PublishedAt: sd.Doc.PublishedAt,
			SiteName:    sd.Doc.SiteName,
		})
	}

	pack := webresearch.ContextPack{
		Query:       query,
		GeneratedAt: time.Now().UTC(),
		Snippets:    snippets,
		Citations:   citations,
		Provider:    providerUsed,
		Notes: map[string]string{
			"provider_priority": strings.Join(r.providerNames(), ","),
			"mode":              "live",
			"tier":              tier,
		},
	}
	if r.AllowRobotsBypass {
		pack.Notes["robots_bypass"] = "true"
	}

	if r.Archive != nil {
		_ = r.Archive.Store(ctx, query, pack)
	}
	return pack, nil
}

func (r *DefaultResearcher) recordGuardrail(reason string) {
	if reason == "" {
		reason = "unknown"
	}
	metrics.WebResearchGuardrailBlocks.WithLabelValues(reason).Inc()
}
func (r *DefaultResearcher) tierSettings(tier string, topK int) tierConfig {
	cfg := tierConfig{
		FetchCap:       r.MaxFetchPerProvider,
		SnippetCap:     r.MaxSnippets,
		FocusSentences: 2,
		UseReranker:    true,
	}
	if cfg.FetchCap <= 0 {
		cfg.FetchCap = 12
	}
	if cfg.SnippetCap <= 0 {
		cfg.SnippetCap = topK
	}
	switch tier {
	case "cheap":
		if cfg.FetchCap > 6 {
			cfg.FetchCap = 6
		}
		if cfg.SnippetCap == 0 || cfg.SnippetCap > 3 {
			cfg.SnippetCap = 3
		}
		cfg.FocusSentences = 0
		cfg.UseReranker = false
	case "max_fidelity":
		if cfg.FetchCap < 18 {
			cfg.FetchCap = 18
		}
		if cfg.SnippetCap < topK {
			cfg.SnippetCap = topK
		}
		cfg.FocusSentences = 3
	default: // balanced
		if cfg.FetchCap < 12 {
			cfg.FetchCap = 12
		}
		if cfg.SnippetCap < topK {
			cfg.SnippetCap = topK
		}
		cfg.FocusSentences = 2
	}
	if topK > 0 {
		if cfg.SnippetCap == 0 || cfg.SnippetCap > topK {
			cfg.SnippetCap = topK
		}
	}
	if cfg.SnippetCap <= 0 {
		cfg.SnippetCap = 4
	}
	if cfg.FetchCap < cfg.SnippetCap {
		cfg.FetchCap = cfg.SnippetCap
	}
	return cfg
}

func (r *DefaultResearcher) providerNames() []string {
	names := make([]string, 0, len(r.Providers))
	for _, p := range r.Providers {
		switch v := p.(type) {
		case interface{ Name() string }:
			names = append(names, v.Name())
		default:
			names = append(names, "provider")
		}
	}
	return names
}

type fetchedDoc struct {
	Doc      webresearch.Document
	RawHTML  []byte
	FinalURL string
	Key      string
}

func (r *DefaultResearcher) fetchAndExtract(ctx context.Context, results []webresearch.SearchResult, limit int) []fetchedDoc {
	docs := make([]fetchedDoc, 0, limit)
	seen := make(map[string]struct{}, limit)
	for _, res := range results {
		if len(docs) >= limit {
			break
		}
		canonical := strings.TrimSpace(res.URL)
		if canonical == "" {
			continue
		}
		if _, ok := seen[canonical]; ok {
			continue
		}
		if r.Guard != nil {
			if ok, reason := r.Guard.AllowURL(res.URL); !ok {
				r.recordGuardrail(reason)
				continue
			}
		}
		if r.Fetcher == nil || r.Extractor == nil {
			continue
		}
		body, finalURL, _, err := r.Fetcher.Fetch(ctx, res.URL)
		if err != nil {
			continue
		}
		if r.Guard != nil {
			if ok, reason := r.Guard.AllowURL(finalURL); !ok {
				r.recordGuardrail(reason)
				continue
			}
		}
		doc, err := r.Extractor.Extract(ctx, body, finalURL)
		if err != nil {
			continue
		}
		if doc.Title == "" {
			doc.Title = res.Title
		}
		if doc.Excerpt == "" {
			doc.Excerpt = res.Snippet
		}
		if doc.SiteName == "" {
			doc.SiteName = res.Source
		}
		if doc.PublishedAt == nil {
			doc.PublishedAt = res.PublishedAt
		}
		if r.Guard != nil {
			if ok, reason := r.Guard.AllowContent(doc); !ok {
				r.recordGuardrail(reason)
				continue
			}
		}
		key := canonicalKey(doc)
		docs = append(docs, fetchedDoc{Doc: doc, RawHTML: body, FinalURL: finalURL, Key: key})
		seen[canonical] = struct{}{}
	}
	return docs
}

func canonicalKey(doc webresearch.Document) string {
	key := firstNonEmpty(doc.Canonical, doc.URL)
	if key == "" {
		if doc.Meta != nil {
			key = strings.TrimSpace(doc.Meta["canonical_url"])
		}
	}
	return key
}

func focusContent(doc webresearch.Document, queryTokens []string, maxSentences int) string {
	text := doc.Content
	if strings.TrimSpace(text) == "" {
		text = doc.Excerpt
	}
	if strings.TrimSpace(text) == "" {
		return ""
	}
	sentences := splitSentences(text)
	if len(sentences) == 0 {
		return ""
	}
	type scored struct {
		idx   int
		score float32
	}
	scoredSentences := make([]scored, 0, len(sentences))
	for i, sentence := range sentences {
		s := lexicalScore(queryTokens, sentence)
		if s > 0 {
			scoredSentences = append(scoredSentences, scored{idx: i, score: s})
		}
	}
	if len(scoredSentences) == 0 {
		return ""
	}
	sort.SliceStable(scoredSentences, func(i, j int) bool {
		if scoredSentences[i].score == scoredSentences[j].score {
			return scoredSentences[i].idx < scoredSentences[j].idx
		}
		return scoredSentences[i].score > scoredSentences[j].score
	})
	if len(scoredSentences) > maxSentences {
		scoredSentences = scoredSentences[:maxSentences]
	}
	sort.Slice(scoredSentences, func(i, j int) bool {
		return scoredSentences[i].idx < scoredSentences[j].idx
	})
	builder := strings.Builder{}
	for i, s := range scoredSentences {
		if i > 0 {
			builder.WriteString(" ")
		}
		builder.WriteString(strings.TrimSpace(sentences[s.idx]))
	}
	return builder.String()
}

func splitSentences(text string) []string {
	replacer := strings.NewReplacer("\n", " ", "\r", " ")
	clean := replacer.Replace(text)
	parts := strings.FieldsFunc(clean, func(r rune) bool {
		switch r {
		case '.', '!', '?':
			return true
		default:
			return false
		}
	})
	sentences := make([]string, 0, len(parts))
	for _, p := range parts {
		trimmed := strings.TrimSpace(p)
		if trimmed != "" {
			sentences = append(sentences, trimmed)
		}
	}
	return sentences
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

func clip(s string, max int) string {
	trimmed := strings.TrimSpace(s)
	if len(trimmed) <= max {
		return trimmed
	}
	return trimmed[:max] + "…"
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

const (
	providerFailureThreshold = 3
	providerCooldown         = 2 * time.Minute
)

type providerState struct {
	consecutive   int
	cooldownUntil time.Time
	lastError     string
	lastFailure   time.Time
	lastSuccess   time.Time
}

func (r *DefaultResearcher) ensureState() {
	r.stateMu.Lock()
	if r.providerState == nil {
		r.providerState = make(map[string]*providerState)
	}
	r.stateMu.Unlock()
}

func providerLabel(p webresearch.SearchProvider) string {
	if named, ok := p.(interface{ Name() string }); ok {
		name := strings.ToLower(strings.TrimSpace(named.Name()))
		if name != "" {
			return name
		}
	}
	return "provider"
}

func (r *DefaultResearcher) shouldSkipProvider(label string) bool {
	r.stateMu.Lock()
	state := r.providerState[label]
	r.stateMu.Unlock()
	if state == nil {
		if metrics.WebResearchProviderHealth != nil {
			metrics.WebResearchProviderHealth.WithLabelValues(label).Set(1)
		}
		return false
	}
	if time.Now().Before(state.cooldownUntil) {
		if metrics.WebResearchProviderHealth != nil {
			metrics.WebResearchProviderHealth.WithLabelValues(label).Set(0)
		}
		return true
	}
	if metrics.WebResearchProviderHealth != nil {
		metrics.WebResearchProviderHealth.WithLabelValues(label).Set(1)
	}
	return false
}

func (r *DefaultResearcher) recordFailure(label string, err error) {
	r.stateMu.Lock()
	defer r.stateMu.Unlock()
	state := r.providerState[label]
	if state == nil {
		state = &providerState{}
		r.providerState[label] = state
	}
	state.consecutive++
	state.lastFailure = time.Now()
	if err != nil {
		state.lastError = err.Error()
	} else {
		state.lastError = "unknown"
	}
	if state.consecutive >= providerFailureThreshold {
		state.cooldownUntil = time.Now().Add(providerCooldown)
	}
	if metrics.WebResearchProviderHealth != nil {
		value := 1.0
		if time.Now().Before(state.cooldownUntil) {
			value = 0
		}
		metrics.WebResearchProviderHealth.WithLabelValues(label).Set(value)
	}

	logFields := []any{"provider", label, "consecutive", state.consecutive}
	if state.lastError != "" {
		logFields = append(logFields, "error", state.lastError)
	}
	if state.consecutive == 1 {
		logging.Logger.Sugar().Warnw("webresearch provider failure", logFields...)
	}
	if state.consecutive == providerFailureThreshold {
		cooldown := time.Until(state.cooldownUntil).Seconds()
		logging.Logger.Sugar().Errorw("webresearch provider entering cooldown", append(logFields, "cooldown_seconds", cooldown)...)
	}
}

func (r *DefaultResearcher) recordSuccess(label string) {
	r.stateMu.Lock()
	defer r.stateMu.Unlock()
	state := r.providerState[label]
	if state == nil {
		state = &providerState{}
		r.providerState[label] = state
	}
	previousFailures := state.consecutive
	state.consecutive = 0
	state.cooldownUntil = time.Time{}
	state.lastSuccess = time.Now()
	if metrics.WebResearchProviderHealth != nil {
		metrics.WebResearchProviderHealth.WithLabelValues(label).Set(1)
	}
	if previousFailures > 0 {
		logging.Logger.Sugar().Infow("webresearch provider recovered", "provider", label, "recover_after", previousFailures)
	}
}

// ProviderHealth summarises per-provider availability.
func (r *DefaultResearcher) ProviderHealth() []webresearch.ProviderStatus {
	r.stateMu.Lock()
	defer r.stateMu.Unlock()
	now := time.Now()
	statuses := make([]webresearch.ProviderStatus, 0, len(r.Providers))
	seen := make(map[string]struct{}, len(r.providerState))
	for _, provider := range r.Providers {
		label := providerLabel(provider)
		status := webresearch.ProviderStatus{Name: label, Available: true}
		if state, ok := r.providerState[label]; ok {
			status.ConsecutiveErr = state.consecutive
			status.CooldownUntil = state.cooldownUntil
			status.LastError = state.lastError
			if now.Before(state.cooldownUntil) {
				status.Available = false
			}
		}
		statuses = append(statuses, status)
		seen[label] = struct{}{}
	}
	for label, state := range r.providerState {
		if _, ok := seen[label]; ok {
			continue
		}
		status := webresearch.ProviderStatus{
			Name:           label,
			Available:      !now.Before(state.cooldownUntil),
			CooldownUntil:  state.cooldownUntil,
			ConsecutiveErr: state.consecutive,
			LastError:      state.lastError,
		}
		statuses = append(statuses, status)
	}
	sort.Slice(statuses, func(i, j int) bool { return statuses[i].Name < statuses[j].Name })
	return statuses
}

func normalizeTier(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "cheap":
		return "cheap"
	case "max_fidelity", "max", "maxfidelity":
		return "max_fidelity"
	default:
		return "balanced"
	}
}

var _ webresearch.Researcher = (*DefaultResearcher)(nil)
