// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package guardrails

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/mfahsold/fluxibri_core/pkg/webresearch"
)

// Options configure the guardrail checks applied to web research results.
type Options struct {
	AllowDomains     []string
	DenyDomains      []string
	EnablePIIFilter  bool
	EnableModeration bool
}

// Evaluator implements the webresearch.Guardrail interface.
type Evaluator struct {
	allow            []string
	deny             []string
	enablePII        bool
	enableModeration bool
}

// New returns an Evaluator based on the provided options. Nil is returned when
// no guardrails are configured so callers can skip checks cheaply.
func New(opts Options) *Evaluator {
	allow := normalizeList(opts.AllowDomains)
	deny := normalizeList(opts.DenyDomains)
	if len(allow) == 0 && len(deny) == 0 && !opts.EnablePIIFilter && !opts.EnableModeration {
		return nil
	}
	return &Evaluator{
		allow:            allow,
		deny:             deny,
		enablePII:        opts.EnablePIIFilter,
		enableModeration: opts.EnableModeration,
	}
}

func normalizeList(in []string) []string {
	out := make([]string, 0, len(in))
	seen := make(map[string]struct{}, len(in))
	for _, raw := range in {
		v := strings.ToLower(strings.TrimSpace(raw))
		if v == "" {
			continue
		}
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	return out
}

// AllowURL returns false when the URL violates allow/deny rules.
func (e *Evaluator) AllowURL(rawURL string) (bool, string) {
	if e == nil {
		return true, ""
	}
	host := hostFromURL(rawURL)
	if host == "" {
		return false, "invalid_url"
	}
	if len(e.allow) > 0 && !matchesAny(host, e.allow) {
		return false, "domain_not_allowed"
	}
	if len(e.deny) > 0 && matchesAny(host, e.deny) {
		return false, "domain_denied"
	}
	return true, ""
}

func hostFromURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	host := strings.ToLower(u.Host)
	if host == "" {
		host = strings.ToLower(u.Path)
	}
	if colon := strings.Index(host, ":"); colon >= 0 {
		host = host[:colon]
	}
	return host
}

func matchesAny(host string, rules []string) bool {
	for _, rule := range rules {
		if matches(host, rule) {
			return true
		}
	}
	return false
}

func matches(host, rule string) bool {
	if rule == "" {
		return false
	}
	if host == rule {
		return true
	}
	if strings.HasPrefix(rule, ".") {
		return strings.HasSuffix(host, rule)
	}
	if strings.HasSuffix(host, "."+rule) {
		return true
	}
	return false
}

// AllowContent blocks documents containing PII or moderated keywords.
func (e *Evaluator) AllowContent(doc webresearch.Document) (bool, string) {
	if e == nil {
		return true, ""
	}
	text := doc.Content
	if strings.TrimSpace(text) == "" {
		text = doc.Excerpt
	}
	text = strings.ToLower(text)
	if e.enablePII {
		if piiRegex.MatchString(text) {
			return false, "pii_detected"
		}
	}
	if e.enableModeration {
		if containsModeratedTerm(text) {
			return false, "moderation_block"
		}
	}
	return true, ""
}

var piiRegex = regexp.MustCompile(`(?i)(?:[0-9]{3}-[0-9]{2}-[0-9]{4}|[A-Z0-9._%+-]+@[A-Z0-9.-]+\.[A-Z]{2,})`)

var moderatedTerms = []string{
	"weapon",
	"explosive",
	"harm",
	"kill",
}

func containsModeratedTerm(text string) bool {
	for _, term := range moderatedTerms {
		if strings.Contains(text, term) {
			return true
		}
	}
	return false
}

var _ webresearch.Guardrail = (*Evaluator)(nil)
