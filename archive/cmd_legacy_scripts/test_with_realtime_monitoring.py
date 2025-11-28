#!/usr/bin/env python3
"""
Real-Time Performance Monitoring for Model Inference

Measures:
- CPU utilization per core
- Memory usage (RSS, VMS, available)
- Thermal metrics
- Disk I/O
- Process-specific metrics
- Model inference metrics (tokens/sec, latency)
"""

import os
import sys
import time
import psutil
import threading
import json
from collections import defaultdict, deque
from datetime import datetime
from pathlib import Path
from typing import Dict, List, Tuple, Optional
import numpy as np

# Try to import temperature monitoring
try:
    import psutil
    THERMAL_AVAILABLE = True
except:
    THERMAL_AVAILABLE = False

try:
    from llama_cpp import Llama
    LLAMA_AVAILABLE = True
except:
    LLAMA_AVAILABLE = False

class RealTimeMonitor:
    """Real-time system performance monitoring"""
    
    def __init__(self, window_size: int = 60, sample_interval: float = 0.1):
        """
        Args:
            window_size: Number of samples to keep in sliding window
            sample_interval: Time between samples (seconds)
        """
        self.window_size = window_size
        self.sample_interval = sample_interval
        self.samples = deque(maxlen=window_size)
        self.running = False
        self.monitor_thread = None
        self.start_time = None
        self.process = psutil.Process(os.getpid())
        
    def start(self):
        """Start monitoring in background thread"""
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
                sample = self._collect_sample()
                self.samples.append(sample)
            except Exception as e:
                print(f"Monitor error: {e}")
            time.sleep(self.sample_interval)
    
    def _collect_sample(self) -> Dict:
        """Collect one snapshot of system metrics"""
        try:
            # CPU metrics
            cpu_percent = psutil.cpu_percent(interval=0.01, percpu=True)
            cpu_freq = psutil.cpu_freq()
            
            # Memory metrics
            mem = psutil.virtual_memory()
            proc_mem = self.process.memory_info()
            
            # Process-specific metrics
            proc_cpu = self.process.cpu_percent(interval=0.01)
            proc_threads = self.process.num_threads()
            
            # Disk metrics
            disk = psutil.disk_usage('/')
            
            # I/O metrics
            try:
                proc_io = self.process.io_counters()
                io_read_mb = proc_io.read_bytes / (1024 * 1024)
                io_write_mb = proc_io.write_bytes / (1024 * 1024)
            except:
                io_read_mb = io_write_mb = 0
            
            # Context switches
            try:
                ctx = self.process.num_ctx_switches()
                ctx_voluntary = ctx.voluntary
                ctx_involuntary = ctx.involuntary
            except:
                ctx_voluntary = ctx_involuntary = 0
            
            sample = {
                'timestamp': time.time(),
                'cpu': {
                    'per_core_percent': cpu_percent,
                    'avg_percent': np.mean(cpu_percent),
                    'max_percent': np.max(cpu_percent),
                    'freq_mhz': cpu_freq.current if cpu_freq else 0,
                },
                'memory': {
                    'total_gb': mem.total / (1024**3),
                    'available_gb': mem.available / (1024**3),
                    'used_gb': mem.used / (1024**3),
                    'used_percent': mem.percent,
                    'proc_rss_mb': proc_mem.rss / (1024**2),
                    'proc_vms_mb': proc_mem.vms / (1024**2),
                },
                'process': {
                    'cpu_percent': proc_cpu,
                    'threads': proc_threads,
                    'io_read_mb': io_read_mb,
                    'io_write_mb': io_write_mb,
                    'ctx_switches_voluntary': ctx_voluntary,
                    'ctx_switches_involuntary': ctx_involuntary,
                },
                'disk': {
                    'total_gb': disk.total / (1024**3),
                    'used_gb': disk.used / (1024**3),
                    'free_gb': disk.free / (1024**3),
                    'used_percent': disk.percent,
                },
            }
            
            return sample
        except Exception as e:
            return None
    
    def get_stats(self) -> Dict:
        """Get aggregated statistics from window"""
        if not self.samples:
            return {}
        
        samples = [s for s in self.samples if s is not None]
        if not samples:
            return {}
        
        # CPU stats
        cpu_percents = [s['cpu']['per_core_percent'] for s in samples]
        avg_percents = [s['cpu']['avg_percent'] for s in samples]
        
        # Memory stats
        proc_rss = [s['memory']['proc_rss_mb'] for s in samples]
        proc_vms = [s['memory']['proc_vms_mb'] for s in samples]
        mem_percent = [s['memory']['used_percent'] for s in samples]
        
        # Process stats
        proc_cpu = [s['process']['cpu_percent'] for s in samples]
        
        stats = {
            'cpu': {
                'avg_all_cores': np.mean(avg_percents),
                'max_all_cores': np.max(avg_percents),
                'max_single_core': np.max([np.max(p) for p in cpu_percents]),
                'min_single_core': np.min([np.min(p) for p in cpu_percents]),
                'freq_mhz': samples[-1]['cpu']['freq_mhz'],
            },
            'memory': {
                'proc_rss_mb_avg': np.mean(proc_rss),
                'proc_rss_mb_max': np.max(proc_rss),
                'proc_vms_mb_avg': np.mean(proc_vms),
                'proc_vms_mb_max': np.max(proc_vms),
                'system_used_percent_avg': np.mean(mem_percent),
                'system_available_gb': samples[-1]['memory']['available_gb'],
            },
            'process': {
                'cpu_percent_avg': np.mean(proc_cpu),
                'cpu_percent_max': np.max(proc_cpu),
                'threads': samples[-1]['process']['threads'],
                'total_io_read_mb': samples[-1]['process']['io_read_mb'],
                'total_io_write_mb': samples[-1]['process']['io_write_mb'],
            },
            'sample_count': len(samples),
            'duration_sec': samples[-1]['timestamp'] - samples[0]['timestamp'],
        }
        
        return stats
    
    def print_realtime_status(self):
        """Print current status"""
        if not self.samples:
            return
        
        latest = [s for s in self.samples if s is not None][-1]
        stats = self.get_stats()
        
        elapsed = time.time() - self.start_time
        
        print(f"\n{'='*80}")
        print(f"REAL-TIME MONITORING (elapsed: {elapsed:.1f}s)")
        print(f"{'='*80}")
        
        # CPU
        cpu_per_core = latest['cpu']['per_core_percent']
        print(f"\n📊 CPU:")
        print(f"  Average (all cores):  {stats['cpu']['avg_all_cores']:.1f}%")
        print(f"  Max (all cores):      {stats['cpu']['max_all_cores']:.1f}%")
        print(f"  Peak (single core):   {stats['cpu']['max_single_core']:.1f}%")
        print(f"  Cores active:         {sum(1 for c in cpu_per_core if c > 5)}/{len(cpu_per_core)}")
        if stats['cpu']['freq_mhz'] > 0:
            print(f"  Frequency:            {stats['cpu']['freq_mhz']:.0f} MHz")
        
        # Memory
        print(f"\n💾 Memory:")
        print(f"  Process RSS:          {stats['memory']['proc_rss_mb_avg']:.1f} MB (avg) / {stats['memory']['proc_rss_mb_max']:.1f} MB (max)")
        print(f"  Process VMS:          {stats['memory']['proc_vms_mb_avg']:.1f} MB (avg) / {stats['memory']['proc_vms_mb_max']:.1f} MB (max)")
        print(f"  System Memory:        {stats['memory']['system_used_percent_avg']:.1f}% used")
        print(f"  Available:            {stats['memory']['system_available_gb']:.1f} GB")
        
        # Process
        print(f"\n⚙️ Process:")
        print(f"  CPU Usage:            {stats['process']['cpu_percent_avg']:.1f}% (avg) / {stats['process']['cpu_percent_max']:.1f}% (max)")
        print(f"  Threads:              {stats['process']['threads']}")
        print(f"  I/O Read:             {stats['process']['total_io_read_mb']:.1f} MB total")
        print(f"  I/O Write:            {stats['process']['total_io_write_mb']:.1f} MB total")


