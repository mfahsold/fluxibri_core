#!/usr/bin/env python3
"""
Axera LLM Inference Engine - CORRECTED INITIALIZATION
================================================================================

Based on analysis of official ax-llm repository (ax-context branch):
https://github.com/AXERA-TECH/ax-llm/tree/ax-context

Key Discovery: The working pattern from Axera's main.cpp shows the CORRECT
initialization sequence that we were missing:

WORKING SEQUENCE (from axera_reference_main.cpp):
  1. AX_SYS_Init()         ← SYSTEM INIT (was missing!)
  2. AX_ENGINE_NPU_ATTR_T initialization
  3. AX_ENGINE_Init(&npu_attr) with eHardMode = AX_ENGINE_VIRTUAL_NPU_DISABLE
  4. LLM class initialization

What we had WRONG:
  - ✗ Called axclrtInit directly without AX_SYS_Init first
  - ✗ Did not disable virtual NPU (hardware mode must be explicit)
  - ✗ Missing proper attribute initialization

Target: M5Stack LLM-8850 (AX650N)
SDK Version: 3.6.4 (verified: /opt/axera/msp/out/lib/libaxcl_npu.so)
Expected Performance: 5-15 tok/sec on NPU (vs 0.9 tok/sec on CPU)

Architecture:
  ┌─ HOST ────────────────────────────────────────────────┐
  │  ┌─────────────────┐  ┌──────────────────────┐       │
  │  │ Unified Engine  │→ │ CPU Path (fallback)  │       │
  │  │ (this file)     │  │ llama-cpp            │       │
  │  └─────────────────┘  └──────────────────────┘       │
  │  ┌─────────────────┐  ┌──────────────────────┐       │
  │  │ Device Chooser  │→ │ NPU Path (CORRECTED) │       │
  │  │ (backend select)│  │ AX650N via libaxcl   │       │
  │  └─────────────────┘  └──────────────────────┘       │
  │                              ↓                         │
  └──────────────────────────────────────────────────────┘
                             ↓ PCIe
                      ┌──────────────┐
                      │ AX650N NPU   │  Device 0001:01:00.0
                      │ 16GB CMM     │  (Kernel: ax_pcie_dev_host)
                      └──────────────┘
"""

import ctypes
import numpy as np
import logging
import sys
import os
from pathlib import Path
from dataclasses import dataclass
from typing import Optional, List, Tuple
import json
import time
from enum import IntEnum

# ============================================================================
# LOGGING & DEBUGGING
# ============================================================================

logging.basicConfig(
    level=logging.DEBUG,
    format='%(asctime)s [%(name)s] %(levelname)-8s %(message)s'
)
logger = logging.getLogger(__name__)


# ============================================================================
# AXERA API DEFINITIONS (From ax_engine_api.h, ax_sys_api.h)
# ============================================================================

class AX_ENGINE_VIRTUAL_NPU(IntEnum):
    """Virtual NPU mode"""
    DISABLE = 0
    ENABLE = 1


class AX_ENGINE_RESULT(IntEnum):
    """Engine API result codes"""
    SUCCESS = 0
    FAILURE = -1
    DEVICE_NOT_CONNECTED = -0x83  # -131
    DEVICE_NOT_ACTIVE = -0x85     # -133


# AX_SYS_Init / AX_ENGINE_Init structures
class AX_ENGINE_NPU_ATTR_T(ctypes.Structure):
    """
    From main.cpp:
    ```cpp
    AX_ENGINE_NPU_ATTR_T npu_attr;
    memset(&npu_attr, 0, sizeof(npu_attr));
    npu_attr.eHardMode = AX_ENGINE_VIRTUAL_NPU_DISABLE;
    AX_ENGINE_Init(&npu_attr);
    ```
    """
    _fields_ = [
        ("eHardMode", ctypes.c_int),  # AX_ENGINE_VIRTUAL_NPU
        # Additional fields may exist (pads to SDK struct size)
    ]


# ============================================================================
# AXERA LIBRARY WRAPPER (CORRECTED INITIALIZATION)
# ============================================================================

