---
title: "Protobuf API Breaking Changes - CLI Build Failures"
summary: "Comprehensive issue documenting protobuf API refactoring needed after orchestrator proto reorganization"
updated: 2025-11-04
status: "Critical - Blocks CLI builds on Pi"
priority: "High"
---

# Protobuf API Breaking Changes - CLI Build Failures

## Issue Summary

**Date**: 2025-11-04  
**Severity**: Critical  
**Impact**: CLI fails to build on Raspberry Pi 5, blocks ghcr.io image push workflow  
**Root Cause**: Proto definitions were reorganized (LLMService moved from orchestrator to separate service), but CLI code still uses old API

## Symptoms

```bash
$ ./scripts/quickstart.sh --build-only
# Build fails with:
cmd/fluxibri/commands/ask.go:202:46: undefined: llmpb.GenerateRequest
cmd/fluxibri/commands/ask.go:206:40: resp.GetOutputText undefined
cmd/fluxibri/commands/voice.go:143:5: unknown field AudioPath in struct literal
cmd/fluxibri/main.go:1850:14: undefined: pb.NewLLMServiceClient
cmd/fluxibri/tui_monitor.go:39:19: undefined: pb.LLMServiceClient
```

## Root Cause Analysis

### Proto API Changes

**Before** (old API, what code expects):
- `proto/fluxibri/orchestrator/` contained `LLMService` with `Generate()`, `GenerateStream()`, `Ping()` methods
- `GenerateRequest` had `Prompt`, `Translate`, `Role` fields
- `GenerateResponse` had `GetOutputText()` method
- Voice service accepted file paths directly: `AudioPath`, `Language`, `Prompt` fields

**After** (new API, current proto):
- `proto/fluxibri/llm/llm.proto` - Separate LLM service
  - `LLMService.Generate(LLMRequest) returns (stream LLMResponse)`
  - `LLMRequest` has: `job_id`, `prompt`, `model_id`, `max_tokens`, `steering`
  - `LLMResponse` has: `job_id`, `content` (NOT `output_text`)
  - **No** `Ping()`, `SetEnergyMode()`, `WakeWorker()`, `GenerateStream()` methods

- `proto/fluxibri/orchestrator/grpc_api.proto` - Orchestrator service
  - `Orchestrator.Ask(QueryRequest) returns (QueryResponse)`
  - `QueryRequest` has: `session_id`, `query_text`, `top_k`, `max_tokens`, `mode`
  - **No** `LLMService` embedded

- `proto/fluxibri/voice/voice.proto` - Voice service redesign
  - `TranscribeAudioRequest` now requires `AudioBlob` object (not file path)
  - `AudioBlob` has: `data` (bytes), `encoding`, `sample_rate_hz`, `channels`
  - Response changed: `transcript`, `detected_language`, `confidence` (no `segments` array)

### Why This Happened

The proto definitions were refactored to separate concerns:
1. **LLM service** - Core language model inference (moved to `proto/fluxibri/llm/`)
2. **Orchestrator service** - High-level orchestration, context retrieval, multi-backend routing
3. **Voice service** - Audio transcription/synthesis (API standardized to use binary blobs)

The CLI code was not updated to match the new proto structure.

## Affected Files

### Critical Path (Blocks Build)

1. **cmd/fluxibri/commands/ask.go** (2 errors)
   - Line 202: `&llmpb.GenerateRequest{...}` → Should be `&llmpb.LLMRequest{...}`
   - Line 206: `resp.GetOutputText()` → Should be `resp.GetContent()`
   - Old unary RPC → New streaming RPC pattern

2. **cmd/fluxibri/commands/voice.go** (8 errors)
   - Lines 143-147: Unknown fields `AudioPath`, `Language`, `Prompt`, `SampleRate`, `Channels`
   - Need to load file into `AudioBlob` first
   - Lines 152-153: `resp.GetSegments()` → Response no longer has segments

3. **cmd/fluxibri/main.go** (10+ errors)
   - Line 1850: `pb.NewLLMServiceClient(oc)` → Should be `llmpb.NewLLMServiceClient(oc)` OR `pb.NewOrchestratorClient(oc)`
   - Lines 3395, 3625, 3683, 3723: Same issue (6 occurrences total)
   - Line 3726: `&pb.GenerateRequest{...}` → Should be `&llmpb.LLMRequest{...}`
   - Deprecated methods: `Ping()`, `SetEnergyMode()`, `WakeWorker()`, `GenerateStream()`

4. **cmd/fluxibri/tui_monitor.go** (4 errors)
   - Line 39: `pb.LLMServiceClient` → Should be `pb.OrchestratorClient` or `llmpb.LLMServiceClient`
   - Lines 73, 98, 360: Factory function signatures need update
   - Line 257: `cl.Ping()` → Method doesn't exist on new service

### Test Files (May Break)

