package policy

// Policy tracks multiplicative weights for decision making.
type Policy struct {
	Alpha float64
	Beta  float64
	Gamma float64
	eta   float64
}

// New returns a Policy with default weights.
func New() *Policy {
	return &Policy{Alpha: 1, Beta: 1, Gamma: 1, eta: 0.1}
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
