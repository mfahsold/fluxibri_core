package latent

import "math"

// SimpleTextEmbedding generates a deterministic, normalized embedding for a string
// when no external embedding service is available. The embedding length is
// truncated or zero-padded to the requested dimension.
func SimpleTextEmbedding(text string, dim int) []float32 {
	if dim <= 0 {
		return nil
	}
	embed := make([]float32, dim)
	idx := 0
	for _, r := range text {
		if idx >= dim {
			break
		}
		// Use rune value modulo 256 to stay within byte range and distribute weight.
		val := float32(r % 256)
		embed[idx] = val / 255.0
		idx++
	}

	norm := float32(0)
	for _, v := range embed {
		norm += v * v
	}
	if norm > 0 {
		norm = float32(math.Sqrt(float64(norm)))
		for i := range embed {
			embed[i] /= norm
		}
	}

	return embed
}
