---
title: "Real Inference Troubleshooting Guide"
summary: "Common issues and solutions for HTTP-based real inference integration"
updated: 2025-10-27
---

# Real Inference Troubleshooting Guide

## Quick Diagnosis Flowchart

```
Tests failing?
  ├─ [YES] All tokens are ID=5?
  │         └─ MOCK mode active (OK if intentional)
  │           Try: export AXERA_INFERENCE_MODE=REAL
  │
  ├─ [YES] Connection refused?
  │         └─ Server not running
  │           Try: python3 cmd/axera_hybrid_server.py --model ...
  │
  ├─ [YES] Model not loaded?
  │         └─ File not found or corrupted
  │           Try: ls -lh ~/fluxibri_models/mistral*.gguf
  │
  ├─ [YES] Timeout errors?
  │         └─ Inference too slow
  │           Try: export AXERA_REQUEST_TIMEOUT=120s
  │
  └─ [NO]  Unknown error?
          └─ Check logs (see below)
```

## Common Issues & Solutions

### Issue 1: "connection refused" Error

**Full Error Message:**
```
streaming_client: request failed: post http://localhost:8080/api/infer: 
  dial tcp 127.0.0.1:8080: connect: connection refused
```

**Root Causes:**
1. Server not running
2. Wrong port
3. Firewall blocking localhost

**Solutions:**

**Solution 1a: Start the server**
```bash
python3 cmd/axera_hybrid_server.py \
  --model ~/fluxibri_models/mistral-7b-instruct-v0.1.Q4_K_M.gguf \
  --port 8080
```

**Solution 1b: Verify server is listening**
```bash
# Check if process exists
ps aux | grep hybrid_server | grep -v grep

# If running, check port
lsof -i :8080

# Expected output:
# COMMAND    PID USER   FD   TYPE  DEVICE SIZE/OFF NODE NAME
# python3  12345 user   3u  IPv4   12345      0t0  TCP *:8080 (LISTEN)
```

**Solution 1c: Use different port**
```bash
# Terminal 1: Start on port 8081
python3 cmd/axera_hybrid_server.py --port 8081 --model ...

# Terminal 2: Update client
export AXERA_SERVER_URL=http://localhost:8081
go test -v ./pkg/axera
```

**Solution 1d: Debug network connectivity**
```bash
# Test if server responds to health check
curl -v http://localhost:8080/health

# If works, problem is in /api/infer endpoint
# Check server logs for detailed error
```

---

### Issue 2: "Model not loaded" Error

**Full Error Message:**
```
503 Service Unavailable
{"error": "Model not loaded", "logits": [], "metadata": {}}
```

**Root Causes:**
1. Model file not found
2. File is corrupted
3. Insufficient memory
4. Wrong file permissions

**Solutions:**

**Solution 2a: Verify model file exists**
```bash
# Check file
ls -lh ~/fluxibri_models/mistral-7b-instruct-v0.1.Q4_K_M.gguf

# Expected output (size ~4.1GB):
# -rw-r--r-- 1 user group 4.1G Oct 27 14:00 mistral-7b-instruct-v0.1.Q4_K_M.gguf

# If not found, download it
huggingface-cli download \
  TheBloke/Mistral-7B-Instruct-v0.1-GGUF \
  mistral-7b-instruct-v0.1.Q4_K_M.gguf \
  --local-dir ~/fluxibri_models
```

**Solution 2b: Check file integrity**
```bash
# Verify checksum (if provided)
md5sum ~/fluxibri_models/mistral-7b-instruct-v0.1.Q4_K_M.gguf

# Try to load with llama-cpp directly
python3 -c "
from llama_cpp import Llama
try:
    llm = Llama(model_path='~/fluxibri_models/mistral-7b-instruct-v0.1.Q4_K_M.gguf')
    print('✓ Model loads successfully')
except Exception as e:
    print(f'✗ Error: {e}')
"
```

**Solution 2c: Check file permissions**
```bash
# Ensure readable by current user
chmod 644 ~/fluxibri_models/mistral-7b-instruct-v0.1.Q4_K_M.gguf

# Verify
ls -l ~/fluxibri_models/mistral-7b-instruct-v0.1.Q4_K_M.gguf
```

**Solution 2d: Check available memory**
```bash
# Check free memory
free -h

# Expected: >8GB free (4GB for model + overhead)

# If low, close other applications
ps aux --sort=-%mem | head -10
```

