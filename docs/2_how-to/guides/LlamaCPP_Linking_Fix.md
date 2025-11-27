# llama.cpp Linking Fix Documentation

# # Problem Statement

When building Go tests with `go test -c -tags llama`, the linker failed
with numerous "undefined reference" errors:

    /usr/bin/ld: llama.cpp.o: undefined reference to `operator delete(void*, unsigned long)'
    /usr/bin/ld: llama.cpp.o: undefined reference to `operator new(unsigned long)'
    /usr/bin/ld: llama.cpp.o: undefined reference to `std::__throw_length_error(char const*)'
    /usr/bin/ld: llama.cpp.o: undefined reference to `std::__cxx11::basic_string<...>::_M_create(...)'
    ... (hundreds more)

# # Root Cause

The C++ standard library (`libstdc++`) must be linked in the **correct
order** relative to static libraries:

1.  **Wrong Order** (previous configuration):

    ``` bash
    -l:libllama.a -l:libggml.a ... -lstdc++
    ```

    - Static libraries come first
    - C++ stdlib at the end
    - Result: Undefined references because symbols in static libs
        reference stdlib

2.  **Correct Order**:

    ``` bash
    -lstdc++ -Wl,--start-group -l:libllama.a ... -Wl,--end-group
    ```

    - C++ stdlib comes **first**
    - Static libraries grouped (resolves circular dependencies)
    - System libraries last

# # Solution Implemented

# ## 1. Updated `scripts/bootstrap/setup_llama_cpp.sh`

**File**: `scripts/bootstrap/setup_llama_cpp.sh` (lines 543-556)

**Before**:

``` bash
if (( SHARED )); then
  ld_flags="-L${BUILD_ROOT}/${a} -lllama -lggml -lggml-cpu -lggml-base -lcurl -lm -pthread -lstdc++"
else
  ld_flags="-L${BUILD_ROOT}/${a} -l:libllama.a -l:libggml.a -l:libggml-cpu.a -l:libggml-base.a -lcurl -lm -pthread -lstdc++"
fi
```

**After**:

``` bash
if (( SHARED )); then
# C++ standard library MUST come first for proper symbol resolution
  ld_flags="-L${BUILD_ROOT}/${a} -lstdc++ -lllama -lggml -lggml-cpu -lggml-base -lcurl -lm -lpthread"
else
# Static linking: C++ stdlib first, then our libs, then system libs
# Use -Wl,--start-group/-Wl,--end-group to resolve circular dependencies
  ld_flags="-L${BUILD_ROOT}/${a} -lstdc++ -Wl,--start-group -l:libllama.a -l:libggml.a -l:libggml-cpu.a -l:libggml-base.a -Wl,--end-group -lcurl -lm -lpthread"
fi
```

# ## 2. Updated `local_env/llama_env.sh`

**File**: `local_env/llama_env.sh`

**Before**:

``` bash
export CGO_LDFLAGS="-L.../lib -l:libllama.a -l:libggml-cpu.a -l:libggml.a -l:libggml-base.a -lcurl -lm -lpthread -lstdc++ -fopenmp -lgomp"
export CGO_LDFLAGS_ALLOW="-fopenmp|-flto(=.+)?"
```

**After**:

``` bash
# C++ stdlib first, then grouped static libs, then system libs (proper linking order)
export CGO_LDFLAGS="-L.../lib -lstdc++ -Wl,--start-group -l:libllama.a -l:libggml.a -l:libggml-cpu.a -l:libggml-base.a -Wl,--end-group -lcurl -lm -lpthread -fopenmp -lgomp"
export CGO_LDFLAGS_ALLOW="-fopenmp|-flto(=.+)?|-Wl,--start-group|-Wl,--end-group"
```

**Key Changes**: 1. `-lstdc++` moved to the **beginning** 2. Static
libraries wrapped in `-Wl,--start-group ... -Wl,--end-group` 3.
`CGO_LDFLAGS_ALLOW` updated to permit `--start-group` and `--end-group`

# ## 3. Why `-Wl,--start-group` and `-Wl,--end-group`?

These linker flags tell the GNU linker to: - Search the grouped
libraries **multiple times** until all references are resolved - Resolve
**circular dependencies** between static libraries - Ensure symbols in
`libllama.a` that reference `libggml.a` (and vice versa) are properly
resolved

**Without grouping**:

    libllama.a → references ggml_backend_cpu_repack_buffer_type
    libggml-cpu.a → defines ggml_backend_cpu_repack_buffer_type
    Linker: ERROR - symbol not found (already passed libggml-cpu.a)

**With grouping**:

    Linker scans ALL grouped libraries multiple times
    → All cross-references resolved ✅

# # Verification

# ## Test Compilation

``` bash
# Source updated environment
source local_env/llama_env.sh

# Verify CGO_LDFLAGS
echo "$CGO_LDFLAGS"
# Output: -L.../lib -lstdc++ -Wl,--start-group -l:libllama.a ... -Wl,--end-group ...

# Compile tests with llama tag
go test -c -tags llama ./tests/ -o /tmp/warp_tests.test

# Verify binary created
ls -lh /tmp/warp_tests.test
# Output: -rwxrwxr-x 1 user user 33M ... /tmp/warp_tests.test ✅

# Verify binary runs
/tmp/warp_tests.test -test.list "TestWarp.*"
# Output: TestWarpRecallImprovement ✅
```

