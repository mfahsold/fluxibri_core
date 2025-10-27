#!/usr/bin/env python3
"""
LLM8850 Axera NPU Hardware Diagnostics & Analysis Tool
========================================================

This script provides comprehensive diagnostics for the Axera llm8850 M.2 HAT on Raspberry Pi 5.
It detects hardware, checks API availability, and gathers system information about the NPU.

Usage:
    python3 llm8850_diagnostics.py [--full] [--remote IP] [--port PORT]
"""

import subprocess
import json
import socket
import sys
import time
import requests
import argparse
import os
from pathlib import Path
from typing import Dict, List, Any, Tuple, Optional
import struct

class Colors:
    """ANSI color codes"""
    HEADER = '\033[95m'
    OKBLUE = '\033[94m'
    OKCYAN = '\033[96m'
    OKGREEN = '\033[92m'
    WARNING = '\033[93m'
    FAIL = '\033[91m'
    ENDC = '\033[0m'
    BOLD = '\033[1m'
    UNDERLINE = '\033[4m'

def print_section(title: str):
    """Print a formatted section header"""
    print(f"\n{Colors.HEADER}{Colors.BOLD}{'=' * 80}{Colors.ENDC}")
    print(f"{Colors.HEADER}{Colors.BOLD}{title:^80}{Colors.ENDC}")
    print(f"{Colors.HEADER}{Colors.BOLD}{'=' * 80}{Colors.ENDC}\n")

def print_success(msg: str):
    """Print success message"""
    print(f"{Colors.OKGREEN}✓{Colors.ENDC} {msg}")

def print_error(msg: str):
    """Print error message"""
    print(f"{Colors.FAIL}✗{Colors.ENDC} {msg}")

def print_warning(msg: str):
    """Print warning message"""
    print(f"{Colors.WARNING}⚠{Colors.ENDC} {msg}")

def print_info(msg: str):
    """Print info message"""
    print(f"{Colors.OKCYAN}ℹ{Colors.ENDC} {msg}")

def run_command(cmd: str, shell: bool = True) -> Tuple[bool, str, str]:
    """Run shell command and return success, stdout, stderr"""
    try:
        result = subprocess.run(
            cmd,
            shell=shell,
            capture_output=True,
            text=True,
            timeout=5
        )
        return result.returncode == 0, result.stdout.strip(), result.stderr.strip()
    except subprocess.TimeoutExpired:
        return False, "", "Command timeout"
    except Exception as e:
        return False, "", str(e)

