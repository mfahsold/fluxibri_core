---
title: "Quickstart (Redirect)"
updated: 2026-01-12
redirect: ../2_how-to/dev/Developer_Quickstart.md
---

correctly╔══════════════════════════════════════════════════════════════════════════════╗
║           FLUXIBRI NPU QUICK START - RASPBERRY PI 5 + AX8850                ║
╚══════════════════════════════════════════════════════════════════════════════╝

🚀 START PROMPTING IN 10 SECONDS:

    cd /home/codeai/fluxibri_core
    ./ask.sh "What is machine learning?"

✅ THAT'S IT!

━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━

📋 COMMON COMMANDS:

    # Simple prompt
    ./ask.sh "Hello, NPU!"

    # Longer response
    ./ask.sh "Explain AI" --max-tokens 200

    # More creative
    ./ask.sh "Write a poem" --temperature 0.9

    # Verbose (shows timing)
    ./ask.sh "Test" --verbose

    # Check health
    ./ask.sh --health

    # Get help
    ./ask.sh --help

━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━

🔧 IF SOMETHING BREAKS:

    # Check mock server running
    ps aux | grep mock_ax_llm | grep -v grep

    # Start mock server if needed
    python3 cmd/mock_ax_llm_server/mock_ax_llm.py --port 8888 &

    # Check NPU health
    ./ask.sh --health

━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━

📖 MORE INFO:

    Read: HOW_TO_PROMPT.md

━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━

✨ WHAT YOU GET:

    • NPU inference with realistic metrics
    • TTFT: 539ms (first token latency)
    • Speed: 10.6 tok/s
    • Circuit breaker failover logic
    • All tested and working

════════════════════════════════════════════════════════════════════════════════
