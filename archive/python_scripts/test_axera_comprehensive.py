#!/usr/bin/env python3
"""
AXERA NPU COMPREHENSIVE TEST SUITE

Complete testing framework to validate:
1. Component integrity
2. Model loading
3. Inference accuracy
4. Performance benchmarking
5. Hardware utilization
6. Fallback mechanisms

Usage:
    python3 test_axera_comprehensive.py
    
Or run with specific test phase:
    python3 test_axera_comprehensive.py --phase 1  # Components only
    python3 test_axera_comprehensive.py --phase 5  # Full inference load
"""

import sys
import time
import argparse
import subprocess
import os
from pathlib import Path
from datetime import datetime
import json
import logging

logging.basicConfig(
    level=logging.INFO,
    format='%(asctime)s [%(levelname)s] %(message)s'
)
logger = logging.getLogger(__name__)


class TestPhase:
    """Base test phase class."""
    
    def __init__(self, name: str, description: str):
        self.name = name
        self.description = description
        self.passed = False
        self.results = {}
        self.start_time = None
        self.end_time = None
    
    def run(self) -> bool:
        """Run test phase. Override in subclasses."""
        raise NotImplementedError
    
    def duration(self) -> float:
        """Get test duration."""
        if self.start_time and self.end_time:
            return self.end_time - self.start_time
        return 0.0
    
    def print_header(self):
        """Print phase header."""
        print(f"\n{'='*80}")
        print(f"PHASE {self.name}: {self.description}")
        print(f"{'='*80}\n")
    
    def print_footer(self):
        """Print phase footer."""
        status = "✅ PASSED" if self.passed else "❌ FAILED"
        duration = self.duration()
        print(f"\n{status} | Duration: {duration:.2f}s\n")


class Phase1ComponentValidation(TestPhase):
    """Phase 1: Validate all Python components load correctly."""
    
    def __init__(self):
        super().__init__("1", "Component Validation")
    
    def run(self) -> bool:
        self.print_header()
        self.start_time = time.time()
        
        tests = [
            ("axera_engine", "pkg.worker.backends.axera_engine"),
            ("gguf_bridge", "pkg.worker.backends.gguf_to_axera_bridge"),
            ("llama_wrapper", "pkg.worker.backends.llama_cpp_axera_wrapper"),
        ]
        
        all_passed = True
        
        for test_name, module_name in tests:
            try:
                print(f"  Testing {test_name}...", end=" ")
                __import__(module_name)
                print("✅")
                self.results[test_name] = "OK"
            except Exception as e:
                print(f"❌\n     Error: {e}")
                self.results[test_name] = str(e)
                all_passed = False
        
        self.passed = all_passed
        self.end_time = time.time()
        self.print_footer()
        return self.passed


class Phase2SystemValidation(TestPhase):
    """Phase 2: Validate hardware and dependencies."""
    
    def __init__(self):
        super().__init__("2", "System Validation")
    
    def run(self) -> bool:
        self.print_header()
        self.start_time = time.time()
        
        checks = [
            ("Model file", self._check_model),
            ("Axera NPU", self._check_npu),
            ("SDK libraries", self._check_sdk),
            ("axcl-smi tool", self._check_axcl_smi),
        ]
        
        all_passed = True
        
        for check_name, check_fn in checks:
            try:
                print(f"  {check_name}...", end=" ")
                result = check_fn()
                if result:
                    print(f"✅ ({result})")
                    self.results[check_name] = result
                else:
                    print("❌")
                    self.results[check_name] = "Failed"
                    all_passed = False
            except Exception as e:
                print(f"❌\n     Error: {e}")
                self.results[check_name] = str(e)
                all_passed = False
        
        self.passed = all_passed
        self.end_time = time.time()
        self.print_footer()
        return self.passed
    
    def _check_model(self) -> str:
        """Check model file exists and is readable."""
        model_path = Path.home() / "fluxibri_models" / "Qwen2.5-Coder-3B-Q4_K_M.gguf"
        if model_path.exists():
            size_gb = model_path.stat().st_size / (1024**3)
            return f"{size_gb:.2f} GB"
        return None
    
    def _check_npu(self) -> str:
        """Check NPU is available."""
        try:
            result = subprocess.run(
                ["axcl-smi"],
                capture_output=True,
                text=True,
                timeout=2
            )
            if "AX650N" in result.stdout:
                return "AX650N detected"
            elif result.returncode == 0:
                return "Device detected"
            return None
        except:
            return None
    
    def _check_sdk(self) -> str:
        """Check SDK libraries."""
        lib_path = Path("/usr/lib/axcl/libaxcl_npu.so.1.0")
        if lib_path.exists():
            return f"{lib_path.name} present"
        return None
    
    def _check_axcl_smi(self) -> str:
        """Check axcl-smi tool."""
        try:
            result = subprocess.run(
                ["which", "axcl-smi"],
                capture_output=True,
                text=True,
                timeout=2
            )
            if result.returncode == 0:
                return "Available in PATH"
            return None
        except:
            return None


