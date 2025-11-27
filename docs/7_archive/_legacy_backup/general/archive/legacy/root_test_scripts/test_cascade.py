#!/usr/bin/env python3
"""
FLUXIBRI CASCADE TESTING UTILITY
Purpose: Comprehensive testing of new worker cascade approach
Date: October 23, 2025

Usage:
  python3 test_cascade.py --help
  python3 test_cascade.py --scenario simple
  python3 test_cascade.py --scenario cascade
  python3 test_cascade.py --stress --queries 10
"""

import subprocess
import sys
import json
import time
import argparse
import requests
from datetime import datetime
from pathlib import Path
from typing import Dict, List, Tuple, Optional

class CascadeTester:
    def __init__(self, project_root: str = "/home/codeai/fluxibri_core"):
        self.project_root = Path(project_root)
        self.orchestrator_url = "http://localhost:9000"
        self.metrics_url = f"{self.orchestrator_url}/metrics"
        self.results = []
        self.timestamps = []
        
    def log_info(self, msg: str) -> None:
        """Log info message"""
        timestamp = datetime.now().strftime("%H:%M:%S")
        print(f"[{timestamp}] ℹ️  {msg}")
        
    def log_success(self, msg: str) -> None:
        """Log success message"""
        timestamp = datetime.now().strftime("%H:%M:%S")
        print(f"[{timestamp}] ✅ {msg}")
        
    def log_error(self, msg: str) -> None:
        """Log error message"""
        timestamp = datetime.now().strftime("%H:%M:%S")
        print(f"[{timestamp}] ❌ {msg}", file=sys.stderr)
        
    def log_warning(self, msg: str) -> None:
        """Log warning message"""
        timestamp = datetime.now().strftime("%H:%M:%S")
        print(f"[{timestamp}] ⚠️  {msg}")

    def run_command(self, cmd: List[str], timeout: int = 30) -> Tuple[int, str, str]:
        """Run shell command and capture output"""
        try:
            result = subprocess.run(
                cmd,
                cwd=self.project_root,
                capture_output=True,
                text=True,
                timeout=timeout
            )
            return result.returncode, result.stdout, result.stderr
        except subprocess.TimeoutExpired:
            return 1, "", f"Command timed out after {timeout}s"
        except Exception as e:
            return 1, "", str(e)

    def check_services(self) -> Dict[str, bool]:
        """Check if backend services are running"""
        status = {
            "orchestrator": False,
            "localai": False,
            "ollama": False,
            "redis": False,
        }
        
        # Check orchestrator
        try:
            response = requests.get(f"{self.orchestrator_url}/health", timeout=2)
            status["orchestrator"] = response.status_code == 200
        except:
            pass
        
        # Check LocalAI
        try:
            response = requests.get("http://localhost:8080/v1/models", timeout=2)
            status["localai"] = response.status_code == 200
        except:
            pass
        
        # Check Ollama
        try:
            response = requests.get("http://localhost:11434/api/tags", timeout=2)
            status["ollama"] = response.status_code == 200
        except:
            pass
        
        # Check Redis
        try:
            import redis  # type: ignore
            r = redis.Redis(host='localhost', port=6379, decode_responses=True)
            status["redis"] = r.ping()
        except ImportError:
            # Redis package not available
            pass
        except Exception:
            # Redis service not available or other error
            pass
        
        return status

    def get_metrics(self) -> Optional[Dict]:
        """Fetch Prometheus metrics"""
        try:
            response = requests.get(self.metrics_url, timeout=5)
            if response.status_code == 200:
                return self._parse_metrics(response.text)
        except:
            pass
        return None

    def _parse_metrics(self, metrics_text: str) -> Dict:
        """Parse Prometheus metrics into dict"""
        metrics = {}
        for line in metrics_text.split('\n'):
            if line.startswith('#') or not line.strip():
                continue
            if '{' in line:
                # Metric with labels
                name = line.split('{')[0]
                value = line.split('}')[1].strip()
                metrics[name] = metrics.get(name, [])
                metrics[name].append(value)
            elif ' ' in line:
                # Simple metric
                parts = line.split(' ')
                if len(parts) >= 2:
                    metrics[parts[0]] = parts[1]
        return metrics

    def test_simple_query(self) -> bool:
        """Test simple query routing to micro tier"""
        self.log_info("Testing simple query (micro tier)")
        
        query = "What is 2+2?"
        start = time.time()
        
        code, stdout, stderr = self.run_command([
            "./fluxibri", "ask", query
        ], timeout=15)
        
        duration = time.time() - start
        self.results.append({
            "test": "simple_query",
            "duration": duration,
            "query": query,
            "status": "pass" if code == 0 else "fail"
        })
        
        if code == 0:
            self.log_success(f"Simple query passed ({duration:.2f}s)")
            if "tier=micro" in stdout or "tier=micro" in stderr:
                self.log_success("Correct tier routing (micro)")
            else:
                self.log_warning("Could not verify tier routing in output")
            return True
        else:
            self.log_error(f"Simple query failed: {stderr}")
            return False

    def test_medium_query(self) -> bool:
        """Test medium query routing to small tier"""
        self.log_info("Testing medium query (small tier)")
        
        query = "Explain how neural networks learn from training data"
        start = time.time()
        
        code, stdout, stderr = self.run_command([
            "./fluxibri", "ask", query
        ], timeout=20)
        
        duration = time.time() - start
        self.results.append({
            "test": "medium_query",
            "duration": duration,
            "query": query,
            "status": "pass" if code == 0 else "fail"
        })
        
        if code == 0:
            self.log_success(f"Medium query passed ({duration:.2f}s)")
            if "tier=small" in stdout or "tier=small" in stderr:
                self.log_success("Correct tier routing (small)")
            else:
                self.log_warning("Could not verify tier routing in output")
            return True
        else:
            self.log_error(f"Medium query failed: {stderr}")
            return False

    def test_cascade_query(self) -> bool:
        """Test cascade escalation on complex query"""
        self.log_info("Testing cascade escalation (complex query)")
        
        query = "Design a comprehensive real-time sentiment analysis system with multi-modal support, edge deployment constraints, microservice architecture, monitoring, and failure handling"
        start = time.time()
        
        code, stdout, stderr = self.run_command([
            "./fluxibri", "ask", query
        ], timeout=45)
        
        duration = time.time() - start
        self.results.append({
            "test": "cascade_query",
            "duration": duration,
            "query": query[:50] + "...",
            "status": "pass" if code == 0 else "fail"
        })
        
        if code == 0:
            self.log_success(f"Cascade query passed ({duration:.2f}s)")
            combined = stdout + stderr
            
            if "CASCADE" in combined or "cascade" in combined:
                self.log_success("Cascade execution detected")
            else:
                self.log_warning("Could not detect cascade execution in logs")
            
            if "tier=big" in combined:
                self.log_success("Initial routing to big tier detected")
            
            return True
        else:
            self.log_error(f"Cascade query failed: {stderr}")
            return False

    def test_german_query(self) -> bool:
        """Test German language support"""
        self.log_info("Testing German language query")
        
        query = "erstelle mir ein kurzes Gedicht bitte"
        start = time.time()
        
        code, stdout, stderr = self.run_command([
            "./fluxibri", "ask", query
        ], timeout=20)
        
        duration = time.time() - start
        self.results.append({
            "test": "german_query",
            "duration": duration,
            "query": query,
            "status": "pass" if code == 0 else "fail"
        })
        
        if code == 0:
            self.log_success(f"German query passed ({duration:.2f}s)")
            return True
        else:
            self.log_error(f"German query failed: {stderr}")
            return False

    def test_concurrent_queries(self, num_queries: int = 5) -> bool:
        """Test concurrent query handling"""
        self.log_info(f"Testing {num_queries} concurrent queries")
        
        processes = []
        queries = [
            "What is 1+1?",
            "What is 2+2?",
            "What is 3+3?",
            "What is 4+4?",
            "What is 5+5?",
        ][:num_queries]
        
        start = time.time()
        
        for query in queries:
            proc = subprocess.Popen(
                ["./fluxibri", "ask", query],
                cwd=self.project_root,
                stdout=subprocess.PIPE,
                stderr=subprocess.PIPE
            )
            processes.append(proc)
        
        # Wait for all processes
        success_count = 0
        for i, proc in enumerate(processes):
            try:
                stdout, stderr = proc.communicate(timeout=20)
                if proc.returncode == 0:
                    success_count += 1
            except subprocess.TimeoutExpired:
                proc.kill()
        
        duration = time.time() - start
        
        self.results.append({
            "test": "concurrent_queries",
            "duration": duration,
            "num_queries": num_queries,
            "successful": success_count,
            "status": "pass" if success_count == num_queries else "partial"
        })
        
        if success_count == num_queries:
            self.log_success(f"All {num_queries} concurrent queries passed ({duration:.2f}s)")
            return True
        else:
            self.log_warning(f"Only {success_count}/{num_queries} queries succeeded")
            return success_count >= num_queries // 2

    def test_metrics_recording(self) -> bool:
        """Test that metrics are being recorded"""
        self.log_info("Testing metrics recording")
        
        # Get metrics before query
        metrics_before = self.get_metrics()
        
        # Run a query
        self.run_command(["./fluxibri", "ask", "test query"], timeout=15)
        
        time.sleep(1)
        
        # Get metrics after query
        metrics_after = self.get_metrics()
        
        if not metrics_after:
            self.log_error("Could not fetch metrics")
            return False
        
        expected_metrics = [
            "fluxibri_tier_selections_total",
            "fluxibri_tier_complexity_score",
            "fluxibri_cascade_attempts"
        ]
        
        found_metrics = []
        for metric in expected_metrics:
            if any(metric in key for key in metrics_after.keys()):
                found_metrics.append(metric)
                self.log_success(f"Metric found: {metric}")
            else:
                self.log_warning(f"Metric not found: {metric}")
        
        self.results.append({
            "test": "metrics_recording",
            "found_metrics": len(found_metrics),
            "expected_metrics": len(expected_metrics),
            "status": "pass" if len(found_metrics) == len(expected_metrics) else "partial"
        })
        
        return len(found_metrics) >= len(expected_metrics) // 2

    def print_report(self) -> None:
        """Print test report"""
        print("\n" + "="*80)
        print("CASCADE TESTING REPORT")
        print("="*80 + "\n")
        
        # Summary
        total = len(self.results)
        passed = sum(1 for r in self.results if r["status"] == "pass")
        failed = sum(1 for r in self.results if r["status"] == "fail")
        partial = sum(1 for r in self.results if r["status"] == "partial")
        
        print(f"Total Tests: {total}")
        print(f"Passed: {passed} ✅")
        print(f"Partial: {partial} ⚠️")
        print(f"Failed: {failed} ❌")
        print()
        
        # Details
        print("DETAILED RESULTS:")
        print("-" * 80)
        for result in self.results:
            test_name = result.get("test", "unknown")
            status = result.get("status", "unknown")
            
            if "duration" in result:
                print(f"{test_name:30} {status:10} ({result['duration']:.2f}s)")
            else:
                print(f"{test_name:30} {status:10}")
        
        print("-" * 80)
        print()

