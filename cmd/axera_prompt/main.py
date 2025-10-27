#!/usr/bin/env python3
"""
Axera NPU Prompt - Quick & Dirty
Direct inference on Axera NPU via axera_hybrid_server.py HTTP API
This is the main entry point for prompting the Axera NPU
"""
import json
import requests
import sys
import argparse
import subprocess
import time
import os
import signal
from datetime import datetime
from pathlib import Path

# Configuration
AXERA_API = os.getenv("AXERA_API_ADDR", "http://localhost:9080")
AXERA_SERVER_SCRIPT = Path(__file__).parent.parent / "axera_hybrid_server.py"
DEFAULT_MODEL = os.getenv("AXERA_MODEL_PATH", "~/fluxibri_models/mistral-7b-instruct-v0.1.Q4_K_M.gguf")
DEFAULT_MAX_TOKENS = 256
DEFAULT_TEMPERATURE = 0.7


def expand_path(path_str):
    """Expand ~ and environment variables in path"""
    return str(Path(path_str).expanduser())


def check_axera_health(verbose=False):
    """Check if Axera server is healthy and responding."""
    try:
        response = requests.post(f"{AXERA_API}/health", timeout=2)
        if response.status_code == 200:
            health = response.json()
            if verbose:
                print(f"✅ Axera server healthy: {health}")
            return health
    except Exception as e:
        if verbose:
            print(f"⚠️  Axera server not responding: {e}")
    return None


def start_axera_server(model_path, port=9080, verbose=False):
    """Start the Axera hybrid server in background"""
    if check_axera_health(verbose=False):
        if verbose:
            print(f"✅ Axera server already running on port {port}")
        return None
    
    expanded_model = expand_path(model_path)
    if not Path(expanded_model).exists():
        raise FileNotFoundError(f"Model not found: {expanded_model}")
    
    if verbose:
        print(f"🚀 Starting Axera server on port {port}...")
        print(f"   Model: {expanded_model}")
        print(f"   (This may take 30-60 seconds on ARM64 due to model loading)")
    
    # Start server in background
    cmd = [
        "python3",
        str(AXERA_SERVER_SCRIPT),
        "--model", expanded_model,
        "--api-port", str(port),
        "--start-api",
    ]
    
    if verbose:
        print(f"   Command: {' '.join(cmd)}")
    
    proc = subprocess.Popen(
        cmd,
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        cwd=str(Path(__file__).parent.parent.parent),
    )
    
    # Wait for server to be ready (increased timeout for ARM64 model loading)
    max_retries = 120  # 60 seconds with 0.5s interval
    for i in range(max_retries):
        time.sleep(0.5)
        if check_axera_health(verbose=False):
            if verbose:
                print(f"✅ Axera server ready after {i * 0.5:.1f}s")
            return proc
        if verbose and i % 10 == 0 and i > 0:
            print(f"   Still loading... ({i * 0.5:.1f}s)")
    
    proc.terminate()
    raise RuntimeError(f"Axera server failed to start within {max_retries * 0.5}s")


def prompt_axera(query, max_tokens=DEFAULT_MAX_TOKENS, temperature=DEFAULT_TEMPERATURE, verbose=False):
    """Send a prompt to the Axera NPU and get the response."""
    try:
        if verbose:
            print(f"\n[{datetime.now().strftime('%H:%M:%S')}] 📝 Prompt: {query}")
            print(f"[{datetime.now().strftime('%H:%M:%S')}] ⏳ Sending to Axera at {AXERA_API}...")
            print(f"[{datetime.now().strftime('%H:%M:%S')}] Config: max_tokens={max_tokens}, temp={temperature}")

        response = requests.post(
            f"{AXERA_API}/api/generate",
            json={
                "prompt": query,
                "max_tokens": max_tokens,
                "temperature": temperature,
            },
            timeout=120,
        )

        if response.status_code == 200:
            data = response.json()
            
            # Parse response
            result_text = data.get("result", data.get("content", "N/A"))
            speed = data.get("speed", data.get("speed_tokens_per_sec", "?"))
            
            # Display result
            print(f"\n{'='*70}")
            print(f"Query: {query}")
            print(f"{'='*70}")
            print(f"\n{result_text}\n")
            print(f"{'='*70}")
            print(f"Metrics:")
            print(f"  Speed: {speed} tok/s")
            if "tokens_generated" in data:
                print(f"  Tokens Generated: {data.get('tokens_generated', 'N/A')}")
            if "time_ms" in data:
                print(f"  Time: {data.get('time_ms', 'N/A')}ms")
            print(f"{'='*70}\n")
            
            if verbose:
                print(f"[{datetime.now().strftime('%H:%M:%S')}] ✅ Response complete")
            
            return data
        else:
            print(f"❌ Error: HTTP {response.status_code}")
            if response.text:
                try:
                    error_data = response.json()
                    print(f"   Error: {error_data}")
                except:
                    print(f"   Response: {response.text}")
            return None

    except requests.exceptions.ConnectionError as e:
        print(f"\n❌ Cannot connect to Axera at {AXERA_API}")
        print(f"\nMake sure the Axera server is running:")
        print(f"  python3 cmd/axera_prompt/main.py --start-server")
        return None
    except requests.exceptions.Timeout:
        print(f"❌ Timeout connecting to Axera (exceeded 120s)")
        return None
    except Exception as e:
        print(f"❌ Error: {e}")
        import traceback
        traceback.print_exc()
        return None


