// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/webresearch"
	"github.com/spf13/cobra"
)

type webResearchDryRun struct {
	Enabled            bool                      `json:"enabled"`
	DryRun             bool                      `json:"dry_run"`
	Query              string                    `json:"query"`
	Tier               string                    `json:"tier"`
	Lang               string                    `json:"lang"`
	Country            string                    `json:"country"`
	Options            webResearchOptionsPreview `json:"options"`
	Context            webresearch.ContextPack   `json:"context_pack"`
	ProviderPriority   []string                  `json:"provider_priority"`
	FeatureFlagWarning string                    `json:"feature_flag_warning,omitempty"`
}

type webResearchOptionsPreview struct {
	UserAgent             string   `json:"user_agent"`
	CacheTTL              string   `json:"cache_ttl"`
	ProviderPriority      []string `json:"provider_priority"`
	MaxParallelFetches    int      `json:"max_parallel_fetches"`
	FreshnessDefault      string   `json:"freshness_default"`
	DefaultLang           string   `json:"default_lang"`
	DefaultCountry        string   `json:"default_country"`
	AllowRobotsBypass     bool     `json:"allow_robots_bypass"`
	MaxSnippetsPerRequest int      `json:"max_snippets_per_request"`
}

func newToolsCmd() *cobra.Command {
	toolsCmd := &cobra.Command{Use: "tools", Short: "Tooling helpers and experimental integrations"}
	toolsCmd.AddCommand(newWebResearchCmd())
	return toolsCmd
}

func newWebResearchCmd() *cobra.Command {
	var (
		query   string
		tier    string
		lang    string
		country string
		dryRun  bool
		jsonOut bool
	)
	cmd := &cobra.Command{
		Use:   "web-research",
		Short: "Preview the web research pipeline",
		Long:  "Return a dry-run preview of the upcoming web.research tool so env wiring and provider priority can be verified.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if !dryRun {
				return errors.New("web research pipeline is not yet active; re-run with --dry-run for a stub response")
			}
			opts := config.WebResearchOptions()
			enabled := config.WebResearchEnabled()
			output := assembleWebResearchDryRun(query, tier, lang, country, enabled, opts)
			if !jsonOut {
				printWebResearchPreview(cmd, output)
				return nil
			}
			enc := json.NewEncoder(cmd.OutOrStdout())
			enc.SetIndent("", "  ")
			return enc.Encode(output)
		},
	}
	cmd.Flags().StringVar(&query, "query", "", "query to preview (optional)")
	cmd.Flags().StringVar(&tier, "tier", "balanced", "quality tier hint (balanced|fresh|depth)")
	cmd.Flags().StringVar(&lang, "lang", "", "override language hint (e.g. en, de)")
	cmd.Flags().StringVar(&country, "country", "", "override country hint (e.g. US, DE)")
	cmd.Flags().BoolVar(&dryRun, "dry-run", true, "return a stub payload without contacting providers")
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit JSON instead of human-readable output")
	return cmd
}

func assembleWebResearchDryRun(query, tier, lang, country string, enabled bool, opts webresearch.Options) webResearchDryRun {
	trimmedQuery := strings.TrimSpace(query)
	if trimmedQuery == "" {
		trimmedQuery = "(no query supplied)"
	}
	tier = strings.TrimSpace(tier)
	if tier == "" {
		tier = "balanced"
	}
	lang = strings.TrimSpace(lang)
	country = strings.TrimSpace(country)
	priority := opts.ProviderPriority
	if len(priority) == 0 {
		priority = []string{"brave", "searxng"}
	}
	notes := map[string]string{
		"mode":    "dry-run",
		"tier":    tier,
		"lang":    lang,
		"country": country,
	}
	if !enabled {
		notes["feature_flag"] = "disabled"
	}
	context := webresearch.ContextPack{
		Query:       trimmedQuery,
		GeneratedAt: time.Now().UTC(),
		Provider:    priority[0],
		Notes:       notes,
		Snippets: []webresearch.Snippet{
			{
				Text:       "Dry-run placeholder snippet. Replace once providers are wired in Phase 1.",
				SourceURL:  "https://example.com/dry-run",
				Title:      "Dry-Run Placeholder",
				Score:      0,
				StartIndex: 0,
			},
		},
		Citations: []webresearch.Citation{
			{
				URL:      "https://example.com/dry-run",
				Title:    "Dry-Run Placeholder",
				SiteName: "example.com",
			},
		},
	}
	preview := webResearchDryRun{
		Enabled: enabled,
		DryRun:  true,
		Query:   trimmedQuery,
		Tier:    tier,
		Lang:    lang,
		Country: country,
		Options: webResearchOptionsPreview{
			UserAgent:             opts.UserAgent,
			CacheTTL:              opts.CacheTTL.String(),
			ProviderPriority:      priority,
			MaxParallelFetches:    opts.MaxParallelFetches,
			FreshnessDefault:      opts.FreshnessDefault,
			DefaultLang:           opts.DefaultLang,
			DefaultCountry:        opts.DefaultCountry,
			AllowRobotsBypass:     opts.AllowRobotsBypass,
			MaxSnippetsPerRequest: opts.MaxSnippetsPerRequest,
		},
		ProviderPriority: priority,
		Context:          context,
	}
	if !enabled {
		preview.FeatureFlagWarning = "WEB_RESEARCH_ENABLED=0; enable the flag to allow orchestrator usage."
	}
	return preview
}

func printWebResearchPreview(cmd *cobra.Command, out webResearchDryRun) {
	w := cmd.OutOrStdout()
	fmt.Fprintf(w, "Web research feature flag: %v\n", out.Enabled)
	if out.FeatureFlagWarning != "" {
		fmt.Fprintf(w, "Warning: %s\n", out.FeatureFlagWarning)
	}
	fmt.Fprintf(w, "Provider priority: %s\n", strings.Join(out.ProviderPriority, ", "))
	fmt.Fprintf(w, "Cache TTL: %s\n", out.Options.CacheTTL)
	fmt.Fprintf(w, "Max parallel fetches: %d\n", out.Options.MaxParallelFetches)
	fmt.Fprintf(w, "User-Agent: %s\n", out.Options.UserAgent)
	fmt.Fprintf(w, "Max snippets per request: %d\n", out.Options.MaxSnippetsPerRequest)
	fmt.Fprintf(w, "\nDry-run context pack for query %q (%s/%s, tier=%s):\n", out.Query, out.Lang, out.Country, out.Tier)
	for i, sn := range out.Context.Snippets {
		fmt.Fprintf(w, "  [%d] %s\n", i+1, sn.Text)
		fmt.Fprintf(w, "      Source: %s\n", sn.SourceURL)
	}
}
