#!/bin/bash

# ============================================================================
# AXERA NPU - DRIEST/KISS PATH TO ACTUAL NPU EXECUTION
# ============================================================================
# 
# STATUS (2025-10-27):
# ✅ SDK Headers: Available at /home/codeai/ax-llm/build/msp_3.6.2/out
# ✅ main_api Binary: SUCCESSFULLY BUILT (1.1 MB ARM64 executable)
# ✅ Runtime Libraries: Available at /home/codeai/ax-llm/build/msp_3.6.2/out/lib
#
# BLOCKER: No pre-compiled .axmodel files (Mistral-7B is not compiled for NPU)
#
# ============================================================================

# QUICK START - Verify Build Works
export LD_LIBRARY_PATH=/home/codeai/ax-llm/build/msp_3.6.2/out/lib:$LD_LIBRARY_PATH
/home/codeai/ax-llm/build/main_api --help

# Output:
# usage: /home/codeai/ax-llm/build/main_api [options] ...
# ✅ Binary works and can be invoked

# ============================================================================
# THE REAL CHALLENGE: Model Compilation
# ============================================================================
#
# main_api requires:
#   1. .axmodel files (compiled from ONNX via Axera compiler)
#   2. tokenizer service (HTTP server)
#   3. token embeddings (binary file)
#
# Current situation:
#   ✅ We have Mistral-7B in GGUF format (llama.cpp)
#   ❌ We need Mistral-7B in ONNX format
#   ❌ We need ONNX → .axmodel compilation (requires Axera compiler toolkit)
#
# ============================================================================

# THREE PATHS FORWARD
# ============================================================================

echo "
╔════════════════════════════════════════════════════════════════════════════╗
║                   AXERA NPU - THREE INTEGRATION PATHS                      ║
╚════════════════════════════════════════════════════════════════════════════╝
"

# PATH 1: SKIP MODEL COMPILATION - Use TinyLlama (Pre-compiled for NPU)
# ════════════════════════════════════════════════════════════════════════════
echo "
PATH 1: TinyLlama 1.1B (Pre-compiled .axmodel Available)
────────────────────────────────────────────────────────
Status: FASTEST (can start today)
Time: 2 hours
Result: Real NPU inference (TinyLlama, not Mistral)

Rationale:
  • Axera provides pre-built .axmodel for TinyLlama
  • No model compilation needed
  • Perfect for testing integration + benchmarking
  • Later: compile Mistral-7B when toolkit available

Implementation:
  1. Download TinyLlama .axmodel + embeddings
  2. Start tokenizer service (HTTP)
  3. Start main_api with TinyLlama models
  4. Integration tests with Fluxibri orchestrator
  5. Benchmark vs CPU llama.cpp baseline

Expected Throughput:
  • TinyLlama on CPU: 8-12 tok/s
  • TinyLlama on NPU: 25-40 tok/s (3-5x speedup)
"

# PATH 2: CONVERT MISTRAL TO ONNX - Then Compile to .axmodel
# ════════════════════════════════════════════════════════════════════════════
echo "
PATH 2: Mistral-7B → ONNX → .axmodel (Model Conversion)
────────────────────────────────────────────────────────
Status: BLOCKED (Requires Axera compiler)
Time: 4+ hours (depends on toolkit availability)
Result: Real NPU inference with Mistral-7B

Rationale:
  • Can reuse existing Mistral-7B GGUF weights
  • Need to convert GGUF → ONNX
  • Need Axera compiler to compile ONNX → .axmodel files
  • Compiler may require:
    - Academic license from Axera
    - Docker image from Axera
    - or proprietary toolkit (contact sales)

