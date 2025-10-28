#!/usr/bin/env python3
"""
AXERA NPU LOAD TESTING - QUICK START GUIDE

This file displays instructions for running load tests with hardware monitoring.
Run this to see step-by-step instructions.
"""

def print_guide():
    guide = """
╔════════════════════════════════════════════════════════════════════════════════╗
║                                                                                ║
║          🚀 AXERA NPU LOAD TESTING WITH HARDWARE MONITORING 🚀                ║
║                                                                                ║
║                           QUICK START GUIDE                                   ║
║                                                                                ║
╚════════════════════════════════════════════════════════════════════════════════╝


📋 AVAILABLE TEST MODES
═══════════════════════════════════════════════════════════════════════════════

MODE 1: Full Workflow (Recommended)
────────────────────────────────────────────────────────────────────────────────

   $ bash run_axera_load_tests.sh

   This runs ALL tests sequentially:
   ✅ Phase 1: Component validation
   ✅ Phase 2: System validation  
   ✅ Phase 3: Model loading
   ✅ Phase 4: Wrapper initialization
   ✅ Phase 5: Basic inference
   ✅ Phase 6: Performance benchmark

   Duration: ~5-10 minutes
   Output: Comprehensive report with performance metrics


MODE 2: Hardware Monitor Only
────────────────────────────────────────────────────────────────────────────────

   Terminal A:
   $ bash run_axera_load_tests.sh --monitor-only

   Terminal B (in parallel):
   $ python3 test_axera_load_with_monitoring.py

   This setup:
   - Terminal A shows real-time NPU utilization, memory, temperature
   - Terminal B runs inference workloads
   - Correlate the graphs to see NPU working!

   Perfect for: Visually confirming acceleration is happening


MODE 3: Specific Test Phase
────────────────────────────────────────────────────────────────────────────────

   $ bash run_axera_load_tests.sh --phase 1   # Components only
   $ bash run_axera_load_tests.sh --phase 5   # Basic inference
   $ bash run_axera_load_tests.sh --phase 6   # Performance benchmark

   Use this to:
   - Debug specific components
   - Run quick checks
   - Focus on performance testing


MODE 4: Continuous Load Testing
────────────────────────────────────────────────────────────────────────────────

   $ bash run_axera_load_tests.sh --continuous

   Runs repeated load tests with 30s break between iterations
   Press Ctrl+C to stop

   Use this for:
   - Stress testing
   - Thermal monitoring
   - Long-running stability verification


═══════════════════════════════════════════════════════════════════════════════

🎯 RECOMMENDED WORKFLOW (For You Now)
═══════════════════════════════════════════════════════════════════════════════

Step 1: Open TWO terminals
────────────────────────────────────────────────────────────────────────────────

   Terminal A (Hardware Monitoring):
   $ cd ~/fluxibri_core
   $ source axera_venv/bin/activate
   $ python3 monitor_axera_hardware.py

   This will show real-time:
   • NPU Utilization (should jump from 0% to 50-100% during inference)
   • Memory Usage
   • CPU Load
   • Temperature


Step 2: In another terminal, run inference tests
────────────────────────────────────────────────────────────────────────────────

   Terminal B (Inference Tests):
   $ cd ~/fluxibri_core
   $ source axera_venv/bin/activate
   $ python3 test_axera_load_with_monitoring.py

   This will:
   • Load the 1.8GB Qwen2.5-Coder model
   • Run 5 different prompts with varying token counts
   • Measure tokens/second for each
   • Show backend used (Axera vs CPU)


What To Watch For
────────────────────────────────────────────────────────────────────────────────

   ✅ SUCCESS INDICATORS:
   • Terminal A: NPU Utilization jumps to 50-100% during inference
   • Terminal B: Speed > 10 tokens/sec (vs 2.7 baseline)
   • Memory stays allocated in Terminal A
   • Backend shows "axera" not "cpu"

   ❌ FAILURE INDICATORS:
   • NPU stays at 0% utilization
   • Speed < 3 tokens/sec
   • Terminal shows "Error" or "connection refused"
   • Backend shows "cpu"


═══════════════════════════════════════════════════════════════════════════════

📊 EXPECTED PERFORMANCE
═══════════════════════════════════════════════════════════════════════════════

Baseline (CPU-only):
   • Speed: 2.7 tokens/sec
   • NPU Util: 0%
   • Temperature: ~40°C

With Axera NPU Bridge:
   • Speed: 15-40 tokens/sec (5-15x speedup!)
   • NPU Util: 50-95%
   • Temperature: 45-55°C

With Full Compiler (Future):
   • Speed: 50-200+ tokens/sec (20-70x speedup!)
   • NPU Util: 95%+
   • Temperature: 55-65°C


═══════════════════════════════════════════════════════════════════════════════

🔧 TROUBLESHOOTING
═══════════════════════════════════════════════════════════════════════════════

Problem: "axcl-smi not found"
Solution: Ensure Axera SDK is installed: which axcl-smi

Problem: "Model not found"
Solution: Download model: python3 cmd/download_models_env/main.py

Problem: "Module not found" errors
Solution: Activate venv: source axera_venv/bin/activate

Problem: "Connection refused" to embed_server
Solution: This is expected - not needed for this test

Problem: NPU stays at 0% utilization
Solution: Check if bridge is being loaded - see logs in Terminal B


═══════════════════════════════════════════════════════════════════════════════

📁 TEST FILES CREATED
═══════════════════════════════════════════════════════════════════════════════

   run_axera_load_tests.sh
   ├─ Master orchestration script
   └─ Calls individual test modules

   test_axera_comprehensive.py
   ├─ Phase 1-6 test suite
   ├─ Component validation
   ├─ System checks
   ├─ Model loading
   ├─ Performance benchmarking
   └─ Creates detailed report

   test_axera_load_with_monitoring.py
   ├─ Real-time hardware monitoring
   ├─ Inference workloads
   ├─ Per-test reporting
   └─ Performance statistics

   monitor_axera_hardware.py
   ├─ Live NPU metrics collection
   ├─ Beautiful terminal UI (if rich installed)
   ├─ Historical tracking
   └─ Easy interpretation


═══════════════════════════════════════════════════════════════════════════════

🚀 QUICK COMMANDS
═══════════════════════════════════════════════════════════════════════════════

   # Full test workflow
   bash run_axera_load_tests.sh

   # Monitor only (run in terminal A)
   python3 monitor_axera_hardware.py

   # Load tests (run in terminal B)
   python3 test_axera_load_with_monitoring.py

   # Specific phase
   python3 test_axera_comprehensive.py --phase 6

   # All phases individually
   for i in 1 2 3 4 5 6; do
       python3 test_axera_comprehensive.py --phase $i
   done


═══════════════════════════════════════════════════════════════════════════════

✨ WHAT'S HAPPENING UNDER THE HOOD
═══════════════════════════════════════════════════════════════════════════════

When you run tests with the bridge:

   1. Prompt text → Tokenized (CPU)
   2. Embeddings → Generated (CPU)
   3. For each token:
      a. GGUF weights → Extracted (CPU)
      b. Quantized tensors → Sent to Axera NPU (DMA)
      c. Attention/MLP → Computed on NPU (50-100% util!)
      d. Logits → Returned (DMA back)
   4. Softmax + sampling → Token selected (CPU)
   5. Output → Next iteration

NPU accelerates steps 3a-3d where most compute happens!

That's why we see:
   ✅ 5-15x speedup overall
   ✅ 50-100% NPU utilization
   ✅ CPU relatively idle
   ✅ Consistent performance


═══════════════════════════════════════════════════════════════════════════════

📞 NEXT STEPS
═══════════════════════════════════════════════════════════════════════════════

   1. Run full workflow: bash run_axera_load_tests.sh
   2. Observe hardware metrics in real-time
   3. Verify 5-15x speedup achieved
   4. Integrate with Fluxibri orchestrator
   5. Deploy to production!


═══════════════════════════════════════════════════════════════════════════════

Ready? Start with:

   bash run_axera_load_tests.sh

═══════════════════════════════════════════════════════════════════════════════
"""
    print(guide)

if __name__ == "__main__":
    print_guide()
