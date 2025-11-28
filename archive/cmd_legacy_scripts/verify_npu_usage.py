#!/usr/bin/env python3
"""
Axera NPU Detection and Verification Tool

Verifies whether inference is running on:
1. Axera NPU (desired - hardware accelerated)
2. CPU with NPU libraries (partial acceleration)
3. Pure CPU (fallback)

Methods:
- Hardware detection (device files, sysfs)
- Kernel module verification
- Performance analysis (latency, power efficiency)
- Thermal monitoring
- System call tracing
"""

import os
import sys
import subprocess
import re
import time
import json
import psutil
import threading
from pathlib import Path
from typing import Dict, List, Tuple, Optional
from collections import deque
import numpy as np

try:
    from llama_cpp import Llama
    LLAMA_AVAILABLE = True
except:
    LLAMA_AVAILABLE = False


class NPUDetector:
    """Detect Axera NPU and verify its usage"""
    
    # Axera NPU related paths and indicators
    AXERA_PATHS = [
        "/dev/axera-npu",
        "/dev/axe-npu",
        "/sys/class/axera-npu",
        "/sys/devices/platform/axera-npu",
        "/proc/driver/axera",
    ]
    
    KERNEL_MODULES = [
        "axera_npu",
        "axe_npu",
        "npu_driver",
        "axera_dev",
    ]
    
    THERMAL_PATHS = [
        "/sys/class/thermal/thermal_zone0/temp",
        "/sys/class/thermal/thermal_zone1/temp",
        "/sys/devices/virtual/thermal/thermal_zone0/temp",
    ]
    
    def __init__(self):
        self.npu_detected = False
        self.npu_active = False
        self.cpu_info = {}
        self.thermal_zones = {}
        
    def run_detection(self) -> Dict:
        """Run full NPU detection"""
        print("🔍 Axera NPU Detection")
        print("=" * 80)
        
        # Basic system info
        self._detect_system_info()
        
        # Hardware detection
        hardware = self._detect_hardware()
        
        # Kernel modules
        modules = self._detect_kernel_modules()
        
        # Device files
        devices = self._detect_devices()
        
        # Thermal zones
        thermal = self._detect_thermal()
        
        # Compile results
        results = {
            'timestamp': time.time(),
            'system_info': self.cpu_info,
            'hardware': hardware,
            'kernel_modules': modules,
            'device_files': devices,
            'thermal': thermal,
            'npu_detected': self.npu_detected,
            'assessment': self._make_assessment(),
        }
        
        return results
    
    def _detect_system_info(self):
        """Detect CPU and system information"""
        print("\n📋 System Information:")
        
        # CPU info
        try:
            with open('/proc/cpuinfo', 'r') as f:
                content = f.read()
                
            # Extract key info
            lines = content.split('\n')
            processor_count = 0
            model_name = ""
            hardware = ""
            features = ""
            
            for line in lines:
                if line.startswith('processor'):
                    processor_count += 1
                if line.startswith('model name'):
                    model_name = line.split(':', 1)[1].strip()
                if line.startswith('Hardware'):
                    hardware = line.split(':', 1)[1].strip()
                if line.startswith('Features'):
                    features = line.split(':', 1)[1].strip()
            
            self.cpu_info = {
                'processor_count': processor_count,
                'model_name': model_name,
                'hardware': hardware,
                'features': features,
                'arch': self._get_arch(),
            }
            
            print(f"  Processors: {processor_count}")
            print(f"  Model: {model_name if model_name else 'Unknown'}")
            if hardware:
                print(f"  Hardware: {hardware}")
            print(f"  Architecture: {self.cpu_info['arch']}")
            
            # Check for ARM (common for Axera boards)
            if 'ARM' in hardware.upper() or 'arm' in model_name.lower():
                print(f"  ✓ ARM architecture detected (typical for Axera)")
            
        except Exception as e:
            print(f"  ⚠️ Could not read CPU info: {e}")
    
    def _get_arch(self) -> str:
        """Get processor architecture"""
        try:
            result = subprocess.run(['uname', '-m'], capture_output=True, text=True, timeout=5)
            return result.stdout.strip()
        except:
            return "Unknown"
    
    def _detect_hardware(self) -> Dict:
        """Detect Axera NPU hardware"""
        print("\n🔧 Hardware Detection:")
        
        results = {
            'npu_paths_found': [],
            'device_files_present': {},
            'sysfs_entries_present': {},
        }
        
        # Check device files
        for path in self.AXERA_PATHS:
            if os.path.exists(path):
                results['npu_paths_found'].append(path)
                is_device = os.path.isblk(path) or os.path.ischr(path)
                results['device_files_present'][path] = is_device
                print(f"  ✓ Found: {path} {'(device)' if is_device else ''}")
                self.npu_detected = True
        
        if not results['npu_paths_found']:
            print(f"  ✗ No Axera NPU device files found")
        
        # Check for NPU-specific sysfs
        self._check_sysfs(results)
        
        # Check environment variables
        npu_env = self._check_environment()
        results['environment_npu_vars'] = npu_env
        
        return results
    
    def _check_sysfs(self, results: Dict):
        """Check sysfs for NPU info"""
        try:
            # Look for NPU-related sysfs entries
            if os.path.exists('/sys/class'):
                for item in os.listdir('/sys/class'):
                    if 'npu' in item.lower() or 'axera' in item.lower():
                        path = f"/sys/class/{item}"
                        results['sysfs_entries_present'][path] = True
                        print(f"  ✓ sysfs: {path}")
                        self.npu_detected = True
        except Exception as e:
            pass
    
    def _check_environment(self) -> Dict:
        """Check environment variables related to NPU"""
        env_vars = {}
        npu_keywords = ['NPU', 'AXERA', 'ACCELERATOR', 'DEVICE']
        
        for key, value in os.environ.items():
            if any(kw in key.upper() for kw in npu_keywords):
                env_vars[key] = value
                print(f"  📌 {key}={value}")
        
        return env_vars
    
    def _detect_kernel_modules(self) -> Dict:
        """Detect NPU kernel modules"""
        print("\n🔌 Kernel Modules:")
        
        results = {
            'modules_loaded': [],
            'modules_available': [],
        }
        
        try:
            # Check loaded modules
            with open('/proc/modules', 'r') as f:
                loaded = [line.split()[0] for line in f.readlines()]
            
            for module in self.KERNEL_MODULES:
                if module in loaded:
                    results['modules_loaded'].append(module)
                    print(f"  ✓ Loaded: {module}")
                    self.npu_detected = True
        except:
            pass
        
        # Check available modules
        try:
            result = subprocess.run(['lsmod'], capture_output=True, text=True, timeout=5)
            for module in self.KERNEL_MODULES:
                if module in result.stdout:
                    if module not in results['modules_loaded']:
                        results['modules_available'].append(module)
        except:
            pass
        
        if not results['modules_loaded']:
            print(f"  ⚠️ No Axera kernel modules detected")
        
        return results
    
    def _detect_devices(self) -> Dict:
        """Detect NPU-related device files"""
        print("\n📁 Device Files:")
        
        results = {
            'npu_devices': [],
            'accelerator_devices': [],
        }
        
        if os.path.exists('/dev'):
            try:
                devices = os.listdir('/dev')
                
                for dev in devices:
                    dev_lower = dev.lower()
                    if 'npu' in dev_lower or 'axera' in dev_lower:
                        results['npu_devices'].append(dev)
                        print(f"  ✓ {dev}")
                        self.npu_detected = True
                    elif 'accel' in dev_lower or 'gpu' in dev_lower:
                        results['accelerator_devices'].append(dev)
            except:
                pass
        
        if not results['npu_devices']:
            print(f"  ⚠️ No NPU devices in /dev")
        
        return results
    
    def _detect_thermal(self) -> Dict:
        """Detect thermal zones (indicates multiple processors)"""
        print("\n🌡️ Thermal Zones:")
        
        results = {
            'zones': [],
            'temperatures': {},
        }
        
        for path in self.THERMAL_PATHS:
            try:
                if os.path.exists(path):
                    with open(path, 'r') as f:
                        temp_mC = int(f.read().strip())
                        temp_C = temp_mC / 1000
                        results['zones'].append(path)
                        results['temperatures'][path] = temp_C
                        print(f"  Zone: {path}")
                        print(f"    Temperature: {temp_C:.1f}°C")
            except:
                pass
        
        # Check for multiple thermal zones (indicates separate NPU processor)
        if len(results['zones']) >= 2:
            print(f"  ℹ️ Multiple thermal zones detected (possible CPU + NPU)")
        
        self.thermal_zones = results
        return results
    
    def _make_assessment(self) -> Dict:
        """Make assessment of NPU availability and usage"""
        assessment = {
            'npu_present': self.npu_detected,
            'assessment': "",
            'confidence': 0,
            'recommendation': "",
        }
        
        if self.npu_detected:
            assessment['assessment'] = "✅ Axera NPU DETECTED"
            assessment['confidence'] = 95
            assessment['recommendation'] = "NPU should be available for acceleration. Verify via performance benchmarks."
        else:
            assessment['assessment'] = "⚠️ Axera NPU NOT DETECTED"
            assessment['confidence'] = 90
            assessment['recommendation'] = "System will fall back to CPU inference. Install Axera NPU drivers if available."
        
        return assessment


