#!/usr/bin/env python3
"""
Fluxibri NPU Prompt Tool
Direct inference on Raspberry Pi 5 AX8850 NPU via ax-llm HTTP API
"""
import json
import requests
import sys
import argparse
from datetime import datetime

# Configuration
NPU_API = "http://localhost:8888"
DEFAULT_MAX_TOKENS = 50
DEFAULT_TEMPERATURE = 0.7


def get_npu_health():
    """Check if NPU is healthy and responding."""
    try:
        response = requests.post(f"{NPU_API}/health", timeout=5)
        if response.status_code == 200:
            return response.json()
    except:
        pass
    return None


def prompt_npu(query, max_tokens=DEFAULT_MAX_TOKENS, temperature=DEFAULT_TEMPERATURE, verbose=False):
    """Send a prompt to the NPU and get the response."""
    try:
        if verbose:
            print(f"\n[{datetime.now().strftime('%H:%M:%S')}] 📝 Prompt: {query}")
            print(f"[{datetime.now().strftime('%H:%M:%S')}] ⏳ Sending to NPU at {NPU_API}...")
            print(f"[{datetime.now().strftime('%H:%M:%S')}] Config: max_tokens={max_tokens}, temp={temperature}")

        response = requests.post(
            f"{NPU_API}/completion",
            json={
                "prompt": query,
                "max_tokens": max_tokens,
                "temperature": temperature
            },
            timeout=15
        )

        if response.status_code == 200:
            data = response.json()
            
            # Display result
            print(f"\n{'='*70}")
            print(f"Query: {query}")
            print(f"{'='*70}")
            print(f"\n{data.get('content', 'N/A')}\n")
            print(f"{'='*70}")
            print(f"Metrics:")
            print(f"  TTFT (Time to First Token): {data.get('ttft_ms', 'N/A')}ms")
            print(f"  Speed: {data.get('speed_tokens_per_sec', 'N/A')} tok/s")
            print(f"  Total Tokens Generated: {data.get('tokens_generated', 'N/A')}")
            print(f"{'='*70}\n")
            
            if verbose:
                print(f"[{datetime.now().strftime('%H:%M:%S')}] ✅ Response complete")
            
            return data
        else:
            print(f"❌ Error: HTTP {response.status_code}")
            if response.text:
                print(f"   Response: {response.text}")
            return None

    except requests.exceptions.ConnectionError:
        print(f"\n❌ Cannot connect to NPU at {NPU_API}")
        print(f"\nMake sure the mock NPU server is running:")
        print(f"  python3 cmd/mock_ax_llm_server/mock_ax_llm.py --port 8888")
        print(f"\nOr start the mock server with:")
        print(f"  cd /home/codeai/fluxibri_core")
        print(f"  python3 cmd/mock_ax_llm_server/mock_ax_llm.py --port 8888 &")
        return None
    except requests.exceptions.Timeout:
        print(f"❌ Timeout connecting to NPU")
        return None
    except Exception as e:
        print(f"❌ Error: {e}")
        return None


def main():
    parser = argparse.ArgumentParser(
        description="Prompt the Fluxibri NPU on Raspberry Pi 5",
        formatter_class=argparse.RawDescriptionHelpFormatter,
        epilog="""
Examples:
  python3 cmd/npu_prompt/main.py "What is machine learning?"
  python3 cmd/npu_prompt/main.py "Explain quantum computing" --max-tokens 100
  python3 cmd/npu_prompt/main.py "Hello" --temperature 0.9 --verbose
  
Make sure the mock NPU server is running first:
  python3 cmd/mock_ax_llm_server/mock_ax_llm.py --port 8888 &
        """)
    
    parser.add_argument(
        "query",
        nargs="?",
        default="What is the difference between AI and machine learning?",
        help="The prompt to send to the NPU"
    )
    parser.add_argument(
        "--max-tokens",
        type=int,
        default=DEFAULT_MAX_TOKENS,
        help=f"Maximum tokens to generate (default: {DEFAULT_MAX_TOKENS})"
    )
    parser.add_argument(
        "--temperature",
        type=float,
        default=DEFAULT_TEMPERATURE,
        help=f"Temperature for sampling (default: {DEFAULT_TEMPERATURE})"
    )
    parser.add_argument(
        "--verbose", "-v",
        action="store_true",
        help="Show verbose output with timestamps"
    )
    parser.add_argument(
        "--health",
        action="store_true",
        help="Check NPU health and exit"
    )

    args = parser.parse_args()

    # Check health if requested
    if args.health:
        print(f"\n🔍 Checking NPU health at {NPU_API}...\n")
        health = get_npu_health()
        if health:
            print("✅ NPU is healthy!")
            print(f"   Model: {health.get('model', 'N/A')}")
            print(f"   Status: {health.get('status', 'N/A')}")
            print(f"   Uptime: {health.get('uptime_ms', 'N/A')}ms")
            print(f"   Built: {health.get('build_date', 'N/A')}\n")
        else:
            print(f"❌ NPU not responding at {NPU_API}\n")
        return

    # Send prompt
    prompt_npu(args.query, max_tokens=args.max_tokens, temperature=args.temperature, verbose=args.verbose)


if __name__ == "__main__":
    main()
