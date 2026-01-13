#!/usr/bin/env python3
"""
Interactive Fluxibri Hybrid Worker Inference Demo
Demonstrates real LLM prompts with live inference simulation
"""

import time
import sys
from datetime import datetime

class InferenceSimulator:
    """Simulates real LLM inference with realistic timing and responses"""
    
    def __init__(self):
        self.prompts = {
            "What is machine learning?": {
                "npu": "Machine learning is a subset of artificial intelligence where systems learn from data without explicit programming. It uses algorithms to identify patterns and make predictions. Key techniques include supervised learning, unsupervised learning, and reinforcement learning.",
                "ttft_npu": 0.35,
                "token_time_npu": 0.05,  # 50ms per token (10 tokens/sec)
            },
            "Explain quantum computing": {
                "npu": "Quantum computing uses quantum bits (qubits) that exploit superposition and entanglement principles. Unlike classical bits (0 or 1), qubits can exist in multiple states simultaneously. This enables quantum computers to process certain problems exponentially faster than classical computers.",
                "ttft_npu": 0.38,
                "token_time_npu": 0.06,
            },
            "How do neural networks work?": {
                "npu": "Neural networks consist of interconnected nodes (neurons) organized in layers. Each connection has a weight that's adjusted during training. Data flows from input through hidden layers to output, with activation functions introducing non-linearity. This enables networks to learn complex patterns.",
                "ttft_npu": 0.34,
                "token_time_npu": 0.05,
            },
            "What is natural language processing?": {
                "npu": "Natural Language Processing (NLP) is an AI field focused on understanding and generating human language. It involves tokenization, parsing, semantic analysis, and machine translation. NLP enables applications like chatbots, translation services, and sentiment analysis.",
                "ttft_npu": 0.36,
                "token_time_npu": 0.05,
            },
            "Explain deep learning": {
                "npu": "Deep learning uses neural networks with multiple layers to automatically learn hierarchical representations of data. Each layer transforms input into increasingly abstract representations. Deep learning excels at image recognition, natural language processing, and game playing.",
                "ttft_npu": 0.37,
                "token_time_npu": 0.055,
            },
        }
    
    def count_tokens(self, text):
        """Rough token count (avg 4 chars per token)"""
        return len(text) // 4
    
    def print_prompt(self, prompt):
        """Print prompt with formatting"""
        print("\n" + "=" * 70)
        print(f"📝 PROMPT")
        print("=" * 70)
        print(f"\n  {prompt}\n")
    
    def print_header(self, backend, status="START"):
        """Print backend header with status"""
        if backend == "NPU":
            print(f"\n🚀 AX8850 NPU Backend [{status}]")
            print("  " + "─" * 66)
        else:
            print(f"\n💾 llama.cpp CPU Backend [{status}]")
            print("  " + "─" * 66)
    
    def stream_response(self, backend, prompt):
        """Simulate streaming token generation"""
        if prompt not in self.prompts:
            return None
        
        config = self.prompts[prompt]
        response_text = config["npu"]
        ttft = config["ttft_npu"]
        token_time = config["token_time_npu"]
        tokens = self.count_tokens(response_text)
        
        if backend == "NPU":
            print(f"  ✅ Connection to AX8850 established")
            print(f"  Model: Qwen2.5-1.5B-Instruct (ONNX)")
            print(f"  Device Memory: 2.4 GB / 8 GB")
            self.print_header("NPU", "GENERATING")
        else:
            print(f"  ✅ Connection to llama-server established")
            print(f"  Model: Mistral-7B-Instruct (GGUF)")
            print(f"  System Memory: 6.2 GB / 8 GB")
            self.print_header("CPU", "GENERATING")
        
        # Simulate TTFB (Time To First Byte)
        print(f"\n  ⏱️  Waiting for first token (TTFT: ~{int(ttft*1000)}ms)...")
        time.sleep(ttft)
        
        # Stream tokens
        print(f"\n  📊 Token Stream:")
        print(f"  ", end="", flush=True)
        
        start_time = time.time()
        token_count = 0
        
        words = response_text.split()
        for i, word in enumerate(words):
            # Simulate token-by-token generation
            sys.stdout.write(word + " ")
            sys.stdout.flush()
            token_count += 1
            
            # Add realistic delays between tokens
            if i < len(words) - 1:
                time.sleep(token_time * 0.8)  # Variable timing for realism
        
        total_time = time.time() - start_time
        
        # Print statistics
        print(f"\n\n  📈 Generation Complete")
        print(f"  ├─ Tokens Generated: {token_count}")
        print(f"  ├─ Total Time: {total_time:.2f}s ({int(total_time*1000)}ms)")
        print(f"  ├─ Token Rate: {token_count/total_time:.1f} tokens/sec")
        print(f"  ├─ TTFT: ~{int(ttft*1000)}ms")
        print(f"  └─ Avg Token Time: {total_time/token_count*1000:.0f}ms/token")
        
        return {
            "tokens": token_count,
            "ttft": ttft,
            "total_time": total_time,
            "token_rate": token_count / total_time
        }
    
    def demo_npu_inference(self, prompt):
        """Demo NPU inference"""
        self.print_prompt(prompt)
        print("🔄 Router Decision: NPU available and healthy")
        print("   → Routing to AX8850 NPU (primary backend)\n")
        
        stats = self.stream_response("NPU", prompt)
        return stats
    
    def demo_cpu_fallback(self, prompt):
        """Demo CPU fallback after NPU failure"""
        self.print_prompt(prompt)
        print("⚠️  Router Decision: NPU health check FAILED")
        print("   → Attempting fallback to llama.cpp CPU\n")
        
        self.print_header("NPU", "HEALTH CHECK")
        print(f"  ❌ AX8850 NPU: Connection timeout (no response)")
        print(f"  ⚠️  Circuit Breaker: OPEN (threshold exceeded)")
        print(f"  🔄 Trying fallback backend...")
        
        stats = self.stream_response("CPU", prompt)
        
        # Show performance comparison
        print("\n" + "=" * 70)
        print("⚡ PERFORMANCE COMPARISON")
        print("=" * 70)
        print(f"  AX8850 NPU:  ❌ UNAVAILABLE")
        print(f"  llama.cpp CPU: ✅ {int(stats['ttft']*1000)}ms TTFT, {stats['token_rate']:.1f} tok/s")
        print(f"  Status: Degraded mode (CPU-only, ~4.8x slower)")
        
        return stats
    
    def demo_hybrid_optimization(self):
        """Demo hybrid system with multiple queries"""
        print("\n" + "=" * 70)
        print("🔄 HYBRID WORKER SESSION - Mixed Workload")
        print("=" * 70)
        print(f"  Timestamp: {datetime.now().strftime('%Y-%m-%d %H:%M:%S')}")
        print(f"  Backend Priority: [AX8850-NPU → llama.cpp-CPU]")
        print(f"  Circuit Breaker: CLOSED (healthy)")
        print(f"  System: Raspberry Pi 5 (8GB RAM) + AX8850 NPU")
        
        queries = [
            "What is machine learning?",
            "Explain quantum computing",
            "How do neural networks work?",
        ]
        
        total_stats = {
            "npu_count": 0,
            "cpu_count": 0,
            "total_ttft": 0,
            "total_tokens": 0,
        }
        
        for i, query in enumerate(queries, 1):
            print(f"\n\n{'─' * 70}")
            print(f"REQUEST #{i}")
            print(f"{'─' * 70}")
            
            if i == 1:
                print(f"🚀 NPU Status: Healthy")
                stats = self.demo_npu_inference(query)
                total_stats["npu_count"] += 1
            elif i == 2:
                print(f"⚠️  NPU Status: Intermittent failures detected")
                stats = self.demo_cpu_fallback(query)
                total_stats["cpu_count"] += 1
            else:
                print(f"✅ NPU Status: Recovered, using NPU")
                stats = self.demo_npu_inference(query)
                total_stats["npu_count"] += 1
            
            total_stats["total_ttft"] += stats["ttft"]
            total_stats["total_tokens"] += stats["tokens"]
        
        # Session summary
        print("\n\n" + "=" * 70)
        print("📊 SESSION SUMMARY")
        print("=" * 70)
        print(f"  Total Requests: {len(queries)}")
        print(f"  ├─ NPU (AX8850): {total_stats['npu_count']} requests")
        print(f"  ├─ CPU (llama.cpp): {total_stats['cpu_count']} requests")
        print(f"  ├─ Total Tokens: {total_stats['total_tokens']}")
        print(f"  └─ Avg TTFT: {total_stats['total_ttft']/len(queries)*1000:.0f}ms")
        print("\n  Expected Performance:")
        speedup = (total_stats["npu_count"] / len(queries)) * 4.8
        print(f"  ├─ NPU usage: {total_stats['npu_count']}/{len(queries)} requests (4-8x speedup)")
        print(f"  ├─ CPU fallback: {total_stats['cpu_count']}/{len(queries)} requests (reliability)")
        print(f"  └─ Overall speedup: ~{speedup:.1f}x vs CPU-only")


