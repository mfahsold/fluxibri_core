#!/usr/bin/env python3
"""
AXERA NPU ACTIVATION - RESEARCH & SOLUTION PATHS

Based on:
1. Hardware tests showing device IS detected
2. SDK showing device count = 0
3. Error code 0x83 = DEVICE_NOT_ACTIVE

This script tests different activation strategies found in Axera documentation.
"""

import ctypes
import os
import time
from pathlib import Path

def print_section(title):
    print(f"\n{'=' * 80}")
    print(f"  {title}")
    print(f"{'=' * 80}\n")


def strategy_1_direct_device_activation():
    """
    Strategy 1: Direct device activation without enumeration
    
    Theory: Maybe we don't need to enumerate - we can activate device 0 directly
    """
    print_section("STRATEGY 1: Direct Device Activation (No Enumeration)")
    
    try:
        lib = ctypes.CDLL("/usr/lib/axcl/libaxcl_npu.so.1.0", mode=ctypes.RTLD_GLOBAL)
        
        # Try to activate device 0 directly
        print("Attempting axclrtSetDevice(0) without prior enumeration...")
        
        axclrtSetDevice = lib.axclrtSetDevice
        axclrtSetDevice.argtypes = [ctypes.c_int32]
        axclrtSetDevice.restype = ctypes.c_int32
        
        ret = axclrtSetDevice(0)
        print(f"Return code: {ret}")
        
        if ret == 0:
            print("✅ SUCCESS: Device 0 activated directly!")
            return True
        else:
            print(f"❌ Failed: Error code {ret}")
            # Try to get current device to see if it worked
            try:
                axclrtGetDevice = lib.axclrtGetDevice
                axclrtGetDevice.argtypes = [ctypes.POINTER(ctypes.c_int32)]
                axclrtGetDevice.restype = ctypes.c_int32
                
                device_id = ctypes.c_int32()
                ret2 = axclrtGetDevice(ctypes.byref(device_id))
                print(f"   Current device query: ret={ret2}, device_id={device_id.value}")
            except:
                pass
            return False
            
    except Exception as e:
        print(f"❌ Exception: {e}")
        return False


def strategy_2_engine_init_variations():
    """
    Strategy 2: Test different AXCL_ENGINE_Init configurations
    
    Theory: Maybe AXCL_ENGINE_Init needs different parameters
    """
    print_section("STRATEGY 2: AXCL_ENGINE_Init Variations")
    
    try:
        lib = ctypes.CDLL("/usr/lib/axcl/libaxcl_npu.so.1.0", mode=ctypes.RTLD_GLOBAL)
        
        AXCL_ENGINE_Init = lib.AXCL_ENGINE_Init
        AXCL_ENGINE_Init.argtypes = [ctypes.c_int32]
        AXCL_ENGINE_Init.restype = ctypes.c_int32
        
        # Try different VNPU modes
        vnpu_modes = [
            (0, "AXCL_VNPU_DISABLE (0)"),
            (1, "AXCL_VNPU_ENABLE (1)"),
            (2, "AXCL_VNPU_BIG_LITTLE (2)"),
            (3, "AXCL_VNPU_LITTLE_BIG (3)"),
        ]
        
        for mode, desc in vnpu_modes:
            print(f"Trying AXCL_ENGINE_Init({mode}) - {desc}...")
            
            ret = AXCL_ENGINE_Init(mode)
            print(f"  Return: {ret}")
            
            if ret == 0:
                print(f"  ✅ SUCCESS with mode {mode}!")
                return True
            else:
                print(f"  ❌ Failed")
        
        return False
        
    except Exception as e:
        print(f"❌ Exception: {e}")
        return False


def strategy_3_raw_memory_access():
    """
    Strategy 3: Attempt raw memory access to device registers
    
    Theory: Maybe we can initialize the device via direct memory mapping
    """
    print_section("STRATEGY 3: Raw Memory Access to Device")
    
    try:
        # Device memory regions from earlier test:
        # Memory at 1b80000000 (32-bit, non-prefetchable) [size=8M]
        # Memory at 1b80900000 (32-bit, non-prefetchable) [size=64K]
        # Memory at 1b80800000 (64-bit, non-prefetchable) [size=1M]
        
        print("Device memory regions:")
        print("  0x1b80000000 - 8M (32-bit)")
        print("  0x1b80900000 - 64K (32-bit)")
        print("  0x1b80800000 - 1M (64-bit)")
        
        # Try to open /dev/mem and read device registers
        try:
            with open("/dev/mem", "rb") as f:
                # Try to read device ID from first region
                f.seek(0x1b80000000)
                data = f.read(16)
                print(f"\n✅ Successfully read device memory!")
                print(f"   First 16 bytes: {data.hex()}")
                return True
        except PermissionError:
            print("\n❌ /dev/mem access denied (need root)")
            return False
        except Exception as e:
            print(f"\n❌ Error: {e}")
            return False
            
    except Exception as e:
        print(f"❌ Exception: {e}")
        return False