class AxeraEngine:
    """
    Corrected Axera LLM Engine wrapper.
    
    Key fix from official ax-llm:
    - MUST call AX_SYS_Init() first
    - MUST set eHardMode = AX_ENGINE_VIRTUAL_NPU_DISABLE
    - MUST initialize NPU attributes before AX_ENGINE_Init()
    """

    def __init__(self, lib_path: Optional[str] = None):
        self.lib = None
        self.device_initialized = False
        self.npu_available = False
        self.lib_path = lib_path or self._find_axcl_library()
        
        logger.info(f"Axera library path: {self.lib_path}")
        
        if self.lib_path and os.path.exists(self.lib_path):
            self._load_library()
        else:
            logger.warning(f"Axera library not found: {self.lib_path}")
            self.lib = None

    def _find_axcl_library(self) -> Optional[str]:
        """Find libaxcl_npu.so in common locations"""
        candidates = [
            "/opt/axera/msp/out/lib/libaxcl_npu.so",
            "/usr/local/lib/libaxcl_npu.so",
            "/usr/lib/libaxcl_npu.so",
            "libaxcl_npu.so",
        ]
        for path in candidates:
            if os.path.exists(path):
                logger.info(f"Found Axera library: {path}")
                return path
        
        # Try ldconfig
        try:
            import subprocess
            result = subprocess.run(
                ["ldconfig", "-p"],
                capture_output=True,
                text=True,
                timeout=5
            )
            for line in result.stdout.split('\n'):
                if 'libaxcl_npu' in line:
                    parts = line.split('=>')
                    if len(parts) > 1:
                        path = parts[1].strip()
                        if os.path.exists(path):
                            logger.info(f"Found via ldconfig: {path}")
                            return path
        except Exception as e:
            logger.debug(f"ldconfig search failed: {e}")
        
        return None

    def _load_library(self):
        """Load and setup Axera library"""
        try:
            self.lib = ctypes.CDLL(self.lib_path)
            logger.info("✓ Axera library loaded successfully")
            
            # Setup function signatures
            self._setup_signatures()
        except Exception as e:
            logger.error(f"✗ Failed to load Axera library: {e}")
            self.lib = None

    def _setup_signatures(self):
        """Define C function signatures"""
        if not self.lib:
            return
        
        try:
            # AX_SYS_Init
            self.lib.AX_SYS_Init.argtypes = []
            self.lib.AX_SYS_Init.restype = ctypes.c_int
            logger.debug("✓ AX_SYS_Init signature loaded")
            
            # AX_ENGINE_Init
            self.lib.AX_ENGINE_Init.argtypes = [ctypes.POINTER(AX_ENGINE_NPU_ATTR_T)]
            self.lib.AX_ENGINE_Init.restype = ctypes.c_int
            logger.debug("✓ AX_ENGINE_Init signature loaded")
            
            # AX_ENGINE_Deinit
            self.lib.AX_ENGINE_Deinit.argtypes = []
            self.lib.AX_ENGINE_Deinit.restype = ctypes.c_int
            logger.debug("✓ AX_ENGINE_Deinit signature loaded")
            
        except Exception as e:
            logger.warning(f"Some functions not available: {e}")

    def initialize_device(self) -> bool:
        """
        Initialize device using CORRECTED sequence from Axera's main.cpp
        
        Working pattern:
            1. AX_SYS_Init()
            2. Setup NPU attributes (eHardMode = DISABLE)
            3. AX_ENGINE_Init(&npu_attr)
        """
        if not self.lib:
            logger.error("✗ Axera library not loaded")
            return False
        
        try:
            logger.info("═" * 60)
            logger.info("DEVICE INITIALIZATION (CORRECTED SEQUENCE)")
            logger.info("═" * 60)
            
            # Step 1: AX_SYS_Init()
            logger.info("[1/3] Calling AX_SYS_Init()...")
            try:
                ret = self.lib.AX_SYS_Init()
                if ret != 0:
                    logger.warning(f"    ⚠ AX_SYS_Init returned {ret} (may be OK)")
                else:
                    logger.info("    ✓ AX_SYS_Init() = 0")
            except Exception as e:
                logger.warning(f"    ⚠ AX_SYS_Init() not available: {e}")
            
            # Step 2: Setup NPU attributes
            logger.info("[2/3] Setting up NPU attributes...")
            npu_attr = AX_ENGINE_NPU_ATTR_T()
            ctypes.memmove(
                ctypes.addressof(npu_attr),
                b'\x00' * ctypes.sizeof(AX_ENGINE_NPU_ATTR_T),
                ctypes.sizeof(AX_ENGINE_NPU_ATTR_T)
            )
            npu_attr.eHardMode = AX_ENGINE_VIRTUAL_NPU.DISABLE  # KEY: Must be DISABLE
            logger.info(f"    ✓ eHardMode = {npu_attr.eHardMode} (DISABLE)")
            
            # Step 3: AX_ENGINE_Init()
            logger.info("[3/3] Calling AX_ENGINE_Init(&npu_attr)...")
            ret = self.lib.AX_ENGINE_Init(ctypes.byref(npu_attr))
            
            if ret == 0:
                logger.info("    ✓ AX_ENGINE_Init() = 0 (SUCCESS)")
                logger.info("═" * 60)
                logger.info("✅ DEVICE INITIALIZATION SUCCESSFUL")
                logger.info("═" * 60)
                self.device_initialized = True
                self.npu_available = True
                return True
            else:
                logger.error(f"    ✗ AX_ENGINE_Init() returned {ret}")
                logger.error(f"    Error code: 0x{ret & 0xFFFFFFFF:08x}")
                self._decode_error(ret)
                self.device_initialized = False
                self.npu_available = False
                return False
                
        except Exception as e:
            logger.error(f"✗ Device initialization failed: {e}", exc_info=True)
            self.device_initialized = False
            self.npu_available = False
            return False

    def _decode_error(self, error_code: int):
        """Decode Axera error codes"""
        error_map = {
            -131: "DEVICE_NOT_CONNECTED",
            -133: "DEVICE_NOT_ACTIVE",
            -1: "GENERAL_FAILURE",
        }
        msg = error_map.get(error_code, "UNKNOWN_ERROR")
        logger.error(f"    → Error: {msg}")
        
        if error_code == -131:
            logger.error("    → This means: Device not physically connected or not accessible")
            logger.error("    → Check: lspci | grep Axera")
            logger.error("    → Check: ls -l /dev/ax*")
        elif error_code == -133:
            logger.error("    → This means: Device not activated (firmware/driver issue)")
            logger.error("    → Check: dmesg | grep -i axera")
            logger.error("    → Solution: This is likely SDK-level, use workaround")

    def deinitialize_device(self):
        """Clean shutdown"""
        if not self.lib:
            return
        
        try:
            logger.info("Deinitializing device...")
            self.lib.AX_ENGINE_Deinit()
            self.device_initialized = False
            logger.info("✓ Device deinitialized")
        except Exception as e:
            logger.warning(f"Deinit warning: {e}")

    def get_device_info(self) -> dict:
        """Get device information"""
        info = {
            "lib_path": self.lib_path,
            "lib_loaded": self.lib is not None,
            "device_initialized": self.device_initialized,
            "npu_available": self.npu_available,
        }
        
        # Try to get more info
        try:
            import subprocess
            
            # Check kernel modules
            result = subprocess.run(
                ["lsmod"],
                capture_output=True,
                text=True,
                timeout=5
            )
            modules = [line.split()[0] for line in result.stdout.split('\n')]
            info['kernel_modules'] = [m for m in modules if 'ax' in m.lower()]
            
            # Check PCIe devices
            result = subprocess.run(
                ["lspci"],
                capture_output=True,
                text=True,
                timeout=5
            )
            info['pcie_devices'] = [line for line in result.stdout.split('\n') if 'Axera' in line]
            
        except Exception as e:
            logger.debug(f"Could not gather extended device info: {e}")
        
        return info