5. **cmd/fluxibri/tui_monitor_test.go**
   - Line 66: `stubLLMClient.Generate()` signature changed
   - Line 70: `GenerateStream()` method removed
   - Lines 143, 184: Factory function signatures

## Required Fixes

### Fix 1: Update ask.go (Simple - Streaming API)

**File**: `cmd/fluxibri/commands/ask.go`

**Before** (lines 200-208):
```go
if askRaw {
    client := llmpb.NewLLMServiceClient(conn)
    resp, err := client.Generate(ctx, &llmpb.GenerateRequest{Prompt: question, Translate: askTranslate, Role: "user"})
    if err != nil {
        return err
    }
    fmt.Println(strings.TrimSpace(resp.GetOutputText()))
    return nil
}
```

**After**:
```go
if askRaw {
    client := llmpb.NewLLMServiceClient(conn)
    stream, err := client.Generate(ctx, &llmpb.LLMRequest{Prompt: question})
    if err != nil {
        return err
    }
    // Read streaming response
    for {
        resp, err := stream.Recv()
        if err == io.EOF {
            break
        }
        if err != nil {
            return err
        }
        fmt.Print(resp.GetContent())
    }
    fmt.Println()
    return nil
}
```

**Changes**:
- `GenerateRequest` → `LLMRequest` (removed `Translate`, `Role` fields)
- Unary RPC → Streaming RPC (`stream.Recv()` loop)
- `GetOutputText()` → `GetContent()`

### Fix 2: Update voice.go (Medium - File Loading)

**File**: `cmd/fluxibri/commands/voice.go`

**Before** (lines 141-159):
```go
client := voicepb.NewVoiceServiceClient(conn)
resp, err := client.TranscribeAudio(ctx, &voicepb.TranscribeAudioRequest{
    AudioPath:  req.FilePath,
    Language:   req.Language,
    Prompt:     req.Prompt,
    SampleRate: int32(req.SampleRate),
    Channels:   int32(req.Channels),
})
if err != nil {
    return "", nil, err
}
segs := make([]Segment, 0, len(resp.GetSegments()))
for _, seg := range resp.GetSegments() {
    segs = append(segs, Segment{...})
}
return resp.GetTranscript(), segs, nil
```

**After**:
```go
// Load audio file into memory
audioData, err := os.ReadFile(req.FilePath)
if err != nil {
    return "", nil, fmt.Errorf("failed to read audio file: %w", err)
}

// Create AudioBlob
audioBlob := &voicepb.AudioBlob{
    Data:         audioData,
    Encoding:     voicepb.AudioEncoding_AUDIO_ENCODING_LINEAR16,
    SampleRateHz: int32(req.SampleRate),
    Channels:     int32(req.Channels),
}

client := voicepb.NewVoiceServiceClient(conn)
resp, err := client.TranscribeAudio(ctx, &voicepb.TranscribeAudioRequest{
    Audio:        audioBlob,
    LanguageHint: req.Language,
})
if err != nil {
    return "", nil, err
}

// Response no longer has segments array
return resp.GetTranscript(), nil, nil
```

**Changes**:
- Load file into `[]byte` first
- Create `AudioBlob` with binary data
- `AudioPath`, `Language`, `Prompt` → `Audio`, `LanguageHint`
- Remove segment parsing (no longer provided)

### Fix 3: Update main.go (Complex - Service Migration)

**File**: `cmd/fluxibri/main.go`

**Strategy**: Determine which service each call should use:

| Current Code                                        | Purpose           | Should Use                        | New Method               |
| --------------------------------------------------- | ----------------- | --------------------------------- | ------------------------ |
| `pb.NewLLMServiceClient(oc)` + `Ping()`             | Health check      | `pb.NewOrchestratorClient(oc)`    | `Ask()` with test query  |
| `pb.NewLLMServiceClient(conn)` + `SetEnergyMode()`  | Energy management | **DEPRECATED** - Remove or stub   |
| `pb.NewLLMServiceClient(conn)` + `WakeWorker()`     | Wake-on-LAN       | **DEPRECATED** - Remove or stub   |
| `pb.NewLLMServiceClient(conn)` + `GenerateStream()` | LLM inference     | `llmpb.NewLLMServiceClient(conn)` | `Generate()` (streaming) |

**Example Fix** (lines 1847-1856):
```go
// Before
cl := pb.NewLLMServiceClient(oc)
pc, cancelP := context.WithTimeout(context.Background(), config.HealthCheckTimeout())
_, err = cl.Ping(pc, &pb.PingRequest{})
cancelP()

// After
cl := pb.NewOrchestratorClient(oc)
pc, cancelP := context.WithTimeout(context.Background(), config.HealthCheckTimeout())
_, err = cl.Ask(pc, &pb.QueryRequest{QueryText: "test"})
cancelP()
```

**Deprecated Methods** (lines 3620-3730):
- `SetEnergyMode()` - Remove or replace with config update
- `WakeWorker()` - Move to separate admin tool or remove
- `GenerateStream()` - Migrate to `llmpb.LLMService.Generate()` streaming

