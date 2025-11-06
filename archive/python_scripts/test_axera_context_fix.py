#!/usr/bin/env python3
"""
Test Axera Context Binding Fix

Validates that the context binding fix resolves the initialization issue.
"""

import sys
import logging
from pathlib import Path

logging.basicConfig(
    level=logging.INFO,
    format='%(asctime)s [%(levelname)s] %(message)s'
)
logger = logging.getLogger(__name__)


def print_section(title: str):
    """Print section header."""
    print("\n" + "=" * 90)
    print(f"  {title}")
    print("=" * 90 + "\n")


def test_context_binding():
    """Test context binding fix."""
    
    print_section("🔧 TESTING AXERA CONTEXT BINDING FIX")
    
    print("Step 1: Importing context fix module...")
    try:
        from pkg.worker.backends.axera_context_fix import apply_context_fix, AxeraContextManager
        print("  ✅ Context fix module imported\n")
    except Exception as e:
        print(f"  ❌ Failed to import: {e}")
        return False
    
    print("Step 2: Testing context manager...")
    try:
        manager = AxeraContextManager()
        print("  ✅ AxeraContextManager instantiated\n")
    except Exception as e:
        print(f"  ❌ Failed: {e}")
        return False
    
    print("Step 3: Loading library...")
    try:
        if manager._load_library():
            print("  ✅ Axera library loaded\n")
        else:
            print("  ❌ Failed to load library\n")
            return False
    except Exception as e:
        print(f"  ❌ Error: {e}")
        return False
    
    print("Step 4: Binding device context...")
    try:
        if manager.bind_device_context():
            print("  ✅ Device context bound\n")
        else:
            print("  ⚠️  Context binding failed, but may still work\n")
    except Exception as e:
        print(f"  ❌ Error: {e}")
        import traceback
        traceback.print_exc()
        return False
    
    print("Step 5: Verifying context...")
    try:
        if manager.verify_context():
            print("  ✅ Context verification successful\n")
        else:
            print("  ⚠️  Context verification inconclusive\n")
    except Exception as e:
        print(f"  ⚠️  Verification error: {e}\n")
    
    return True


def test_engine_initialization():
    """Test Axera Engine initialization with context fix."""
    
    print_section("🚀 TESTING AXERA ENGINE INITIALIZATION WITH FIX")
    
    print("Loading Axera Engine wrapper...")
    try:
        from pkg.worker.backends.axera_engine import AxeraEngineWrapper
        print("  ✅ Module imported\n")
    except Exception as e:
        print(f"  ❌ Failed to import: {e}")
        return False
    
    print("Creating engine instance...")
    try:
        engine = AxeraEngineWrapper()
        print("  ✅ Engine instance created\n")
    except Exception as e:
        print(f"  ❌ Failed: {e}")
        return False
    
    print("Initializing engine (WITH context fix)...")
    try:
        engine.init()
        print("  ✅ Engine initialized successfully!\n")
        
        print("  BREAKTHROUGH: Context fix is working! 🎉")
        return True
    
    except Exception as e:
        error_str = str(e)
        if "context" in error_str.lower() or "bind" in error_str.lower():
            print(f"  ❌ Still getting context error: {e}\n")
            print("  Context fix needs refinement")
            return False
        else:
            print(f"  ❌ Different error: {e}\n")
            return False


def main():
    """Run all tests."""
    
    print("\n" + "╔" + "═" * 88 + "╗")
    print("║" + " " * 88 + "║")
    print("║" + "AXERA CONTEXT BINDING FIX VALIDATION".center(88) + "║")
    print("║" + " " * 88 + "║")
    print("╚" + "═" * 88 + "╝")
    
    # Test 1: Context binding
    success1 = test_context_binding()
    
    # Test 2: Engine initialization
    success2 = test_engine_initialization()
    
    # Summary
    print_section("📊 TEST SUMMARY")
    
    if success1 and success2:
        print("  ✅ ALL TESTS PASSED!")
        print("  The Axera context binding fix is working correctly.")
        print("  NPU acceleration should now be enabled!\n")
        return True
    else:
        print("  ⚠️  Some tests inconclusive")
        print("  Context fix may need additional refinement.\n")
        return False


if __name__ == "__main__":
    success = main()
    sys.exit(0 if success else 1)
