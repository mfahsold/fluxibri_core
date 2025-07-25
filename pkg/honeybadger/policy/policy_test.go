package policy

import "testing"

func TestDecideAndUpdate(t *testing.T) {
	p := New()
	if !p.Decide(1, 0.5, 0.1, 1) {
		t.Fatalf("expected allow")
	}
	p.Update(false)
	if p.Alpha >= 1 {
		t.Fatalf("update failed")
	}
	p.Decay()
	if p.Alpha <= 0 || p.Beta <= 0 || p.Gamma <= 0 {
		t.Fatalf("decay produced invalid weights")
	}
}
