// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package intelligent

import (
	"regexp"
	"strings"
)

// QueryType represents the classification of a search query
type QueryType int

const (
	QueryTypeGeneral QueryType = iota
	QueryTypeTechnical
	QueryTypeAcademic
	QueryTypeNews
	QueryTypeSocial
	QueryTypeLocal
	QueryTypeCode
	QueryTypePackage
)

// QueryClassifier analyzes search queries to determine their type and intent
type QueryClassifier struct {
	technicalPatterns []*regexp.Regexp
	academicPatterns  []*regexp.Regexp
	newsPatterns      []*regexp.Regexp
	codePatterns      []*regexp.Regexp
	packagePatterns   []*regexp.Regexp
	localPatterns     []*regexp.Regexp
}

// NewQueryClassifier creates a new query classifier with predefined patterns
func NewQueryClassifier() *QueryClassifier {
	return &QueryClassifier{
		technicalPatterns: []*regexp.Regexp{
			regexp.MustCompile(`(?i)\b(error|exception|bug|fix|debug|troubleshoot|issue)\b`),
			regexp.MustCompile(`(?i)\b(api|sdk|library|framework|database|server)\b`),
			regexp.MustCompile(`(?i)\b(configure|setup|install|deploy|integration)\b`),
			regexp.MustCompile(`(?i)\b(docker|kubernetes|k8s|linux|ubuntu|debian)\b`),
			regexp.MustCompile(`(?i)\b(programming|coding|development|software)\b`),
			regexp.MustCompile(`(?i)\bhow\s+to\s+(use|configure|setup|install)\b`),
		},
		academicPatterns: []*regexp.Regexp{
			regexp.MustCompile(`(?i)\b(research|paper|study|journal|publication)\b`),
			regexp.MustCompile(`(?i)\b(theory|hypothesis|methodology|empirical)\b`),
			regexp.MustCompile(`(?i)\b(citation|peer-reviewed|scholar|academic)\b`),
			regexp.MustCompile(`(?i)\b(university|college|professor|phd|doctorate)\b`),
			regexp.MustCompile(`(?i)\b(arxiv|pubmed|doi|isbn)\b`),
		},
		newsPatterns: []*regexp.Regexp{
			regexp.MustCompile(`(?i)\b(news|today|latest|breaking|update|announcement)\b`),
			regexp.MustCompile(`(?i)\b(2024|2025|recent|current|yesterday|week)\b`),
			regexp.MustCompile(`(?i)\b(reported|announced|says|according to)\b`),
		},
		codePatterns: []*regexp.Regexp{
			regexp.MustCompile(`(?i)\b(function|class|method|algorithm|implementation)\b`),
			regexp.MustCompile(`(?i)\b(code|example|snippet|tutorial|documentation)\b`),
			regexp.MustCompile(`(?i)\b(golang|go|python|javascript|typescript|rust|java)\b`),
			regexp.MustCompile(`(?i)\b(github|gitlab|repository|repo|source code)\b`),
			regexp.MustCompile(`(?i)\b(syntax|compile|runtime|interpreter)\b`),
		},
		packagePatterns: []*regexp.Regexp{
			regexp.MustCompile(`(?i)\b(package|module|dependency|library)\b`),
			regexp.MustCompile(`(?i)\b(npm|pypi|cargo|maven|nuget)\b`),
			regexp.MustCompile(`(?i)\b(install|import|require|using)\b`),
			regexp.MustCompile(`(?i)\bversion\s+\d+\.\d+`),
		},
		localPatterns: []*regexp.Regexp{
			regexp.MustCompile(`(?i)\b(near|location|address|directions|map)\b`),
			regexp.MustCompile(`(?i)\b(restaurant|hotel|store|shop|place)\b`),
			regexp.MustCompile(`(?i)\b(where\s+is|how\s+to\s+get\s+to)\b`),
		},
	}
}

