//go:build integration

// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package benchmarks_test

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

type benchMetrics struct {
	Config   string
	QueryP95 float64
	Recall10 float64
	Energy   float64
	src      string
}

func parseBenchmarks(path string) (map[string]benchMetrics, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	r := csv.NewReader(file)
	r.FieldsPerRecord = -1
	header, err := r.Read()
	if err != nil {
		return nil, fmt.Errorf("read header: %w", err)
	}
	idx := map[string]int{}
	for i, col := range header {
		idx[col] = i
	}
	required := []string{"Configuration", "Query_p95_us", "Recall_at_10_pct", "Energy_mJ"}
	for _, key := range required {
		if _, ok := idx[key]; !ok {
			return nil, fmt.Errorf("column %q missing in %s", key, path)
		}
	}
	out := make(map[string]benchMetrics)
	for {
		record, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("read row: %w", err)
		}
		config := record[idx["Configuration"]]
		if config == "" {
			continue
		}
		parse := func(col string) float64 {
			val := record[idx[col]]
			f, ferr := strconv.ParseFloat(val, 64)
			if ferr != nil {
				return 0
			}
			return f
		}
		out[config] = benchMetrics{
			Config:   config,
			QueryP95: parse("Query_p95_us"),
			Recall10: parse("Recall_at_10_pct"),
			Energy:   parse("Energy_mJ"),
			src:      path,
		}
	}
	return out, nil
}

func lookupResult(base map[string]benchMetrics, key string) (benchMetrics, bool) {
	m, ok := base[key]
	return m, ok
}

// maximum allowed regression (fractional: 0.10 == 10%)
const (
	maxLatencyRegression = 0.10
	maxEnergyRegression  = 0.15
	maxRecallDrop        = 0.02
	minRecallFloor       = 90.0
)

func TestBenchmarkRegressionGuard(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Benchmark Environment")
	dir := os.Getenv("WARP_BENCH_RESULTS")
	if dir == "" {
		t.Skip("WARP_BENCH_RESULTS not set; skipping benchmark regression guard")
	}
	newPath := dir
	if info, err := os.Stat(dir); err == nil && info.IsDir() {
		newPath = filepath.Join(dir, "warp_query_results.csv")
	}
	basePath := filepath.Join("docs", "technical", "benchmarks", "warp_query_results.csv")
	logger.SectionEnd("Setup Benchmark Environment")

	logger.SectionStart("Parse Benchmark Data")
	baseline, err := parseBenchmarks(basePath)
	testutil.AssertNoError(t, err, "parse baseline benchmarks")

	current, err := parseBenchmarks(newPath)
	testutil.AssertNoError(t, err, "parse current benchmark results")

	testutil.AssertTrue(t, len(current) > 0, "no benchmark rows found in %s", newPath)
	logger.Metric("baseline_configs", float64(len(baseline)), "configs")
	logger.Metric("current_configs", float64(len(current)), "configs")
	logger.SectionEnd("Parse Benchmark Data")

	logger.SectionStart("Validate Regression Guards")
	regressions := 0
	for config, cur := range current {
		base, ok := lookupResult(baseline, config)
		if !ok {
			t.Logf("config %q missing in baseline; skipping comparison", config)
			continue
		}

		latencyThreshold := base.QueryP95 * (1 + maxLatencyRegression)
		if cur.QueryP95 > latencyThreshold {
			testutil.AssertTrue(t, false, "latency regression for %s: baseline %.2fµs, current %.2fµs (max allowed %.2fµs)", config, base.QueryP95, cur.QueryP95, latencyThreshold)
		}

		if cur.Energy > base.Energy*(1+maxEnergyRegression) {
			testutil.AssertTrue(t, false, "energy regression for %s: baseline %.3fmJ, current %.3fmJ", config, base.Energy, cur.Energy)
		}

		recallFloor := base.Recall10 * (1 - maxRecallDrop)
		if recallFloor < minRecallFloor {
			recallFloor = minRecallFloor
		}
		if cur.Recall10 < recallFloor {
			testutil.AssertTrue(t, false, "recall regression for %s: baseline %.2f%%, current %.2f%% (min acceptable %.2f%%)", config, base.Recall10, cur.Recall10, recallFloor)
		}

		regressions++
	}
	logger.Metric("configs_validated", float64(regressions), "configs")
	logger.Success("All benchmark regression guards passed")
	logger.SectionEnd("Validate Regression Guards")
}
