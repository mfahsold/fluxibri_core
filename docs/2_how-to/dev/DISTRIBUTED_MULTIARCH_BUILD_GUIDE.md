---
title: "Distributed Multi-Arch Build Guide (Redirect)"
summary: "Pointer to canonical build guide maintained in docs/3_reference"
updated: 2026-01-09
redirect: ../../3_reference/Multi_Arch_Build_Complete_Reference.md
---

# Distributed Multi-Arch Build Guide

The canonical, detailed guide for distributed multi-architecture builds is maintained at:

[Multi-Arch Build Complete Reference](../../3_reference/Multi_Arch_Build_Complete_Reference.md)

This page is a short pointer for quick navigation; please use the reference guide for full instructions, troubleshooting steps, and canonical scripts.

```bash
# Ensure builder exists (distributed buildkit)
make -C deploy/k3s mcp-builder-ensure

# Build multi-arch image and push
docker buildx build \
  --platform linux/amd64,linux/arm64 \
  -t 192.168.1.12:5000/<image>:<tag> \
  --push .
```

See also:
- [Multi-Arch Build Quickref](../3_reference/Multi_Arch_Build_Complete_Reference.md)
- [DISTRIBUTED_MULTIARCH_BUILD_GUIDE.md (legacy)](../../docs/2_how-to/deploy/Registry_TLS_Distributed_Build_Guide.md)
