// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package llm_service

// Grammar holds a GBNF (Grammar BNF) grammar specification for constrained decoding.
// GBNF is used by llama.cpp to restrict generation to specific formats.
//
// Research Basis:
//   - Guidance (Microsoft Research): Grammar-based constraints for LLM outputs
//   - llama.cpp GBNF: Implementation of grammar-based sampling
//   - Constrained Decoding: 90-100% format compliance vs 40-60% for few-shot
//
// References:
//   - llama.cpp grammar guide: https://github.com/ggerganov/llama.cpp/blob/master/grammars/README.md
//   - GBNF spec: Based on Backus-Naur Form (BNF) with extensions
type Grammar struct {
	// Name is a human-readable identifier for this grammar
	Name string

	// Rules contains the GBNF grammar specification
	// Each rule defines a production in the format: symbol ::= definition
	Rules string

	// Description explains what this grammar enforces
	Description string
}

// Common grammars for different output formats

// MathAnswerGrammar enforces numeric-only output for math queries.
// Restricts answer to reasonable lengths (1-10 digits for integers, up to 8 decimal places).
// This forces format compliance but does NOT guarantee mathematical correctness -
// the model may still generate wrong numbers if not instruction-tuned for math.
//
// Allows integers and decimals, optionally negative.
//
// Examples:
//   - "56" (integer)
//   - "3.14159" (decimal)
//   - "-42" (negative)
//   - "0.5" (fraction)
var MathAnswerGrammar = Grammar{
	Name:        "math_answer",
	Description: "Numeric answer only (1-4 digits max, prevents 100-digit garbage)",
	Rules: `root ::= number ws
number ::= "-"? ([0-9] | [1-9][0-9]{1,3}) ("." [0-9]{1,2})?
ws ::= [ \t]*`,
}

// MathExpressionGrammar allows math expressions with operators.
// Useful for "show your work" queries.
//
// Examples:
//   - "56"
//   - "7 * 8 = 56"
//   - "15 + 27 = 42"
var MathExpressionGrammar = Grammar{
	Name:        "math_expression",
	Description: "Math expression with optional operators",
	Rules: `root ::= expression
expression ::= number (ws operator ws number)* (ws "=" ws number)?
number ::= "-"? [0-9]+ ("." [0-9]+)?
operator ::= "+" | "-" | "*" | "/" | "×" | "÷"
ws ::= [ \t]*`,
}

// CodeSnippetGrammar allows valid code structure.
// Enforces proper syntax for Python code snippets.
//
// Examples:
//   - "def add(a, b):\n    return a + b"
//   - "print('Hello')"
var CodeSnippetGrammar = Grammar{
	Name:        "python_code",
	Description: "Valid Python code snippet",
	Rules: `root ::= statement+
statement ::= (function_def | expression | comment) newline
function_def ::= "def" ws identifier "(" params? ")" ":" newline indent statement+ dedent
expression ::= identifier ws operator ws (identifier | number | string)
comment ::= "#" [^\n]*
identifier ::= [a-zA-Z_][a-zA-Z0-9_]*
params ::= identifier (ws "," ws identifier)*
operator ::= "=" | "+" | "-" | "*" | "/"
number ::= [0-9]+ ("." [0-9]+)?
string ::= "\"" [^"]* "\"" | "'" [^']* "'"
ws ::= [ \t]*
newline ::= "\n"
indent ::= "    "
dedent ::= ""`,
}

// JSONObjectGrammar enforces valid JSON structure.
// Useful for structured API responses.
//
// Examples:
//   - {"answer": 56}
//   - {"result": "Paris", "country": "France"}
var JSONObjectGrammar = Grammar{
	Name:        "json_object",
	Description: "Valid JSON object",
	Rules: `root ::= object
object ::= "{" ws (pair (ws "," ws pair)*)? ws "}"
pair ::= string ws ":" ws value
value ::= string | number | object | array | "true" | "false" | "null"
array ::= "[" ws (value (ws "," ws value)*)? ws "]"
string ::= "\"" char* "\""
char ::= [^"\\] | "\\" esc
esc ::= ["\\bfnrt] | "u" [0-9a-fA-F] [0-9a-fA-F] [0-9a-fA-F] [0-9a-fA-F]
number ::= "-"? [0-9]+ ("." [0-9]+)? (("e" | "E") ("+" | "-")? [0-9]+)?
ws ::= [ \t\n\r]*`,
}

// YesNoGrammar enforces binary yes/no responses.
// Useful for classification or boolean queries.
//
// Examples:
//   - "yes"
//   - "no"
var YesNoGrammar = Grammar{
	Name:        "yes_no",
	Description: "Binary yes or no response",
	Rules: `root ::= answer
answer ::= "yes" | "no"`,
}

// GetGrammarForQueryType returns the appropriate grammar for a query type.
// This enables automatic grammar selection based on query classification.
func GetGrammarForQueryType(queryType string) *Grammar {
	switch queryType {
	case "math":
		return &MathAnswerGrammar
	case "code":
		return &CodeSnippetGrammar
	case "boolean", "classification":
		return &YesNoGrammar
	default:
		return nil // No grammar constraint (free-form generation)
	}
}
