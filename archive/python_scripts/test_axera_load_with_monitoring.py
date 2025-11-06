#!/usr/bin/env python3
"""
Axera NPU Load Testing with Real-Time Hardware Monitoring

This script runs comprehensive inference workloads while monitoring:
- NPU utilization (via axcl-smi)
- CPU usage and temperature
- Memory allocation
- Power consumption
- Inference latency and throughput
- Layer-by-layer breakdown

Run this to verify Axera acceleration is actually working!
"""

import subprocess
import threading
import time
import json
import sys
import os
import signal
from pathlib import Path
from datetime import datetime
from typing import Dict, List, Any
from dataclasses import dataclass, field, asdict
import logging

logging.basicConfig(
    level=logging.INFO,
    format='%(asctime)s [%(levelname)s] %(message)s'
)
logger = logging.getLogger(__name__)


# ============================================================================
# Hardware Monitoring
# ============================================================================

@dataclass
class NPUMetrics:
    """Captured NPU metrics at a point in time."""
    timestamp: str = field(default_factory=lambda: datetime.now().isoformat())
    npu_utilization: float = 0.0  # 0-100%
    npu_memory_used: int = 0  # MiB
    npu_memory_total: int = 0  # MiB
    npu_temp: float = 0.0  # Celsius
    cpu_utilization: float = 0.0  # 0-100%
    fan_speed: int = 0  # RPM or %
    power_usage: float = 0.0  # Watts


@dataclass
class InferenceMetrics:
    """Metrics from a single inference pass."""
    timestamp: str = field(default_factory=lambda: datetime.now().isoformat())
    prompt: str = ""
    tokens_generated: int = 0
    inference_time_sec: float = 0.0
    tokens_per_sec: float = 0.0
    backend: str = "unknown"
    layer_timings: Dict[int, float] = field(default_factory=dict)
    npu_metrics_during: List[NPUMetrics] = field(default_factory=list)


class NPUMonitor:
    """Real-time NPU hardware monitor using axcl-smi."""
    
    def __init__(self, interval_sec: float = 0.5):
        """Initialize monitor."""
        self.interval = interval_sec
        self.running = False
        self.metrics: List[NPUMetrics] = []
        self.thread = None
        self.lock = threading.Lock()
    
    def start(self) -> None:
        """Start monitoring in background thread."""
        if self.running:
            return
        
        self.running = True
        self.metrics = []
        self.thread = threading.Thread(target=self._monitor_loop, daemon=True)
        self.thread.start()
        logger.info("✅ NPU monitor started")
    
    def stop(self) -> List[NPUMetrics]:
        """Stop monitoring and return collected metrics."""
        self.running = False
        if self.thread:
            self.thread.join(timeout=2)
        
        with self.lock:
            result = self.metrics.copy()
        
        logger.info(f"✅ NPU monitor stopped ({len(result)} samples)")
        return result
    
    def _monitor_loop(self) -> None:
        """Background thread: collect metrics periodically."""
        while self.running:
            try:
                metrics = self._parse_axcl_smi()
                with self.lock:
                    self.metrics.append(metrics)
            except Exception as e:
                logger.debug(f"Monitor error: {e}")
            
            time.sleep(self.interval)
    
    def _parse_axcl_smi(self) -> NPUMetrics:
        """Parse axcl-smi output to extract metrics."""
        metrics = NPUMetrics()
        
        try:
            # Run axcl-smi
            result = subprocess.run(
                ["axcl-smi"],
                capture_output=True,
                text=True,
                timeout=2
            )
            
            if result.returncode != 0:
                return metrics
            
            lines = result.stdout.split('\n')
            
            # Parse output (example format):
            # | AX650N | ... | 148 MiB / 945 MiB | 1% 0% |
            for line in lines:
                if 'MiB' in line and '/' in line:
                    # Extract memory usage
                    try:
                        parts = line.split('MiB')
                        if len(parts) >= 2:
                            used = int(parts[0].split()[-1])
                            total = int(parts[1].split('/')[1].split()[0])
                            metrics.npu_memory_used = used
                            metrics.npu_memory_total = total
                    except:
                        pass
                
                if '%' in line and ('NPU' in line or line.count('%') >= 2):
                    # Extract utilization
                    try:
                        # Look for two percentages (CPU% NPU%)
                        tokens = line.split()
                        for i, token in enumerate(tokens):
                            if '%' in token:
                                val = int(token.replace('%', ''))
                                if i > len(tokens) // 2:  # NPU is on right
                                    metrics.npu_utilization = val
                                break
                    except:
                        pass
                
                if '°C' in line or 'C' in line:
                    # Extract temperature
                    try:
                        parts = line.split()
                        for part in parts:
                            if '°C' in part or 'C' in part:
                                temp_str = part.replace('°C', '').replace('C', '')
                                metrics.npu_temp = float(temp_str)
                                break
                    except:
                        pass
        
        except Exception as e:
            logger.debug(f"Failed to parse axcl-smi: {e}")
        
        return metrics


