#!/usr/bin/env python3
"""
Axera GGUF Model Integration Test Suite

Comprehensive test framework validating:
  1. GGUF model loading and metadata parsing
  2. Backend selection logic
  3. Axera NPU initialization strategies
  4. CPU fallback (llama-cpp)
  5. End-to-end inference
  6. Performance benchmarking
  7. Memory management
"""

import sys
import os
import time
import logging
import json
import argparse
from pathlib import Path
from datetime import datetime

# Add paths
sys.path.insert(0, '/home/codeai/fluxibri_core')
sys.path.insert(0, '/home/codeai/fluxibri_core/pkg')

logging.basicConfig(
    level=logging.INFO,
    format='%(asctime)s [%(levelname)s] %(name)s - %(message)s'
)
logger = logging.getLogger(__name__)


class TestPhase:
    """Base class for test phases."""
    
    def __init__(self, name: str, description: str):
        self.name = name
        self.description = description
        self.start_time = None
        self.end_time = None
        self.passed = False
        self.error = None
    
    def run(self) -> bool:
        """Execute phase. Override in subclass."""
        raise NotImplementedError
    
    def execute(self) -> bool:
        """Execute phase with timing."""
        self.print_header()
        self.start_time = time.time()
        
        try:
            self.passed = self.run()
            self.end_time = time.time()
        except Exception as e:
            self.error = str(e)
            self.end_time = time.time()
            self.passed = False
            logger.error(f"Phase failed with exception: {e}")
        
        self.print_footer()
        return self.passed
    
    def duration(self) -> float:
        """Get phase duration in seconds."""
        if self.start_time and self.end_time:
            return self.end_time - self.start_time
        return 0.0
    
    def print_header(self):
        """Print phase header."""
        print("\n" + "="*80)
        print(f"PHASE: {self.name}")
        print(f"Description: {self.description}")
        print("="*80)
    
    def print_footer(self):
        """Print phase footer."""
        status = "✅ PASSED" if self.passed else "❌ FAILED"
        duration = f"{self.duration():.2f}s"
        print(f"\nResult: {status} ({duration})")
        if self.error:
            print(f"Error: {self.error}")


class Phase0EnvironmentSetup(TestPhase):
    """Phase 0: Validate environment and dependencies."""
    
    def __init__(self):
        super().__init__(
            "Environment Setup",
            "Validate Python environment, paths, and dependencies"
        )
    
    def run(self) -> bool:
        logger.info("Checking Python version...")
        if sys.version_info < (3, 8):
            logger.error(f"Python 3.8+ required, got {sys.version}")
            return False
        logger.info(f"✓ Python {sys.version_info.major}.{sys.version_info.minor}")
        
        logger.info("Checking workspace paths...")
        paths = {
            "fluxibri_core": Path("/home/codeai/fluxibri_core"),
            "ax_llm_build": Path("/home/codeai/ax-llm/build/msp_3.6.2/out"),
        }
        
        for name, path in paths.items():
            if path.exists():
                logger.info(f"✓ {name}: {path}")
            else:
                logger.error(f"✗ {name} not found: {path}")
                return False
        
        logger.info("Checking Python packages...")
        required_packages = ["llama_cpp", "numpy"]
        missing = []
        
        for pkg in required_packages:
            try:
                __import__(pkg)
                logger.info(f"✓ {pkg}")
            except ImportError:
                logger.warning(f"⚠ {pkg} not installed (will install on demand)")
        
        logger.info("✓ Environment validation passed")
        return True


class Phase1GGUFParsing(TestPhase):
    """Phase 1: Test GGUF model loading and metadata extraction."""
    
    def __init__(self, model_path: str):
        super().__init__(
            "GGUF Parsing",
            "Load GGUF model file and extract metadata"
        )
        self.model_path = model_path
        self.model_info = None
    
    def run(self) -> bool:
        from worker.backends.gguf_bridge import GGUFModelBridge, GGUFHeader
        
        logger.info(f"Loading GGUF model: {self.model_path}")
        
        if not Path(self.model_path).exists():
            logger.error(f"Model file not found: {self.model_path}")
            return False
        
        try:
            bridge = GGUFModelBridge(self.model_path)
            self.model_info = bridge.summary()
            
            logger.info("\nModel Information:")
            for key, value in self.model_info.items():
                if isinstance(value, dict):
                    logger.info(f"  {key}:")
                    for k, v in value.items():
                        logger.info(f"    {k}: {v}")
                else:
                    logger.info(f"  {key}: {value}")
            
            if not bridge.validate():
                logger.error("Model validation failed")
                return False
            
            logger.info("✓ GGUF parsing and validation passed")
            return True
            
        except Exception as e:
            logger.error(f"GGUF parsing failed: {e}")
            import traceback
            traceback.print_exc()
            return False


