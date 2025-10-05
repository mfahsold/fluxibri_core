---
title: "Stop Sequences in LLM Generation"
summary: How Fluxibri implements configurable stop sequences to control model output termination
updated: 2025-10-05
---

# Stop Sequences in LLM Generation

## Overview

Stop sequences are special token patterns that signal when an LLM should terminate generation. Fluxibri implements robust stop sequence detection to prevent infinite generation loops and ensure clean output boundaries.

## Configuration

### Environment Variable

Stop sequences are configured via the `STREAM_STOP_SEQUENCES` environment variable:

```bash
# Single stop sequence (default for Gemma models)
STREAM_STOP_SEQUENCES="<end_of_turn>"

# Multiple stop sequences (comma, semicolon, or newline separated)
STREAM_STOP_SEQUENCES="<end_of_turn>,<|endoftext|>,</s>"
```

### Default Behavior

If `STREAM_STOP_SEQUENCES` is not set, the system defaults to `["<end_of_turn>"]`, which is the standard sentinel token for Gemma/GGUF models.

### Docker Compose

All worker services automatically inherit this configuration:

```yaml
worker_big:
  environment:
    - STREAM_STOP_SEQUENCES=${STREAM_STOP_SEQUENCES:-<end_of_turn>}
```

## Implementation

### Architecture

```
┌─────────────────┐
│  simpleworker   │
│  (loads config) │
└────────┬────────┘
         │ cfg.stopSeqs
         ▼
┌─────────────────┐
│  GenerateOptions│
│  .StopSequences │
└────────┬────────┘
         │ opts.StopSequences
         ▼
┌─────────────────┐
│  llama_native   │
│  (checks stops) │
└─────────────────┘
```

### Key Components

**1. Configuration Loading** (`pkg/config/config.go`)
```go
func StreamStopSequences() []string {
    defaultSeqs := []string{"<end_of_turn>"}
    if !viper.IsSet("STREAM_STOP_SEQUENCES") {
        return defaultSeqs
    }
    raw := viper.GetString("STREAM_STOP_SEQUENCES")
    // Parse comma/semicolon/newline separated values
    // ...
}
```

**2. Service Options** (`pkg/llm_service/service.go`)
```go
type GenerateOptions struct {
    Threads       int
    MaxTokens     int
    Temperature   float32
    Role          string
    StopSequences []string  // Stop generation when any of these appear
}
```

**3. Generation Loop** (`pkg/llm_service/llama_native.go`)
```go
// Accumulate generated text for stop sequence matching.
// Stop sequences are checked by string containment on the full generated text,
// which handles multi-token sequences correctly (e.g., "<end_of_turn>").
var generatedText strings.Builder

for i := 0; maxTok <= 0 || i < maxTok; i++ {
    id := C.llama_sampler_sample(sampler, ctx, -1)
    piece := /* convert token to string */
    
    // Accumulate and check BEFORE emitting
    generatedText.WriteString(piece)
    currentText := generatedText.String()
    
    for _, stopSeq := range opts.StopSequences {
        if stopSeq != "" && strings.Contains(currentText, stopSeq) {
            // Stop immediately without emitting this token
            break
        }
    }
    
    // Only emit if no stop sequence found
    cb(piece)
}
```

## Why String-Based Matching?

### Problem with Token-ID Matching

Multi-token sequences like `<end_of_turn>` may tokenize into multiple token IDs:
- Token 1: `<`
- Token 2: `end`
- Token 3: `_of_turn>`

Checking individual token IDs would miss the complete sequence.

### Solution: Accumulate and Match

By accumulating the generated text as a string and using `strings.Contains()`, we correctly detect multi-token stop sequences regardless of how they're tokenized.

## Edge Cases Handled

### 1. Empty Stop Sequences
```go
if stopSeq != "" && strings.Contains(currentText, stopSeq) {
    // Only check non-empty sequences
}
```

### 2. Partial Matches
If the text contains `<end_of_tu` but not the full `<end_of_turn>`, generation continues. The check is only positive for complete matches.

### 3. Early Termination
Stop sequences are checked **before** emitting tokens to the client, preventing the stop sequence itself from appearing in the output.

## Build Requirements

### CGO Dependency

The stop sequences implementation in `llama_native.go` requires CGO to be enabled:

```dockerfile
ENV CGO_ENABLED=1
RUN go build -tags llama ./cmd/worker_big
```

Without CGO, the build uses `llama_stub.go` which always fails with "llama backend requires cgo".

### Proper Build Process

Always use the canonical build path:

```bash
# Full rebuild with llama.cpp + CGO
./scripts/quickstart.sh --force-build --prebuild-all

# Or just rebuild artefacts if llama.cpp already built
./scripts/quickstart.sh --build-only
```

**Never** use manual `go build` commands without proper CGO flags and llama.cpp libraries.

## Testing

### Verify Configuration

```bash
# Check environment variable in worker
docker exec worker_big env | grep STREAM_STOP_SEQUENCES

# Should output:
# STREAM_STOP_SEQUENCES=<end_of_turn>
```

### Test Stop Behavior

```bash
./fluxibri ask "Was ist Machine Learning?"
```

**Expected**: Response ends cleanly after first `<end_of_turn>`, no endless repetition.

**Bug (pre-fix)**: Hundreds of `<end_of_turn><end_of_turn><end_of_turn>...` tokens generated.

## Troubleshooting

### Endless Token Repetition

**Symptom**: Model generates hundreds of `<end_of_turn>` tokens.

**Causes**:
1. `STREAM_STOP_SEQUENCES` not set in worker environment
2. Worker binary built without CGO (using stub instead of llama_native.go)
3. Stop sequences not being passed from simpleworker to LLM service

**Fix**:
```bash
# 1. Verify environment variable
docker exec worker_big env | grep STREAM_STOP_SEQUENCES

# 2. Check worker logs for CGO error
docker logs worker_big 2>&1 | grep "llama backend requires cgo"

# 3. Rebuild with proper CGO support
./scripts/quickstart.sh --force-build --prebuild-all
```

### Worker Crashes on Startup

**Symptom**: `FATAL: llama backend requires cgo`

**Cause**: Worker binary built without `-tags llama` or without `CGO_ENABLED=1`.

**Fix**: Use quickstart.sh for builds, never manual `docker build`.

## Related Configuration

- `MAX_TOKENS`: Upper limit on generation length (default: varies by worker size)
- `TEMPERATURE`: Controls randomness (0.0 = greedy, higher = more random)
- `STREAM_STOP_SEQUENCES`: This feature (stop generation on pattern match)

## Future Enhancements

- [ ] Per-model stop sequences (different defaults for Gemma vs Llama vs Phi)
- [ ] Regex-based stop patterns
- [ ] Configurable stop sequence behavior (trim vs keep in output)
- [ ] Token budget tracking (stop after N tokens regardless of sequence)

## References

- Implementation: `pkg/llm_service/llama_native.go` (lines 198-236)
- Configuration: `pkg/config/config.go` (`StreamStopSequences()`)
- Worker integration: `pkg/simpleworker/simpleworker.go` (lines 372-378)
- Docker config: `deploy/compose/docker-compose.yml` (worker environments)
