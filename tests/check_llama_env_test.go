// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package tests

import (
	"context"
	"testing"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

func TestCheckLlamaEnv(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Require Llama Environment")
	RequireLlamaEnv(t)
	logger.SectionEnd("Require Llama Environment")

	logger.SectionStart("Check Llama Environment Configuration")
	testutil.AssertNoError(t, config.CheckLlamaEnv(context.Background()), "llama environment check should succeed")
	logger.Success("Llama environment configuration is valid")
	logger.SectionEnd("Check Llama Environment Configuration")
}