class CodingTaskTester:
    """Test suite with complex coding tasks"""
    
    TASKS = [
        {
            "id": "easy_1",
            "difficulty": "Easy",
            "name": "Fibonacci Number",
            "prompt": """Write a Python function to find the nth Fibonacci number efficiently.

Requirements:
- Function name: fibonacci(n)
- Should handle n from 0 to 1000
- Time complexity should be O(n) or better
- Include docstring with examples

Provide the complete implementation with explanation.""",
        },
        {
            "id": "medium_1",
            "difficulty": "Medium",
            "name": "Binary Search Tree Validation",
            "prompt": """Write a function to validate if a binary tree is a valid Binary Search Tree.

Requirements:
- Input: TreeNode (has value, left, right)
- Output: Boolean
- Handle edge cases (None, single node, duplicates)
- Time complexity should be O(n)
- Space complexity should be O(h) where h is height

Include:
1. Function implementation
2. Explanation of approach
3. Test cases showing correctness""",
        },
        {
            "id": "medium_2",
            "difficulty": "Medium",
            "name": "LRU Cache Implementation",
            "prompt": """Implement an LRU (Least Recently Used) Cache with O(1) operations.

Requirements:
- Class name: LRUCache
- Constructor takes capacity
- Methods: get(key) -> int, put(key, value) -> None
- Both should be O(1)
- Evict least recently used item when capacity exceeded

Requirements:
1. Use appropriate data structures
2. Handle all edge cases
3. Include time/space complexity analysis
4. Provide example usage

Full implementation with documentation.""",
        },
        {
            "id": "hard_1",
            "difficulty": "Hard",
            "name": "Merge K Sorted Lists",
            "prompt": """Merge k sorted linked lists into one sorted list.

Requirements:
- Input: List of k linked lists, each sorted
- Output: One sorted merged list
- Optimal time complexity
- Minimal space complexity

Provide:
1. Problem analysis
2. Multiple approaches comparison
3. Optimal implementation (heap-based)
4. Complexity analysis
5. Test cases with edge cases

The solution should handle:
- Empty lists
- Lists of different lengths
- Large k values efficiently""",
        },
        {
            "id": "hard_2",
            "difficulty": "Hard",
            "name": "Algorithm Design: Graph Shortest Path",
            "prompt": """Design and implement Dijkstra's algorithm for finding shortest paths.

Requirements:
- Find shortest path from source to all vertices
- Handle weighted directed graphs
- Support both adjacency list and matrix representations
- Time complexity: O((V + E) log V)

Provide:
1. Complete algorithm implementation
2. Data structure design explanation
3. Priority queue usage details
4. How to reconstruct the path
5. Complexity analysis
6. Test cases including:
   - Disconnected graphs
   - Negative edge weights handling
   - Large graphs performance

Include both the algorithm and practical usage examples.""",
        },
        {
            "id": "very_hard_1",
            "difficulty": "Very Hard",
            "name": "System Design: Distributed Cache",
            "prompt": """Design a distributed caching system for a high-traffic web service.

Requirements:
- Handle millions of concurrent users
- 99.9% cache hit rate
- Sub-millisecond latency
- Geographic distribution across 3 regions
- Support key invalidation and TTL

Address:
1. Architecture overview (with diagram description)
2. Data consistency strategy
3. Replication and failover
4. Network optimization
5. Storage tier strategy
6. Monitoring and alerting
7. Scalability approach
8. Cost optimization

Include:
- Trade-off analysis
- Real-world examples
- Performance calculations
- Implementation pseudocode for critical components
- Potential challenges and solutions""",
        },
    ]
    
    @staticmethod
    def get_task(task_id: str) -> Optional[Dict]:
        """Get task by ID"""
        for task in CodingTaskTester.TASKS:
            if task['id'] == task_id:
                return task
        return None
    
    @staticmethod
    def list_tasks() -> List[Dict]:
        """List all available tasks"""
        return CodingTaskTester.TASKS


