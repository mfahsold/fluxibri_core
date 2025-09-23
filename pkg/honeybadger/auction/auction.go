// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package auction

import "sort"

// Bid describes expected job cost and utility.
type Bid struct {
	ID        string
	EnergyJ   float64
	LatencyMs float64
	Quality   float64
}

// Pick selects bids within the energy budget using a greedy heuristic.
func Pick(bids []Bid, budget float64) []Bid {
	sort.Slice(bids, func(i, j int) bool {
		utilI := bids[i].Quality / bids[i].EnergyJ
		utilJ := bids[j].Quality / bids[j].EnergyJ
		return utilI > utilJ
	})
	var res []Bid
	var used float64
	for _, b := range bids {
		if used+b.EnergyJ <= budget {
			res = append(res, b)
			used += b.EnergyJ
		}
	}
	return res
}