class HardwareDiagnostics:
    """Hardware diagnostics for llm8850 Axera NPU"""
    
    def __init__(self, remote_host: Optional[str] = None, remote_port: int = 8000):
        self.remote_host = remote_host or "127.0.0.1"
        self.remote_port = remote_port
        self.api_base = f"http://{self.remote_host}:{self.remote_port}"
        self.results = {}
    
    def check_m2_hat_detection(self) -> Dict[str, Any]:
        """Check if M.2 HAT is detected by the system"""
        print_section("M.2 HAT Detection")
        
        results = {}
        
        # Check PCIe/USB devices
        success, stdout, stderr = run_command("lsusb | grep -i axera")
        if success and stdout:
            print_success("Axera device detected via USB")
            results["usb_detected"] = True
            print(f"  {stdout}")
        else:
            print_warning("No Axera USB device detected (might be PCIe)")
            results["usb_detected"] = False
        
        # Check for device files
        device_files = [
            "/dev/axe",
            "/dev/axera*",
            "/sys/class/misc/axe*",
            "/proc/device-tree/compatible"
        ]
        
        print_info("Checking device files...")
        success, stdout, stderr = run_command("ls -la /dev/axe* 2>/dev/null || echo 'No /dev/axe* found'")
        results["device_files"] = stdout if stdout else "Not found"
        print(f"  {stdout}")
        
        # Check kernel module
        success, stdout, stderr = run_command("lsmod | grep -E 'ax|axe|axera'")
        if success and stdout:
            print_success("Axera kernel module loaded")
            results["kernel_module"] = True
            for line in stdout.split('\n'):
                print(f"  {line}")
        else:
            print_warning("No Axera kernel module loaded")
            results["kernel_module"] = False
        
        # Check device tree
        success, stdout, stderr = run_command("cat /proc/device-tree/compatible 2>/dev/null | grep -o '[^ ]*' | head -20")
        if success:
            print_info("Device tree compatible:")
            for item in stdout.split('\n'):
                if item:
                    print(f"  {item}")
                    results["device_tree"] = stdout.split('\n')
        
        return results
    
    def check_axera_services(self) -> Dict[str, Any]:
        """Check for Axera services and processes"""
        print_section("Axera Services & Processes")
        
        results = {}
        
        # Check running processes
        print_info("Looking for Axera processes...")
        success, stdout, stderr = run_command("ps aux | grep -E 'ax_llm|main_api|main_ax650|qwen.*tokenizer'")
        
        processes = {}
        for line in stdout.split('\n'):
            if line and 'grep' not in line:
                parts = line.split()
                if len(parts) > 10:
                    cmd = ' '.join(parts[10:])
                    processes[cmd] = True
                    print_success(f"Process running: {cmd}")
        
        results["processes"] = processes
        
        # Check for common Axera paths
        print_info("Checking for Axera SDK files...")
        paths_to_check = [
            "/opt/axera",
            "/home/axera",
            "/usr/local/axera",
            "/soc",
            "/models",
            "/data/models"
        ]
        
        found_paths = {}
        for path in paths_to_check:
            if os.path.exists(path):
                print_success(f"Found: {path}")
                found_paths[path] = True
                # List contents
                try:
                    contents = os.listdir(path)
                    print(f"    Contents: {', '.join(contents[:10])}")
                    if len(contents) > 10:
                        print(f"    ... and {len(contents) - 10} more items")
                except:
                    pass
            else:
                found_paths[path] = False
        
        results["paths"] = found_paths
        return results
    
    def check_http_api(self) -> Dict[str, Any]:
        """Check HTTP API availability"""
        print_section(f"HTTP API Check (Port {self.remote_port})")
        
        results = {}
        
        # Check if port is open
        print_info(f"Testing connection to {self.api_base}...")
        try:
            sock = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
            sock.settimeout(3)
            result = sock.connect_ex((self.remote_host, self.remote_port))
            sock.close()
            
            if result == 0:
                print_success(f"Port {self.remote_port} is open")
                results["port_open"] = True
            else:
                print_error(f"Port {self.remote_port} is closed")
                results["port_open"] = False
                return results
        except:
            print_error("Could not check port connectivity")
            results["port_open"] = False
            return results
        
        # Check health endpoint
        print_info("Checking /health endpoint...")
        try:
            response = requests.post(f"{self.api_base}/health", timeout=5)
            print_success(f"Health check: {response.status_code}")
            print(f"  Response: {response.text[:200]}")
            results["health"] = response.json() if response.headers.get('content-type') == 'application/json' else response.text
        except Exception as e:
            print_warning(f"Health endpoint not available: {e}")
            results["health"] = None
        
        # Check model status
        print_info("Checking model status...")
        try:
            response = requests.get(f"{self.api_base}/model_status", timeout=5)
            print_success(f"Model status: {response.status_code}")
            print(f"  {response.text[:300]}")
            results["model_status"] = response.json() if response.headers.get('content-type') == 'application/json' else response.text
        except Exception as e:
            print_warning(f"Model status endpoint: {e}")
        
        # Test generate endpoint
        print_info("Testing /generate endpoint...")
        try:
            payload = {"prompt": "Hello", "max_tokens": 10}
            response = requests.post(f"{self.api_base}/api/generate", json=payload, timeout=10)
            print_success(f"Generate endpoint: {response.status_code}")
            results["api_generate"] = response.status_code == 200
        except Exception as e:
            print_warning(f"Generate endpoint: {e}")
            results["api_generate"] = False
        
        # Test chat endpoint
        print_info("Testing /chat endpoint...")
        try:
            payload = {"messages": [{"role": "user", "content": "Who are you?"}]}
            response = requests.post(f"{self.api_base}/api/chat", json=payload, timeout=10)
            print_success(f"Chat endpoint: {response.status_code}")
            results["api_chat"] = response.status_code == 200
        except Exception as e:
            print_warning(f"Chat endpoint: {e}")
            results["api_chat"] = False
        
        return results
    
    def check_tokenizer_service(self) -> Dict[str, Any]:
        """Check tokenizer HTTP service (port 12345)"""
        print_section("Tokenizer Service (Port 12345)")
        
        results = {}
        tokenizer_port = 12345
        tokenizer_host = self.remote_host
        
        try:
            sock = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
            sock.settimeout(3)
            result = sock.connect_ex((tokenizer_host, tokenizer_port))
            sock.close()
            
            if result == 0:
                print_success(f"Tokenizer service on port {tokenizer_port} is accessible")
                results["tokenizer_available"] = True
                
                # Try to get UID
                print_info("Attempting to get tokenizer UID...")
                try:
                    response = requests.get(f"http://{tokenizer_host}:{tokenizer_port}/get_uid", timeout=5)
                    if response.status_code == 200:
                        print_success(f"UID obtained: {response.text}")
                        results["uid"] = response.text
                except:
                    print_warning("Could not obtain UID")
            else:
                print_error(f"Tokenizer service not accessible on port {tokenizer_port}")
                results["tokenizer_available"] = False
        except:
            print_error("Could not check tokenizer service")
            results["tokenizer_available"] = False
        
        return results
    
    def check_memory_system(self) -> Dict[str, Any]:
        """Check system memory and CMM (Cached Memory Manager)"""
        print_section("Memory & CMM Status")
        
        results = {}
        
        # System RAM
        print_info("System RAM Status:")
        success, stdout, stderr = run_command("free -h | head -2")
        if success:
            for line in stdout.split('\n'):
                print(f"  {line}")
            results["ram"] = stdout
        
        # Check for CMM (Cached Memory Manager)
        print_info("Checking for CMM (Cached Memory Manager)...")
        
        cmm_files = [
            "/proc/ax_cmm_info",
            "/sys/class/misc/axcmm*",
            "/dev/axcmm",
        ]
        
        for cmm_file in cmm_files:
            success, stdout, stderr = run_command(f"cat {cmm_file} 2>/dev/null || echo 'Not found'")
            if stdout and "Not found" not in stdout:
                print_success(f"Found CMM info: {cmm_file}")
                print(f"  {stdout[:200]}")
                results["cmm_found"] = True
        
        # Check GPU memory (if V3D available)
        print_info("Checking GPU memory...")
        success, stdout, stderr = run_command("vcgencmd get_mem gpu")
        if success and stdout:
            print(f"  {stdout}")
            results["gpu_mem"] = stdout
        
        return results
    
    def check_cpu_info(self) -> Dict[str, Any]:
        """Check CPU information"""
        print_section("CPU Information")
        
        results = {}
        
        # CPU info
        success, stdout, stderr = run_command("lscpu | head -15")
        if success:
            for line in stdout.split('\n'):
                print(f"  {line}")
            results["lscpu"] = stdout
        
        # ARM features
        print_info("ARM Features:")
        success, stdout, stderr = run_command("cat /proc/cpuinfo | grep -E 'Features|CPU' | head -10")
        if success:
            for line in stdout.split('\n'):
                if line:
                    print(f"  {line}")
            results["arm_features"] = stdout
        
        return results
    
    def check_gpio_devices(self) -> Dict[str, Any]:
        """Check GPIO and connected devices"""
        print_section("GPIO & Device Connections")
        
        results = {}
        
        # GPIO info
        print_info("GPIO Status:")
        success, stdout, stderr = run_command("gpioinfo 2>/dev/null | head -20 || echo 'gpioinfo not installed'")
        if success:
            print(stdout[:500])
            results["gpio"] = stdout
        
        # I2C devices
        print_info("I2C Devices:")
        success, stdout, stderr = run_command("i2cdetect -l 2>/dev/null || echo 'i2c-tools not installed'")
        if success and "not installed" not in stdout:
            print(stdout)
            results["i2c"] = stdout
        
        # SPI devices
        print_info("SPI Devices:")
        success, stdout, stderr = run_command("ls -la /dev/spi* 2>/dev/null || echo 'No SPI devices found'")
        if success:
            print(f"  {stdout}")
            results["spi"] = stdout
        
        return results
    
    def check_network(self) -> Dict[str, Any]:
        """Check network configuration"""
        print_section("Network Configuration")
        
        results = {}
        
        # Interface info
        print_info("Network Interfaces:")
        success, stdout, stderr = run_command("ip link show | grep -E '^[0-9]+:|UP|DOWN'")
        if success:
            for line in stdout.split('\n'):
                print(f"  {line}")
            results["interfaces"] = stdout
        
        # IP addresses
        print_info("IP Addresses:")
        success, stdout, stderr = run_command("ip addr show | grep -E 'inet|link/ether'")
        if success:
            for line in stdout.split('\n'):
                print(f"  {line}")
            results["addresses"] = stdout
        
        # Routes
        print_info("Routes:")
        success, stdout, stderr = run_command("ip route | head -10")
        if success:
            for line in stdout.split('\n'):
                print(f"  {line}")
            results["routes"] = stdout
        
        return results
    
    def test_inference_performance(self) -> Dict[str, Any]:
        """Test inference performance on the Axera NPU"""
        print_section("Inference Performance Test")
        
        results = {}
        
        if not self.results.get("http_api", {}).get("api_generate", False):
            print_warning("Skipping performance test - API not available")
            return results
        
        print_info("Running quick inference tests...")
        
        test_prompts = [
            ("Short test", "Hello world"),
            ("Simple question", "What is 2+2?"),
            ("Context", "Explain quantum computing"),
        ]
        
        for test_name, prompt in test_prompts:
            print_info(f"Testing: {test_name}")
            try:
                start_time = time.time()
                response = requests.post(
                    f"{self.api_base}/api/generate",
                    json={"prompt": prompt, "max_tokens": 50},
                    timeout=30
                )
                elapsed = time.time() - start_time
                
                if response.status_code == 200:
                    try:
                        data = response.json()
                        print_success(f"  Response time: {elapsed:.2f}s")
                        print(f"    Output: {str(data)[:150]}...")
                        results[test_name] = {
                            "time": elapsed,
                            "status": response.status_code
                        }
                    except:
                        print_success(f"  Response time: {elapsed:.2f}s")
                        print(f"    Raw output: {response.text[:150]}...")
                else:
                    print_error(f"  Status: {response.status_code}")
            except Exception as e:
                print_error(f"  Error: {e}")
        
        return results
    
    def run_full_diagnostics(self) -> Dict[str, Any]:
        """Run all diagnostics"""
        print(f"\n{Colors.BOLD}{Colors.OKGREEN}LLM8850 Axera NPU Hardware Diagnostics{Colors.ENDC}")
        print(f"Remote host: {self.remote_host}:{self.remote_port}")
        print(f"Timestamp: {time.strftime('%Y-%m-%d %H:%M:%S')}\n")
        
        self.results = {
            "m2_hat": self.check_m2_hat_detection(),
            "services": self.check_axera_services(),
            "cpu": self.check_cpu_info(),
            "memory": self.check_memory_system(),
            "gpio": self.check_gpio_devices(),
            "network": self.check_network(),
            "http_api": self.check_http_api(),
            "tokenizer": self.check_tokenizer_service(),
            "performance": self.test_inference_performance(),
        }
        
        return self.results
    
    def print_summary(self):
        """Print summary of findings"""
        print_section("SUMMARY")
        
        # Overall status
        api_ok = self.results.get("http_api", {}).get("port_open", False)
        tokenizer_ok = self.results.get("tokenizer", {}).get("tokenizer_available", False)
        processes = bool(self.results.get("services", {}).get("processes"))
        
        print("Status Overview:")
        print(f"  API Available: {'✓' if api_ok else '✗'}")
        print(f"  Tokenizer Service: {'✓' if tokenizer_ok else '✗'}")
        print(f"  Processes Running: {'✓' if processes else '✗'}")
        
        if api_ok and tokenizer_ok:
            print_success("Axera NPU is READY for inference!")
        elif api_ok:
            print_warning("API available but tokenizer service not found")
        elif tokenizer_ok:
            print_warning("Tokenizer available but API not responding")
        else:
            print_error("Axera services not fully operational")
        
        # Save JSON report
        report_file = "axera_diagnostics_report.json"
        print_info(f"Saving report to {report_file}...")
        try:
            with open(report_file, 'w') as f:
                json.dump(self.results, f, indent=2, default=str)
            print_success(f"Report saved to {report_file}")
        except Exception as e:
            print_error(f"Could not save report: {e}")

