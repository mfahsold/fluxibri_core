//go:build warp_core

package retriever

import (
	"github.com/mfahsold/llm_local/pkg/logging"
	pb "github.com/mfahsold/llm_local/proto/fluxibri/orchestrator"
)

// warpBackend will eventually wrap the warpstore engine.
type warpBackend struct{}

// newWarpBackend returns nil until the warp-core implementation lands.
func newWarpBackend() Backend {
	logging.Logger.Sugar().Warn("warp backend stub active")
	return nil
}

// Search is currently unimplemented.
func (b *warpBackend) Search(query string, topK int) ([]*pb.Document, error) {
	return nil, nil
}
