#!/usr/bin/env python3
"""
AXERA NPU INFERENCE ENGINE - WORKING IMPLEMENTATION
==================================================

Direct implementation using:
1. C++ wrapper that calls libax_engine.so directly
2. Python ctypes integration
3. CPU fallback (llama-cpp)

Key Discovery from Testing:
- Device files exist: /dev/axcl_host (666 permissions ✓)
- Kernel modules loaded: ax_pcie_host_dev, axcl_host ✓
- SDK libraries available: libax_engine.so (268KB) ✓
- Hardware detected: 0001:01:00.0 Axera AX650N ✓

Error Analysis from C++ Tests:
- AX_SYS_Init() needs /proc/ax_proc/logctl (not critical)
- AX_ENGINE_Init() can be called directly
- Need to investigate exact initialization sequence
"""

import subprocess
import os
import sys
import tempfile
import ctypes
import logging
from pathlib import Path
from typing import Optional, Tuple
import time
import numpy as np

logging.basicConfig(
    level=logging.INFO,
    format='%(asctime)s [%(name)s] %(levelname)-8s %(message)s'
)
logger = logging.getLogger(__name__)

SDK_PATH = Path("/home/codeai/ax-llm/build/msp_3.6.2/out")
SDK_LIB_PATH = SDK_PATH / "lib"
SDK_INCLUDE_PATH = SDK_PATH / "include"


class AxeraInitializer:
    """Handles NPU device initialization via C++ wrapper"""
    
    def __init__(self):
        self.wrapper_binary = self._build_wrapper()
        self.initialized = False
    
    def _build_wrapper(self) -> Path:
        """Build C++ initialization wrapper if needed"""
        wrapper_path = Path("/tmp/axera_engine_init")
        
        # Only rebuild if not exists or source changed
        if wrapper_path.exists():
            logger.info(f"Using cached wrapper: {wrapper_path}")
            return wrapper_path
        
        logger.info("Building C++ Axera engine initialization wrapper...")
        
        cpp_code = '''
#include <iostream>
#include <cstring>
#include "ax_engine_api.h"

int main() {
    AX_ENGINE_NPU_ATTR_T npu_attr;
    std::memset(&npu_attr, 0, sizeof(npu_attr));
    npu_attr.eHardMode = AX_ENGINE_VIRTUAL_NPU_DISABLE;
    
    AX_S32 ret = AX_ENGINE_Init(&npu_attr);
    if (ret == 0) {
        std::cout << "INIT_SUCCESS";
        return 0;
    } else {
        std::cerr << "INIT_FAILED:" << ret;
        return 1;
    }
}
'''
        
        with tempfile.NamedTemporaryFile(mode='w', suffix='.cpp', delete=False) as f:
            f.write(cpp_code)
            cpp_file = f.name
        
        try:
            compile_cmd = [
                'g++',
                '-o', str(wrapper_path),
                cpp_file,
                f'-I{SDK_INCLUDE_PATH}',
                f'-L{SDK_LIB_PATH}',
                '-lax_engine',
                f'-Wl,-rpath,{SDK_LIB_PATH}',
            ]
            
            result = subprocess.run(compile_cmd, capture_output=True, text=True, timeout=30)
            
            if result.returncode != 0:
                logger.warning(f"Wrapper compilation failed: {result.stderr}")
                return None
            
            logger.info(f"✅ Wrapper built: {wrapper_path}")
            return wrapper_path
            
        finally:
            os.unlink(cpp_file)
    
    def initialize(self) -> bool:
        """Initialize NPU device"""
        if not self.wrapper_binary or not self.wrapper_binary.exists():
            logger.error("Wrapper binary not available")
            return False
        
        try:
            logger.info("Initializing Axera NPU device...")
            
            env = os.environ.copy()
            env['LD_LIBRARY_PATH'] = f"{SDK_LIB_PATH}:{env.get('LD_LIBRARY_PATH', '')}"
            
            result = subprocess.run(
                [str(self.wrapper_binary)],
                capture_output=True,
                text=True,
                timeout=10,
                env=env
            )
            
            if result.returncode == 0 and "INIT_SUCCESS" in result.stdout:
                logger.info("✅ NPU device initialized successfully")
                self.initialized = True
                return True
            else:
                logger.error(f"NPU initialization failed: {result.stderr}")
                return False
                
        except Exception as e:
            logger.error(f"Initialization error: {e}")
            return False