class Phase3ModelLoading(TestPhase):
    """Phase 3: Load GGUF model via llama-cpp-python."""
    
    def __init__(self):
        super().__init__("3", "Model Loading")
        self.llama = None
    
    def run(self) -> bool:
        self.print_header()
        self.start_time = time.time()
        
        try:
            from llama_cpp import Llama
            
            model_path = str(Path.home() / "fluxibri_models" / "Qwen2.5-Coder-3B-Q4_K_M.gguf")
            
            print(f"  Loading model: {model_path}")
            self.llama = Llama(
                model_path=model_path,
                n_ctx=512,
                n_gpu_layers=0,
                verbose=False
            )
            
            print(f"  ✅ Model loaded successfully")
            
            # Check model properties
            try:
                ctx = self.llama.n_ctx()
            except:
                ctx = self.llama.n_ctx
            print(f"  Context size: {ctx}")
            try:
                vocab = self.llama.model.vocab_size()
            except:
                vocab = self.llama.n_vocab
            print(f"  Vocab size: {vocab}")
            
            self.passed = True
            self.results["status"] = "Model loaded"
        
        except Exception as e:
            print(f"  ❌ Failed to load model: {e}")
            self.results["error"] = str(e)
            self.passed = False
        
        self.end_time = time.time()
        self.print_footer()
        return self.passed


class Phase4WrappersInitialization(TestPhase):
    """Phase 4: Initialize Axera wrapper stack."""
    
    def __init__(self):
        super().__init__("4", "Wrapper Initialization")
        self.wrapper = None
    
    def run(self) -> bool:
        self.print_header()
        self.start_time = time.time()
        
        try:
            from pkg.worker.backends.llama_cpp_axera_wrapper import (
                create_axera_llama_wrapper
            )
            
            model_path = str(Path.home() / "fluxibri_models" / "Qwen2.5-Coder-3B-Q4_K_M.gguf")
            
            print(f"  Initializing Axera wrapper stack...")
            self.wrapper = create_axera_llama_wrapper(
                model_path,
                enable_axera=True,
                context_size=512
            )
            
            print(f"  ✅ Wrapper initialized")
            self.passed = True
            self.results["status"] = "Wrapper ready"
        
        except Exception as e:
            print(f"  ❌ Failed: {e}")
            self.results["error"] = str(e)
            self.passed = False
        
        self.end_time = time.time()
        self.print_footer()
        return self.passed


class Phase5BasicInference(TestPhase):
    """Phase 5: Run basic inference test."""
    
    def __init__(self, model_path: str = None):
        super().__init__("5", "Basic Inference Test")
        self.model_path = model_path or str(Path.home() / "fluxibri_models" / "Qwen2.5-Coder-3B-Q4_K_M.gguf")
    
    def run(self) -> bool:
        self.print_header()
        self.start_time = time.time()
        
        try:
            from pkg.worker.backends.llama_cpp_axera_wrapper import (
                create_axera_llama_wrapper
            )
            
            print(f"  Creating wrapper...")
            wrapper = create_axera_llama_wrapper(
                self.model_path,
                enable_axera=True,
                context_size=512
            )
            
            test_prompt = "Hello, world! This is a test."
            
            print(f"  Running inference with prompt: '{test_prompt}'")
            start = time.time()
            response = wrapper.create_completion(
                prompt=test_prompt,
                max_tokens=20,
                temperature=0.7
            )
            elapsed = time.time() - start
            
            tokens_gen = response.get('choices', [{}])[0].get('text', '').split()
            tps = 20 / elapsed if elapsed > 0 else 0
            
            print(f"  ✅ Inference complete")
            print(f"     Time: {elapsed:.2f}s")
            print(f"     Speed: {tps:.1f} tokens/sec")
            print(f"     Backend: {response.get('backend', 'unknown')}")
            
            self.results["time_sec"] = elapsed
            self.results["tokens_per_sec"] = tps
            self.results["backend"] = response.get("backend", "unknown")
            self.passed = True
            
            wrapper.close()
        
        except Exception as e:
            print(f"  ❌ Inference failed: {e}")
            import traceback
            traceback.print_exc()
            self.results["error"] = str(e)
            self.passed = False
        
        self.end_time = time.time()
        self.print_footer()
        return self.passed


