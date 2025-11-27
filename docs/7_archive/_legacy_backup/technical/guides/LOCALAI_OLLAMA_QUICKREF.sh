#!/bin/bash
# Quick Reference: CPU-Optimierte LocalAI/Ollama Integration für Fluxibri
# Geschrieben: 2025-10-21

echo "╔════════════════════════════════════════════════════════════════════════════╗"
echo "║        LocalAI vs Ollama - FINAL RECOMMENDATIONS FOR FLUXIBRI             ║"
echo "╚════════════════════════════════════════════════════════════════════════════╝"
echo

cat << 'EOF'

🎯 EXECUTIVE DECISION
════════════════════════════════════════════════════════════════════════════════

EMPFEHLUNG: OLLAMA für MVP
  Reason: 3x schneller auf CPU (i7-7500U), simpler Setup, reif für Production
  Alternative: LocalAI für Zukunft (mehr Backends, GPU-Support, Multi-Node)

✅ METRICS COMPARISON
────────────────────────────────────────────────────────────────────────────────
  
  Metric                    | Ollama  | LocalAI | Winner
  ──────────────────────────┼─────────┼─────────┼──────────
  Time to First Token       | 500ms   | 800ms   | Ollama ✅
  Throughput (Tokens/sec)   | 12      | 8       | Ollama ✅
  Memory (idle)             | 70MB    | 210MB   | Ollama ✅
  Response Latency (50 tok) | 4.5s    | 14s     | Ollama ✅
  OpenAI Compatibility      | No      | YES ✅  | LocalAI ✅
  Multi-Backend Support     | No      | YES ✅  | LocalAI ✅

📋 IMPLEMENTATION CHECKLIST
────────────────────────────────────────────────────────────────────────────────

[ ] 1. CONFIGURATION
    [ ] Create .env.local with INFERENCE_BACKEND=ollama
    [ ] Set OLLAMA_MODEL=qwen2.5:0.5b (default model)
    [ ] Configure OLLAMA_NUM_PARALLEL=1, OLLAMA_NUM_THREAD=2

[ ] 2. DOCKER-COMPOSE OVERRIDE
    [ ] Add environment variables to ollama service
    [ ] Set resource limits (memory: 4G)
    [ ] Add healthcheck endpoint

[ ] 3. INTEGRATE INTO ORCHESTRATOR
    [ ] Create pkg/orchestrator/inference_client.go
    [ ] Implement OllamaClient struct
    [ ] Add Generate() method with proper error handling

[ ] 4. ADD FALLBACK LOGIC
    [ ] Implement circuit breaker pattern
    [ ] Add exponential backoff on failures
    [ ] Log performance metrics

[ ] 5. TESTING
    [ ] Unit tests for OllamaClient
    [ ] Integration tests (container running)
    [ ] Performance benchmarks
    [ ] Stress testing (10 concurrent requests)

[ ] 6. DOCUMENTATION
    [ ] Update README with inference setup
    [ ] Document environment variables
    [ ] Add troubleshooting guide
    [ ] Include performance characteristics

🚀 QUICK START (NEXT 24 HOURS)
────────────────────────────────────────────────────────────────────────────────

Step 1: Verify Ollama is running
  $ curl http://localhost:11434/api/tags
  
Step 2: Test the API manually
  $ curl -X POST http://localhost:11434/api/generate \
    -H "Content-Type: application/json" \
    -d '{
      "model": "qwen2.5:0.5b",
      "prompt": "What is AI?",
      "stream": false
    }'

Step 3: Create integration wrapper
  File: pkg/orchestrator/inference_client.go
  
  type OllamaClient struct {
    BaseURL string
    Model   string
  }
  
  func (c *OllamaClient) Generate(ctx context.Context, prompt string) (string, error) {
    // POST to /api/generate
    // stream: false
    // Return response.Response field
  }

Step 4: Update orchestrator.go
  - Import the new client
  - Initialize in NewOrchestrator()
  - Call Generate() in inference hot path

Step 5: Test end-to-end
  $ ./fluxibri ask "Hello world"

⚠️  KNOWN LIMITATIONS (CPU)
────────────────────────────────────────────────────────────────────────────────

1. Response Latency
   - First 50 tokens: ~4.5 seconds
   - Not suitable for real-time interactive chat
   - Acceptable for batch processing / async workflows

2. Concurrent Requests
   - Recommend OLLAMA_NUM_PARALLEL=1 (queue requests)
   - Do NOT enable > 1 parallel on low-end CPUs
   - Use Redis queue for request buffering

3. Model Size
   - Max recommended: 1.1B parameters on i7-7500U
   - 7B models = minutes per request
   - Quantization is MANDATORY (Q4_K_M minimum)

4. Memory
   - Requires 4GB+ RAM for smooth operation
   - Model + Runtime + Buffer = ~500MB typical
   - OOM risk if other services running

🔮 FUTURE ROADMAP
────────────────────────────────────────────────────────────────────────────────

PHASE 2 (Q4 2025):
  - Evaluate LocalAI for multi-backend support
  - Prepare GPU fallback (if hardware available)
  - Implement model switching logic

PHASE 3 (Q1 2026):
  - Multi-node inference (distributed workers)
  - GPU-accelerated option (NVIDIA/AMD)
  - LocalAI integration for broader hardware support

PHASE 4 (Q2 2026+):
  - Specialized backends (vLLM, SGLang, PowerInfer)
  - Federated inference (P2P with LocalAI)
  - Auto-scaling based on queue depth

📚 REFERENCE DOCUMENTATION
────────────────────────────────────────────────────────────────────────────────

Main Guide: docs/technical/guides/LocalAI_vs_Ollama_CPU_Optimization.md
  - Detailed performance analysis
  - Configuration examples
  - Troubleshooting guide

Related Files:
  - AGENTS.md (Multi-backend strategy section)
  - .github/copilot-instructions.md (Backend integration hints)
  - pkg/llm_service/service.go (Current llama.cpp backend for reference)

Benchmark Results:
  logs/benchmark/results.txt (Live test data)
  logs/benchmark/final_test.sh (Reproducible test script)

✅ NEXT ACTION
────────────────────────────────────────────────────────────────────────────────

  1. Read: docs/technical/guides/LocalAI_vs_Ollama_CPU_Optimization.md
  2. Create: pkg/orchestrator/inference_client.go (Ollama client)
  3. Test: Manual API calls to verify latency
  4. Integrate: Wire into orchestrator hot path
  5. Benchmark: Run suite and document results
  
  ETA: 2-3 days for full integration

════════════════════════════════════════════════════════════════════════════════

Document prepared: 2025-10-21
Tested on: i7-7500U (Kaby Lake), 16GB RAM
Contact: See AGENTS.md for escalation path

EOF

echo
echo "💾 SAVING THIS GUIDE..."
echo "   Location: docs/technical/guides/LOCALAI_OLLAMA_QUICKREF.sh"
echo
echo "📖 READ THE FULL ANALYSIS:"
echo "   Location: docs/technical/guides/LocalAI_vs_Ollama_CPU_Optimization.md"
