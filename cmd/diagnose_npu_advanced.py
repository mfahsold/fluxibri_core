#!/usr/bin/env python3
"""
Advanced NPU vs CPU Verification Tool
Detailed diagnostics with actionable recommendations
"""

import subprocess
import os
import sys
import json
import time
import psutil
from pathlib import Path
from dataclasses import dataclass
from typing import Optional, Dict, List


@dataclass
class SystemInfo:
    cpu_count: int
    cpu_freq_current: float
    cpu_freq_max: float
    arch: str
    has_npu_device: bool
    has_npu_module: bool
    has_npu_sysfs: bool
    thermal_zones: List[float]


@dataclass
class BuildInfo:
    llama_library_path: str
    has_axera_symbols: bool
    cmake_flags: str
    version: str


@dataclass
class RuntimeInfo:
    current_backend: str
    n_gpu_layers: int
    cpu_usage: float
    memory_usage: float
    estimated_tokens_per_sec: float


def run_cmd(cmd: str, check: bool = False) -> Optional[str]:
    """Run command and return output"""
    try:
        result = subprocess.run(cmd, shell=True, capture_output=True, text=True, timeout=5)
        return result.stdout.strip() if result.returncode == 0 or not check else None
    except:
        return None


def detect_system_info() -> SystemInfo:
    """Detect system capabilities"""
    cpu_count = psutil.cpu_count()
    cpu_freq = psutil.cpu_freq()
    cpu_freq_current = cpu_freq.current if cpu_freq else 0
    cpu_freq_max = cpu_freq.max if cpu_freq else 0
    
    # Detect architecture
    arch_output = run_cmd("uname -m") or "unknown"
    
    # Check NPU device files
    npu_devices = [
        "/dev/axera-npu",
        "/dev/axe-npu",
        "/dev/npu",
        "/dev/npu0"
    ]
    has_npu_device = any(Path(dev).exists() for dev in npu_devices)
    
    # Check NPU kernel modules
    modules_output = run_cmd("lsmod | grep -i 'npu\\|axera'") or ""
    has_npu_module = bool(modules_output)
    
    # Check sysfs
    sysfs_paths = [
        "/sys/class/axera-npu",
        "/sys/class/axe-npu",
        "/sys/devices/platform/axera-npu"
    ]
    has_npu_sysfs = any(Path(p).exists() for p in sysfs_paths)
    
    # Get thermal zones
    thermal_zones = []
    for i in range(10):
        thermal_file = Path(f"/sys/class/thermal/thermal_zone{i}/temp")
        if thermal_file.exists():
            try:
                temp = int(thermal_file.read_text()) / 1000
                thermal_zones.append(temp)
            except:
                pass
    
    return SystemInfo(
        cpu_count=cpu_count,
        cpu_freq_current=cpu_freq_current,
        cpu_freq_max=cpu_freq_max,
        arch=arch_output,
        has_npu_device=has_npu_device,
        has_npu_module=has_npu_module,
        has_npu_sysfs=has_npu_sysfs,
        thermal_zones=thermal_zones
    )


def detect_build_info() -> BuildInfo:
    """Detect llama.cpp build configuration"""
    
    # Try to find llama library
    llama_search_paths = [
        "/usr/local/lib/libllama.so",
        "/usr/lib/libllama.so",
        "/usr/lib/x86_64-linux-gnu/libllama.so",
        os.path.expanduser("~/.local/lib/libllama.so"),
    ]
    
    llama_path = None
    for path in llama_search_paths:
        if Path(path).exists():
            llama_path = path
            break
    
    # Check for Axera symbols in library
    has_axera = False
    if llama_path:
        symbols_output = run_cmd(f"nm {llama_path} 2>/dev/null | grep -i axera") or ""
        has_axera = bool(symbols_output)
    
    # Try to detect CMake flags from build info
    cmake_flags = "unknown"
    try:
        import llama_cpp
        if hasattr(llama_cpp, '__version__'):
            version = llama_cpp.__version__
        else:
            version = "unknown"
    except:
        version = "unknown"
    
    return BuildInfo(
        llama_library_path=llama_path or "not_found",
        has_axera_symbols=has_axera,
        cmake_flags=cmake_flags,
        version=version
    )


