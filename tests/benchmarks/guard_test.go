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
	dir := os.Getenv("WARP_BENCH_RESULTS")
	if dir == "" {
		t.Skip("WARP_BENCH_RESULTS not set; skipping benchmark regression guard")
	}
	newPath := dir
	if info, err := os.Stat(dir); err == nil && info.IsDir() {
		newPath = filepath.Join(dir, "warp_query_results.csv")
	}
	basePath := filepath.Join("docs", "technical", "benchmarks", "warp_query_results.csv")

	baseline, err := parseBenchmarks(basePath)
	if err != nil {
		t.Fatalf("parse baseline: %v", err)
	}
	current, err := parseBenchmarks(newPath)
	if err != nil {
		t.Fatalf("parse results: %v", err)
	}
	if len(current) == 0 {
		t.Fatalf("no benchmark rows found in %s", newPath)
	}

	for config, cur := range current {
		base, ok := lookupResult(baseline, config)
		if !ok {
			t.Logf("config %q missing in baseline; skipping comparison", config)
			continue
		}
		latencyThreshold := base.QueryP95 * (1 + maxLatencyRegression)
		if cur.QueryP95 > latencyThreshold {
			t.Fatalf("latency regression for %s: baseline %.2fµs, current %.2fµs (max allowed %.2fµs)", config, base.QueryP95, cur.QueryP95, latencyThreshold)
		}
		if cur.Energy > base.Energy*(1+maxEnergyRegression) {
			t.Fatalf("energy regression for %s: baseline %.3fmJ, current %.3fmJ", config, base.Energy, cur.Energy)
		}
		recallFloor := base.Recall10 * (1 - maxRecallDrop)
		if recallFloor < minRecallFloor {
			recallFloor = minRecallFloor
		}
		if cur.Recall10 < recallFloor {
			t.Fatalf("recall regression for %s: baseline %.2f%%, current %.2f%% (min acceptable %.2f%%)", config, base.Recall10, cur.Recall10, recallFloor)
		}
	}
}
