// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package lora

import "testing"

func TestMetaMixSingle(t *testing.T) {
	base := Adapter{1, 2, 3}
	ad := Adapter{1, 1, 1}
	got := MetaMix(base, []Adapter{ad}, []float32{0.5})
	expect := Adapter{1.5, 2.5, 3.5}
	for i := range expect {
		if got[i] != expect[i] {
			t.Fatalf("idx %d got %v want %v", i, got[i], expect[i])
		}
	}
}

func TestMetaMixMulti(t *testing.T) {
	base := Adapter{0, 0, 0}
	ad1 := Adapter{1, 0, 0}
	ad2 := Adapter{0, 2, 0}
	got := MetaMix(base, []Adapter{ad1, ad2}, []float32{0.5, 0.5})
	expect := Adapter{0.5, 1.0, 0}
	for i := range expect {
		if got[i] != expect[i] {
			t.Fatalf("idx %d got %v want %v", i, got[i], expect[i])
		}
	}
}
