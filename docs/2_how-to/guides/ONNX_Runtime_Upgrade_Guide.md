---
title: "ONNX Runtime Upgrade Guide"
updated: 2026-01-09
---

# ONNX Runtime Upgrade Guide

This guide documents the process of upgrading ONNX Runtime to fix API
version mismatches between the Go bindings and system libraries.

# # Problem Overview

# ## Symptoms

When running code that uses the ONNX Runtime Go bindings, you may
encounter:

    ❌ InitializeEnvironment failed: Platform-specific initialization failed: Error setting ORT API base: 2

Detailed error message:

    The requested API version [22] is not available, only API versions [1, 21] are supported in this build.
    Current ORT Version is: 1.21.0

# ## Root Cause

The `onnxruntime_go` v1.21.0 package requires ONNX Runtime C API version
22 (1.22.0+), but the system has an older version (e.g., 1.21.0 from
Ubuntu repositories).

**Version Compatibility Matrix**:

  ------------------------------------------------------------------------
  onnxruntime_go Version Required ONNX Runtime C   Minimum Runtime Version
                         API                       
  ---------------------- ------------------------- -----------------------
  v1.21.0 (latest)       v22                       1.22.0

  v1.20.0                v21                       1.21.0

  v1.19.0                v20                       1.20.0
  ------------------------------------------------------------------------

# # Solution: Upgrade ONNX Runtime

# ## Option 1: Automated Installation Script (Recommended)

We've created an automated installation script that downloads and
installs the correct ONNX Runtime version:

``` bash
# Install ONNX Runtime 1.22.0 (default)
./scripts/install_onnxruntime.sh

# Or specify a different version
./scripts/install_onnxruntime.sh 1.23.0
```

**Script Features**: - Automatic architecture detection
(aarch64/x86_64) - Downloads from official GitHub releases - Installs to
`/usr/local/lib` (libraries) and `/usr/local/include/onnxruntime`
(headers) - Updates library cache with `ldconfig` - Runs verification
test if gcc is available

# ## Option 2: Manual Installation

1.  **Download ONNX Runtime**:

    ``` bash
    VERSION=1.22.0
    ARCH=$(uname -m)
    wget https://github.com/microsoft/onnxruntime/releases/download/v${VERSION}/onnxruntime-linux-${ARCH}-${VERSION}.tgz
    ```

2.  **Extract and Install**:

    ``` bash
    tar xzf onnxruntime-linux-${ARCH}-${VERSION}.tgz
    cd onnxruntime-linux-${ARCH}-${VERSION}

# Install libraries
    sudo cp lib/libonnxruntime.so.${VERSION} /usr/local/lib/
    sudo ln -sf libonnxruntime.so.${VERSION} /usr/local/lib/libonnxruntime.so.1
    sudo ln -sf libonnxruntime.so.1 /usr/local/lib/libonnxruntime.so

# Install headers
    sudo mkdir -p /usr/local/include/onnxruntime
    sudo cp include/onnxruntime/core/session/*.h /usr/local/include/onnxruntime/

# Update library cache
    sudo ldconfig
    ```

3.  **Verify Installation**:

    ``` bash
# Check library is found
    ldconfig -p | grep onnxruntime

# Should show:
# libonnxruntime.so.1 (libc6,AArch64) => /usr/local/lib/libonnxruntime.so.1
# libonnxruntime.so (libc6,AArch64) => /usr/local/lib/libonnxruntime.so
    ```

# # Code Fixes Required

# ## 1. Fix Generate() Method Signature

The `Generate()` method in `pkg/llm_service/onnx.go` must accept a
`context.Context` parameter:

``` go
// Before:
func (o *onnxService) Generate(prompt string, _ GenerateOptions, cb func(string) bool) error

// After:
func (o *onnxService) Generate(ctx context.Context, prompt string, _ GenerateOptions, cb func(string) bool) error {
    // ... existing code ...

    // Add context cancellation check in generation loop:
    for {
        select {
        case <-ctx.Done():
            return ctx.Err()
        default:
        }
        // ... rest of loop ...
    }
}
```

# ## 2. Fix Close() Method

Replace undefined function call with proper cleanup:

``` go
// Before:
func (o *onnxService) Close() error {
    if o.session != 0 {
        c.ORT_ReleaseSession(o.session)  // ❌ undefined
    }
    return nil
}

// After:
func (o *onnxService) Close() error {
    if o.session != nil {
        o.session.Destroy()
        for _, v := range o.past {
            if v != nil {
                v.Destroy()
            }
        }
        ort.DestroyEnvironment()
    }
    return nil
}
```

# ## 3. Add Context Import

``` go
import (
    "context"  // Add this
    // ... other imports ...
)
```

# # Building with ONNX Support

# ## Local Build

``` bash
# Set library path
export LD_LIBRARY_PATH=/usr/local/lib:$LD_LIBRARY_PATH

# Build with ONNX tags
CGO_ENABLED=1 go build -tags "embed_grpc,onnx" -o embed_server ./cmd/embed_server
```

