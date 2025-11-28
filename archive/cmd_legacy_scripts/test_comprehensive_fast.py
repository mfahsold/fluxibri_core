#!/usr/bin/env python3
"""
Fast Real-Time Performance Monitoring for Model Inference
Optimized for quick iteration and clear metrics
"""

import os
import sys
import time
import psutil
import threading
import json
from collections import deque
from typing import Dict, Optional
import numpy as np

try:
    from llama_cpp import Llama
    LLAMA_AVAILABLE = True
except:
    LLAMA_AVAILABLE = False


class FastMonitor:
    """Lightweight real-time system monitoring"""
    
    def __init__(self, sample_interval: float = 0.5):
        self.sample_interval = sample_interval
        self.samples = deque(maxlen=200)
        self.running = False
        self.monitor_thread = None
        self.process = psutil.Process(os.getpid())
        self.start_time = None
        
    def start(self):
        """Start monitoring"""
        self.running = True
        self.start_time = time.time()
        self.monitor_thread = threading.Thread(target=self._monitor_loop, daemon=True)
        self.monitor_thread.start()
        
    def stop(self):
        """Stop monitoring"""
        self.running = False
        if self.monitor_thread:
            self.monitor_thread.join(timeout=2)
    
    def _monitor_loop(self):
        """Background monitoring loop"""
        while self.running:
            try:
                # CPU per core
                cpu_percent = psutil.cpu_percent(interval=0.01, percpu=True)
                
                # Memory
                mem = psutil.virtual_memory()
                proc_mem = self.process.memory_info()
                
                # Process CPU
                proc_cpu = self.process.cpu_percent(interval=0.01)
                
                sample = {
                    'timestamp': time.time(),
                    'cpu_cores': cpu_percent,
                    'mem_percent': mem.percent,
                    'proc_rss_mb': proc_mem.rss / (1024**2),
                    'proc_cpu': proc_cpu,
                }
                
                self.samples.append(sample)
            except Exception as e:
                pass
            
            time.sleep(self.sample_interval)
    
    def get_stats(self) -> Dict:
        """Get aggregated statistics"""
        if not self.samples:
            return {}
        
        samples = list(self.samples)
        
        cpu_arrays = [s['cpu_cores'] for s in samples]
        proc_rss = [s['proc_rss_mb'] for s in samples]
        proc_cpu = [s['proc_cpu'] for s in samples]
        
        max_core = np.max([np.max(c) for c in cpu_arrays])
        avg_all = np.mean([np.mean(c) for c in cpu_arrays])
        
        return {
            'cpu_avg_all_cores': avg_all,
            'cpu_max_single_core': max_core,
            'cpu_cores_active': sum(1 for c in samples[-1]['cpu_cores'] if c > 10),
            'mem_proc_mb_avg': np.mean(proc_rss),
            'mem_proc_mb_peak': np.max(proc_rss),
            'mem_system_percent': samples[-1]['mem_percent'],
            'proc_cpu_avg': np.mean(proc_cpu),
            'proc_cpu_max': np.max(proc_cpu),
        }


