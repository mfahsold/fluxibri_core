---
title: "Build Best Practices"
summary: "Build Best Practices documentation for Fluxibri."
updated: 2025-12-19
---

*A nimble hummingbird stitches branches across architectures.*

This guide summarises best practices for producing cross-platform
binaries and container images. Use it alongside
[Multi_Arch_Build.md](Multi_Arch_Build.md) and
[LlamaCPP_Setup.md](../../archive/docs/LlamaCPP_Setup_2025-12-19.md).

# # Buildx entitlements

-   Buildx v0.20 or newer checks filesystem privileges when using cache
    mounts. Export `BUILDX_BAKE_ENTITLEMENTS_FS=0` or call
    `docker buildx bake --allow=fs=$CACHE_DIR`.

-   Set `BUILDX_BAKE_ENTITLEMENTS_FS=1` to also enable `network.host`
    and `security.insecure`.

-   Set `$HOME` before invoking Buildx so cache directories are
    writable. The helper defaults to `/tmp` when unset.

-   Enable a **remote cache** so cold builds fetch layers from the
    registry. Add the following to `docker-bake.hcl`:

    ``` hcl
    target "*" {
      cache-to = ["type=registry,ref=ghcr.io/fluxibri/buildcache,mode=max"]
      cache-from = ["type=registry,ref=ghcr.io/fluxibri/buildcache"]
    }
    ```

    Run `docker buildx bake` to push and pull cached layers
    automatically.

-   Verify every target uses `context = "."` in `docker-bake.hcl`. This
    keeps all images anchored to the repository root and avoids path
    surprises.

# # Rebuilding `libllama.a`

-   Run `scripts/setup_llama_cpp.sh --arch amd64` or `--arch arm64` to
    compile `third_party/llama.cpp`.
-   `make deps` now calls this script automatically when the submodule
    is missing.
-   Source `local_env/llama_env.sh` after each build to export
    `CGO_CFLAGS` and `CGO_LDFLAGS`.
-   Install `aarch64-linux-gnu-gcc` on x86 hosts and
    `x86_64-linux-gnu-gcc` on ARM hosts for cross builds.
-   Verify `third_party/llama.cpp/build/<arch>/install/lib/libllama.a`
    exists before compiling the Go binaries.
-   Run `scripts/check_prereqs.sh` before `make check-prereqs`. The
    helper builds itself when missing and ensures the Redis container is
    healthy.

# # Devstack validation

-   `fluxibri devstack --build` compiles the stack and starts Redis
    automatically.
-   Add `RUN_TESTS=1` to run `go test ./...` after the stack launches.
-   `scripts/verify_build.sh` bundles these steps for quick diagnostics.

*Takeaway: A consistent environment and explicit Buildx permissions keep
multi-platform builds humming.*