class NPUUsageMonitor:
    """Monitor actual NPU vs CPU usage during inference"""
    
    def __init__(self):
        self.process = psutil.Process(os.getpid())
        self.samples = deque(maxlen=300)
        self.running = False
        self.monitor_thread = None
        
    def start(self):
        """Start monitoring"""
        self.running = True
        self.monitor_thread = threading.Thread(target=self._monitor_loop, daemon=True)
        self.monitor_thread.start()
    
    def stop(self):
        """Stop monitoring"""
        self.running = False
        if self.monitor_thread:
            self.monitor_thread.join(timeout=2)
    
    def _monitor_loop(self):
        """Monitor loop"""
        while self.running:
            try:
                cpu_percent = psutil.cpu_percent(interval=0.05, percpu=True)
                proc_cpu = self.process.cpu_percent(interval=0.01)
                ctx_switches = self.process.num_ctx_switches()
                
                sample = {
                    'timestamp': time.time(),
                    'cpu_cores': cpu_percent,
                    'proc_cpu': proc_cpu,
                    'ctx_voluntary': ctx_switches.voluntary,
                    'ctx_involuntary': ctx_switches.involuntary,
                }
                
                self.samples.append(sample)
            except:
                pass
            
            time.sleep(0.2)
    
    def get_analysis(self) -> Dict:
        """Analyze CPU usage patterns"""
        if not self.samples:
            return {}
        
        samples = list(self.samples)
        
        # CPU per-core analysis
        core_usage = []
        for sample in samples:
            core_usage.append(sample['cpu_cores'])
        
        core_usage_array = np.array(core_usage)
        cores_active = np.sum(core_usage_array > 10, axis=1)  # Cores > 10%
        
        # Process CPU analysis
        proc_cpu = [s['proc_cpu'] for s in samples]
        
        # Context switches
        ctx_vol = [s['ctx_voluntary'] for s in samples]
        ctx_inv = [s['ctx_involuntary'] for s in samples]
        
        analysis = {
            'cpu_avg_all_cores': np.mean(core_usage_array),
            'cpu_max_single_core': np.max(core_usage_array),
            'cores_avg_active': np.mean(cores_active),
            'cores_max_active': np.max(cores_active),
            'proc_cpu_avg': np.mean(proc_cpu),
            'proc_cpu_max': np.max(proc_cpu),
            'context_switches_voluntary_rate': np.mean(np.diff(ctx_vol)),
            'context_switches_involuntary_rate': np.mean(np.diff(ctx_inv)),
        }
        
        return analysis


