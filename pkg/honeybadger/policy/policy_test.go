// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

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

func TestUpdateWeights(t *testing.T) {
	p := New()
	p.updateWeights([]float64{0.1, 0.1, 0.1})
	sum := p.Alpha + p.Beta + p.Gamma
	if sum == 0 {
		t.Fatalf("weights collapsed")
	}
}

func TestDQNUpdate(t *testing.T) {
	p := New()
	p.AttachDQN(NewDQN())
	for i := 0; i < 100; i++ {
		p.DQNUpdate(nil, 1)
	}
	sum := p.Alpha + p.Beta + p.Gamma
	if sum == 0 {
		t.Fatalf("dqn update collapsed weights")
	}
}
