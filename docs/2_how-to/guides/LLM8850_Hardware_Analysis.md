---
title: "# LLM8850 Axera NPU Hardware Analysis & Commands"
updated: 2026-01-09
---

# # LLM8850 Axera NPU Hardware Analysis & Commands

# # Quick Reference

Your **llm8850** M.2 HAT contains an **Axera AI acceleration chip**
(likely AX650A/N or AX8850) for ultra-fast LLM inference.

# ## Quick Commands to Know Your Hardware

``` bash
# 1. BASIC HARDWARE DETECTION
# Run our diagnostic tool
cd /home/codeai/fluxibri_core
source .venv/bin/activate
python3 cmd/llm8850_diagnostics.py

# 2. CHECK AXERA SERVICES (locally on llm8850)
# On the llm8850 device itself:
ps aux | grep -E 'ax_llm|main_api|qwen.*tokenizer'

# 3. TEST API ENDPOINTS
# Health check:
curl -X POST http://127.0.0.1:8000/health
curl -X POST http://localhost:8000/health

# 4. TEST TOKENIZER SERVICE
curl http://127.0.0.1:12345/get_uid
curl http://localhost:12345/get_uid

# 5. SIMPLE INFERENCE TEST
curl -X POST http://127.0.0.1:8000/api/generate \
  -H "Content-Type: application/json" \
  -d '{"prompt":"Hello","max_tokens":10}'

# 6. CHAT API TEST
curl -X POST http://127.0.0.1:8000/api/chat \
  -H "Content-Type: application/json" \
  -d '{"messages":[{"role":"user","content":"Who are you?"}]}'
```

------------------------------------------------------------------------

# # 🔧 Essential Hardware Information

# ## Supported Axera Chips

  -----------------------------------------------------------------------------
  Chip         LLM Support    Max Context    Performance    SDK Requirement
  ------------ -------------- -------------- -------------- -------------------
  **AX650A**   Qwen, SmolLM2, 2048-2559      10.57 tok/s    ≥ v3.6.2
               MiniCPM,                                     
               Llama3                                       

  **AX650N**   Qwen, SmolLM2, 2048-2559      10.57 tok/s    ≥ v3.6.2
               MiniCPM,                                     
               Llama3                                       

  **AX8850**   Qwen, SmolLM2, 2048-2559      10.57 tok/s    ≥ v3.6.2
               MiniCPM,                                     
               Llama3                                       

  AX630C       Qwen, Llama3   2048           \~6-8 tok/s    ≥ v3.0.0
  -----------------------------------------------------------------------------

# ## Key Performance Metrics (Qwen2.5-1.5B on AX650)

-   **Throughput**: 10.57 tok/s (vs 2.0 tok/s CPU, 1.7 tok/s GPU)
-   **Time-First-Token (TTFT)**: 538-539 ms
-   **Token Latency**: \~95 ms/token
-   **Max Context Length**: 2559 tokens
-   **Available CMM Memory**: 1464 MB (Cached Memory Manager)
-   **Power**: \~10W typical

# ## Supported Models (Pre-Optimized on Axera)

**Primary Models**: - Qwen2.5 (1.5B, 7B) - **Recommended for balance** -
Qwen3 (baseline) - MiniCPM (optimized embeddings) - SmolLM2 (ultralight,
360M) - Llama3 (general-purpose)

All available at: https://huggingface.co/AXERA-TECH

------------------------------------------------------------------------

# # 🔍 Detailed Diagnostic Commands

# ## 1. Hardware Detection & Device Files

``` bash
# Check M.2 HAT detection
lsusb | grep -i axera
lspci | grep -i axera

# Check device files
ls -la /dev/axe*
ls -la /dev/axcmm*
cat /proc/device-tree/compatible | head -5

# Check kernel modules loaded
lsmod | grep -i axe
modinfo axe 2>/dev/null

# Check system dmesg for Axera logs
dmesg | grep -i axe | tail -20
dmesg | grep -i "Axera\|AX650\|AX8850" | tail -20
```

# ## 2. Axera Service Discovery

``` bash
# Find Axera processes
ps aux | grep -E 'ax_llm|main_api|main_ax650|gradio_demo|qwen.*tokenizer'

# Find Axera binary locations
which main_api 2>/dev/null
which main_ax650 2>/dev/null
find /opt -name "*ax_llm*" -o -name "*main_api*" 2>/dev/null

# Check Axera SDK installation paths
ls -la /opt/axera/ 2>/dev/null || echo "Not in /opt/axera"
ls -la /home/axera/ 2>/dev/null || echo "Not in /home/axera"
ls -la /usr/local/axera/ 2>/dev/null || echo "Not in /usr/local/axera"

# Check for model directories
find / -name "*qwen*" -o -name "*tinyllama*" 2>/dev/null | head -20

# List running network services
netstat -tlnp 2>/dev/null | grep -E ':8000|:12345|:7860'
ss -tlnp 2>/dev/null | grep -E ':8000|:12345|:7860'
```

