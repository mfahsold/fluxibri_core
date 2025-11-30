package orchestrator

import "strings"

// QueryType represents the semantic type of a query
type QueryType int

const (
	QueryTypeGeneral QueryType = iota
	QueryTypeMath
	QueryTypeCode
	QueryTypeFactual
	QueryTypeDefinition
	QueryTypeReasoning
	QueryTypeCreative
	QueryTypeStructured
)

func (q *QueryType) FromString(s string) {
	switch strings.ToLower(s) {
	case "math":
		*q = QueryTypeMath
	case "code":
		*q = QueryTypeCode
	case "factual":
		*q = QueryTypeFactual
	case "definition":
		*q = QueryTypeDefinition
	case "reasoning":
		*q = QueryTypeReasoning
	case "creative":
		*q = QueryTypeCreative
	case "structured":
		*q = QueryTypeStructured
	default:
		*q = QueryTypeGeneral
	}
}

func (q QueryType) String() string {
	switch q {
	case QueryTypeMath:
		return "math"
	case QueryTypeCode:
		return "code"
	case QueryTypeFactual:
		return "factual"
	case QueryTypeDefinition:
		return "definition"
	case QueryTypeReasoning:
		return "reasoning"
	case QueryTypeCreative:
		return "creative"
	case QueryTypeStructured:
		return "structured"
	default:
		return "general"
	}
}

func (q QueryType) GetMaxTokens() int {
	// Default max tokens based on query type
	switch q {
	case QueryTypeCode, QueryTypeCreative:
		return 4096
	case QueryTypeReasoning, QueryTypeMath:
		return 2048
	default:
		return 1024
	}
}

func (q QueryType) GetMaxTokensForTier(tier string) int {
	base := q.GetMaxTokens()
	switch strings.ToLower(tier) {
	case "micro":
		return base / 2
	case "small":
		return base
	case "big":
		return base * 2
	default:
		return base
	}
}

func (q QueryType) GetSystemPromptSuffixForTier(tier string) string {
	// Return tier-specific system prompt suffix if needed
	return ""
}
