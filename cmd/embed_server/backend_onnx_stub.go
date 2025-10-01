//go:build embed_grpc && !onnx

// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

func newONNXProvider(string) (*embedProvider, error) {
	return nil, ErrONNXUnavailable
}
