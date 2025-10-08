// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package orchestrator

import (
	"encoding/json"
	"testing"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

func TestPromptTunerSelectExploresVariants(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Prompt Tuner")
	cleanRedisForTest(t, "prompt:*")
	tuner := newPromptTuner(testRedisClient)
	tuner.epsilon = 0
	logger.SectionEnd("Setup Prompt Tuner")

	logger.SectionStart("First Selection - Default Variant")
	v1 := tuner.Select("chat")
	testutil.AssertEqual(t, v1.Name, "default", "first selection should be default variant")
	logger.SectionEnd("First Selection - Default Variant")

	logger.SectionStart("Record First Result")
	tuner.Record("chat", v1.Name, promptFeedback{Docs: 2})
	logger.Metric("first_docs", 2, "count")
	logger.SectionEnd("Record First Result")

	logger.SectionStart("Second Selection - CoT Variant")
	v2 := tuner.Select("chat")
	testutil.AssertEqual(t, v2.Name, "cot", "second selection should be cot variant")
	logger.SectionEnd("Second Selection - CoT Variant")

	logger.SectionStart("Record Second Result")
	tuner.Record("chat", v2.Name, promptFeedback{Docs: 3})
	logger.Metric("second_docs", 3, "count")
	logger.SectionEnd("Record Second Result")

	logger.SectionStart("Third Selection - Micro Focus Variant")
	v3 := tuner.Select("chat")
	testutil.AssertEqual(t, v3.Name, "micro_focus", "third selection should be micro_focus variant")
	logger.Success("Prompt tuner correctly explores all variants in sequence")
	logger.SectionEnd("Third Selection - Micro Focus Variant")
}

func TestPromptTunerPersistsStats(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Clean Redis State")
	cleanRedisForTest(t, "prompt:*")
	logger.SectionEnd("Setup Clean Redis State")

	logger.SectionStart("Create First Tuner and Record Stats")
	tuner := newPromptTuner(testRedisClient)
	tuner.epsilon = 0
	tuner.Record("chat", "cot", promptFeedback{Docs: 4, Tokens: 120})
	logger.Metric("recorded_docs", 4, "count")
	logger.Metric("recorded_tokens", 120, "count")
	logger.SectionEnd("Create First Tuner and Record Stats")

	logger.SectionStart("Verify Stats Persisted in Redis")
	key := scoreKey("chat", "cot")
	raw, err := testMiniredis.Get(key)
	testutil.AssertNoError(t, err, "stats should be persisted in redis")
	var stored promptStats
	testutil.AssertNoError(t, json.Unmarshal([]byte(raw), &stored), "stored stats should unmarshal")
	testutil.AssertEqual(t, stored.Trials, 1, "trials should be 1")
	testutil.AssertEqual(t, stored.TotalDocs, 4, "total docs should be 4")
	logger.SectionEnd("Verify Stats Persisted in Redis")

	logger.SectionStart("Create Second Tuner and Verify Loading")
	tuner2 := newPromptTuner(testRedisClient)
	tuner2.epsilon = 0
	stats := tuner2.stats[key]
	testutil.AssertNotNil(t, stats, "stats should be loaded from redis")
	testutil.AssertEqual(t, stats.Trials, stored.Trials, "loaded trials should match stored")
	logger.Success("Prompt tuner statistics correctly persist and load from Redis")
	logger.SectionEnd("Create Second Tuner and Verify Loading")
}

func TestPromptTunerSelectChoosesBestScore(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Setup Clean Redis State")
	cleanRedisForTest(t, "prompt:*")
	logger.SectionEnd("Setup Clean Redis State")

	logger.SectionStart("Create Tuner and Setup Test Stats")
	tuner := newPromptTuner(testRedisClient)
	tuner.epsilon = 0
	role := "chat"
	ensureStats(tuner.stats, role, tuner.variants)
	tuner.stats[scoreKey(role, "default")] = &promptStats{Trials: 10, TotalDocs: 10}
	tuner.stats[scoreKey(role, "cot")] = &promptStats{Trials: 8, TotalDocs: 32}
	tuner.stats[scoreKey(role, "micro_focus")] = &promptStats{Trials: 9, TotalDocs: 9}
	logger.Metric("default_score", 1.0, "ratio")     // 10/10 = 1.0
	logger.Metric("cot_score", 4.0, "ratio")         // 32/8 = 4.0
	logger.Metric("micro_focus_score", 1.0, "ratio") // 9/9 = 1.0
	logger.SectionEnd("Create Tuner and Setup Test Stats")

	logger.SectionStart("Select Best Performing Variant")
	pick := tuner.Select(role)
	testutil.AssertEqual(t, pick.Name, "cot", "should select variant with highest score (cot)")
	logger.Success("Prompt tuner correctly selects highest scoring variant")
	logger.SectionEnd("Select Best Performing Variant")
}
