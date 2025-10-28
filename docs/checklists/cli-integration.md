> **Relevance assessment (2025-10-23):** Still valid for gRPC CLI
> wiring; update once HTTP backend adapters expose equivalent CLI
> helpers.

# CLI Integration Guide: Ask Command to Cascade

**Date:** October 23, 2025 **Purpose:** Wire the `ask` CLI command to
your cascade implementation **Status:** Implementation ready

# # Overview

You now have: 1. ✅ **Cascade orchestration**
(`pkg/orchestrator/worker_cascade.go`) 2. ✅ **Inference clients**
(`pkg/orchestrator/inference_client.go`, `localai_client.go`) 3. ✅
**CLI skeleton** (`cmd/ask/main.go`) 4. ✅ **Test framework**
(`test_cascade.py`)

**Next step:** Wire them together in 3 steps.

------------------------------------------------------------------------

# # Step 1: Wire CLI to Orchestrator (30 minutes)

# ## 1a. Create gRPC Client Wrapper

Create `pkg/cli/client.go`:

``` go
package cli

import (
    "context"
    "time"
    "google.golang.org/grpc"
    pb "github.com/mfahsold/fluxibri_core/pkg/proto/orchestrator"
)

// OrchestratorClient wraps the gRPC connection
type OrchestratorClient struct {
    conn   *grpc.ClientConn
    client pb.OrchestratorClient
}

// NewClient creates a new orchestrator client
func NewClient(addr string, timeout time.Duration) (*OrchestratorClient, error) {
    ctx, cancel := context.WithTimeout(context.Background(), timeout)
    defer cancel()

    conn, err := grpc.DialContext(ctx, addr, grpc.WithInsecure())
    if err != nil {
        return nil, err
    }

    return &OrchestratorClient{
        conn:   conn,
        client: pb.NewOrchestratorClient(conn),
    }, nil
}

// Query sends a query to the orchestrator
func (c *OrchestratorClient) Query(ctx context.Context, query string, backend string) (string, error) {
    req := &pb.QueryRequest{
        Query:        query,
        Backend:      backend,
        QueryOptions: &pb.QueryOptions{Timeout: 30},
    }

    resp, err := c.client.Query(ctx, req)
    if err != nil {
        return "", err
    }

    return resp.Answer, nil
}

// Close closes the connection
func (c *OrchestratorClient) Close() error {
    return c.conn.Close()
}
```

# ## 1b. Update `cmd/ask/main.go` with Real Implementation

Replace the placeholder in the existing file with:

``` go
// queryOrchestrator sends the query to the orchestrator via gRPC
func queryOrchestrator(ctx context.Context, query string, backend string, verbose bool) (string, error) {
    client, err := cli.NewClient("localhost:9000", 30*time.Second)
    if err != nil {
        return "", fmt.Errorf("failed to connect to orchestrator: %w", err)
    }
    defer client.Close()

    start := time.Now()
    response, err := client.Query(ctx, query, backend)
    if err != nil {
        return "", fmt.Errorf("query failed: %w", err)
    }

    duration := time.Since(start)

    var result string
    if verbose {
        result = fmt.Sprintf("[DEBUG] Duration: %dms\n", duration.Milliseconds())
    }
    result += response

    return result, nil
}
```

------------------------------------------------------------------------

# # Step 2: Update Cascade to Expose gRPC Service

# ## 2a. Modify `pkg/orchestrator/worker_cascade.go`

Add a gRPC handler method:

``` go
// QueryWithCascade is the gRPC entry point for queries
func (o *Orchestrator) QueryWithCascade(ctx context.Context, query string, backend string) (string, error) {
    // Step 1: Analyze query complexity
    metadata := analyzeQuery(query)

    // Step 2: Select initial tier
    tier := selectWorkerTier(metadata)

    // Step 3: Execute cascade if needed
    result, err := executeWorkerCascade(ctx, query, tier, metadata, backend)
    if err != nil {
        return "", err
    }

    return result.Answer, nil
}
```

