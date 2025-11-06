#!/usr/bin/env python3
"""
AXERA DEVICE ACTIVATION - CORRECT INITIALIZATION SEQUENCE

The KEY insight: The library exports BOTH old and new APIs:
- Old API: AXCL_ENGINE_Init, AXCL_ENGINE_CreateContext (must be called FIRST)
- New API: axclrtEngineInit, axclrtSetDevice, axclrtCreateContext

This script implements the CORRECT initialization order discovered from library analysis.
"""

import ctypes
import logging
from pathlib import Path

logging.basicConfig(level=logging.DEBUG, format='%(asctime)s [%(levelname)s] %(message)s')
logger = logging.getLogger(__name__)


class AxeraDeviceActivator:
    """Activate Axera device using correct initialization sequence."""
    
    def __init__(self):
        self.lib = None
        self.npu_kind = 0  # AXCL_VNPU_DISABLE
    
    def load_library(self) -> bool:
        """Load Axera library."""
        try:
            lib_path = Path("/usr/lib/axcl/libaxcl_npu.so.1.0")
            logger.info(f"Loading library from {lib_path}")
            self.lib = ctypes.CDLL(str(lib_path), mode=ctypes.RTLD_GLOBAL)
            logger.info(f"✅ Library loaded")
            return True
        except Exception as e:
            logger.error(f"Failed to load library: {e}")
            return False
    
    def axcl_engine_init(self) -> bool:
        """
        Call OLD API: AXCL_ENGINE_Init (MUST be first!)
        This initializes the Axera engine and prepares device for use.
        """
        logger.info("\n[STEP 1] Initialize Axera Engine (Old API)")
        
        try:
            func = self.lib.AXCL_ENGINE_Init
            func.argtypes = [ctypes.c_int32]  # NPU kind
            func.restype = ctypes.c_int32
            
            logger.debug(f"Calling AXCL_ENGINE_Init with npu_kind={self.npu_kind}")
            ret = func(self.npu_kind)
            logger.debug(f"AXCL_ENGINE_Init returned: {ret}")
            
            if ret != 0:
                logger.error(f"AXCL_ENGINE_Init failed with code {ret}")
                return False
            
            logger.info(f"✅ Engine initialized")
            return True
        except Exception as e:
            logger.error(f"Exception during engine init: {e}")
            import traceback
            traceback.print_exc()
            return False
    
    def axcl_engine_create_context(self, device_id: int = 0) -> bool:
        """
        Call OLD API: AXCL_ENGINE_CreateContext
        This creates context for the device after engine is initialized.
        """
        logger.info(f"\n[STEP 2] Create Engine Context (Device {device_id})")
        
        try:
            func = self.lib.AXCL_ENGINE_CreateContext
            func.argtypes = [ctypes.c_int32, ctypes.c_int32, ctypes.POINTER(ctypes.c_void_p)]
            func.restype = ctypes.c_int32
            
            context = ctypes.c_void_p()
            logger.debug(f"Calling AXCL_ENGINE_CreateContext for device {device_id}")
            ret = func(device_id, 0, ctypes.byref(context))
            logger.debug(f"AXCL_ENGINE_CreateContext returned: {ret}")
            
            if ret != 0:
                logger.error(f"AXCL_ENGINE_CreateContext failed with code {ret}")
                return False
            
            logger.info(f"✅ Context created: {context.value}")
            return True
        except Exception as e:
            logger.error(f"Exception during context creation: {e}")
            import traceback
            traceback.print_exc()
            return False
    
    def check_new_api(self) -> bool:
        """Try NEW API after old API initialization."""
        logger.info(f"\n[STEP 3] Check NEW API Availability")
        
        try:
            # Try to query device count using new API
            func = self.lib.axclrtGetDeviceCount
            func.argtypes = [ctypes.POINTER(ctypes.c_uint32)]
            func.restype = ctypes.c_int32
            
            count = ctypes.c_uint32()
            ret = func(ctypes.byref(count))
            
            logger.debug(f"axclrtGetDeviceCount returned: {ret}")
            logger.debug(f"Device count: {count.value}")
            
            if ret == 0 and count.value > 0:
                logger.info(f"✅ NEW API works! Found {count.value} devices")
                return True
            else:
                logger.warning(f"NEW API returned error: {ret}")
                return False
        except Exception as e:
            logger.error(f"Exception checking new API: {e}")
            return False
    
    def activate_device(self) -> bool:
        """Run complete device activation sequence."""
        logger.info("=" * 80)
        logger.info("AXERA DEVICE ACTIVATION SEQUENCE")
        logger.info("=" * 80)
        
        # Step 1: Load library
        if not self.load_library():
            return False
        
        # Step 2: Initialize Axera Engine (OLD API)
        if not self.axcl_engine_init():
            logger.error("Engine initialization failed")
            return False
        
        # Step 3: Create Context (OLD API)
        if not self.axcl_engine_create_context():
            logger.error("Context creation failed")
            return False
        
        # Step 4: Check if new API now works
        self.check_new_api()
        
        logger.info("\n" + "=" * 80)
        logger.info("✅ DEVICE ACTIVATION COMPLETE")
        logger.info("=" * 80)
        
        return True


if __name__ == "__main__":
    activator = AxeraDeviceActivator()
    success = activator.activate_device()
    
    exit(0 if success else 1)