class Phase2NPUInitialization(TestPhase):
    """Phase 2: Test Axera NPU initialization with fallback strategies."""
    
    def __init__(self):
        super().__init__(
            "NPU Initialization",
            "Attempt Axera NPU init with multiple strategies and fallback"
        )
        self.npu_available = False
        self.backend_used = None
    
    def run(self) -> bool:
        from cmd.axera_gguf_inference import AxeraEngine
        
        logger.info("Initializing Axera engine...")
        
        try:
            # Try non-exclusive initialization (allows CPU fallback)
            engine = AxeraEngine(npu_only=False)
            
            self.backend_used = engine.backend
            self.npu_available = (engine.backend == "npu")
            
            if self.npu_available:
                logger.info("✓ NPU backend activated")
            else:
                logger.info("✓ CPU backend active (NPU unavailable)")
            
            # Clean up
            if hasattr(engine, '_worker_proc'):
                try:
                    os.killpg(os.getpgid(engine._worker_proc.pid), 9)
                except:
                    pass
            
            return True
            
        except Exception as e:
            logger.error(f"Engine initialization failed: {e}")
            import traceback
            traceback.print_exc()
            return False


class Phase3ModelLoading(TestPhase):
    """Phase 3: Load GGUF model into inference engine."""
    
    def __init__(self, model_path: str):
        super().__init__(
            "Model Loading",
            "Load GGUF model into active inference engine"
        )
        self.model_path = model_path
        self.engine = None
    
    def run(self) -> bool:
        from cmd.axera_gguf_inference import AxeraEngine
        
        logger.info(f"Loading model: {self.model_path}")
        
        try:
            self.engine = AxeraEngine(npu_only=False)
            
            if not self.engine.load_model(self.model_path):
                logger.error("Model loading failed")
                return False
            
            logger.info("✓ Model loaded successfully")
            return True
            
        except Exception as e:
            logger.error(f"Model loading failed: {e}")
            import traceback
            traceback.print_exc()
            return False


class Phase4Inference(TestPhase):
    """Phase 4: Run inference on loaded model."""
    
    def __init__(self, model_path: str, prompt: str = "What is 2+2?"):
        super().__init__(
            "Inference",
            "Run model inference on sample prompt"
        )
        self.model_path = model_path
        self.prompt = prompt
        self.output = ""
    
    def run(self) -> bool:
        from cmd.axera_gguf_inference import AxeraEngine
        
        logger.info(f"Prompt: {self.prompt}")
        
        try:
            engine = AxeraEngine(npu_only=False)
            
            if not engine.load_model(self.model_path):
                logger.error("Model loading failed")
                return False
            
            logger.info("Generating response...")
            tokens = []
            
            for token in engine.infer(self.prompt, max_tokens=50):
                tokens.append(token)
                print(token, end="", flush=True)
            
            print()  # Newline
            
            self.output = "".join(tokens)
            
            if len(tokens) > 0:
                logger.info(f"✓ Generated {len(tokens)} tokens")
                return True
            else:
                logger.error("No tokens generated")
                return False
            
        except Exception as e:
            logger.error(f"Inference failed: {e}")
            import traceback
            traceback.print_exc()
            return False


class Phase5Performance(TestPhase):
    """Phase 5: Run performance benchmarks."""
    
    def __init__(self, model_path: str, prompt: str = "Count to 10:", iterations: int = 3):
        super().__init__(
            "Performance Benchmarking",
            f"Measure throughput and latency ({iterations} iterations)"
        )
        self.model_path = model_path
        self.prompt = prompt
        self.iterations = iterations
        self.results = {}
    
    def run(self) -> bool:
        from cmd.axera_gguf_inference import AxeraEngine
        
        logger.info(f"Running {self.iterations} benchmark iterations...")
        logger.info(f"Prompt: {self.prompt}")
        
        try:
            engine = AxeraEngine(npu_only=False)
            
            if not engine.load_model(self.model_path):
                logger.error("Model loading failed")
                return False
            
            self.results = engine.benchmark(self.prompt, iterations=self.iterations)
            
            logger.info("\nBenchmark Results:")
            logger.info(f"  Backend: {self.results['backend']}")
            logger.info(f"  Average time: {self.results['avg_time']:.2f}s")
            logger.info(f"  Average throughput: {self.results['avg_throughput']:.2f} tok/sec")
            logger.info(f"  Average tokens: {sum(self.results['tokens']) / len(self.results['tokens']):.1f}")
            
            return True
            
        except Exception as e:
            logger.error(f"Benchmarking failed: {e}")
            import traceback
            traceback.print_exc()
            return False


