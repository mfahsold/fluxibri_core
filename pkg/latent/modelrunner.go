// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package latent

import (
	"context"
	"errors"
)

// ModelRunner defines the interface used by worker_micro to execute latent
// refinement and decoding with an external runtime such as ONNX Runtime.
type ModelRunner interface {
	Refine(ctx context.Context, panel [][]float32) ([][]float32, error)
	Decode(ctx context.Context, latent [][]float32, question string) (string, float32, error)
	Close() error
}

// RunnerOptions configures ModelRunner loading.
type RunnerOptions struct {
	// RefineModelPath points at the ONNX model that accepts a panel and returns
	// refined latent vectors. Required when loading an ONNX-backed runner.
	RefineModelPath string
	// DecodeModelPath optionally points at a second ONNX model that consumes the
	// latent vectors (and optionally a question embedding) to produce a short
	// textual answer. When empty, the refine model is reused if compatible.
	DecodeModelPath string

	// PanelInputName is the tensor name used when feeding panel vectors to the
	// refine model. Defaults to "panel" when not specified.
	PanelInputName string
	// LatentOutputName is the tensor name that contains the refined latent
	// vectors. Defaults to "latent".
	LatentOutputName string

	// DecodeLatentInputName names the latent tensor fed into the decode model.
	DecodeLatentInputName string
	// DecodeQuestionInputName optionally names an auxiliary question tensor;
	// leave empty when the decode model does not expect the question.
	DecodeQuestionInputName string
	// DecodeOutputName is the tensor containing generated text or token logits.
	DecodeOutputName string

	// LatentSize and VectorDim are used to reshape float outputs when the model
	// does not attach shape metadata. Defaults to 32×256.
	LatentSize int
	VectorDim  int

	// Threads configures the ONNX intra-op thread count. Zero keeps the default.
	Threads int
	// Provider selects the preferred execution provider (cpu, cuda, tensorrt).
	Provider string
}

var (
	// ErrModelNotConfigured indicates that no latent model path was supplied in
	// RunnerOptions or the environment.
	ErrModelNotConfigured = errors.New("latent model path not configured")
	// ErrModelNotAvailable reports that the current build cannot load ONNX
	// models (typically because it was compiled without the `onnx` build tag).
	ErrModelNotAvailable = errors.New("onnx runtime support not available")
	// ErrDecodeUnavailable signals that the configured runner does not support
	// decode operations. Callers should fall back to PerceiverLite heuristics.
	ErrDecodeUnavailable = errors.New("latent decode not available for runner")
)

// LoadModelRunner attempts to create an ONNX-backed latent runner using the
// provided options. Builds without ONNX support return ErrModelNotAvailable.
func LoadModelRunner(opts RunnerOptions) (ModelRunner, error) {
	return loadModelRunnerInternal(opts)
}