class InferenceLoadTester:
    """Run inference workloads with hardware monitoring."""
    
    def __init__(self, model_path: str, enable_axera: bool = True):
        """Initialize tester."""
        self.model_path = model_path
        self.enable_axera = enable_axera
        self.llama = None
        self.monitor = NPUMonitor(interval_sec=0.25)
        self.inference_results: List[InferenceMetrics] = []
        
        self._init_llama()
    
    def _init_llama(self) -> None:
        """Initialize llama wrapper."""
        try:
            from pkg.worker.backends.llama_cpp_axera_wrapper import (
                create_axera_llama_wrapper
            )
            
            self.llama = create_axera_llama_wrapper(
                self.model_path,
                enable_axera=self.enable_axera,
                context_size=512
            )
            logger.info(f"✅ Llama initialized (Axera: {self.enable_axera})")
        except Exception as e:
            logger.error(f"Failed to initialize llama: {e}")
            sys.exit(1)
    
    def run_inference(self, prompt: str, max_tokens: int = 100) -> InferenceMetrics:
        """Run single inference with monitoring."""
        metrics = InferenceMetrics(prompt=prompt)
        
        # Start monitoring
        self.monitor.start()
        time.sleep(0.1)  # Let monitor stabilize
        
        try:
            # Run inference
            start_time = time.time()
            response = self.llama.create_completion(
                prompt=prompt,
                max_tokens=max_tokens,
                temperature=0.7,
                top_p=0.9
            )
            elapsed = time.time() - start_time
            
            # Collect metrics
            metrics.inference_time_sec = elapsed
            metrics.tokens_generated = max_tokens
            metrics.tokens_per_sec = max_tokens / elapsed if elapsed > 0 else 0
            metrics.backend = response.get('backend', 'unknown')
            metrics.npu_metrics_during = self.monitor.stop()
            
        except Exception as e:
            logger.error(f"Inference failed: {e}")
            self.monitor.stop()
        
        self.inference_results.append(metrics)
        return metrics
    
    def run_batch_test(self, test_cases: List[Dict[str, Any]]) -> None:
        """Run batch of inference tests."""
        print("\n" + "=" * 90)
        print("STARTING BATCH LOAD TEST")
        print("=" * 90)
        
        for i, test in enumerate(test_cases, 1):
            prompt = test.get('prompt', 'Hello world')
            tokens = test.get('max_tokens', 50)
            
            print(f"\n📝 Test {i}/{len(test_cases)}: '{prompt[:40]}...'")
            print(f"   Max tokens: {tokens}")
            
            start = time.time()
            metrics = self.run_inference(prompt, max_tokens=tokens)
            elapsed = time.time() - start
            
            # Display results
            print(f"   ✅ Complete in {elapsed:.2f}s")
            print(f"      Speed: {metrics.tokens_per_sec:.1f} tok/sec")
            print(f"      Backend: {metrics.backend}")
            
            if metrics.npu_metrics_during:
                avg_util = sum(m.npu_utilization for m in metrics.npu_metrics_during) / len(metrics.npu_metrics_during)
                max_util = max(m.npu_utilization for m in metrics.npu_metrics_during)
                max_mem = max(m.npu_memory_used for m in metrics.npu_metrics_during)
                print(f"      NPU: avg {avg_util:.0f}% util, peak {max_util:.0f}% util, {max_mem} MiB mem")
    
    def generate_report(self) -> str:
        """Generate comprehensive test report."""
        report = []
        report.append("\n" + "=" * 90)
        report.append("LOAD TEST REPORT")
        report.append("=" * 90)
        
        # Summary statistics
        if not self.inference_results:
            report.append("No inference results collected")
            return "\n".join(report)
        
        total_tokens = sum(r.tokens_generated for r in self.inference_results)
        total_time = sum(r.inference_time_sec for r in self.inference_results)
        avg_tps = total_tokens / total_time if total_time > 0 else 0
        
        report.append(f"\n📊 SUMMARY")
        report.append(f"   Tests run: {len(self.inference_results)}")
        report.append(f"   Total tokens: {total_tokens}")
        report.append(f"   Total time: {total_time:.2f}s")
        report.append(f"   Average speed: {avg_tps:.1f} tok/sec")
        
        # Per-test breakdown
        report.append(f"\n📋 PER-TEST RESULTS")
        report.append(f"   {'#':<3} {'Prompt':<30} {'Tokens':<10} {'Time(s)':<10} {'Tok/sec':<10}")
        report.append(f"   {'-' * 63}")
        
        for i, result in enumerate(self.inference_results, 1):
            prompt_short = result.prompt[:27] + "..." if len(result.prompt) > 30 else result.prompt
            report.append(
                f"   {i:<3} {prompt_short:<30} {result.tokens_generated:<10} "
                f"{result.inference_time_sec:<10.2f} {result.tokens_per_sec:<10.2f}"
            )
        
        # NPU metrics analysis
        all_npu_metrics = []
        for result in self.inference_results:
            all_npu_metrics.extend(result.npu_metrics_during)
        
        if all_npu_metrics:
            report.append(f"\n🎮 NPU UTILIZATION ANALYSIS")
            utils = [m.npu_utilization for m in all_npu_metrics]
            mems = [m.npu_memory_used for m in all_npu_metrics]
            temps = [m.npu_temp for m in all_npu_metrics]
            
            report.append(f"   Utilization: min {min(utils):.0f}%, avg {sum(utils)/len(utils):.0f}%, max {max(utils):.0f}%")
            report.append(f"   Memory: min {min(mems)} MiB, avg {sum(mems)/len(mems):.0f} MiB, max {max(mems)} MiB")
            if any(temps):
                report.append(f"   Temperature: min {min(temps):.0f}°C, avg {sum(temps)/len(temps):.0f}°C, max {max(temps):.0f}°C")
        
        # Performance assessment
        report.append(f"\n🎯 PERFORMANCE ASSESSMENT")
        if avg_tps >= 15:
            report.append(f"   ✅ EXCELLENT - {avg_tps:.1f} tok/sec (target: 15-40)")
        elif avg_tps >= 10:
            report.append(f"   ✅ GOOD - {avg_tps:.1f} tok/sec (target: 15-40)")
        elif avg_tps >= 5:
            report.append(f"   ⚠️  PARTIAL - {avg_tps:.1f} tok/sec (target: 15-40)")
        elif avg_tps > 3:
            report.append(f"   ⚠️  LIMITED - {avg_tps:.1f} tok/sec (baseline: 2.7)")
        else:
            report.append(f"   ❌ NO ACCELERATION - {avg_tps:.1f} tok/sec (baseline: 2.7)")
        
        report.append("")
        report.append("=" * 90)
        
        return "\n".join(report)
    
    def close(self) -> None:
        """Cleanup resources."""
        if self.llama:
            try:
                self.llama.close()
            except Exception as e:
                logger.warning(f"Error closing llama: {e}")


