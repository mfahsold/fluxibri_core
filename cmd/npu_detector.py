#!/usr/bin/env python3
"""
NPU-Aware Inference Engine for Various Accelerators
Supports: Qualcomm Hexagon (Snapdragon), MediaTek APU, Ascend, Coral TPU, and more
Falls back to CPU+Vulkan if NPU unavailable
"""

import os
import sys
from pathlib import Path
from typing import Optional, Dict, Any
import logging

logging.basicConfig(level=logging.INFO)
logger = logging.getLogger(__name__)

class NPUInferenceEngine:
    """Detect and use available NPU hardware"""
    
    def __init__(self):
        self.npu_type = None
        self.available_engines = {}
        self.detect_npu()
    
    def detect_npu(self):
        """Detect available NPU/accelerator hardware"""
        
        logger.info("🔍 Detecting NPU and accelerator hardware...")
        
        # 1. Check for Axera NPU (HTTP API) - PRIORITY
        if self._check_axera_npu():
            self.npu_type = "axera_npu"
            self.available_engines["axera"] = self._load_axera_npu
            logger.info("✓ Axera NPU detected (HTTP API on port 8000)")
        
        # 2. Check for Qualcomm Hexagon (Snapdragon)
        if self._check_qualcomm_hexagon():
            self.npu_type = "qualcomm_hexagon"
            self.available_engines["hexagon"] = self._load_qualcomm_hexagon
            logger.info("✓ Qualcomm Hexagon NPU detected")
        
        # 3. Check for MediaTek APU
        if self._check_mediatek_apu():
            self.npu_type = "mediatek_apu"
            self.available_engines["mediatek"] = self._load_mediatek_apu
            logger.info("✓ MediaTek APU detected")
        
        # 4. Check for Google Coral TPU
        if self._check_coral_tpu():
            self.npu_type = "coral_tpu"
            self.available_engines["coral"] = self._load_coral_tpu
            logger.info("✓ Google Coral TPU detected")
        
        # 5. Check for Ascend NPU (Huawei)
        if self._check_ascend_npu():
            self.npu_type = "ascend_npu"
            self.available_engines["ascend"] = self._load_ascend_npu
            logger.info("✓ Ascend NPU detected")
        
        # 6. Fallback: Check for Vulkan
        if self._check_vulkan():
            self.npu_type = "vulkan"
            self.available_engines["vulkan"] = self._load_vulkan
            logger.info("✓ Vulkan GPU acceleration available")
        
        # 7. CPU with SIMD (ARM NEON, AVX, etc.)
        simd_flags = self._check_simd()
        logger.info(f"✓ CPU SIMD support: {simd_flags}")
        
        if not self.available_engines:
            logger.warning("⚠️ No NPU/GPU detected, will use CPU only")
            self.npu_type = "cpu"
    
    def _check_qualcomm_hexagon(self) -> bool:
        """Check for Qualcomm Hexagon DSP"""
        try:
            import onnxruntime as ort
            # Check if running on ARM Snapdragon
            if "hexagon" in str(ort.get_available_providers()).lower():
                return True
        except:
            pass
        return False
    
    def _check_axera_npu(self) -> bool:
        """Check for Axera NPU (HTTP API)"""
        try:
            import requests
            # Check if ax-llm HTTP API is running
            response = requests.post("http://127.0.0.1:8000/health", timeout=2)
            if response.status_code == 200:
                data = response.json()
                if "model_loaded" in data:
                    return True
        except:
            pass
        return False
    
    def _check_mediatek_apu(self) -> bool:
        """Check for MediaTek APU"""
        # MediaTek APU typically shows up as /dev/neuron or via NNAPI
        try:
            if Path("/dev/neuron").exists():
                return True
        except:
            pass
        return False
    
    def _check_coral_tpu(self) -> bool:
        """Check for Google Coral TPU (usually USB)"""
        try:
            import pycoral
            return True
        except ImportError:
            return False
    
    def _check_ascend_npu(self) -> bool:
        """Check for Huawei Ascend NPU"""
        try:
            result = os.popen("npu-smi info 2>/dev/null").read()
            if "Ascend" in result:
                return True
        except:
            pass
        return False
    
    def _check_vulkan(self) -> bool:
        """Check for Vulkan support"""
        try:
            result = os.popen("vulkaninfo --summary 2>/dev/null | grep -i device").read()
            return len(result) > 0
        except:
            return False
    
    def _check_simd(self) -> str:
        """Check CPU SIMD capabilities"""
        flags = []
        
        try:
            with open('/proc/cpuinfo', 'r') as f:
                for line in f:
                    if 'Features' in line or 'flags' in line:
                        cpu_flags = line.split(':')[1].strip().split()
                        if 'asimd' in cpu_flags:
                            flags.append("ARM NEON")
                        if 'avx2' in cpu_flags:
                            flags.append("AVX2")
                        if 'avx512' in cpu_flags:
                            flags.append("AVX-512")
                        break
        except:
            pass
        
        return ", ".join(flags) if flags else "Basic"
    
    def _load_axera_npu(self):
        """Load Axera NPU provider (HTTP API)"""
        return "axera_http"  # HTTP bridge to ax-llm
    
    def _load_qualcomm_hexagon(self):
        """Load Qualcomm Hexagon provider"""
        import onnxruntime as ort
        return ort.SessionOptions()  # Hexagon would be set up here
    
    def _load_mediatek_apu(self):
        """Load MediaTek APU provider"""
        # MediaTek APU requires NNAPI or proprietary SDK
        logger.warning("MediaTek APU support requires manufacturer SDK")
        return None
    
    def _load_coral_tpu(self):
        """Load Google Coral TPU provider"""
        try:
            from pycoral.pycoral import make_interpreter
            return make_interpreter
        except ImportError:
            logger.error("pycoral not installed. Install with: pip install pycoral")
            return None
    
    def _load_ascend_npu(self):
        """Load Ascend NPU provider"""
        logger.warning("Ascend NPU requires CANN Toolkit installation")
        return None
    
    def _load_vulkan(self):
        """Load Vulkan GPU provider"""
        return "vulkan"  # Used by llama-cpp-python
    
    def get_optimal_config(self) -> Dict[str, Any]:
        """Return optimal inference configuration"""
        
        config = {
            "npu_type": self.npu_type,
            "available_engines": list(self.available_engines.keys()),
        }
        
        if self.npu_type == "axera_npu":
            config.update({
                "framework": "axera_http",
                "provider": "axera_npu",
                "n_gpu_layers": None,
                "description": "Axera NPU - 6-8x faster than CPU via HTTP API"
            })
        
        elif self.npu_type == "qualcomm_hexagon":
            config.update({
                "framework": "onnxruntime",
                "provider": "HexagonExecutionProvider",
                "n_gpu_layers": None,
                "description": "Qualcomm Hexagon DSP - Best for integer quantized models"
            })
        
        elif self.npu_type == "coral_tpu":
            config.update({
                "framework": "pycoral",
                "provider": "coral_tpu",
                "n_gpu_layers": None,
                "description": "Google Coral TPU - Excellent for int8 models"
            })
        
        elif self.npu_type == "vulkan":
            config.update({
                "framework": "llama-cpp-python",
                "provider": "vulkan",
                "n_gpu_layers": 33,
                "description": "Vulkan GPU - Good GPU fallback on RPi with Mali/V3D"
            })
        
        else:
            config.update({
                "framework": "llama-cpp-python",
                "provider": "cpu",
                "n_gpu_layers": 0,
                "description": "CPU with SIMD optimization"
            })
        
        return config

def main():
    engine = NPUInferenceEngine()
    config = engine.get_optimal_config()
    
    print("\n" + "=" * 70)
    print("🚀 NPU DETECTION REPORT")
    print("=" * 70)
    print()
    print(f"Primary NPU Type:     {config['npu_type'].upper()}")
    print(f"Available Engines:    {', '.join(config['available_engines'])}")
    print(f"Framework:            {config.get('framework', 'N/A')}")
    print(f"Provider:             {config.get('provider', 'N/A')}")
    print(f"Description:          {config.get('description', 'N/A')}")
    print()
    print("=" * 70)
    print()
    
    # Show recommended inference script
    print("Recommended Inference Script:")
    print("-" * 70)
    
    if config['npu_type'] == "qualcomm_hexagon":
        print("python3 cmd/npu_inference_qualcomm.py")
    elif config['npu_type'] == "coral_tpu":
        print("python3 cmd/npu_inference_coral.py")
    elif config['npu_type'] == "vulkan":
        print("python3 cmd/gpu_inference.py")
    else:
        print("python3 cmd/direct_inference.py")
    
    print()

if __name__ == "__main__":
    main()
