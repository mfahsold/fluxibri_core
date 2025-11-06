#!/usr/bin/env python3
"""
Warp-Core Benchmark Visualization

Generates comparison charts from benchmark results.

Usage:
    python3 scripts/visualize_benchmarks.py
    
Output:
    - docs/technical/benchmarks/charts/insert_performance.png
    - docs/technical/benchmarks/charts/query_performance.png
    - docs/technical/benchmarks/charts/energy_comparison.png
    - docs/technical/benchmarks/charts/compression_ratio.png
"""

import csv
import matplotlib.pyplot as plt
import numpy as np
from pathlib import Path

# Set up output directory
CHARTS_DIR = Path("docs/technical/benchmarks/charts")
CHARTS_DIR.mkdir(parents=True, exist_ok=True)

def load_insert_data():
    """Load insert benchmark CSV data."""
    data = []
    with open("docs/technical/benchmarks/warp_insert_results.csv") as f:
        reader = csv.DictReader(f)
        for row in reader:
            data.append({
                'config': row['Configuration'],
                'inserts_per_s': float(row['Inserts_per_s']),
                'p50': float(row['Insert_p50_us']),
                'p95': float(row['Insert_p95_us']),
                'p99': float(row['Insert_p99_us']),
                'memory_mb': float(row['Memory_MB']),
                'compression': float(row['Compression_Ratio']),
            })
    return data

def load_query_data():
    """Load query benchmark CSV data."""
    data = []
    with open("docs/technical/benchmarks/warp_query_results.csv") as f:
        reader = csv.DictReader(f)
        for row in reader:
            data.append({
                'config': row['Configuration'],
                'k': int(row['k']),
                'n': int(row['N']),
                'p50': float(row['Query_p50_us']),
                'p95': float(row['Query_p95_us']),
                'qps': float(row['QPS']),
                'gpu_decodes': float(row['GPU_Decodes']),
                'energy_mj': float(row['Energy_mJ']),
                'memory_mb': float(row['Memory_MB']),
                'compression': float(row['Compression_Ratio']),
            })
    return data

def plot_insert_throughput():
    """Plot insert throughput comparison."""
    data = load_insert_data()
    
    # Filter out large_scale for clearer comparison
    data = [d for d in data if 'large' not in d['config']]
    
    configs = [d['config'] for d in data]
    throughputs = [d['inserts_per_s'] for d in data]
    
    plt.figure(figsize=(10, 6))
    bars = plt.bar(configs, throughputs, color=['#1f77b4', '#ff7f0e', '#2ca02c', '#d62728'])
    plt.ylabel('Inserts per Second', fontsize=12)
    plt.xlabel('Configuration', fontsize=12)
    plt.title('Warp-Core Insert Throughput Comparison', fontsize=14, fontweight='bold')
    plt.xticks(rotation=15, ha='right')
    plt.grid(axis='y', alpha=0.3)
    
    # Add value labels on bars
    for bar in bars:
        height = bar.get_height()
        plt.text(bar.get_x() + bar.get_width()/2., height,
                f'{int(height):,}',
                ha='center', va='bottom', fontsize=10)
    
    plt.tight_layout()
    plt.savefig(CHARTS_DIR / "insert_throughput.png", dpi=300)
    print(f"✓ Saved: {CHARTS_DIR / 'insert_throughput.png'}")
    plt.close()

def plot_insert_latency():
    """Plot insert latency percentiles."""
    data = load_insert_data()
    data = [d for d in data if 'large' not in d['config']]
    
    configs = [d['config'] for d in data]
    p50 = [d['p50'] for d in data]
    p95 = [d['p95'] for d in data]
    p99 = [d['p99'] for d in data]
    
    x = np.arange(len(configs))
    width = 0.25
    
    plt.figure(figsize=(12, 6))
    plt.bar(x - width, p50, width, label='p50', color='#1f77b4')
    plt.bar(x, p95, width, label='p95', color='#ff7f0e')
    plt.bar(x + width, p99, width, label='p99', color='#d62728')
    
    plt.ylabel('Latency (μs)', fontsize=12)
    plt.xlabel('Configuration', fontsize=12)
    plt.title('Warp-Core Insert Latency Percentiles', fontsize=14, fontweight='bold')
    plt.xticks(x, configs, rotation=15, ha='right')
    plt.legend()
    plt.grid(axis='y', alpha=0.3)
    plt.tight_layout()
    plt.savefig(CHARTS_DIR / "insert_latency.png", dpi=300)
    print(f"✓ Saved: {CHARTS_DIR / 'insert_latency.png'}")
    plt.close()

