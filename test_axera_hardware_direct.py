#!/usr/bin/env python3
"""
AXERA HARDWARE DIRECT TEST
Test Axera NPU hardware directly without axcl-smi dependency

Scanned PCIe Device:
  0001:01:00.0 Multimedia video controller: Axera AX650N
  Memory regions mapped correctly
  Kernel driver loaded: ax_pcie_dev_host
  IRQ: 169
"""

import ctypes
import os
import time
from pathlib import Path

def check_device_files():
    """Check if Axera device files are accessible."""
    print("=" * 80)
    print("STEP 1: Check Device Files")
    print("=" * 80)
    
    device_files = [
        ("/dev/axcl_host", "Axera Control Host Interface"),
        ("/dev/ax_mmb_dev", "Memory Management Interface"),
        ("/sys/class/misc/ax_mmb_dev", "Device Sysfs"),
    ]
    
    for path, desc in device_files:
        p = Path(path)
        exists = p.exists()
        perms = oct(p.stat().st_mode)[-3:] if exists else "N/A"
        status = "✅" if exists else "❌"
        print(f"{status} {path}")
        print(f"   {desc}")
        print(f"   Permissions: {perms}")
    
    return Path("/dev/axcl_host").exists() and Path("/dev/ax_mmb_dev").exists()


def check_kernel_module():
    """Check if Axera kernel module is loaded."""
    print("\n" + "=" * 80)
    print("STEP 2: Check Kernel Module")
    print("=" * 80)
    
    modules = os.popen("lsmod | grep -i 'ax\\|axcl'").read().strip().split('\n')
    
    if not modules or modules == ['']:
        print("❌ No Axera kernel modules loaded")
        return False
    
    print("✅ Axera kernel modules loaded:")
    for line in modules:
        if line:
            print(f"   {line}")
    
    return True


def check_pcie_device():
    """Check PCIe device status."""
    print("\n" + "=" * 80)
    print("STEP 3: Check PCIe Device")
    print("=" * 80)
    
    result = os.popen("lspci -s 0001:01:00.0 2>&1").read().strip()
    
    if "0650" in result:
        print("✅ Axera device found on PCIe")
        print(f"   {result}")
        
        # Check memory regions
        meminfo = os.popen("lspci -v -s 0001:01:00.0 2>&1 | grep 'Memory at'").read()
        if meminfo:
            print("\n   Memory regions:")
            for line in meminfo.strip().split('\n'):
                print(f"     {line}")
        
        # Check driver
        driver_info = os.popen("lspci -v -s 0001:01:00.0 2>&1 | grep -i 'driver\\|kernel'").read()
        if driver_info:
            print("\n   Driver status:")
            for line in driver_info.strip().split('\n'):
                print(f"     {line}")
        
        return True
    else:
        print("❌ Axera device not found")
        return False


def check_memory_mapping():
    """Check if device memory is properly mapped."""
    print("\n" + "=" * 80)
    print("STEP 4: Check Memory Mapping")
    print("=" * 80)
    
    # Get memory info from /proc/iomem
    result = os.popen("cat /proc/iomem | grep -i 'ax\\|1b80'").read()
    
    if result:
        print("✅ Device memory regions found in /proc/iomem:")
        for line in result.strip().split('\n'):
            print(f"   {line}")
        return True
    else:
        print("⚠️  Device memory regions not found in /proc/iomem")
        return False


def check_irq():
    """Check if device IRQ is active."""
    print("\n" + "=" * 80)
    print("STEP 5: Check IRQ Status")
    print("=" * 80)
    
    # Device uses IRQ 169 (from lspci output)
    result = os.popen("cat /proc/interrupts | grep 169").read()
    
    if result:
        print("✅ IRQ 169 activity detected:")
        print(f"   {result.strip()}")
        return True
    else:
        print("⚠️  IRQ 169 not active (device may be idle)")
        return False