**Solution 2e: Start server with explicit path**
```bash
cd /home/codeai/fluxibri_core

# Use absolute path
python3 cmd/axera_hybrid_server.py \
  --model /home/codeai/fluxibri_models/mistral-7b-instruct-v0.1.Q4_K_M.gguf \
  --threads 4

# Check server output for errors
```

---

### Issue 3: Timeout Errors

**Full Error Messages:**
```
streaming_client: request failed: context deadline exceeded
i/o timeout
```

**Root Causes:**
1. Inference slower than timeout allows
2. System resource contention
3. Model compilation on first run (can be 10-30 seconds)

**Solutions:**

**Solution 3a: Increase timeout**
```bash
# Increase from 60s to 120s
export AXERA_REQUEST_TIMEOUT=120s

# Re-run tests
go test -v ./pkg/axera
```

**Solution 3b: Monitor inference speed**
```bash
# Watch server logs while test runs
python3 cmd/axera_hybrid_server.py --model ... &
sleep 2

# Run inference
curl -X POST http://localhost:8080/api/infer \
  -H "Content-Type: application/json" \
  -d '{"tokens": [1, 2, 3], "seq_id": 0, "start_pos": 0, "vocab_size": 32000}' \
  -w "\nTime: %{time_total}s\n"

# Expected: 0.5-2 seconds per batch
# First batch slower (model compilation)
```

**Solution 3c: Optimize server performance**
```bash
# Increase CPU threads (up to nproc)
nproc  # Check available cores
python3 cmd/axera_hybrid_server.py --threads 8 --model ...

# Reduce context size if not needed
python3 cmd/axera_hybrid_server.py --ctx-size 1024 --model ...

# Check CPU usage during inference
watch -n 0.5 'ps aux | grep hybrid_server'
```

**Solution 3d: Disable retries for debugging**
```bash
# In inference.go, temporarily change MaxRetries to 0
# This helps identify if timeout is from retries or actual inference

# Then rebuild
go build -v -o /tmp/axera_backend ./cmd/axera_backend
```

---

### Issue 4: All Tokens Are ID=5

**Symptom:**
- Tests pass but token IDs are always 5
- Expected: Random/varied token IDs

**Root Cause:**
- MOCK mode is active (fallback from real inference error)

**Solutions:**

**Solution 4a: Verify inference mode**
```bash
# Check environment
echo $AXERA_INFERENCE_MODE

# Expected: empty (AUTO) or "REAL"
# If empty or MOCK: that's why it's using mock
```

**Solution 4b: Force REAL mode**
```bash
export AXERA_INFERENCE_MODE=REAL
go test -v ./pkg/axera

# Now will fail if server unavailable (intended behavior)
```

**Solution 4c: Check if server is healthy**
```bash
curl http://localhost:8080/health

# If connection refused: server not running
# If 503 error: server running but model not loaded
# If 200 OK: server is fine, check logs for detail
```

**Solution 4d: Check logs for fallback message**
```bash
# Run test and capture stderr
go test -v ./pkg/axera 2>&1 | grep -i "unavailable\|fallback"

# Expected if fallback occurs:
# ⚠️ Real inference unavailable, falling back to mock: ...

# This shows what error triggered fallback
```

---

### Issue 5: Python Dependencies Missing

**Full Error Message:**
```
ModuleNotFoundError: No module named 'llama_cpp'
ImportError: cannot import name 'Llama'
```

**Solutions:**

**Solution 5a: Install llama-cpp-python**
```bash
pip install llama-cpp-python

# Or with pip user flag if permission denied
pip install --user llama-cpp-python
```

**Solution 5b: Verify installation**
```bash
python3 -c "from llama_cpp import Llama; print('✓ OK')"

# If error, check Python version
python3 --version  # Should be 3.8+
```

**Solution 5c: Use virtual environment**
```bash
# Create venv
python3 -m venv ~/venv_llama

# Activate
source ~/venv_llama/bin/activate

# Install
pip install llama-cpp-python

# Run server in venv
python3 cmd/axera_hybrid_server.py --model ...
```

---

### Issue 6: Hugging Face Token Expired

**Full Error Message:**
```
401 Unauthorized: Access denied. Check your Hugging Face credentials.
```

**Solutions:**

**Solution 6a: Re-authenticate**
```bash
huggingface-cli login

# Or using environment variable
export HF_TOKEN=hf_xxxxxxxxxxxxxxxxxxxx

# Then retry download
huggingface-cli download TheBloke/Mistral-7B-Instruct-v0.1-GGUF ...
```