def main():
    parser = argparse.ArgumentParser(
        description="Prompt the Axera NPU - Quick & Dirty Mode",
        formatter_class=argparse.RawDescriptionHelpFormatter,
        epilog="""
Examples:
  python3 cmd/axera_prompt/main.py "What is 2+2?"
  python3 cmd/axera_prompt/main.py "Explain quantum computing" --max-tokens 100
  python3 cmd/axera_prompt/main.py "Hello" --temperature 0.9 --verbose
  python3 cmd/axera_prompt/main.py --start-server  # Start server in background
  python3 cmd/axera_prompt/main.py --check-health  # Check if server is running
  
Environment variables:
  AXERA_API_ADDR    - Axera server URL (default: http://localhost:9080)
  AXERA_MODEL_PATH  - Path to GGUF model (default: ~/fluxibri_models/mistral-7b-instruct-v0.1.Q4_K_M.gguf)
        """)
    
    parser.add_argument("query", nargs="?", help="Prompt to send to Axera")
    parser.add_argument("--max-tokens", type=int, default=DEFAULT_MAX_TOKENS, help="Max tokens to generate")
    parser.add_argument("--temperature", type=float, default=DEFAULT_TEMPERATURE, help="Temperature for sampling")
    parser.add_argument("--verbose", "-v", action="store_true", help="Verbose output")
    parser.add_argument("--model", default=DEFAULT_MODEL, help="Path to GGUF model file")
    parser.add_argument("--port", type=int, default=9080, help="Axera server port")
    parser.add_argument("--start-server", action="store_true", help="Start the server and wait")
    parser.add_argument("--check-health", action="store_true", help="Check server health")
    
    args = parser.parse_args()
    
    # Check health
    if args.check_health:
        health = check_axera_health(verbose=True)
        if health:
            print("✅ Axera server is running and healthy")
            sys.exit(0)
        else:
            print("❌ Axera server is not running")
            sys.exit(1)
    
    # Start server only
    if args.start_server:
        try:
            proc = start_axera_server(args.model, port=args.port, verbose=True)
            if proc:
                print(f"\n✅ Axera server started (PID {proc.pid})")
                print(f"   Press Ctrl+C to stop")
                try:
                    proc.wait()
                except KeyboardInterrupt:
                    print("\n⏹️  Shutting down...")
                    proc.terminate()
                    proc.wait(timeout=5)
            else:
                print("✅ Axera server is already running")
            sys.exit(0)
        except Exception as e:
            print(f"❌ Failed to start server: {e}")
            sys.exit(1)
    
    # Prompt mode
    if not args.query:
        parser.print_help()
        sys.exit(1)
    
    try:
        # Ensure server is running
        if not check_axera_health(verbose=False):
            print(f"🚀 Axera server not running, starting it...")
            proc = start_axera_server(args.model, port=args.port, verbose=args.verbose)
            if proc:
                print(f"✅ Server started")
        
        # Send prompt
        result = prompt_axera(
            args.query,
            max_tokens=args.max_tokens,
            temperature=args.temperature,
            verbose=args.verbose,
        )
        
        sys.exit(0 if result else 1)
    
    except Exception as e:
        print(f"❌ Error: {e}")
        import traceback
        traceback.print_exc()
        sys.exit(1)


if __name__ == "__main__":
    main()
