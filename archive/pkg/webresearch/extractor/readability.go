// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package extractor

import (
	"bytes"
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/go-shiori/go-readability"
	"github.com/mfahsold/fluxibri_core/pkg/webresearch"
	"golang.org/x/net/html"
)

// ReadabilityExtractor wraps go-readability to normalise HTML pages.
type ReadabilityExtractor struct{}

// Extract implements webresearch.Extractor.
func (ReadabilityExtractor) Extract(ctx context.Context, rawHTML []byte, baseURL string) (webresearch.Document, error) {
	reader := bytes.NewReader(rawHTML)

	var parsedURL *url.URL
	if trimmed := strings.TrimSpace(baseURL); trimmed != "" {
		if u, err := url.Parse(trimmed); err == nil {
			parsedURL = u
		}
	}

	article, err := readability.FromReader(reader, parsedURL)
	if err != nil {
		return webresearch.Document{}, err
	}

	meta := extractMetaTags(rawHTML)
	canonical := firstNonEmpty(meta["canonical"], baseURL)
	doc := webresearch.Document{
		URL:       baseURL,
		Canonical: canonical,
		Title:     strings.TrimSpace(article.Title),
		Authors:   splitAuthors(article.Byline),
		Excerpt:   strings.TrimSpace(article.Excerpt),
		Content:   strings.TrimSpace(article.TextContent),
		Lang:      strings.TrimSpace(article.Language),
		SiteName:  strings.TrimSpace(article.SiteName),
		TopImage:  strings.TrimSpace(article.Image),
		Meta:      meta,
	}
	if doc.Title == "" {
		doc.Title = strings.TrimSpace(meta["title"])
	}
	if doc.SiteName == "" {
		doc.SiteName = strings.TrimSpace(meta["og:site_name"])
	}
	if doc.TopImage == "" {
		doc.TopImage = strings.TrimSpace(meta["og:image"])
	}
	if article.PublishedTime != nil {
		t := *article.PublishedTime
		doc.PublishedAt = &t
	} else if ts := firstNonEmpty(meta["article:published_time"], meta["datepublished"], meta["pubdate"], meta["date"]); ts != "" {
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
	return time.Time{}, fmt.Errorf("webresearch: unable to parse timestamp %q", v)
}

func extractMetaTags(rawHTML []byte) map[string]string {
	root, err := html.Parse(bytes.NewReader(rawHTML))
	if err != nil {
		return nil
	}
	meta := make(map[string]string)
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			switch strings.ToLower(n.Data) {
			case "meta":
				var key, value string
				for _, attr := range n.Attr {
					switch strings.ToLower(attr.Key) {
					case "name", "property", "http-equiv":
						if key == "" {
							key = strings.ToLower(strings.TrimSpace(attr.Val))
						}
					case "content":
						value = strings.TrimSpace(attr.Val)
					case "charset":
						key = "charset"
						value = strings.TrimSpace(attr.Val)
					}
				}
				if key != "" && value != "" {
					meta[key] = value
				}
			case "link":
				var rel, href string
				for _, attr := range n.Attr {
					switch strings.ToLower(attr.Key) {
					case "rel":
						rel = strings.ToLower(strings.TrimSpace(attr.Val))
					case "href":
						href = strings.TrimSpace(attr.Val)
					}
				}
				if rel == "canonical" && href != "" {
					meta["canonical"] = href
				}
			}
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(root)
	if len(meta) == 0 {
		return nil
	}
	return meta
}

var _ webresearch.Extractor = ReadabilityExtractor{}
