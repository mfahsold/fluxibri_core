#!/bin/bash

# Exit on any error
set -e

# Function to clean up background processes
cleanup() {
    echo "--- Cleaning up background processes ---"
    # Kill the axera-worker process by its specific command to avoid killing other processes
    pkill -f "/home/codeai/fluxibri_core/axera-worker" || true
    echo "Cleanup complete."
}

# Trap script exit to ensure cleanup runs
trap cleanup EXIT

# 1. Build the worker
echo "--- Building axera-worker ---"
go build -o /home/codeai/fluxibri_core/axera-worker /home/codeai/fluxibri_core/cmd/axera-worker

# 2. Start the axera-worker in the background
echo "--- Starting axera-worker in the background ---"
/home/codeai/fluxibri_core/axera-worker &
WORKER_PID=$!
echo "axera-worker started with PID: $WORKER_PID"

# Give the worker a moment to initialize and start its gRPC server
sleep 5

# 3. Run the Python test harness
echo "--- Running live inference test harness ---"
source .venv/bin/activate
python3 /home/codeai/fluxibri_core/tests/live_inference_harness.py

echo "--- Test script finished ---"

# The cleanup function will be called automatically on exit.