// Classify determines the type of the search query
func (qc *QueryClassifier) Classify(query string) QueryType {
	query = strings.ToLower(strings.TrimSpace(query))

	// Score each category
	scores := make(map[QueryType]int)

	// Check technical patterns
	for _, pattern := range qc.technicalPatterns {
		if pattern.MatchString(query) {
			scores[QueryTypeTechnical]++
		}
	}

	// Check code patterns
	for _, pattern := range qc.codePatterns {
		if pattern.MatchString(query) {
			scores[QueryTypeCode]++
		}
	}

	// Check package patterns
	for _, pattern := range qc.packagePatterns {
		if pattern.MatchString(query) {
			scores[QueryTypePackage]++
		}
	}

	// Check academic patterns
	for _, pattern := range qc.academicPatterns {
		if pattern.MatchString(query) {
			scores[QueryTypeAcademic]++
		}
	}

	// Check news patterns
	for _, pattern := range qc.newsPatterns {
		if pattern.MatchString(query) {
			scores[QueryTypeNews]++
		}
	}

	// Check local patterns
	for _, pattern := range qc.localPatterns {
		if pattern.MatchString(query) {
			scores[QueryTypeLocal]++
		}
	}

	// Find highest score
	maxScore := 0
	queryType := QueryTypeGeneral

	for qType, score := range scores {
		if score > maxScore {
			maxScore = score
			queryType = qType
		}
	}

	return queryType
}

// GetCategories returns the SearxNG categories to search for this query type
func (qc *QueryClassifier) GetCategories(queryType QueryType) []string {
	switch queryType {
	case QueryTypeTechnical:
		return []string{"general", "it"}
	case QueryTypeCode:
		return []string{"it"}
	case QueryTypePackage:
		return []string{"it", "packages"}
	case QueryTypeAcademic:
		return []string{"science"}
	case QueryTypeNews:
		return []string{"news"}
	case QueryTypeLocal:
		return []string{"map"}
	case QueryTypeSocial:
		return []string{"social media"}
	default:
		return []string{"general"}
	}
}

// GetEngineWeights returns engine-specific weights for this query type
func (qc *QueryClassifier) GetEngineWeights(queryType QueryType) map[string]float64 {
	switch queryType {
	case QueryTypeTechnical:
		return map[string]float64{
			"stackoverflow": 1.5,
			"github":        1.3,
			"google":        1.0,
			"bing":          0.8,
		}
	case QueryTypeCode:
		return map[string]float64{
			"github":        2.0,
			"gitlab":        1.5,
			"stackoverflow": 1.3,
			"google":        0.7,
		}
	case QueryTypePackage:
		return map[string]float64{
			"pypi":       2.0,
			"npm":        2.0,
			"dockerhub":  1.5,
			"github":     1.2,
		}
	case QueryTypeAcademic:
		return map[string]float64{
			"google scholar":   1.8,
			"arxiv":            1.6,
			"pubmed":           1.5,
			"semantic scholar": 1.4,
			"google":           0.5,
		}
	case QueryTypeNews:
		return map[string]float64{
			"google news": 1.5,
			"bing news":   1.3,
			"google":      1.0,
		}
	case QueryTypeLocal:
		return map[string]float64{
			"openstreetmap": 2.0,
			"google maps":   1.8,
		}
	default:
		return map[string]float64{
			"google":      1.0,
			"bing":        0.9,
			"duckduckgo":  0.8,
			"brave":       0.85,
		}
	}
}

// GetOptimalResultCount returns the optimal number of results for this query type
func (qc *QueryClassifier) GetOptimalResultCount(queryType QueryType) int {
	switch queryType {
	case QueryTypeTechnical, QueryTypeCode:
		return 10 // More results for technical queries
	case QueryTypeAcademic:
		return 15 // Even more for academic research
	case QueryTypePackage:
		return 8 // Package searches need fewer but more precise results
	default:
		return 5 // General queries need fewer results
	}
}

// String returns a human-readable representation of the query type
func (qt QueryType) String() string {
	switch qt {
	case QueryTypeGeneral:
		return "general"
	case QueryTypeTechnical:
		return "technical"
	case QueryTypeAcademic:
		return "academic"
	case QueryTypeNews:
		return "news"
	case QueryTypeSocial:
		return "social"
	case QueryTypeLocal:
		return "local"
	case QueryTypeCode:
		return "code"
	case QueryTypePackage:
		return "package"
	default:
		return "unknown"
	}
}