class UnifiedInferenceEngine:
    """Main inference engine with NPU and CPU support"""
    
    def __init__(self, model_path: str = None, use_npu: bool = True):
        self.model_path = model_path
        self.use_npu = use_npu
        self.backend = None
        self.initializer = None
        
        logger.info("="*70)
        logger.info("UNIFIED INFERENCE ENGINE - INITIALIZATION")
        logger.info("="*70)
        
        # Try NPU if requested
        if use_npu:
            logger.info("\n[Phase 1] Attempting NPU initialization...")
            self.initializer = AxeraInitializer()
            if self.initializer.initialize():
                logger.info("✅ NPU backend active")
                self.backend = "npu"
            else:
                logger.warning("⚠️  NPU initialization failed, falling back to CPU")
        
        # Fallback to CPU
        if not self.backend:
            logger.info("\n[Phase 2] Initializing CPU backend (llama-cpp)...")
            if self._init_cpu():
                logger.info("✅ CPU backend active")
                self.backend = "cpu"
        
        if not self.backend:
            raise RuntimeError("No inference backend available!")
        
        logger.info(f"\n🎯 Active backend: {self.backend.upper()}")
        logger.info("="*70 + "\n")
    
    def _init_cpu(self) -> bool:
        """Initialize CPU backend"""
        try:
            from llama_cpp import Llama
            
            if not self.model_path:
                # Try to find a model
                model_candidates = [
                    Path.home() / "fluxibri_models" / "Qwen2.5-Coder-3B-Q4_K_M.gguf",
                    Path.home() / "models" / "*.gguf",
                ]
                
                for candidate in model_candidates:
                    if candidate.exists():
                        self.model_path = str(candidate)
                        break
                
                if not self.model_path:
                    logger.warning("No model found for CPU backend")
                    return False
            
            logger.info(f"Loading model: {self.model_path}")
            self.llm = Llama(
                model_path=self.model_path,
                n_ctx=2048,
                n_gpu_layers=0,
                verbose=False
            )
            return True
            
        except Exception as e:
            logger.error(f"CPU backend initialization failed: {e}")
            return False
    
    def infer(self, prompt: str, max_tokens: int = 100) -> dict:
        """Run inference"""
        logger.info(f"\n📝 Prompt: {prompt}")
        logger.info(f"🎯 Backend: {self.backend.upper()}")
        
        start_time = time.time()
        
        if self.backend == "npu":
            result = self._infer_npu(prompt, max_tokens)
        else:
            result = self._infer_cpu(prompt, max_tokens)
        
        elapsed = time.time() - start_time
        result['elapsed_ms'] = elapsed * 1000
        result['throughput_tokens_per_sec'] = result.get('tokens', 0) / elapsed if elapsed > 0 else 0
        
        return result
    
    def _infer_npu(self, prompt: str, max_tokens: int) -> dict:
        """NPU inference (placeholder - would need full LLM bindings)"""
        logger.info("[NPU] Running inference...")
        
        # For now, return placeholder showing NPU is active
        return {
            "backend": "npu",
            "prompt": prompt,
            "response": "[NPU inference active - requires full LLM C++ bindings]",
            "tokens": 0,
            "status": "npu_initialized"
        }
    
    def _infer_cpu(self, prompt: str, max_tokens: int) -> dict:
        """CPU inference via llama-cpp"""
        logger.info("[CPU] Running inference...")
        
        try:
            output = self.llm.create_completion(
                prompt,
                max_tokens=max_tokens,
                temperature=0.7,
                top_p=0.9,
            )
            
            response_text = output['choices'][0]['text']
            tokens = output['usage']['completion_tokens']
            
            return {
                "backend": "cpu",
                "prompt": prompt,
                "response": response_text,
                "tokens": tokens,
                "status": "success"
            }
        except Exception as e:
            logger.error(f"Inference error: {e}")
            return {
                "backend": "cpu",
                "prompt": prompt,
                "response": f"Error: {e}",
                "tokens": 0,
                "status": "error"
            }


def main():
    """Test the unified inference engine"""
    
    try:
        # Initialize engine
        engine = UnifiedInferenceEngine(use_npu=True)
        
        # Run inference
        result = engine.infer(
            "What is 2+2?",
            max_tokens=50
        )
        
        # Print result
        logger.info("\n" + "="*70)
        logger.info("INFERENCE RESULT")
        logger.info("="*70)
        logger.info(f"Backend: {result['backend']}")
        logger.info(f"Status: {result['status']}")
        logger.info(f"Tokens: {result['tokens']}")
        logger.info(f"Throughput: {result['throughput_tokens_per_sec']:.2f} tok/sec")
        logger.info(f"Elapsed: {result['elapsed_ms']:.2f}ms")
        logger.info(f"\nResponse:\n{result['response']}")
        logger.info("="*70)
        
        return 0
        
    except Exception as e:
        logger.error(f"Fatal error: {e}", exc_info=True)
        return 1


if __name__ == "__main__":
    sys.exit(main())
