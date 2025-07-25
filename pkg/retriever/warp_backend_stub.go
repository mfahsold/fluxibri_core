//go:build !warp_core

package retriever

// newWarpBackend returns nil when the warp_core build tag is not set.
func newWarpBackend() Backend { return nil }
