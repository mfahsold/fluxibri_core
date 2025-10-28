#!/usr/bin/env python3
"""
Build llama-cpp-python with Axera NPU support
Run from the Python venv
"""

import subprocess
import sys
import os

os.chdir('/home/codeai/fluxibri_core')

print("╔═══════════════════════════════════════════════════════════════╗")
print("║  Building llama-cpp-python with Axera NPU Support            ║")
print("╚═══════════════════════════════════════════════════════════════╝")
print()

# Check if venv is activated
if 'axera_venv' not in sys.prefix:
    print("❌ Error: axera_venv not activated")
    print("   Run: source axera_venv/bin/activate")
    sys.exit(1)

print(f"✓ Virtual environment: {sys.prefix}")
print()

# Step 1: Set environment variables
env = os.environ.copy()
env['CMAKE_ARGS'] = '-DAXERA_NPU=ON -DCMAKE_BUILD_TYPE=Release'
env['LDFLAGS'] = '-L/usr/lib/axcl -Wl,-rpath,/usr/lib/axcl'
env['CFLAGS'] = '-I/usr/include/axcl'
env['CXXFLAGS'] = '-I/usr/include/axcl'

print("Build configuration:")
print(f"  CMAKE_ARGS: {env['CMAKE_ARGS']}")
print(f"  LDFLAGS: {env['LDFLAGS']}")
print()

# Step 2: Run pip install
print("Starting build (this may take 10-20 minutes)...")
print("Log will be saved to /tmp/axera_build.log")
print()

cmd = [
    sys.executable, '-m', 'pip', 'install',
    'llama-cpp-python',
    '--no-binary', 'llama-cpp-python',
    '--no-cache-dir',
    '-v'
]

print(f"Running: {' '.join(cmd)}")
print()

with open('/tmp/axera_build.log', 'w') as log:
    try:
        result = subprocess.run(cmd, env=env, stdout=log, stderr=subprocess.STDOUT)
        
        if result.returncode == 0:
            print("✅ Build completed successfully!")
            print()
            print("Verifying installation...")
            
            # Try to import and check for Axera symbols
            try:
                import llama_cpp
                print(f"✓ llama_cpp_python version: {llama_cpp.__version__ if hasattr(llama_cpp, '__version__') else 'unknown'}")
                
                # Check for Axera symbols
                import llama_cpp.llama_cpp as llc
                if hasattr(llc, 'axera'):
                    print("✓ Axera symbols found in llama_cpp_python!")
                else:
                    print("⚠️  Axera symbols not found (but build may still work)")
                    
                print()
                print("Ready to test!")
                
            except Exception as e:
                print(f"⚠️  Could not verify installation: {e}")
        else:
            print(f"❌ Build failed with exit code {result.returncode}")
            print()
            print("Check /tmp/axera_build.log for details")
            sys.exit(1)
            
    except Exception as e:
        print(f"❌ Error running build: {e}")
        sys.exit(1)

print()
print("╔═══════════════════════════════════════════════════════════════╗")
print("║  Next: Test the build with test_axera_npu.py                ║")
print("╚═══════════════════════════════════════════════════════════════╝")
