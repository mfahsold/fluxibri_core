---
title: "ARM64 LlamaServer Setup (Archived)"
summary: "Archived legacy Fluxibri v1 documentation."
updated: 2025-12-19
---

# # ARM64 llama-server Setup Guide

# ## Overview

The official llama.cpp Docker images
(`ghcr.io/ggml-org/llama.cpp:server`, `:server-cuda`) **do not support
ARM64 architecture**. On ARM64 systems (Apple Silicon, Raspberry Pi 5,
ARM-based cloud instances, ThinkPad T14s Gen 6), you must either:

1.  **Build llama-server locally** (recommended - native performance)
2.  Use AMD64 images with QEMU emulation (very slow, often fails with
    "exec format error")
3.  Use a remote x86_64 llama-server instance

This guide covers the recommended approach: building and running
llama-server natively on ARM64.

------------------------------------------------------------------------

# ## Quick Start (ARM64 Systems)

**1. Build llama-server:**

``` bash
cd /path/to/fluxibri_core

# Option A: Using existing build directory
cd third_party/llama.cpp
rm -rf build/arm64  # Clean previous builds if needed
mkdir -p build/arm64 && cd build/arm64

# Configure with server enabled
cmake ../.. \
  -DCMAKE_BUILD_TYPE=Release \
  -DLLAMA_BUILD_SERVER=ON \
  -DGGML_NATIVE=OFF \
  -DCMAKE_C_COMPILER=gcc \
  -DCMAKE_CXX_COMPILER=g++

# Build (uses all CPU cores)
cmake --build . --target llama-server -j$(nproc)

# Verify
./bin/llama-server --version
# Expected output: version: 6637 (5f7e166c)
```

**2. Update docker-compose (already done for you):**

The `deploy/compose/docker-compose.yml` has been modified to comment out
the `llama_server` service and remove hard dependencies. Services now
connect via `LLAMA_SERVER_ENDPOINT=http://localhost:8081`.

**3. Start llama-server manually:**

``` bash
cd third_party/llama.cpp/build/arm64

# Basic startup (adjust model path to match your setup)
./bin/llama-server \
  -m ~/fluxibri-models/mistral-7b-instruct-v0.2/mistral-7b-instruct-v0.2.Q4_K_M.gguf \
  --host 0.0.0.0 \
  --port 8081 \
  --ctx-size 4096 \
  --n-gpu-layers 0

# With logging
./bin/llama-server \
  -m ~/fluxibri-models/mistral-7b-instruct-v0.2/mistral-7b-instruct-v0.2.Q4_K_M.gguf \
  --host 0.0.0.0 \
  --port 8081 \
  --ctx-size 4096 \
  --log-disable \
  2>&1 | tee ~/fluxibri-models/logs/llama-server.log

# Run in background
nohup ./bin/llama-server \
  -m ~/fluxibri-models/mistral-7b-instruct-v0.2/mistral-7b-instruct-v0.2.Q4_K_M.gguf \
  --host 0.0.0.0 \
  --port 8081 \
  > ~/fluxibri-models/logs/llama-server.log 2>&1 &

# Check health
curl http://localhost:8081/health
# Expected: {"status":"ok",...}
```

**4. Start Fluxibri stack:**

``` bash
cd /path/to/fluxibri_core

# Ensure .env has correct endpoint
grep LLAMA_SERVER_ENDPOINT .env
# Should show: LLAMA_SERVER_ENDPOINT=http://localhost:8081

# Start stack (llama-server must be running first!)
./fluxibri up
```

------------------------------------------------------------------------

# ## Environment Configuration

Update your `.env` file:

``` properties
# llama-server endpoint (external, not Docker container)
LLAMA_SERVER_ENDPOINT=http://localhost:8081

# Model path (for manual llama-server startup)
LLAMA_SERVER_MODEL=${MODEL_CACHE}/mistral-7b-instruct-v0.2/mistral-7b-instruct-v0.2.Q4_K_M.gguf

# ARM64: Don't set LLAMA_SERVER_IMAGE - Docker service is commented out
# x86_64 with GPU: LLAMA_SERVER_IMAGE=ghcr.io/ggml-org/llama.cpp:server-cuda
# x86_64 CPU-only: LLAMA_SERVER_IMAGE=ghcr.io/ggml-org/llama.cpp:server
```