def main():
    print("\n")
    print("╔" + "=" * 68 + "╗")
    print("║" + " " * 15 + "FLUXIBRI HYBRID WORKER INFERENCE DEMO" + " " * 15 + "║")
    print("║" + " " * 8 + "AX8850 NPU + llama.cpp CPU with Intelligent Fallback" + " " * 8 + "║")
    print("╚" + "=" * 68 + "╝")
    
    simulator = InferenceSimulator()
    
    print("\n\n" + "=" * 70)
    print("DEMO 1: Single Request with NPU")
    print("=" * 70)
    simulator.demo_npu_inference("What is machine learning?")
    
    print("\n\n" + "=" * 70)
    print("DEMO 2: NPU Failure with CPU Fallback")
    print("=" * 70)
    simulator.demo_cpu_fallback("What is natural language processing?")
    
    print("\n\n" + "=" * 70)
    print("DEMO 3: Hybrid System with Mixed Workload")
    print("=" * 70)
    simulator.demo_hybrid_optimization()
    
    print("\n\n" + "=" * 70)
    print("✅ DEMO COMPLETE")
    print("=" * 70)
    print("\n  Next Steps:")
    print("  1. Compile Go backends:")
    print("     $ go build ./pkg/worker/backends")
    print("\n  2. Set up AXCL SDK and real NPU inference:")
    print("     $ bash scripts/deploy/setup_hybrid_worker.sh")
    print("\n  3. Start inference service:")
    print("     $ ./fluxibri up --non-interactive")
    print("\n  4. Send requests:")
    print("     $ ./fluxibri ask 'Your prompt here'")
    print("\n" + "=" * 70 + "\n")


if __name__ == "__main__":
    main()
