╔═══════════════════════════════════════════════════════════════════════════════╗
║                           LLM8850 AXERA NPU TOOLKIT                          ║
║                    Complete Integration Package for Raspberry Pi 5            ║
║                                Updated: 2025-10-27                           ║
╚═══════════════════════════════════════════════════════════════════════════════╝

📌 QUICK START
═══════════════════════════════════════════════════════════════════════════════

Your Axera M.2 HAT is DETECTED and READY. Services just need to be started.

1. IMMEDIATELY RUN:
   bash scripts/find_and_start_axera.sh

2. THEN RUN:
   python3 cmd/llm8850_diagnostics.py

3. SHARE RESULTS with your AI assistant


📚 DOCUMENTATION FILES (Read in Order)
═══════════════════════════════════════════════════════════════════════════════

Start Here:
  → LLM8850_README.txt (this file)
     Current status and quick reference

Next:
  → LLM8850_ACTION_PLAN.txt
     Detailed analysis of what was found and what to do

Reference:
  → LLM8850_QUICK_COMMANDS.md
     Copy-paste command reference sheet

Detailed Guides:
  → docs/technical/guides/LLM8850_Hardware_Analysis.md
     Complete hardware specifications and commands
  
  → docs/technical/guides/LLM8850_Startup_Guide.md
     Troubleshooting and detailed startup procedures


🛠️ TOOLS AVAILABLE
═══════════════════════════════════════════════════════════════════════════════

Main Startup Tool:
  scripts/find_and_start_axera.sh
    Purpose: Find and start Axera services interactively
    Usage: bash scripts/find_and_start_axera.sh
    When: First time setup

Diagnostics Tool:
  cmd/llm8850_diagnostics.py
    Purpose: Full hardware analysis and performance testing
    Usage: python3 cmd/llm8850_diagnostics.py
    When: After services start, to verify everything works

Interactive Menu:
  scripts/llm8850_quick_commands.sh
    Purpose: Manual testing with 9 diagnostic options
    Usage: bash scripts/llm8850_quick_commands.sh
    When: For detailed manual testing

Toolkit Info:
  cmd/llm8850_toolkit_info.py
    Purpose: Show what was created and how to use it
    Usage: python3 cmd/llm8850_toolkit_info.py
    When: Need to understand the toolkit


📊 CURRENT HARDWARE STATUS
═══════════════════════════════════════════════════════════════════════════════

✅ DETECTED:
  • Axera LLM8850 M.2 HAT (PCIe interface)
  • Kernel modules: LOADED
  • ARM64 CPU: 4 cores @ 2.4 GHz
  • System RAM: 15GB (9.5GB available)
  • Network: Connected (192.168.2.118)

❌ NOT RUNNING:
  • API Server (port 8000)
  • Tokenizer Service (port 12345)

→ NEXT: Start services with find_and_start_axera.sh


🎯 WHAT YOU'LL ACHIEVE
═══════════════════════════════════════════════════════════════════════════════

Hardware Validation:
  ✓ Confirm M.2 HAT is working
  ✓ Verify API responding
  ✓ Test tokenizer service
  ✓ Measure actual throughput

Performance Verification:
  ✓ Expected: 10.57 tok/s (vs 1.72 tok/s current)
  ✓ That's 514% faster!
  ✓ 95 ms per token (vs 580 ms today)

Integration Planning:
  ✓ Document findings
  ✓ Plan Fluxibri integration
  ✓ Set up automatic backend selection
  ✓ Deploy end-to-end


📋 YOUR WORKFLOW
═══════════════════════════════════════════════════════════════════════════════

Step 1: Start Services (5 minutes)
  1. Run: bash scripts/find_and_start_axera.sh
  2. Follow interactive prompts
  3. Verify processes are running

Step 2: Verify Hardware (5 minutes)
  1. Run: python3 cmd/llm8850_diagnostics.py
  2. Check: API Available: ✓
  3. Check: Throughput: ~10.57 tok/s

Step 3: Share Results (1 minute)
  1. Copy diagnostic output or JSON report
  2. Share with your AI assistant
  3. Discuss integration strategy

Step 4: Integrate (Optional, guided later)
  1. Update ask.sh
  2. Test end-to-end
  3. Benchmark vs Vulkan
  4. Deploy optimizations


🔧 TROUBLESHOOTING QUICK START
═══════════════════════════════════════════════════════════════════════════════

If find_and_start_axera.sh can't find Axera:

1. Check where it's installed:
   find /home -type f -name "*.py" 2>/dev/null | head -20

2. Check for Python packages:
   pip list | grep -i axera

3. Check system packages:
   dpkg -l | grep -i axera

4. Search entire system:
   find / -type f -name "main_api*" 2>/dev/null

5. Ask for help (provide the output above)


If services start but API doesn't respond:

1. Check if port 8000 is listening:
   netstat -tlnp | grep 8000

2. Check process is still running:
   ps aux | grep main_api

3. Check for errors:
   # If you started it manually, what's the output?

4. Try diagnostic check:
   curl -X POST http://127.0.0.1:8000/health


🆘 WHEN IN DOUBT
═══════════════════════════════════════════════════════════════════════════════

1. Check the detailed guides:
   • LLM8850_ACTION_PLAN.txt (you are here)
   • docs/technical/guides/LLM8850_Startup_Guide.md

2. Run diagnostics:
   python3 cmd/llm8850_diagnostics.py

3. Try manual commands:
   cat LLM8850_QUICK_COMMANDS.md

4. Check hardware:
   lsusb && lspci | grep -i axera

5. Share results with AI assistant


📁 FILE STRUCTURE
═══════════════════════════════════════════════════════════════════════════════

fluxibri_core/
├── LLM8850_README.txt (YOU ARE HERE)
├── LLM8850_ACTION_PLAN.txt (Analysis & action items)
├── LLM8850_QUICK_COMMANDS.md (Command reference)
├── axera_diagnostics_report.json (Your hardware report)
│
├── cmd/
│   ├── llm8850_diagnostics.py (Main hardware analysis tool)
│   ├── llm8850_toolkit_info.py (Toolkit overview)
│   ├── axera_inference.py (HTTP bridge - ready to use)
│   └── npu_detector.py (Axera detection - configured)
│
├── scripts/
│   ├── find_and_start_axera.sh (MAIN - Use this first!)
│   └── llm8850_quick_commands.sh (Interactive menu)
│
└── docs/technical/guides/
    ├── LLM8850_Hardware_Analysis.md (Detailed specs & commands)
    └── LLM8850_Startup_Guide.md (Troubleshooting guide)


✨ SUMMARY
═══════════════════════════════════════════════════════════════════════════════

YOUR HARDWARE IS READY! ✓

The Axera LLM8850 M.2 HAT is installed, detected by the kernel, and ready to use.
All you need to do is:

  1. bash scripts/find_and_start_axera.sh
  2. python3 cmd/llm8850_diagnostics.py
  3. Share results

Expected outcome: 10.57 tok/s (6-8x faster than current Vulkan GPU)


═══════════════════════════════════════════════════════════════════════════════
                    Ready to start? Run this command:

                  bash /home/codeai/fluxibri_core/scripts/find_and_start_axera.sh

═══════════════════════════════════════════════════════════════════════════════

Created with care for your Raspberry Pi 5 + Axera LLM8850 setup
Questions? Check the detailed guides or share your diagnostic output
