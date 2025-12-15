# LLM-D Orchestration Testing Guide

> **Legacy Notice (2025-11-11):** This procedure targets the deprecated
> llm-d stack. Fluxibri’s supported workflow now validates requests through
> the **KubeAI gateway** (production) and **Petals** (experimental). Use the
> updated smoke/integration steps documented in
> `docs/1_tutorials/complete_setup_guide.md`, consult the legacy index
> at `docs/7_archive/legacy_llmd/README.md`, and run the scripts under `scripts/test/`
> for current testing.

**Target:** Verify that Open Web UI correctly communicates with
Fluxibri's LLM-D orchestration, energy-aware backend selection, and RFC
7807 error handling.

------------------------------------------------------------------------

# # Test Environment Verification

Before running tests, verify the stack is healthy:

``` bash
# 1. Check all services running
docker compose ps
# All should show "Up" status

# 2. Verify network connectivity
docker network inspect fluxibri_default | grep -A5 "Containers"
# Should list: redis, ollama, ollama, orchestrator, api_server, retriever, open-webui

# 3. Check service discovery
docker exec fluxibri-redis-1 redis-cli KEYS "fluxibri:services:*"
# Should list registered services

# 4. Verify API endpoint health
curl -s http://localhost:8100/health | jq .
# Should return: {"status":"ok","version":"v0.0.1"}
```

------------------------------------------------------------------------

# # Test Suite 1: OpenAI API Compatibility

# ## Test 1.1: Chat Completion (Basic)

**Objective:** Verify `/v1/chat/completions` endpoint works with OpenAI
client format

**Test Script:**

``` bash
# !/bin/bash

echo "=== Test 1.1: Basic Chat Completion ==="

response=$(curl -s -X POST http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer local" \
  -d '{
    "model": "mistral-7b",
    "messages": [
      {
        "role": "system",
        "content": "You are a helpful assistant. Keep responses under 100 words."
      },
      {
        "role": "user",
        "content": "What is 2+2?"
      }
    ],
    "stream": false,
    "temperature": 0.7,
    "max_tokens": 100
  }')

# Verify response structure
echo "$response" | jq '
  {
    has_id: (.id != null),
    has_choices: (.choices != null and (.choices | length) > 0),
    has_usage: (.usage != null),
    finish_reason: .choices[0].finish_reason,
    prompt_tokens: .usage.prompt_tokens,
    completion_tokens: .usage.completion_tokens
  }
'

# Expected output:
# {
# "has_id": true,
# "has_choices": true,
# "has_usage": true,
# "finish_reason": "stop",
# "prompt_tokens": 42,
# "completion_tokens": 15
# }

# PASS/FAIL criteria
if echo "$response" | jq -e '.choices[0].message.content' >/dev/null 2>&1; then
  echo "✅ PASS: Response contains assistant message"
else
  echo "❌ FAIL: Missing message content"
  echo "Full response: $response"
  exit 1
fi
```

**Expected Outcome:** - Response time: 2-5 seconds (model cached) -
Content includes answer about "2+2" - Usage stats show token counts -
`finish_reason`: "stop" or "length"

------------------------------------------------------------------------

# ## Test 1.2: Streaming Response

**Objective:** Verify Server-Sent Events (SSE) streaming works

**Test Script:**

``` bash
# !/bin/bash

echo "=== Test 1.2: Streaming Response ==="

echo "Requesting streaming response..."
response=$(curl -s -X POST http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "mistral-7b",
    "messages": [{"role": "user", "content": "Count from 1 to 5"}],
    "stream": true,
    "max_tokens": 50
  }' -N)

echo "$response" | head -20

# Expected output (SSE format):
# data: {"choices":[{"delta":{"content":"1"}}]}
# data: {"choices":[{"delta":{"content":","}}]}
# ...
# data: [DONE]

echo ""
if echo "$response" | grep -q "data: \[DONE\]"; then
  echo "✅ PASS: Stream completed successfully"
else
  echo "❌ FAIL: Stream did not complete"
  exit 1
fi
```

**Expected Outcome:** - Stream returns in chunks (delta format) - Each
line is valid SSE `data:` format - Stream ends with `[DONE]` - Total
latency: 5-15 seconds

------------------------------------------------------------------------

# # Test Suite 2: LLM-D Orchestration Verification

# ## Test 2.1: Query Complexity Classification

**Objective:** Verify orchestrator correctly classifies query complexity

