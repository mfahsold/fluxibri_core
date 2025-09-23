// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package auction

import "testing"

func TestPick(t *testing.T) {
	bids := []Bid{
		{ID: "a", EnergyJ: 3, Quality: 1},
		{ID: "b", EnergyJ: 1, Quality: 0.5},
		{ID: "c", EnergyJ: 2, Quality: 2},
	}
	res := Pick(bids, 3)
	if len(res) != 2 {
		t.Fatalf("expected 2 bids, got %d", len(res))
	}
	if res[0].ID != "c" {
		t.Fatalf("unexpected first bid %s", res[0].ID)
	}
}
