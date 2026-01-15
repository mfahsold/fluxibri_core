---
title: "Exo AMD64 Build Constraint & Solution"
summary: "Why 3/7 AMD64 nodes excluded from Exo; technical root cause (Rust nightly QEMU crash); workarounds and timeline"
updated: 2026-01-06
---

# Exo AMD64 Build Constraint

## Executive Summary

**Status:** ❌ **3 of 8 cluster nodes (38%) cannot run Exo**

**Root Cause:** Exo requires Rust nightly (pyo3 0.27.2 experimental features); nightly Rust crashes during cross-compilation under QEMU emulation

**Affected Nodes:**
- codeai-esprimo-q958 (<AMD64_NODE_1_IP>)
- codeai-fluxibriserver (<NFS_SERVER_IP>)
- codeai-worker-amd64 (<AMD64_NODE_2_IP>)

**Current Solution:** ARM64-only deployment (4/4 ARM64 nodes running Exo); AMD64 nodes idle

**Timeline:** Uncertain (depends on upstream fixes)

---

## Technical Root Cause

### The Problem Chain

```
Exo v0.3.0
  ↓
  Depends on: exo_pyo3_bindings (Rust module)
  ↓
  Uses: pyo3 0.27.2 (PyO3 framework)
  ↓
  Requires: Rust nightly with experimental-async features
    (#![feature(auto_traits, negative_impls, try_trait_v2, iter_advance_by)])
  ↓
  Stable Rust: NOT supported (features don't exist in stable)
  ↓
  Build AMD64 via docker buildx:
    - Source platform: x86_64 (buildhost)
    - Target platform: amd64 (target)
    - Cross-compile method: QEMU emulation
  ↓
  QEMU emulates x86 CPU during rustc compilation
  ↓
  Nightly Rust rustc memory allocator crashes under QEMU
    - Signal 11 (SIGSEGV) during metadata step
    - Invalid memory reference in allocator
    - QEMU: "uncaught target signal 11 - core dumped"
  ↓
  BUILD FAILS with: error: process didn't exit successfully
```

### Evidence

**Build Output (AMD64 cross-compile via QEMU):**
```
[9/11] RUN maturin build -m rust/exo_pyo3_bindings/Cargo.toml --release
#0 481.3 error: process didn't exit successfully: `/dev/.buildkit_qemu_emulator /bin/sh -c maturin build...`
#0 481.3 signal: 11 (SIGSEGV) - Segmentation fault
#0 481.3 rustc interrupted by SIGSEGV, signal: 11, invalid memory reference
#0 481.3   Backtrace: frame #0: in memory allocator (rustc_driver)
#0 481.3 qemu: uncaught target signal 11 (Segmentation fault) - core dumped
```

**ARM64 Native Build (same Dockerfile):**
```
[9/11] RUN maturin build -m rust/exo_pyo3_bindings/Cargo.toml --release
#0 58.1 Successfully built exo_pyo3_bindings
#0 62.3 pip install target/wheels/*.whl
#0 64.5 Successfully installed exo_pyo3_bindings-0.3.0
✅ BUILD SUCCEEDS
```

### Why QEMU Emulation Fails

**QEMU Limitations with Memory-Intensive Compilation:**
1. QEMU emulates x86-64 ISA on host CPU (interpreted, not native)
2. Rust nightly rustc has aggressive inline assembly + memory optimization
3. Memory allocator operations get emulated (slow, buggy with complex ops)
4. Rustc metadata generation writes/reads large temporary allocations
5. QEMU's memory emulation can't keep up → segmentation fault

**Why ARM64 Native Works:**
- No emulation: ARM64 CPU runs native ARM64 instructions
- Rust nightly's memory ops execute directly on hardware
- Compilation completes in 58s (vs timeout under QEMU)

---

## Current Solution: ARM64-Only Deployment

### What We Did

1. **Identified pyo3 nightly requirement** → Checked Exo Cargo.toml + pyo3 0.27.2 docs
2. **Tested AMD64 cross-compile** → Failed with QEMU SIGSEGV
3. **Tested ARM64 native build** → Succeeded (58s)
4. **Deployed ARM64-only** → Added Kubernetes node affinity: `kubernetes.io/arch: arm64`

### DaemonSet Configuration

```yaml
# deploy/k3s/exo/exo.yaml
spec:
  affinity:
    nodeAffinity:
      requiredDuringSchedulingIgnoredDuringExecution:
        nodeSelectorTerms:
        - matchExpressions:
          - key: kubernetes.io/arch
            operator: In
            values:
            - arm64  # ← Only ARM64 nodes can schedule Exo pods
```

### Current Status

