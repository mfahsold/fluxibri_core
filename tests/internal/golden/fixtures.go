package golden

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// RetrievalCase describes a deterministic retrieval scenario.
type RetrievalCase struct {
	Name      string   `yaml:"name"`
	Query     string   `yaml:"query"`
	TopK      int      `yaml:"top_k"`
	MinDocs   int      `yaml:"min_docs"`
	ExpectAny []string `yaml:"expect_any"`
	Reject    []string `yaml:"reject"`
}

type retrievalFixture struct {
	Cases []RetrievalCase `yaml:"cases"`
}

// LoadRetrievalCases loads golden retrieval fixtures from disk.
func LoadRetrievalCases(path string) ([]RetrievalCase, error) {
	if strings.TrimSpace(path) == "" {
		path = filepath.Join("tests", "testdata", "golden", "retriever_cases.yaml")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read retrieval fixture %s: %w", path, err)
	}
	var fixture retrievalFixture
	if err := yaml.Unmarshal(data, &fixture); err != nil {
		return nil, fmt.Errorf("unmarshal retrieval fixture %s: %w", path, err)
	}
	for i := range fixture.Cases {
		if fixture.Cases[i].TopK <= 0 {
			fixture.Cases[i].TopK = 5
		}
		if fixture.Cases[i].MinDocs <= 0 {
			fixture.Cases[i].MinDocs = 1
		}
	}
	return fixture.Cases, nil
}

// Accepts reports whether the document content satisfies at least one expected substring.
func (c RetrievalCase) Accepts(content string) bool {
	if len(c.ExpectAny) == 0 {
		return true
	}
	for _, needle := range c.ExpectAny {
		if needle == "" {
			continue
		}
		if strings.Contains(content, needle) {
			return true
		}
	}
	return false
}

// Rejects reports whether the document content violates any forbidden substring.
func (c RetrievalCase) Rejects(content string) bool {
	for _, needle := range c.Reject {
		if needle == "" {
			continue
		}
		if strings.Contains(content, needle) {
			return true
		}
	}
	return false
}
