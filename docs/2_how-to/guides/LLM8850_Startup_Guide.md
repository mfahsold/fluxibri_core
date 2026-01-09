---
title: "LLM8850 Axera NPU - Startup & Troubleshooting Guide"
updated: 2026-01-09
---

# LLM8850 Axera NPU - Startup & Troubleshooting Guide

# # ✅ Current Status Summary

Your diagnostic run shows:

  -----------------------------------------------------------------------
  Component                   Status               Details
  --------------------------- -------------------- ----------------------
  **Hardware Detected**       ✅ YES               PCIe interface
                                                   present, kernel
                                                   modules loaded

  **Kernel Modules**          ✅ LOADED            ax_pcie_host_dev,
                                                   axcl_host,
                                                   ax_pcie_mmb,
                                                   ax_pcie_msg,
                                                   ax_pcie_p2p_rc

  **M.2 HAT**                 ✅ PRESENT           PCIe device (not USB)

  **API Service**             ❌ NOT RUNNING       Port 8000 not
                                                   responding

  **Tokenizer**               ❌ NOT RUNNING       Port 12345 not
                                                   accessible

  **Network**                 ✅ OK                IP 192.168.2.118 via
                                                   wlan0

  **System RAM**              ✅ OK                15GB total, 9.5GB
                                                   available

  **GPU Memory**              ⚠️ MINIMAL           Only 8M (BCM V3D, not
                                                   used for Axera)
  -----------------------------------------------------------------------

**Diagnosis:** The hardware is installed and recognized, but **the Axera
inference services need to be started**.

------------------------------------------------------------------------

# # 🚀 Startup Procedure

# ## Step 1: Locate Axera Installation

First, find where Axera tools are installed:

``` bash
# Search for Axera SDK
find / -name "*ax_llm*" -o -name "*qwen*tokenizer*" -o -name "*main_api*" 2>/dev/null | head -20

# Check common installation paths
ls -la /opt/
ls -la /home/
ls -la /usr/local/
ls -la /

# Check for Axera-specific directories
find /home -type d -name "*axera*" -o -name "*AXERA*" 2>/dev/null
find /opt -type d -name "*axera*" -o -name "*AXERA*" 2>/dev/null
```

# ## Step 2: Check for Startup Scripts

Look for shell scripts that launch the services:

``` bash
# Find startup scripts
find / -name "*.sh" -type f -exec grep -l "main_api\|ax_llm\|qwen.*tokenizer" {} \; 2>/dev/null | head -20

# Check for systemd services
systemctl list-unit-files | grep -i axera
ls -la /etc/systemd/system/ | grep axera

# Check for cron jobs
crontab -l
sudo crontab -l
cat /etc/cron.d/* | grep -i axera
```

# ## Step 3: Manual Service Startup

Once you locate the Axera installation, start the services:

# ### **Option A: Python-based (if installed)**

``` bash
# Start the main API server (Qwen2.5 inference)
cd /path/to/axera
python3 main_api.py &

# In another terminal, start the tokenizer service
python3 qwen2.5_tokenizer_uid.py &
```

# ### **Option B: Shell Script-based (common pattern)**

``` bash
# Look for these scripts and run them
cd /path/to/axera
bash run_qwen2.5_1.5b_ctx_ax650_api.sh &
bash run_tokenizer.sh &
```

# ### **Option C: Direct Binary Execution (if precompiled)**

``` bash
# Start services with full paths
/path/to/axera/bin/main_api --port 8000 &
/path/to/axera/bin/tokenizer_server --port 12345 &
```

# ## Step 4: Verify Services Started

``` bash
# Check if processes are running
ps aux | grep -E "main_api|qwen.*tokenizer|python"

# Check if ports are listening
netstat -tlnp | grep -E ":8000|:12345"
lsof -i -P -n | grep -E ":8000|:12345"

# Test API connectivity
curl -X POST http://127.0.0.1:8000/health

# Test tokenizer connectivity
curl http://127.0.0.1:12345/get_uid
```

------------------------------------------------------------------------

# # 🔧 Troubleshooting

# ## Problem 1: Cannot Find Axera Installation

**Symptom:** `find` command returns no results

**Solution:**

``` bash
# Check if it was installed at all
dpkg -l | grep -i axera
rpm -qa | grep -i axera

# Check environment variables
env | grep -i axera
env | grep -i path

# Check if files exist on system
ls -la /soc/
find /home -type f -name "*.so" -o -name "*.a" 2>/dev/null | head -20
```