# ## Docker Configuration

Update `docker-compose.yml` to mount the ONNX Runtime library:

``` yaml
embed_server:
  environment:
    LD_LIBRARY_PATH: /usr/local/lib:/usr/lib/aarch64-linux-gnu:/lib/aarch64-linux-gnu
  volumes:
    - /usr/local/lib:/usr/local/lib:ro
    - /usr/lib/aarch64-linux-gnu:/usr/lib/aarch64-linux-gnu:ro
    - /lib/aarch64-linux-gnu:/lib/aarch64-linux-gnu:ro
```

# # Verification

# ## 1. Test ONNX Runtime Initialization

Create a simple test file:

``` go
// test_onnx.go
package main

import (
    "fmt"
    ort "github.com/yalue/onnxruntime_go"
)

func main() {
    fmt.Println("Testing ONNX Runtime initialization...")

    err := ort.InitializeEnvironment()
    if err != nil {
        fmt.Printf("❌ InitializeEnvironment failed: %v\n", err)
        return
    }
    fmt.Println("✅ ONNX Runtime initialized successfully!")

    ort.DestroyEnvironment()
    fmt.Println("✅ ONNX Runtime destroyed successfully!")
}
```

Run with:

``` bash
LD_LIBRARY_PATH=/usr/local/lib go run test_onnx.go
```

Expected output:

    Testing ONNX Runtime initialization...
    ✅ ONNX Runtime initialized successfully!
    ✅ ONNX Runtime destroyed successfully!

# ## 2. Check embed_server Logs

After starting the stack, verify ONNX backend is loaded:

``` bash
docker logs compose-embed_server-1 2>&1 | grep -E "backend|ONNX|✅"
```

Expected output:

``` json
{"msg":"🔧 embed_server backend selection: requested=llama.cpp, modelPath=/models/embeddings/all-MiniLM-L6-v2_quantized.onnx"}
{"msg":"✅ embed_server: using ONNX runtime backend"}
```

# ## 3. Test End-to-End Embedding Pipeline

``` bash
./fluxibri ask "What is machine learning?"
```

Check orchestrator logs:

``` bash
docker logs compose-orchestrator-1 2>&1 | grep -E "QUERY_EMBEDDING|embeddings_available"
```

Expected output:

``` json
{"msg":"✅ Using gRPC embedder at embed_server:8125"}
{"msg":"[QUERY_EMBEDDING] Query embedding computed","embedding_dims":384}
{"msg":"latent embeddings status","embeddings_available":true,"will_apply_evidence_gating":true}
```

# # Troubleshooting

# ## Library Not Found at Runtime

**Symptom**:
`error while loading shared libraries: libonnxruntime.so.1: cannot open shared object file`

**Solution**:

``` bash
# Check LD_LIBRARY_PATH includes /usr/local/lib
echo $LD_LIBRARY_PATH

# If not set, export it
export LD_LIBRARY_PATH=/usr/local/lib:$LD_LIBRARY_PATH

# For Docker, verify environment in compose file
docker exec compose-embed_server-1 env | grep LD_LIBRARY_PATH
```

# ## Wrong Version Installed

**Symptom**: Still getting "API version \[22\] is not available" after
upgrade

**Check installed version**:

``` bash
strings /usr/local/lib/libonnxruntime.so.1 | grep -i "onnxruntime version"
```

**Reinstall correct version**:

``` bash
./scripts/install_onnxruntime.sh 1.22.0
```

# ## Multiple ONNX Runtime Versions Conflict

**Symptom**: Unpredictable behavior, sometimes works, sometimes fails

**Check for duplicates**:

``` bash
ldconfig -p | grep onnxruntime
dpkg -l | grep onnxruntime
```

**Solution**: Remove system packages, keep only /usr/local version:

``` bash
sudo apt remove libonnxruntime1.21
sudo ldconfig
```

# # Best Practices

1.  **Always Use Latest Dependencies**: When faced with version
    mismatch, upgrade the runtime library rather than downgrading the Go
    package

    - Maintains compatibility with latest features
    - Better security patches
    - Aligns with project philosophy: "we should always try to use the
        newest version of our third party dependencies"

2.  **Use Automated Scripts**: The `install_onnxruntime.sh` script
    ensures consistent installation across environments

3.  **Version Pinning**: Document the exact ONNX Runtime version in
    deployment docs to ensure reproducibility

4.  **Integration Testing**: Always test the full pipeline (build →
    container → query) after ONNX Runtime changes

# # References

-   **ONNX Runtime Releases**:
    https://github.com/microsoft/onnxruntime/releases
-   **onnxruntime_go Package**: https://github.com/yalue/onnxruntime_go
-   **API Compatibility**: See onnxruntime_go README for version matrix
-   **Installation Script**: `scripts/install_onnxruntime.sh`
-   **Changelog Entry**: CHANGELOG.md (2025-10-14)
