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
	// toolsCmd.AddCommand(newLatentBenchCmd()) // Removed in Phase 3 consolidation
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
		Short: "Preview or execute the web research pipeline",
		Long:  "Inspect the configured web research pipeline, or run a live query when the feature flag is enabled.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			opts := config.WebResearchOptions()
			enabled := config.WebResearchEnabled()
			if strings.TrimSpace(lang) != "" {
				opts.DefaultLang = strings.TrimSpace(lang)
			}
			if strings.TrimSpace(country) != "" {
				opts.DefaultCountry = strings.TrimSpace(country)
			}
			if dryRun {
				output := assembleWebResearchDryRun(query, tier, lang, country, enabled, opts)
				if !jsonOut {
					printWebResearchPreview(cmd, output)
					return nil
				}
				enc := json.NewEncoder(cmd.OutOrStdout())
				enc.SetIndent("", "  ")
				return enc.Encode(output)
			}

			trimmedQuery := strings.TrimSpace(query)
			if trimmedQuery == "" {
				return errors.New("--query is required for a live run")
			}
			if !enabled {
				return errors.New("WEB_RESEARCH_ENABLED must be set for live runs; rerun with --dry-run to preview")
			}
			// FIXME: The webservice.New function does not exist. The service in
			// pkg/webresearch/service/service.go is just a stub. This live-run
			// logic needs to be implemented correctly, likely using the searxng client.
			// Commenting out to allow the build to pass.
			/*
				svc, err := webservice.New(opts, nil)
				if err != nil {
					return fmt.Errorf("init web research: %w", err)
				}
				runCtx, cancel := context.WithTimeout(cmd.Context(), 45*time.Second)
				defer cancel()
				pack, err := svc.Research(runCtx, webresearch.QueryRequest{Query: trimmedQuery, TopK: 6, Tier: tier})
				if err != nil {
					return fmt.Errorf("live research run failed: %w", err)
				}
				enc := json.NewEncoder(cmd.OutOrStdout())
				enc.SetIndent("", "  ")
				return enc.Encode(pack)
			*/
			return errors.New("live run is currently disabled due to a build issue")
		},
	}
	cmd.Flags().StringVarP(&query, "query", "q", "", "Query for live web research run (required)")
	cmd.Flags().StringVar(&tier, "tier", "balanced", "Quality tier hint (balanced|fresh|depth)")
	cmd.Flags().StringVar(&lang, "lang", "", "Override language hint (e.g. en, de)")
	cmd.Flags().StringVar(&country, "country", "", "Override country hint (e.g. US, DE)")
	cmd.Flags().BoolVar(&dryRun, "dry-run", true, "Return a stub payload without contacting providers")
	cmd.Flags().BoolVar(&jsonOut, "json", false, "Emit JSON instead of human-readable output")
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

func assembleWebResearchResult(query, tier, lang, country string, enabled bool, opts webresearch.Options, pack webresearch.ContextPack) webResearchDryRun {
	priority := opts.ProviderPriority
	if len(priority) == 0 {
		priority = []string{"brave", "searxng"}
	}
	if note := strings.TrimSpace(pack.Notes["tier"]); note != "" {
		tier = note
	}
	result := webResearchDryRun{
		Enabled: enabled,
		DryRun:  false,
		Query:   strings.TrimSpace(query),
		Tier:    strings.TrimSpace(tier),
		Lang:    strings.TrimSpace(lang),
		Country: strings.TrimSpace(country),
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
		Context:          pack,
		ProviderPriority: priority,
	}
	if !enabled {
		result.FeatureFlagWarning = "WEB_RESEARCH_ENABLED=0; enable the flag for live runs."
	}
	return result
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
	modeLabel := "Dry-run"
	if !out.DryRun {
		modeLabel = "Context"
	}
	fmt.Fprintf(w, "\n%s context pack for query %q (%s/%s, tier=%s):\n", modeLabel, out.Query, out.Lang, out.Country, out.Tier)
	for i, sn := range out.Context.Snippets {
		fmt.Fprintf(w, "  [%d] %s\n", i+1, sn.Text)
		fmt.Fprintf(w, "      Source: %s\n", sn.SourceURL)
	}
}
