// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	builderpkg "github.com/mfahsold/fluxibri_core/pkg/builder"
	cfgpkg "github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/workspace"
	"github.com/spf13/cobra"
)

func runBuild(builderName, platform string, registry bool, verbose bool) (err error) {
	start := time.Now()
	logger, logErr := workspace.NewOperationLoggerWithTime("cli", "build", start)
	if logErr != nil {
		fmt.Fprintf(os.Stderr, "⚠️  build log disabled: %v\n", logErr)
	}
	logger.WriteHeader("fluxibri build", versionString())
	platform = normalizeStackPlatforms(platform)
	logger.LogJSON(map[string]any{
		"type":     "cli_build_start",
		"ts":       logger.StartedAt().Format(time.RFC3339Nano),
		"builder":  builderName,
		"platform": platform,
		"registry": registry,
		"verbose":  verbose,
		"version":  versionString(),
	})
	if path := logger.Path(); path != "" {
		logger.Errorf("Log file: %s\n", path)
	}
	defer func() {
		logger.LogJSON(map[string]any{
			"type":  "cli_build_exit",
			"ts":    time.Now().Format(time.RFC3339Nano),
			"ok":    err == nil,
			"error": errorString(err),
		})
		_ = logger.Close()
	}()

	err = withBuilderWriters(logger.Stdout(), logger.Stderr(), func() error {
		return builderpkg.Build(builderName, platform, registry, verbose)
	})
	return err
}

func withBuilderWriters(out, err io.Writer, fn func() error) error {
	prevOut, prevErr := builderpkg.Stdout, builderpkg.Stderr
	builderpkg.Stdout, builderpkg.Stderr = out, err
	defer func() {
		builderpkg.Stdout, builderpkg.Stderr = prevOut, prevErr
	}()
	return fn()
}

func buildCmd() *cobra.Command {
	var builderName string
	var platform string
	var noRegistry bool
	var verbose bool
	cmd := &cobra.Command{
		Use:   "build",
		Short: "Build container images",
		RunE: func(c *cobra.Command, args []string) error {
			return runBuild(builderName, platform, !noRegistry, verbose)
		},
	}
	cmd.Flags().StringVar(&builderName, "builder", "llmbuilder", "buildx builder name")
	cmd.Flags().StringVarP(&platform, "platform", "p", hostStackPlatform(), "target platform (host platform is always included)")
	cmd.Flags().BoolVar(&noRegistry, "no-registry", false, "skip starting local registry")
	cmd.Flags().BoolVarP(&verbose, "verbose", "v", false, "verbose output")

	// Coordinator subcommands
	var coordAddr string
	var schedPlatform string
	var schedRegistry bool
	var schedVerbose bool
	defaultCoordAddr := cfgpkg.GetStringWithFallback("BUILD_COORDINATOR_ADDR", "http://localhost:8088")
	schedule := &cobra.Command{Use: "schedule", Short: "Schedule a build via the coordinator",
		RunE: func(cmd *cobra.Command, args []string) error {
			type req struct {
				Builder, Platform string
				Registry, Verbose bool
			}
			schedPlatform = normalizeStackPlatforms(schedPlatform)
			body, _ := json.Marshal(req{Builder: builderName, Platform: schedPlatform, Registry: schedRegistry, Verbose: schedVerbose})
			if coordAddr == "" {
				coordAddr = "http://localhost:8088"
			}
			url := strings.TrimRight(coordAddr, "/") + "/v1/jobs"
			httpReq, _ := http.NewRequest(http.MethodPost, url, bytes.NewReader(body))
			httpReq.Header.Set("Content-Type", "application/json")
			resp, err := http.DefaultClient.Do(httpReq)
			if err != nil {
				return err
			}
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				b, _ := io.ReadAll(resp.Body)
				return fmt.Errorf("schedule: %s", strings.TrimSpace(string(b)))
			}
			var out map[string]any
			if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
				return err
			}
			id, _ := out["id"].(string)
			fmt.Println(id)
			return nil
		}}
	schedule.Flags().StringVar(&coordAddr, "addr", defaultCoordAddr, "coordinator address (http)")
	schedule.Flags().StringVarP(&builderName, "builder", "b", "llmbuilder", "builder name on coordinator")
	schedule.Flags().StringVarP(&schedPlatform, "platform", "p", hostStackPlatform(), "comma-separated platforms (host platform is always included)")
	schedule.Flags().BoolVar(&schedRegistry, "registry", true, "use registry for build")
	schedule.Flags().BoolVarP(&schedVerbose, "verbose", "v", false, "verbose output on coordinator")
	cmd.AddCommand(schedule)

	var statusID string
	status := &cobra.Command{Use: "status", Short: "Query build status from coordinator",
		RunE: func(cmd *cobra.Command, args []string) error {
			if statusID == "" {
				return fmt.Errorf("--id required")
			}
			if coordAddr == "" {
				coordAddr = "http://localhost:8088"
			}
			url := fmt.Sprintf("%s/v1/status?id=%s", strings.TrimRight(coordAddr, "/"), statusID)
			resp, err := http.Get(url)
			if err != nil {
				return err
			}
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				b, _ := io.ReadAll(resp.Body)
				return fmt.Errorf("status: %s", strings.TrimSpace(string(b)))
			}
			var out map[string]any
			if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
				return err
			}
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			return enc.Encode(out)
		}}
	status.Flags().StringVar(&coordAddr, "addr", defaultCoordAddr, "coordinator address (http)")
	status.Flags().StringVar(&statusID, "id", "", "build job id")
	cmd.AddCommand(status)
	return cmd
}
