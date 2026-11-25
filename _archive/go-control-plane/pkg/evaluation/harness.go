// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package evaluation

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
)

// Turn captures the outcome of a single question/answer exchange along with
// the expected supporting evidence used for offline evaluation.
type Turn struct {
	Answer        string   `json:"answer"`
	CitedDocs     []string `json:"cited_docs"`
	ExpectedDocs  []string `json:"expected_docs"`
	ExpectedFacts []string `json:"expected_facts"`
}

// Session represents a replayable conversation containing multiple turns.
type Session struct {
	Title string `json:"title,omitempty"`
	Turns []Turn `json:"turns"`
}

// Metrics summarises accuracy for a replayed session. The values range from 0
// to 1 where 1 means perfect agreement between model output and expectations.
type Metrics struct {
	FactCoverage      float64
	CitationPrecision float64
	CitationRecall    float64
	HallucinationRate float64
}

// Evaluate runs the lightweight DeepEval-style metrics over the provided
// session. It favours interpretability over sophistication so the harness can
// run quickly inside unit tests.
func Evaluate(session Session) Metrics {
	if len(session.Turns) == 0 {
		return Metrics{FactCoverage: 1, CitationPrecision: 1, CitationRecall: 1}
	}
	var factTotal, factCovered int
	var citedTotal, citedCorrect int
	var expectedTotal, expectedMatched int

	for _, turn := range session.Turns {
		answerLower := strings.ToLower(turn.Answer)
		for _, fact := range turn.ExpectedFacts {
			clean := strings.TrimSpace(fact)
			if clean == "" {
				continue
			}
			factTotal++
			if strings.Contains(answerLower, strings.ToLower(clean)) {
				factCovered++
			}
		}
		expectedSet := make(map[string]struct{})
		for _, doc := range turn.ExpectedDocs {
			if clean := normaliseDocID(doc); clean != "" {
				expectedSet[clean] = struct{}{}
			}
		}
		citedSet := make(map[string]struct{})
		for _, doc := range turn.CitedDocs {
			if clean := normaliseDocID(doc); clean != "" {
				citedSet[clean] = struct{}{}
			}
		}
		expectedTotal += len(expectedSet)
		citedTotal += len(citedSet)
		for doc := range citedSet {
			if _, ok := expectedSet[doc]; ok {
				citedCorrect++
			}
		}
		for doc := range expectedSet {
			if _, ok := citedSet[doc]; ok {
				expectedMatched++
			}
		}
	}

	metrics := Metrics{}
	if factTotal == 0 {
		metrics.FactCoverage = 1
	} else {
		metrics.FactCoverage = float64(factCovered) / float64(factTotal)
	}
	if metrics.FactCoverage < 0 {
		metrics.FactCoverage = 0
	}
	if metrics.FactCoverage > 1 {
		metrics.FactCoverage = 1
	}
	if citedTotal == 0 {
		metrics.CitationPrecision = 1
	} else {
		metrics.CitationPrecision = float64(citedCorrect) / float64(citedTotal)
	}
	if expectedTotal == 0 {
		metrics.CitationRecall = 1
	} else {
		metrics.CitationRecall = float64(expectedMatched) / float64(expectedTotal)
	}
	metrics.HallucinationRate = 1 - metrics.FactCoverage
	if metrics.HallucinationRate < 0 {
		metrics.HallucinationRate = 0
	}
	if metrics.HallucinationRate > 1 {
		metrics.HallucinationRate = 1
	}
	return metrics
}

// LoadSession replays evaluation data from a JSON file.
func LoadSession(path string) (Session, error) {
	f, err := os.Open(path)
	if err != nil {
		return Session{}, err
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil {
		return Session{}, err
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		return Session{}, errors.New("empty session file")
	}
	var session Session
	if err := json.Unmarshal(data, &session); err != nil {
		return Session{}, err
	}
	return session, nil
}

func normaliseDocID(id string) string {
	return strings.ToLower(strings.TrimSpace(id))
}
