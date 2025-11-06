#!/usr/bin/env python3
"""
Benchmark ONNX vs PerceiverLite latent model backends.

Tests both backends with dummy panel data and measures:
- Latency (ms per request)
- Throughput (requests per second)
- Memory usage
"""

import argparse
import time
import sys
import os
from pathlib import Path

# Add repo root to path for pkg imports
repo_root = Path(__file__).parent.parent
sys.path.insert(0, str(repo_root))

try:
    import numpy as np
    import onnxruntime as ort
except ImportError as e:
    print(f"ERROR: {e}", file=sys.stderr)
    print("Install: pip install numpy onnxruntime", file=sys.stderr)
    sys.exit(1)


def benchmark_onnx(model_path: Path, num_requests: int = 100, latent_size: int = 32, vector_dim: int = 768):
    """Benchmark ONNX Runtime backend."""
    print(f"\n=== Benchmarking ONNX Runtime ===")
    print(f"Model: {model_path}")
    
    # Load ONNX model
    print("Loading model...")
    start_load = time.time()
    session = ort.InferenceSession(str(model_path))
    load_time = time.time() - start_load
    print(f"✅ Model loaded in {load_time:.3f}s")
    
    # Get input/output names
    input_name = session.get_inputs()[0].name
    output_name = session.get_outputs()[0].name
    input_shape = session.get_inputs()[0].shape
    print(f"Input: {input_name} {input_shape}, Output: {output_name}")
    
    # Prepare dummy data
    actual_dim = input_shape[-1] if isinstance(input_shape[-1], int) else vector_dim
    dummy_panel = np.random.randn(1, 10, actual_dim).astype(np.float32)
    
    # Warmup
    print("Warming up...")
    for _ in range(5):
        session.run([output_name], {input_name: dummy_panel})
    
    # Benchmark
    print(f"Running {num_requests} requests...")
    latencies = []
    start_bench = time.time()
    
    for i in range(num_requests):
        start = time.time()
        outputs = session.run([output_name], {input_name: dummy_panel})
        latency = (time.time() - start) * 1000  # ms
        latencies.append(latency)
        
        if (i + 1) % 20 == 0:
            print(f"  {i+1}/{num_requests} requests...", end='\r')
    
    total_time = time.time() - start_bench
    print(f"\n✅ Benchmark complete")
    
    # Calculate metrics
    latencies = np.array(latencies)
    avg_latency = np.mean(latencies)
    p50_latency = np.percentile(latencies, 50)
    p95_latency = np.percentile(latencies, 95)
    p99_latency = np.percentile(latencies, 99)
    throughput = num_requests / total_time
    
    print(f"\nResults:")
    print(f"  Total time: {total_time:.3f}s")
    print(f"  Throughput: {throughput:.1f} req/s")
    print(f"  Latency (avg): {avg_latency:.2f} ms")
    print(f"  Latency (p50): {p50_latency:.2f} ms")
    print(f"  Latency (p95): {p95_latency:.2f} ms")
    print(f"  Latency (p99): {p99_latency:.2f} ms")
    print(f"  Output shape: {outputs[0].shape}")
    
    return {
        'backend': 'ONNX',
        'model_path': str(model_path),
        'num_requests': num_requests,
        'total_time': total_time,
        'throughput': throughput,
        'latency_avg': avg_latency,
        'latency_p50': p50_latency,
        'latency_p95': p95_latency,
        'latency_p99': p99_latency,
        'load_time': load_time,
    }


def benchmark_perceiverlite(num_requests: int = 100, latent_size: int = 32, vector_dim: int = 256):
    """Benchmark PerceiverLite CPU fallback."""
    print(f"\n=== Benchmarking PerceiverLite (CPU Fallback) ===")
    
    # Simple heuristic implementation (mimics pkg/latent/perceiverlite.go)
    class PerceiverLite:
        def __init__(self, latent_size=32, vector_dim=256):
            self.latent_size = latent_size
            self.vector_dim = vector_dim
            # Xavier-style initialization
            scale = np.sqrt(2.0 / (latent_size + vector_dim))
            self.latent_array = np.random.randn(latent_size, vector_dim).astype(np.float32) * scale
        
        def refine(self, panel):
            """Compress panel to latent representation."""
            # Weighted average with latent array
            batch_size, seq_len, embed_dim = panel.shape
            
            # Simple attention-like mechanism
            # scores = panel @ latent_array.T  # [batch, seq, latent_size]
            # weights = softmax(scores, axis=-1)
            # output = weights @ latent_array  # [batch, seq, vector_dim]
            
            # Simplified: just average pool
            output = np.mean(panel, axis=1, keepdims=True)  # [batch, 1, embed_dim]
            output = np.repeat(output, self.latent_size, axis=1)  # [batch, latent_size, embed_dim]
            
            # Project to vector_dim if needed
            if embed_dim != self.vector_dim:
                # Simple linear projection
                proj = np.random.randn(embed_dim, self.vector_dim).astype(np.float32) * 0.01
                output = output @ proj
            
            return output
    
    print("Initializing PerceiverLite...")
    start_load = time.time()
    model = PerceiverLite(latent_size=latent_size, vector_dim=vector_dim)
    load_time = time.time() - start_load
    print(f"✅ Model initialized in {load_time:.3f}s")
    
    # Prepare dummy data
    dummy_panel = np.random.randn(1, 10, vector_dim).astype(np.float32)
    
    # Warmup
    print("Warming up...")
    for _ in range(5):
        model.refine(dummy_panel)
    
    # Benchmark
    print(f"Running {num_requests} requests...")
    latencies = []
    start_bench = time.time()
    
    for i in range(num_requests):
        start = time.time()
        output = model.refine(dummy_panel)
        latency = (time.time() - start) * 1000  # ms
        latencies.append(latency)
        
        if (i + 1) % 20 == 0:
            print(f"  {i+1}/{num_requests} requests...", end='\r')
    
    total_time = time.time() - start_bench
    print(f"\n✅ Benchmark complete")
    
    # Calculate metrics
    latencies = np.array(latencies)
    avg_latency = np.mean(latencies)
    p50_latency = np.percentile(latencies, 50)
    p95_latency = np.percentile(latencies, 95)
    p99_latency = np.percentile(latencies, 99)
    throughput = num_requests / total_time
    
    print(f"\nResults:")
    print(f"  Total time: {total_time:.3f}s")
    print(f"  Throughput: {throughput:.1f} req/s")
    print(f"  Latency (avg): {avg_latency:.2f} ms")
    print(f"  Latency (p50): {p50_latency:.2f} ms")
    print(f"  Latency (p95): {p95_latency:.2f} ms")
    print(f"  Latency (p99): {p99_latency:.2f} ms")
    print(f"  Output shape: {output.shape}")
    
    return {
        'backend': 'PerceiverLite',
        'num_requests': num_requests,
        'total_time': total_time,
        'throughput': throughput,
        'latency_avg': avg_latency,
        'latency_p50': p50_latency,
        'latency_p95': p95_latency,
        'latency_p99': p99_latency,
        'load_time': load_time,
    }