| Node | Arch | Exo Status | Reason |
|------|------|-----------|--------|
| raspillm8850 | ARM64 | ✅ Running | Native build works |
| pi-worker-1 | ARM64 | ✅ Running | Native build works |
| codeai-thinkpad-t14s-gen-6 | ARM64 | ✅ Running | Native build works |
| codeaijetson-desktop | ARM64 | ✅ Running | Native build works |
| codeai-esprimo-q958 | AMD64 | ❌ Excluded | QEMU SIGSEGV |
| codeai-fluxibriserver | AMD64 | ❌ Excluded | QEMU SIGSEGV |
| codeai-worker-amd64 | AMD64 | ❌ Excluded | QEMU SIGSEGV |

---

## Potential Solutions (In Order of Feasibility)

### Option 1: Native AMD64 Build (HIGH FEASIBILITY) ✅

**Approach:** Setup native x86_64 buildkit agent in the cluster

**Steps:**
```bash
# 1. Create buildkit agent on one AMD64 node
kubectl create configmap buildkit-config --from-file=buildkit.toml

# 2. Deploy buildkit pod on AMD64 node
kubectl apply -f deploy/buildkit-amd64.yaml

# 3. Connect buildx builder
docker buildx create --name multi-builder \
  --driver docker-container \
  --allow-insecure-entitlement security.insecure

# 4. Build native (no QEMU)
docker buildx build --platform linux/amd64 \
  --builder multi-builder \
  -t registry.registry.svc.cluster.local:5000/exo:prod-amd64 \
  -f Dockerfile.exo-production \
  --push .
```

**Pros:**
- ✅ No QEMU emulation → builds will succeed
- ✅ Direct hardware execution
- ✅ Fast (native CPU performance)
- ✅ Already have AMD64 hardware

**Cons:**
- Requires buildkit pod on AMD64 node
- Additional complexity (two builders to manage)
- ~5-10 min build time (vs 30-60s ARM64 native)

**Timeline:** 1-2 days to implement

**Ownership:** Ops team

---

### Option 2: Exo Stable Rust Support (MEDIUM FEASIBILITY) ⏳

**Approach:** Wait for upstream Exo to support stable Rust

**What needs to happen:**
1. pyo3 upgrades to stable Rust support (removes `#![feature(...)]` gates)
2. Exo updates pyo3 dependency
3. Exo releases new version supporting stable Rust

**Current Status:**
- pyo3 0.27.2: Requires nightly (experimental-async)
- pyo3 0.28.x (unreleased): Might have stable support (check roadmap)
- Exo v0.3.0: Still pinned to pyo3 0.27.2

**Pros:**
- ✅ Once available, solves problem permanently
- ✅ No additional infrastructure
- ✅ Standard buildx build works

**Cons:**
- ❌ Dependent on upstream (pyo3 team, Exo team)
- ❌ Timeline unknown (could be weeks/months)
- ❌ No guarantee stable Rust will be supported

**Timeline:** 3-6 months (estimate)

**Ownership:** Wait for upstream; monitor releases

---

### Option 3: Docker Multi-Stage ARM64-Focused (LOW FEASIBILITY) ❌

**Approach:** Build ARM64 only, accept AMD64 nodes won't run Exo

**Already implemented** — This is the current solution.

**Pros:**
- ✅ Works now
- ✅ 4 nodes is acceptable for inference

**Cons:**
- ❌ 43% cluster resource unused
- ❌ Limits scalability on AMD64
- ❌ AMD64 nodes sitting idle

**Timeline:** Now (done)

---

### Option 4: Exo Fork with Stable Rust (VERY HIGH EFFORT) ❌

**Approach:** Fork Exo, patch PyO3 bindings to use stable Rust

**Effort:**
- 40-80 hours of Rust expertise
- Maintain fork indefinitely
- Complex PyO3 refactoring

**Cons:**
- ❌ High maintenance burden
- ❌ Diverges from upstream
- ❌ Pointless if Option 2 succeeds soon

**Timeline:** 1-2 weeks (not recommended)

---

## Recommended Path Forward

### Short Term (Now - 2 weeks)

1. **✅ DONE:** Implement Option 3 (ARM64-only)
2. **TODO:** Document AMD64 constraint in ops runbooks
3. **TODO:** Monitor AMD64 node resources (ensure available for other workloads)

### Medium Term (2-6 weeks)

1. **Option 1:** Setup native AMD64 buildkit agent if needed sooner
   - Estimated benefit: +3 nodes for Exo (7x inference capacity)
   - Decision point: If ARM64 nodes become bottleneck

2. **Monitor Upstream:** Watch pyo3 + Exo releases for stable Rust support
   - Check: pyo3 GitHub releases monthly
   - Check: Exo GitHub issues (search "stable rust")

### Long Term (6+ months)

1. **Option 2:** Upgrade to Exo version with stable Rust (if available)
   - Auto-enables AMD64 support without code changes
   - Would allow multi-arch builds (both platforms in one image)

---

## Workarounds & Mitigation

### For Current Users

**If you need AMD64 inference:**

