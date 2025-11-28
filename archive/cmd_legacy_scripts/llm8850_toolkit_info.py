#!/usr/bin/env python3
"""
LLM8850 Toolkit - Complete Package Overview
============================================

This file documents all the tools created for analyzing and integrating
the Axera llm8850 M.2 HAT on your Raspberry Pi 5.

Created: 2025-10-27
Purpose: Comprehensive hardware analysis and integration guide
"""

import json
from pathlib import Path

TOOLKIT_INFO = {
    "title": "LLM8850 Axera NPU Hardware Analysis Toolkit",
    "description": "Complete tools for analyzing your llm8850 M.2 HAT on Raspberry Pi 5",
    "created": "2025-10-27",
    "total_files": 3,
    "location": "/home/codeai/fluxibri_core",
    
    "files": {
        "cmd/llm8850_diagnostics.py": {
            "type": "Python executable",
            "size": "775 lines",
            "purpose": "Full hardware diagnostics and analysis",
            "executable": True,
            "usage": [
                "python3 cmd/llm8850_diagnostics.py",
                "python3 cmd/llm8850_diagnostics.py --remote 192.168.1.100 --port 8000"
            ],
            "features": [
                "M.2 HAT detection",
                "Device file verification",
                "Kernel module checking",
                "Service discovery (main_api, tokenizer)",
                "HTTP API testing (port 8000)",
                "Tokenizer service validation (port 12345)",
                "Memory & CMM status",
                "Network diagnostics",
                "Performance benchmarking",
                "JSON report generation"
            ],
            "output": "axera_diagnostics_report.json"
        },
        
        "scripts/llm8850_quick_commands.sh": {
            "type": "Bash script (interactive menu)",
            "size": "~400 lines",
            "purpose": "Interactive menu-driven diagnostic tool",
            "executable": True,
            "usage": [
                "bash scripts/llm8850_quick_commands.sh"
            ],
            "features": [
                "Interactive 9-option menu",
                "Full diagnostics",
                "API endpoint testing",
                "Service checking",
                "Memory status",
                "Network configuration",
                "Remote diagnostics",
                "Tokenizer testing",
                "Performance benchmark",
                "Command reference"
            ],
            "menus": [
                "1) Full Hardware Diagnostics",
                "2) Test API Endpoints",
                "3) Check Services & Processes",
                "4) Memory & Performance Status",
                "5) Network Configuration",
                "6) Remote Diagnostics",
                "7) Tokenizer Service Status",
                "8) Performance Benchmark",
                "9) Show All Commands Reference"
            ]
        },
        
        "docs/technical/guides/LLM8850_Hardware_Analysis.md": {
            "type": "Markdown documentation",
            "size": "500+ lines",
            "purpose": "Comprehensive reference guide",
            "audience": "Developers, DevOps, Hardware Engineers",
            "sections": [
                "Quick Reference",
                "Hardware Information (specs table)",
                "Diagnostic Commands",
                "API Endpoint Testing",
                "Tokenizer Service Testing",
                "Memory & CMM Status",
                "Process Monitoring",
                "System Information",
                "Network Configuration",
                "Performance Benchmarking",
                "Configuration Files Reference",
                "API Endpoints Documentation",
                "Troubleshooting Guide",
                "Official Resources",
                "Integration Timeline",
                "Performance Comparison"
            ],
            "features": [
                "Hardware specifications",
                "Performance metrics tables",
                "Copy-paste ready commands",
                "Complete API documentation",
                "Memory management guide",
                "Troubleshooting solutions",
                "Performance benchmarks",
                "Integration strategy",
                "Network setup",
                "Remote access guide"
            ]
        }
    },
    
    "related_files": [
        "cmd/axera_inference.py (EXISTING - HTTP bridge to ax-llm)",
        "cmd/npu_detector.py (UPDATED - Now detects Axera as priority)"
    ],
    
    "quick_start": {
        "option_a": "Automated Full Diagnostics",
        "command_a": [
            "cd /home/codeai/fluxibri_core",
            "source .venv/bin/activate",
            "python3 cmd/llm8850_diagnostics.py"
        ],
        
        "option_b": "Interactive Menu",
        "command_b": [
            "cd /home/codeai/fluxibri_core",
            "bash scripts/llm8850_quick_commands.sh"
        ],
        
        "option_c": "Manual Commands",
        "command_c": [
            "ps aux | grep -E 'ax_llm|main_api'",
            "curl -X POST http://127.0.0.1:8000/health"
        ]
    },
    
    "hardware_specs": {
        "chip": "Axera AX650A/N or AX8850",
        "performance": {
            "throughput": "10.57 tok/s (Qwen2.5-1.5B)",
            "ttft": "538-539 ms",
            "token_latency": "95 ms/token",
            "max_context": "2048-2559 tokens",
            "power": "~10W"
        },
        "memory": {
            "cmm": "1464 MB (Cached Memory Manager)",
            "system_ram": "Variable"
        },
        "api_services": {
            "port_8000": "main_api HTTP server (/api/generate, /api/chat, /api/reset, /api/stop)",
            "port_12345": "tokenizer HTTP service (/get_uid, /encode, /decode)",
            "port_7860": "gradio_demo.py (optional web UI)"
        },
        "supported_models": [
            "Qwen2.5 (1.5B, 7B) - Recommended",
            "Qwen3",
            "MiniCPM",
            "SmolLM2 (360M)",
            "Llama3"
        ]
    },
    
    "performance_comparison": {
        "cpu": {
            "throughput": "2.0 tok/s",
            "latency": "500 ms/token"
        },
        "vulkan_gpu": {
            "throughput": "1.72 tok/s",
            "latency": "580 ms/token"
        },
        "axera_npu": {
            "throughput": "10.57 tok/s",
            "latency": "95 ms/token",
            "improvement": "514% faster than Vulkan"
        }
    },
    
    "diagnostic_commands": {
        "hardware_detection": [
            "lsusb | grep -i axera",
            "lspci | grep -i axera",
            "ls -la /dev/axe*",
            "dmesg | grep -i axe | tail -20"
        ],
        "service_checking": [
            "ps aux | grep -E 'ax_llm|main_api|qwen.*tokenizer'",
            "netstat -tlnp | grep -E ':8000|:12345'"
        ],
        "api_testing": [
            "curl -X POST http://127.0.0.1:8000/health",
            "curl -X POST http://127.0.0.1:8000/api/generate -H 'Content-Type: application/json' -d '{\"prompt\":\"Hello\",\"max_tokens\":50}'",
            "curl -X POST http://127.0.0.1:8000/api/chat -H 'Content-Type: application/json' -d '{\"messages\":[{\"role\":\"user\",\"content\":\"Hi\"}]}'"
        ],
        "tokenizer_testing": [
            "curl http://127.0.0.1:12345/get_uid",
            "curl 'http://127.0.0.1:12345/bos_id?uid=YOUR_UID'",
            "curl 'http://127.0.0.1:12345/eos_id?uid=YOUR_UID'"
        ],
        "memory_checking": [
            "free -h",
            "cat /proc/ax_cmm_info",
            "watch -n 0.5 'free -h && echo && cat /proc/ax_cmm_info'"
        ]
    },
    
    "integration_phases": {
        "phase_1": {
            "title": "Hardware Validation",
            "steps": [
                "Run diagnostics: python3 cmd/llm8850_diagnostics.py",
                "Collect results: axera_diagnostics_report.json",
                "Verify API working: Test port 8000 and 12345",
                "Benchmark performance: Get tok/s measurement"
            ]
        },
        "phase_2": {
            "title": "Integration into ask.sh",
            "steps": [
                "Update ask.sh to detect Axera",
                "Route queries to axera_inference.py",
                "Test end-to-end inference",
                "Document performance gains"
            ]
        },
        "phase_3": {
            "title": "Optimization",
            "steps": [
                "Load Axera-optimized models",
                "Tune inference parameters",
                "Compare multiple backends",
                "Optimize for use case"
            ]
        }
    },
    
    "troubleshooting": {
        "connection_refused_8000": {
            "issue": "Cannot connect to API on port 8000",
            "causes": [
                "main_api process not running",
                "port blocked by firewall",
                "service not started"
            ],
            "diagnostics": [
                "ps aux | grep main_api",
                "netstat -tlnp | grep 8000",
                "dmesg | tail -50"
            ],
            "solution": "./run_qwen2.5_1.5b_ctx_ax650_api.sh"
        },
        "tokenizer_unavailable": {
            "issue": "Tokenizer not available on port 12345",
            "causes": [
                "tokenizer process not running",
                "only API running without tokenizer"
            ],
            "diagnostics": [
                "ps aux | grep tokenizer",
                "ps aux | grep qwen2.5_tokenizer_uid"
            ],
            "solution": "python qwen2.5_tokenizer_uid.py"
        },
        "slow_inference": {
            "issue": "Inference slower than expected (< 5 tok/s)",
            "causes": [
                "Running on CPU instead of NPU",
                "Insufficient memory",
                "Wrong model loaded"
            ],
            "diagnostics": [
                "top -p $(pgrep main_api)",
                "cat /proc/ax_cmm_info",
                "Check logs for 'CMM' or 'AX_ENGINE' messages"
            ]
        }
    },
    
    "resources": {
        "github": "https://github.com/AXERA-TECH/ax-llm",
        "models": "https://huggingface.co/AXERA-TECH",
        "toolkit": "https://github.com/AXERA-TECH/QAT.axera",
        "documentation": "https://pulsar2-docs.readthedocs.io/",
        "local_guide": "docs/technical/guides/LLM8850_Hardware_Analysis.md"
    }
}