# ## Problem 2: "Permission Denied" when Running Services

**Symptom:** `bash: ./main_api.sh: Permission denied`

**Solution:**

``` bash
# Make scripts executable
chmod +x /path/to/axera/*.sh
chmod +x /path/to/axera/*.py

# Try running with explicit interpreter
python3 /path/to/axera/main_api.py
bash /path/to/axera/run_qwen2.5.sh
```

# ## Problem 3: Services Crash or Won't Start

**Symptom:** Process starts but exits immediately

**Debug Steps:**

``` bash
# Run service in foreground to see errors
python3 main_api.py
# or
bash run_qwen2.5_1.5b_ctx_ax650_api.sh

# Capture error output
python3 main_api.py 2>&1 | tee startup_error.log

# Check system logs
journalctl -xe
dmesg | tail -50
```

**Common Causes & Solutions:**

  -------------------------------------------------------------------------------------------------------
  Error                                          Cause                Solution
  ---------------------------------------------- -------------------- -----------------------------------
  `ModuleNotFoundError: No module named 'xxx'`   Missing Python       `pip install -r requirements.txt`
                                                 dependencies         or `pip install xxx`

  `Port already in use`                          Another process on   `lsof -i :8000` and kill the
                                                 port 8000/12345      process, or use different port

  `Cannot access device /dev/axe*`               Permission issue     `sudo` needed or check device
                                                                      permissions

  `CUDA/GPU error`                               Using GPU backend    Check model configuration, may need
                                                 without setup        CPU fallback

  `Memory allocation failed`                     Insufficient CMM or  Close other processes, reduce model
                                                 system RAM           size
  -------------------------------------------------------------------------------------------------------

# ## Problem 4: Services Start but API Unresponsive

**Symptom:** Process running but `curl` to port 8000 fails

**Debug Steps:**

``` bash
# Check if port is actually listening
netstat -tlnp | grep 8000
# or
lsof -i :8000

# Try localhost vs 127.0.0.1 vs IP address
curl -X POST http://localhost:8000/health
curl -X POST http://127.0.0.1:8000/health
curl -X POST http://192.168.2.118:8000/health

# Check firewall
sudo ufw status
sudo iptables -L -n | grep 8000

# Try raw socket connection
nc -zv 127.0.0.1 8000
telnet 127.0.0.1 8000
```

# ## Problem 5: Tokenizer Missing or Unavailable

**Symptom:** API works but tokenizer not found

**Solutions:**

``` bash
# Check if separate tokenizer is needed
curl -X POST http://127.0.0.1:8000/api/generate \
  -H "Content-Type: application/json" \
  -d '{"prompt":"test","max_tokens":10}'
# If works without tokenizer, embedded tokenizer is used

# If not, start separate tokenizer
python3 /path/to/axera/qwen2.5_tokenizer_uid.py &

# Verify tokenizer endpoints
curl http://127.0.0.1:12345/get_uid
curl http://127.0.0.1:12345/bos_id?uid=test
```

------------------------------------------------------------------------

# # 📦 Installation Check

If services are missing, you may need to install Axera tools:

# ## Check Current Installation Status

``` bash
# Check what's installed
ls -la /opt/
ls -la /home/
find / -name "*qwen*" -type f 2>/dev/null | head -20

# Check for prebuilt binaries
find / -executable -type f -name "*main_api*" 2>/dev/null
find / -executable -type f -name "*tokenizer*" 2>/dev/null

# Check git repos
find / -name ".git" -type d -path "*/axera*" 2>/dev/null
```

# ## Download & Build from GitHub (if needed)

``` bash
# Clone the official repository
cd /tmp
git clone https://github.com/AXERA-TECH/ax-llm.git
cd ax-llm

# Check available branches/tags
git tag | grep -E "^v[0-9]|^b[0-9]" | sort -V | tail -10

# Check build instructions
cat README.md
cat BUILD.md  # if exists
ls -la scripts/

# Typical build process
mkdir -p build && cd build
cmake ..
make -j$(nproc)
```

------------------------------------------------------------------------

# # 🧪 Testing After Startup

Once services are running, validate with comprehensive tests:

# ## Test 1: Health Check