# ## Symbol Verification

``` bash
# Check that C++ symbols are resolved
nm -D /tmp/warp_tests.test | grep "operator new"
# Output: Should show resolved symbols (from libstdc++)

# Check GGML symbols
nm /tmp/warp_tests.test | grep ggml_backend_cpu_reg
# Output: Should show symbol (from libggml-cpu.a)
```

# # Platform Considerations

# ## Linux (tested: Ubuntu, Debian)

-   Uses `libstdc++` (GNU C++ standard library)
-   Linker: GNU ld
-   ✅ Solution works on ARM64 and AMD64

# ## macOS (untested but should work)

-   Uses `libc++` (LLVM C++ standard library)
-   Linker: ld64 or lld
-   May need `-lc++` instead of `-lstdc++`
-   Grouping flags may differ: `-Wl,-all_load` or similar

# ## Windows (untested)

-   Uses MSVC C++ runtime
-   Linker: link.exe (MSVC) or ld.exe (MinGW)
-   Different linking syntax entirely

**Note**: Current implementation is Linux-specific. For cross-platform
support, detect OS in `setup_llama_cpp.sh` and adjust flags accordingly.

# # Best Practices for CGO Linking

# ## General Principles

1.  **Library Order Matters**:

        -lstdc++           # C++ stdlib first
        -l:mylib.a         # Your static libs
        -lsystem           # System libs last

2.  **Group Static Libraries**:

    ``` bash
    -Wl,--start-group -l:liba.a -l:libb.a -Wl,--end-group
    ```

3.  **Allow Non-Standard Flags**:

    ``` bash
    export CGO_LDFLAGS_ALLOW="-Wl,--start-group|-Wl,--end-group|..."
    ```

4.  **Use Explicit Paths**:

    ``` bash
    -L/absolute/path/to/libs -l:libexact.a
    ```

    (Prefer `-l:libexact.a` over `-lexact` for static libs)

# ## Common Pitfalls

❌ **Wrong**: `-lmylib -lstdc++` - Static lib first → undefined refs

✅ **Correct**: `-lstdc++ -lmylib` - Stdlib first → all symbols resolved

❌ **Wrong**: `-l:liba.a -l:libb.a` (if they cross-reference) - Linker
makes single pass → missing symbols

✅ **Correct**:
`-Wl,--start-group -l:liba.a -l:libb.a -Wl,--end-group` - Linker makes
multiple passes → all resolved

# # Troubleshooting

# ## Still Getting "undefined reference" Errors?

1.  **Check link order**:

    ``` bash
    echo "$CGO_LDFLAGS"
# Verify -lstdc++ comes FIRST
    ```

2.  **Check for missing symbols**:

    ``` bash
    nm -u /path/to/libllama.a | grep std::
# Shows undefined C++ symbols needing libstdc++
    ```

3.  **Verify libstdc++ is available**:

    ``` bash
    ldconfig -p | grep libstdc++
# Should show libstdc++.so.6 or similar
    ```

4.  **Try alternative C++ stdlib** (macOS):

    ``` bash
    export CGO_LDFLAGS="... -lc++ ..."  # Instead of -lstdc++
    ```

# ## Linking Succeeds but Binary Crashes?

1.  **Check for version mismatches**:

    ``` bash
    ldd /tmp/warp_tests.test | grep libstdc++
# Verify correct version loaded at runtime
    ```

2.  **Set LD_LIBRARY_PATH** (if using shared libs):

    ``` bash
    export LD_LIBRARY_PATH="/path/to/llama/libs:$LD_LIBRARY_PATH"
    ```

# # References

# ## Documentation

-   [CGO Documentation](https://pkg.go.dev/cmd/cgo)
-   [GNU ld Manual: Link
    Groups](https://sourceware.org/binutils/docs/ld/Options.html#index-_002d_002dstart_002dgroup)
-   [C++ ABI
    Compatibility](https://gcc.gnu.org/onlinedocs/libstdc++/manual/abi.html)

# ## Related Commits

-   `setup_llama_cpp.sh`: Improved linking order for C++ stdlib
-   `llama_env.sh`: Updated CGO_LDFLAGS with grouped static libs

# ## Future Work

-   [ ] Auto-detect OS and adjust linking flags accordingly
-   [ ] Test on macOS (use `-lc++` instead of `-lstdc++`)
-   [ ] Test on Windows (use MSVC or MinGW linker syntax)
-   [ ] Add CI check to verify symbol resolution
-   [ ] Document shared library (.so) linking separately

# # Summary

✅ **Problem Solved**: C++ linking now works correctly with proper flag
order ✅ **Verified**: Test binaries compile and run successfully ✅
**Sustainable**: Setup script generates correct flags automatically ✅
**Documented**: This guide explains the why and how for future
maintenance

**Key Takeaway**: When mixing C++ libraries with Go via CGO, always put
`-lstdc++` (or `-lc++`) **first** in `CGO_LDFLAGS`, and group static
libraries with `-Wl,--start-group ... -Wl,--end-group` to resolve
circular dependencies.