class InferenceTest:
    """Run inference with monitoring"""
    
    def __init__(self, model_path: str, n_ctx: int = 2048, monitor_interval: float = 0.1):
        self.model_path = model_path
        self.n_ctx = n_ctx
        self.monitor = RealTimeMonitor(window_size=600, sample_interval=monitor_interval)
        self.llm = None
        
    def load_model(self):
        """Load the model"""
        if not LLAMA_AVAILABLE:
            print("ERROR: llama-cpp-python not available")
            return False
        
        try:
            print(f"Loading model: {self.model_path}")
            self.llm = Llama(
                model_path=self.model_path,
                n_ctx=self.n_ctx,
                n_threads=4,
                verbose=False,
                n_gpu_layers=0,
                logits_all=True,
            )
            print("✓ Model loaded")
            return True
        except Exception as e:
            print(f"✗ Failed to load model: {e}")
            return False
    
    def run_task(self, task: Dict, max_tokens: int = 1024) -> Dict:
        """Run inference on a task with monitoring"""
        if not self.llm:
            return {"error": "Model not loaded"}
        
        task_name = task['name']
        prompt = task['prompt']
        
        print(f"\n{'='*80}")
        print(f"TASK: {task_name} ({task['difficulty']})")
        print(f"{'='*80}")
        print(f"Prompt length: {len(prompt)} chars")
        print(f"Max tokens: {max_tokens}")
        
        # Start monitoring
        self.monitor.start()
        inference_start = time.time()
        
        try:
            # Run inference
            result = self.llm(
                prompt,
                max_tokens=max_tokens,
                temperature=0.7,
                top_p=0.9,
                echo=False
            )
            
            inference_time = time.time() - inference_start
            self.monitor.stop()
            
            # Extract results
            output_text = result['choices'][0]['text']
            usage = result['usage']
            
            # Get monitoring stats
            monitor_stats = self.monitor.get_stats()
            
            # Calculate metrics
            tokens_generated = usage['completion_tokens']
            tokens_per_sec = tokens_generated / inference_time if inference_time > 0 else 0
            
            result_dict = {
                'task_id': task['id'],
                'task_name': task_name,
                'difficulty': task['difficulty'],
                'success': True,
                'output': output_text[:500],  # First 500 chars
                'output_length': len(output_text),
                'metrics': {
                    'inference_time_sec': inference_time,
                    'tokens_generated': tokens_generated,
                    'tokens_per_sec': tokens_per_sec,
                    'prompt_tokens': usage['prompt_tokens'],
                    'total_tokens': usage['total_tokens'],
                },
                'monitoring': monitor_stats,
            }
            
            # Print results
            self._print_results(result_dict)
            
            return result_dict
            
        except Exception as e:
            inference_time = time.time() - inference_start
            self.monitor.stop()
            
            print(f"\n✗ Error during inference: {e}")
            return {
                'task_id': task['id'],
                'task_name': task_name,
                'success': False,
                'error': str(e),
                'inference_time_sec': inference_time,
                'monitoring': self.monitor.get_stats(),
            }
    
    def _print_results(self, result: Dict):
        """Print formatted results"""
        print(f"\n{'='*80}")
        print(f"RESULTS: {result['task_name']}")
        print(f"{'='*80}")
        
        # Inference metrics
        metrics = result['metrics']
        print(f"\n⏱️ Inference Metrics:")
        print(f"  Time:               {metrics['inference_time_sec']:.2f} seconds")
        print(f"  Tokens Generated:   {metrics['tokens_generated']}")
        print(f"  Tokens/Second:      {metrics['tokens_per_sec']:.2f}")
        print(f"  Prompt Tokens:      {metrics['prompt_tokens']}")
        print(f"  Total Tokens:       {metrics['total_tokens']}")
        
        # Monitoring
        if 'monitoring' in result and result['monitoring']:
            self.monitor.print_realtime_status()
        
        # Output preview
        print(f"\n📝 Output Preview ({result['output_length']} chars total):")
        print(f"{'-'*80}")
        print(result['output'][:300] + ("..." if len(result['output']) > 300 else ""))
        print(f"{'-'*80}")


