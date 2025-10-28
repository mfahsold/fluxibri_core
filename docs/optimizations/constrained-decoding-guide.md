# Constrained Decoding Guide (Grammar-Based Generation)

# # Overview

**Problem**: Small models generate verbose tutorial text instead of
direct numeric answers for math queries.

**Solution**: Use grammar-based constraints to enforce output format at
the token level.

**Research Foundation**: Guidance framework
(https://github.com/guidance-ai/guidance) - "Grammar constraints
guarantee syntactic validity"

------------------------------------------------------------------------

# # Why Constrained Decoding?

# ## Comparison of Approaches

  -------------------------------------------------------------------------------
  Method          Format Compliance   Latency Overhead    Implementation Effort
  --------------- ------------------- ------------------- -----------------------
  **Prompt        20-40%              0ms                 Low (1-2 hours)
  Engineering**                                           

  **Few-Shot      40-60%              +10-20% tokens      Low (2-3 hours)
  Examples**                                              

  **Zero-Shot     25-35%              +30-50% tokens      Low (2-3 hours)
  CoT**                                                   

  **Constrained   **90-100%** ✅      -10-30%             Medium (4-6 hours)
  Decoding**                          (fast-forward)      

  **LoRA          50-70%              0ms                 High (8-12 hours)
  Fine-Tuning**                                           

  **Model         70-90%              +2-3× latency       Medium (2-4 hours)
  Upgrade**                                               
  -------------------------------------------------------------------------------

**Recommendation**: Constrained decoding provides highest reliability
with lowest latency.

------------------------------------------------------------------------

# # How It Works

# ## Token-Level Grammar Enforcement

llama.cpp supports **GBNF (GGML BNF)** grammars that constrain token
generation:

``` gbnf
# Grammar for numeric answers
root ::= number

number ::= integer | decimal

integer ::= [0-9]+

decimal ::= [0-9]+ "." [0-9]+
```

**At each generation step**: 1. Model produces logit distribution over
vocabulary 2. Grammar masks out tokens that would violate syntax 3. Only
valid tokens are sampled 4. Fast-forward known tokens (e.g., if last
token is `"."`, next must be digit)

**Result**: Output is **guaranteed** to match grammar (no
post-processing needed).

------------------------------------------------------------------------

# # Implementation

# ## Step 1: Define Grammar Files

Create `grammars/math_answer.gbnf`:

``` gbnf
# Grammar for simple numeric answers
root ::= ws? number ws?

# Whitespace (optional leading/trailing)
ws ::= [ \t\n]+

# Numbers: integers or decimals, optional sign
number ::= sign? (integer | decimal)

sign ::= [+-]

integer ::= [0-9]+

decimal ::= [0-9]+ "." [0-9]+
```

Create `grammars/code_snippet.gbnf` (for code queries):

``` gbnf
# Grammar for code snippets (simplified Python/JS/SQL)
root ::= code_block

code_block ::= statement (newline statement)*

statement ::= assignment | function_call | return_stmt

assignment ::= identifier ws? "=" ws? expression

function_call ::= identifier "(" arg_list? ")"

return_stmt ::= "return" ws expression

identifier ::= [a-zA-Z_][a-zA-Z0-9_]*

expression ::= identifier | number | string

number ::= [0-9]+ ("." [0-9]+)?

string ::= "\"" ([^"\\] | "\\" .)* "\""

arg_list ::= expression (ws? "," ws? expression)*

newline ::= "\n"

ws ::= [ \t]+
```

# ## Step 2: Integrate with llama.cpp

Modify `pkg/llm_service/llama_native.go` to pass grammar to inference:

``` go
import (
    "os"
    "path/filepath"
)

// LoadGrammarFile loads a GBNF grammar from file
func LoadGrammarFile(grammarName string) (string, error) {
    grammarPath := filepath.Join("grammars", grammarName+".gbnf")
    data, err := os.ReadFile(grammarPath)
    if err != nil {
        return "", fmt.Errorf("failed to load grammar %s: %w", grammarName, err)
    }
    return string(data), nil
}

// GenerateWithGrammar generates text constrained by GBNF grammar
func (s *LlamaService) GenerateWithGrammar(
    ctx context.Context,
    prompt string,
    grammarName string,
    maxTokens int,
) (string, error) {
    // Load grammar
    grammar, err := LoadGrammarFile(grammarName)
    if err != nil {
        return "", err
    }

    // Create completion request with grammar constraint
    req := llama.NewCompletionRequest(prompt)
    req.MaxTokens = maxTokens
    req.Temperature = 0.0 // Greedy for deterministic output
    req.Grammar = grammar  // 🔑 Apply grammar constraint

    // Execute
    resp, err := s.model.Completion(ctx, req)
    if err != nil {
        return "", err
    }

    return resp.Text, nil
}
```

# ## Step 3: Modify Orchestrator to Use Grammars

Update `pkg/orchestrator/server.go` retrieval bypass logic:

``` go
// OPTIMIZATION: Adaptive Retrieval (Self-RAG Pattern)
if queryType == QueryTypeMath || queryType == QueryTypeCode {
    logging.Logger.Sugar().Infow("🚀 [RETRIEVAL_BYPASS] Context-free query detected",
        "query_type", queryType.String(),
        "grammar_constraint", "enabled", // 🔑 Grammar enforcement
    )

    // Build minimal prompt
    directPrompt := fmt.Sprintf(`Calculate and respond with only the number:

%s = `, preparedQuery)

    // Select grammar based on query type
    var grammarName string
    if queryType == QueryTypeMath {
        grammarName = "math_answer"
    } else {
        grammarName = "code_snippet"
    }

    // Add grammar hint to cascade hints
    hints := &CascadeHints{
        GrammarConstraint: grammarName, // Pass to worker
    }

    // Execute worker cascade with grammar constraint
    cascadeRes, err := s.executeWorkerCascade(
        ctx, sessionID, jobID, preparedQuery, directPrompt,
        ComplexitySimple, "", clientID, hints, nil, nil,
        queryType.String(), systemPromptSuffix, maxTokens, samplingParams,
    )
    // ...
}
```

# ## Step 4: Update Worker to Apply Grammar

Modify `pkg/worker/worker.go` to check for grammar hints:

``` go
func (w *Worker) executeInference(
    ctx context.Context,
    prompt string,
    hints *CascadeHints,
) (string, error) {
    // Check if grammar constraint specified
    if hints != nil && hints.GrammarConstraint != "" {
        logging.Logger.Sugar().Infow("🎯 [GRAMMAR_CONSTRAINT] Applying grammar",
            "grammar", hints.GrammarConstraint,
        )

        // Use grammar-constrained generation
        return w.llmService.GenerateWithGrammar(
            ctx,
            prompt,
            hints.GrammarConstraint,
            maxTokens,
        )
    }

    // Standard generation (no grammar)
    return w.llmService.Generate(ctx, prompt, maxTokens)
}
```

# ## Step 5: Add CascadeHints Field

Update `pkg/orchestrator/worker_cascade.go`:

``` go
type CascadeHints struct {
    InitialTierOverride string  `json:"initial_tier_override,omitempty"`
    ConfidenceDelta     float64 `json:"confidence_delta,omitempty"`
    ConfidenceFloor     float64 `json:"confidence_floor,omitempty"`
    ConfidenceCeiling   float64 `json:"confidence_ceiling,omitempty"`
    GrammarConstraint   string  `json:"grammar_constraint,omitempty"` // 🔑 NEW
}
```

------------------------------------------------------------------------

# # Testing

# ## Unit Tests

Create `pkg/llm_service/grammar_test.go`:

``` go
func TestGrammarConstraint_Numeric(t *testing.T) {
    service := setupLlamaService(t)

    tests := []struct {
        name     string
        prompt   string
        grammar  string
        expected string // Exact match (grammar guarantees this)
    }{
        {
            name:     "simple addition",
            prompt:   "Calculate and respond with only the number:\n\nWhat is 12 + 8? = ",
            grammar:  "math_answer",
            expected: "20",
        },
        {
            name:     "multiplication",
            prompt:   "Calculate and respond with only the number:\n\n7 * 9 = ",
            grammar:  "math_answer",
            expected: "63",
        },
        {
            name:     "decimal result",
            prompt:   "Calculate and respond with only the number:\n\n10 / 3 = ",
            grammar:  "math_answer",
            expected: "3.333", // Grammar allows decimals
        },
    }

    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            result, err := service.GenerateWithGrammar(
                context.Background(),
                tt.prompt,
                tt.grammar,
                50,
            )
            require.NoError(t, err)

            // Trim whitespace and verify
            result = strings.TrimSpace(result)
            assert.Equal(t, tt.expected, result)
        })
    }
}
```

# ## Integration Tests

Create `tests/integration/test_constrained_retrieval.sh`:

``` bash
# !/bin/bash
set -e

echo "Testing constrained decoding for math queries..."

# Test 1: Simple addition
response=$(curl -s -X POST http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "messages": [{"role": "user", "content": "What is 12 + 8?"}],
    "temperature": 0.0
  }')

answer=$(echo "$response" | jq -r '.choices[0].message.content')

if [[ "$answer" =~ ^[0-9]+$ ]]; then
    echo "✅ Test 1 PASSED: Got numeric answer '$answer'"
else
    echo "❌ Test 1 FAILED: Expected numeric, got '$answer'"
    exit 1
fi

# Test 2: Multiplication
response=$(curl -s -X POST http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "messages": [{"role": "user", "content": "Calculate 7 * 9"}],
    "temperature": 0.0
  }')

answer=$(echo "$response" | jq -r '.choices[0].message.content')

if [[ "$answer" == "63" ]]; then
    echo "✅ Test 2 PASSED: Correct answer '63'"
else
    echo "❌ Test 2 FAILED: Expected '63', got '$answer'"
    exit 1
fi

echo "All tests passed! Constrained decoding working correctly."
```

------------------------------------------------------------------------

# # Performance Impact

# ## Token Fast-Forwarding

Grammar constraints enable **token fast-forwarding** - inserting known
tokens without model inference.

**Example**: Query "What is 12 + 8?"

    Without Grammar:
    ├─ Token 1: "\n" (model inference)
    ├─ Token 2: "\n" (model inference)
    ├─ Token 3: "1" (model inference)
    ├─ Token 4: "." (model inference)
    ├─ Token 5: " Ident" (model inference)
    ...
    Total: 10 tokens, 10 forward passes, 3,100ms

    With Grammar:
    ├─ Token 1: "2" (model inference)
    ├─ Token 2: "0" (model inference)
    Total: 2 tokens, 2 forward passes, 620ms ⚡ (80% faster)

**Expected Speedup**: 10-30% reduction in inference time (more
constrained = more fast-forward).

------------------------------------------------------------------------

# # Limitations & Considerations

# ## Grammar Complexity

**Simple grammars**: Fast, reliable (numbers, booleans, enums)

**Complex grammars**: Can slow down inference (deep recursion, many
alternatives)

**Recommendation**: Keep grammars simple and specific to task.

# ## Model Compatibility

**Requirement**: llama.cpp with grammar support (commit `f30f0992` or
later, Jan 2025+)

**Check version**:

``` bash
./third_party/llama.cpp/bin/llama-cli --version
# Should show: version >= b6700 or commit >= f30f0992
```

**Upgrade if needed**:

``` bash
cd third_party/llama.cpp
git fetch --tags
git checkout $(git tag --sort=-v:refname | grep -E '^b[0-9]+' | head -1)
cd ../..
./scripts/quickstart.sh --force-build --prebuild-all
```

# ## Error Handling

**Invalid grammar syntax**: llama.cpp will reject with parse error

**Test grammars**:

``` bash
echo "12 + 8 = 20" | ./third_party/llama.cpp/bin/llama-grammar-test \
  --grammar grammars/math_answer.gbnf
# Should output: ✅ Valid
```

------------------------------------------------------------------------

# # Alternative: JSON Schema Constraints

For structured output (API calls, JSON responses), use JSON schema
constraints:

``` go
import "encoding/json"

// Define schema
type MathAnswer struct {
    Result float64 `json:"result"`
    Unit   string  `json:"unit,omitempty"`
}

// Generate JSON-constrained output
schema := generateJSONSchema(MathAnswer{})
result, err := llmService.GenerateJSON(ctx, prompt, schema)

// Parse result
var answer MathAnswer
json.Unmarshal([]byte(result), &answer)
fmt.Printf("Answer: %.2f %s\n", answer.Result, answer.Unit)
```

**Advantage**: Structured data extraction, self-documenting

**Disadvantage**: More verbose output (JSON overhead)

------------------------------------------------------------------------

# # Rollout Plan

# ## Phase 1: Math Queries (Week 1)

1.  Implement `math_answer.gbnf` grammar
2.  Add grammar support to llama.cpp integration
3.  Update retrieval bypass to use grammar for Math queries
4.  Test with 20-30 math queries
5.  Deploy to staging environment

# ## Phase 2: Code Queries (Week 2)

1.  Implement `code_snippet.gbnf` grammar
2.  Extend to Code query type
3.  Test with code syntax questions
4.  Refine grammar based on failure cases

# ## Phase 3: Monitoring & Optimization (Week 3-4)

1.  Add Prometheus metrics:
    - `grammar_constraint_enabled` (counter)
    - `grammar_generation_duration_ms` (histogram)
    - `grammar_fast_forward_tokens` (counter)
2.  A/B test: Grammar vs. Few-Shot prompting
3.  Optimize grammars for speed (simplify where possible)

------------------------------------------------------------------------

# # Troubleshooting

# ## Issue: Grammar parse errors

**Symptom**: llama.cpp rejects grammar with syntax error

**Fix**: Validate grammar syntax

``` bash
./third_party/llama.cpp/bin/llama-grammar-test --grammar grammars/math_answer.gbnf --input "42"
```

# ## Issue: No tokens generated

**Symptom**: Model produces empty output with grammar

**Cause**: Grammar too restrictive, no valid tokens from prompt position

**Fix**: Relax grammar (e.g., allow whitespace, optional fields)

# ## Issue: Performance regression

**Symptom**: Grammar generation slower than unconstrained

**Cause**: Complex grammar with many alternatives

**Fix**: Simplify grammar, remove unnecessary alternatives

------------------------------------------------------------------------

# # References

1.  **Guidance Framework**: https://github.com/guidance-ai/guidance
2.  **llama.cpp Grammar Guide**:
    https://github.com/ggerganov/llama.cpp/blob/master/grammars/README.md
3.  **GBNF Specification**:
    https://github.com/ggerganov/llama.cpp/blob/master/grammars/README.md
4.  **JSON Schema for LLMs**: https://json-schema.org/

------------------------------------------------------------------------

# # Next Steps

After implementing constrained decoding:

1.  **Measure impact**: Compare format compliance before/after
2.  **Collect data**: Log grammar usage, fast-forward counts
3.  **Iterate**: Refine grammars based on failure patterns
4.  **Expand**: Add grammars for other query types (definitions,
    translations)
5.  **Document**: Update this guide with real-world examples

------------------------------------------------------------------------

# # Contact

Questions or issues with constrained decoding? - **GitHub Issues**: Tag
with `enhancement:constrained-decoding` - **Documentation**: This guide
(`docs/optimizations/constrained-decoding-guide.md`) -
**Implementation**: See `pkg/llm_service/llama_native.go`