def plot_memory_compression():
    """Plot memory usage and compression ratio."""
    data = load_insert_data()
    data = [d for d in data if 'large' not in d['config']]
    
    configs = [d['config'] for d in data]
    memory = [d['memory_mb'] for d in data]
    compression = [d['compression'] for d in data]
    
    fig, ax1 = plt.subplots(figsize=(12, 6))
    
    x = np.arange(len(configs))
    width = 0.35
    
    # Memory bars (left y-axis)
    color = '#1f77b4'
    ax1.set_xlabel('Configuration', fontsize=12)
    ax1.set_ylabel('Memory (MB)', color=color, fontsize=12)
    bars1 = ax1.bar(x - width/2, memory, width, label='Memory (MB)', color=color, alpha=0.8)
    ax1.tick_params(axis='y', labelcolor=color)
    ax1.set_yscale('log')
    ax1.grid(axis='y', alpha=0.3)
    
    # Add value labels
    for bar in bars1:
        height = bar.get_height()
        ax1.text(bar.get_x() + bar.get_width()/2., height,
                f'{height:.3f}',
                ha='center', va='bottom', fontsize=9, color=color)
    
    # Compression bars (right y-axis)
    ax2 = ax1.twinx()
    color = '#ff7f0e'
    ax2.set_ylabel('Compression Ratio (×)', color=color, fontsize=12)
    bars2 = ax2.bar(x + width/2, compression, width, label='Compression', color=color, alpha=0.8)
    ax2.tick_params(axis='y', labelcolor=color)
    
    # Add value labels
    for bar in bars2:
        height = bar.get_height()
        ax2.text(bar.get_x() + bar.get_width()/2., height,
                f'{int(height)}×',
                ha='center', va='bottom', fontsize=9, color=color)
    
    plt.title('Warp-Core Memory & Compression Comparison', fontsize=14, fontweight='bold')
    ax1.set_xticks(x)
    ax1.set_xticklabels(configs, rotation=15, ha='right')
    
    fig.tight_layout()
    plt.savefig(CHARTS_DIR / "memory_compression.png", dpi=300)
    print(f"✓ Saved: {CHARTS_DIR / 'memory_compression.png'}")
    plt.close()

def plot_query_performance():
    """Plot query performance comparison."""
    data = load_query_data()
    
    # Filter k=10, N=10k for baseline vs optimized
    baseline = [d for d in data if d['config'] == 'baseline' and d['k'] == 10][0]
    optimized = [d for d in data if d['config'] == 'pq' and d['k'] == 10 and d['n'] == 10000][0]
    
    configs = ['Baseline', 'PQ Optimized']
    p95 = [baseline['p95'], optimized['p95']]
    qps = [baseline['qps'], optimized['qps']]
    
    fig, (ax1, ax2) = plt.subplots(1, 2, figsize=(14, 6))
    
    # p95 Latency
    bars1 = ax1.bar(configs, p95, color=['#1f77b4', '#2ca02c'])
    ax1.set_ylabel('p95 Latency (μs)', fontsize=12)
    ax1.set_title('Query p95 Latency', fontsize=12, fontweight='bold')
    ax1.grid(axis='y', alpha=0.3)
    for bar in bars1:
        height = bar.get_height()
        ax1.text(bar.get_x() + bar.get_width()/2., height,
                f'{int(height):,}',
                ha='center', va='bottom', fontsize=10)
    
    # QPS
    bars2 = ax2.bar(configs, qps, color=['#1f77b4', '#2ca02c'])
    ax2.set_ylabel('Queries Per Second', fontsize=12)
    ax2.set_title('Query Throughput (QPS)', fontsize=12, fontweight='bold')
    ax2.grid(axis='y', alpha=0.3)
    for bar in bars2:
        height = bar.get_height()
        ax2.text(bar.get_x() + bar.get_width()/2., height,
                f'{height:.1f}',
                ha='center', va='bottom', fontsize=10)
    
    plt.suptitle('Warp-Core Query Performance (k=10, N=10k)', 
                 fontsize=14, fontweight='bold', y=1.02)
    plt.tight_layout()
    plt.savefig(CHARTS_DIR / "query_performance.png", dpi=300)
    print(f"✓ Saved: {CHARTS_DIR / 'query_performance.png'}")
    plt.close()