**Test Script:**

``` bash
# !/bin/bash

echo "=== Test 2.1: Query Complexity Classification ==="

# Define test queries
declare -A test_cases=(
  ["simple"]="What is the weather?"
  ["moderate"]="Explain quantum computing in detail with examples"
  ["complex"]="Design a distributed cache system with consistency guarantees"
)

for query_type in "${!test_cases[@]}"; do
  query="${test_cases[$query_type]}"

  echo ""
  echo "Testing query type: $query_type"
  echo "Query: $query"

# Monitor orchestrator logs during request
  docker logs fluxibri-orchestrator-1 --tail=0 &
  LOG_PID=$!
  sleep 0.5

# Send request
  curl -s -X POST http://localhost:8100/v1/chat/completions \
    -H "Content-Type: application/json" \
    -d "{
      \"model\": \"mistral-7b\",
      \"messages\": [{\"role\": \"user\", \"content\": \"$query\"}],
      \"stream\": false,
      \"max_tokens\": 50
    }" > /dev/null

  sleep 1
  kill $LOG_PID 2>/dev/null

# Check logs for complexity classification
  echo "Orchestrator decision:"
  docker logs fluxibri-orchestrator-1 --tail=50 | grep -i "complexity\|backend\|cascade"
done

# Expected patterns:
# "Query complexity: 0.2 (simple)" → ollama default
# "Query complexity: 0.6 (moderate)" → ollama or cascade prepare
# "Query complexity: 0.9 (complex)" → Cascade: micro→small→big
```

**Expected Outcome:** - Simple queries: complexity \< 0.4 - Moderate
queries: 0.4-0.7 - Complex queries: \> 0.7 - Backend selection logged
for each query

------------------------------------------------------------------------

# ## Test 2.2: Cascade Fallback (Manual Simulation)

**Objective:** Verify fallback chain works when primary backend fails

**Procedure:**

``` bash
# !/bin/bash

echo "=== Test 2.2: Cascade Fallback Chain ==="

# Check current backend
current_backend=$(grep FLUXIBRI_BACKEND .env.local | cut -d= -f2)
echo "Current backend: $current_backend"

# Temporarily disable ollama
echo "Simulating ollama failure..."
docker compose pause ollama
sleep 2

# Try to send request
echo "Sending request while ollama is paused..."
response=$(curl -s -w "\n%{http_code}" -X POST http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "mistral-7b",
    "messages": [{"role": "user", "content": "Hi"}],
    "stream": false,
    "max_tokens": 50
  }')

http_code=$(echo "$response" | tail -1)
body=$(echo "$response" | head -1)

echo "HTTP Status: $http_code"

# Check for cascade fallback or error
if [ "$http_code" == "503" ]; then
  echo "$body" | jq '
    {
      type,
      title,
      status,
      detail
    }
  '
  echo "✅ Got RFC 7807 error (expected)"
elif [ "$http_code" == "200" ]; then
  echo "✅ PASS: Request succeeded via fallback backend"
  echo "$body" | jq '.choices[0].message.content'
else
  echo "❓ Unexpected status: $http_code"
fi

# Restore ollama
echo "Restoring ollama..."
docker compose unpause ollama
sleep 3
echo "✅ ollama restored"
```

**Expected Outcome:** - When ollama unavailable: Either cascade to
Ollama (if available) or return 503 - Response includes RFC 7807 error
details - Service recovers when ollama restarted

------------------------------------------------------------------------

# ## Test 2.3: Energy-Aware Backend Selection

**Objective:** Verify orchestrator respects energy signals

**Test Script:**

``` bash
# !/bin/bash

echo "=== Test 2.3: Energy-Aware Backend Selection ==="

# Define energy scenarios
declare -A energy_tests=(
  ["high_power"]="X-Energy-Solar: 2000"
  ["low_power"]="X-Energy-Battery: 10"
  ["budget_mode"]="X-Energy-Budget-Mode: true"
)

for scenario in "${!energy_tests[@]}"; do
  header_value="${energy_tests[$scenario]}"

  echo ""
  echo "Scenario: $scenario"
  echo "Header: $header_value"

# Send request with energy signal
  curl -s -X POST http://localhost:8100/v1/chat/completions \
    -H "Content-Type: application/json" \
    -H "$header_value" \
    -d '{
      "model": "mistral-7b",
      "messages": [{"role": "user", "content": "Hi"}],
      "stream": false,
      "max_tokens": 50
    }' | jq '.usage'

# Check orchestrator logs
  echo "Backend selection:"
  docker logs fluxibri-orchestrator-1 --tail=20 | grep -i "energy\|budget\|backend"
done

# Expected behavior:
# - high_power: Prefer faster backend (ollama)
# - low_power: Prefer efficient backend (Ollama)
# - budget_mode: Smallest/fastest model
```

