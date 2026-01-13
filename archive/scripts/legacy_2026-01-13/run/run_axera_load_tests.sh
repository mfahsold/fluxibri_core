#!/bin/bash
##############################################################################
# AXERA NPU LOAD TEST - QUICK START GUIDE
#
# This script sets up and runs the complete Axera NPU testing workflow
# with real-time hardware monitoring.
#
# Usage:
#   bash run_axera_load_tests.sh [--monitor-only] [--phase N] [--continuous]
#
##############################################################################

set -e

PROJECT_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
VENV_PATH="${PROJECT_ROOT}/axera_venv"

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
CYAN='\033[0;36m'
NC='\033[0m' # No Color

# Parse arguments
MONITOR_ONLY=false
PHASE=""
CONTINUOUS=false

while [[ $# -gt 0 ]]; do
    case $1 in
        --monitor-only)
            MONITOR_ONLY=true
            shift
            ;;
        --phase)
            PHASE="$2"
            shift 2
            ;;
        --continuous)
            CONTINUOUS=true
            shift
            ;;
        *)
            echo "Unknown option: $1"
            exit 1
            ;;
    esac
done

# Helper functions
print_header() {
    echo -e "\n${CYAN}╔════════════════════════════════════════════════════════════════════════════════╗${NC}"
    echo -e "${CYAN}║${NC} $1"
    echo -e "${CYAN}╚════════════════════════════════════════════════════════════════════════════════╝${NC}\n"
}

print_step() {
    echo -e "${BLUE}→${NC} $1"
}

print_success() {
    echo -e "${GREEN}✅${NC} $1"
}

print_error() {
    echo -e "${RED}❌${NC} $1"
}

print_warning() {
    echo -e "${YELLOW}⚠️${NC}  $1"
}

# Check prerequisites
print_header "CHECKING PREREQUISITES"

print_step "Checking virtual environment..."
if [ ! -d "$VENV_PATH" ]; then
    print_error "Virtual environment not found at: $VENV_PATH"
    print_step "Please run: source $VENV_PATH/bin/activate"
    exit 1
fi
print_success "Virtual environment found"

print_step "Activating virtual environment..."
source "$VENV_PATH/bin/activate"
print_success "Virtual environment activated"

print_step "Checking axcl-smi..."
if ! command -v axcl-smi &> /dev/null; then
    print_error "axcl-smi not found in PATH"
    exit 1
fi
print_success "axcl-smi available"

print_step "Checking Python modules..."
for module in llama_cpp numpy; do
    if ! python3 -c "import $module" 2>/dev/null; then
        print_error "Missing module: $module"
        exit 1
    fi
done
print_success "All Python modules available"

# Check model
print_step "Checking GGUF model..."
MODEL_PATH="$HOME/fluxibri_models/Qwen2.5-Coder-3B-Q4_K_M.gguf"
if [ ! -f "$MODEL_PATH" ]; then
    print_error "Model not found: $MODEL_PATH"
    exit 1
fi
MODEL_SIZE=$(du -h "$MODEL_PATH" | cut -f1)
print_success "Model found (${MODEL_SIZE})"

# Main workflow
if [ "$MONITOR_ONLY" = true ]; then
    # Monitor only mode
    print_header "STARTING HARDWARE MONITOR ONLY"
    print_step "Open another terminal and run tests"
    print_step "This will display real-time hardware metrics"
    echo ""
    python3 "$PROJECT_ROOT/monitor_axera_hardware.py"

elif [ -n "$PHASE" ]; then
    # Specific phase
    print_header "RUNNING TEST PHASE $PHASE"
    python3 "$PROJECT_ROOT/test_axera_comprehensive.py" --phase "$PHASE"

elif [ "$CONTINUOUS" = true ]; then
    # Continuous load testing
    print_header "STARTING CONTINUOUS LOAD TEST"
    print_warning "This will run repeatedly until you press Ctrl+C"
    
    # Start monitor in background
    print_step "Starting hardware monitor..."
    python3 "$PROJECT_ROOT/monitor_axera_hardware.py" &
    MONITOR_PID=$!
    sleep 1
    
    # Run tests in loop
    iteration=1
    while true; do
        print_header "ITERATION $iteration"
        python3 "$PROJECT_ROOT/test_axera_load_with_monitoring.py"
        iteration=$((iteration + 1))
        
        echo -e "\n${YELLOW}→ Waiting 30s before next iteration...${NC}\n"
        sleep 30
    done

else
    # Full workflow
    print_header "FULL AXERA NPU TEST WORKFLOW"
    
    print_step "Step 1/3: Running comprehensive test suite..."
    python3 "$PROJECT_ROOT/test_axera_comprehensive.py"
    
    print_step "Step 2/3: Starting hardware monitor (background)..."
    python3 "$PROJECT_ROOT/monitor_axera_hardware.py" &
    MONITOR_PID=$!
    sleep 2
    
    print_step "Step 3/3: Running load tests with monitoring..."
    python3 "$PROJECT_ROOT/test_axera_load_with_monitoring.py"
    
    # Kill monitor
    if [ ! -z "$MONITOR_PID" ]; then
        kill $MONITOR_PID 2>/dev/null || true
    fi
    
    print_header "TEST WORKFLOW COMPLETE"
fi

print_success "Done!"
