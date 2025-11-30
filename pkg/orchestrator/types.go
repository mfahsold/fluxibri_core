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

const contextKeyEnergySignals = "energy_signals"
