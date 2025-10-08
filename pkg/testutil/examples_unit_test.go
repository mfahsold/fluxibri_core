//go:build unit

package testutil_test

import (
	"testing"

	"github.com/mfahsold/fluxibri_core/pkg/testutil"
)

func TestExampleUnit(t *testing.T) {
	testutil.RunOnly(t, "unit")

	// This is a simple unit test example
	t.Run("Addition", func(t *testing.T) {
		result := 2 + 2
		if result != 4 {
			t.Errorf("Expected 2+2 to equal 4, got %d", result)
		}
	})
}

func TestExampleUnitTable(t *testing.T) {
	testutil.RunOnly(t, "unit")

	// Example of table-driven test
	tests := []struct {
		name           string
		a, b, expected int
	}{
		{"zero", 0, 0, 0},
		{"positive", 2, 3, 5},
		{"negative", -2, -3, -5},
		{"mixed", -2, 3, 1},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Using the timer utility for demonstration
			timer := testutil.NewTimer(t, tc.name)
			defer timer.Stop()

			result := tc.a + tc.b
			if result != tc.expected {
				t.Errorf("Expected %d + %d = %d, got %d", tc.a, tc.b, tc.expected, result)
			}
		})
	}
}
