#!/usr/bin/env python3
"""
AXERA NPU ACTIVATION DIAGNOSTICS & LOGGING

Enhanced debugging to understand:
1. Device enumeration and connectivity
2. Device activation status
3. Runtime engine initialization sequence
4. Context binding flow
5. Error codes and their meanings

Based on Axera SDK header analysis:
- axcl_rt_device.h: Device error codes (0x80-0x88)
- axcl_rt_context.h: Context error codes (0x81-0x84)
- axcl_rt_engine.h: Engine initialization sequence
"""

import ctypes
import logging
from pathlib import Path
from typing import Dict, Tuple
import sys

# Setup detailed logging
logging.basicConfig(
    level=logging.DEBUG,
    format='%(asctime)s [%(levelname)-8s] [%(name)-20s] %(message)s'
)
logger = logging.getLogger(__name__)


# ============================================================================
# AXERA ERROR CODE DEFINITIONS (from SDK headers)
# ============================================================================

AXERA_ERRORS = {
    # Device errors (0x80-0x88)
    0xA0800080: ("DEVICE_QUERY_DEVICE", "Failed to query device"),
    0xA0800081: ("DEVICE_NO_CONNECT", "Device not connected"),
    0xA0800082: ("DEVICE_PROBE", "Failed to probe device"),
    0xA0800083: ("DEVICE_NOT_ACTIVE", "Device not activated"),
    0xA0800084: ("DEVICE_INVALID_ID", "Invalid device ID"),
    0xA0800085: ("DEVICE_NO_ACTIVE_DEVICE", "No active device found"),
    0xA0800086: ("DEVICE_PORT_ALLOCATE", "Failed to allocate port"),
    0xA0800087: ("DEVICE_REBOOT", "Device reboot error"),
    0xA0800088: ("DEVICE_PORT_DESTROY", "Failed to destroy port"),
    
    # Context errors (0x81-0x84)
    0xA0810081: ("CONTEXT_CREATE", "Failed to create context"),
    0xA0810082: ("CONTEXT_DESTROY", "Failed to destroy context"),
    0xA0810083: ("CONTEXT_BIND_THREAD", "Failed to bind context to thread"),
    0xA0810084: ("CONTEXT_NO_BIND_CONTEXT", "No context bound"),
    
    # Engine errors
    0: ("SUCCESS", "Operation successful"),
}

# Map signed error codes to descriptions
SIGNED_ERROR_MAP = {
    -2144337276: "AXCL_ERR_CONTEXT_BIND_THREAD (0x83) - Failed to bind context to thread",
    -2144337275: "AXCL_ERR_CONTEXT_NO_BIND_CONTEXT (0x84) - No context bound",
    -2144337533: "AXCL_ERR_CONTEXT_NO_BIND_CONTEXT variant",
    -2144337532: "AXCL_ERR_DEVICE_NOT_ACTIVE (0x83) - Device not activated",
}


