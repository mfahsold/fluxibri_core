package ragnarok

import "testing"

func TestRunDoesNothing(t *testing.T) {
    if err := Run(""); err != nil {
        t.Fatalf("unexpected error: %v", err)
    }
}