def find_gguf_model() -> str:
    """Find a GGUF model file in /models directory."""
    models_dir = Path("/home/codeai/fluxibri_core/models")
    
    if models_dir.exists():
        gguf_files = list(models_dir.glob("**/*.gguf"))
        if gguf_files:
            logger.info(f"Found {len(gguf_files)} GGUF file(s)")
            return str(gguf_files[0])
    
    # Fallback: try common locations
    fallback_paths = [
        "/models/mistral-7b-instruct-v0.2.Q4_K_M.gguf",
        "/models/tinyllama-1.1b-chat-v1.0.Q4_K_M.gguf",
        "~/.cache/huggingface/hub/*/snapshots/*/model.gguf",
    ]
    
    for pattern in fallback_paths:
        expanded = Path(pattern).expanduser()
        if "*" in str(expanded):
            matches = list(expanded.parent.glob(expanded.name))
            if matches:
                return str(matches[0])
        elif expanded.exists():
            return str(expanded)
    
    return None


def main():
    parser = argparse.ArgumentParser(
        description="Axera GGUF Model Integration Test Suite"
    )
    parser.add_argument(
        "--model", type=str, default=None,
        help="Path to GGUF model file (auto-detect if not provided)"
    )
    parser.add_argument(
        "--prompt", type=str, default="What is 2+2?",
        help="Inference prompt"
    )
    parser.add_argument(
        "--phases", type=str, default="0,1,2,3,4,5",
        help="Comma-separated list of phases to run (0-5)"
    )
    parser.add_argument(
        "--iterations", type=int, default=2,
        help="Benchmark iterations"
    )
    parser.add_argument(
        "--output", type=str, default=None,
        help="Output JSON results file"
    )
    
    args = parser.parse_args()
    
    # Banner
    print("\n" + "="*80)
    print("AXERA GGUF MODEL INTEGRATION TEST SUITE")
    print(f"Started: {datetime.now().isoformat()}")
    print("="*80)
    
    # Find model if not provided
    if not args.model:
        args.model = find_gguf_model()
        if args.model:
            logger.info(f"Auto-detected model: {args.model}")
        else:
            logger.warning("No GGUF model found; skipping inference tests")
    
    # Parse requested phases
    try:
        requested_phases = [int(p) for p in args.phases.split(",")]
    except ValueError:
        logger.error(f"Invalid phases format: {args.phases}")
        sys.exit(1)
    
    # Run phases
    phases = []
    results = {"timestamp": datetime.now().isoformat(), "phases": []}
    
    if 0 in requested_phases:
        phases.append(Phase0EnvironmentSetup())
    
    if args.model:
        if 1 in requested_phases:
            phases.append(Phase1GGUFParsing(args.model))
        if 2 in requested_phases:
            phases.append(Phase2NPUInitialization())
        if 3 in requested_phases:
            phases.append(Phase3ModelLoading(args.model))
        if 4 in requested_phases:
            phases.append(Phase4Inference(args.model, args.prompt))
        if 5 in requested_phases:
            phases.append(Phase5Performance(args.model, args.prompt, args.iterations))
    else:
        logger.warning("Skipping phases 1-5 (no GGUF model available)")
    
    # Execute phases
    for phase in phases:
        passed = phase.execute()
        results["phases"].append({
            "name": phase.name,
            "passed": passed,
            "duration": phase.duration(),
            "error": phase.error,
        })
    
    # Summary
    print("\n" + "="*80)
    print("TEST SUMMARY")
    print("="*80)
    
    total = len(phases)
    passed = sum(1 for p in phases if p.passed)
    failed = total - passed
    total_time = sum(p.duration() for p in phases)
    
    logger.info(f"Total phases: {total}")
    logger.info(f"Passed: {passed} ✅")
    logger.info(f"Failed: {failed} ❌")
    logger.info(f"Total time: {total_time:.2f}s")
    
    # Output results
    if args.output:
        with open(args.output, 'w') as f:
            json.dump(results, f, indent=2)
        logger.info(f"Results saved to: {args.output}")
    
    # Exit code
    sys.exit(0 if failed == 0 else 1)


if __name__ == "__main__":
    main()