def main():
    """Main entry point"""
    parser = argparse.ArgumentParser(
        description="LLM8850 Axera NPU Hardware Diagnostics Tool",
        formatter_class=argparse.RawDescriptionHelpFormatter,
        epilog="""
Examples:
  # Local diagnosis (assumes llm8850 on localhost:8000)
  python3 llm8850_diagnostics.py
  
  # Remote diagnosis (if llm8850 is on another machine)
  python3 llm8850_diagnostics.py --remote 192.168.1.100 --port 8000
  
  # Full diagnostics
  python3 llm8850_diagnostics.py --full
        """
    )
    
    parser.add_argument("--remote", type=str, default="127.0.0.1",
                       help="Remote host IP (default: 127.0.0.1)")
    parser.add_argument("--port", type=int, default=8000,
                       help="API port (default: 8000)")
    parser.add_argument("--full", action="store_true",
                       help="Run full diagnostics including performance tests")
    
    args = parser.parse_args()
    
    # Create diagnostics instance
    diag = HardwareDiagnostics(remote_host=args.remote, remote_port=args.port)
    
    # Run diagnostics
    results = diag.run_full_diagnostics()
    
    # Print summary
    diag.print_summary()
    
    print_section("END OF REPORT")
    print("Full results saved to: axera_diagnostics_report.json\n")

if __name__ == "__main__":
    main()