class ComprehensiveCodingTest:
    """Comprehensive coding tests with real-time monitoring"""
    
    TASKS = [
        {
            "id": "quick_1",
            "name": "Python: Fibonacci Optimization",
            "tokens": 300,
            "prompt": """Write optimized Python for computing Fibonacci numbers.

Requirements:
- Use dynamic programming
- Handle up to n=100
- O(n) time complexity

Code:""",
        },
        {
            "id": "quick_2",
            "name": "Binary Tree Validation",
            "tokens": 400,
            "prompt": """Implement BST validation in Python.

Input: TreeNode with value, left, right
Output: Boolean if valid BST

Include:
- Main function
- Edge case handling
- Time complexity explanation

Code with comments:""",
        },
        {
            "id": "medium_1",
            "name": "LRU Cache Design",
            "tokens": 500,
            "prompt": """Design an LRU Cache in Python.

Requirements:
- O(1) get and put operations
- Capacity parameter
- Evict LRU item when full

Provide:
1. Class definition
2. Implementation
3. Usage example

Full code:""",
        },
        {
            "id": "medium_2",
            "name": "Graph Algorithm: Dijkstra",
            "tokens": 600,
            "prompt": """Implement Dijkstra's shortest path algorithm.

Input: Graph, source vertex
Output: Shortest distances to all vertices

Include:
- Algorithm implementation
- Time/space complexity
- Example usage with sample graph

Complete implementation:""",
        },
        {
            "id": "hard_1",
            "name": "System Design: Cache Tier Strategy",
            "tokens": 700,
            "prompt": """Design a 3-tier caching strategy for web services.

Levels:
1. L1: In-process cache (fast, limited)
2. L2: Local Redis (medium, per-server)
3. L3: Distributed cache (slow, shared)

Address:
- Cache invalidation strategy
- Data consistency approach
- Fallback logic
- Performance calculations

Design document:""",
        },
    ]
    
    def __init__(self, model_path: str):
        self.model_path = model_path
        self.llm = None
        self.monitor = FastMonitor(sample_interval=0.5)
        self.results = []
    
    def load_model(self) -> bool:
        """Load model"""
        if not LLAMA_AVAILABLE:
            print("❌ llama-cpp-python not available")
            return False
        
        try:
            print(f"📦 Loading model...")
            self.llm = Llama(
                model_path=self.model_path,
                n_ctx=2048,
                n_threads=4,
                verbose=False,
                n_gpu_layers=0,
                logits_all=True,
            )
            print("✅ Model loaded\n")
            return True
        except Exception as e:
            print(f"❌ Load failed: {e}")
            return False
    
    def run_task(self, task: Dict) -> Dict:
        """Run single task with monitoring"""
        
        print(f"\n{'='*80}")
        print(f"🔧 Task: {task['name']}")
        print(f"📊 Target tokens: {task['tokens']}")
        print(f"{'='*80}")
        
        # Start monitoring
        self.monitor.start()
        start_time = time.time()
        tokens_start = 0
        
        try:
            # Tokenize to get prompt size
            prompt_tokens = self.llm.tokenize(task['prompt'].encode())
            tokens_start = len(prompt_tokens)
            
            # Run inference
            response = self.llm(
                task['prompt'],
                max_tokens=task['tokens'],
                temperature=0.8,
                top_p=0.9,
            )
            
            elapsed = time.time() - start_time
            self.monitor.stop()
            
            # Extract metrics
            output = response['choices'][0]['text']
            usage = response['usage']
            tokens_generated = usage['completion_tokens']
            tokens_per_sec = tokens_generated / elapsed if elapsed > 0 else 0
            
            # Get system metrics
            monitor_stats = self.monitor.get_stats()
            
            result = {
                'task_id': task['id'],
                'task_name': task['name'],
                'success': True,
                'output_length': len(output),
                'inference_time': elapsed,
                'tokens_generated': tokens_generated,
                'tokens_per_sec': tokens_per_sec,
                'prompt_tokens': tokens_start,
                'total_tokens': usage['total_tokens'],
                'cpu_avg': monitor_stats.get('cpu_avg_all_cores', 0),
                'cpu_max': monitor_stats.get('cpu_max_single_core', 0),
                'cpu_cores_active': monitor_stats.get('cpu_cores_active', 0),
                'memory_peak_mb': monitor_stats.get('mem_proc_mb_peak', 0),
                'memory_avg_mb': monitor_stats.get('mem_proc_mb_avg', 0),
            }
            
            # Print result
            print(f"\n✅ COMPLETED")
            print(f"⏱️  Time:              {elapsed:.2f}s")
            print(f"📝 Output length:    {len(output)} chars")
            print(f"🎯 Tokens generated: {tokens_generated}")
            print(f"⚡ Speed:            {tokens_per_sec:.2f} tokens/sec")
            print(f"\n📊 SYSTEM METRICS:")
            print(f"🔴 CPU Average:      {monitor_stats.get('cpu_avg_all_cores', 0):.1f}%")
            print(f"🔴 CPU Peak (core):  {monitor_stats.get('cpu_max_single_core', 0):.1f}%")
            print(f"🔴 Active cores:     {monitor_stats.get('cpu_cores_active', 0)}/{psutil.cpu_count()}")
            print(f"💾 Memory Peak:      {monitor_stats.get('mem_proc_mb_peak', 0):.1f} MB")
            print(f"💾 Memory Avg:       {monitor_stats.get('mem_proc_mb_avg', 0):.1f} MB")
            
            return result
            
        except KeyboardInterrupt:
            self.monitor.stop()
            print(f"\n⚠️  Task interrupted")
            return {
                'task_id': task['id'],
                'task_name': task['name'],
                'success': False,
                'error': 'Interrupted',
                'inference_time': time.time() - start_time,
            }
        except Exception as e:
            self.monitor.stop()
            print(f"\n❌ Error: {e}")
            return {
                'task_id': task['id'],
                'task_name': task['name'],
                'success': False,
                'error': str(e),
                'inference_time': time.time() - start_time,
            }
    
    def run_all(self):
        """Run all tasks"""
        print(f"\n{'='*80}")
        print(f"🚀 COMPREHENSIVE CODING TASK SUITE WITH REAL-TIME MONITORING")
        print(f"{'='*80}")
        print(f"📍 Model: {self.model_path}")
        print(f"📍 Tasks: {len(self.TASKS)}")
        
        for task in self.TASKS:
            result = self.run_task(task)
            self.results.append(result)
            time.sleep(1)  # Brief pause
        
        self._print_summary()
    
    def _print_summary(self):
        """Print summary report"""
        print(f"\n\n{'='*80}")
        print(f"📈 SUMMARY REPORT")
        print(f"{'='*80}")
        
        successful = [r for r in self.results if r.get('success')]
        failed = [r for r in self.results if not r.get('success')]
        
        print(f"\n📊 RESULTS:")
        print(f"  Total tasks:    {len(self.results)}")
        print(f"  ✅ Successful:  {len(successful)}")
        print(f"  ❌ Failed:      {len(failed)}")
        
        if successful:
            print(f"\n⏱️  TIMING:")
            times = [r['inference_time'] for r in successful]
            print(f"  Total:      {sum(times):.1f}s")
            print(f"  Average:    {np.mean(times):.1f}s")
            print(f"  Min:        {min(times):.1f}s")
            print(f"  Max:        {max(times):.1f}s")
            
            print(f"\n🎯 THROUGHPUT:")
            speeds = [r['tokens_per_sec'] for r in successful]
            print(f"  Average:    {np.mean(speeds):.2f} tokens/sec")
            print(f"  Min:        {min(speeds):.2f} tokens/sec")
            print(f"  Max:        {max(speeds):.2f} tokens/sec")
            
            print(f"\n🔴 CPU UTILIZATION:")
            cpu_avgs = [r['cpu_avg'] for r in successful]
            cpu_maxs = [r['cpu_max'] for r in successful]
            print(f"  Average:    {np.mean(cpu_avgs):.1f}%")
            print(f"  Peak:       {max(cpu_maxs):.1f}%")
            print(f"  Avg cores active: {np.mean([r['cpu_cores_active'] for r in successful]):.1f}")
            
            print(f"\n💾 MEMORY UTILIZATION:")
            mem_peaks = [r['memory_peak_mb'] for r in successful]
            mem_avgs = [r['memory_avg_mb'] for r in successful]
            print(f"  Average:    {np.mean(mem_avgs):.1f} MB")
            print(f"  Peak:       {max(mem_peaks):.1f} MB")
        
        print(f"\n📝 TASK BREAKDOWN:")
        for r in self.results:
            status = "✅" if r.get('success') else "❌"
            if r.get('success'):
                print(f"  {status} {r['task_name']:40s} {r['inference_time']:6.2f}s  {r['tokens_per_sec']:6.2f} tok/s  CPU:{r['cpu_max']:5.1f}%")
            else:
                print(f"  {status} {r['task_name']:40s} Error: {r.get('error', 'Unknown')}")
        
        # Save results
        results_file = '/tmp/comprehensive_test_results.json'
        with open(results_file, 'w') as f:
            def convert(obj):
                if isinstance(obj, (np.floating, np.integer)):
                    return float(obj)
                return str(obj)
            json.dump(self.results, f, indent=2, default=convert)
        
        print(f"\n💾 Results saved to: {results_file}")


def main():
    """Main entry point"""
    model_path = os.path.expanduser("~/fluxibri_models/Qwen2.5-Coder-3B-Q4_K_M.gguf")
    
    if not os.path.exists(model_path):
        print(f"❌ Model not found: {model_path}")
        sys.exit(1)
    
    # Run tests
    tester = ComprehensiveCodingTest(model_path=model_path)
    
    if not tester.load_model():
        sys.exit(1)
    
    try:
        tester.run_all()
    except KeyboardInterrupt:
        print(f"\n⚠️  Testing interrupted by user")
    except Exception as e:
        print(f"\n❌ Unexpected error: {e}")


if __name__ == '__main__':
    main()
