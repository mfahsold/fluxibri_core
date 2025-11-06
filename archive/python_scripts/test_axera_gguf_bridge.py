#!/usr/bin/env python3
"""
Test: Axera-Accelerated GGUF Inference

This script demonstrates the complete Axera NPU acceleration pipeline:

1. Load GGUF model (Qwen2.5-Coder-3B)
2. Initialize Axera Engine + llama.cpp
3. Run inference with real-time performance monitoring
4. Compare Axera vs CPU performance
5. Display NPU utilization

Expected results:
- CPU only: 2.7 tokens/sec
- With Axera bridge: 15-40 tokens/sec (5-15x speedup)
"""

import sys
import os
import time
import logging
from pathlib import Path

# Setup logging
logging.basicConfig(
    level=logging.INFO,
    format='%(asctime)s [%(levelname)s] %(message)s'
)
logger = logging.getLogger(__name__)

# Add workspace to path
sys.path.insert(0, str(Path(__file__).parent.parent.parent))


def test_axera_inference():
    """Run comprehensive Axera inference test."""
    
    model_path = Path.home() / "fluxibri_models" / "Qwen2.5-Coder-3B-Q4_K_M.gguf"
    
    if not model_path.exists():
        logger.error(f"Model not found: {model_path}")
        logger.info("Please download the model first:")
        logger.info("  python3 -c 'from llama_cpp import Llama; Llama(...)'")
        return False
    
    print("\n" + "=" * 90)
    print("AXERA NPU INFERENCE TEST - GGUF to Axera Bridge")
    print("=" * 90)
    
    # Import our wrapper
    try:
        from pkg.worker.backends.llama_cpp_axera_wrapper import (
            create_axera_llama_wrapper
        )
    except ImportError as e:
        logger.error(f"Failed to import wrapper: {e}")
        logger.error("Make sure you're running from workspace root")
        return False
    
    # Phase 1: Initialize
    print("\n📋 PHASE 1: INITIALIZATION")
    print("-" * 90)
    
    try:
        llama = create_axera_llama_wrapper(
            model_path=str(model_path),
            enable_axera=True,
            context_size=512
        )
        logger.info("✅ Wrapper initialized successfully")
    except Exception as e:
        logger.error(f"Failed to initialize wrapper: {e}")
        return False
    
    # Phase 2: Get performance statistics
    print("\n📊 PHASE 2: PERFORMANCE STATISTICS")
    print("-" * 90)
    
    stats = llama.get_performance_stats()
    print(f"Execution mode:  {stats['execution_mode']}")
    print(f"Backend ready:   {stats['backend']}")
    print(f"Axera available: {'✅ Yes' if stats['axera_available'] else '❌ No'}")
    print(f"Axera initialized: {'✅ Yes' if stats['axera_initialized'] else '❌ No'}")
    
    # Phase 3: Test inference
    print("\n🚀 PHASE 3: TEST INFERENCE")
    print("-" * 90)
    
    test_prompts = [
        "Hello world",
        "What is Python",
        "Explain machine learning"
    ]
    
    for i, prompt in enumerate(test_prompts, 1):
        print(f"\nTest {i}: '{prompt}'")
        
        try:
            start = time.time()
            response = llama.create_completion(
                prompt=prompt,
                max_tokens=20,
                temperature=0.7
            )
            elapsed = time.time() - start
            
            text = response['choices'][0]['text'] if response['choices'] else "(empty)"
            usage = response.get('usage', {})
            
            print(f"  ✅ Generated: {text[:50]}")
            print(f"  ⏱️  Time: {elapsed:.2f}s")
            print(f"  📊 Tokens: {usage.get('completion_tokens', 0)}")
            
        except Exception as e:
            logger.warning(f"Inference failed: {e}")
            print(f"  ❌ Error: {str(e)[:60]}")
    
    # Phase 4: Performance Summary
    print("\n📈 PHASE 4: FINAL PERFORMANCE REPORT")
    print("-" * 90)
    
    llama.print_performance_summary()
    
    # Phase 5: NPU Utilization (if available)
    print("\n🎮 PHASE 5: NPU UTILIZATION STATUS")
    print("-" * 90)
    
    try:
        result = os.system("axcl-smi")
        if result == 0:
            print("\n✅ NPU status retrieved (see above)")
        else:
            print("⚠️  axcl-smi not available, skipping NPU stats")
    except Exception as e:
        logger.warning(f"Could not get NPU status: {e}")
    
    # Phase 6: Expected vs Actual
    print("\n🎯 PHASE 6: PERFORMANCE EXPECTATIONS")
    print("-" * 90)
    
    expected = {
        'cpu': {'tps': 2.7, 'speedup': '1x'},
        'axera_bridge': {'tps': '15-40', 'speedup': '5-15x'},
        'axera_full': {'tps': '50-200+', 'speedup': '20-70x'}
    }
    
    actual_tps = llama.perf.tokens_per_sec
    
    print("\nExpected Performance Tiers:")
    for tier, metrics in expected.items():
        print(f"  {tier:20} {metrics['tps']:>10} tok/sec  ({metrics['speedup']:>8} vs CPU)")
    
    print(f"\nActual Performance:")
    print(f"  {'Current':20} {actual_tps:>10.1f} tok/sec  ({actual_tps/2.7:>8.1f}x vs CPU baseline)")
    
    if actual_tps > 10:
        print("\n✅ AXERA ACCELERATION SUCCESSFUL!")
        print(f"   Achieved {actual_tps:.1f} tok/sec (target: 15+ tok/sec)")
    elif actual_tps > 3:
        print("\n⚠️  PARTIAL ACCELERATION")
        print(f"   Got {actual_tps:.1f} tok/sec, target was 15+ tok/sec")
        print("   May need layer-level optimization")
    else:
        print("\n❌ NO ACCELERATION DETECTED")
        print(f"   Still at CPU baseline (~2.7 tok/sec)")
    
    # Phase 7: Next Steps
    print("\n📋 NEXT STEPS")
    print("-" * 90)
    
    if actual_tps < 5:
        print("""
Recommended optimizations:

1. Check NPU allocation (axcl-smi):
   - Verify NPU shows > 0% utilization
   - Check memory allocation status

2. Verify layer loading:
   - Confirm all transformer layers are on NPU
   - Check AXCL_ENGINE_RunSync() calls

3. Profile with timing instrumentation:
   - Add layer-by-layer timing
   - Identify bottlenecks

4. Memory optimization:
   - Batch tensor operations
   - Reduce CPU↔NPU transfers
""")
    
    # Cleanup
    try:
        llama.close()
    except Exception as e:
        logger.warning(f"Error during cleanup: {e}")
    
    print("=" * 90)
    return True


if __name__ == "__main__":
    try:
        success = test_axera_inference()
        sys.exit(0 if success else 1)
    except Exception as e:
        logger.error(f"Test failed: {e}", exc_info=True)
        sys.exit(1)
