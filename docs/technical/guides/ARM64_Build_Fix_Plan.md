---
title: ARM64 Build Fix Plan
summary: Steps to resolve cross-platform build and test failures.
updated: 2027-07-21
---

*A nimble hummingbird balances on two branches, bridging arm64 and amd64.*

This short plan consolidates the root causes found in the build analysis and provides a consistent way to build for both architectures.

## Issues
- Missing static libraries `libllama.a` and `libggml*.a` for arm64.
- Inconsistent `pkg-config` paths leading to unresolved `llama` dependency.
- Redis container health checks failing due to differing names.
- Tests leaking `.env` variables, causing path miscalculations.

## Fix overview
1. **Unified CMake install**: use `scripts/setup_llama_cpp.sh --arch amd64,arm64` and pass a fixed install prefix. Copy `llama.pc` to `build/<arch>/install/lib/pkgconfig`.
2. **Pkg-config environment**: export `PKG_CONFIG_PATH` from `local_env/llama_env.sh` and ensure `fluxibri devstack` writes this file.
3. **CGO flags**: source `local_env/llama_env.sh` before running Go tests. Ensure `CGO_LDFLAGS` uses the `-l:` syntax for the static archives.
4. **Redis detection fallback**: accept `redis-stack` or `flux-redis` and skip container checks when a local `redis-server` is running.
5. **Test hygiene**: unset model path variables and ignore `.env` in path tests to avoid cross-talk.

## Next steps
- Add CI jobs that build and test on both amd64 and arm64.
- Extend `check_prereqs` to verify cross compilers and `pkg-config`.
- Document the above in the README and Quickstart guides.
