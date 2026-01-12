package orchestrator

type RetrievedDocument struct {
	Id      string
	Content string
	Score   float64
	Source  string
}

type SourceDocument struct {
	// Empty stub
}

type CascadeHints struct {
	InitialTier       string  // Override starting tier
	ConfidenceDelta   float64 // Adjust threshold dynamically
	ConfidenceFloor   float64 // Minimum allowed threshold
	ConfidenceCeiling float64 // Maximum allowed threshold
	LatentConfidence  float64 // Steering vector confidence
}

const contextKeyEnergySignals = "energy_signals"
