//go:build onnx && cgo

package latent

import (
	"math"
	"os"
	"strings"
	"testing"
)

func TestCollectOnnxruntimePathsIncludesCrossPlatformDefaults(t *testing.T) {
	t.Setenv("LATENT_ONNXRUNTIME_PATH", "  /tmp/onnx1.so"+string(os.PathListSeparator)+"/tmp/onnx2.so  ")
	t.Setenv("ONNXRUNTIME_SHARED_LIBRARY", "")
	t.Setenv("ORT_SHARED_LIBRARY_PATH", "")
	t.Setenv("FLUXIBRI_ROOT", "")
	t.Setenv("REPO_ROOT", "")
	t.Setenv("VIRTUAL_ENV", "")
	t.Setenv("ProgramFiles", "")
	t.Setenv("ProgramFiles(x86)", "")

	paths := collectOnnxruntimePaths()
	if len(paths) < 2 {
		t.Fatalf("expected at least two paths, got %d", len(paths))
	}
	if paths[0] != "/tmp/onnx1.so" {
		t.Fatalf("expected first path to be trimmed '/tmp/onnx1.so', got %q", paths[0])
	}
	if paths[1] != "/tmp/onnx2.so" {
		t.Fatalf("expected second path to be '/tmp/onnx2.so', got %q", paths[1])
	}

	var sawSo, sawDylib, sawDLL bool
	for _, candidate := range paths {
		lower := strings.ToLower(candidate)
		switch {
		case strings.HasSuffix(candidate, "libonnxruntime.so"):
			sawSo = true
		case strings.HasSuffix(candidate, "libonnxruntime.dylib"):
			sawDylib = true
		case strings.HasSuffix(lower, "onnxruntime.dll"):
			sawDLL = true
		}
	}

	if !sawSo {
		t.Fatalf("expected linux shared object candidates, got %v", paths)
	}
	if !sawDylib {
		t.Fatalf("expected macOS dylib candidates, got %v", paths)
	}
	if !sawDLL {
		t.Fatalf("expected Windows DLL candidates, got %v", paths)
	}
}

func TestSummarizeLogitsProducesBoundedConfidence(t *testing.T) {
	vals := []float32{0.5, 1.0, 2.0}
	summary := summarizeLogits(vals)
	if summary.Text != "Latent decode logits summary: avg=1.167 max=2.000 (dim=3)" {
		t.Fatalf("unexpected summary text: %q", summary.Text)
	}
	if diff := math.Abs(float64(summary.Confidence) - 0.5833333); diff > 1e-6 {
		t.Fatalf("unexpected confidence: got %f want ~0.5833333", summary.Confidence)
	}
}

func TestSummarizeLogitsHandlesNonPositiveMax(t *testing.T) {
	vals := []float32{-1.0, -2.0, -3.0}
	summary := summarizeLogits(vals)
	if summary.Confidence != 0 {
		t.Fatalf("expected zero confidence, got %f", summary.Confidence)
	}
	if !strings.Contains(summary.Text, "dim=3") {
		t.Fatalf("expected vector dimension in summary text, got %q", summary.Text)
	}
}
