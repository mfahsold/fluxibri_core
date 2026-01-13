#!/usr/bin/env bash
# llm8850_quick_commands.sh
# Quick reference card for LLM8850 Axera NPU commands
# Place in /home/codeai/fluxibri_core/scripts/

set -e

SCRIPT_DIR="$( cd "$( dirname "${BASH_SOURCE[0]}" )" && pwd )"
PROJECT_ROOT="$(dirname "$SCRIPT_DIR")"

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

print_section() {
    echo -e "${BLUE}╔════════════════════════════════════════════════════════════════╗${NC}"
    echo -e "${BLUE}║${NC} $1"
    echo -e "${BLUE}╚════════════════════════════════════════════════════════════════╝${NC}"
}

print_cmd() {
    echo -e "${YELLOW}►${NC} $1"
}

print_desc() {
    echo -e "  ${GREEN}✓${NC} $1"
}

# Main menu
show_menu() {
    clear
    echo
    print_section "LLM8850 Axera NPU Quick Commands"
    echo
    echo "Choose a diagnostic task:"
    echo
    echo "  1) Full Hardware Diagnostics"
    echo "  2) Test API Endpoints (Inference)"
    echo "  3) Check Services & Processes"
    echo "  4) Memory & Performance Status"
    echo "  5) Network Configuration"
    echo "  6) Remote Diagnostics (for llm8850)"
    echo "  7) Tokenizer Service Status"
    echo "  8) Performance Benchmark"
    echo "  9) Show All Commands Reference"
    echo "  0) Exit"
    echo
}

cmd_full_diagnostics() {
    print_section "Full Hardware Diagnostics"
    echo
    cd "$PROJECT_ROOT"
    if [ ! -d ".venv" ]; then
        echo -e "${RED}Virtual environment not found!${NC}"
        echo "Run: python3 -m venv .venv && source .venv/bin/activate"
        return
    fi
    source .venv/bin/activate
    print_cmd "python3 cmd/llm8850_diagnostics.py"
    echo "Running diagnostics..."
    python3 cmd/llm8850_diagnostics.py
}

cmd_test_api() {
    print_section "Testing API Endpoints"
    echo
    
    print_desc "Testing Health Check..."
    print_cmd "curl -X POST http://127.0.0.1:8000/health"
    curl -X POST http://127.0.0.1:8000/health 2>/dev/null | jq . 2>/dev/null || echo "Failed to reach API"
    echo
    
    print_desc "Testing Text Generation..."
    print_cmd "curl -X POST http://127.0.0.1:8000/api/generate"
    curl -X POST http://127.0.0.1:8000/api/generate \
        -H "Content-Type: application/json" \
        -d '{"prompt":"What is AI?","max_tokens":30}' 2>/dev/null | jq . 2>/dev/null || echo "Failed to generate"
    echo
}

cmd_check_services() {
    print_section "Checking Services & Processes"
    echo
    
    print_desc "Axera LLM Processes:"
    print_cmd "ps aux | grep -E 'ax_llm|main_api|qwen.*tokenizer'"
    ps aux | grep -E 'ax_llm|main_api|qwen.*tokenizer|gradio' | grep -v grep || echo "No processes found"
    echo
    
    print_desc "Open Network Services:"
    print_cmd "netstat -tlnp | grep -E ':8000|:12345|:7860'"
    netstat -tlnp 2>/dev/null | grep -E ':8000|:12345|:7860' || ss -tlnp | grep -E ':8000|:12345|:7860' || echo "Services info not available"
    echo
}

cmd_memory_status() {
    print_section "Memory & Performance Status"
    echo
    
    print_desc "System RAM:"
    print_cmd "free -h"
    free -h
    echo
    
    print_desc "CPU Usage:"
    print_cmd "top -bn1 | head -20"
    top -bn1 | head -20
    echo
}

cmd_network() {
    print_section "Network Configuration"
    echo
    
    print_desc "Local IP Address:"
    print_cmd "hostname -I"
    hostname -I
    echo
    
    print_desc "Network Interfaces:"
    print_cmd "ip link show"
    ip link show | grep -E "^[0-9]|UP|DOWN"
    echo
}

cmd_remote_diagnostics() {
    print_section "Remote Diagnostics for LLM8850"
    echo
    read -p "Enter llm8850 IP address: " remote_ip
    read -p "Enter llm8850 username (default: root): " remote_user
    remote_user=${remote_user:-root}
    
    echo "Running remote diagnostics on ${remote_ip}..."
    print_cmd "ssh ${remote_user}@${remote_ip} \"ps aux | grep -E 'ax_llm|main_api'\""
    ssh "${remote_user}@${remote_ip}" "ps aux | grep -E 'ax_llm|main_api'" 2>/dev/null || echo "Could not connect"
    echo
}

