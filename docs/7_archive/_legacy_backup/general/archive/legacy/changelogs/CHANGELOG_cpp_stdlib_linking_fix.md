# C++ Standard Library Linking Fix

# # Bug 5: Missing C++ Standard Library in llama.cpp Linking

# ## Root Cause

llama.cpp's `unicode.cpp` requires C++ standard library symbols: -
`operator new(unsigned long)` -
`operator delete(void*, unsigned long)` - `__cxa_begin_catch`,
`__cxa_end_catch` (exception handling) - `vtable for __cxxabiv1::*`
(RTTI/virtual functions) - `std::__cxx11::basic_string<wchar_t>*` (wide
string operations) - `std::__throw_*` (exception throwing) -
`typeinfo for std::regex_error` (regex exceptions)

However, llama.cpp's CMake-generated `llama.pc` (pkg-config file)
**omits `-lstdc++`** from the `Libs:` field, even though the static
libraries contain C++ code.

This causes linker failures when building Go binaries with CGO, as the
linker cannot resolve C++ standard library symbols.

# ## Symptoms

When building `fluxibri` locally (e.g., via TUI rebuild or
`go build -tags llama ./cmd/fluxibri`):

    /usr/bin/ld: .../libggml-base.a(unicode.cpp.o): in function `unicode_cpts_from_utf8(std::__cxx11::basic_string<char, std::char_traits<char>, std::allocator<char> > const&)':
    unicode.cpp:(.text+0x...): undefined reference to `operator new(unsigned long)'
    unicode.cpp:(.text+0x...): undefined reference to `operator delete(void*, unsigned long)'
    unicode.cpp:(.text+0x...): undefined reference to `__cxa_begin_catch'
    unicode.cpp:(.text+0x...): undefined reference to `__cxa_end_catch'
    /usr/bin/ld: .../libggml-base.a(unicode.cpp.o): in function `unicode_cpt_from_utf8(std::__cxx11::basic_string<char, std::char_traits<char>, std::allocator<char> > const&, unsigned long&)':
    unicode.cpp:(.text+0x...): undefined reference to `vtable for __cxxabiv1::__si_class_type_info'
    ... (hundreds of similar errors)

# ## Fix Implementation

**File**: `pkg/config/env.go` **Lines**: 234-238

``` go
// ROBUSTNESS FIX: Ensure C++ standard library is present
// llama.cpp's unicode.cpp requires C++ standard library symbols
// (operator new/delete, vtables, etc.)
// The library may not always be in llama.pc, so add it explicitly if missing.
if !strings.Contains(ld, "-lstdc++") {
    ld = strings.TrimSpace(ld + " -lstdc++")
}
```

**Pattern**: Same as OpenMP fix (lines 213-233) - check if missing,
auto-add if needed.

# ## Verification

# ### Before Fix

``` bash
$ go run ./cmd/llama_flags | grep lstdc++
# (no output - missing)

$ source local_env/llama_env.sh && go build -tags llama -o fluxibri_test ./cmd/fluxibri
# Output: hundreds of "undefined reference to operator new", "__cxa_*", "vtable" errors
```

# ### After Fix

``` bash
$ go run ./cmd/llama_flags | grep lstdc++
export CGO_LDFLAGS="... -lstdc++ -fopenmp -lgomp"
# ✅ -lstdc++ present

$ source local_env/llama_env.sh && go build -tags llama -o fluxibri_test ./cmd/fluxibri
# Output: (clean build, no errors)

$ ls -lh fluxibri_test
-rwxrwxr-x 1 matthias matthias 82M Oct  7 18:39 fluxibri_test
# ✅ Binary created successfully

$ file fluxibri_test
fluxibri_test: ELF 64-bit LSB executable, ARM aarch64, version 1 (SYSV),
dynamically linked, interpreter /lib/ld-linux-aarch64.so.1,
BuildID[sha1]=..., for GNU/Linux 3.7.0, with debug_info, not stripped
# ✅ Valid executable
```

# ## Impact

-   **Local builds**: Work without C++ linker errors
-   **Docker builds**: Unaffected (already had -lstdc++ via different
    path)
-   **TUI rebuilds**: Work when TUI needs to rebuild CLI locally
-   **CI/CD**: More robust across different build environments
-   **Upstream dependency**: Handles llama.cpp pkg-config bugs
    gracefully

# ## Complete LDFLAGS (Final State)

After all five build system fixes, `CGO_LDFLAGS` contains (from
`go run ./cmd/llama_flags`):

``` bash
export CGO_LDFLAGS="-L/home/matthias/fluxibri_core/third_party/llama.cpp/build/arm64/install/lib
-l:libllama.a -l:libggml.a -l:libggml-cpu.a -l:libggml-base.a
-l:libggml-vulkan.a -l:libggml-opencl.a
-lvulkan -lOpenCL -lcurl -lm -lpthread
-lstdc++ -fopenmp -lgomp"
```

**Key libraries** (all auto-detected): - `-lstdc++` (C++ standard
library - **this fix**) - `-lgomp -fopenmp` (OpenMP - Bug 2 fix) -
`-lvulkan -lOpenCL` (GPU backends - Bug 3 fix)

# ## Related Fixes

This is the **fifth and final** critical build system fix:

1.  **TAG derivation** (Bug 1): `.env` + `pkg/builder/build.go` - git
    hash instead of "latest"
2.  **OpenMP linking** (Bug 2): `pkg/config/env.go` - auto-add
    `-lgomp -fopenmp`
3.  **Vulkan/OpenCL runtime** (Bug 3): `Dockerfile` - add runtime
    libraries to final image
4.  **CMAKE parallelization** (Bug 4): `setup_llama_cpp.sh` - convert
    `0` to actual core count
5.  **C++ std lib linking** (Bug 5): `pkg/config/env.go` - auto-add
    `-lstdc++` (**this fix**)

All fixes follow the principle: **robust, nachhaltig, holistisch**
(robust, sustainable, holistic).

# ## Testing

``` bash
# Regenerate llama_env.sh
go run ./cmd/llama_flags

# Source environment
source local_env/llama_env.sh

# Build locally
go build -tags llama -o fluxibri_test ./cmd/fluxibri

# Verify binary
ls -lh fluxibri_test && file fluxibri_test
# Expected: 82M ELF executable

# Full build workflow (as enduser)
./scripts/quickstart.sh --force-build --prebuild-all
# Expected: 77s, all images built

# Launch stack
./fluxibri up
# Expected: TUI starts, no rebuild errors
```

# ## Documentation Updates

-   `AGENTS.md`: Integration Specifics section - added C++ std lib
    robustness entry
-   `CHANGELOG.md`: Add `[Unreleased]` entry for Bug 5 fix
-   This file: Complete documentation of root cause, fix, verification

# ## Lessons Learned

1.  **Static C++ libraries require `-lstdc++`** even when not obvious
    from pkg-config
2.  **Upstream pkg-config files can be incomplete** - requires
    downstream robustness
3.  **Pattern works**: Check if missing → auto-add → document why
4.  **Build environments vary**: What works in Docker may fail locally
    (and vice versa)
5.  **Comprehensive fixes prevent recurring issues** - worth the upfront
    investment

------------------------------------------------------------------------

**Status**: ✅ FIXED and VERIFIED **Scope**: Local builds, TUI rebuilds,
CI/CD robustness **Testing**: fluxibri_test binary (82MB) built
successfully with all C++ symbols linked