**Solution 6b: Verify token validity**
```bash
huggingface-cli whoami

# Should show your username
# If not, token is invalid
```

**Solution 6c: Use cached model**
```bash
# If already downloaded, llama-cpp will use cache
# Set cache directory
export HF_HOME=~/hf_cache

# Then download
huggingface-cli download ...
```

---

## Debug Logging

### Enable Verbose Server Logging

```bash
# Set Python logging to DEBUG
export LOG_LEVEL=DEBUG

python3 cmd/axera_hybrid_server.py --model ... 2>&1 | tee server.log

# View logs in another terminal
tail -f server.log
```

### Enable Go Test Verbose Output

```bash
go test -v -run TestProcessBatch ./pkg/axera -timeout 10s

# Output shows:
# === RUN   TestProcessBatch
# --- PASS: TestProcessBatch (2.34s)
# === RUN   TestInferenceMode
# --- PASS: TestInferenceMode (0.05s)
```

### Check HTTP Request/Response Details

```bash
# Terminal 1: Start server
python3 cmd/axera_hybrid_server.py --model ... &

# Terminal 2: Manual HTTP request with verbose output
curl -v -X POST http://localhost:8080/api/infer \
  -H "Content-Type: application/json" \
  -d '{
    "tokens": [1, 2, 3],
    "seq_id": 0,
    "start_pos": 0,
    "vocab_size": 32000
  }'

# Shows all request/response headers and body
```

---

## Performance Diagnosis

### Measure Real vs Mock Latency

```bash
# Test 1: Mock mode
export AXERA_INFERENCE_MODE=MOCK
time go test -v ./pkg/axera::TestProcessBatch

# Test 2: Real mode
export AXERA_INFERENCE_MODE=REAL
time go test -v ./pkg/axera::TestProcessBatch

# Compare execution time
```

### Profile Memory Usage

```bash
# Start server
python3 cmd/axera_hybrid_server.py --model ... &
PID=$!

# Monitor memory
watch -n 1 "ps -p $PID -o pid,vsz,rss,comm,etime"

# Expected:
# PID    VSZ    RSS    COMM            ETIME
# 12345  4500M  2500M  python3         00:02:15

# VSZ = virtual (allocated), RSS = resident (actually used)
```

### Check CPU Utilization

```bash
# During inference
top -p $(pgrep -f hybrid_server) -b -n 1

# Or watch continuously
watch -n 0.1 'ps aux | grep hybrid_server | grep -v grep'

# Expected:
# %CPU should be ~80-100% per thread during inference
```

---

## Resetting to Clean State

If everything is broken:

```bash
# 1. Kill all Python processes
pkill -9 -f hybrid_server
pkill -9 python3

# 2. Clean Go cache
go clean -cache

# 3. Remove old binaries
rm -f /tmp/axera_*

# 4. Reset environment
unset AXERA_INFERENCE_MODE
unset AXERA_SERVER_URL
unset AXERA_REQUEST_TIMEOUT

# 5. Rebuild
cd /home/codeai/fluxibri_core
go build -v -o /tmp/axera_backend ./cmd/axera_backend

# 6. Restart server
python3 cmd/axera_hybrid_server.py --model ... --port 8080

# 7. Test
export AXERA_INFERENCE_MODE=REAL
go test -v ./pkg/axera::TestProcessBatch
```

---

## Getting Help

If you're still stuck:

1. **Collect debugging info:**
   ```bash
   # Save all diagnostic output
   {
     echo "=== Environment ==="
     env | grep AXERA
     echo "=== Go Version ==="
     go version
     echo "=== Python Version ==="
     python3 --version
     echo "=== Model File ==="
     ls -lh ~/fluxibri_models/mistral*.gguf
     echo "=== Server Process ==="
     ps aux | grep hybrid_server | grep -v grep
     echo "=== Open Ports ==="
     lsof -i :8080
   } > diagnostics.txt
   ```

2. **Include in bug report:**
   - Full error message
   - `diagnostics.txt` output
   - Steps to reproduce
   - Expected vs actual behavior

3. **Check references:**
   - [llama-cpp-python Issues](https://github.com/abetlen/llama-cpp-python/issues)
   - [Integration Guide](./INTEGRATION_GUIDE.md)
   - Server logs at `logs/hybrid_server.log`
