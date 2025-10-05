// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package orchestrator

import (
	"net/url"
	"os"
	"strings"

	"github.com/mfahsold/fluxibri_core/pkg/metrics"
	pb "github.com/mfahsold/fluxibri_core/proto/fluxibri/orchestrator"
	"github.com/spf13/viper"
)

type GuardrailPolicy struct {
	allow     map[string]struct{}
	deny      map[string]struct{}
	evalHooks bool
}

func newGuardrailPolicyFromEnv() *GuardrailPolicy {
	allow := parseDomainList("TOOL_ALLOWLIST")
	deny := parseDomainList("TOOL_DENYLIST")
	evalHooks := envBoolLocal("GUARDRAIL_EVAL_HOOKS", false)
	if len(allow) == 0 && len(deny) == 0 && !evalHooks {
		return nil
	}
	return &GuardrailPolicy{allow: allow, deny: deny, evalHooks: evalHooks}
}

func parseDomainList(key string) map[string]struct{} {
	raw := strings.TrimSpace(viper.GetString(key))
	if raw == "" {
		raw = strings.TrimSpace(os.Getenv(key))
	}
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make(map[string]struct{}, len(parts))
	for _, part := range parts {
		host := strings.TrimSpace(strings.ToLower(part))
		if host == "" {
			continue
		}
		host = strings.TrimPrefix(host, "http://")
		host = strings.TrimPrefix(host, "https://")
		host = strings.Trim(host, "/")
		if host != "" {
			out[host] = struct{}{}
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func (g *GuardrailPolicy) NeedsEvaluation() bool {
	return g != nil && g.evalHooks
}

func (g *GuardrailPolicy) RecordViolation(reason string) {
	if g == nil {
		return
	}
	metrics.GuardrailViolations.WithLabelValues(strings.TrimSpace(reason)).Inc()
}

func (g *GuardrailPolicy) CheckDocument(doc *pb.Document) (bool, string) {
	if g == nil || doc == nil {
		return true, ""
	}
	domain := extractDomain(doc.GetDocId())
	if domain == "" {
		domain = extractDomain(doc.GetMetadata())
	}
	domain = strings.TrimSpace(strings.ToLower(domain))
	if domain != "" {
		if _, blocked := g.deny[domain]; blocked {
			return false, "denylist:" + domain
		}
		if len(g.allow) > 0 {
			if _, ok := g.allow[domain]; !ok {
				return false, "not-allowlisted:" + domain
			}
		}
	} else if len(g.allow) > 0 {
		return false, "missing-domain"
	}
	return true, ""
}

func extractDomain(raw string) string {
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
	host = strings.Trim(host, ".")
	return host
}