**Expected Outcome:** - Energy signals received and logged - Backend
selection respects energy constraints - Response time varies by energy
scenario

------------------------------------------------------------------------

# # Test Suite 3: Open Web UI Integration

# ## Test 3.1: Web UI to API Communication

**Objective:** Verify Open Web UI correctly routes requests to Fluxibri
API

**Manual Test:**

1.  **Access Open Web UI**

        http://localhost:3000
        Login: admin / admin

2.  **Configure API Connection**

    - Go to Settings → Connections
    - Select "New connection" or "OpenAI"
    - Settings:
        - Base URL: `http://localhost:8100`
        - API Key: `local` (or leave empty)
        - Model: `mistral-7b`

3.  **Send Test Message**

    - Message: "Hello, what is 2+2?"
    - Expected response: \~4 seconds
    - Contains answer about "2+2"

4.  **Verify in Logs**

    ``` bash
# Watch API server logs
    docker logs fluxibri-api_server-1 -f

# Expected patterns:
# "POST /v1/chat/completions"
# "model: mistral-7b"
# "messages: [...]"
# "response: 200 OK"
    ```

# ## Test 3.2: Web UI Streaming

**Objective:** Verify real-time streaming display

**Manual Test:**

1.  **In Web UI, send long query**
    - Message: "Write a poem about artificial intelligence in 20
        lines"
2.  **Observe:**
    - Response appears gradually (word-by-word)
    - Not waiting for complete response before display
    - Can see thinking in real-time
3.  **Expected Timing:**
    - Start streaming: 1-2 seconds
    - Completion: 10-20 seconds total
    - No "loading spinner" after first data arrives

------------------------------------------------------------------------

# # Test Suite 4: Error Handling (RFC 7807)

# ## Test 4.1: Invalid JSON

**Objective:** Verify RFC 7807 error for malformed requests

**Test Script:**

``` bash
echo "=== Test 4.1: Invalid JSON Error Handling ==="

curl -s -X POST http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{ invalid json }' | jq '
  {
    type,
    title,
    status,
    detail,
    instance
  }
'

# Expected response:
# {
# "type": "validation-error",
# "title": "Invalid request format",
# "status": 400,
# "detail": "invalid character...",
# "instance": "/v1/chat/completions"
# }
```

# ## Test 4.2: Missing Required Fields

**Objective:** Verify validation error for missing "messages" field

**Test Script:**

``` bash
echo "=== Test 4.2: Missing Required Fields ==="

curl -s -X POST http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model": "mistral-7b"}' | jq '
  {
    type,
    title,
    status,
    detail,
    missing_field: .detail | match("(messages|model)").string
  }
'

# Expected: status 400, explains missing "messages" field
```

# ## Test 4.3: Service Unavailable

**Objective:** Verify 503 error when backends unavailable

**Test Script:**

``` bash
# !/bin/bash

echo "=== Test 4.3: Service Unavailable ==="

# Stop ollama and Ollama
docker compose stop ollama
docker compose stop ollama
sleep 2

# Send request
curl -s -w "\nStatus: %{http_code}\n" -X POST http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "mistral-7b",
    "messages": [{"role": "user", "content": "Hi"}],
    "stream": false,
    "max_tokens": 50
  }' | jq '
  {
    type,
    status,
    title,
    detail
  }
'

# Restore services
docker compose start ollama ollama

# Expected:
# - status: 503
# - type: "service-unavailable"
# - detail: "No backend available"
```

------------------------------------------------------------------------

# # Performance Baseline Tests

# ## Test 5.1: First Request (Cold Start)

**Objective:** Establish baseline for model loading time

**Test Script:**

``` bash
# !/bin/bash

echo "=== Test 5.1: Cold Start Performance ==="

# Restart services to clear memory cache
docker compose restart ollama

# Wait for ollama ready
sleep 10

# Measure first request
echo "Sending first request (model loading)..."
time curl -s -X POST http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "mistral-7b",
    "messages": [{"role": "user", "content": "test"}],
    "stream": false,
    "max_tokens": 50
  }' | jq '.usage'

# Expected:
# real    0m45.234s  (model loading: 30-60s)
# user    0m0.123s
# sys     0m0.045s
```

