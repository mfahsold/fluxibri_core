#!/usr/bin/env python3
"""
COMPREHENSIVE AXERA HARDWARE DIAGNOSTICS
=========================================

Analyzes ALL aspects of Axera NPU availability and configuration.
"""

import subprocess
import os
import sys
import json
from pathlib import Path
from dataclasses import dataclass, asdict
from typing import Optional, List, Dict, Any

@dataclass
class DiagnosticResult:
    """Single diagnostic test result"""
    category: str
    test: str
    status: str  # "OK", "WARN", "FAIL", "SKIPPED"
    details: str
    remediation: Optional[str] = None

class AxeraDiagnostics:
    def __init__(self):
        self.results: List[DiagnosticResult] = []
        self.sdk_path = Path("/home/codeai/ax-llm/build/msp_3.6.2/out")
        
    def run(self, cmd: str, shell: bool = False) -> tuple[int, str, str]:
        """Run command and return (code, stdout, stderr)"""
        try:
            if shell:
                result = subprocess.run(cmd, shell=True, capture_output=True, text=True, timeout=5)
            else:
                result = subprocess.run(cmd.split(), capture_output=True, text=True, timeout=5)
            return result.returncode, result.stdout, result.stderr
        except subprocess.TimeoutExpired:
            return -1, "", "Timeout"
        except Exception as e:
            return -1, "", str(e)

    def test_hardware_detection(self):
        """Check if hardware is detected by system"""
        print("\n" + "="*70)
        print("HARDWARE DETECTION")
        print("="*70)
        
        # lspci check
        code, out, err = self.run("lspci")
        if code == 0:
            axera_devices = [line for line in out.split('\n') if 'Axera' in line or 'ax650' in line.lower()]
            if axera_devices:
                status = "OK"
                details = f"Found {len(axera_devices)} device(s):\n" + "\n".join(f"    {d}" for d in axera_devices)
            else:
                status = "FAIL"
                details = "No Axera devices found in lspci output"
        else:
            status = "WARN"
            details = "lspci not available"
        
        self.results.append(DiagnosticResult(
            category="Hardware",
            test="lspci detection",
            status=status,
            details=details
        ))

    def test_kernel_modules(self):
        """Check if kernel modules are loaded"""
        print("\n" + "="*70)
        print("KERNEL MODULES")
        print("="*70)
        
        code, out, err = self.run("lsmod")
        if code == 0:
            modules = [line.split()[0] for line in out.split('\n') if line.strip()]
            required = ['ax_pcie_host_dev', 'axcl_host', 'ax_pcie_msg']
            found = [m for m in required if m in modules]
            missing = [m for m in required if m not in modules]
            
            if missing:
                status = "FAIL"
                details = f"Missing modules: {', '.join(missing)}"
                remediation = "Kernel modules not loaded. Check: dmesg | grep -i axera"
            else:
                status = "OK"
                details = f"All required modules loaded: {', '.join(found)}"
                remediation = None
        else:
            status = "WARN"
            details = "Could not check lsmod"
            remediation = None
        
        self.results.append(DiagnosticResult(
            category="Kernel",
            test="Modules loaded",
            status=status,
            details=details,
            remediation=remediation
        ))

    def test_device_files(self):
        """Check device files"""
        print("\n" + "="*70)
        print("DEVICE FILES")
        print("="*70)
        
        required_devices = [
            '/dev/axcl_host',
            '/dev/ax_mmb_dev',
        ]
        
        for dev in required_devices:
            if os.path.exists(dev):
                stat_info = os.stat(dev)
                perms = oct(stat_info.st_mode)[-3:]
                status = "OK"
                details = f"Exists with permissions {perms}"
            else:
                status = "FAIL"
                details = f"Device file not found"
            
            self.results.append(DiagnosticResult(
                category="Devices",
                test=f"{dev}",
                status=status,
                details=details
            ))

    def test_proc_entries(self):
        """Check /proc/ax_proc entries"""
        print("\n" + "="*70)
        print("PROC ENTRIES")
        print("="*70)
        
        proc_path = Path("/proc/ax_proc")
        if proc_path.exists():
            # Check what's in it
            try:
                entries = list(proc_path.iterdir())
                status = "OK"
                details = f"Directory exists with {len(entries)} entries: {', '.join(e.name for e in entries)}"
            except Exception as e:
                status = "WARN"
                details = f"Directory exists but error reading: {e}"
        else:
            status = "FAIL"
            details = "/proc/ax_proc not found"
            remediation = "This is created by the axcl_host kernel module"
        
        self.results.append(DiagnosticResult(
            category="ProcFS",
            test="/proc/ax_proc",
            status=status,
            details=details
        ))

    def test_sdk_files(self):
        """Check SDK files exist"""
        print("\n" + "="*70)
        print("SDK INSTALLATION")
        print("="*70)
        
        required_files = [
            self.sdk_path / "lib" / "libax_engine.so",
            self.sdk_path / "lib" / "libax_sys.so",
            self.sdk_path / "include" / "ax_engine_api.h",
            self.sdk_path / "include" / "ax_sys_api.h",
        ]
        
        for fpath in required_files:
            if fpath.exists():
                size = fpath.stat().st_size
                status = "OK"
                details = f"Found ({size} bytes)"
            else:
                status = "FAIL"
                details = "Not found"
            
            self.results.append(DiagnosticResult(
                category="SDK",
                test=f"{fpath.name}",
                status=status,
                details=details
            ))

    def test_runtime_permissions(self):
        """Check if user can access devices"""
        print("\n" + "="*70)
        print("RUNTIME PERMISSIONS")
        print("="*70)
        
        test_dev = '/dev/axcl_host'
        if os.path.exists(test_dev):
            try:
                with open(test_dev, 'r'):
                    status = "OK"
                    details = "Can read from device"
            except PermissionError:
                status = "FAIL"
                details = "Permission denied - user not in proper group"
                remediation = "Add user to axcl group: usermod -a -G axcl <user>"
            except Exception as e:
                status = "WARN"
                details = f"Error opening device: {e}"
        else:
            status = "SKIPPED"
            details = "Device not found"
        
        self.results.append(DiagnosticResult(
            category="Permissions",
            test="Device access",
            status=status,
            details=details
        ))

    def print_report(self):
        """Print diagnostic report"""
        print("\n" + "╔" + "═"*68 + "╗")
        print("║" + " AXERA NPU DIAGNOSTIC REPORT ".center(68) + "║")
        print("╚" + "═"*68 + "╝\n")
        
        # Group by category
        by_category = {}
        for r in self.results:
            if r.category not in by_category:
                by_category[r.category] = []
            by_category[r.category].append(r)
        
        # Print by category
        for category in sorted(by_category.keys()):
            print(f"\n┌─ {category}")
            for result in by_category[category]:
                emoji = {
                    "OK": "✅",
                    "FAIL": "❌",
                    "WARN": "⚠️ ",
                    "SKIPPED": "⊘ "
                }.get(result.status, "?")
                
                print(f"│  {emoji} {result.test}: {result.status}")
                for line in result.details.split('\n'):
                    print(f"│     {line}")
                
                if result.remediation:
                    print(f"│     💡 {result.remediation}")
            print("└─")
        
        # Summary
        summary = {
            status: len([r for r in self.results if r.status == status])
            for status in ["OK", "FAIL", "WARN", "SKIPPED"]
        }
        
        print(f"\nSUMMARY: {summary['OK']} OK, {summary['WARN']} WARN, {summary['FAIL']} FAIL, {summary['SKIPPED']} SKIPPED")
        
        if summary['FAIL'] > 0:
            print(f"\n⚠️  {summary['FAIL']} critical issues found")
            return 1
        elif summary['WARN'] > 0:
            print(f"\n⚠️  {summary['WARN']} warnings")
            return 0
        else:
            print(f"\n✅ All tests passed!")
            return 0

def main():
    diag = AxeraDiagnostics()
    diag.test_hardware_detection()
    diag.test_kernel_modules()
    diag.test_device_files()
    diag.test_proc_entries()
    diag.test_sdk_files()
    diag.test_runtime_permissions()
    
    return diag.print_report()

if __name__ == "__main__":
    sys.exit(main())
