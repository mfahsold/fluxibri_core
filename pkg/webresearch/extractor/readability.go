// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package extractor

import (
    "bytes"
    "context"
    "strings"
    "time"

    "github.com/go-shiori/go-readability"
    "github.com/mfahsold/fluxibri_core/pkg/webresearch"
)

// ReadabilityExtractor wraps go-readability to normalise HTML pages.
type ReadabilityExtractor struct{}

// Extract implements webresearch.Extractor.
func (ReadabilityExtractor) Extract(ctx context.Context, rawHTML []byte, baseURL string) (webresearch.Document, error) {
    reader := bytes.NewReader(rawHTML)
    article, err := readability.FromReader(reader, baseURL)
    if err != nil {
        return webresearch.Document{}, err
    }
    doc := webresearch.Document{
        URL:       baseURL,
        Canonical: firstNonEmpty(article.Meta["og:url"], article.Meta["canonical"], article.Meta["twitter:url"], baseURL),
        Title:     firstNonEmpty(article.Title, article.Meta["og:title"], article.Meta["twitter:title"]),
        Authors:   splitAuthors(article.Byline),
        Excerpt:   article.Excerpt,
        Content:   article.TextContent,
        Lang:      firstNonEmpty(article.Meta["lang"], article.Meta["og:locale"], article.Language),
        SiteName:  firstNonEmpty(article.SiteName, article.Meta["og:site_name"]),
        TopImage:  article.Meta["og:image"],
        Meta:      article.Meta,
    }
    if doc.Title == "" {
        doc.Title = article.Meta["title"]
    }
    if ts := firstNonEmpty(article.Meta["article:published_time"], article.Meta["og:published_time"], article.Meta["pubdate"], article.Meta["datePublished"], article.Meta["date"], article.Meta["published_time"]); ts != "" {
        if parsed, err := parseTimestamp(ts); err == nil {
            doc.PublishedAt = &parsed
        }
    }
    return doc, nil
}

func splitAuthors(byline string) []string {
    if strings.TrimSpace(byline) == "" {
        return nil
    }
    pieces := strings.FieldsFunc(byline, func(r rune) bool { return r == ',' || r == ';' || r == '|' })
    out := make([]string, 0, len(pieces))
    for _, p := range pieces {
        name := strings.TrimSpace(p)
        if name != "" {
            out = append(out, name)
        }
    }
    return out
}

func firstNonEmpty(values ...string) string {
    for _, v := range values {
        if strings.TrimSpace(v) != "" {
            return strings.TrimSpace(v)
        }
    }
    return ""
}

func parseTimestamp(v string) (time.Time, error) {
    if strings.HasSuffix(v, "Z") && strings.Count(v, ":") > 1 && !strings.Contains(v, "+") {
        if t, err := time.Parse(time.RFC3339, v); err == nil {
            return t, nil
        }
    }
    layouts := []string{
        time.RFC3339,
        "2006-01-02T15:04:05-0700",
        "2006-01-02 15:04:05 MST",
        time.RFC1123Z,
        time.RFC1123,
        "Mon, 02 Jan 2006 15:04:05 -0700",
        "2006-01-02",
    }
    trimmed := strings.TrimSpace(v)
    for _, layout := range layouts {
        if t, err := time.Parse(layout, trimmed); err == nil {
            return t, nil
        }
    }
    return time.Time{}, time.ErrFormat
}

var _ webresearch.Extractor = ReadabilityExtractor{}
