package ragnarok

import (
	"path/filepath"
	"testing"
)

func TestRunReportsAccuracy(t *testing.T) {
	dataset := filepath.Join("testdata", "samples.jsonl")
	if err := Run(dataset); err != nil {
		t.Fatalf("run benchmark: %v", err)
	}
}