class AxeraDiagnosticsLogger:
    """Comprehensive Axera NPU diagnostics with detailed logging."""
    
    def __init__(self):
        self.lib = None
        self.logger = logging.getLogger("AxeraDiagnostics")
        self.diagnostics = {}
    
    def log_header(self, title: str):
        """Log a formatted header."""
        self.logger.info("=" * 100)
        self.logger.info(f"  {title}")
        self.logger.info("=" * 100)
    
    def log_step(self, step: int, description: str):
        """Log a numbered step."""
        self.logger.info(f"\n[STEP {step}] {description}")
    
    def decode_error(self, error_code: int) -> str:
        """Decode Axera error code to human-readable format."""
        if error_code in SIGNED_ERROR_MAP:
            return SIGNED_ERROR_MAP[error_code]
        
        if error_code in AXERA_ERRORS:
            name, desc = AXERA_ERRORS[error_code]
            return f"{name}: {desc}"
        
        # Try to decode as negative value
        if error_code < 0:
            unsigned = ctypes.c_uint32(error_code).value
            if unsigned in AXERA_ERRORS:
                name, desc = AXERA_ERRORS[unsigned]
                return f"{name}: {desc}"
        
        return f"Unknown error code: {error_code} (0x{error_code:08x})"
    
    def load_library(self) -> bool:
        """Load Axera library with detailed logging."""
        
        self.log_step(1, "Load Axera Library")
        
        lib_path = Path("/usr/lib/axcl/libaxcl_npu.so.1.0")
        self.logger.debug(f"Library path: {lib_path}")
        self.logger.debug(f"Exists: {lib_path.exists()}")
        
        if not lib_path.exists():
            self.logger.error(f"Library not found: {lib_path}")
            self.diagnostics['library_load'] = 'FAILED'
            return False
        
        try:
            self.lib = ctypes.CDLL(str(lib_path), mode=ctypes.RTLD_GLOBAL)
            self.logger.info(f"✅ Library loaded successfully")
            self.diagnostics['library_load'] = 'SUCCESS'
            return True
        except Exception as e:
            self.logger.error(f"Failed to load library: {e}")
            self.diagnostics['library_load'] = f'FAILED: {e}'
            return False
    
    def check_device_count(self) -> Tuple[bool, int]:
        """Query device count."""
        
        self.log_step(2, "Query Device Count")
        
        try:
            axclrtGetDeviceCount = self.lib.axclrtGetDeviceCount
            axclrtGetDeviceCount.argtypes = [ctypes.POINTER(ctypes.c_uint32)]
            axclrtGetDeviceCount.restype = ctypes.c_int32
            
            count = ctypes.c_uint32()
            ret = axclrtGetDeviceCount(ctypes.byref(count))
            
            self.logger.debug(f"axclrtGetDeviceCount returned: {ret} (0x{ret:08x})")
            self.logger.debug(f"Device count: {count.value}")
            
            if ret != 0:
                error_desc = self.decode_error(ret)
                self.logger.warning(f"Device count query failed: {error_desc}")
                self.diagnostics['device_count'] = f'FAILED: {error_desc}'
                return False, 0
            
            if count.value > 0:
                self.logger.info(f"✅ Found {count.value} device(s)")
                self.diagnostics['device_count'] = count.value
                return True, count.value
            else:
                self.logger.warning(f"No devices found (count=0)")
                self.diagnostics['device_count'] = 0
                return False, 0
        
        except Exception as e:
            self.logger.error(f"Exception during device count: {e}")
            self.diagnostics['device_count'] = f'EXCEPTION: {e}'
            return False, 0
    
    def get_device_properties(self, device_id: int = 0) -> bool:
        """Get device properties."""
        
        self.log_step(3, f"Query Device Properties (Device {device_id})")
        
        try:
            axclrtGetDeviceProperties = self.lib.axclrtGetDeviceProperties
            axclrtGetDeviceProperties.argtypes = [
                ctypes.c_int32,
                ctypes.c_void_p  # pointer to properties struct
            ]
            axclrtGetDeviceProperties.restype = ctypes.c_int32
            
            # We'll just try to call it to see if the function exists
            ret = axclrtGetDeviceProperties(device_id, None)
            
            self.logger.debug(f"axclrtGetDeviceProperties returned: {ret}")
            
            if ret != 0:
                error_desc = self.decode_error(ret)
                self.logger.warning(f"Device properties query failed: {error_desc}")
                self.diagnostics['device_properties'] = f'FAILED: {error_desc}'
                return False
            
            self.logger.info(f"✅ Device properties retrieved")
            self.diagnostics['device_properties'] = 'SUCCESS'
            return True
        
        except Exception as e:
            self.logger.debug(f"Device properties unavailable: {e}")
            self.diagnostics['device_properties'] = f'UNAVAILABLE: {e}'
            return False
    
    def engine_init(self) -> bool:
        """Initialize Axera Runtime Engine."""
        
        self.log_step(4, "Initialize Axera Runtime Engine")
        
        try:
            axclrtEngineInit = self.lib.axclrtEngineInit
            axclrtEngineInit.argtypes = [ctypes.c_int32]  # npuKind
            axclrtEngineInit.restype = ctypes.c_int32
            
            # Try AXCL_VNPU_DISABLE (0) first
            vnpu_mode = 0
            self.logger.debug(f"Calling axclrtEngineInit with VNPU mode: {vnpu_mode}")
            
            ret = axclrtEngineInit(vnpu_mode)
            
            self.logger.debug(f"axclrtEngineInit returned: {ret} (0x{ret:08x})")
            
            if ret != 0:
                error_desc = self.decode_error(ret)
                self.logger.warning(f"Engine init failed: {error_desc}")
                self.diagnostics['engine_init'] = f'FAILED: {error_desc}'
                return False
            
            self.logger.info(f"✅ Engine initialized successfully")
            self.diagnostics['engine_init'] = 'SUCCESS'
            return True
        
        except Exception as e:
            self.logger.error(f"Exception during engine init: {e}")
            self.diagnostics['engine_init'] = f'EXCEPTION: {e}'
            return False
    
    def set_device(self, device_id: int = 0) -> bool:
        """Set current device."""
        
        self.log_step(5, f"Set Current Device (Device {device_id})")
        
        try:
            axclrtSetDevice = self.lib.axclrtSetDevice
            axclrtSetDevice.argtypes = [ctypes.c_int32]
            axclrtSetDevice.restype = ctypes.c_int32
            
            self.logger.debug(f"Calling axclrtSetDevice({device_id})")
            ret = axclrtSetDevice(device_id)
            
            self.logger.debug(f"axclrtSetDevice returned: {ret} (0x{ret:08x})")
            
            if ret != 0:
                error_desc = self.decode_error(ret)
                self.logger.warning(f"Set device failed: {error_desc}")
                self.diagnostics['set_device'] = f'FAILED: {error_desc}'
                return False
            
            self.logger.info(f"✅ Device {device_id} set successfully")
            self.diagnostics['set_device'] = 'SUCCESS'
            return True
        
        except Exception as e:
            self.logger.error(f"Exception during set device: {e}")
            self.diagnostics['set_device'] = f'EXCEPTION: {e}'
            return False
    
    def create_context(self, device_id: int = 0) -> bool:
        """Create and bind context."""
        
        self.log_step(6, f"Create and Bind Context (Device {device_id})")
        
        try:
            axclrtCreateContext = self.lib.axclrtCreateContext
            axclrtCreateContext.argtypes = [ctypes.POINTER(ctypes.c_void_p), ctypes.c_int32]
            axclrtCreateContext.restype = ctypes.c_int32
            
            context = ctypes.c_void_p()
            self.logger.debug(f"Calling axclrtCreateContext(device_id={device_id})")
            
            ret = axclrtCreateContext(ctypes.byref(context), device_id)
            
            self.logger.debug(f"axclrtCreateContext returned: {ret} (0x{ret:08x})")
            self.logger.debug(f"Context pointer: {context.value}")
            
            if ret != 0:
                error_desc = self.decode_error(ret)
                self.logger.warning(f"Create context failed: {error_desc}")
                self.diagnostics['create_context'] = f'FAILED: {error_desc}'
                return False
            
            self.logger.info(f"✅ Context created: {context.value}")
            
            # Now set as current context
            return self.set_current_context(context)
        
        except Exception as e:
            self.logger.error(f"Exception during create context: {e}")
            import traceback
            traceback.print_exc()
            self.diagnostics['create_context'] = f'EXCEPTION: {e}'
            return False
    
    def set_current_context(self, context: ctypes.c_void_p) -> bool:
        """Set as current thread context."""
        
        self.log_step(6.5, "Set Current Thread Context")
        
        try:
            axclrtSetCurrentContext = self.lib.axclrtSetCurrentContext
            axclrtSetCurrentContext.argtypes = [ctypes.c_void_p]
            axclrtSetCurrentContext.restype = ctypes.c_int32
            
            self.logger.debug(f"Calling axclrtSetCurrentContext(context={context.value})")
            ret = axclrtSetCurrentContext(context)
            
            self.logger.debug(f"axclrtSetCurrentContext returned: {ret} (0x{ret:08x})")
            
            if ret != 0:
                error_desc = self.decode_error(ret)
                self.logger.warning(f"Set current context failed: {error_desc}")
                self.diagnostics['set_current_context'] = f'FAILED: {error_desc}'
                return False
            
            self.logger.info(f"✅ Context set as current")
            self.diagnostics['set_current_context'] = 'SUCCESS'
            return True
        
        except Exception as e:
            self.logger.error(f"Exception during set current context: {e}")
            self.diagnostics['set_current_context'] = f'EXCEPTION: {e}'
            return False
    
    def run_diagnostics(self) -> Dict[str, str]:
        """Run complete diagnostic sequence."""
        
        self.log_header("🔍 AXERA NPU ACTIVATION DIAGNOSTICS")
        
        # Step 1: Load library
        if not self.load_library():
            self.logger.error("Failed at library load - stopping")
            return self.diagnostics
        
        # Step 2: Device count
        success, count = self.check_device_count()
        if not success:
            self.logger.warning("Device count query failed - continuing anyway")
        
        # Step 3: Device properties
        self.get_device_properties()
        
        # Step 4: Engine init (CRITICAL!)
        engine_ok = self.engine_init()
        
        # Step 5: Set device
        set_dev_ok = self.set_device()
        
        # Step 6: Create context
        if engine_ok and set_dev_ok:
            self.create_context()
        
        # Report
        self.log_header("📊 DIAGNOSTICS SUMMARY")
        
        for key, value in self.diagnostics.items():
            status_icon = "✅" if value == "SUCCESS" else "❌" if "FAILED" in str(value) else "⚠️"
            self.logger.info(f"{status_icon} {key}: {value}")
        
        return self.diagnostics


def main():
    """Run diagnostics."""
    
    diag = AxeraDiagnosticsLogger()
    results = diag.run_diagnostics()
    
    # Determine overall success
    success = all(v == "SUCCESS" for v in results.values() if isinstance(v, str))
    
    if success:
        print("\n✅ ALL DIAGNOSTICS PASSED")
    else:
        print("\n❌ SOME DIAGNOSTICS FAILED - See detailed logs above")
    
    return 0 if success else 1


if __name__ == "__main__":
    sys.exit(main())