def print_info():
    """Print toolkit information"""
    print("\n" + "="*80)
    print(f"  {TOOLKIT_INFO['title']}")
    print("="*80 + "\n")
    
    print(f"Created: {TOOLKIT_INFO['created']}")
    print(f"Location: {TOOLKIT_INFO['location']}")
    print(f"Total Files: {TOOLKIT_INFO['total_files']}\n")
    
    print("FILES CREATED:")
    print("-" * 80)
    for filename, info in TOOLKIT_INFO["files"].items():
        print(f"\n  {filename}")
        print(f"    Type: {info['type']}")
        print(f"    Size: {info['size']}")
        print(f"    Purpose: {info['purpose']}")
    
    print("\n" + "="*80)
    print("QUICK START:")
    print("-" * 80)
    print("\nOption A - Automated Diagnostics:")
    for cmd in TOOLKIT_INFO["quick_start"]["command_a"]:
        print(f"  $ {cmd}")
    
    print("\nOption B - Interactive Menu:")
    for cmd in TOOLKIT_INFO["quick_start"]["command_b"]:
        print(f"  $ {cmd}")
    
    print("\n" + "="*80)
    print(f"Expected Performance Improvement: 6-8x faster!")
    print(f"  Current (Vulkan): 1.72 tok/s")
    print(f"  With Axera NPU: 10.57 tok/s")
    print("="*80 + "\n")

if __name__ == "__main__":
    print_info()
    
    # Save JSON for programmatic access
    import json
    with open("llm8850_toolkit_info.json", "w") as f:
        json.dump(TOOLKIT_INFO, f, indent=2)
    print("Information saved to: llm8850_toolkit_info.json")
