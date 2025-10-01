//go:build embed_grpc && onnx

// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"fmt"
	"os"
	"strings"

	llmservice "github.com/mfahsold/fluxibri_core/pkg/llm_service"
)

func newONNXProvider(modelFlag string) (*embedProvider, error) {
	path := strings.TrimSpace(modelFlag)
	if path == "" {
		path = strings.TrimSpace(os.Getenv("EMBED_ONNX_MODEL"))
	}
	if path == "" {
		path = strings.TrimSpace(os.Getenv("ONNX_MODEL_PATH"))
	}
	if path == "" {
		path = strings.TrimSpace(os.Getenv("SMALL_MODEL_PATH"))
	}
	if path == "" {
		return nil, fmt.Errorf("onnx model path not specified; set EMBED_ONNX_MODEL or ONNX_MODEL_PATH")
	}
	svc, err := llmservice.NewONNXService(path)
	if err != nil {
		return nil, fmt.Errorf("onnx init: %w", err)
	}
	return &embedProvider{
		fn:    svc.Embed,
		close: svc.Close,
	}, nil
}
