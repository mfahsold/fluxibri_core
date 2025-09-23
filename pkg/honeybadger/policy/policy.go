// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package policy

import "math"

// Policy tracks multiplicative weights for decision making.
type Policy struct {
	Alpha float64
	Beta  float64
	Gamma float64
	eta   float64

	steps int
	dqn   *DQN
}

// New returns a Policy with default weights.
func New() *Policy {
	return &Policy{Alpha: 1, Beta: 1, Gamma: 1, eta: 0.1}
}

// AttachDQN enables RL fine-tuning using a small DQN agent.
func (p *Policy) AttachDQN(d *DQN) {
	p.dqn = d
}

// Utility computes the combined score for a bid.
func (p *Policy) Utility(q, e, d float64) float64 {
	return p.Alpha*q - p.Beta*e - p.Gamma*d
}

// Decide returns true when the bid is allowed under the budget.
func (p *Policy) Decide(q, e, d, budget float64) bool {
	if e > budget {
		return false
	}
	util := p.Utility(q, e, d)
	return util >= 0
}

// Update adjusts weights based on outcome.
func (p *Policy) Update(success bool) {
	mult := 1.0
	if !success {
		mult = 1 - p.eta
	} else {
		mult = 1 + p.eta
	}
	p.Alpha *= mult
	p.Beta *= mult
	p.Gamma *= mult
	sum := p.Alpha + p.Beta + p.Gamma
	if sum == 0 {
		p.Alpha, p.Beta, p.Gamma = 1, 1, 1
		return
	}
	p.Alpha /= sum
	p.Beta /= sum
	p.Gamma /= sum
}

// updateWeights applies a gradient step from the RL agent.
func (p *Policy) updateWeights(grad []float64) {
	if len(grad) != 3 {
		return
	}
	p.Alpha *= math.Exp(-p.eta * grad[0])
	p.Beta *= math.Exp(-p.eta * grad[1])
	p.Gamma *= math.Exp(-p.eta * grad[2])
	sum := p.Alpha + p.Beta + p.Gamma
	if sum > 0 {
		p.Alpha /= sum
		p.Beta /= sum
		p.Gamma /= sum
	}
}

// DQNUpdate invokes the attached DQN every 100 steps.
func (p *Policy) DQNUpdate(state []float64, reward float64) {
	p.steps++
	if p.dqn == nil || p.steps%100 != 0 {
		return
	}
	grad := p.dqn.Step(state, reward)
	p.updateWeights(grad)
}

// Decay slowly nudges weights back to uniform.
func (p *Policy) Decay() {
	p.Alpha = (p.Alpha + 1) / 2
	p.Beta = (p.Beta + 1) / 2
	p.Gamma = (p.Gamma + 1) / 2
	sum := p.Alpha + p.Beta + p.Gamma
	p.Alpha /= sum
	p.Beta /= sum
	p.Gamma /= sum
}
