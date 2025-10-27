#!/bin/bash
# LLM8850 Quick Command Reference
# Copy and paste commands directly
# Updated: 2025-10-27

cat << 'EOF'

╔═══════════════════════════════════════════════════════════════════════════════╗
║                    LLM8850 AXERA NPU - QUICK COMMANDS                        ║
║                       Copy & Paste Reference Sheet                           ║
╚═══════════════════════════════════════════════════════════════════════════════╝


🚀 IMMEDIATELY RUN THIS (Find & Start Services)
═══════════════════════════════════════════════════════════════════════════════

bash /home/codeai/fluxibri_core/scripts/find_and_start_axera.sh


📊 DIAGNOSTICS
═══════════════════════════════════════════════════════════════════════════════

# Full hardware analysis
python3 /home/codeai/fluxibri_core/cmd/llm8850_diagnostics.py

# Full benchmark (includes performance test)
python3 /home/codeai/fluxibri_core/cmd/llm8850_diagnostics.py --full

# Remote diagnostics (if Axera on different machine)
python3 /home/codeai/fluxibri_core/cmd/llm8850_diagnostics.py --remote 192.168.1.100 --port 8000

# Interactive diagnostic menu
bash /home/codeai/fluxibri_core/scripts/llm8850_quick_commands.sh


🔍 HARDWARE DETECTION
═══════════════════════════════════════════════════════════════════════════════

# Check if Axera hardware detected
lsusb | grep -i axera
lspci | grep -i axera

# Check PCIe device (most common on Raspi)
lspci -v

# Check device files
ls -la /dev/axe*

# Check kernel modules loaded
lsmod | grep -E "axe|axcl"

# Detailed kernel info
dmesg | grep -i axe | tail -20


🔄 RUNNING SERVICES
═══════════════════════════════════════════════════════════════════════════════

# Check if services running
ps aux | grep -E "main_api|qwen|tokenizer|python" | grep -v grep

# Check if ports are listening
netstat -tlnp | grep -E ":8000|:12345"

# Alternative port check
lsof -i -P -n | grep -E ":8000|:12345"

# Check specific port
nc -zv 127.0.0.1 8000
nc -zv 127.0.0.1 12345


🧪 API TESTING
═══════════════════════════════════════════════════════════════════════════════

# Test API health
curl -X POST http://127.0.0.1:8000/health

# Simple generation test
curl -X POST http://127.0.0.1:8000/api/generate \
  -H "Content-Type: application/json" \
  -d '{
    "prompt": "Hello, how are you?",
    "max_tokens": 50,
    "temperature": 0.7
  }'

# Chat API test
curl -X POST http://127.0.0.1:8000/api/chat \
  -H "Content-Type: application/json" \
  -d '{
    "messages": [{
      "role": "user",
      "content": "Who are you?"
    }]
  }'

# Reset model state
curl -X POST http://127.0.0.1:8000/api/reset

# Stop generation
curl -X POST http://127.0.0.1:8000/api/stop


📝 TOKENIZER SERVICE
═══════════════════════════════════════════════════════════════════════════════

# Get session UID
curl http://127.0.0.1:12345/get_uid

# Get BOS token ID (with UID from above)
curl "http://127.0.0.1:12345/bos_id?uid=YOUR_UID"

# Get EOS token ID
curl "http://127.0.0.1:12345/eos_id?uid=YOUR_UID"

# Encode text to tokens
curl "http://127.0.0.1:12345/encode?uid=YOUR_UID&text=Hello"

# Decode tokens
curl "http://127.0.0.1:12345/decode?uid=YOUR_UID&tokens=9,339,11"


💻 SYSTEM INFORMATION
═══════════════════════════════════════════════════════════════════════════════

# CPU info
lscpu

# ARM specific features
cat /proc/cpuinfo | grep -E "Features|CPU|processor"

# Memory status
free -h

# CMM (Cached Memory Manager) status
cat /proc/ax_cmm_info 2>/dev/null || echo "CMM info not available"

# Watch memory in real-time
watch -n 1 'free -h && echo && cat /proc/ax_cmm_info'

# GPU memory (Broadcom V3D)
gpu=8M
echo $gpu


🌐 NETWORK CONFIGURATION
═══════════════════════════════════════════════════════════════════════════════