# ## 2b. Create gRPC Service Handler

Create `pkg/grpc/orchestrator_service.go`:

``` go
package grpc

import (
    "context"
    "github.com/mfahsold/fluxibri_core/pkg/orchestrator"
    pb "github.com/mfahsold/fluxibri_core/pkg/proto/orchestrator"
)

// OrchestratorService implements the orchestrator gRPC service
type OrchestratorService struct {
    orchestrator *orchestrator.Orchestrator
    pb.UnimplementedOrchestratorServer
}

// Query handles incoming queries
func (s *OrchestratorService) Query(ctx context.Context, req *pb.QueryRequest) (*pb.QueryResponse, error) {
    answer, err := s.orchestrator.QueryWithCascade(ctx, req.Query, req.Backend)
    if err != nil {
        return nil, err
    }

    return &pb.QueryResponse{
        Answer:  answer,
        Success: true,
    }, nil
}
```

------------------------------------------------------------------------

# # Step 3: Update Build System

# ## 3a. Build the `ask` CLI

``` bash
cd /home/codeai/fluxibri_core
go build -o ask_bin ./cmd/ask
```

# ## 3b. Test the Integration

``` bash
# Start services
docker compose -f deploy/compose/docker-compose.yml up -d redis localai

# Start orchestrator (Terminal 1)
export FLUXIBRI_BACKEND=localai LOG_LEVEL=debug
./orchestrator_bin

# Test ask CLI (Terminal 2)
./ask_bin "What is 2+2?"
./ask_bin -backend localai -v "Explain neural networks"
./ask_bin -i  # Interactive mode
```

------------------------------------------------------------------------

# # Integration Workflow

    User Input (CLI)
        ↓
    cmd/ask/main.go (CLI parsing)
        ↓
    pkg/cli/client.go (gRPC connection)
        ↓
    localhost:9000 (orchestrator service)
        ↓
    pkg/orchestrator/worker_cascade.go (cascade logic)
        ↓
    selectWorkerTier() → micro/small/big
        ↓
    executeWorkerCascade() → escalate if needed
        ↓
    pkg/orchestrator/inference_client.go (LocalAI/Ollama)
        ↓
    Model response
        ↓
    Back to CLI
        ↓
    Display to user

------------------------------------------------------------------------

# # Wiring to Cline

# ## Option 1: Direct Terminal Testing

**Terminal 1 - Start Orchestrator:**

``` bash
export FLUXIBRI_BACKEND=localai LOG_LEVEL=debug
./orchestrator_bin
```

**Terminal 2 - Use Ask CLI (Cline can monitor this):**

``` bash
# Simple query
./ask_bin "What is 2+2?"

# Complex query with cascade
./ask_bin -v "Design a system for real-time sentiment analysis"

# Interactive mode
./ask_bin -i
> What is AI?
> Explain machine learning
> exit
```

# ## Option 2: Cline Extension Integration

Create `.vscode/tasks.json` entry for running queries:

``` json
{
  "label": "Ask Query",
  "type": "shell",
  "command": "./ask_bin",
  "args": ["${input:queryInput}"],
  "problemMatcher": [],
  "inputs": [
    {
      "id": "queryInput",
      "type": "promptString",
      "description": "Enter your query"
    }
  ]
}
```

**Usage in Cline:** 1. Open command palette 2. Select "Tasks: Run Task"
3. Choose "Ask Query" 4. Enter your question 5. View response in Cline
terminal

------------------------------------------------------------------------

# # File Structure After Integration

    /home/codeai/fluxibri_core/
    ├── cmd/
    │   ├── ask/
    │   │   └── main.go           ← New CLI entry point
    │   └── orchestrator/
    │       └── main.go           ← Updated to include gRPC service
    ├── pkg/
    │   ├── orchestrator/
    │   │   ├── worker_cascade.go ← Add QueryWithCascade method
    │   │   ├── inference_client.go
    │   │   ├── localai_client.go
    │   │   └── answer_quality.go
    │   ├── cli/
    │   │   └── client.go         ← New gRPC wrapper
    │   └── grpc/
    │       └── orchestrator_service.go ← New gRPC service
    └── ask_bin                   ← Compiled CLI (39M)