# ## 3. API Endpoint Testing

``` bash
# Test main LLM API port (8000)
# Health check
curl -X POST http://127.0.0.1:8000/health -v
curl -X POST http://127.0.0.1:8000/health -H "Content-Type: application/json" -d '{}'

# Model information
curl http://127.0.0.1:8000/model_info 2>/dev/null || echo "Not available"
curl http://127.0.0.1:8000/api/model_info 2>/dev/null || echo "Not available"

# Generate endpoint (test text generation)
curl -X POST http://127.0.0.1:8000/api/generate \
  -H "Content-Type: application/json" \
  -d '{
    "prompt": "What is machine learning?",
    "max_tokens": 50,
    "temperature": 0.7,
    "top_k": 10,
    "top_p": 0.8
  }' | jq .

# Chat endpoint (test conversation)
curl -X POST http://127.0.0.1:8000/api/chat \
  -H "Content-Type: application/json" \
  -d '{
    "messages": [
      {"role": "system", "content": "You are a helpful assistant."},
      {"role": "user", "content": "Tell me about your capabilities."}
    ],
    "temperature": 0.7,
    "max_tokens": 100
  }' | jq .

# Reset context
curl -X POST http://127.0.0.1:8000/api/reset \
  -H "Content-Type: application/json" \
  -d '{"system_prompt": "You are helpful."}'

# Stop inference
curl -X POST http://127.0.0.1:8000/api/stop
```

# ## 4. Tokenizer Service Testing (Port 12345)

``` bash
# The tokenizer service runs separately on port 12345
# It handles text encoding/decoding and token ID management

# Check connection
curl http://127.0.0.1:12345/ -v

# Get unique session ID
curl http://127.0.0.1:12345/get_uid

# Get BOS (Beginning of Sequence) token ID
curl "http://127.0.0.1:12345/bos_id?uid=YOUR_UID_HERE"

# Get EOS (End of Sequence) token ID
curl "http://127.0.0.1:12345/eos_id?uid=YOUR_UID_HERE"

# Encode text to tokens
curl -X POST http://127.0.0.1:12345/encode \
  -H "Content-Type: application/json" \
  -d '{"text":"Hello world","uid":"YOUR_UID_HERE"}'

# Decode tokens to text
curl -X POST http://127.0.0.1:12345/decode \
  -H "Content-Type: application/json" \
  -d '{"tokens":[1,2,3,4,5],"uid":"YOUR_UID_HERE"}'
```

# ## 5. Memory & CMM Status

``` bash
# System RAM
free -h

# Detailed memory info
cat /proc/meminfo | grep -E 'MemTotal|MemAvailable|Cached|Buffers'

# CMM (Cached Memory Manager) info - specific to Axera
cat /proc/ax_cmm_info 2>/dev/null || echo "CMM interface not available"

# Check GPU memory (if Broadcom V3D present)
vcgencmd get_mem gpu
vcgencmd get_mem arm

# Detailed Axera device info
cat /proc/device-tree/model 2>/dev/null
cat /proc/version

# Monitor memory in real-time while inference runs
watch -n 1 'free -h && echo && cat /proc/ax_cmm_info 2>/dev/null || echo "CMM not available"'
```

# ## 6. Process Monitoring During Inference

``` bash
# Watch CPU/memory usage during inference
# Terminal 1 - Start monitoring
watch -n 0.5 'top -bn1 | head -20'

# Terminal 2 - Watch network activity
watch -n 1 'netstat -i || ss -i'

# Terminal 3 - Check Axera processes
watch -n 1 'ps aux | grep -E "ax_llm|main_api" | head -10'

# Terminal 4 - Send inference request
curl -X POST http://127.0.0.1:8000/api/generate \
  -H "Content-Type: application/json" \
  -d '{"prompt":"Write a long poem about technology and the future. Make it detailed and creative.","max_tokens":500}'
```

# ## 7. System Information Gathering

``` bash
# CPU Information
lscpu
cat /proc/cpuinfo | head -30

# ARM Features
cat /proc/cpuinfo | grep "Features"

# Kernel info
uname -a
uname -m  # Should show: aarch64

# GPIO status (for M.2 slot detection)
gpioinfo | head -20

# I2C devices (might show HAT detection)
i2cdetect -l
i2cdetect -y 1  # Common I2C bus for HATs

# Device tree
cat /proc/device-tree/compatible
dtc -I fs /proc/device-tree/ 2>/dev/null | grep -i axera

# Dmesg boot messages
dmesg | head -50  # Look for Axera, AX650, or NPU initialization
```

# ## 8. Network Configuration (For Remote Access)

