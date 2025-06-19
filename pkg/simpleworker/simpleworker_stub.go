//go:build !cgo

package simpleworker

import (
	"context"
	"errors"
	"log"
)

// Options configures a simple llama worker.
type Options struct {
	Name         string
	ModelEnv     string
	AltModelEnv  string
	QueueEnv     string
	DefaultQueue string
}

// WaitClient is a no-op when cgo is disabled.
func WaitClient() {}

// SendRequest is a no-op when cgo is disabled.
func SendRequest(string, string, int) {}

// Run returns an error when cgo is disabled.
func Run(context.Context, Options) error { return errors.New("simpleworker requires cgo") }

// Fatalf is a stub logging function.
var Fatalf = log.Fatalf

// LlamaNew is undefined without cgo.
var LlamaNew = func(string, ...interface{}) (interface{}, error) {
	return nil, errors.New("simpleworker requires cgo")
}
