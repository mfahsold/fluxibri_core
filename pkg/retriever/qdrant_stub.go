//go:build !qdrant

package retriever

// newQdrantBackend returns nil when the qdrant build tag is absent.
func newQdrantBackend() Backend { return nil }
