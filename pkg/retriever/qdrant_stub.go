package retriever

// newQdrantBackend is currently a no-op while the Qdrant integration is
// postponed. It returns nil so the service falls back to the Redis backend.
func newQdrantBackend() Backend { return nil }
