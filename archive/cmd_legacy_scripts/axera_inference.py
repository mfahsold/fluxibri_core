#!/usr/bin/env python3
"""
Axera NPU Inference Bridge
HTTP client for Axera ax-llm inference server
Enables seamless integration of Axera NPU into Fluxibri
"""

import requests
import sys
from pathlib import Path
import logging
import time

logging.basicConfig(level=logging.INFO, format='[%(asctime)s] %(levelname)s: %(message)s', datefmt='%H:%M:%S')
logger = logging.getLogger(__name__)

class AxeraNPUInference:
    """HTTP bridge to Axera NPU LLM inference server"""
    
    def __init__(self, host="127.0.0.1", port=8000, tokenizer_port=12345, timeout=300):
        self.base_url = f"http://{host}:{port}"
        self.tokenizer_url = f"http://{host}:{tokenizer_port}"
        self.timeout = timeout
        self.session = requests.Session()
        self.available = False
        self.model_info = {}
    
    def check_available(self) -> bool:
        """Check if Axera API server is responding"""
        try:
            response = self.session.get(
                f"{self.base_url}/health",
                timeout=5
            )
            if response.status_code == 405:  # Method not allowed for GET
                # Try POST instead
                response = self.session.post(
                    f"{self.base_url}/health",
                    timeout=5
                )
            
            if response.status_code == 200:
                self.available = True
                data = response.json()
                logger.info(f"✓ Axera NPU available")
                logger.info(f"  Status: {data.get('status', 'unknown')}")
                logger.info(f"  Model Type: {data.get('model_type', 'unknown')}")
                logger.info(f"  Model Loaded: {data.get('model_loaded', False)}")
                return True
        except Exception as e:
            logger.warning(f"✗ Axera NPU not available: {e}")
            return False
        
        return False
    
    def generate(self, prompt: str, max_tokens=200, temperature=0.7, top_p=0.8, top_k=10) -> str:
        """Generate text completion"""
        if not self.available:
            raise RuntimeError("Axera API not available")
        
        logger.info(f"Generating ({max_tokens} tokens, temp={temperature})...")
        
        try:
            response = self.session.post(
                f"{self.base_url}/generate",
                json={
                    "prompt": prompt,
                    "max_tokens": max_tokens,
                    "temperature": temperature,
                    "top-p": top_p,
                    "top-k": top_k
                },
                timeout=self.timeout
            )
            
            if response.status_code != 200:
                logger.error(f"API error: {response.status_code} - {response.text}")
                return ""
            
            data = response.json()
            return data.get("message", data.get("text", ""))
        
        except Exception as e:
            logger.error(f"Generation failed: {e}")
            return ""
    
    def chat(self, messages: list, temperature=0.7, top_p=0.8, top_k=10) -> str:
        """Chat API - structured messages format"""
        if not self.available:
            raise RuntimeError("Axera API not available")
        
        logger.info(f"Chat with {len(messages)} message(s)...")
        
        try:
            response = self.session.post(
                f"{self.base_url}/chat",
                json={
                    "messages": messages,
                    "temperature": temperature,
                    "top-p": top_p,
                    "top-k": top_k
                },
                timeout=self.timeout
            )
            
            if response.status_code != 200:
                logger.error(f"Chat error: {response.status_code}")
                return ""
            
            data = response.json()
            return data.get("message", "")
        
        except Exception as e:
            logger.error(f"Chat failed: {e}")
            return ""
    
    def stop(self):
        """Stop current generation"""
        try:
            self.session.post(f"{self.base_url}/stop", timeout=5)
            logger.info("Generation stopped")
        except Exception as e:
            logger.warning(f"Stop failed: {e}")
    
    def reset(self):
        """Reset model state"""
        try:
            self.session.post(f"{self.base_url}/reset", timeout=5)
            logger.info("Model reset")
        except Exception as e:
            logger.warning(f"Reset failed: {e}")


def interactive_chat(npu: AxeraNPUInference):
    """Interactive chat mode"""
    print("\n" + "=" * 70)
    print("🎯 AXERA NPU INFERENCE (Interactive Mode)")
    print("=" * 70)
    print()
    print("Type 'quit' to exit, Ctrl+C to interrupt")
    print()
    
    messages = []
    
    while True:
        try:
            prompt = input("You: ").strip()
            if not prompt:
                continue
            if prompt.lower() in ['quit', 'exit', 'q']:
                print("Goodbye!")
                break
            
            messages.append({"role": "user", "content": prompt})
            
            print()
            print("Axera: ", end="", flush=True)
            
            response = npu.chat(messages, temperature=0.7, top_p=0.8, top_k=10)
            print(response)
            
            messages.append({"role": "assistant", "content": response})
            print()
        
        except KeyboardInterrupt:
            print("\n\nInterrupted!")
            break
        except Exception as e:
            logger.error(f"Error: {e}")
            break


def benchmark_mode(npu: AxeraNPUInference):
    """Benchmark inference speed"""
    print("\n" + "=" * 70)
    print("📊 AXERA NPU BENCHMARK")
    print("=" * 70)
    print()
    
    prompts = [
        "What is machine learning?",
        "Explain quantum computing briefly.",
        "Give me a Python function example.",
    ]
    
    total_time = 0
    total_tokens = 0
    
    for i, prompt in enumerate(prompts, 1):
        print(f"Test {i}/3: {prompt[:50]}...")
        
        start = time.time()
        response = npu.generate(prompt, max_tokens=100)
        elapsed = time.time() - start
        
        # Rough token count
        tokens = len(response.split())
        speed = tokens / elapsed if elapsed > 0 else 0
        
        print(f"  Response: {response[:80]}...")
        print(f"  Time: {elapsed:.2f}s, Tokens: {tokens}, Speed: {speed:.2f} tok/s")
        print()
        
        total_time += elapsed
        total_tokens += tokens
    
    avg_speed = total_tokens / total_time if total_time > 0 else 0
    print("=" * 70)
    print(f"Average Speed: {avg_speed:.2f} tok/s")
    print("=" * 70)
    print()


def main():
    import argparse
    
    parser = argparse.ArgumentParser(description="Axera NPU Inference Bridge")
    parser.add_argument("--host", default="127.0.0.1", help="Axera server host (default: 127.0.0.1)")
    parser.add_argument("--port", type=int, default=8000, help="Axera API port (default: 8000)")
    parser.add_argument("--mode", choices=["interactive", "benchmark", "test"], default="interactive", help="Run mode")
    parser.add_argument("--prompt", help="Prompt for test mode")
    parser.add_argument("--max-tokens", type=int, default=200, help="Max tokens to generate")
    
    args = parser.parse_args()
    
    # Initialize NPU bridge
    npu = AxeraNPUInference(host=args.host, port=args.port)
    
    if not npu.check_available():
        logger.error("❌ Axera NPU not available!")
        logger.info(f"Make sure ax-llm is running on {args.host}:{args.port}")
        sys.exit(1)
    
    print()
    
    # Run selected mode
    if args.mode == "interactive":
        interactive_chat(npu)
    
    elif args.mode == "benchmark":
        benchmark_mode(npu)
    
    elif args.mode == "test":
        if not args.prompt:
            logger.error("Test mode requires --prompt")
            sys.exit(1)
        
        print(f"Prompt: {args.prompt}")
        print()
        
        start = time.time()
        response = npu.generate(args.prompt, max_tokens=args.max_tokens)
        elapsed = time.time() - start
        
        print(f"Response: {response}")
        print()
        print(f"Time: {elapsed:.2f}s")


if __name__ == "__main__":
    main()