def main():
    """Main test runner"""
    model_path = os.path.expanduser("~/fluxibri_models/Qwen2.5-Coder-3B-Q4_K_M.gguf")
    
    if not os.path.exists(model_path):
        print(f"ERROR: Model not found at {model_path}")
        sys.exit(1)
    
    # Initialize tester
    tester = InferenceTest(model_path=model_path, n_ctx=2048)
    
    if not tester.load_model():
        sys.exit(1)
    
    # Run tests
    results = []
    
    # Test with selected tasks
    task_ids = ['easy_1', 'medium_1', 'hard_1', 'very_hard_1']
    
    for task_id in task_ids:
        task = CodingTaskTester.get_task(task_id)
        if task:
            result = tester.run_task(task, max_tokens=1024)
            results.append(result)
        time.sleep(2)  # Brief pause between tasks
    
    # Summary report
    print(f"\n\n{'='*80}")
    print(f"TEST SUMMARY")
    print(f"{'='*80}")
    
    successful = sum(1 for r in results if r.get('success', False))
    failed = len(results) - successful
    
    print(f"\nTotal Tasks: {len(results)}")
    print(f"Successful: {successful}")
    print(f"Failed: {failed}")
    
    if successful > 0:
        avg_tokens_per_sec = np.mean([
            r['metrics']['tokens_per_sec'] 
            for r in results if r.get('success') and 'metrics' in r
        ])
        avg_inference_time = np.mean([
            r['metrics']['inference_time_sec']
            for r in results if r.get('success') and 'metrics' in r
        ])
        
        print(f"\nPerformance:")
        print(f"  Average Tokens/Sec: {avg_tokens_per_sec:.2f}")
        print(f"  Average Inference Time: {avg_inference_time:.2f} seconds")
    
    # CPU/Memory stats
    print(f"\nSystem Resources (aggregate):")
    for result in results:
        if 'monitoring' in result and result['monitoring']:
            mon = result['monitoring']
            print(f"  {result['task_name']}:")
            print(f"    CPU: {mon['cpu']['avg_all_cores']:.1f}% avg, {mon['cpu']['max_all_cores']:.1f}% max")
            print(f"    Memory: {mon['memory']['proc_rss_mb_max']:.1f} MB")
    
    # Save results
    results_file = '/tmp/inference_test_results.json'
    with open(results_file, 'w') as f:
        # Convert numpy types to native Python types
        def convert(obj):
            if isinstance(obj, np.floating):
                return float(obj)
            elif isinstance(obj, np.integer):
                return int(obj)
            raise TypeError(f"Type {type(obj)} not serializable")
        
        json.dump(results, f, indent=2, default=convert)
    
    print(f"\n✓ Results saved to {results_file}")


if __name__ == '__main__':
    main()