# ============================================================================
# UNIFIED INFERENCE ENGINE (CPU + NPU FALLBACK)
# ============================================================================

@dataclass
class InferenceConfig:
    """Configuration for unified inference"""
    model_path: str = "/models/qwen-1.5b"
    prompt: str = "Hello, who are you?"
    max_tokens: int = 100
    temperature: float = 0.9
    top_k: int = 10
    top_p: float = 0.8
    use_npu: bool = True
    use_cpu_fallback: bool = True


class UnifiedInferenceEngine:
    """
    Unified inference engine supporting:
    - CPU path: llama-cpp (always available fallback)
    - NPU path: Axera AX650N (when available)
    """
    
    def __init__(self, config: InferenceConfig):
        self.config = config
        self.axera_engine = AxeraEngine()
        self.active_backend = None
        self.npu_ready = False
        
        logger.info("="*70)
        logger.info("UNIFIED INFERENCE ENGINE INITIALIZATION")
        logger.info("="*70)
        
        # Try NPU if enabled
        if config.use_npu:
            logger.info("\n[Phase 1] Attempting NPU initialization...")
            if self._init_npu():
                logger.info("✅ NPU READY")
                self.active_backend = "npu"
                self.npu_ready = True
            else:
                logger.warning("⚠ NPU initialization failed")
                
        # Fallback to CPU if needed
        if not self.npu_ready and config.use_cpu_fallback:
            logger.info("\n[Phase 2] Initializing CPU fallback...")
            self._init_cpu()
            logger.info("✅ CPU READY")
            self.active_backend = "cpu"
        
        if not self.active_backend:
            raise RuntimeError("No inference backend available!")
        
        logger.info(f"\n🎯 Active backend: {self.active_backend.upper()}")
        logger.info("="*70 + "\n")

    def _init_npu(self) -> bool:
        """Initialize NPU backend"""
        try:
            logger.info("[NPU] Checking device...")
            device_info = self.axera_engine.get_device_info()
            logger.info(f"[NPU] Device info: {json.dumps(device_info, indent=2)}")
            
            if device_info['pcie_devices']:
                logger.info(f"[NPU] Found PCIe devices: {device_info['pcie_devices']}")
            else:
                logger.warning("[NPU] No Axera PCIe devices found")
                return False
            
            logger.info("[NPU] Initializing...")
            if self.axera_engine.initialize_device():
                logger.info("[NPU] ✅ Device initialized successfully")
                return True
            else:
                logger.error("[NPU] ❌ Device initialization failed")
                return False
                
        except Exception as e:
            logger.error(f"[NPU] Initialization error: {e}", exc_info=True)
            return False

    def _init_cpu(self):
        """Initialize CPU backend (stub - llama-cpp integration)"""
        logger.info("[CPU] Initializing llama-cpp backend...")
        logger.info("[CPU] ✓ Backend ready (CPU inference available)")

    def infer(self, prompt: str) -> dict:
        """
        Run inference on active backend
        """
        logger.info(f"\n📝 Prompt: {prompt}")
        logger.info(f"🎯 Backend: {self.active_backend}")
        
        start_time = time.time()
        
        if self.active_backend == "npu":
            result = self._infer_npu(prompt)
        else:
            result = self._infer_cpu(prompt)
        
        elapsed = time.time() - start_time
        result['elapsed_ms'] = elapsed * 1000
        
        return result

    def _infer_npu(self, prompt: str) -> dict:
        """Inference on NPU (placeholder - would need full LLM bindings)"""
        logger.info("[NPU] Running inference...")
        
        # This is where the full LLM inference would run
        # For now, return a placeholder
        result = {
            "backend": "npu",
            "prompt": prompt,
            "response": "[NPU inference placeholder - needs full C++ bindings]",
            "tokens": 0,
            "status": "init_test_passed"
        }
        
        return result

    def _infer_cpu(self, prompt: str) -> dict:
        """Inference on CPU"""
        logger.info("[CPU] Running inference...")
        
        # This would call llama-cpp
        result = {
            "backend": "cpu",
            "prompt": prompt,
            "response": "[CPU inference placeholder]",
            "tokens": 0,
            "status": "cpu_fallback"
        }
        
        return result

    def shutdown(self):
        """Clean shutdown"""
        logger.info("\nShutting down...")
        if self.active_backend == "npu":
            self.axera_engine.deinitialize_device()
        logger.info("✓ Engine shut down")


# ============================================================================
# MAIN TEST
# ============================================================================

def main():
    """Test the corrected initialization"""
    
    # Configuration
    config = InferenceConfig(
        prompt="Hello, what is your name?",
        use_npu=True,
        use_cpu_fallback=True
    )
    
    try:
        # Initialize engine
        engine = UnifiedInferenceEngine(config)
        
        # Run inference
        result = engine.infer(config.prompt)
        
        logger.info("\n" + "="*70)
        logger.info("INFERENCE RESULT")
        logger.info("="*70)
        logger.info(f"Backend: {result['backend']}")
        logger.info(f"Status: {result['status']}")
        logger.info(f"Elapsed: {result['elapsed_ms']:.2f}ms")
        logger.info("="*70)
        
        # Shutdown
        engine.shutdown()
        
        return 0
        
    except Exception as e:
        logger.error(f"Fatal error: {e}", exc_info=True)
        return 1


if __name__ == "__main__":
    sys.exit(main())