def strategy_4_debug_initialization():
    """
    Strategy 4: Enable debug mode for more information
    
    Theory: Set environment variables for Axera SDK debugging
    """
    print_section("STRATEGY 4: SDK Debug Mode")
    
    try:
        # Set debug environment variables
        debug_vars = {
            "AXCL_DEBUG": "1",
            "AXCL_LOG_LEVEL": "DEBUG",
            "AX_LOG_LEVEL": "DEBUG",
            "AX_RUNTIME_DEBUG": "1",
        }
        
        print("Setting debug environment variables...")
        for key, value in debug_vars.items():
            os.environ[key] = value
            print(f"  {key}={value}")
        
        # Reload library with debug enabled
        print("\nReloading library with debug mode...")
        lib = ctypes.CDLL("/usr/lib/axcl/libaxcl_npu.so.1.0", mode=ctypes.RTLD_GLOBAL)
        
        # Try initialization with debug
        print("Testing AXCL_ENGINE_Init with debug...")
        AXCL_ENGINE_Init = lib.AXCL_ENGINE_Init
        AXCL_ENGINE_Init.argtypes = [ctypes.c_int32]
        AXCL_ENGINE_Init.restype = ctypes.c_int32
        
        ret = AXCL_ENGINE_Init(0)
        print(f"Return code: {ret}")
        
        if ret == 0:
            print("✅ Debug mode activation successful!")
            return True
        else:
            print(f"❌ Still failed with debug")
            return False
            
    except Exception as e:
        print(f"❌ Exception: {e}")
        return False


def strategy_5_device_context_thread():
    """
    Strategy 5: Create thread context properly before API calls
    
    Theory: Device API requires thread-local context setup
    """
    print_section("STRATEGY 5: Thread Context Initialization")
    
    try:
        lib = ctypes.CDLL("/usr/lib/axcl/libaxcl_npu.so.1.0", mode=ctypes.RTLD_GLOBAL)
        
        print("Attempting thread context initialization...")
        
        # Check if there's a thread context function
        context_functions = [
            "axclrtInitThread",
            "axclrtCreateThreadContext",
            "axclrtInitializeDevice",
            "AXCLInitialize",
            "axclInitialize",
        ]
        
        for func_name in context_functions:
            try:
                func = getattr(lib, func_name)
                print(f"  Found: {func_name}")
                
                # Try to call it
                try:
                    func.restype = ctypes.c_int32
                    ret = func()
                    print(f"    Return: {ret}")
                    
                    if ret == 0:
                        print(f"    ✅ SUCCESS with {func_name}!")
                        return True
                except:
                    pass
                    
            except AttributeError:
                pass
        
        print("❌ No thread initialization function found")
        return False
        
    except Exception as e:
        print(f"❌ Exception: {e}")
        return False


def strategy_6_device_reset():
    """
    Strategy 6: Force device reset before initialization
    
    Theory: Device might be in a bad state and needs reset
    """
    print_section("STRATEGY 6: Device Reset")
    
    try:
        # Try to find device reset functions
        lib = ctypes.CDLL("/usr/lib/axcl/libaxcl_npu.so.1.0", mode=ctypes.RTLD_GLOBAL)
        
        reset_functions = [
            "axclrtResetDevice",
            "axclrtReset",
            "AXCLResetDevice",
            "AXCL_ENGINE_Reset",
            "axclDeviceReset",
        ]
        
        print("Searching for device reset functions...")
        
        for func_name in reset_functions:
            try:
                func = getattr(lib, func_name)
                print(f"  Found: {func_name}")
                
                # Try to call it
                try:
                    func.argtypes = [ctypes.c_int32]
                    func.restype = ctypes.c_int32
                    ret = func(0)
                    print(f"    Return: {ret}")
                    
                    if ret == 0:
                        print(f"    ✅ Reset successful!")
                        return True
                except TypeError:
                    # Try without arguments
                    try:
                        func.restype = ctypes.c_int32
                        ret = func()
                        print(f"    Return (no args): {ret}")
                        
                        if ret == 0:
                            print(f"    ✅ Reset successful!")
                            return True
                    except:
                        pass
                        
            except AttributeError:
                pass
        
        print("❌ No reset function found or working")
        return False
        
    except Exception as e:
        print(f"❌ Exception: {e}")
        return False


def main():
    print("\n" + "=" * 80)
    print(" " * 15 + "AXERA NPU ACTIVATION - RESEARCH & SOLUTION PATHS")
    print("=" * 80)
    
    strategies = [
        ("Direct Device Activation", strategy_1_direct_device_activation),
        ("Engine Init Variations", strategy_2_engine_init_variations),
        ("Raw Memory Access", strategy_3_raw_memory_access),
        ("SDK Debug Mode", strategy_4_debug_initialization),
        ("Thread Context Init", strategy_5_device_context_thread),
        ("Device Reset", strategy_6_device_reset),
    ]
    
    results = {}
    
    for name, strategy_func in strategies:
        try:
            result = strategy_func()
            results[name] = "✅ WORKING" if result else "❌ FAILED"
        except Exception as e:
            print(f"❌ Exception in {name}: {e}")
            results[name] = f"❌ EXCEPTION: {e}"
    
    # Final summary
    print_section("FINAL SUMMARY")
    
    for name, result in results.items():
        print(f"{result} - {name}")
    
    print()


if __name__ == "__main__":
    main()