def benchmark_inference(duration_sec: int = 10) -> RuntimeInfo:
    """Benchmark inference performance"""
    
    try:
        from llama_cpp import Llama
    except ImportError:
        return RuntimeInfo(
            current_backend="unknown",
            n_gpu_layers=0,
            cpu_usage=0,
            memory_usage=0,
            estimated_tokens_per_sec=0
        )
    
    # Try to load model
    model_paths = [
        "models/qwen2.5-coder-3b-q4_k_m.gguf",
        "/models/qwen2.5-coder-3b-q4_k_m.gguf",
        os.path.expanduser("~/models/qwen2.5-coder-3b-q4_k_m.gguf"),
    ]
    
    model_path = None
    for path in model_paths:
        if Path(path).exists():
            model_path = path
            break
    
    if not model_path:
        return RuntimeInfo(
            current_backend="model_not_found",
            n_gpu_layers=0,
            cpu_usage=0,
            memory_usage=0,
            estimated_tokens_per_sec=0
        )
    
    # Benchmark with monitoring
    proc = psutil.Process()
    
    # Start inference
    llm = Llama(model_path=model_path, n_gpu_layers=0, logits_all=False)
    
    start_time = time.time()
    prompt = "Write a Python function to calculate fibonacci: "
    response = llm(prompt, max_tokens=100)
    elapsed = time.time() - start_time
    
    tokens = response.get('usage', {}).get('completion_tokens', 0)
    tokens_per_sec = tokens / elapsed if elapsed > 0 else 0
    
    cpu_usage = proc.cpu_percent(interval=0.1)
    mem_info = proc.memory_info()
    mem_percent = proc.memory_percent()
    
    # Determine backend
    if tokens_per_sec > 50:
        backend = "likely_gpu_npu"
    elif tokens_per_sec > 10:
        backend = "mixed_cpu_gpu"
    else:
        backend = "cpu_only"
    
    return RuntimeInfo(
        current_backend=backend,
        n_gpu_layers=0,
        cpu_usage=cpu_usage,
        memory_usage=mem_percent,
        estimated_tokens_per_sec=tokens_per_sec
    )


def format_recommendation(info: SystemInfo, build: BuildInfo, runtime: RuntimeInfo) -> str:
    """Generate actionable recommendations"""
    
    recommendations = []
    
    # Hardware analysis
    if not info.has_npu_device and not info.has_npu_sysfs:
        recommendations.append({
            "level": "critical",
            "title": "NPU Device Not Detected",
            "message": "No Axera NPU device files found",
            "action": [
                "1. Check if Axera hardware is actually installed",
                "2. Verify device with: lspci, lsusb",
                "3. Check BIOS/firmware settings for NPU enabled",
                "4. Install Axera NPU drivers if available"
            ]
        })
    
    if not info.has_npu_module:
        recommendations.append({
            "level": "warning",
            "title": "NPU Kernel Modules Not Loaded",
            "message": "axera_npu or related modules not in lsmod",
            "action": [
                "1. Install Axera NPU driver package",
                "2. Try: sudo modprobe axera_npu",
                "3. Check dmesg for driver errors: dmesg | grep -i axera",
                "4. Rebuild kernel with NPU support if needed"
            ]
        })
    
    # Build analysis
    if build.llama_library_path == "not_found":
        recommendations.append({
            "level": "critical",
            "title": "llama.so Library Not Found",
            "message": "Cannot locate libllama.so",
            "action": [
                "1. Reinstall llama-cpp-python: pip install --upgrade llama-cpp-python",
                "2. Check installation: pip show llama-cpp-python",
                "3. Verify with: python -c 'from llama_cpp import Llama; print(Llama.__file__)'"
            ]
        })
    
    if not build.has_axera_symbols:
        recommendations.append({
            "level": "warning",
            "title": "llama.cpp Not Built with Axera Support",
            "message": "Axera symbols not found in libllama.so",
            "action": [
                "1. Rebuild llama.cpp with: CMAKE_ARGS='-DAXERA_NPU=ON' pip install llama-cpp-python",
                "2. Verify symbols: nm libllama.so | grep -i axera",
                "3. Check: python -c 'import llama_cpp; print(llama_cpp.__file__)'"
            ]
        })
    
    # Performance analysis
    if runtime.estimated_tokens_per_sec < 5:
        recommendations.append({
            "level": "warning",
            "title": "Low Inference Performance",
            "message": f"Only {runtime.estimated_tokens_per_sec:.2f} tokens/sec (CPU-like)",
            "action": [
                "1. Verify NPU is enabled: n_gpu_layers=-1",
                "2. Check CPU doesn't hit thermal throttling",
                "3. Disable background processes",
                "4. Monitor: watch -n 0.1 'ps aux | grep -E \"llama|python\"'"
            ]
        })
    
    if runtime.cpu_usage > 80:
        recommendations.append({
            "level": "info",
            "title": "High CPU Usage Detected",
            "message": f"Process using {runtime.cpu_usage:.1f}% CPU",
            "action": [
                "If NPU enabled and CPU still >80%:",
                "1. Check if NPU driver actually offloading (strace -e ioctl)",
                "2. Verify n_gpu_layers=-1 is working",
                "3. Check dmesg for NPU errors"
            ]
        })
    
    # Format output
    output = "\n" + "="*70 + "\n"
    output += "ACTIONABLE RECOMMENDATIONS\n"
    output += "="*70 + "\n\n"
    
    for rec in recommendations:
        level_icon = {"critical": "🔴", "warning": "🟡", "info": "🔵"}[rec["level"]]
        output += f"{level_icon} {rec['title']}\n"
        output += f"   {rec['message']}\n"
        output += "   Actions:\n"
        for action in rec['action']:
            output += f"   {action}\n"
        output += "\n"
    
    return output