def main():
    parser = argparse.ArgumentParser(
        description="Fluxibri Cascade Testing Utility"
    )
    parser.add_argument(
        "--scenario",
        choices=["simple", "medium", "cascade", "german", "all"],
        default="all",
        help="Which test scenario to run"
    )
    parser.add_argument(
        "--stress",
        action="store_true",
        help="Run stress test with concurrent queries"
    )
    parser.add_argument(
        "--queries",
        type=int,
        default=5,
        help="Number of concurrent queries for stress test"
    )
    parser.add_argument(
        "--check-services",
        action="store_true",
        help="Only check service status"
    )
    parser.add_argument(
        "--metrics",
        action="store_true",
        help="Only check metrics"
    )
    
    args = parser.parse_args()
    
    tester = CascadeTester()
    
    # Check services if requested
    if args.check_services:
        tester.log_info("Checking service status...")
        status = tester.check_services()
        for service, is_running in status.items():
            if is_running:
                tester.log_success(f"{service} is running")
            else:
                tester.log_warning(f"{service} is NOT running")
        return
    
    # Check metrics if requested
    if args.metrics:
        tester.log_info("Checking metrics...")
        metrics = tester.get_metrics()
        if metrics:
            tester.log_success(f"Fetched {len(metrics)} metrics")
            for name, value in list(metrics.items())[:10]:
                print(f"  {name}: {value}")
        else:
            tester.log_error("Could not fetch metrics")
        return
    
    # Run test scenarios
    print("\n" + "="*80)
    print("FLUXIBRI CASCADE COMPREHENSIVE TESTING")
    print("="*80 + "\n")
    
    if args.scenario in ["simple", "all"]:
        tester.test_simple_query()
    
    if args.scenario in ["medium", "all"]:
        tester.test_medium_query()
    
    if args.scenario in ["cascade", "all"]:
        tester.test_cascade_query()
    
    if args.scenario in ["german", "all"]:
        tester.test_german_query()
    
    # Run stress test if requested
    if args.stress:
        tester.test_concurrent_queries(args.queries)
    
    # Always test metrics
    tester.test_metrics_recording()
    
    # Print report
    tester.print_report()

if __name__ == "__main__":
    main()
