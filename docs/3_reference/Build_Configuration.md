---
title: "Build Configuration"
summary: "Build Configuration documentation for Fluxibri."
updated: 2026-03-07
---

# Build Configuration

Fluxibri supports configurable parallel build settings to optimize
compilation performance across different hardware configurations.

# # Parallel Build Settings

# ## MAKE_JOBS

Controls the number of parallel jobs used during compilation.

**Default**: `0` (auto-detect via `nproc` or `sysctl -n hw.ncpu`)

**Configuration hierarchy** (highest to lowest precedence): 1.
Environment variable: `export MAKE_JOBS=8` 2. `.env.local` file:
`MAKE_JOBS=8` 3. `config.toml` file: `MAKE_JOBS = 8` 4. `.env` file:
`MAKE_JOBS=8` 5. Auto-detection (default)

**Example**:

``` bash
# Use all available cores (auto-detect)
MAKE_JOBS=0

# Limit to 4 cores (useful for thermal management or background builds)
MAKE_JOBS=4

# Use all cores minus 2 (keep system responsive)
MAKE_JOBS=$(($(nproc) - 2))
```

# ## CMAKE_BUILD_PARALLEL_LEVEL

Controls the parallel level specifically for CMake builds (llama.cpp
compilation).

**Default**: `0` (uses `MAKE_JOBS` value)

**Configuration hierarchy**: Same as `MAKE_JOBS`

**Example**:

``` bash
# Use MAKE_JOBS value (recommended)
CMAKE_BUILD_PARALLEL_LEVEL=0

# Override with specific value for CMake
CMAKE_BUILD_PARALLEL_LEVEL=6
```

# # Configuration Methods

# ## Method 1: Environment Variable (Temporary)

``` bash
export MAKE_JOBS=8
./scripts/quickstart.sh --build-only
```

# ## Method 2: .env.local (Per-Machine Persistent)

Create or edit `.env.local`:

``` bash
# Optimize for 12-core CPU, but leave 2 cores free
MAKE_JOBS=10
CMAKE_BUILD_PARALLEL_LEVEL=10
```

# ## Method 3: config.toml (Repository-Wide)

Edit `config.toml`:

``` toml
# Build configuration
MAKE_JOBS = 8
CMAKE_BUILD_PARALLEL_LEVEL = 8
```

# # Performance Tips

# ## Optimal Settings by Hardware

**High-end workstation** (16+ cores, 32+ GB RAM):

``` bash
MAKE_JOBS=0  # Use all cores
```

**Mid-range desktop** (8-12 cores, 16 GB RAM):

``` bash
MAKE_JOBS=$(($(nproc) - 2))  # Leave 2 cores for system
```

**Laptop/thermal-constrained** (4-8 cores):

``` bash
MAKE_JOBS=4  # Limit to prevent thermal throttling
```

**Raspberry Pi / embedded** (4 cores, limited RAM):

``` bash
MAKE_JOBS=2  # Conservative to avoid OOM
```

# ## Memory Considerations

Each parallel compilation job requires approximately **1-2 GB RAM** for
C++ builds.

**Formula**:

``` bash
MAKE_JOBS = min(CPU_CORES, RAM_GB / 2)
```

**Example** (8 cores, 8 GB RAM):

``` bash
MAKE_JOBS=4  # 8 GB / 2 = 4 max jobs
```

# ## Thermal Management

For laptops or passively-cooled systems:

``` bash
# Monitor CPU temperature during build
watch -n 1 sensors

# Reduce parallelism if temperature exceeds 80°C
MAKE_JOBS=2
```

# # Troubleshooting

# ## Build crashes with "out of memory"

**Symptom**: Build process killed by OOM killer

**Solution**: Reduce `MAKE_JOBS`:

``` bash
MAKE_JOBS=$(($(nproc) / 2))
./scripts/quickstart.sh --force-build --prebuild-all
```

# ## Build not using all cores

**Diagnostic**:

``` bash
# Check current setting
go run ./cmd/config_helper make_jobs

# Monitor during build
htop  # or top
```

**Solution**: Ensure `MAKE_JOBS=0` (auto-detect) or set explicitly:

``` bash
MAKE_JOBS=$(nproc)
```

# ## Slow incremental builds

**Solution**: Ensure `ccache` is installed and enabled:

``` bash
# Install ccache (Debian/Ubuntu)
sudo apt install ccache

# Verify it's being used
./scripts/quickstart.sh --build-only 2>&1 | grep ccache
```

# # Implementation Details

Build parallelism is managed via:

1.  **Viper configuration**: `pkg/config/config.go` provides
    `MakeJobs()` and `CMakeBuildParallelLevel()` helpers
2.  **Shell integration**: `scripts/bootstrap/setup_llama_cpp.sh`
    queries config via `cmd/config_helper`
3.  **Environment propagation**: Sets `CMAKE_BUILD_PARALLEL_LEVEL` and
    `MAKEFLAGS` for subprocesses

**Config hierarchy** (as per AGENTS.md):

    ENV vars > .env.local > config.toml > .env > viper.SetDefault() (code defaults)

# # See Also

-   [AGENTS.md](../../../AGENTS.md) - Environment configuration patterns
-   [LLM_Inference_Stack_Guide.md](LLM_Inference_Stack_Guide.md) - llama.cpp and llama-box build details
-   [Config_Pattern_Comparison.md](Config_Pattern_Comparison.md) - Viper usage patterns