def main():
    """Run comprehensive NPU verification"""
    
    print("\n" + "="*70)
    print("AXERA NPU vs CPU VERIFICATION TOOL")
    print("="*70 + "\n")
    
    # Collect information
    print("Scanning system...")
    sys_info = detect_system_info()
    
    print("Checking build configuration...")
    build_info = detect_build_info()
    
    print("Running inference benchmark...")
    runtime_info = benchmark_inference()
    
    # Display results
    print("\n" + "="*70)
    print("SYSTEM HARDWARE")
    print("="*70)
    print(f"CPUs:             {sys_info.cpu_count} cores")
    print(f"CPU Freq:         {sys_info.cpu_freq_current:.0f} / {sys_info.cpu_freq_max:.0f} MHz")
    print(f"Architecture:     {sys_info.arch}")
    print(f"Thermal Zones:    {len(sys_info.thermal_zones)} zones")
    if sys_info.thermal_zones:
        print(f"  Temperatures:  {', '.join(f'{t:.1f}°C' for t in sys_info.thermal_zones)}")
    
    print("\n" + "="*70)
    print("NPU DETECTION")
    print("="*70)
    print(f"Device Files:     {'✅ YES' if sys_info.has_npu_device else '❌ NO'}")
    print(f"Kernel Modules:   {'✅ YES' if sys_info.has_npu_module else '❌ NO'}")
    print(f"Sysfs Entries:    {'✅ YES' if sys_info.has_npu_sysfs else '❌ NO'}")
    
    npu_present = sys_info.has_npu_device or sys_info.has_npu_module or sys_info.has_npu_sysfs
    print(f"\nNPU Status:       {'🟢 DETECTED' if npu_present else '🔴 NOT DETECTED'}")
    
    print("\n" + "="*70)
    print("BUILD CONFIGURATION")
    print("="*70)
    print(f"Library:          {build_info.llama_library_path}")
    print(f"Axera Support:    {'✅ YES' if build_info.has_axera_symbols else '❌ NO'}")
    print(f"Version:          {build_info.version}")
    
    print("\n" + "="*70)
    print("INFERENCE PERFORMANCE")
    print("="*70)
    print(f"Backend:          {runtime_info.current_backend}")
    print(f"Speed:            {runtime_info.estimated_tokens_per_sec:.2f} tokens/sec")
    print(f"CPU Usage:        {runtime_info.cpu_usage:.1f}%")
    print(f"Memory Usage:     {runtime_info.memory_usage:.1f}%")
    
    # Performance verdict
    if runtime_info.estimated_tokens_per_sec > 50:
        verdict = "✅ GPU/NPU is ACTIVE (fast)"
    elif runtime_info.estimated_tokens_per_sec > 10:
        verdict = "⚠️ Mixed or optimized CPU (medium)"
    else:
        verdict = "🔴 CPU-only mode (slow)"
    print(f"\nVerdict:          {verdict}")
    
    # Recommendations
    print(format_recommendation(sys_info, build_info, runtime_info))
    
    # Summary
    print("\n" + "="*70)
    print("QUICK DIAGNOSTICS")
    print("="*70)
    print("\nTo enable NPU when available:")
    print("  1. Verify hardware: ls /dev/axera-npu")
    print("  2. Check modules: lsmod | grep axera")
    print("  3. Rebuild with: CMAKE_ARGS='-DAXERA_NPU=ON' pip install llama-cpp-python")
    print("  4. Use in code: Llama(..., n_gpu_layers=-1)")
    print("  5. Test: python -c '...' (should be 20-50x faster)")
    
    print("\n" + "="*70 + "\n")


if __name__ == "__main__":
    main()
