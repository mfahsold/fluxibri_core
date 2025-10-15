// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !cgo

package simpleworker

import (
	"context"
	"errors"
	"log"

	llmservice "github.com/mfahsold/fluxibri_core/pkg/llm_service"
	"github.com/mfahsold/fluxibri_core/pkg/lora"
	"google.golang.org/grpc/credentials"
)

// Options configures a simple llama worker.
type Options struct {
    Name         string
    ModelEnv     string
    AltModelEnv  string
    QueueEnv     string
    DefaultQueue string
    Creds        credentials.TransportCredentials
    Tier         string
    Models       []string
    WarmCache    bool
    Backends     []string
    EnableStreaming bool
}

// WaitClient is a no-op when CGO is disabled. It exists so the CLI builds even
// when the native llama.cpp bindings are missing.
func WaitClient() {}

// SendRequest is a no-op when CGO is disabled.
func SendRequest(string, string, int) {}

// Run returns an error when CGO is disabled.
func Run(context.Context, Options, chan<- struct{}) error {
	return errors.New("simpleworker requires cgo")
}

// Fatalf is a stub logging function using the standard logger.
var Fatalf = func(format string, args ...interface{}) {
	log.Fatalf(format, args...)
}

// LlamaNew is undefined without CGO and only provided to satisfy compile-time
// references when building without the native backend.
var LlamaNew = func(string, ...interface{}) (interface{}, error) {
	return nil, errors.New("simpleworker requires cgo")
}

// ServiceNew mirrors the CGO version so tests can inject a stub.
var ServiceNew = llmservice.NewFromEnv

// metaMix mirrors the CGO version so tests can inject a stub.
var metaMix = func(base lora.Adapter, adapters []lora.Adapter, weights []float32) (lora.Adapter, error) {
	return lora.MetaMix(base, adapters, weights), nil
}
