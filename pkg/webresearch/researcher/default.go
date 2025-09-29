// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package researcher

import (
    "context"
    "strings"
    "time"

    "github.com/mfahsold/fluxibri_core/pkg/webresearch"
)

// DefaultResearcher orchestrates the search → fetch → extract → rank loop.
type DefaultResearcher struct {
    Providers            []webresearch.SearchProvider
    Fetcher              webresearch.Fetcher
    Extractor            webresearch.Extractor
    Ranker               webresearch.Ranker
    MaxFetchPerProvider  int
    MaxSnippets          int
    AllowRobotsBypass    bool
    SearchDefaults       webresearch.SearchOpts
}

// Research gathers context for the given query.
func (r *DefaultResearcher) Research(ctx context.Context, query string, topK int) (webresearch.ContextPack, error) {
    if topK <= 0 {
        topK = 6
    }
    maxFetch := r.MaxFetchPerProvider
    if maxFetch <= 0 {
        maxFetch = 12
    }
    rankedLimit := r.MaxSnippets
    if rankedLimit <= 0 {
        rankedLimit = topK
    }
    rankedLimit = min(rankedLimit, topK)

    var (
        combined []webresearch.Document
        providerUsed string
    )

    opts := r.SearchDefaults
    if opts.Count <= 0 {
        opts.Count = int32(maxFetch)
    }
    if opts.Count < int32(maxFetch) {
        opts.Count = int32(maxFetch)
    }

    for _, provider := range r.Providers {
        select {
        case <-ctx.Done():
            return webresearch.ContextPack{}, ctx.Err()
        default:
        }
        results, err := provider.Search(ctx, query, opts)
        if err != nil || len(results) == 0 {
            continue
        }
        providerUsed = strings.TrimSpace(results[0].Source)
        documents := r.fetchAndExtract(ctx, results, maxFetch)
        combined = append(combined, documents...)
        if len(combined) >= maxFetch {
            break
        }
    }

    if len(combined) == 0 {
        return webresearch.ContextPack{Query: query, GeneratedAt: time.Now().UTC(), Provider: providerUsed, Notes: map[string]string{"status": "no_results"}}, nil
    }

    ranked := r.Ranker.RankBM25(query, combined)
    if len(ranked) > rankedLimit {
        ranked = ranked[:rankedLimit]
    }

    snippets := make([]webresearch.Snippet, 0, len(ranked))
    citations := make([]webresearch.Citation, 0, len(ranked))
    for _, sd := range ranked {
        snippetText := sd.Doc.Excerpt
        if strings.TrimSpace(snippetText) == "" {
            snippetText = clip(sd.Doc.Content, 400)
        }
        snippets = append(snippets, webresearch.Snippet{
            Text:       snippetText,
            SourceURL:  firstNonEmpty(sd.Doc.Canonical, sd.Doc.URL),
            Title:      sd.Doc.Title,
            Score:      sd.Score,
            StartIndex: 0,
        })
        citations = append(citations, webresearch.Citation{
            URL:         firstNonEmpty(sd.Doc.Canonical, sd.Doc.URL),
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
        },
    }
    if r.AllowRobotsBypass {
        pack.Notes["robots_bypass"] = "true"
    }
    return pack, nil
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

func (r *DefaultResearcher) fetchAndExtract(ctx context.Context, results []webresearch.SearchResult, limit int) []webresearch.Document {
    docs := make([]webresearch.Document, 0, limit)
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
        if r.Fetcher == nil || r.Extractor == nil {
            continue
        }
        body, finalURL, _, err := r.Fetcher.Fetch(ctx, res.URL)
        if err != nil {
            continue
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
        docs = append(docs, doc)
        seen[canonical] = struct{}{}
    }
    return docs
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

func min(a, b int) int {
    if a < b {
        return a
    }
    return b
}

var _ webresearch.WebResearcher = (*DefaultResearcher)(nil)