def plot_energy_comparison():
    """Plot energy consumption comparison."""
    data = load_query_data()
    
    baseline = [d for d in data if d['config'] == 'baseline' and d['k'] == 10][0]
    optimized = [d for d in data if d['config'] == 'pq' and d['k'] == 10 and d['n'] == 10000][0]
    
    configs = ['Baseline', 'PQ Optimized']
    energy = [baseline['energy_mj'], optimized['energy_mj']]
    gpu_decodes = [baseline['gpu_decodes'], optimized['gpu_decodes']]
    
    fig, (ax1, ax2) = plt.subplots(1, 2, figsize=(14, 6))
    
    # Energy
    bars1 = ax1.bar(configs, energy, color=['#d62728', '#2ca02c'])
    ax1.set_ylabel('Energy per Query (mJ)', fontsize=12)
    ax1.set_title('Energy Consumption', fontsize=12, fontweight='bold')
    ax1.set_yscale('log')
    ax1.grid(axis='y', alpha=0.3)
    for i, bar in enumerate(bars1):
        height = bar.get_height()
        ax1.text(bar.get_x() + bar.get_width()/2., height,
                f'{energy[i]:.3f}' if energy[i] < 1 else f'{energy[i]:.1f}',
                ha='center', va='bottom', fontsize=10)
    
    # GPU Decodes
    bars2 = ax2.bar(configs, gpu_decodes, color=['#d62728', '#2ca02c'])
    ax2.set_ylabel('GPU Decodes per Query', fontsize=12)
    ax2.set_title('GPU Decode Requirements', fontsize=12, fontweight='bold')
    ax2.grid(axis='y', alpha=0.3)
    for bar in bars2:
        height = bar.get_height()
        ax2.text(bar.get_x() + bar.get_width()/2., height,
                f'{int(height):,}',
                ha='center', va='bottom', fontsize=10)
    
    plt.suptitle('Warp-Core Energy Efficiency (k=10, N=10k)', 
                 fontsize=14, fontweight='bold', y=1.02)
    plt.tight_layout()
    plt.savefig(CHARTS_DIR / "energy_comparison.png", dpi=300)
    print(f"✓ Saved: {CHARTS_DIR / 'energy_comparison.png'}")
    plt.close()

def plot_scalability():
    """Plot query scalability across corpus sizes."""
    data = load_query_data()
    
    # Filter PQ configurations with k=10
    pq_data = [d for d in data if d['config'] == 'pq' and d['k'] == 10]
    pq_data.sort(key=lambda x: x['n'])
    
    corpus_sizes = [f"{d['n']//1000}k" for d in pq_data]
    latencies = [d['p95']/1000 for d in pq_data]  # Convert to ms
    
    plt.figure(figsize=(10, 6))
    plt.plot(corpus_sizes, latencies, marker='o', linewidth=2, markersize=8, color='#1f77b4')
    plt.ylabel('Query p95 Latency (ms)', fontsize=12)
    plt.xlabel('Corpus Size', fontsize=12)
    plt.title('Warp-Core Query Scalability (PQ, k=10)', fontsize=14, fontweight='bold')
    plt.grid(True, alpha=0.3)
    
    # Add value labels
    for i, (size, lat) in enumerate(zip(corpus_sizes, latencies)):
        plt.text(i, lat, f'{lat:.1f} ms', ha='center', va='bottom', fontsize=10)
    
    plt.tight_layout()
    plt.savefig(CHARTS_DIR / "query_scalability.png", dpi=300)
    print(f"✓ Saved: {CHARTS_DIR / 'query_scalability.png'}")
    plt.close()

