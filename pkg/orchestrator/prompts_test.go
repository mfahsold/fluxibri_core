// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package orchestrator

import (
	"testing"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

func TestAddPepTalk(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.Step("Testing pep talk prefix addition")

	logger.SectionStart("Test 1: With Pep Talk")
	got := AddPepTalk("hello", []string{"cheer"})
	testutil.AssertEqual(t, got, "cheer\nhello", "Pep talk should be prefixed to prompt")
	logger.Metric("pep_talk_added", "cheer", "content")
	logger.Success("Pep talk correctly prefixed")
	logger.SectionEnd("Test 1: With Pep Talk")

	logger.SectionStart("Test 2: Without Pep Talk (Nil)")
	result := AddPepTalk("world", nil)
	testutil.AssertEqual(t, result, "world", "Empty slice should keep prompt unchanged")
	logger.Success("Nil pep talk handled correctly")
	logger.SectionEnd("Test 2: Without Pep Talk (Nil)")
}

func TestWrapInFantasy(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.Step("Testing fantasy world wrapper")

	logger.SectionStart("Test 1: Format String Application")
	got := WrapInFantasy("In a land, %s", "quest")
	testutil.AssertEqual(t, got, "In a land, quest", "Format string should be applied")
	logger.Metric("fantasy_format", "In a land, %s", "template")
	logger.Success("Format string correctly applied")
	logger.SectionEnd("Test 1: Format String Application")

	logger.SectionStart("Test 2: Simple Prefix")
	got = WrapInFantasy("A dream", "run")
	testutil.AssertEqual(t, got, "A dream\nrun", "Simple prefix should be newline-separated")
	logger.Success("Simple prefix correctly applied")
	logger.SectionEnd("Test 2: Simple Prefix")
}

func TestPromptDecorators(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() {
		logger.Summary()
		perf.Report()
	}()

	logger.Step("Testing combined prompt decorators")

	d := PromptDecorators{PepTalk: "go", FantasyWorld: "dream"}
	logger.Metric("pep_talk", d.PepTalk, "decorator")
	logger.Metric("fantasy_world", d.FantasyWorld, "decorator")

	got := d.Apply("quest")
	testutil.AssertEqual(t, got, "dream\ngo\nquest", "Decorators should be applied in order: fantasy, pep, prompt")
	logger.Success("Combined decorators applied correctly: %q", got)
}