cmd_tokenizer() {
    print_section "Tokenizer Service Status"
    echo
    
    print_desc "Checking Tokenizer on port 12345..."
    print_cmd "curl http://127.0.0.1:12345/get_uid"
    
    response=$(curl -s http://127.0.0.1:12345/get_uid 2>/dev/null || echo "")
    if [ -z "$response" ]; then
        echo -e "${RED}✗ Tokenizer service not available${NC}"
        echo "  Is the tokenizer service running?"
        echo "  Start it with: python3 cmd/axera_inference.py --start-tokenizer"
    else
        echo -e "${GREEN}✓ Tokenizer service available${NC}"
        echo "  UID: $response"
    fi
    echo
}

cmd_benchmark() {
    print_section "Performance Benchmark"
    echo
    
    cd "$PROJECT_ROOT"
    if [ ! -d ".venv" ]; then
        echo "Virtual environment not found!"
        return
    fi
    source .venv/bin/activate
    
    print_desc "Running inference speed test..."
    python3 - <<'PYTHON'
import requests
import time
import sys

api_url = "http://127.0.0.1:8000"
prompts = [
    ("Short", "Hello"),
    ("Medium", "What is machine learning?"),
    ("Long", "Explain quantum computing, neural networks, and AI systems in detail.")
]

print("\n│ Prompt       │ Time (s) │ Est. Tok/s │")
print("├──────────────┼──────────┼───────────┤")

for name, prompt in prompts:
    try:
        start = time.time()
        response = requests.post(
            f"{api_url}/api/generate",
            json={"prompt": prompt, "max_tokens": 100},
            timeout=30
        )
        elapsed = time.time() - start
        
        # Estimate tokens (roughly 4 chars per token)
        if response.status_code == 200:
            try:
                data = response.json()
                output_chars = len(str(data.get("message", "")))
                tokens = max(1, output_chars // 4)
                tok_s = tokens / elapsed
                print(f"│ {name:12} │ {elapsed:8.2f} │ {tok_s:9.2f} │")
            except:
                print(f"│ {name:12} │ {elapsed:8.2f} │ N/A       │")
    except requests.exceptions.ConnectionError:
        print(f"│ {name:12} │ ERROR: Cannot connect to API")
        break
    except Exception as e:
        print(f"│ {name:12} │ ERROR: {str(e)[:20]}")

print("└──────────────┴──────────┴───────────┘")
print("\nExpected: ~10.57 tok/s on Axera NPU")
print("          ~2.0 tok/s on CPU")
PYTHON
    echo
}

cmd_show_all() {
    print_section "All Quick Commands Reference"
    echo
    
    cat << 'EOF'
HARDWARE DETECTION
──────────────────
  • lsusb | grep -i axera             → USB device detection
  • lspci | grep -i axera             → PCIe device detection
  • ls -la /dev/axe*                  → Device files
  • dmesg | grep -i axe | tail -20    → Kernel messages

API TESTING (Port 8000)
───────────────────────
  • curl -X POST http://127.0.0.1:8000/health
    → Check API health
  
  • curl -X POST http://127.0.0.1:8000/api/generate \
      -H "Content-Type: application/json" \
      -d '{"prompt":"Hello","max_tokens":50}'
    → Generate text
  
  • curl -X POST http://127.0.0.1:8000/api/chat \
      -H "Content-Type: application/json" \
      -d '{"messages":[{"role":"user","content":"Hi"}]}'
    → Chat interface

TOKENIZER SERVICE (Port 12345)
────────────────────────────────
  • curl http://127.0.0.1:12345/get_uid
    → Get session ID
  
  • curl "http://127.0.0.1:12345/bos_id?uid=YOUR_UID"
    → Get beginning-of-sequence token

PROCESS MONITORING
───────────────────
  • ps aux | grep -E 'ax_llm|main_api'
    → Find running processes
  
  • watch -n 1 'top -bn1 | head -20'
    → Monitor CPU/memory in real-time
  
  • watch -n 1 'ps aux | grep main_api'
    → Watch API process

MEMORY STATUS
──────────────
  • free -h                           → System RAM
  • cat /proc/ax_cmm_info             → NPU memory (CMM)
  • vcgencmd get_mem gpu              → GPU memory

DIAGNOSTICS
────────────
  • python3 cmd/llm8850_diagnostics.py
    → Full hardware diagnostics
  
  • python3 cmd/llm8850_diagnostics.py --remote 192.168.1.100
    → Remote diagnostics
  
  • python3 cmd/npu_detector.py
    → Detect available NPU/GPU

REMOTE ACCESS
──────────────
  • ssh user@llm8850_ip
    → SSH into device
  
  • scp cmd/llm8850_diagnostics.py user@llm8850_ip:~/
    → Copy diagnostics to device
  
  • python3 cmd/llm8850_diagnostics.py --remote llm8850_ip --port 8000
    → Remote diagnostics from here

TROUBLESHOOTING
────────────────
  Problem: "Connection refused" on port 8000
    → ps aux | grep main_api           (check if running)
    → netstat -tlnp | grep 8000        (check port)
  
  Problem: Slow inference (< 5 tok/s)
    → cat /proc/ax_cmm_info           (check NPU memory)
    → top -p $(pgrep main_api)        (check resource usage)
  
  Problem: Tokenizer not available
    → ps aux | grep tokenizer          (check if running)
    → curl http://127.0.0.1:12345/    (test connectivity)
EOF
    echo
}

# Main loop
main() {
    while true; do
        show_menu
        read -p "Enter your choice (0-9): " choice
        
        case $choice in
            1) cmd_full_diagnostics ;;
            2) cmd_test_api ;;
            3) cmd_check_services ;;
            4) cmd_memory_status ;;
            5) cmd_network ;;
            6) cmd_remote_diagnostics ;;
            7) cmd_tokenizer ;;
            8) cmd_benchmark ;;
            9) cmd_show_all ;;
            0) echo -e "\n${GREEN}Goodbye!${NC}\n"; exit 0 ;;
            *) echo -e "\n${RED}Invalid choice. Please try again.${NC}\n" ;;
        esac
        
        read -p "Press Enter to continue..."
    done
}

# Run if not sourced
if [ "${BASH_SOURCE[0]}" == "${0}" ]; then
    main
fi