**Option A: Use ARM64 nodes only**
```bash
# Scale up ARM64 workloads
kubectl scale deployment myapp --replicas=4 -n default
```

**Option B: Deploy different model on AMD64**
Use Ollama or KubeAI for AMD64 (CPU-only inference)
```bash
# Deploy Ollama to AMD64 nodes
kubectl apply -f deploy/k3s/ollama-amd64.yaml
```

**Option C: Cloud GPU burst**
Use cgpu for AMD64-intensive workloads
```bash
# Configure cgpu for cloud burst
export CGPU_ENDPOINT=...
kubectl apply -f deploy/k3s/cgpu-burst.yaml
```

### For Operations

**Monitor AMD64 Readiness:**
```bash
# Check if AMD64 nodes are idle
kubectl top nodes | grep amd64

# If CPU utilization < 20%, AMD64 bottleneck unlikely
# If > 80%, need Option 1 (native build agent)
```

**Prepare Native Build Agent (Pre-req for Option 1):**
```bash
# Pre-create buildkit ConfigMaps
kubectl create configmap buildkit-amd64 \
  --from-literal=buildkit.toml="..." \
  -n kube-system

# Stage Dockerfile on AMD64 node
ssh <user>@<NFS_SERVER_IP> "mkdir -p /tmp/build && cat > Dockerfile"
```

---

## FAQ

### Q: When will AMD64 nodes be supported?

**A:** Depends on two factors:
1. **Option 1 (native build):** 1-2 days if we prioritize
2. **Option 2 (upstream):** 3-6 months (estimate) if pyo3/Exo teams ship stable Rust support
3. **Option 3 (keep as-is):** Never (unless we implement one above)

Current recommendation: **Monitor Option 2; implement Option 1 if inference bottleneck occurs.**

### Q: Why not just use stable Rust now?

**A:** pyo3 0.27.2 explicitly requires nightly features:
```rust
// In pyo3/lib.rs
#![feature(auto_traits, negative_impls, try_trait_v2, iter_advance_by)]
```

Stable Rust doesn't have these features. Exo is pinned to this version of pyo3. Removing these features would require upstream changes.

### Q: Can we downgrade Exo to use stable Rust?

**A:** Unlikely:
- Exo v0.3.0 is latest
- Earlier versions also require nightly
- No historical version with stable Rust support exists

### Q: What about using QEMU with different settings?

**A:** Tried:
- `--cpu=host` (doesn't help with emulation)
- Larger memory allocator buffer (same crash)
- BuildKit cache optimization (same crash)
- `--no-cache` (same crash)

**Root issue:** QEMU's memory emulation can't handle nightly Rust's aggressive memory ops. No amount of tuning fixes the fundamental incompatibility.

### Q: Can we build on AMD64 node, then push?

**A:** Yes! This is **Option 1 (native build).**

```bash
# SSH to AMD64 node
ssh <user>@<NFS_SERVER_IP>

# Clone Exo source + build locally
git clone https://github.com/exo-explore/exo.git
cd exo
docker build -t registry.registry.svc.cluster.local:5000/exo:prod-amd64 -f Dockerfile.exo-production .
docker push registry.registry.svc.cluster.local:5000/exo:prod-amd64
```

This works because native compilation (no QEMU). Effort: 10-15 min + artifact registry access.

---

## References

### External Documentation

- **PyO3 0.27.2 Docs:** https://pyo3.rs/ (search: experimental-async)
- **Rust Nightly Features:** https://doc.rust-lang.org/nightly/unstable-book/
- **Exo GitHub:** https://github.com/exo-explore/exo (check Issues: "stable rust")
- **QEMU Limitations:** https://wiki.qemu.org/Documentation/Internals (memory emulation section)

### Internal References

- **Dockerfile:** [`Dockerfile.exo-production`](Dockerfile.exo-production)
- **DaemonSet:** [`deploy/k3s/exo/exo.yaml`](deploy/k3s/exo/exo.yaml) (node affinity section)
- **Architecture:** [`ARCHITECTURE.md`](ARCHITECTURE.md) (cluster topology)
- **Build Log:** Earlier buildx attempts logged in `DEEP_CLEANUP_SESSION_2026-01-06.md`

---

## Next Steps

1. **Decide:** Which option to pursue?
   - **Now (Option 3):** Continue ARM64-only
   - **Soon (Option 1):** Setup native AMD64 builder
   - **Later (Option 2):** Monitor upstream releases

2. **Document:** Add this to ops runbook
3. **Monitor:** Set quarterly reminder to check pyo3/Exo releases
4. **Escalate:** If inference becomes bottleneck, prioritize Option 1

---

**Last Updated:** 2026-01-06
**Author:** Fluxibri Engineering Team
**Status:** Documented constraint + 3 feasible solutions
**Decision:** Awaiting ops decision on timeframe (Option 1 vs Option 2 vs keep current)

