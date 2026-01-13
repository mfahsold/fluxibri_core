#!/bin/bash
# LLM8850 Service Discovery & Startup Script
# Find and start Axera services on Raspberry Pi 5
# Created: 2025-10-27

set -e

RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

print_section() {
    echo -e "\n${BLUE}════════════════════════════════════════${NC}"
    echo -e "${BLUE}$1${NC}"
    echo -e "${BLUE}════════════════════════════════════════${NC}\n"
}

print_success() {
    echo -e "${GREEN}✓${NC} $1"
}

print_error() {
    echo -e "${RED}✗${NC} $1"
}

print_warning() {
    echo -e "${YELLOW}⚠${NC} $1"
}

print_info() {
    echo -e "${BLUE}ℹ${NC} $1"
}

# Step 1: Find Axera Installation
print_section "STEP 1: Locating Axera Installation"

print_info "Searching for Axera files... (this may take a moment)"

AXERA_PATHS=()

# Search in common locations
for path in /opt /home /usr/local /soc /data /root; do
    if [ -d "$path" ]; then
        # Look for Axera SDK files
        if find "$path" -maxdepth 3 -type f -name "*main_api*" 2>/dev/null | grep -q .; then
            AXERA_PATHS+=($(find "$path" -maxdepth 3 -type d \( -name "*axera*" -o -name "*AXERA*" -o -name "*qwen*" \) 2>/dev/null | head -5))
        fi
    fi
done

# Also search entire home directory more carefully
if [ -z "${AXERA_PATHS[@]}" ]; then
    print_info "Searching home directory for Python files..."
    AXERA_PATHS+=($(find /home -type f -name "*.py" -exec grep -l "main_api\|ax_llm\|qwen.*tokenizer" {} \; 2>/dev/null | xargs dirname | sort -u | head -10))
fi