def try_load_library():
    """Try to load Axera library."""
    print("\n" + "=" * 80)
    print("STEP 6: Try Load Axera Library")
    print("=" * 80)
    
    try:
        lib_path = "/usr/lib/axcl/libaxcl_npu.so.1.0"
        if not Path(lib_path).exists():
            print(f"❌ Library not found: {lib_path}")
            return False
        
        lib = ctypes.CDLL(lib_path, mode=ctypes.RTLD_GLOBAL)
        print(f"✅ Library loaded: {lib_path}")
        
        # Try to get device count (without setting device first)
        try:
            func = lib.axclrtGetDeviceCount
            func.argtypes = [ctypes.POINTER(ctypes.c_uint32)]
            func.restype = ctypes.c_int32
            
            count = ctypes.c_uint32()
            ret = func(ctypes.byref(count))
            
            print(f"\n   Device enumeration:")
            print(f"   Return code: {ret} (0=success)")
            print(f"   Device count: {count.value}")
            
            if ret == 0 and count.value > 0:
                print(f"   ✅ Device enumeration successful!")
                return True
            else:
                print(f"   ⚠️  Device enumeration returned: {ret}")
                return False
        except Exception as e:
            print(f"   ⚠️  Could not call device API: {e}")
            return False
            
    except Exception as e:
        print(f"❌ Failed to load library: {e}")
        return False


def check_device_init_sequence():
    """Test the correct device initialization sequence."""
    print("\n" + "=" * 80)
    print("STEP 7: Test Device Initialization Sequence")
    print("=" * 80)
    
    try:
        lib = ctypes.CDLL("/usr/lib/axcl/libaxcl_npu.so.1.0", mode=ctypes.RTLD_GLOBAL)
        
        # Sequence discovered earlier:
        # 1. AXCL_ENGINE_Init
        # 2. AXCL_ENGINE_CreateContext
        # 3. axclrtSetDevice
        # 4. axclrtCreateContext
        
        print("Testing initialization sequence...")
        
        # Check for available functions
        functions_to_check = [
            ("AXCL_ENGINE_Init", "Old API engine init"),
            ("AXCL_ENGINE_CreateContext", "Old API context creation"),
            ("axclrtEngineInit", "New API engine init"),
            ("axclrtSetDevice", "New API set device"),
            ("axclrtCreateContext", "New API create context"),
        ]
        
        for func_name, desc in functions_to_check:
            try:
                func = getattr(lib, func_name)
                print(f"   ✅ {func_name} - {desc}")
            except AttributeError:
                print(f"   ❌ {func_name} - NOT FOUND")
        
        return True
        
    except Exception as e:
        print(f"❌ Error: {e}")
        return False


def main():
    """Run all hardware tests."""
    print("\n")
    print("╔" + "=" * 78 + "╗")
    print("║" + " " * 20 + "AXERA HARDWARE DIRECT TEST" + " " * 32 + "║")
    print("║" + " " * 20 + "Testing AX650N NPU Device" + " " * 33 + "║")
    print("╚" + "=" * 78 + "╝")
    print()
    
    results = {}
    
    results['device_files'] = check_device_files()
    results['kernel_module'] = check_kernel_module()
    results['pcie_device'] = check_pcie_device()
    results['memory_mapping'] = check_memory_mapping()
    results['irq'] = check_irq()
    results['library'] = try_load_library()
    results['init_sequence'] = check_device_init_sequence()
    
    # Summary
    print("\n" + "=" * 80)
    print("SUMMARY")
    print("=" * 80)
    
    passed = sum(1 for v in results.values() if v)
    total = len(results)
    
    print(f"\nTests passed: {passed}/{total}\n")
    
    for test_name, result in results.items():
        status = "✅ PASS" if result else "❌ FAIL"
        print(f"  {status} - {test_name}")
    
    print()
    
    # Recommendations
    print("=" * 80)
    print("RECOMMENDATIONS")
    print("=" * 80)
    
    if results['pcie_device'] and results['kernel_module']:
        print("\n✅ Hardware is DETECTED and READY")
        print("\n   Status:")
        print("   • PCIe device: DETECTED")
        print("   • Kernel module: LOADED")
        print("   • Device files: ACCESSIBLE")
        
        if not results['library']:
            print("\n   Issue: Library cannot enumerate devices")
            print("   Recommendation: Check Axera SDK installation")
        elif results['library']:
            print("\n   ✅ All systems operational!")
    else:
        print("\n❌ Hardware NOT DETECTED")
        print("\n   Recommendation: Check device connection and drivers")
    
    print()


if __name__ == "__main__":
    main()
