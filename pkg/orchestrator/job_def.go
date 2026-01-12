package orchestrator

// cascadeJob represents a unit of work for the worker cascade.
// It matches the struct expected by worker_cascade.go.
type cascadeJob struct {
	JobID              string
	Prompt             string
	Timeout            int
	PreferBackend      string
	Role               string
	ClientID           string
	Adapters           []string
	QueryType          string
	SystemPromptSuffix string
	MaxTokens          int
	Temperature        float32
	MinP               float32
	FrequencyPenalty   float32
	PresencePenalty    float32
	RepeatPenalty      float32
	TopK               int
	TopP               float32
	GrammarRules       string
	Model              string
}

// SamplingParams holds parameters for LLM sampling.
type SamplingParams struct {
	Temperature      float64
	MinP             float64
	FrequencyPenalty float64
	PresencePenalty  float64
	RepeatPenalty    float64
	TopK             int
	TopP             float64
}