# ## Test 5.2: Warm Request (Model Cached)

**Objective:** Measure steady-state response time

**Test Script:**

``` bash
# !/bin/bash

echo "=== Test 5.2: Warm Request Performance ==="

# Run 5 requests
for i in {1..5}; do
  echo ""
  echo "Request #$i:"
  time curl -s -X POST http://localhost:8100/v1/chat/completions \
    -H "Content-Type: application/json" \
    -d "{
      \"model\": \"mistral-7b\",
      \"messages\": [{\"role\": \"user\", \"content\": \"request $i\"}],
      \"stream\": false,
      \"max_tokens\": 50
    }" > /dev/null
done

# Expected:
# Request #1-5: real 0m2-5s (model cached)
# Times should stabilize after request 2-3
```

# ## Test 5.3: Throughput (Parallel Requests)

**Objective:** Verify parallel request handling

**Test Script:**

``` bash
# !/bin/bash

echo "=== Test 5.3: Parallel Request Throughput ==="

# Send 5 concurrent requests
echo "Sending 5 parallel requests..."
time for i in {1..5}; do
  (
    curl -s -X POST http://localhost:8100/v1/chat/completions \
      -H "Content-Type: application/json" \
      -d "{
        \"model\": \"mistral-7b\",
        \"messages\": [{\"role\": \"user\", \"content\": \"parallel request $i\"}],
        \"stream\": false,
        \"max_tokens\": 50
      }" > /tmp/response_$i.json
  ) &
done
wait

# Check responses
for i in {1..5}; do
  echo "Response $i:"
  jq '.usage' /tmp/response_$i.json
done

# Expected:
# 5 requests complete in ~5-10 seconds (not 25 seconds sequential)
# All responses valid and complete
```

------------------------------------------------------------------------

# # Test Results Template

Create `ORCHESTRATION_TEST_RESULTS.md` with:

``` markdown
# LLM-D Orchestration Test Results

**Date:** [date]
**Stack Version:** v0.0.1
**Test Duration:** [X hours]

# # Test Execution Summary

| Test Suite         | Tests  | Passed | Failed | Status         |
| ------------------ | ------ | ------ | ------ | -------------- |
| API Compatibility  | 2      | 2      | 0      | ✅ PASS         |
| Orchestration      | 3      | 3      | 0      | ✅ PASS         |
| Web UI Integration | 2      | 2      | 0      | ✅ PASS         |
| Error Handling     | 3      | 3      | 0      | ✅ PASS         |
| Performance        | 3      | 3      | 0      | ✅ PASS         |
| **TOTAL**          | **13** | **13** | **0**  | **✅ ALL PASS** |

# # Detailed Results

[Include output from each test...]

# # Performance Metrics

- **Cold start:** 45s (model loading)
- **Warm request:** 2-5s (cached)
- **Streaming latency:** <2s to first token
- **Throughput:** 5 concurrent requests in 8s
- **Error rate:** 0%

# # Recommendations

[Any issues, improvements, or deployment notes]
```

------------------------------------------------------------------------

# # Quick Test Automation

Save as `test_orchestration.sh`:

``` bash
# !/bin/bash

set -e

echo "🧪 Starting LLM-D Orchestration Tests..."
echo "================================================"

# Run all tests
./test_1_1_basic_completion.sh
./test_1_2_streaming.sh
./test_2_1_complexity.sh
./test_2_3_energy.sh
./test_3_1_webui.sh
./test_4_1_errors.sh
./test_5_1_performance.sh

echo ""
echo "================================================"
echo "✅ All tests completed!"
```

Make executable:

``` bash
chmod +x test_orchestration.sh
./test_orchestration.sh
```

------------------------------------------------------------------------

# # Reference Documents

-   **Complete Setup Guide:**
    `docs/how-to/quickstart/COMPLETE_SETUP_GUIDE.md`
-   **Graceful Shutdown:**
    `docs/7_archive/reviews/GRACEFUL_SHUTDOWN_ANALYSIS.md`
-   **API Reference:** `API_REFERENCE.md`
-   **Architecture:** `DELTA_ANALYSIS.md`
