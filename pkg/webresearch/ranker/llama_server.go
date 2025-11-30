// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package ranker

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/webresearch"
)

// LlamaServerReranker calls the llama.cpp rerank endpoint and reorders documents
// using cross-encoder scores. On error it returns a non-nil error so callers can
// fall back to lexical ranking.
type LlamaServerReranker struct {
	Endpoint string
	Client   *http.Client
	Timeout  time.Duration
}

// Rerank implements webresearch.Reranker.
func (r LlamaServerReranker) Rerank(ctx context.Context, query string, docs []webresearch.Document, topN int) ([]webresearch.ScoredDocument, error) {
	endpoint := strings.TrimSpace(r.Endpoint)
	if endpoint == "" {
		return nil, fmt.Errorf("llama server reranker: endpoint missing")
	}
	endpoint = strings.TrimRight(endpoint, "/") + "/v1/rerank"

	if len(docs) == 0 {
		return nil, nil
	}

	type item struct {
		idx  int
		text string
		doc  webresearch.Document
	}
	items := make([]item, 0, len(docs))
	for i, d := range docs {
		content := strings.TrimSpace(d.Content)
		if content == "" {
			continue
		}
		items = append(items, item{idx: i, text: content, doc: d})
	}
	if len(items) == 0 {
		return nil, nil
	}

	documents := make([]string, len(items))
	for i, it := range items {
		documents[i] = it.text
	}
	payload := map[string]any{
		"query":     query,
		"documents": documents,
	}
	if topN > 0 {
		payload["top_n"] = topN
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	client := r.Client
	if client == nil {
		timeout := r.Timeout
		if timeout <= 0 {
			timeout = 3 * time.Second
		}
		client = &http.Client{Timeout: timeout}
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("llama server rerank: http %d", resp.StatusCode)
	}

	var out struct {
		Results []struct {
			Index          int     `json:"index"`
			RelevanceScore float64 `json:"relevance_score"`
		} `json:"results"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	if len(out.Results) == 0 {
		return nil, fmt.Errorf("llama server rerank: empty response")
	}

	scored := make([]webresearch.ScoredDocument, 0, len(out.Results))
	seen := make(map[int]struct{}, len(out.Results))
	for rank, res := range out.Results {
		if res.Index < 0 || res.Index >= len(items) {
			continue
		}
		if _, ok := seen[res.Index]; ok {
			continue
		}
		seen[res.Index] = struct{}{}
		scored = append(scored, webresearch.ScoredDocument{
			Doc:   items[res.Index].doc,
			Score: float32(res.RelevanceScore),
			Rank:  rank + 1,
		})
		if topN > 0 && len(scored) >= topN {
			break
		}
	}
	if len(scored) == 0 {
		return nil, fmt.Errorf("llama server rerank: no valid results")
	}
	return scored, nil
}

var _ webresearch.Reranker = LlamaServerReranker{}