------------------------------------------------------------------------

# ## Build Options & Optimization

# ### Basic Build (No GPU)

``` bash
cmake ../.. \
  -DCMAKE_BUILD_TYPE=Release \
  -DLLAMA_BUILD_SERVER=ON \
  -DGGML_NATIVE=OFF
```

# ### Optimized Build (ARM-specific SIMD)

``` bash
cmake ../.. \
  -DCMAKE_BUILD_TYPE=Release \
  -DLLAMA_BUILD_SERVER=ON \
  -DGGML_NATIVE=ON \
  -DGGML_OPENMP=ON \
  -DGGML_CPU_FEATURES=ON \
  -DCMAKE_C_FLAGS="-march=armv8.2-a+fp16+dotprod" \
  -DCMAKE_CXX_FLAGS="-march=armv8.2-a+fp16+dotprod"
```

**Note on `-march` flags:** - `armv8-a`: Base ARMv8 (safe for all ARM64
CPUs) - `armv8.2-a+dotprod`: Enables dot-product instructions
(Cortex-A75/A76+, Apple Silicon) - `armv8.2-a+fp16`: Half-precision
floating-point (Apple Silicon, newer ARM Neoverse)

Check your CPU features:

``` bash
cat /proc/cpuinfo | grep Features
# Look for: asimd, fp, dotprod, i8mm
```

# ### With GPU Support (Not tested on ARM64)

``` bash
# Theoretical - llama.cpp ARM64 GPU support is experimental
cmake ../.. \
  -DCMAKE_BUILD_TYPE=Release \
  -DLLAMA_BUILD_SERVER=ON \
  -DGGML_CUDA=ON \
  -DCMAKE_CUDA_ARCHITECTURES=native
```

------------------------------------------------------------------------

# ## Troubleshooting

# ### "exec format error" with Docker llama_server

**Symptom:**

``` bash
docker logs compose-llama_server-1
# exec /app/llama-server: exec format error
```

**Cause:** Docker pulled AMD64 image on ARM64 system without QEMU.

**Solution:** Use locally built llama-server as described above. Docker
llama_server service is now commented out in `docker-compose.yml`.

------------------------------------------------------------------------

# ### llama-server exits immediately

**Check port availability:**

``` bash
lsof -i :8081
# If busy, change port in .env: LLAMA_SERVER_ENDPOINT=http://localhost:8082
```

**Check model path:**

``` bash
ls -lh ~/fluxibri-models/mistral-7b-instruct-v0.2/mistral-7b-instruct-v0.2.Q4_K_M.gguf
# File must exist and be readable
```

**Run in foreground to see errors:**

``` bash
./bin/llama-server -m /path/to/model.gguf --host 0.0.0.0 --port 8081
# Watch for errors like "failed to load model" or "address already in use"
```

------------------------------------------------------------------------

# ### Services can't connect to llama-server

**Verify llama-server is running:**

``` bash
curl http://localhost:8081/health
# Should return JSON: {"status":"ok"}
```

**Check Docker network access:**

``` bash
# From inside a container:
docker exec -it worker_small curl http://host.docker.internal:8081/health

# If fails, update .env:
LLAMA_SERVER_ENDPOINT=http://host.docker.internal:8081
```

On Linux, `host.docker.internal` requires Docker 20.10+. Alternatively,
use the host's actual IP:

``` bash
# Get host IP
ip addr show | grep "inet " | grep -v 127.0.0.1

# Update .env
LLAMA_SERVER_ENDPOINT=http://192.168.1.100:8081
```

------------------------------------------------------------------------

# ### Build fails with "undefined reference to `std::string`"

This is the C++ linker order issue fixed in `pkg/config/env.go`. Ensure
`-lstdc++` is at the **end** of `CGO_LDFLAGS`:

``` bash
# Check current flags
source local_env/llama_env.sh
echo $CGO_LDFLAGS
# Should end with: ... -lstdc++

# If not, regenerate:
go run ./cmd/llama_flags > local_env/llama_env.sh
```

See `docs/7_archive/fixes/TUI_and_Linker_Fixes_2025-10-04.md` for
details.

------------------------------------------------------------------------

# ## Systemd Service (Production)

