//go:build !llama

package llm_service

type Model struct{ ctx any }

func NewModel(string, int32) (*Model, error) { return &Model{}, nil }

func (m *Model) Close() { m.ctx = nil }
