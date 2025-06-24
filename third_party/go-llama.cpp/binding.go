package llama

type LLama struct{}

// ModelOption is a placeholder for build options.
type ModelOption struct{}

type PredictOption struct{}

func New(string, ...ModelOption) (*LLama, error)               { return &LLama{}, nil }
func SetGPULayers(int) ModelOption                             { return ModelOption{} }
func SetThreads(int) PredictOption                             { return PredictOption{} }
func SetTokenCallback(func(string) bool) PredictOption         { return PredictOption{} }
func (l *LLama) Predict(string, ...PredictOption) (int, error) { return 0, nil }
func (l *LLama) Embeddings(string) ([]float32, error)          { return nil, nil }
func (l *LLama) Free()                                         {}
