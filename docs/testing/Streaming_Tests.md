# Streaming Tests Documentation

## Overview

This document outlines the streaming functionality tests implemented to validate token-by-token streaming in Fluxibri's API server. These tests prevent regressions from the original context cancellation bug that caused streams to abort after only 47µs.

## Test Architecture

### Components

1. **Unit Test**: `cmd/api_server/main_test.go:TestStreamingContextLifetime`
   - Fast, isolated test that verifies context lifetime
   - Uses mock gRPC server with controlled delays
   - Validates timing constraints to catch context cancellation

2. **Integration Test**: `tests/integration/streaming_test.go:TestOpenWebUIStreaming`
   - End-to-end test requiring running orchestrator stack
   - Validates OpenAI-compatible SSE format
   - Tests full HTTP request/response cycle

### Test Scenarios

#### Context Cancellation Bug (Original Issue)

The original bug occurred because `defer cancel()` was executed immediately after gRPC stream initiation, before the async `SetBodyStreamWriter` could consume tokens. This caused 47µs timeouts.

**Fixed Pattern:**
```go
// BEFORE (Broken)
c, cancel := context.WithTimeout(...)
defer cancel()  // Executes immediately
stream, err := client.GenerateStream(c, ...)
ctx.SetBodyStreamWriter(func(...) {
    // Context already cancelled!
})

// AFTER (Fixed)
c, cancel := context.WithTimeout(...)
stream, err := client.GenerateStream(c, ...)
ctx.SetBodyStreamWriter(func(...) {
    defer cancel()  // Cancels only after stream processing
})
```

## Running Tests

### Unit Tests

Run streaming unit tests only:

```bash
cd cmd/api_server
go test -v -run TestStreamingContextLifetime
```

### Integration Tests

Integration tests require a running orchestrator stack:

```bash
# Start required services (adjust as needed)
docker compose -f deploy/compose/docker-compose.yml up -d orchestrator redis

# Run integration tests
INTEGRATION_TEST=1 go test -v ./tests/integration/streaming_test.go
```

### Combined Test Target

Use the provided Makefile target for both:

```bash
make test-streaming
```

This runs:
1. `cd cmd/api_server && go test -v -run TestStreamingContextLifetime`
2. `INTEGRATION_TEST=1 go test -v ./tests/integration/streaming_test.go`

## Test Validation Criteria

### Unit Test Assertions

- **Multiple Chunks**: Must receive ≥3 token chunks (Hello/World/!)
- **Minimum Duration**: ≥200ms (prevents <47µs immediate cancellation)
- **Maximum Duration**: <5s (prevents hanging tests)
- **Progression Guarantee**: Slow server (100ms delays) ensures timing validation

### Integration Test Assertions

- **HTTP Status**: 200 OK
- **Content-Type**: `text/event-stream`
- **SSE Format**: `data: {...}` lines ending with `data: [DONE]`
- **OpenAI Compatibility**:
  - `object: "chat.completion.chunk"`
  - `choices[0].delta.content` contains tokens
- **Reasonable Timing**: 200ms-10s duration range
- **Incremental Tokens**: Detects token-by-token streaming

## Failure Patterns

### Context Cancellation (Bug #1)

Symptoms:
- Stream completes in <100µs
- `TestStreamingContextLifetime` fails minimum duration check
- Integration test shows instant completion

**Root Cause:** `defer cancel()` executed before stream consumption

### SSE Format Issues (Bug #2)

Symptoms:
- Valid HTTP but malformed SSE
- Missing `[DONE]` termination
- JSON parsing errors

**Root Cause:** Incorrect SSE formatting in response writer

### Performance Regressions

Symptoms:
- Streams take >10s in integration tests
- High latency indicates queueing/bottleneck issues

## Acceptance Criteria

✅ **Context Lifetime**: Streams run ≥200ms (not instantly cancelled)
✅ **Token Streaming**: Multiple token chunks delivered incrementally
✅ **SSE Compliance**: Valid Server-Sent Events format
✅ **OpenAI Compatibility**: Standard `chat.completion.chunk` format
✅ **CI Integration**: Tests run in automated pipelines
✅ **Documentation**: This guide maintained and accurate

## CI/CD Integration

Tests are designed for different environments:

### Local Development

- All tests run with `make test-streaming`
- Integration tests skipped unless `INTEGRATION_TEST=1`

### CI Pipeline

- Unit tests run on all PRs
- Integration tests run on main branch and release tags
- Environment setup handled by CI scripts

### Containerized Testing

Integration tests use `localhost:8100` and can run in containers with proper port mapping.

## Debugging

### Test Logs

Enable verbose output:

```bash
go test -v ./tests/integration/streaming_test.go
```

Look for:
- `✅ Detected incremental token streaming`
- `✅ Streaming integration test passed: X chunks in Y`

### Common Issues

1. **Port Conflicts**: Ensure 8100 is available or adjust test constants
2. **Service Unavailable**: Verify orchestrator health with `/health` endpoint
3. **Timeout Issues**: Check network latency and service responsiveness
4. **SSL/TLS Mismatch**: Use correct `GRPC_INSECURE` settings

## Maintenance

- Review test timing constants quarterly
- Update mock server tokens for varying response lengths
- Audit integration test assumptions when changing API contracts
- Maintain integration test documentation alongside code changes