``` bash
# Get local IP
hostname -I
ip addr show | grep "inet "

# Enable SSH if needed
sudo systemctl enable ssh
sudo systemctl start ssh
sudo systemctl status ssh

# Test remote connection
ssh -v pi@YOUR_RASPBERRY_PI_IP

# Transfer diagnostics remotely
scp cmd/llm8850_diagnostics.py pi@YOUR_RASPBERRY_PI_IP:~/
ssh pi@YOUR_RASPBERRY_PI_IP "python3 ~/llm8850_diagnostics.py > ~/diag_report.txt 2>&1"
scp pi@YOUR_RASPBERRY_PI_IP:~/diag_report.txt .
```

------------------------------------------------------------------------

# # 🚀 Performance Benchmarking

# ## Quick Benchmark Script

``` bash
# !/bin/bash
# benchmark_axera.sh

echo "=== Axera LLM8850 Benchmark ==="
echo "Starting at: $(date)"
echo

# Test various prompt lengths
for prompt in \
  "Hello" \
  "What is machine learning in 50 words?" \
  "Explain quantum computing, neural networks, and AI in detail with examples" \
  "Write a comprehensive guide about renewable energy, climate change, and sustainable technology. Include historical context, current state, and future prospects."
do
  echo ">>> Testing with prompt: ${prompt:0:50}..."
  start=$(date +%s.%N)

  response=$(curl -s -X POST http://127.0.0.1:8000/api/generate \
    -H "Content-Type: application/json" \
    -d "{\"prompt\":\"$prompt\",\"max_tokens\":100}")

  end=$(date +%s.%N)
  duration=$(echo "$end - $start" | bc)

  echo "    Response time: ${duration}s"
  echo "    First 100 chars: ${response:0:100}"
  echo
done

echo "Completed at: $(date)"
```

# ## Measure Throughput

``` python
# !/usr/bin/env python3
import requests
import time
import json

API_URL = "http://127.0.0.1:8000"

def benchmark_throughput():
    """Measure tokens per second"""
    prompt = "Explain the future of artificial intelligence."

    print("Starting throughput benchmark...")
    print(f"Prompt: {prompt}\n")

    start = time.time()
    response = requests.post(
        f"{API_URL}/api/generate",
        json={
            "prompt": prompt,
            "max_tokens": 500,
            "temperature": 0.7,
            "top_k": 10
        },
        timeout=60
    )
    elapsed = time.time() - start

    if response.status_code == 200:
        data = response.json()
# Estimate tokens generated (roughly 4 chars per token)
        output = str(data.get("message", ""))
        estimated_tokens = len(output) // 4
        throughput = estimated_tokens / elapsed

        print(f"Total time: {elapsed:.2f}s")
        print(f"Estimated tokens: {estimated_tokens}")
        print(f"Throughput: {throughput:.2f} tok/s")
        print(f"Expected: ~10.57 tok/s on Axera")
        print(f"Output: {output[:200]}...")
    else:
        print(f"Error: {response.status_code}")

if __name__ == "__main__":
    benchmark_throughput()
```

------------------------------------------------------------------------

# # 📋 Configuration Files Reference

# ## Model Configuration (post_config.json)

Typical configuration loaded by ax-llm:

``` json
{
    "enable_repetition_penalty": false,
    "enable_temperature": true,
    "enable_top_k_sampling": true,
    "enable_top_p_sampling": false,
    "penalty_window": 20,
    "repetition_penalty": 1.2,
    "temperature": 0.9,
    "top_k": 10,
    "top_p": 0.8
}
```

# ## Initialization Parameters

When starting ax-llm server, look for these arguments:

``` bash
# Main API server
./main_api \
  --system_prompt "You are a helpful assistant" \
  --template_filename_axmodel "qwen2.5-1.5b-int8/qwen_l%d.axmodel" \
  --filename_post_axmodel "qwen2.5-1.5b-int8/qwen_post.axmodel" \
  --url_tokenizer_model "http://127.0.0.1:12345" \
  --filename_tokens_embed "qwen2.5-1.5b-int8/embeddings.bin" \
  --axmodel_num 32 \
  --tokens_embed_num 152064 \
  --tokens_embed_size 1536
```

# ## Model Path Conventions

    /models/
    ├── qwen2.5-1.5b-int8/
    │   ├── qwen_l0.axmodel
    │   ├── qwen_l1.axmodel
    │   ├── ... (up to layer count)
    │   ├── qwen_post.axmodel
    │   ├── embeddings.bin
    │   └── post_config.json
    ├── qwen3-7b-int8/
    │   └── ...
    └── llama3-8b-int8/
        └── ...

------------------------------------------------------------------------

# # 🔗 Important API Endpoints

# ## `/api/generate` - Text Generation

**Method**: POST **Content-Type**: application/json