if [ ${#AXERA_PATHS[@]} -gt 0 ]; then
    print_success "Found ${#AXERA_PATHS[@]} potential Axera locations:"
    for i in "${!AXERA_PATHS[@]}"; do
        echo "  $((i+1)). ${AXERA_PATHS[$i]}"
    done
else
    print_error "Could not find Axera installation!"
    print_info "Common search paths:"
    echo "  • /opt/axera"
    echo "  • /home/*/axera"
    echo "  • /usr/local/axera"
    echo "  • /soc/axera"
    echo ""
    print_warning "Please check the installation manually:"
    echo "  ls -la /opt/"
    echo "  ls -la /home/"
    echo "  find / -name 'main_api.py' 2>/dev/null"
    exit 1
fi

# Step 2: Look for startup scripts
print_section "STEP 2: Looking for Startup Scripts"

STARTUP_SCRIPTS=()

for path in "${AXERA_PATHS[@]}"; do
    if [ -d "$path" ]; then
        # Look for shell scripts
        scripts=$(find "$path" -maxdepth 2 -name "*.sh" -o -name "main_api.py" -o -name "*tokenizer*.py" 2>/dev/null | head -10)
        if [ ! -z "$scripts" ]; then
            STARTUP_SCRIPTS+=($(echo "$scripts"))
        fi
    fi
done

if [ ${#STARTUP_SCRIPTS[@]} -gt 0 ]; then
    print_success "Found ${#STARTUP_SCRIPTS[@]} startup files:"
    for i in "${!STARTUP_SCRIPTS[@]}"; do
        echo "  $((i+1)). ${STARTUP_SCRIPTS[$i]}"
    done
else
    print_warning "No obvious startup scripts found"
    print_info "You may need to start services manually or compile from source"
fi

# Step 3: Check current running processes
print_section "STEP 3: Checking Running Processes"

if ps aux | grep -E "main_api|qwen.*tokenizer" | grep -v grep >/dev/null; then
    print_success "Axera services are already running:"
    ps aux | grep -E "main_api|qwen.*tokenizer" | grep -v grep
else
    print_warning "No Axera services currently running"
fi

# Step 4: Check ports
print_section "STEP 4: Checking API Ports"

if nc -zv 127.0.0.1 8000 2>/dev/null; then
    print_success "Port 8000 is OPEN (API service running)"
    curl -s -X POST http://127.0.0.1:8000/health | head -c 200
    echo ""
else
    print_warning "Port 8000 is CLOSED (API service not running)"
fi

if nc -zv 127.0.0.1 12345 2>/dev/null; then
    print_success "Port 12345 is OPEN (Tokenizer service running)"
else
    print_warning "Port 12345 is CLOSED (Tokenizer service not running)"
fi

# Step 5: Interactive startup menu
print_section "STEP 5: Service Startup Options"

echo "What would you like to do?"
echo ""
echo "1. Try automatic startup (attempt all found scripts)"
echo "2. Start main_api manually (if found)"
echo "3. Start tokenizer manually (if found)"
echo "4. Show all diagnostic info again"
echo "5. Exit (I'll find it myself)"
echo ""

read -p "Enter choice (1-5): " choice

case $choice in
    1)
        print_info "Attempting to start all found services..."
        for script in "${STARTUP_SCRIPTS[@]}"; do
            if [[ "$script" == *.sh ]]; then
                print_info "Running: $script"
                bash "$script" &
                sleep 2
            elif [[ "$script" == *.py ]]; then
                print_info "Running: python3 $script"
                python3 "$script" &
                sleep 2
            fi
        done
        print_info "Services started in background. Checking..."
        sleep 3
        ps aux | grep -E "main_api|qwen|python" | grep -v grep
        ;;
    2)
        for script in "${STARTUP_SCRIPTS[@]}"; do
            if [[ "$script" == *"main_api"* ]]; then
                print_info "Starting main_api: $script"
                if [[ "$script" == *.sh ]]; then
                    bash "$script"
                else
                    python3 "$script"
                fi
                break
            fi
        done
        ;;
    3)
        for script in "${STARTUP_SCRIPTS[@]}"; do
            if [[ "$script" == *"tokenizer"* ]]; then
                print_info "Starting tokenizer: $script"
                if [[ "$script" == *.sh ]]; then
                    bash "$script"
                else
                    python3 "$script"
                fi
                break
            fi
        done
        ;;
    4)
        echo "Detailed diagnostic information:"
        echo ""
        echo "System Info:"
        uname -a
        echo ""
        echo "Kernel Modules:"
        lsmod | grep -i axe
        echo ""
        echo "Environment Variables:"
        env | grep -i axe || echo "(none found)"
        echo ""
        echo "Installed Python Packages:"
        pip list | grep -E "llama|ollama|onnx|torch|axera" || echo "(none matching)"
        ;;
    5)
        print_info "Exiting. You can manually start services from:"
        for path in "${AXERA_PATHS[@]}"; do
            echo "  $path"
        done
        exit 0
        ;;
    *)
        print_error "Invalid choice"
        exit 1
        ;;
esac

# Step 6: Verification
print_section "STEP 6: Verification"

sleep 2

print_info "Checking ports..."
netstat -tlnp 2>/dev/null | grep -E ":8000|:12345" || echo "Ports not yet listening"

print_info "Checking processes..."
ps aux | grep -E "main_api|qwen|tokenizer" | grep -v grep || echo "No processes found"

print_info "Testing API..."
curl -s -X POST http://127.0.0.1:8000/health 2>/dev/null && print_success "API responding!" || print_warning "API not responding yet"

print_section "NEXT STEPS"

echo "1. If services started successfully, verify with:"
echo "   python3 cmd/llm8850_diagnostics.py"
echo ""
echo "2. If services didn't start, try these manual commands:"
echo ""
for i in "${!STARTUP_SCRIPTS[@]}"; do
    script="${STARTUP_SCRIPTS[$i]}"
    echo "   # Option $((i+1))"
    if [[ "$script" == *.sh ]]; then
        echo "   bash $script"
    else
        echo "   python3 $script"
    fi
    echo "   # Then in another terminal:"
    echo "   python3 cmd/llm8850_diagnostics.py"
    echo ""
done

echo "3. For help, see: docs/technical/guides/LLM8850_Startup_Guide.md"
echo ""