------------------------------------------------------------------------

# # Testing After Integration

# ## Manual Test

``` bash
# Query with automatic tier selection
./ask_bin "hello world"

# Query with verbose logging
./ask_bin -v "complex question"

# Query with specific backend
./ask_bin -backend localai "your query"

# Interactive mode with multiple queries
./ask_bin -i
> query 1
> query 2
> exit
```

# ## Integration Test

``` bash
# Run full test suite with CLI
python3 test_cascade.py --scenario all

# Check metrics after CLI queries
curl http://localhost:9000/metrics | grep fluxibri_
```

------------------------------------------------------------------------

# # Configuration

# ## Environment Variables for CLI

``` bash
# Backend selection
export FLUXIBRI_BACKEND=localai  # or ollama

# Logging
export LOG_LEVEL=debug           # or info, warn, error

# Orchestrator address (if not localhost)
export ORCHESTRATOR_ADDR=localhost:9000

# Request timeout
export REQUEST_TIMEOUT=30s
```

# ## `.env` Integration

``` bash
# .env
FLUXIBRI_BACKEND=localai
LOG_LEVEL=info
ORCHESTRATOR_ADDR=localhost:9000
REQUEST_TIMEOUT=30s
```

------------------------------------------------------------------------

# # Troubleshooting

# ## Problem: "connection refused" on port 9000

**Solution:**

``` bash
# Check if orchestrator is running
ps aux | grep orchestrator_bin

# Check if port is listening
lsof -i :9000

# Start orchestrator
./orchestrator_bin
```

# ## Problem: "gRPC error" in ask_bin

**Solution:**

``` bash
# Check orchestrator logs
tail -50 orchestrator.log

# Verify services are healthy
python3 test_cascade.py --check-services

# Rebuild CLI
go build -o ask_bin ./cmd/ask
```

# ## Problem: Timeout on complex queries

**Solution:**

``` bash
# Increase timeout
./ask_bin -timeout 60s "complex query"

# Or set in environment
export REQUEST_TIMEOUT=60s
./ask_bin "complex query"
```

------------------------------------------------------------------------

# # Next Steps

# ## Immediate (After Integration)

1.  ✅ Create gRPC client wrapper (`pkg/cli/client.go`)
2.  ✅ Add `QueryWithCascade` to orchestrator
3.  ✅ Build `ask_bin` CLI
4.  ✅ Test basic queries
5.  ✅ Test cascade escalation

# ## Short-term (This week)

1.  Add metrics tracking to CLI
2.  Implement streaming responses
3.  Add query history
4.  Wire Cline tasks for quick testing

# ## Medium-term (This sprint)

1.  Web UI for query interface
2.  Query result caching
3.  Advanced filtering options
4.  Analytics dashboard

------------------------------------------------------------------------

# # Summary

**You now have a clear path to:** 1. Accept user queries from terminal
2. Route them through cascade logic 3. Return results with tier
information 4. Integrate with Cline for workflow

**Quick commands to get started:**

``` bash
# Build the CLI
go build -o ask_bin ./cmd/ask

# Start services
docker compose -f deploy/compose/docker-compose.yml up -d redis localai

# Start orchestrator
export FLUXIBRI_BACKEND=localai LOG_LEVEL=debug
./orchestrator_bin &

# Test CLI
./ask_bin "What is 2+2?"
./ask_bin -i  # Interactive mode
```

------------------------------------------------------------------------

**Status:** Ready to implement **Files needed:** 2 new Go files
(`cmd/ask/main.go` already created) **Estimated time:** 30 minutes to
full integration **Next action:** Create `pkg/cli/client.go` wrapper
