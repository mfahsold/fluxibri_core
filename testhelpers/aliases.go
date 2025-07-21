package testhelpers

import "testing"

// UnsetAliases clears environment variables used as path aliases in tests.
func UnsetAliases(t *testing.T) {
	t.Helper()
	for _, k := range []string{"PHI3_PATH", "MICRO_PATH", "MISTRAL_PATH", "ONNX_PATH", "MODELS_PATH"} {
		t.Setenv(k, "")
	}
}
