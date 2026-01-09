---
title: "Chat Template Implementation Guide"
updated: 2026-01-09
---

# Chat Template Implementation Guide

# # Problem Statement

**Root Cause**: Workers were generating nonsensical output (JavaScript
snippets, HTML fragments, random conversations) because prompts were
sent as raw text without chat template formatting.

**Impact**: - Models treat input as arbitrary text completion instead of
chat messages - Output quality depends on what training data the raw
prompt happens to match - Streaming infrastructure works but produces
garbage output

# # Solution: llama_chat_apply_template()

# ## Research Findings

From [llama.cpp
wiki](https://github.com/ggml-org/llama.cpp/wiki/Templates-supported-by-llama_chat_apply_template):

1.  **Chat templates are model-specific** - each model family has its
    own format
2.  **Template is stored in model metadata** - accessible via
    `llama_model_chat_template()`
3.  **llama.cpp includes minja parser** - handles Jinja2-based templates
    automatically
4.  **Supported templates**: ChatML, Llama2, Zephyr, Gemma, Llama3,
    Vicuna, etc.

# ## TinyLlama-1.1B-Chat Template

**Format**: Zephyr template

    <|system|>
    You are a helpful assistant<|endoftext|>
    <|user|>
    hello<|endoftext|>
    <|assistant|>
    Hi there<|endoftext|>

**Detection**: llama.cpp auto-detects via model metadata pattern
matching

# # Implementation Plan

# ## Phase 1: Core Chat Template Support ✅ COMPLETE (2025-10-12)

**Status**: ✅ **Implemented and tested in production**

**Test Results** (2025-10-12 23:43-23:45 UTC+2): - ✅ `"hello"` →
`"Hello! How can I assist you today?"` (was: JavaScript snippet
`" + name + "!"; } }`) - ✅ `"What is Fluxibri?"` → Professional
RAG-enhanced answer (was: HTML fragments) - ✅ Generation time: 1.6-44s
(fast for simple, acceptable for RAG-heavy) - ✅ No JavaScript/HTML
garbage output - ✅ Coherent, contextually relevant responses - ✅
System prompt tone maintained across queries

**Goal**: Add chat template formatting to llama_native.go Generate()

**Changes**: 1. ✅ Add C helper function to get chat template from model
2. ✅ Build llama_chat_message array with system + user messages 3. ✅
Apply template before tokenization 4. ✅ Handle buffer sizing correctly
(2× total message chars recommended)

**Files**: - ✅ `pkg/llm_service/llama_native.go` - main implementation
complete - ✅ `deploy/compose/.env.runtime` - SYSTEM_PROMPT
configuration added

**Error Handling**: - ✅ Graceful fallback if template unavailable
(rare, but handled) - ✅ Proper buffer resize if initial allocation too
small - ✅ Clear error messages for template application failures

**Production Notes**: - Implementation follows llama.cpp best practices
(simple-chat.cpp pattern) - Template auto-detected from model metadata
(Zephyr for TinyLlama) - Default system prompt: "You are a helpful AI
assistant." - See `IMPLEMENTATION_SUMMARY_chat_template.md` for detailed
test results

# ## Phase 2: System Prompt Configuration (PLANNED)

**Goal**: Allow configurable system prompts per worker tier

**Environment Variables**: - `SYSTEM_PROMPT` - default system message -
`SYSTEM_PROMPT_MICRO` - override for micro tier -
`SYSTEM_PROMPT_SMALL` - override for small tier - `SYSTEM_PROMPT_BIG` -
override for big tier

**Default**: "You are a helpful AI assistant."

# ## Phase 3: Multi-Turn Conversation Support

**Goal**: Support conversation history for session-based interactions

**Changes**: - Extend GenerateOptions to include conversation history -
Build message array from history + new user message - Preserve assistant
responses for next turn

**Note**: This requires orchestrator changes - defer to Phase 3

# ## Phase 4: Template Override & Testing

**Goal**: Allow manual template selection for testing/debugging

**Environment Variable**: `CHAT_TEMPLATE_OVERRIDE` - force specific
template name

**Testing**: - Unit tests for each supported template - Integration
tests with actual models - Smoke tests in `tests/` directory

# # Best Practices (from llama.cpp examples)

# ## 1. Template Retrieval

``` c
const char * tmpl = llama_model_chat_template(model, nullptr);
if (!tmpl) {
    // Fallback: use model family default or raw text
}
```

# ## 2. Message Array Construction

``` c
std::vector<llama_chat_message> messages;
if (system_prompt) {
    messages.push_back({"system", system_prompt});
}
messages.push_back({"user", user_input});
```

# ## 3. Buffer Sizing

``` c
// Recommended: 2× total characters of all messages
int buf_size = 2 * (strlen(system_prompt) + strlen(user_input));
std::vector<char> formatted(buf_size);

int new_len = llama_chat_apply_template(tmpl, messages.data(), messages.size(),
                                        true, formatted.data(), formatted.size());
if (new_len > buf_size) {
    // Buffer too small, resize and retry
    formatted.resize(new_len);
    new_len = llama_chat_apply_template(tmpl, messages.data(), messages.size(),
                                        true, formatted.data(), formatted.size());
}
```

# ## 4. Add Assistant Prefix

-   **`add_ass=true`**: Adds `<|assistant|>` prefix to prompt, ready for
    generation
-   **`add_ass=false`**: No prefix, used when calculating history length

# ## 5. Error Handling

``` c
if (new_len < 0) {
    fprintf(stderr, "failed to apply the chat template\n");
    return error;
}
```

# # Implementation Checklist

# ## Phase 1 (Immediate)

-   [ ] Add C helper for `llama_model_chat_template()`
-   [ ] Build message array in Generate()
-   [ ] Apply template before tokenization
-   [ ] Test with TinyLlama simple prompts
-   [ ] Verify output quality vs raw text
-   [ ] Update smoke tests
-   [ ] Document in CHANGELOG.md

# ## Phase 2 (Next)

-   [ ] Add SYSTEM_PROMPT environment variable
-   [ ] Add tier-specific overrides
-   [ ] Update .env.runtime with defaults
-   [ ] Test different system prompts
-   [ ] Document in Config_Pattern_Comparison.md

# ## Phase 3 (Future)

-   [ ] Design conversation history API
-   [ ] Extend GenerateOptions struct
-   [ ] Implement multi-turn support
-   [ ] Add session management
-   [ ] Integration tests

# ## Phase 4 (Polish)

-   [ ] Add CHAT_TEMPLATE_OVERRIDE
-   [ ] Unit tests for all templates
-   [ ] Benchmark template overhead
-   [ ] Document in Testing guides

# # Success Metrics

# ## Before (Raw Text)

``` bash
$ ./fluxibri ask --raw "hello"
Output: " + name + "!"; } }  # JavaScript snippet (garbage)
```

# ## After (Chat Template)

``` bash
$ ./fluxibri ask --raw "hello"
Output: "Hello! How can I help you today?"  # Proper response
```

# # References

-   [llama.cpp Chat Templates
    Wiki](https://github.com/ggml-org/llama.cpp/wiki/Templates-supported-by-llama_chat_apply_template)
-   [simple-chat
    example](https://github.com/ggml-org/llama.cpp/blob/master/examples/simple-chat/simple-chat.cpp)
-   [Zephyr Template
    Format](https://github.com/ggml-org/llama.cpp/wiki/Templates-supported-by-llama_chat_apply_template#supported-templates)
-   [llama.h API
    Reference](https://github.com/ggml-org/llama.cpp/blob/master/include/llama.h)

# # Related Documents

-   `docs/2_how-to/guides/Config_Pattern_Comparison.md` - Configuration
    patterns
-   `docs/4_explanation/concepts/Streaming_Architecture.md` - Streaming
    infrastructure
-   `AGENTS.md` - Agent guidelines for this codebase
-   `CHANGELOG.md` - Document all changes here
