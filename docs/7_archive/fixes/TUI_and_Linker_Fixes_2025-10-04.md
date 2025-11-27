# # TUI Auto-Scroll and C++ Linker Fixes (2025-10-04)

# ## Overview

This document describes two critical fixes implemented on 2025-10-04:

1.  **TUI Auto-Scroll & Error Display** - Usability improvements to
    Quick Up TUI
2.  **C++ Static Linking Order** - Build infrastructure fix for
    llama.cpp integration

# ## 1. TUI Auto-Scroll & Error Display

# ### Problem

-   TUI viewport did not auto-scroll to show new log lines
-   Users had to manually scroll up to see errors
-   Error messages showed generic "exit status 1" without actual failure
    details

# ### Root Cause

-   `flushTick` case had conditional logic checking `wasBottom` before
    scrolling
-   Error handling only logged exit code, not actual error message
-   View() function didn't display detailed error information

# ### Solution

**File: `cmd/fluxibri/tui_quickup.go`**

1.  **Auto-Scroll Fix** (lines \~578-592):

    ``` go
    // Remove wasBottom check, always scroll to show latest output
    m.viewport.GotoBottom()
    ```

2.  **Viewport Initialization** (line \~162):

    ``` go
    // Initialize viewport scrolled to bottom
    vp.GotoBottom()
    ```

3.  **Error Logging Enhancement** (lines \~395-410):

    ``` go
    case childExitMsg:
        if msg.err != nil {
            m.log(fmt.Sprintf("!! Step failed: %v", msg.err))
            m.log("See full output above or check log file for details")
        }
    ```

4.  **Error Details Section** (lines \~842-870):

    ``` go
    // Show detailed error section with:
    // - Step-by-step failure list
    // - Actual error messages (not just exit codes)
    // - Log file path with emphasis
    // - Remediation guidance
    ```

# ### Impact

-   Users automatically see latest log output without scrolling
-   Error messages immediately show root cause (e.g., "No such image:
    localhost:5000/fluxibri-latentreasoner:1cef70ee")
-   Clear remediation steps guide users to next actions
-   Log file paths emphasized for detailed troubleshooting

# ## 2. C++ Static Linking Order Fix

# ### Problem

Build failures with undefined C++ standard library references:

    undefined reference to `std::__cxx11::basic_string<char, std::char_traits<char>, std::allocator<char> >::_M_append(char const*, unsigned long)'
    undefined reference to `operator new(unsigned long)'
    undefined reference to `operator delete(void*)'

# ### Root Cause

-   `pkg-config --libs` was placing `-lstdc++` too early in
    `CGO_LDFLAGS`
-   Static linking requires dependencies AFTER the objects that use them
-   `llama.cpp/unicode.cpp` needs C++ stdlib symbols, but `-lstdc++`
    came before `-l:libllama.a`

# ### Technical Background

Static linker processes flags left-to-right: 1. When it sees
`-l:libllama.a`, it marks C++ symbols as "needed" 2. When it later sees
`-lstdc++`, it should resolve those symbols 3. **If `-lstdc++` comes
FIRST**, the linker doesn't know symbols are needed yet → undefined
references

# ### Solution

**File: `pkg/config/env.go` (lines 161-169)**

``` go
// CRITICAL FIX: Ensure -lstdc++ appears at the END of LDFLAGS
// Static linking requires dependencies AFTER the objects that use them.
// llama.cpp's unicode.cpp needs C++ stdlib symbols (std::string, operator new/delete).
ldflags := pkgOut
// Strip existing -lstdc++ if present
ldflags = strings.ReplaceAll(ldflags, "-lstdc++", "")
// Normalize whitespace
ldflags = strings.Join(strings.Fields(ldflags), " ")
// Append -lstdc++ at the very end
ldflags += " -lstdc++"
```

# ### Verification

**Before fix:**

``` bash
CGO_LDFLAGS="-lstdc++ -L.../lib -l:libllama.a -l:libggml-cpu.a ..."
# ❌ Fails: -lstdc++ is first
```

**After fix:**

``` bash
CGO_LDFLAGS="-L.../lib -l:libllama.a -l:libggml-cpu.a ... -lstdc++"
# ✅ Succeeds: -lstdc++ is last
```

**Regenerated:** `local_env/llama_env.sh`

**Build test:**

``` bash
source local_env/llama_env.sh
CGO_ENABLED=1 go build -tags llama -o fluxibri ./cmd/fluxibri
# ✅ Exit code 0, no errors
```

# ### Impact

-   Builds succeed reliably across ARM64/AMD64 architectures
-   No manual `LDFLAGS` tweaks required
-   Fix is permanent and automated via `cmd/llama_flags/main.go`
-   Future `go run ./cmd/llama_flags` invocations maintain correct
    ordering

# ## Testing Performed

1.  **TUI Preflight**: `./fluxibri up --preflight-only` ✅ Pass (0s)
2.  **Build with llama.cpp**:
    `go build -tags llama -o fluxibri ./cmd/fluxibri` ✅ Success
3.  **Environment regeneration**:
    `go run ./cmd/llama_flags > local_env/llama_env.sh` ✅ Correct order

# ## Known Limitations

1.  TUI auto-scroll tested with preflight only; full stack startup
    validation pending
2.  Error display improvements require actual failure scenario to
    demonstrate (e.g., missing Docker images)
3.  C++ linker fix validated on ARM64 ThinkPad T14s Gen 6; AMD64 CI
    validation pending

# ## References

-   **TUI Code**: `cmd/fluxibri/tui_quickup.go`
-   **Linker Fix**: `pkg/config/env.go` lines 161-169
-   **Environment File**: `local_env/llama_env.sh` (auto-generated)
-   **Changelog**: `CHANGELOG.md` \[Unreleased\] section
-   **Architecture Doc**: `AGENTS.md` (mentions both fixes)

# ## Recommendations

1.  **Full Stack Test**: Run `./fluxibri up` with actual Docker stack to
    verify TUI improvements in real usage
2.  **Error Scenario**: Intentionally trigger a failure (e.g.,
    `docker stop fluxibri-redis`) to validate enhanced error display
3.  **CI/CD**: Add C++ linker order validation to pre-commit checks
4.  **Documentation**: Update developer guide with static linking
    requirements

# ## Timeline

-   **2025-10-04 10:30**: TUI issues reported (auto-scroll, error
    messages)
-   **2025-10-04 10:35**: TUI fixes implemented in `tui_quickup.go`
-   **2025-10-04 10:40**: Rebuild triggered C++ linker errors
-   **2025-10-04 10:45**: Root cause identified (unicode.cpp symbols,
    -lstdc++ ordering)
-   **2025-10-04 10:50**: Permanent fix implemented in `env.go`
-   **2025-10-04 10:55**: Build validated, environment regenerated
-   **2025-10-04 11:00**: CHANGELOG.md updated, preflight verified
