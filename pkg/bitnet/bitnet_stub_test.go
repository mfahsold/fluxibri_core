// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !bitnet

package bitnet

import (
	"testing"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

// With the native BitNet backend disabled (no -tags=bitnet), the stub should
// report ErrUnavailable from all entry points.
func TestStubUnavailable(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	logger.SectionStart("Test BitNet Init Without Backend")
	ctx, err := Init("/does/not/matter")
	testutil.AssertError(t, err, "expected error from Init without BitNet backend")
	testutil.AssertEqual(t, err, ErrUnavailable, "expected ErrUnavailable from Init")
	testutil.AssertNil(t, ctx, "expected nil context from Init")
	logger.SectionEnd("Test BitNet Init Without Backend")

	logger.SectionStart("Test BitNet Generate Without Backend")
	var c Context
	err = c.Generate("prompt", func(string) bool { return true })
	testutil.AssertEqual(t, err, ErrUnavailable, "expected ErrUnavailable from Generate")
	logger.SectionEnd("Test BitNet Generate Without Backend")

	logger.SectionStart("Test BitNet Close")
	// Close should be a no-op
	c.Close()
	logger.Success("BitNet stub correctly returns ErrUnavailable for all operations")
	logger.SectionEnd("Test BitNet Close")
}