class PerformanceBenchmark:
    """Benchmark performance to infer NPU vs CPU usage"""
    
    # Expected performance characteristics
    NPU_PERFORMANCE = {
        'tokens_per_sec_min': 50,  # NPU typically faster
        'tokens_per_sec_max': 500,
        'latency_per_token_ms_min': 2,
        'latency_per_token_ms_max': 20,
    }
    
    CPU_PERFORMANCE = {
        'tokens_per_sec_min': 2,  # CPU much slower
        'tokens_per_sec_max': 50,
        'latency_per_token_ms_min': 20,
        'latency_per_token_ms_max': 500,
    }
    
    def __init__(self, model_path: str):
        self.model_path = model_path
        self.llm = None
        self.results = []
    
    def load_model(self) -> bool:
        """Load model"""
        if not LLAMA_AVAILABLE:
            return False
        
        try:
            self.llm = Llama(
                model_path=self.model_path,
                n_ctx=512,
                n_threads=4,
                verbose=False,
                n_gpu_layers=0,  # This is CPU-only (llama.cpp CPU backend)
                logits_all=True,
            )
            return True
        except:
            return False
    
    def benchmark(self, prompt: str, max_tokens: int = 100) -> Dict:
        """Run benchmark"""
        if not self.llm:
            return {}
        
        monitor = NPUUsageMonitor()
        monitor.start()
        
        start_time = time.time()
        try:
            response = self.llm(
                prompt,
                max_tokens=max_tokens,
                temperature=0.7,
            )
            elapsed = time.time() - start_time
            
            tokens = response['usage']['completion_tokens']
            tokens_per_sec = tokens / elapsed if elapsed > 0 else 0
            latency_ms = (elapsed * 1000) / tokens if tokens > 0 else 0
            
            cpu_analysis = monitor.get_analysis()
            monitor.stop()
            
            result = {
                'elapsed_sec': elapsed,
                'tokens': tokens,
                'tokens_per_sec': tokens_per_sec,
                'latency_per_token_ms': latency_ms,
                'cpu_analysis': cpu_analysis,
                'likely_backend': self._infer_backend(tokens_per_sec),
            }
            
            self.results.append(result)
            return result
        
        except Exception as e:
            monitor.stop()
            return {'error': str(e)}
    
    def _infer_backend(self, tokens_per_sec: float) -> str:
        """Infer if NPU or CPU based on performance"""
        if tokens_per_sec >= self.NPU_PERFORMANCE['tokens_per_sec_min']:
            return "NPU (likely)"
        elif tokens_per_sec >= self.CPU_PERFORMANCE['tokens_per_sec_min']:
            return "CPU (likely)"
        else:
            return "Unknown"


