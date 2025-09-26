// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"strings"

	"github.com/blevesearch/bleve/v2"
	"github.com/mfahsold/fluxibri_core/pkg/docs"
	"github.com/mfahsold/fluxibri_core/pkg/docsdata"
	"github.com/mfahsold/fluxibri_core/pkg/envutil"
)

// DocService provides documentation navigation and search to the frontend.
type DocService struct {
	nav       string
	docs      map[string]docs.Doc
	first     string
	idx       bleve.Index
	searchMap map[string]docs.SearchEntry
}

// NewDocService loads the embedded documentation index and search data.
func NewDocService() (*DocService, error) {
	nav, docsMap, first, err := docs.LoadContentBytes(docsdata.DocsIndexJSON, docsdata.NavOrderYAML)
	if err != nil {
		return nil, err
	}
	entries, err := docs.LoadSearchBytes(docsdata.SearchIndexJSON)
	if err != nil {
		return nil, err
	}
	mapping := bleve.NewIndexMapping()
	idx, err := bleve.NewMemOnly(mapping)
	if err != nil {
		return nil, err
	}
	searchMap := make(map[string]docs.SearchEntry, len(entries))
	for _, e := range entries {
		_ = idx.Index(e.Slug, e)
		searchMap[e.Slug] = e
	}
	return &DocService{
		nav:       nav,
		docs:      docsMap,
		first:     first,
		idx:       idx,
		searchMap: searchMap,
	}, nil
}

// GetNav returns the navigation HTML for the sidebar.
func (d *DocService) GetNav() string { return d.nav }

// FirstDoc returns the slug of the first document.
func (d *DocService) FirstDoc() string { return d.first }

// GetDoc fetches the HTML for a single document identified by slug.
func (d *DocService) GetDoc(slug string) docs.Doc {
	if doc, ok := d.docs[slug]; ok {
		return doc
	}
	return docs.Doc{}
}

// Search looks up documents matching the query.
func (d *DocService) Search(q string) []docs.SearchEntry {
	q = strings.TrimSpace(q)
	if q == "" {
		return nil
	}
	query := bleve.NewMatchQuery(strings.ToLower(q))
	req := bleve.NewSearchRequest(query)
	req.Size = 20
	res, err := d.idx.Search(req)
	if err != nil {
		return nil
	}
	out := make([]docs.SearchEntry, 0, len(res.Hits))
	for _, hit := range res.Hits {
		if e, ok := d.searchMap[hit.ID]; ok {
			out = append(out, e)
		}
	}
	return out
}

// GrafanaURL returns the URL used by the monitor tab.
func (d *DocService) GrafanaURL() string {
	return envutil.Get("GRAFANA_URL", "http://localhost:3000")
}
