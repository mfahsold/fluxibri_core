// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !onnx
// +build !onnx

package vad

import "fmt"

// NewSilero returns an error when ONNX support is not compiled in.
func NewSilero(cfg SileroConfig) (Detector, error) {
	return nil, fmt.Errorf("silero vad not supported in this build (enable cgo+onnx)")
}