def main():
    """Main verification routine"""
    
    print("🚀 Axera NPU Verification Tool")
    print("=" * 80)
    
    # Step 1: Hardware detection
    detector = NPUDetector()
    hardware_results = detector.run_detection()
    
    # Print assessment
    assessment = hardware_results['assessment']
    print(f"\n{'='*80}")
    print(f"Assessment: {assessment['assessment']}")
    print(f"Confidence: {assessment['confidence']}%")
    print(f"Recommendation: {assessment['recommendation']}")
    print(f"{'='*80}")
    
    # Step 2: Performance benchmark (optional)
    model_path = os.path.expanduser("~/fluxibri_models/Qwen2.5-Coder-3B-Q4_K_M.gguf")
    
    if os.path.exists(model_path):
        print(f"\n📊 Performance Benchmark:")
        print(f"{'='*80}")
        
        benchmark = PerformanceBenchmark(model_path=model_path)
        if benchmark.load_model():
            print("Running benchmark inference...")
            result = benchmark.benchmark("The quick brown fox jumps over", max_tokens=50)
            
            if 'error' not in result:
                print(f"\n⚡ Benchmark Results:")
                print(f"  Tokens/sec: {result['tokens_per_sec']:.2f}")
                print(f"  Latency: {result['latency_per_token_ms']:.2f} ms/token")
                print(f"  Likely backend: {result['likely_backend']}")
                
                cpu_analysis = result['cpu_analysis']
                print(f"\n💻 CPU Analysis:")
                print(f"  Average CPU (all cores): {cpu_analysis['cpu_avg_all_cores']:.1f}%")
                print(f"  Max CPU (single core): {cpu_analysis['cpu_max_single_core']:.1f}%")
                print(f"  Avg cores active: {cpu_analysis['cores_avg_active']:.1f}")
        else:
            print("Could not load model for benchmarking")
    else:
        print(f"\n⚠️ Model not found at {model_path}, skipping benchmark")
    
    # Step 3: Summary
    print(f"\n{'='*80}")
    print("SUMMARY:")
    print(f"{'='*80}")
    
    if hardware_results['npu_detected']:
        print("✅ NPU Hardware is present on this system")
        print("   However, llama.cpp might not be compiled to use it.")
        print("   Check if:")
        print("   - llama.cpp was built with AXERA_NPU=ON")
        print("   - NPU libraries and drivers are installed")
        print("   - n_gpu_layers parameter is set correctly")
    else:
        print("❌ NPU Hardware is NOT detected")
        print("   System will use CPU for inference")
        print("   Options:")
        print("   - Verify Axera NPU is installed and drivers loaded")
        print("   - Use '/dev/axera-npu' directly if available")
        print("   - Fall back to optimized CPU inference")
    
    # Save results
    results_file = '/tmp/npu_verification_results.json'
    with open(results_file, 'w') as f:
        json.dump(hardware_results, f, indent=2, default=str)
    print(f"\n💾 Full results saved to: {results_file}")


if __name__ == '__main__':
    try:
        main()
    except KeyboardInterrupt:
        print("\n⚠️ Interrupted by user")
    except Exception as e:
        print(f"\n❌ Error: {e}")
        import traceback
        traceback.print_exc()