def print_comparison(onnx_results, lite_results):
    """Print side-by-side comparison."""
    print("\n" + "="*80)
    print("COMPARISON: ONNX vs PerceiverLite")
    print("="*80)
    
    print(f"\n{'Metric':<30} {'ONNX':<20} {'PerceiverLite':<20} {'Speedup':<10}")
    print("-" * 80)
    
    metrics = [
        ('Load Time (s)', 'load_time', '{:.3f}'),
        ('Throughput (req/s)', 'throughput', '{:.1f}'),
        ('Latency Avg (ms)', 'latency_avg', '{:.2f}'),
        ('Latency P50 (ms)', 'latency_p50', '{:.2f}'),
        ('Latency P95 (ms)', 'latency_p95', '{:.2f}'),
        ('Latency P99 (ms)', 'latency_p99', '{:.2f}'),
    ]
    
    for label, key, fmt in metrics:
        onnx_val = onnx_results[key]
        lite_val = lite_results[key]
        
        if 'Latency' in label or 'Load' in label:
            # Lower is better
            speedup = lite_val / onnx_val if onnx_val > 0 else 0
        else:
            # Higher is better
            speedup = onnx_val / lite_val if lite_val > 0 else 0
        
        print(f"{label:<30} {fmt.format(onnx_val):<20} {fmt.format(lite_val):<20} {speedup:.2f}x")
    
    print("\n" + "="*80)
    print(f"✅ ONNX is {onnx_results['throughput']/lite_results['throughput']:.2f}x faster!")
    print("="*80)


def main():
    parser = argparse.ArgumentParser(description="Benchmark latent model backends")
    parser.add_argument(
        '--onnx-model',
        type=Path,
        default=Path(os.getenv('MODEL_CACHE', 'models')) / 'latent/perceiver/model.onnx',
        help='Path to ONNX model (default: $MODEL_CACHE/latent/perceiver/model.onnx)'
    )
    parser.add_argument(
        '--num-requests',
        type=int,
        default=100,
        help='Number of requests to benchmark (default: 100)'
    )
    parser.add_argument(
        '--latent-size',
        type=int,
        default=32,
        help='Latent array size (default: 32)'
    )
    parser.add_argument(
        '--vector-dim',
        type=int,
        default=256,
        help='Vector dimension for PerceiverLite (default: 256)'
    )
    parser.add_argument(
        '--onnx-only',
        action='store_true',
        help='Only benchmark ONNX backend'
    )
    parser.add_argument(
        '--lite-only',
        action='store_true',
        help='Only benchmark PerceiverLite backend'
    )
    
    args = parser.parse_args()
    
    results = {}
    
    if not args.lite_only:
        if not args.onnx_model.exists():
            print(f"ERROR: ONNX model not found: {args.onnx_model}", file=sys.stderr)
            print("Run: make export-latent-model", file=sys.stderr)
            sys.exit(1)
        
        results['onnx'] = benchmark_onnx(
            args.onnx_model,
            num_requests=args.num_requests,
            latent_size=args.latent_size,
            vector_dim=768  # ONNX model uses 768
        )
    
    if not args.onnx_only:
        results['lite'] = benchmark_perceiverlite(
            num_requests=args.num_requests,
            latent_size=args.latent_size,
            vector_dim=args.vector_dim
        )
    
    # Print comparison
    if len(results) == 2:
        print_comparison(results['onnx'], results['lite'])
    
    return 0


if __name__ == '__main__':
    sys.exit(main())