Blocker: Do you have access to Axera compiler toolkit?
  □ Yes (I have Axera SDK with compiler) → Use PATH 2
  ☒ No (I don't have compiler) → Use PATH 1

Steps (IF you have compiler):
  1. Export Mistral-7B GGUF → ONNX (transformers library)
  2. Compile ONNX → .axmodel (axc_compile or similar)
  3. Follow PATH 1 setup with new .axmodel files
"

# PATH 3: WAIT FOR HARDWARE - Build on Actual AX650/AX620 Device
# ════════════════════════════════════════════════════════════════════════════
echo "
PATH 3: Deploy on Real Axera Hardware (AX650/AX620)
────────────────────────────────────────────────────
Status: NOT APPLICABLE TODAY (no hardware)
Time: Unknown (depends on hardware access)
Result: True NPU performance

Rationale:
  • main_api designed for actual Axera hardware
  • Cross-compilation environment is artificial
  • Real hardware would auto-detect NPU + run models natively
  • No need for pre-built .axmodel files if compiling on device

When available:
  1. scp main_api binary to Axera device
  2. Compile models on device (if compiler installed)
  3. Test inference
  4. Measure real power/latency/throughput
"

echo ""
echo "════════════════════════════════════════════════════════════════════════════"
echo "RECOMMENDATION: PATH 1 (TinyLlama) TODAY + PATH 2 (Mistral) LATER"
echo "════════════════════════════════════════════════════════════════════════════"
echo ""

# DECISION TREE
# ════════════════════════════════════════════════════════════════════════════

echo "
DECISION TREE - WHICH PATH?
═══════════════════════════════════════════════════════════════════════════

Q1: Do you need specifically Mistral-7B on NPU right now?
    ├─ YES, must be Mistral:
    │  └─ Do you have Axera compiler toolkit access?
    │     ├─ YES → Use PATH 2 (model conversion) [4 hours]
    │     └─ NO → Use PATH 1 today, then PATH 2 when toolkit available
    │
    └─ NO, TinyLlama is OK for testing/benchmarking:
       └─ Use PATH 1 TODAY [2 hours] ← RECOMMENDED

Q2: Do you have actual Axera AX650/AX620 hardware?
    ├─ YES → Use PATH 3 (real hardware testing)
    └─ NO → Use PATH 1 (test on this cross-compile env)

Q3: What's your timeline?
    ├─ Need working inference TODAY → PATH 1
    ├─ Can wait 1-2 days for model conversion → PATH 2
    └─ Can wait for hardware → PATH 3
"

# ════════════════════════════════════════════════════════════════════════════
# IMPLEMENTATION: PATH 1 (TinyLlama - START TODAY)
# ════════════════════════════════════════════════════════════════════════════

echo "
════════════════════════════════════════════════════════════════════════════
IMPLEMENTATION STEPS (PATH 1 - TINYLLAMA)
════════════════════════════════════════════════════════════════════════════

STEP 1: Check if TinyLlama .axmodel files exist locally
────────────────────────────────────────────────────────
"

find /home/codeai -name "*.axmodel" -o -name "*tinyllama*" 2>/dev/null | head -20

echo "

STEP 2: If not found, download or create
─────────────────────────────────────────

Option A: Use Axera's pre-built binaries (if available)
  • Check /home/codeai/ax-llm/examples/ for model files
  • or https://github.com/AXERA-TECH/ax-llm-models (if public)

Option B: Quick test with dummy models
  # Create empty .axmodel files to test infrastructure
  cd /tmp
  mkdir -p tinyllama-int8
  for i in {0..21}; do
    dd if=/dev/zero of=tinyllama-int8/tinyllama_l\${i}.axmodel bs=1M count=10
  done
  dd if=/dev/zero of=tinyllama-int8/tinyllama_post.axmodel bs=1M count=10

STEP 3: Create token embeddings file
──────────────────────────────────────
  # This is tokenizer output, can be stub for testing
  dd if=/dev/zero of=tinyllama.model.embed_tokens.weight.bfloat16.bin bs=1M count=100

STEP 4: Start tokenizer service (mock or real)
───────────────────────────────────────────────
  # For testing, create minimal HTTP tokenizer server
  cat > tokenizer_server.py << 'EOF'
#!/usr/bin/env python3
from http.server import HTTPServer, BaseHTTPRequestHandler
import json

class TokenizerHandler(BaseHTTPRequestHandler):
    def do_POST(self):
        content_length = int(self.headers['Content-Length'])
        body = self.rfile.read(content_length)
        
        # Mock: return token IDs
        tokens = [1, 2, 3, 4, 5]  # Dummy token sequence
        response = json.dumps({'tokens': tokens})
        
        self.send_response(200)
        self.send_header('Content-Type', 'application/json')
        self.end_headers()
        self.wfile.write(response.encode())

server = HTTPServer(('127.0.0.1', 12345), TokenizerHandler)
print('Tokenizer server running on 127.0.0.1:12345')
server.serve_forever()
EOF
  python3 tokenizer_server.py &

STEP 5: Start main_api
──────────────────────
  export LD_LIBRARY_PATH=/home/codeai/ax-llm/build/msp_3.6.2/out/lib
  cd /path/to/tinyllama-int8
  /home/codeai/ax-llm/build/main_api \\
    --template_filename_axmodel tinyllama_l%d.axmodel \\
    --filename_post_axmodel tinyllama_post.axmodel \\
    --url_tokenizer_model http://127.0.0.1:12345 \\
    --tokens_embed_num 32000 \\
    --tokens_embed_size 2048

STEP 6: Test HTTP endpoint
──────────────────────────
  # Assuming main_api exposes HTTP (check source)
  curl http://localhost:8000/generate -d '{\"prompt\": \"hello\"}'
"

echo ""
echo "════════════════════════════════════════════════════════════════════════════"
echo "NEXT DECISION: Which PATH will you use?"
echo "════════════════════════════════════════════════════════════════════════════"
echo ""
echo "Answer:"
echo "  PATH 1 → TinyLlama today (2 hours)"
echo "  PATH 2 → Mistral conversion (need compiler, 4+ hours)"
echo "  PATH 3 → Wait for hardware (depends on access)"
echo ""
echo "Recommended for fastest progress: PATH 1"
echo "════════════════════════════════════════════════════════════════════════════"
