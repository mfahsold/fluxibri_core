// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !onnx || !cgo

package latent

// loadModelRunner returns ErrModelNotAvailable when the binary is compiled
// without ONNX runtime support.
func loadModelRunnerInternal(RunnerOptions) (ModelRunner, error) {
	return nil, ErrModelNotAvailable
}
