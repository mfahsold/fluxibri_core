package compress

// PCACompressor represents a PCA-based compressor
type PCACompressor struct{}

// NewPCACompressor creates a new PCA compressor
func NewPCACompressor() *PCACompressor {
	return &PCACompressor{}
}

// Compress compresses the input vectors
func (c *PCACompressor) Compress(vectors [][]float32) ([][]float32, error) {
	return vectors, nil
}

// Decompress decompresses the input vectors
func (c *PCACompressor) Decompress(vectors [][]float32) ([][]float32, error) {
	return vectors, nil
}
