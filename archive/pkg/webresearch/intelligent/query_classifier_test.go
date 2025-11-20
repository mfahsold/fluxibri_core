// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package intelligent

import (
	"testing"
)

func TestQueryClassifier_Classify(t *testing.T) {
	classifier := NewQueryClassifier()

	tests := []struct {
		name     string
		query    string
		expected QueryType
	}{
		{
			name:     "Technical error query",
			query:    "kubernetes networking error connection refused",
			expected: QueryTypeTechnical,
		},
		{
			name:     "Code example query",
			query:    "golang context cancellation example",
			expected: QueryTypeCode,
		},
		{
			name:     "Package search",
			query:    "npm install react router dependency",
			expected: QueryTypePackage,
		},
		{
			name:     "Academic research",
			query:    "machine learning attention mechanism research paper",
			expected: QueryTypeAcademic,
		},
		{
			name:     "News query",
			query:    "latest kubernetes release announcement 2025",
			expected: QueryTypeNews,
		},
		{
			name:     "General query",
			query:    "what is photosynthesis",
			expected: QueryTypeGeneral,
		},
		{
			name:     "Local query",
			query:    "restaurant near me open now",
			expected: QueryTypeLocal,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := classifier.Classify(tt.query)
			if result != tt.expected {
				t.Errorf("Classify(%q) = %v, want %v", tt.query, result, tt.expected)
			}
		})
	}
}

func TestQueryClassifier_GetCategories(t *testing.T) {
	classifier := NewQueryClassifier()

	tests := []struct {
		name           string
		queryType      QueryType
		wantContains   []string
		wantNotContain []string
	}{
		{
			name:         "Technical categories",
			queryType:    QueryTypeTechnical,
			wantContains: []string{"general", "it"},
		},
		{
			name:         "Code categories",
			queryType:    QueryTypeCode,
			wantContains: []string{"it"},
		},
		{
			name:         "Academic categories",
			queryType:    QueryTypeAcademic,
			wantContains: []string{"science"},
		},
		{
			name:         "General categories",
			queryType:    QueryTypeGeneral,
			wantContains: []string{"general"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			categories := classifier.GetCategories(tt.queryType)

			// Check wanted categories
			for _, want := range tt.wantContains {
				found := false
				for _, cat := range categories {
					if cat == want {
						found = true
						break
					}
				}
				if !found {
					t.Errorf("GetCategories(%v) missing expected category %q, got %v", tt.queryType, want, categories)
				}
			}
		})
	}
}

func TestQueryClassifier_GetEngineWeights(t *testing.T) {
	classifier := NewQueryClassifier()

	tests := []struct {
		name      string
		queryType QueryType
		wantHigh  []string // Engines that should have high weight
	}{
		{
			name:      "Technical weights",
			queryType: QueryTypeTechnical,
			wantHigh:  []string{"stackoverflow", "github"},
		},
		{
			name:      "Code weights",
			queryType: QueryTypeCode,
			wantHigh:  []string{"github", "gitlab"},
		},
		{
			name:      "Academic weights",
			queryType: QueryTypeAcademic,
			wantHigh:  []string{"google scholar", "arxiv"},
		},
		{
			name:      "Package weights",
			queryType: QueryTypePackage,
			wantHigh:  []string{"pypi", "npm"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			weights := classifier.GetEngineWeights(tt.queryType)

			for _, engine := range tt.wantHigh {
				weight, found := weights[engine]
				if !found {
					t.Errorf("GetEngineWeights(%v) missing expected engine %q", tt.queryType, engine)
					continue
				}
				if weight < 1.0 {
					t.Errorf("GetEngineWeights(%v) engine %q weight %.2f < 1.0, expected high weight", tt.queryType, engine, weight)
				}
			}
		})
	}
}

func TestQueryClassifier_GetOptimalResultCount(t *testing.T) {
	classifier := NewQueryClassifier()

	tests := []struct {
		name      string
		queryType QueryType
		minCount  int
	}{
		{
			name:      "General query count",
			queryType: QueryTypeGeneral,
			minCount:  5,
		},
		{
			name:      "Technical query count",
			queryType: QueryTypeTechnical,
			minCount:  10,
		},
		{
			name:      "Academic query count",
			queryType: QueryTypeAcademic,
			minCount:  15,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			count := classifier.GetOptimalResultCount(tt.queryType)
			if count < tt.minCount {
				t.Errorf("GetOptimalResultCount(%v) = %d, want >= %d", tt.queryType, count, tt.minCount)
			}
		})
	}
}

func TestQueryType_String(t *testing.T) {
	tests := []struct {
		queryType QueryType
		want      string
	}{
		{QueryTypeGeneral, "general"},
		{QueryTypeTechnical, "technical"},
		{QueryTypeAcademic, "academic"},
		{QueryTypeNews, "news"},
		{QueryTypeCode, "code"},
		{QueryTypePackage, "package"},
		{QueryTypeLocal, "local"},
		{QueryTypeSocial, "social"},
	}

	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			got := tt.queryType.String()
			if got != tt.want {
				t.Errorf("QueryType(%d).String() = %q, want %q", tt.queryType, got, tt.want)
			}
		})
	}
}

func BenchmarkQueryClassifier_Classify(b *testing.B) {
	classifier := NewQueryClassifier()
	query := "kubernetes networking error connection refused docker container"

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		classifier.Classify(query)
	}
}

func BenchmarkQueryClassifier_GetEngineWeights(b *testing.B) {
	classifier := NewQueryClassifier()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		classifier.GetEngineWeights(QueryTypeTechnical)
	}
}