``` bash
curl -X POST http://127.0.0.1:8000/health
# Expected: {"status": "ok"} or similar
```

# ## Test 2: Simple Inference

``` bash
curl -X POST http://127.0.0.1:8000/api/generate \
  -H "Content-Type: application/json" \
  -d '{
    "prompt": "Hello, how are you?",
    "max_tokens": 50,
    "temperature": 0.7
  }'
# Expected: JSON response with generated text
```

# ## Test 3: Tokenizer

``` bash
# Get session UID
UID=$(curl -s http://127.0.0.1:12345/get_uid | jq -r '.uid')

# Encode text
curl "http://127.0.0.1:12345/encode?uid=${UID}&text=Hello"

# Decode tokens
curl "http://127.0.0.1:12345/decode?uid=${UID}&tokens=9,339,11"
```

# ## Test 4: Performance Benchmark

Once working:

``` bash
# Re-run diagnostics
python3 cmd/llm8850_diagnostics.py

# Should now show:
# ✓ API Available: Yes
# ✓ Tokenizer Service: Yes
# ✓ Performance: ~10.57 tok/s
```

------------------------------------------------------------------------

# # 🔄 Making Services Persistent

To run services automatically on boot:

# ## Option 1: Systemd Service (Recommended)

Create `/etc/systemd/system/axera-main-api.service`:

``` ini
[Unit]
Description=Axera LLM8850 Main API Server
After=network.target
Wants=axera-tokenizer.service

[Service]
Type=simple
User=codeai
WorkingDirectory=/path/to/axera
ExecStart=python3 main_api.py
Restart=always
RestartSec=10

[Install]
WantedBy=multi-user.target
```

Create `/etc/systemd/system/axera-tokenizer.service`:

``` ini
[Unit]
Description=Axera Tokenizer Service
After=network.target

[Service]
Type=simple
User=codeai
WorkingDirectory=/path/to/axera
ExecStart=python3 qwen2.5_tokenizer_uid.py
Restart=always
RestartSec=10

[Install]
WantedBy=multi-user.target
```

Then:

``` bash
sudo systemctl daemon-reload
sudo systemctl enable axera-main-api.service
sudo systemctl enable axera-tokenizer.service
sudo systemctl start axera-main-api.service
sudo systemctl start axera-tokenizer.service
```

# ## Option 2: Shell Script Startup

Create `~/.config/autostart/axera-startup.sh`:

``` bash
# !/bin/bash
cd /path/to/axera
python3 main_api.py > /tmp/main_api.log 2>&1 &
python3 qwen2.5_tokenizer_uid.py > /tmp/tokenizer.log 2>&1 &
```

# ## Option 3: Screen/Tmux Session

Create startup script:

``` bash
# !/bin/bash
screen -S axera-services -d
screen -S axera-services -X send-keys "cd /path/to/axera && python3 main_api.py" C-m
screen -S axera-services -X new-window
screen -S axera-services -X send-keys "cd /path/to/axera && python3 qwen2.5_tokenizer_uid.py" C-m
```

------------------------------------------------------------------------

# # 📋 Quick Reference Checklist

-   [ ] Locate Axera installation directory
-   [ ] Find startup scripts or binaries
-   [ ] Start main_api service
-   [ ] Start tokenizer service
-   [ ] Verify ports 8000 and 12345 are listening
-   [ ] Test API with curl /health endpoint
-   [ ] Test inference with sample prompt
-   [ ] Run full diagnostics: `python3 cmd/llm8850_diagnostics.py`
-   [ ] Configure for persistent startup (systemd/cron)
-   [ ] Integrate with Fluxibri ask.sh

------------------------------------------------------------------------

# # 📞 Next Steps

1.  **Locate Installation**: Run the `find` commands above to locate
    Axera files
2.  **Start Services**: Use the appropriate startup command for your
    setup
3.  **Verify Working**: Test with curl commands
4.  **Report Results**: Run diagnostics again and share the JSON report
5.  **Integrate**: Once working, we'll integrate with Fluxibri's ask.sh

------------------------------------------------------------------------

# # 🔗 Resources

-   **Official Axera GitHub**: https://github.com/AXERA-TECH/ax-llm
-   **Models Available**: https://huggingface.co/AXERA-TECH
-   **Previous Diagnostics**: `axera_diagnostics_report.json`
-   **Quick Commands**: `bash scripts/llm8850_quick_commands.sh`