Create `/etc/systemd/system/llama-server.service`:

``` ini
[Unit]
Description=llama.cpp inference server
After=network.target

[Service]
Type=simple
User=fluxibri
Group=fluxibri
WorkingDirectory=/opt/fluxibri/third_party/llama.cpp/build/arm64
ExecStart=/opt/fluxibri/third_party/llama.cpp/build/arm64/bin/llama-server \
  -m /opt/fluxibri/models/mistral-7b-instruct-v0.2/mistral-7b-instruct-v0.2.Q4_K_M.gguf \
  --host 0.0.0.0 \
  --port 8081 \
  --ctx-size 4096 \
  --log-disable
Restart=on-failure
RestartSec=5s
StandardOutput=journal
StandardError=journal
SyslogIdentifier=llama-server

# Security hardening
NoNewPrivileges=true
PrivateTmp=true
ProtectSystem=strict
ProtectHome=true
ReadWritePaths=/opt/fluxibri/models/logs

[Install]
WantedBy=multi-user.target
```

Enable and start:

``` bash
sudo systemctl daemon-reload
sudo systemctl enable llama-server
sudo systemctl start llama-server

# Check status
sudo systemctl status llama-server
sudo journalctl -u llama-server -f
```

------------------------------------------------------------------------

# ## Performance Notes

**ARM64 vs x86_64:** - **Native ARM64 build:** Full performance, \~3-5
tokens/sec on Cortex-A series - **AMD64 with QEMU:** 10-50× slower,
often crashes with "exec format error" - **Remote x86_64 server:**
Network latency (50-200ms), but full x86 performance

**Memory Requirements:** - **Q4_K_M (4-bit quantized):** \~2-3 GB RAM
for 7B model - **Q8_0 (8-bit quantized):** \~6-8 GB RAM - **FP16:** \~14
GB RAM

**CPU Usage:** - llama-server uses **all available cores** by default -
Add `--threads N` to limit (e.g., `--threads 4` for 4 cores) - With
8-core ARM CPU: expect 60-80% total CPU usage during inference

------------------------------------------------------------------------

# ## Alternative: Remote llama-server

If you have an x86_64 machine available, run llama-server there and
point Fluxibri to it:

``` bash
# On x86_64 machine (192.168.1.100):
docker run -d \
  --name llama-server \
  -p 8081:8080 \
  -v ~/fluxibri-models:/models:ro \
  ghcr.io/ggml-org/llama.cpp:server \
  -m /models/mistral-7b-instruct-v0.2/mistral-7b-instruct-v0.2.Q4_K_M.gguf \
  --host 0.0.0.0 \
  --port 8080

# On ARM64 Fluxibri machine, update .env:
LLAMA_SERVER_ENDPOINT=http://192.168.1.100:8081
```

------------------------------------------------------------------------

# ## See Also

-   **Linker Fix:**
    `docs/7_archive/fixes/TUI_and_Linker_Fixes_2025-10-04.md`
-   **llama.cpp upstream:** https://github.com/ggerganov/llama.cpp
-   **ARM64 optimization:**
    https://github.com/ggerganov/llama.cpp/blob/master/docs/backend/CPU.md
-   **CHANGELOG:** `CHANGELOG.md` \[Unreleased\] - TUI and ARM64 fixes

------------------------------------------------------------------------

# ## Quick Reference

  --------------------------------------------------------------------------------------------------------------
  Task                         Command
  ---------------------------- ---------------------------------------------------------------------------------
  Build llama-server           `cd third_party/llama.cpp/build/arm64 && cmake --build . --target llama-server`

  Start server                 `./bin/llama-server -m ~/fluxibri-models/model.gguf --host 0.0.0.0 --port 8081`

  Check health                 `curl http://localhost:8081/health`

  Stop server                  `pkill llama-server` or `Ctrl+C`

  Verify endpoint              `grep LLAMA_SERVER_ENDPOINT .env`

  Start Fluxibri               `./fluxibri up` (after llama-server is running)
  --------------------------------------------------------------------------------------------------------------

------------------------------------------------------------------------

**Last Updated:** 2025-10-04 **Tested On:** ThinkPad T14s Gen 6 (ARM64),
Ubuntu 24.04, gcc 14.2.0