def plot_system_comparison():
    """Plot comparison with other vector databases."""
    systems = ['Warp-Core v2', 'FAISS IVF-PQ', 'Milvus IVF-SQ8', 'Qdrant HNSW', 'Weaviate HNSW']
    inserts = [7117, 1200, 2800, 5500, 4200]
    query_p95 = [4.9, 3.2, 5.1, 1.8, 2.3]
    memory = [7.6, 12, 488, 1950, 1950]
    compression = [256, 4, 4, 1, 1]
    
    fig, ((ax1, ax2), (ax3, ax4)) = plt.subplots(2, 2, figsize=(16, 12))
    
    # Insert throughput
    bars1 = ax1.barh(systems, inserts, color=['#2ca02c', '#1f77b4', '#ff7f0e', '#d62728', '#9467bd'])
    ax1.set_xlabel('Inserts per Second', fontsize=11)
    ax1.set_title('Insert Throughput', fontsize=12, fontweight='bold')
    ax1.grid(axis='x', alpha=0.3)
    for i, bar in enumerate(bars1):
        width = bar.get_width()
        ax1.text(width, bar.get_y() + bar.get_height()/2.,
                f' {int(inserts[i]):,}',
                ha='left', va='center', fontsize=9)
    
    # Query latency
    bars2 = ax2.barh(systems, query_p95, color=['#2ca02c', '#1f77b4', '#ff7f0e', '#d62728', '#9467bd'])
    ax2.set_xlabel('Query p95 Latency (ms)', fontsize=11)
    ax2.set_title('Query Performance', fontsize=12, fontweight='bold')
    ax2.grid(axis='x', alpha=0.3)
    for i, bar in enumerate(bars2):
        width = bar.get_width()
        ax2.text(width, bar.get_y() + bar.get_height()/2.,
                f' {query_p95[i]:.1f} ms',
                ha='left', va='center', fontsize=9)
    
    # Memory usage (log scale)
    bars3 = ax3.barh(systems, memory, color=['#2ca02c', '#1f77b4', '#ff7f0e', '#d62728', '#9467bd'])
    ax3.set_xlabel('Memory (MB, 1M@512d)', fontsize=11)
    ax3.set_title('Memory Footprint', fontsize=12, fontweight='bold')
    ax3.set_xscale('log')
    ax3.grid(axis='x', alpha=0.3)
    for i, bar in enumerate(bars3):
        width = bar.get_width()
        ax3.text(width, bar.get_y() + bar.get_height()/2.,
                f' {memory[i]:.1f}',
                ha='left', va='center', fontsize=9)
    
    # Compression ratio
    bars4 = ax4.barh(systems, compression, color=['#2ca02c', '#1f77b4', '#ff7f0e', '#d62728', '#9467bd'])
    ax4.set_xlabel('Compression Ratio (×)', fontsize=11)
    ax4.set_title('Compression Efficiency', fontsize=12, fontweight='bold')
    ax4.set_xscale('log')
    ax4.grid(axis='x', alpha=0.3)
    for i, bar in enumerate(bars4):
        width = bar.get_width()
        ax4.text(width, bar.get_y() + bar.get_height()/2.,
                f' {compression[i]}×',
                ha='left', va='center', fontsize=9)
    
    plt.suptitle('Vector Database Comparison', fontsize=16, fontweight='bold', y=0.995)
    plt.tight_layout()
    plt.savefig(CHARTS_DIR / "system_comparison.png", dpi=300)
    print(f"✓ Saved: {CHARTS_DIR / 'system_comparison.png'}")
    plt.close()

if __name__ == "__main__":
    print("🎨 Generating Warp-Core benchmark visualizations...\n")
    
    plot_insert_throughput()
    plot_insert_latency()
    plot_memory_compression()
    plot_query_performance()
    plot_energy_comparison()
    plot_scalability()
    plot_system_comparison()
    
    print(f"\n✅ All visualizations generated in {CHARTS_DIR}/")
    print("\nGenerated charts:")
    print("  - insert_throughput.png")
    print("  - insert_latency.png")
    print("  - memory_compression.png")
    print("  - query_performance.png")
    print("  - energy_comparison.png")
    print("  - query_scalability.png")
    print("  - system_comparison.png")