**Request**:

``` json
{
    "prompt": "Your prompt here",
    "max_tokens": 100,
    "temperature": 0.7,
    "top_k": 10,
    "top_p": 0.8,
    "repetition_penalty": 1.2
}
```

**Response**:

``` json
{
    "message": "Generated text...",
    "done": true
}
```

# ## `/api/chat` - Conversation

**Method**: POST

**Request**:

``` json
{
    "messages": [
        {"role": "system", "content": "You are helpful"},
        {"role": "user", "content": "Hello"}
    ],
    "temperature": 0.7,
    "top_k": 10
}
```

# ## `/api/reset` - Clear Context

**Method**: POST

**Request**:

``` json
{
    "system_prompt": "You are a helpful assistant"
}
```

# ## `/api/stop` - Stop Inference

**Method**: POST

Immediately stops current generation.

# ## `/health` - Health Check

**Method**: POST

Returns service status and model information.

------------------------------------------------------------------------

# # 🐛 Troubleshooting

# ## Problem: "Connection refused" on port 8000

**Diagnosis**:

``` bash
netstat -tlnp | grep 8000
ss -tlnp | grep 8000  # Alternative
ps aux | grep main_api
```

**Solutions**: - Ensure `main_api` process is running - Check firewall:
`sudo ufw allow 8000/tcp` - Verify correct IP if remote: `hostname -I`

# ## Problem: "Tokenizer not available" (port 12345)

**Diagnosis**:

``` bash
curl http://127.0.0.1:12345/get_uid
ps aux | grep tokenizer
```

**Solutions**: - Start tokenizer service:
`./run_qwen2.5_1.5b_ctx_ax650.sh` - Check tokenizer logs

# ## Problem: Slow inference (\< 5 tok/s)

**Diagnosis**:

``` bash
# Check if running on CPU instead of NPU
ps aux | grep ax_llm
# Monitor resource usage
top -p $(pgrep main_api)
# Check CMM memory
cat /proc/ax_cmm_info
```

**Solutions**: - Verify model is loaded on NPU (check logs for "CMM"
messages) - Check available memory: `free -h` - Try smaller model
(SmolLM2 vs full Qwen7B)

# ## Problem: OOM (Out of Memory)

**Diagnosis**:

``` bash
free -h
cat /proc/ax_cmm_info
dmesg | grep -i "out of memory"
```

**Solutions**: - Reduce context length: use smaller `max_tokens` - Use
smaller model (Qwen1.5B instead of Qwen7B) - Increase system swap
(temporary workaround)

------------------------------------------------------------------------

# # 📚 Official Resources

-   **GitHub**: https://github.com/AXERA-TECH/ax-llm
-   **HuggingFace Models**: https://huggingface.co/AXERA-TECH
-   **QAT Toolkit**: https://github.com/AXERA-TECH/QAT.axera
-   **Pulsar2 SDK Docs**: https://pulsar2-docs.readthedocs.io/

------------------------------------------------------------------------

# # 🎯 Next Steps with Integration

# ## 1. Local Testing (On llm8850 device)

``` bash
# SSH into llm8850
ssh user@llm8850_ip

# Run diagnostics
python3 llm8850_diagnostics.py

# Test API endpoints
curl -X POST http://127.0.0.1:8000/api/generate \
  -H "Content-Type: application/json" \
  -d '{"prompt":"Hello","max_tokens":20}'
```

# ## 2. Remote Access (From Raspberry Pi with Fluxibri)

``` bash
# On Raspberry Pi with our codebase
cd /home/codeai/fluxibri_core
source .venv/bin/activate

# Run remote diagnostics
python3 cmd/llm8850_diagnostics.py --remote 192.168.1.100 --port 8000

# Test remote inference
python3 cmd/axera_inference.py --host 192.168.1.100 --mode test
```

# ## 3. Integration into ask.sh

``` bash
# Detect and use Axera NPU automatically
./ask.sh "What is quantum computing?"

# Should automatically:
# 1. Detect Axera NPU availability
# 2. Route to axera_inference.py
# 3. Return response with ~10.57 tok/s performance
```

------------------------------------------------------------------------

# # 📊 Quick Performance Comparison

**Expected Performance on Qwen2.5-1.5B**:

  -------------------------------------------------------------------------
  Backend          Speed        Latency          Power        Notes
  ---------------- ------------ ---------------- ------------ -------------
  Axera NPU        **10.57      95 ms/token      \~10W        **Optimal**
  (llm8850)        tok/s**                                    

  CPU (Vulkan GPU) 1.72 tok/s   580 ms/token     \~8W         Current setup

  Pure CPU         2.0 tok/s    500 ms/token     \~5W         Baseline
  -------------------------------------------------------------------------

**6x FASTER with Axera! That's the power of specialized NPU hardware!**
