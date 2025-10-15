// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package tests

import (
	"reflect"
	"testing"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

// AssertEqual provides a thin wrapper over reflect.DeepEqual so tests can avoid
// repeating boilerplate comparison code. Prefer the more specific helpers in
// the testutil package when available.
func AssertEqual(t *testing.T, got, want any, msg string) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%s: got %#v want %#v", msg, got, want)
	}
}

// AssertNoError aborts the test immediately when err is non-nil.
func AssertNoError(t *testing.T, err error, msg string) {
	t.Helper()
	if err != nil {
		testutil.AssertNoError(t, err, msg)
	}
}

// AssertTrue fails the test when condition is false.
func AssertTrue(t *testing.T, condition bool, msg string, args ...any) {
	t.Helper()
	if !condition {
		params := append([]any{msg}, args...)
		testutil.AssertTrue(t, condition, params...)
	}
}
