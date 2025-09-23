// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package contexttree

import "testing"

func TestBuildAndRetrieve(t *testing.T) {
	tokens := make([]int, 10)
	for i := range tokens {
		tokens[i] = i
	}
	hc := BuildTree(tokens)
	if hc.Root == nil || len(hc.Leaves) == 0 {
		t.Fatalf("tree not built")
	}
	out := hc.Retrieve(0)
	if len(out) == 0 {
		t.Fatalf("retrieve returned no tokens")
	}
}
