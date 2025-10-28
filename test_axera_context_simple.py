#!/usr/bin/env python3
"""
IMPROVED: Axera Context Binding - Simpler Approach

Instead of manually listing devices, use the Axera Runtime API
to get or create a default context.
"""

import ctypes
import logging
from pathlib import Path

logger = logging.getLogger(__name__)


def bind_axera_default_context() -> bool:
    """
    Bind default Axera device context to current thread.
    
    This is the simplest approach - use axclrtGetDefaultContext
    which automatically handles device selection.
    """
    
    try:
        lib_path = Path("/usr/lib/axcl/libaxcl_npu.so.1.0")
        if not lib_path.exists():
            logger.error(f"Axera library not found: {lib_path}")
            return False
        
        # Load library
        lib = ctypes.CDLL(str(lib_path), mode=ctypes.RTLD_GLOBAL)
        logger.info(f"✅ Loaded Axera library")
        
        # Define axclrtGetDefaultContext
        # Signature: axclError axclrtGetDefaultContext(axclrtContext *context, int32_t deviceId);
        axclrtGetDefaultContext = lib.axclrtGetDefaultContext
        axclrtGetDefaultContext.argtypes = [ctypes.POINTER(ctypes.c_void_p), ctypes.c_int32]
        axclrtGetDefaultContext.restype = ctypes.c_int32
        
        # Get default context for device 0
        context = ctypes.c_void_p()
        ret = axclrtGetDefaultContext(ctypes.byref(context), 0)
        
        if ret != 0:
            logger.warning(f"axclrtGetDefaultContext returned error code: {ret}")
            # Error code -2144337276 means no context available via this path
            # This is expected - we'll try SetCurrentContext anyway
        
        if context.value:
            logger.info(f"✅ Got default context: {context.value}")
            
            # Set as current context
            axclrtSetCurrentContext = lib.axclrtSetCurrentContext
            axclrtSetCurrentContext.argtypes = [ctypes.c_void_p]
            axclrtSetCurrentContext.restype = ctypes.c_int32
            
            ret = axclrtSetCurrentContext(context)
            if ret != 0:
                logger.warning(f"axclrtSetCurrentContext returned: {ret}")
            else:
                logger.info("✅ Set default context as current")
                return True
        
        # Alternative: Try direct SetDevice
        logger.info("Trying axclrtSetDevice as alternative...")
        axclrtSetDevice = lib.axclrtSetDevice
        axclrtSetDevice.argtypes = [ctypes.c_int32]
        axclrtSetDevice.restype = ctypes.c_int32
        
        ret = axclrtSetDevice(0)
        if ret != 0:
            logger.warning(f"axclrtSetDevice(0) returned: {ret}")
        else:
            logger.info("✅ Set device 0 as current")
            return True
        
        return False
    
    except Exception as e:
        logger.error(f"Exception during context binding: {e}")
        import traceback
        traceback.print_exc()
        return False


if __name__ == "__main__":
    logging.basicConfig(
        level=logging.INFO,
        format='%(asctime)s [%(levelname)s] %(message)s'
    )
    
    success = bind_axera_default_context()
    exit(0 if success else 1)