# Show network interfaces
ip link show

# Show IP addresses
ip addr show

# Show routes
ip route show

# Check connectivity to localhost
ping 127.0.0.1

# DNS resolution
getent hosts localhost


📦 FINDING AXERA INSTALLATION
═══════════════════════════════════════════════════════════════════════════════

# Search for Axera files
find /home -type f -name "*.py" 2>/dev/null | grep -i axera | head -20

# Search for main_api
find / -type f -name "main_api*" 2>/dev/null | head -20

# Search for Python scripts with ax_llm
grep -r "ax_llm" /home 2>/dev/null | head -10

# Check installed packages
pip list | grep -E "llama|ollama|onnx|torch|axera"

# Check system packages
dpkg -l | grep -i axera
rpm -qa | grep -i axera


🚦 STARTING SERVICES MANUALLY
═══════════════════════════════════════════════════════════════════════════════

# If you found main_api.py
cd /path/to/axera
python3 main_api.py

# If you found a shell script
cd /path/to/axera
bash run_qwen2.5_1.5b_ctx_ax650_api.sh

# Start tokenizer separately
cd /path/to/axera
python3 qwen2.5_tokenizer_uid.py

# Run in background with logging
python3 main_api.py > main_api.log 2>&1 &
python3 tokenizer.py > tokenizer.log 2>&1 &

# View logs
tail -f main_api.log
tail -f tokenizer.log


🛠️ TROUBLESHOOTING
═══════════════════════════════════════════════════════════════════════════════

# Port in use - find and kill process
lsof -i :8000
kill -9 PID

# View system errors
dmesg | tail -50

# View service logs
journalctl -xe | head -100

# Check if permissions issue
ls -la /dev/axe*
ls -la /proc/ax_cmm_info

# Test with strace (debug)
strace -f python3 main_api.py 2>&1 | head -50


📈 PERFORMANCE BENCHMARKING
═══════════════════════════════════════════════════════════════════════════════

# Quick test (3 prompts, timing)
python3 /home/codeai/fluxibri_core/cmd/llm8850_diagnostics.py --full

# Manual benchmark with curl
time curl -X POST http://127.0.0.1:8000/api/generate \
  -H "Content-Type: application/json" \
  -d '{"prompt":"The quick brown fox jumps over the lazy dog","max_tokens":100}'

# Monitor CPU/memory during generation
watch -n 0.1 'ps aux | grep main_api | grep -v grep'


📁 RELEVANT FILES & DOCUMENTATION
═══════════════════════════════════════════════════════════════════════════════

Documentation:
  /home/codeai/fluxibri_core/LLM8850_ACTION_PLAN.txt
  /home/codeai/fluxibri_core/docs/technical/guides/LLM8850_Hardware_Analysis.md
  /home/codeai/fluxibri_core/docs/technical/guides/LLM8850_Startup_Guide.md

Tools:
  /home/codeai/fluxibri_core/cmd/llm8850_diagnostics.py
  /home/codeai/fluxibri_core/scripts/find_and_start_axera.sh
  /home/codeai/fluxibri_core/scripts/llm8850_quick_commands.sh

Reports:
  /home/codeai/fluxibri_core/axera_diagnostics_report.json


✨ SUCCESS INDICATORS
═══════════════════════════════════════════════════════════════════════════════

Check if everything is working:

1. Is API running?
   curl -X POST http://127.0.0.1:8000/health
   # Should return JSON with "status" or "model" field

2. Is tokenizer available?
   curl http://127.0.0.1:12345/get_uid
   # Should return {"uid":"..."}

3. Can you generate text?
   curl -X POST http://127.0.0.1:8000/api/generate \
     -H "Content-Type: application/json" \
     -d '{"prompt":"Hi","max_tokens":10}'
   # Should return JSON with "text" or "output" field

4. What's your throughput?
   python3 cmd/llm8850_diagnostics.py
   # Look for "Throughput: X.XX tok/s" in "Inference Performance Test"

If all 4 show ✓, your Axera NPU is working!


═══════════════════════════════════════════════════════════════════════════════
                            Next: Run the startup script!
                    bash /home/codeai/fluxibri_core/scripts/find_and_start_axera.sh
═══════════════════════════════════════════════════════════════════════════════

EOF
