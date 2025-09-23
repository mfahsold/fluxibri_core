// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package voice

import (
	"context"
)

// Corrector refines a transcription result before it is returned to callers.
type Corrector interface {
	Correct(ctx context.Context, job Job, result Result) (Result, error)
}

// CorrectorFunc allows plain functions to satisfy the Corrector interface.
type CorrectorFunc func(context.Context, Job, Result) (Result, error)

// Correct invokes the wrapped function.
func (fn CorrectorFunc) Correct(ctx context.Context, job Job, result Result) (Result, error) {
	return fn(ctx, job, result)
}

// NoopCorrector returns the transcription unchanged.
type NoopCorrector struct{}

// Correct leaves the result untouched.
func (NoopCorrector) Correct(_ context.Context, _ Job, result Result) (Result, error) {
	return result, nil
}