### Fix 4: Update tui_monitor.go (Medium - Type Changes)

**File**: `cmd/fluxibri/tui_monitor.go`

**Before** (lines 39, 73, 98):
```go
type monitorModel struct {
    orchClient    pb.LLMServiceClient
    // ...
}

type orchFactoryFunc func(ctx context.Context, addr string) (pb.LLMServiceClient, pb.NodeRegistryClient, *grpc.ClientConn, error)

func defaultOrchestratorFactory(ctx context.Context, addr string) (pb.LLMServiceClient, pb.NodeRegistryClient, *grpc.ClientConn, error) {
    // ...
    return pb.NewLLMServiceClient(conn), pb.NewNodeRegistryClient(conn), conn, nil
}
```

**After**:
```go
type monitorModel struct {
    orchClient    pb.OrchestratorClient  // Changed from LLMServiceClient
    // ...
}

type orchFactoryFunc func(ctx context.Context, addr string) (pb.OrchestratorClient, pb.NodeRegistryClient, *grpc.ClientConn, error)

func defaultOrchestratorFactory(ctx context.Context, addr string) (pb.OrchestratorClient, pb.NodeRegistryClient, *grpc.ClientConn, error) {
    // ...
    return pb.NewOrchestratorClient(conn), pb.NewNodeRegistryClient(conn), conn, nil
}
```

**Line 257** (Ping call):
```go
// Before
_, err = cl.Ping(pc, &pb.PingRequest{})

// After
_, err = cl.Ask(pc, &pb.QueryRequest{QueryText: "test"})
```

## Migration Strategy

### Phase 1: Immediate Fixes (Critical Path)
1. ✅ Add `llmpb` import to `main.go`: `llmpb "github.com/mfahsold/fluxibri_core/proto/fluxibri/llm"`
2. ✅ Add `os` import to `voice.go` for `os.ReadFile()`
3. Fix `ask.go` streaming API (10 lines)
4. Fix `voice.go` AudioBlob API (15 lines)
5. Fix `main.go` service client types (6 occurrences)
6. Fix `tui_monitor.go` factory functions (4 occurrences)

**Estimated Time**: 30-45 minutes  
**Outcome**: CLI builds successfully

### Phase 2: Remove Deprecated Commands (Optional)
1. Comment out or remove `SetEnergyMode` command logic
2. Comment out or remove `WakeWorker` command logic
3. Update help text to reflect removed commands

**Estimated Time**: 15 minutes  
**Outcome**: Clean deprecated code

### Phase 3: Update Tests (Required for CI/CD)
1. Fix `tui_monitor_test.go` stub implementations
2. Update test assertions for new response types
3. Add streaming API tests

**Estimated Time**: 30 minutes  
**Outcome**: Tests pass

## Testing Checklist

After fixes:

- [ ] `go build ./cmd/fluxibri` succeeds
- [ ] `./scripts/quickstart.sh --build-only` completes
- [ ] `./fluxibri ask "hello"` works with orchestrator
- [ ] Voice transcription works (if audio test file available)
- [ ] TUI monitor launches without errors
- [ ] Docker images build and push to ghcr.io
- [ ] Multi-node deployment works with new images

## Workaround (Temporary)

**If immediate ghcr.io push is needed before fixes**:

Use laptop's working images:
```bash
# On laptop (has working Fluxibri images)
export GHCR_TOKEN='ghp_...'
echo "$GHCR_TOKEN" | docker login ghcr.io -u mfahsold --password-stdin

# Tag and push existing images
for service in orchestrator api_server retriever worker_small worker_big; do
  docker tag localhost:5000/fluxibri-${service}:latest ghcr.io/mfahsold/fluxibri-${service}:latest
  docker push ghcr.io/mfahsold/fluxibri-${service}:latest
done

# On Pi: Pull from ghcr.io
docker pull ghcr.io/mfahsold/fluxibri-orchestrator:latest
```

## References

- Proto definitions: `proto/fluxibri/{llm,orchestrator,voice}/`
- Generated code: `proto/fluxibri/*/` (after `scripts/generate_proto.sh`)
- Build script: `scripts/quickstart.sh`
- Related commits:
  - `ec427ef2` - "docs: add front matter to K3s guides and update llama.cpp submodule"
  - `291fc59a` - "fix(scripts): make Python protobuf generation optional and adjust proto file paths"

## Next Steps

1. **Immediate**: Continue with Option C (fix code now)
2. **Short-term**: Complete Phase 1 fixes to unblock ghcr.io workflow
3. **Medium-term**: Clean up deprecated commands (Phase 2)
4. **Long-term**: Update all tests (Phase 3)

---

**Created**: 2025-11-04  
**Author**: AI Agent (Copilot)  
**Context**: Multi-node K3s deployment blocked by CLI build failures
