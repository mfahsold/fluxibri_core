package policy

// DQN is a lightweight placeholder for a policy network.
type DQN struct{}

// NewDQN returns a new stub DQN agent.
func NewDQN() *DQN { return &DQN{} }

// Step updates the agent and returns an estimated gradient.
func (d *DQN) Step(state []float64, reward float64) []float64 {
	// Real implementation would run a forward/backward pass.
	return []float64{0, 0, 0}
}