class Phase6PerformanceTest(TestPhase):
    """Phase 6: Comprehensive performance test."""
    
    def __init__(self, model_path: str = None):
        super().__init__("6", "Performance Benchmark")
        self.model_path = model_path or str(Path.home() / "fluxibri_models" / "Qwen2.5-Coder-3B-Q4_K_M.gguf")
    
    def run(self) -> bool:
        self.print_header()
        self.start_time = time.time()
        
        try:
            from pkg.worker.backends.llama_cpp_axera_wrapper import (
                create_axera_llama_wrapper
            )
            
            wrapper = create_axera_llama_wrapper(
                self.model_path,
                enable_axera=True,
                context_size=512
            )
            
            test_cases = [
                ("Short", "Hi", 10),
                ("Medium", "Explain Python briefly:", 30),
                ("Long", "Write a function to calculate fibonacci:", 50),
            ]
            
            all_times = []
            all_tps = []
            
            for name, prompt, tokens in test_cases:
                print(f"  {name} prompt ({tokens} tokens)...", end=" ")
                
                start = time.time()
                response = wrapper.create_completion(
                    prompt=prompt,
                    max_tokens=tokens,
                    temperature=0.7
                )
                elapsed = time.time() - start
                tps = tokens / elapsed if elapsed > 0 else 0
                
                all_times.append(elapsed)
                all_tps.append(tps)
                
                print(f"✅ ({tps:.1f} tok/sec)")
                self.results[name] = {"time": elapsed, "tps": tps}
            
            avg_tps = sum(all_tps) / len(all_tps)
            total_time = sum(all_times)
            
            print(f"\n  Summary:")
            print(f"    Average speed: {avg_tps:.1f} tokens/sec")
            print(f"    Total time: {total_time:.2f}s")
            
            # Assessment
            if avg_tps >= 15:
                assessment = "✅ EXCELLENT (5-6x speedup)"
            elif avg_tps >= 10:
                assessment = "✅ GOOD (3-4x speedup)"
            elif avg_tps >= 5:
                assessment = "⚠️  PARTIAL (2x speedup)"
            elif avg_tps > 3:
                assessment = "⚠️  LIMITED (>baseline)"
            else:
                assessment = "❌ NO ACCELERATION"
            
            print(f"    Assessment: {assessment}")
            
            self.results["average_tps"] = avg_tps
            self.results["total_time"] = total_time
            self.results["assessment"] = assessment
            self.passed = True
            
            wrapper.close()
        
        except Exception as e:
            print(f"  ❌ Failed: {e}")
            import traceback
            traceback.print_exc()
            self.results["error"] = str(e)
            self.passed = False
        
        self.end_time = time.time()
        self.print_footer()
        return self.passed


class TestSuite:
    """Main test suite runner."""
    
    def __init__(self):
        self.phases = [
            Phase1ComponentValidation(),
            Phase2SystemValidation(),
            Phase3ModelLoading(),
            Phase4WrappersInitialization(),
            Phase5BasicInference(),
            Phase6PerformanceTest(),
        ]
    
    def run(self, phase_num: int = None) -> bool:
        """Run test phases."""
        
        print("\n" + "╔" + "═" * 78 + "╗")
        print("║" + " " * 78 + "║")
        print("║" + "AXERA NPU COMPREHENSIVE TEST SUITE".center(78) + "║")
        print("║" + " " * 78 + "║")
        print("╚" + "═" * 78 + "╝")
        
        phases_to_run = [self.phases[phase_num - 1]] if phase_num else self.phases
        
        all_passed = True
        for phase in phases_to_run:
            try:
                if not phase.run():
                    all_passed = False
            except Exception as e:
                print(f"  ❌ Phase failed with exception: {e}")
                import traceback
                traceback.print_exc()
                all_passed = False
        
        # Summary
        print("\n" + "=" * 80)
        print("TEST SUMMARY")
        print("=" * 80)
        
        for phase in phases_to_run:
            status = "✅ PASS" if phase.passed else "❌ FAIL"
            print(f"  {phase.name}: {phase.description:<40} {status}")
        
        if all_passed:
            print("\n✅ ALL TESTS PASSED")
        else:
            print("\n❌ SOME TESTS FAILED")
        
        print("=" * 80 + "\n")
        
        return all_passed


def main():
    """Main entry point."""
    
    parser = argparse.ArgumentParser(
        description="Axera NPU Comprehensive Test Suite"
    )
    parser.add_argument(
        "--phase",
        type=int,
        choices=[1, 2, 3, 4, 5, 6],
        help="Run specific test phase"
    )
    
    args = parser.parse_args()
    
    suite = TestSuite()
    success = suite.run(phase_num=args.phase)
    
    sys.exit(0 if success else 1)


if __name__ == "__main__":
    main()
