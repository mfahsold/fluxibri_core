package latent_test

import (
	"context"
	"testing"

	"github.com/mfahsold/fluxibri_core/pkg/latent"
)

// BenchmarkONNXRuntime benchmarks the ONNX Runtime backend
func BenchmarkONNXRuntime(b *testing.B) {
	opts := latent.RunnerOptions{
		RefineModelPath: "/home/matthias/fluxibri-models/latent/perceiver/model.onnx",
		LatentSize:      32,
		VectorDim:       768,
		Provider:        "cpu",
		Threads:         0,
	}

	runner, err := latent.LoadModelRunner(opts)
	if err != nil {
		b.Skipf("ONNX Runtime not available: %v", err)
	}
	defer runner.Close()

	// Dummy panel: 10 vectors of 768 dims
	panel := make([][]float32, 10)
	for i := range panel {
		panel[i] = make([]float32, 768)
		for j := range panel[i] {
			panel[i][j] = float32(i*j) * 0.01
		}
	}

	ctx := context.Background()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := runner.Refine(ctx, panel)
		if err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkPerceiverLite benchmarks the PerceiverLite CPU fallback
func BenchmarkPerceiverLite(b *testing.B) {
	// Use PerceiverLite directly (no ONNX dependency)
	perceiver := latent.NewPerceiverLite(32, 256)

	// Dummy panel: 10 vectors of 256 dims
	panel := make([][]float32, 10)
	for i := range panel {
		panel[i] = make([]float32, 256)
		for j := range panel[i] {
			panel[i][j] = float32(i*j) * 0.01
		}
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := perceiver.Refine(panel)
		if err != nil {
			b.Fatal(err)
		}
	}
} // BenchmarkONNXRuntimeParallel benchmarks ONNX with parallel requests
func BenchmarkONNXRuntimeParallel(b *testing.B) {
	opts := latent.RunnerOptions{
		RefineModelPath: "/home/matthias/fluxibri-models/latent/perceiver/model.onnx",
		LatentSize:      32,
		VectorDim:       768,
		Provider:        "cpu",
		Threads:         0,
	}

	runner, err := latent.LoadModelRunner(opts)
	if err != nil {
		b.Skipf("ONNX Runtime not available: %v", err)
	}
	defer runner.Close()

	// Dummy panel: 10 vectors of 768 dims
	panel := make([][]float32, 10)
	for i := range panel {
		panel[i] = make([]float32, 768)
		for j := range panel[i] {
			panel[i][j] = float32(i*j) * 0.01
		}
	}

	ctx := context.Background()

	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			_, err := runner.Refine(ctx, panel)
			if err != nil {
				b.Fatal(err)
			}
		}
	})
}

// BenchmarkPerceiverLiteParallel benchmarks PerceiverLite with parallel requests
func BenchmarkPerceiverLiteParallel(b *testing.B) {
	// Use PerceiverLite directly (no ONNX dependency)
	perceiver := latent.NewPerceiverLite(32, 256)

	// Dummy panel: 10 vectors of 256 dims
	panel := make([][]float32, 10)
	for i := range panel {
		panel[i] = make([]float32, 256)
		for j := range panel[i] {
			panel[i][j] = float32(i*j) * 0.01
		}
	}

	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			_, err := perceiver.Refine(panel)
			if err != nil {
				b.Fatal(err)
			}
		}
	})
}