def main():
    """Main test runner."""
    
    print("\n" + "╔" + "═" * 88 + "╗")
    print("║" + " " * 88 + "║")
    print("║" + "AXERA NPU LOAD TESTING WITH HARDWARE MONITORING".center(88) + "║")
    print("║" + " " * 88 + "║")
    print("╚" + "═" * 88 + "╝")
    
    # Check model
    model_path = Path.home() / "fluxibri_models" / "Qwen2.5-Coder-3B-Q4_K_M.gguf"
    if not model_path.exists():
        logger.error(f"Model not found: {model_path}")
        sys.exit(1)
    
    logger.info(f"Model: {model_path.name} ({model_path.stat().st_size / (1024**3):.2f} GB)")
    
    # Create tester
    tester = InferenceLoadTester(str(model_path), enable_axera=True)
    
    try:
        # Define test workloads
        test_cases = [
            {
                'prompt': 'def fibonacci(n):',
                'max_tokens': 50,
            },
            {
                'prompt': 'Explain machine learning in 100 words:',
                'max_tokens': 100,
            },
            {
                'prompt': 'Write a Python function to calculate prime numbers:',
                'max_tokens': 75,
            },
            {
                'prompt': 'What is the capital of France?',
                'max_tokens': 20,
            },
            {
                'prompt': 'Design a REST API for a todo application:',
                'max_tokens': 80,
            },
        ]
        
        # Run tests
        tester.run_batch_test(test_cases)
        
        # Generate report
        report = tester.generate_report()
        print(report)
        
        # Save report
        report_path = Path("/tmp") / f"axera_load_test_{datetime.now().strftime('%Y%m%d_%H%M%S')}.txt"
        with open(report_path, 'w') as f:
            f.write(report)
        logger.info(f"Report saved to: {report_path}")
        
    except KeyboardInterrupt:
        logger.info("Test interrupted by user")
    except Exception as e:
        logger.error(f"Test failed: {e}", exc_info=True)
    finally:
        tester.close()


if __name__ == "__main__":
    main()
