---
title: "# Problem"
updated: 2026-01-09
---

# # Problem

During builds via `quickstart.sh`, users only saw a simple timer
("Elapsed: 45s") without any indication of what was actually being
built. This made it difficult to:

-   Understand build progress
-   Identify stuck builds vs. normal long-running operations
-   Debug build issues
-   Estimate completion time

The TUI had some progress parsing capabilities but couldn't display
information that wasn't being emitted.

# # Solution

Enhanced the build pipeline at three levels:

# ## Current Status

**✅ Implemented:**

-   Enhanced `flux_run_step()` function with intelligent progress
    parsing
-   Added explicit progress annotations to build scripts
-   TUI progress parsing for CMake, Docker, and Go builds
-   Comprehensive documentation

**⚠️ Known Limitation:**

Real-time progress display is working but may show fallback timer during
CMake builds due to output buffering. The full progress information is
captured in log files and shown on errors. Future enhancement: Use
`unbuffer` or `script` command to force CMake to flush output more
frequently.

**Workaround:** Use `FLUX_VERBOSE=1 ./scripts/quickstart.sh` to see full
CMake output in real-time (without progress parsing).

# ## 1. Core Step Execution (`scripts/lib/common.sh`)

Modified `flux_run_step()` to intelligently parse and display build
progress:

**Before:**

``` bash
▶ Building llama.cpp
   Elapsed: 45s
   Elapsed: 46s
   done in 120s
```

**After:**

``` bash
▶ Building llama.cpp
   [42%] Building CXX object ggml/src/CMakeFiles/ggml.dir/ggml.cpp.o
   [67%] Linking CXX static library libllama.a
   ✅ done in 120s
```

The function now:

-   Extracts CMake percentage indicators: `[ 45%] Building ...`
-   Parses Docker buildx progress: `#7 [api_server 3/8] RUN ...`
-   Shows Go package compilation:
    `# github.com/mfahsold/fluxibri_core/pkg/...`
-   Detects generic progress: `(150/200)`
-   Falls back to elapsed timer when no progress detected

# ## 2. Build Script Annotations

Added explicit progress markers in build scripts:

**`scripts/bootstrap/setup_llama_cpp.sh`:**

``` bash
echo "▶ Configuring CMake for $arch ..."
cmake -S . -B "build/$arch" ...

echo "▶ Building llama.cpp libraries for $arch (parallel=$cmake_parallel) ..."
cmake --build "build/$arch" --target install --config Release --parallel "$cmake_parallel"

echo "▶ Installing llama.cpp to $install_dir ..."
cmake --install "build/$arch" --prefix "$install_dir"
```

**`scripts/quickstart/build.sh`:**

-   Added `-v` flag to Go builds to emit package-level progress
-   Prefixed major steps with descriptive echo statements
-   Shows parallel worker count for builds

# ## 3. TUI Progress Parsing (`cmd/fluxibri/tui_quickup.go`)

Enhanced the TUI to parse and display new progress indicators:

**New parsers:**

-   CMake percentage: `[ 45%] Building CXX object ...` →
    `"CMake [45%] Building CXX object..."`
-   Go verbose output:
    `# github.com/mfahsold/fluxibri_core/pkg/orchestrator` →
    `"Compiling: pkg/orchestrator"`
-   Step announcements: `▶ Configuring CMake ...` → displayed as current
    step

**Display updates:**

-   Progress bar shows CMake/Docker build percentages
-   Current step label shows what's actively compiling
-   Last update timestamp prevents "frozen" illusion

# # Technical Details

# ## Progress Detection Logic

The enhanced `flux_run_step()` polls the command's output log file every
0.5s and applies regex patterns in priority order:

1.  **CMake:** `\[ *([0-9]+)%\]` → extracts percentage and target
    description
2.  **Docker buildx:** `\#[0-9]+ \[([^]]+) ([0-9]+)/([0-9]+)\]` →
    extracts target name and step counts
3.  **Go build:** `^# github\.com/mfahsold/fluxibri_core/` → extracts
    package path
4.  **Generic:** `\(([0-9]+)/([0-9]+)\)` → calculates percentage from
    ratio
5.  **Keyword:** `(Building|Compiling|Linking|Installing|Configuring)` →
    shows action verb

# ## Streaming Mode Activation

Progress streaming is enabled when:

-   `FLUX_VERBOSE=1` (full command output to stdout)
-   `QUICKSTART_LOG=1` (default in bootstrap, enables log file +
    progress parsing)
-   Standard mode: shows progress updates, full output in log file on
    error

# ## Performance Impact

-   Minimal: 0.5s polling interval, single regex pass per line
-   Log files prevent memory bloat (not accumulated in shell variables)
-   Progress updates use `\r` (carriage return) to overwrite in place

# # Benefits

1.  **User Experience:** Immediate feedback on what's being built
2.  **Debugging:** Easier to identify stuck builds (no output vs. slow
    progress)
3.  **Transparency:** Users can see CMake targets, Go packages, Docker
    layers
4.  **TUI Enhancement:** Rich progress display matches Docker Compose UX
    expectations

# # Compatibility

-   **CLI:** Works in terminals without breaking CI/automation (progress
    on stderr, output in logs)
-   **TUI:** Parses and displays all new formats
-   **Legacy:** Falls back to timer if no progress detected (backward
    compatible)

# # Testing

Manual verification required:

``` bash
./scripts/quickstart.sh --force-build --prebuild-all
# Should show:
# - CMake percentages during llama.cpp build
# - Go package names during CLI build
# - Docker image build steps (if --build-stack)

./fluxibri up --quick
# TUI should show:
# - Current step with descriptive names
# - Progress bars for builds
# - Last update timestamps
```

# # References

-   `scripts/lib/common.sh`: Core `flux_run_step()` implementation
-   `scripts/bootstrap/setup_llama_cpp.sh`: CMake progress annotations
-   `scripts/quickstart/build.sh`: Go build verbose mode
-   `cmd/fluxibri/tui_quickup.go`: Progress parsing and display
-   `AGENTS.md`: Documents new build progress behavior

# # Changelog Entry

``` markdown
# ## Changed
- **Build Progress Visibility (BUILD-007)**: Enhanced `quickstart.sh` and TUI to display real-time build progress instead of just elapsed time. Shows CMake compilation percentages, Go package names, Docker build steps, and installation progress. Falls back to timer for commands without progress indicators.
```
