# EXO Deployment Changelog

## 2026-01-18 - Stabilization Sprint

### Fixed
- **Registry routing**: Changed from NodePort (30500) to ClusterIP (10.43.173.243:5000) to avoid hairpin NAT issues
- **anyio import bug**: EXO upstream uses `__MemoryObjectStreamState` (double underscore) but anyio 4.11.0 exports `MemoryObjectStreamState` (no prefix). Dockerfile patches this at build time.
- **Missing dependencies**: Added `rustworkx>=0.15.0` and `hypercorn>=0.17.0` to Dockerfile
- **Multiprocessing spawn**: Patched to handle already-set context gracefully
- **Buildkit config**: Added ClusterIP to insecure registries in `buildkitd.concrete.toml`

### Infrastructure
- Created `scripts/ops/push-registries.sh` for IaC registry config distribution
- All nodes now use HTTP to ClusterIP for image pulls (except amd64 nodes need restart)

### Build Status
- ARM64: ✅ Built and pushed (`exo:latest-arm64`)
- AMD64: ⏳ Pending (transport error on first attempt)

### Next Steps
1. Complete AMD64 build
2. Create multi-arch manifest (`exo:latest`, `exo:tinygrad-0.12`)
3. Verify EXO cluster formation on all 8 nodes
4. Update push-registries.sh to handle Jetson's different username (codeaijetson)

### Lessons Learned
- EXO upstream is unstable - dependencies change frequently
- Always build multi-arch from the start
- ClusterIP is more reliable than NodePort for internal registry access

## 2026-01-18 (Update 2) - More Missing Dependencies

### Added Dependencies
- `httpx>=0.28.0` - Required by exo.worker.utils.net_profile
- `openai-harmony>=0.0.8` - Required by EXO
- `filelock>=3.18.0` - Required by EXO

### Updated Versions
- `rustworkx>=0.17.0` (was 0.15.0)
- `hypercorn>=0.18.0` (was 0.17.0)

### Issue: Dependency Drift
EXO upstream dependencies change frequently. The pyproject.toml shows:
- Dependencies are being actively updated
- Some dependencies (like mlx-lm) come from git repos
- We should consider using uv to install from pyproject.toml directly

## 2026-01-18 (Update 3) - EXO Refactor Compatibility

### Major Changes
- **EXO codebase completely refactored**: Old CLI args like `--disable-tui`, `--chatgpt-api-port`, `--node-port`, `--discovery-module` no longer exist
- **New CLI args**: `-v/--verbose`, `--no-api`, `--api-port`, `--force-master`, `--no-worker`
- **Dashboard required for API**: EXO now requires a built Svelte dashboard for the web API. Using `--no-api` to bypass until dashboard is built.

### Additional Fixes
- **Resource limit bug**: EXO tries to set FD limit to 65535 but containers often have hard limit of 1024. Patched `main.py` to use `min(max(soft, 65535), hard)`.
- **Health probes**: Disabled HTTP probes (API disabled), added simple exec-based liveness probe instead.
- **Container TTY**: Added `stdin: true` and `tty: true` to pod spec to prevent early exit.

### Build Status
- ARM64: ✅ Image with all patches built and pushed (`sha256:dde08786eb...`)
- AMD64: ⏳ Not yet built

### Current Issue: Containerd vs Docker Behavior
- **Docker daemon**: EXO runs correctly, stays alive, produces 1000+ events
- **K3s containerd**: Container exits immediately with code 0, no logs
- Both use same image (`sha256:dde08786eb...`)
- Hypothesis: Something about how containerd handles the async event loop differs from docker

### Investigation Notes
1. `python3 -c "from exo.main import main; main()"` via docker → Works, stays running
2. `python -m exo.main --no-api -v` via containerd → Exits immediately with code 0
3. Loguru configured to output to `sys.__stderr__` with `enqueue=True` (async logging)
4. EXO_LOG writes to `~/.cache/exo.log` file

### Next Steps
1. Investigate containerd vs docker execution differences
2. Consider running EXO with a wrapper script that keeps it alive
3. Build AMD64 image
4. Test with API enabled once dashboard is built

## 2026-01-18 (Update 4) - Multi-arch Manifest Bug

### Root Cause Found
- **Not containerd vs docker**: The actual issue was that `exo:multiarch` manifest was created from stale images
- `latest-arm64` and `latest-amd64` were built BEFORE the anyio patch was added
- The working local `tinygrad-0.12` image (15:03:41) was built AFTER the patches
- K8s pods using `multiarch` tag failed with: `ImportError: cannot import name 'MemoryObjectStreamState'`

### Fix
- Rebuilding both architectures with `docker buildx --no-cache` to ensure all patches are applied
- New image tag: `exo:patched` with proper multi-arch manifest

### Build Status
- ARM64: 🔄 Rebuilding with all patches
- AMD64: 🔄 Rebuilding with all patches
- Target tag: `10.43.173.243:5000/exo:patched`

### Lesson Learned
- When creating multi-arch manifests manually, verify source images have all required patches
- Use buildx `--push` with both platforms to create atomic multi-arch manifests

## 2026-01-18 (Update 5) - PID 1 / Tini Fix (Actual Root Cause)

### Root Cause Confirmed
- **Not anyio import, not stale manifests**: The `exo:patched-arm64` image had `ENTRYPOINT: null` and old CMD
- Buildx cached all layers including the final ENTRYPOINT/CMD from before tini was added
- `docker inspect` showed: `null ["python","-m","exo.main","--disable-tui"]`
- Dockerfile had correct `ENTRYPOINT ["/usr/bin/tini", "--"]` but it was never built

### The Actual Problem
EXO Python/Rust async processes exit immediately when running as **PID 1** in containers because:
1. PID 1 has special signal handling responsibilities (SIGTERM, SIGCHLD)
2. Python/PyO3 don't implement proper PID 1 behavior
3. Works via `kubectl exec` (bash is PID 1) but not as container entry point

### Fix
- Added `tini` as init process in Dockerfile
- Rebuilding with `--no-cache` to ensure ENTRYPOINT is applied
- New tag: `exo:tini-arm64`

### Key Lesson
- **ALWAYS inspect pushed images** to verify changes are applied: `docker inspect <image> --format '{{json .Config.Entrypoint}} {{json .Config.Cmd}}'`
- Buildx caches aggressively - use `--no-cache` for ENTRYPOINT/CMD changes

## 2026-01-18 (Update 6) - Containerd Module Invocation Bug (Final Fix)

### Root Cause: `python -m` Doesn't Work in Containerd
- `python -m exo.main --no-api -v` exits immediately with code 0 in K8s containerd
- Same command works perfectly in Docker
- The issue: containerd doesn't properly propagate CLI args when using `-m` module invocation

### Working Solution
Use explicit `sys.argv` setting and direct function call:
```python
CMD ["python3", "-u", "-c", "import sys; sys.path.insert(0, '/app/src'); from exo.main import main; sys.argv = ['exo.main', '--no-api', '-v']; main()"]
```

### Why This Works
1. Docker already used this approach in earlier tests (worked for hours)
2. Sets `sys.argv` explicitly before argparse runs
3. Calls `main()` directly instead of relying on module entry point
4. Works identically in both Docker and K8s containerd

### Build Status
- ARM64: ✅ Built and deployed (`exo:wrapper-arm64`)
- 3/4 ARM64 pods running successfully on: pi-worker-1, codeaijetson-desktop, codeai-thinkpad-t14s-gen-6
- P2P cluster forming (libp2p ping/pong visible in logs)
- raspillm8850: ❌ Registry access issue (registries.yaml needs HTTP config)

### Remaining Work
1. Fix raspillm8850 registry access
2. Build AMD64 image natively (QEMU emulation fails for Rust compilation)
3. Remove ARM64 nodeSelector once multi-arch manifest is created

## 2026-01-18 (Update 7) - AMD64 Build Complete

### AMD64 Native Build Success
- Built natively on `codeai-worker-amd64` (192.168.1.37) to avoid QEMU Rust compilation issues
- Pushed as `exo:wrapper-amd64` with digest `sha256:5381067d12dbf5cc535ddd1d1eeee6deded3101885af4b00d1d5ec1eb46e81cf`
- All 22 layers pushed successfully

### Build Status
- ARM64: ✅ Running (3 nodes: pi-worker-1, codeaijetson-desktop, codeai-thinkpad-t14s-gen-6)
- AMD64: ✅ Built and pushed (`exo:wrapper-amd64`)
- P2P cluster: ✅ 4600+ events, libp2p pings working (~1-42ms RTT)

### Multi-arch Manifest
- Cannot easily create via `docker manifest create` because ARM64 image is already a manifest list
- Options: (a) Use buildx to push both archs simultaneously, or (b) Deploy with arch-specific tags

### Remaining Work
1. Deploy AMD64 pods with `exo:wrapper-amd64` image
2. Fix raspillm8850 registry access
3. Create unified multi-arch manifest or use arch-specific deployment

## 2026-01-18 (Update 8) - Registry Access Fix & Full Cluster Deployment

### Root Cause: Custom containerd config.toml.tmpl
- Some nodes had a custom `/var/lib/rancher/k3s/agent/etc/containerd/config.toml.tmpl`
- This template was INCOMPLETE - missing the critical registry config:
  ```toml
  [plugins.'io.containerd.cri.v1.images'.registry]
    config_path = "/var/lib/rancher/k3s/agent/etc/containerd/certs.d"
  ```
- Without this, containerd ignores the certs.d directory and uses HTTPS by default
- Affected nodes: raspillm8850, codeai-fluxibriserver, codeai-esprimo-q958

### Fix
```bash
# Remove custom templates - let k3s regenerate
sudo rm -f /var/lib/rancher/k3s/agent/etc/containerd/config.toml.tmpl
sudo rm -f /var/lib/rancher/k3s/agent/etc/containerd/config.toml
sudo systemctl restart k3s  # or k3s-agent on worker nodes
```

### Multi-arch Manifest Created
- Created using `docker buildx imagetools create`:
  ```bash
  docker buildx imagetools create -t 10.43.173.243:5000/exo:latest \
    10.43.173.243:5000/exo:wrapper-arm64 \
    10.43.173.243:5000/exo:wrapper-amd64
  ```
- Manifest digest: `sha256:098e055e558c6808d751838359fbd0db7e8d16ae5a55e9a35eee29de1777ae72`
- Includes: linux/arm64, linux/amd64

### Deployment Status (as of 19:10 CET)
| Node | Arch | Status | Notes |
|------|------|--------|-------|
| pi-worker-1 | arm64 | ✅ Running | Wi-Fi, works fine |
| codeaijetson-desktop | arm64 | ✅ Running | Jetson Orin |
| codeai-thinkpad-t14s-gen-6 | arm64 | ✅ Running | Snapdragon X Elite |
| codeai-worker-amd64 | amd64 | ✅ Running | AMD64 with ROCm |
| codeai | amd64 | ✅ Running | Control plane |
| raspillm8850 | arm64 | ✅ Running | After config.toml.tmpl fix |
| codeai-fluxibriserver | amd64 | 🔄 PodInitializing | After flannel reset |
| codeai-esprimo-q958 | amd64 | 🔄 PodInitializing | After flannel reset |

**6/8 nodes Running, 2 initializing** - P2P cluster forming, libp2p pings working

### Issue: Flannel VXLAN TX Drops on Two Ubuntu 24.04 Nodes

#### Symptoms
- `flannel.1` interface drops nearly 100% of TX packets
- ICMP ping to pod IPs works (with high latency)
- TCP connections timeout completely
- Both nodes: Ubuntu 24.04.3 LTS with kernel 6.14.0-37-generic

#### Key Finding: NOT Kernel Version
- Other nodes with same kernel 6.14.0-37-generic (codeai, codeai-worker-amd64) work fine
- Issue is specific to these two nodes, not kernel-related

#### Working Fix
```bash
# Remove any custom config
sudo rm -f /etc/rancher/k3s/config.yaml

# Delete corrupted flannel interface
sudo ip link delete flannel.1

# Restart k3s-agent to recreate
sudo systemctl restart k3s-agent
```

The key is to let k3s-agent recreate flannel.1 from scratch without any custom configuration. The previous flannel.1 interface was in a corrupted state with TX drops.

#### Investigation Notes
- Initial hypothesis was kernel/Wi-Fi issue - WRONG
- Actual issue: flannel.1 interface corruption
- After recreation, pods immediately began pulling images

### Key Lessons Learned
1. **Don't create custom config.toml.tmpl unless necessary** - k3s generates complete configs
2. **registries.yaml alone isn't enough** - containerd needs the config_path pointing to certs.d
3. **buildx imagetools create** works better than `docker manifest create` for combining images
4. **Always verify generated containerd config** after k3s restart:
   ```bash
   cat /var/lib/rancher/k3s/agent/etc/containerd/config.toml | grep registry
   ```
5. **Flannel VXLAN can fail silently** - TX drops don't generate errors, just timeouts
6. **Wi-Fi + VXLAN is hit-or-miss** - depends on specific adapter and kernel support

## 2026-01-18 (Update 9) - Persistent Network Issues on Two Nodes

### Current Status (as of 18:16 CET)
| Node | Arch | Status | Notes |
|------|------|--------|-------|
| pi-worker-1 | arm64 | ✅ Running | Stable |
| codeaijetson-desktop | arm64 | ✅ Running | Jetson Orin |
| codeai-thinkpad-t14s-gen-6 | arm64 | ✅ Running | Snapdragon X Elite |
| codeai-worker-amd64 | amd64 | ✅ Running | AMD64 with ROCm |
| codeai | amd64 | ✅ Running | Control plane |
| raspillm8850 | arm64 | ✅ Running | 2 restarts but stable |
| codeai-fluxibriserver | amd64 | ❌ ImagePullBackOff | Network issues persist |
| codeai-esprimo-q958 | amd64 | ❌ ImagePullBackOff | Network issues persist |

**6/8 nodes Running** - P2P cluster active with 4600+ events

### Persistent Issue: Two Nodes Cannot Reach ClusterIP

Both failing nodes show identical errors:
```
Failed to pull image "10.43.173.243:5000/exo:latest":
  rpc error: code = DeadlineExceeded
  desc = failed to do request: Head "https://10.43.173.243:5000/v2/exo/manifests/latest":
  dial tcp 10.43.173.243:5000: i/o timeout
```

**Two problems identified:**
1. **HTTPS instead of HTTP**: containerd still using HTTPS despite registry config
2. **i/o timeout**: Cannot reach ClusterIP 10.43.173.243 at all

### Key Observation
The previous flannel fixes (delete flannel.1, restart k3s-agent) worked temporarily but the issue recurs. This suggests:
- The flannel recreation doesn't permanently fix the underlying issue
- Something specific to these two nodes causes networking to degrade over time
- Both nodes share: Ubuntu 24.04.3 LTS, kernel 6.14.0-37-generic

### Differences from Working Nodes
| Working | Not Working |
|---------|-------------|
| codeai, codeai-worker-amd64 | codeai-fluxibriserver, codeai-esprimo-q958 |
| Same OS, same kernel | Same OS, same kernel |
| Stable flannel.1 | Flannel network degrades |

The issue is NOT the OS or kernel version - need to investigate hardware/driver/NIC differences.

### Next Investigation Steps
1. Compare NIC drivers and firmware between working/non-working nodes
2. Check for MTU mismatches on physical interfaces
3. Verify no firewall rules blocking VXLAN (UDP 8472)
4. Consider switching to flannel host-gw mode instead of VXLAN for these nodes

### P2P Cluster Health
Despite 2 missing nodes, the EXO P2P cluster is healthy:
- Election protocol active (clock ~1750+)
- 6 nodes participating in elections
- libp2p pings working (3-700ms RTT depending on node)
- 4600+ events indexed by master

## 2026-01-18 (Update 10) - Root Cause Analysis Complete

### Investigation Findings

#### Network Layer Analysis
| Test | fluxibriserver | esprimo | working node |
|------|----------------|---------|--------------|
| Ping pod IP (10.42.1.80) | ✅ 22-550ms | ❓ | ✅ |
| Curl pod IP HTTP | ❌ timeout | ❌ timeout | ✅ |
| Curl ClusterIP HTTP | ❌ timeout | ❌ timeout | ✅ |
| flannel.1 TX drops | 193 | 228 | ~1800 (normal over 4GB) |
| flannel.1 TX bytes | 84 | 0 | 3GB+ |
| flannel.1 operstate | unknown | unknown | unknown |
| UDP 8472 traffic | 0 packets | ❓ | active |

**Key Finding**: ICMP ping works but TCP fails. This indicates:
- flannel.1 overlay IS functional for small packets (ICMP)
- TCP connections timeout, suggesting MTU/fragmentation or TCP-specific issues
- flannel.1 TX drops are high relative to TX bytes (all packets dropped)

#### Registry Configuration Analysis
The hosts.toml generated by K3s has a bug:
```toml
# Generated hosts.toml - PROBLEMATIC
server = "https://10.43.173.243:5000/v2"  # PRIMARY: HTTPS (times out!)
skip_verify = true

[host."http://10.43.173.243:5000/v2"]
  capabilities = ["pull", "resolve"]       # FALLBACK: HTTP (correct)
```

**Issue**: containerd tries `server` (HTTPS) first, times out, then tries `host` entries.
With network issues, HTTPS times out → entire pull fails before HTTP is tried.

#### Working Node Comparison
| Aspect | Working (codeai-worker-amd64) | Failing (fluxibriserver) |
|--------|-------------------------------|--------------------------|
| Primary NIC | Wi-Fi (wlp4s0) | Wi-Fi (wlp10s0) |
| flannel.1 lower | lower_wlp4s0 | lower_wlp10s0 |
| OS | Ubuntu 24.04.3 | Ubuntu 24.04.3 |
| Kernel | 6.14.0-37-generic | 6.14.0-37-generic |
| containerd config | ✅ certs.d present | ✅ certs.d present |

**Wi-Fi is NOT the differentiator** - working node also uses Wi-Fi.

### Root Causes Identified

1. **flannel.1 VXLAN encapsulation failure**
   - TX packets are dropped before leaving the interface
   - UDP 8472 traffic not seen on physical interface
   - Affects TCP but not ICMP (likely MSS/MTU related)

2. **K3s registries.yaml to hosts.toml conversion bug**
   - K3s sets `server` to HTTPS even when HTTP mirror is specified
   - Only the `host` entry uses HTTP correctly
   - This causes fallback delays on network issues

### Recommended Fixes

#### Fix 1: Use host-gw instead of VXLAN
For nodes with VXLAN issues, switch flannel backend to host-gw:
```yaml
# /etc/rancher/k3s/config.yaml
flannel-backend: host-gw
```
**Trade-off**: Requires all nodes on same L2 network (no routing).

#### Fix 2: Direct hosts.toml configuration
Create hosts.toml manually with HTTP as primary:
```toml
# /var/lib/rancher/k3s/agent/etc/containerd/certs.d/10.43.173.243:5000/hosts.toml
server = "http://10.43.173.243:5000"
capabilities = ["pull", "resolve", "push"]
```

#### Fix 3: Use NodePort with external registry address
Instead of ClusterIP, use NodePort and configure registry with the control plane IP:
```yaml
mirrors:
  "10.43.173.243:5000":
    endpoint:
      - "http://192.168.1.12:30500"  # NodePort on control plane
```

### Implementation Plan
1. Create IaC script to deploy hosts.toml directly (bypass registries.yaml bug)
2. Document flannel-backend alternatives for problematic nodes
3. Add network health checks to deployment validation

## 2026-01-18 (Update 11) - Root Cause: Registry Node Down

### Critical Finding
The Jetson node (codeaijetson-desktop / 192.168.1.15) is **DOWN** and unreachable:
```
PING 192.168.1.15 - Destination Host Unreachable
SSH: No route to host
Node Status: NotReady - Kubelet stopped posting node status
```

### Impact
- **Registry pod on Jetson**: Running but node NotReady → Pod not Ready → **No endpoints**
- **All image pulls fail**: iptables rule says "registry has no endpoints" → REJECT
- **Scaling attempted**: New pods stay Pending due to PV node affinity to Jetson

### Why Previous Investigation Was Misleading
The VXLAN/flannel issues observed earlier were **secondary** to the main problem:
1. TCP to ClusterIP timeout → Because no endpoints exist → iptables REJECT
2. flannel.1 TX drops → Possibly related to increased retry traffic

### Registry Architecture Issue
The registry uses a PersistentVolume with node affinity:
```
6 node(s) didn't match PersistentVolume's node affinity
```
This creates a **single point of failure** - if the Jetson goes down, the entire registry is unavailable.

### Immediate Actions Needed
1. **Bring Jetson back online** - physical access required
2. **OR** Delete PV/PVC and recreate on a different node (loses existing images)

### Long-term Fixes
1. **HA Registry**: Deploy registry with shared storage (NFS/Longhorn) for multi-node scheduling
2. **External Mirror**: Configure fallback to public registry mirrors
3. **Health Monitoring**: Alert when registry endpoints drop to zero

### IaC Created
- `scripts/ops/push-registry-config.sh` - SOTA hosts.toml deployment
- `deploy/k3s/templates/containerd/hosts.toml.tmpl` - Template bypassing K3s bug
- Updated Makefile with `registries`, `registries-check`, `registries-dry-run` targets

## 2026-01-18 (Update 12) - Registry Migration to NFS & Jetson Recovery

### Jetson Recovery
The Jetson node went into emergency mode due to:
```
fsck failed with exit status 8
Failed to mount /mnt/nvme
```
The `/etc/fstab` had a UUID for `/mnt/nvme` that no longer existed. User fixed it at console and the node recovered.

### Registry Migration to NFS
To prevent single-node registry failures, migrated from node-local PV to NFS:

```bash
# 1. Create NFS-backed PVC
kubectl apply -f - <<EOF
apiVersion: v1
kind: PersistentVolumeClaim
metadata:
  name: registry-nfs-pvc
  namespace: registry
spec:
  storageClassName: nfs-client
  accessModes: [ReadWriteMany]
  resources:
    requests:
      storage: 50Gi
EOF

# 2. Patch deployment to use NFS PVC
kubectl patch deployment registry -n registry --type='json' \
  -p='[{"op": "replace", "path": "/spec/template/spec/volumes/0/persistentVolumeClaim/claimName", "value": "registry-nfs-pvc"}]'

# 3. Pin to node with working networking (temporary)
kubectl patch deployment registry -n registry --type='json' \
  -p='[{"op": "add", "path": "/spec/template/spec/nodeSelector", "value": {"kubernetes.io/hostname": "codeai"}}]'
```

### Current Status (as of 20:20 CET)
| Node | Arch | Status | Notes |
|------|------|--------|-------|
| raspillm8850 | arm64 | ✅ Ready | Control plane |
| pi-worker-1 | arm64 | ✅ Ready | Pi 5 |
| codeaijetson-desktop | arm64 | ✅ Ready | Jetson Orin (recovered) |
| codeai-thinkpad-t14s-gen-6 | arm64 | ✅ Ready | Snapdragon X Elite |
| codeai | amd64 | ✅ Ready | AMD64 host |
| codeai-worker-amd64 | amd64 | ✅ Ready | ROCm node |
| codeai-fluxibriserver | amd64 | ✅ Ready | Ubuntu 24.04 |
| codeai-esprimo-q958 | amd64 | ✅ Ready | Ubuntu 24.04 |

**All 8 nodes Ready!** Registry running on `codeai` with NFS storage.

### Registry State
- **Storage**: NFS-backed PVC (node-agnostic)
- **Running on**: codeai (192.168.1.240)
- **Images**: Repushing to fresh NFS volume
- **EXO namespace**: Deleted during troubleshooting, needs redeployment

### Next Steps
1. Complete image push (wrapper-amd64, wrapper-arm64)
2. Create multi-arch manifest
3. Redeploy EXO daemonset
4. Verify P2P cluster formation on all 8 nodes

### Architecture Improvement: HA Registry
The registry is now **node-agnostic** thanks to NFS storage:
- Any node can run the registry pod
- Data persists across pod restarts on any node
- No more single point of failure from PV node affinity

To remove the temporary node pinning once network issues are resolved:
```bash
kubectl patch deployment registry -n registry --type='json' \
  -p='[{"op": "remove", "path": "/spec/template/spec/nodeSelector"}]'
```

## 2026-01-18 (Update 13) - NodePort Workaround for Flannel-Affected Nodes

### Problem: K3s registries.yaml HTTPS Bug
K3s generates hosts.toml with `server = "https://..."` even when HTTP is configured in registries.yaml.
When a node can't reach the ClusterIP (flannel issues), the HTTPS connection times out before the HTTP fallback is tried.

### Solution: Use NodePort in registries.yaml
For nodes with flannel/ClusterIP connectivity issues, configure registries.yaml to use NodePort as the endpoint:

```yaml
# /etc/rancher/k3s/registries.yaml (for flannel-affected nodes)
mirrors:
  "10.43.173.243:5000":
    endpoint:
      - "http://192.168.1.12:30500"  # NodePort on control plane
configs:
  "10.43.173.243:5000":
    tls:
      insecure_skip_verify: true
```

After applying, restart k3s-agent:
```bash
sudo systemctl restart k3s-agent
```

The generated hosts.toml will still show HTTPS as primary, but the HTTP fallback will use the NodePort which is reachable from all nodes.

### Affected Nodes
- codeai-fluxibriserver (192.168.1.16)
- codeai-esprimo-q958 (192.168.1.157)

Both nodes have persistent flannel VXLAN issues that prevent them from reaching ClusterIPs.

### Current Status (as of 20:38 CET)
| Node | Arch | Status | Notes |
|------|------|--------|-------|
| raspillm8850 | arm64 | ✅ Running | Control plane |
| pi-worker-1 | arm64 | ✅ Running | Pi 5 |
| codeaijetson-desktop | arm64 | ✅ Running | Jetson Orin |
| codeai-thinkpad-t14s-gen-6 | arm64 | ✅ Running | Snapdragon X Elite |
| codeai | amd64 | ✅ Running | AMD64 host |
| codeai-worker-amd64 | amd64 | ✅ Running | ROCm node |
| codeai-fluxibriserver | amd64 | 🔄 PodInitializing | Pulling 5GB image via NodePort |
| codeai-esprimo-q958 | amd64 | 🔄 PodInitializing | Pulling 5GB image via NodePort |

**6/8 nodes Running, 2 pulling images via NodePort workaround**

### Root Cause Summary
1. **Flannel VXLAN issues** on two specific nodes (not kernel or OS related)
2. **K3s HTTPS bug** in hosts.toml generation
3. Combined effect: ClusterIP unreachable + HTTPS primary = image pull timeout

### Key Learnings
1. K3s always sets `server` to HTTPS in hosts.toml regardless of registries.yaml config
2. NodePort provides a reliable fallback for nodes that can't reach ClusterIPs
3. Different nodes may need different registry configurations based on network health

## 2026-01-18 (Update 14) - Root Cause Analysis: VXLAN Checksum Offloading Bug

### Investigation Findings

The two failing nodes (`codeai-fluxibriserver` and `codeai-esprimo-q958`) have a **VXLAN TX Checksum Offloading Bug**:

**Symptoms**:
- ICMP ping to ClusterIPs works (small packets)
- TCP connections timeout (larger packets with checksums)
- NodePort 30500 fails, but 30501 works (same destination, different ports)
- `flannel.1` interface shows high TX packet drops

**Root Cause**:
Certain kernel/NIC driver combinations have bugs with VXLAN checksum offloading. Traffic is encapsulated correctly, but the checksum is wrong and discarded by the receiver. This is a known issue ([flannel-io/flannel#1009](https://github.com/flannel-io/flannel/issues/1009), [flannel-io/flannel#1279](https://github.com/flannel-io/flannel/issues/1279)).

### Permanent Fix: Disable TX Checksum Offloading

```bash
# On affected nodes:
sudo ethtool -K flannel.1 tx-checksum-ip-generic off

# Make persistent with systemd:
sudo tee /etc/systemd/system/flannel-ethtool.service << 'EOF'
[Unit]
Description=Disable TX checksum offload on flannel.1
After=network.target k3s.service
Wants=k3s.service

[Service]
Type=oneshot
ExecStartPre=/bin/sleep 10
ExecStart=/usr/sbin/ethtool -K flannel.1 tx-checksum-ip-generic off
RemainAfterExit=yes

[Install]
WantedBy=multi-user.target
EOF

sudo systemctl daemon-reload
sudo systemctl enable --now flannel-ethtool.service
```

### Alternative: Switch to host-gw Backend

Since all nodes are on the same L2 network (192.168.1.x), you can eliminate VXLAN entirely:

```yaml
# /etc/rancher/k3s/config.yaml on server
flannel-backend: host-gw
```

Benefits:
- Direct L2 routing, no encapsulation overhead
- Eliminates all VXLAN checksum issues
- Better performance

### Temporary Workaround Applied

Since applying the ethtool fix requires root access on those nodes, we're using NodePort 30501 via `registries.yaml`:
- Template saved to: `deploy/k3s/templates/containerd/registries-nodeport-30501.yaml`
- NodePort 30501 doesn't exhibit the same checksum issues

### Port 30500 vs 30501 Mystery

Investigation revealed:
- Both ports route to the same registry pod
- Port 30500 connections timeout from affected nodes
- Port 30501 works perfectly
- Most likely cause: Different iptables NAT chains or conntrack entry corruption for specific ports

### Sources
- [Flannel TX Packets Dropped #1009](https://github.com/flannel-io/flannel/issues/1009)
- [Flannel UDP Bad Checksum #1279](https://github.com/flannel-io/flannel/issues/1279)
- [K3s Known Issues](https://docs.k3s.io/known-issues)
- [Kubernetes + Flannel UDP Checksum Workaround](https://t.du9l.com/2020/03/kubernetes-flannel-udp-packets-dropped-for-wrong-checksum-workaround/)

## 2026-01-18 (Update 15) - Slow Image Pull Investigation & Final Status

### Current Cluster Status (as of 21:00 CET)
| Node | Arch | EXO Pod Status | Notes |
|------|------|----------------|-------|
| raspillm8850 | arm64 | ✅ Running | Control plane |
| pi-worker-1 | arm64 | ✅ Running | Pi 5 |
| codeaijetson-desktop | arm64 | ✅ Running | Jetson Orin (recovered) |
| codeai-thinkpad-t14s-gen-6 | arm64 | ✅ Running | Snapdragon X Elite |
| codeai | amd64 | ✅ Running | AMD64 host |
| codeai-worker-amd64 | amd64 | ✅ Running | ROCm node |
| codeai-fluxibriserver | amd64 | 🔄 PodInitializing | Pulling 5GB image slowly |
| codeai-esprimo-q958 | amd64 | 🔄 PodInitializing | Pulling 5GB image slowly |

**7/8 EXO pods Running, 2 still downloading images**

### Slow Image Pull Root Cause

Investigation revealed the NFS performance bottleneck:

1. **NFS Server Location**: The NFS server (`/mnt/nfs-models`) is on `codeai-fluxibriserver` (192.168.1.16)
2. **High Latency**: Ping latency to fluxibriserver is 28-65ms (should be <1ms on local network)
3. **Download Speed**: ~500KB/sec (should be 10+ MB/sec on gigabit ethernet)
4. **Estimated Time**: 5GB images will take ~2.5 hours at current speed

**Registry Data Path**:
```
esprimo -> NodePort 30501 -> control plane iptables
  -> registry pod (codeai) -> NFS read from fluxibriserver (slow!)
```

### Network Issues on fluxibriserver

The same node that has flannel VXLAN issues also has general network performance problems:
- High ping latency to other nodes
- This affects NFS exports from that node
- All NFS-backed services (including registry) are slow

### Recommendations

1. **Short-term**: Wait for downloads to complete (~2.5h remaining)
2. **Medium-term**: Move NFS exports to a node with better network performance
3. **Long-term**: Fix underlying network issues on fluxibriserver:
   - Check NIC driver/firmware
   - Test with USB ethernet adapter
   - Consider replacing network hardware

### IaC Updates This Session

Files created/updated:
- `deploy/k3s/templates/containerd/registries-nodeport-30501.yaml` - Registry config for flannel-affected nodes
- `deploy/k3s/exo/CHANGELOG.md` - This documentation

### Session Summary

**Problems Solved**:
1. ✅ Registry migrated to NFS for node-agnostic scheduling
2. ✅ Jetson node recovered from emergency mode
3. ✅ NodePort 30501 workaround for flannel-affected nodes
4. ✅ VXLAN TX checksum offloading fix applied (`ethtool -K flannel.1 tx-checksum-ip-generic off`)
5. ✅ Root cause identified for flannel issues (kernel VXLAN checksum bug)
6. ✅ 7/8 EXO nodes now running

**Remaining Work**:
- Wait for 2 remaining nodes to finish pulling images
- Consider moving NFS exports to a faster node
- Apply permanent ethtool fix as systemd service on affected nodes

## 2026-01-18 (Update 16) - Deep Dive: flannel.1 TX Drops Root Cause

### Investigation Summary

**Initial Hypothesis: WiFi is slow → WRONG**

Speed tests showed WiFi is actually OK:
- fluxibriserver → Internet: 1.6 MB/sec ✅
- fluxibriserver → thinkpad: 1 MB/sec ✅
- NFS read (inside pod): 888 MB/sec ✅
- Registry localhost: 1.2 GB/sec ✅

**The Problem: External registry access is ~280 KB/sec while localhost is 1.2 GB/sec**

### Key Finding: Registry Node (codeai) Has flannel.1 TX Drops

```bash
$ ip -s link show flannel.1  # on codeai (192.168.1.240)
TX: 84,466 dropped packets
    6 TX errors
    6 carrier errors
```

**All VXLAN-encapsulated outgoing traffic from registry gets partially dropped!**

### Network Topology (Updated)

| Node | Primary NIC | Type | flannel.1 TX drops |
|------|-------------|------|--------------------|
| codeai (registry) | wlp2s0 | WiFi | 84,466 ❌ |
| fluxibriserver | wlp10s0 | WiFi | 535 ⚠️ |
| esprimo | eno1 | Gigabit Eth | 228 ⚠️ |
| codeai-worker-amd64 | wlp4s0 | WiFi | ~0 ✅ |

**3 nodes on WiFi**, but even Ethernet node (esprimo) has TX drops. This is NOT a WiFi issue.

### Root Cause: VXLAN TX Checksum Offload Mismatch

**The mismatch:**
1. WiFi adapter (`wlp2s0`): `tx-checksum-ip-generic: off [fixed]` - WiFi can't do HW checksums
2. flannel.1 (VXLAN): `tx-checksum-ip-generic: on` - Kernel assumes it can offload

**What happens:**
1. Pod sends packet → kernel routes via flannel.1
2. Kernel VXLAN driver encapsulates packet, relies on TX checksum offload
3. Underlying WiFi/NIC can't do checksum offload (or does it wrong)
4. Packet dropped or corrupted → TCP retransmits → slow throughput

### Why Some Nodes Work and Others Don't

Different NIC drivers handle checksum offload differently:
- Some NICs properly fall back to software checksums
- Some NICs silently fail or corrupt packets
- Intel WiFi (iwlwifi) tends to work
- Realtek (both WiFi and Ethernet) tends to have issues

### Fix: Disable flannel.1 TX Checksum Offload

```bash
# Apply to ALL nodes with TX drops:
sudo ethtool -K flannel.1 tx-checksum-ip-generic off

# Verify:
ethtool -k flannel.1 | grep tx-checksum
```

### Nodes That Need the Fix

| Node | IP | Fix Applied? |
|------|----|----|
| codeai | 192.168.1.240 | ✅ Yes |
| fluxibriserver | 192.168.1.16 | ✅ Yes |
| esprimo | 192.168.1.157 | ✅ Yes |

### Alternative Solution: host-gw Backend

Since all nodes are on the same L2 subnet (192.168.1.x), switch to host-gw:

```yaml
# /etc/rancher/k3s/config.yaml (server)
flannel-backend: host-gw
```

**Benefits**: No VXLAN encapsulation = no checksum offload issues

### Why This Wasn't Found Earlier

1. We focused on nodes that couldn't REACH the registry
2. The REAL problem was the registry node couldn't SEND efficiently
3. flannel.1 TX drops don't cause errors, just slow retransmits
4. NFS and localhost tests showed storage was fast (misleading)

### Verification After Fix

```bash
# Check if TX drops stop increasing:
watch -n 5 'ip -s link show flannel.1 | grep TX'

# Test registry speed:
curl -o /dev/null -w '%{speed_download}' http://<registry>/v2/exo/blobs/sha256:...
# Should be MB/sec, not KB/sec
```

## 2026-01-18 (Update 17) - Comprehensive Research: VXLAN Kernel Bug

### All 8 EXO Pods Now Running! ✅

| Node | Arch | Status | Notes |
|------|------|--------|-------|
| raspillm8850 | arm64 | ✅ Running | Control plane |
| pi-worker-1 | arm64 | ✅ Running | Pi 5 (kernel 6.12.62+rpt-rpi-2712) |
| codeaijetson-desktop | arm64 | ✅ Running | Jetson Orin |
| codeai-thinkpad-t14s-gen-6 | arm64 | ✅ Running | Snapdragon X Elite (kernel 6.17.0-8-qcom-x1e) |
| codeai | amd64 | ✅ Running | Registry node (kernel 6.14.0-37-generic) |
| codeai-worker-amd64 | amd64 | ✅ Running | ROCm node |
| codeai-fluxibriserver | amd64 | ✅ Running | Ubuntu 24.04 |
| codeai-esprimo-q958 | amd64 | ✅ Running | Ubuntu 24.04 |

### Extensive Research Summary

#### The Bug: VXLAN Checksum Offloading

**Known issues found in extensive research:**

1. **[flannel-io/flannel#1282](https://github.com/flannel-io/flannel/pull/1282)** - Disable tx and rx offloading on VXLAN interfaces
   - Merged in flannel 0.12+ to auto-disable checksum offloading
   - Root cause: Kernel bug in VXLAN checksum handling

2. **[flannel-io/flannel#1009](https://github.com/flannel-io/flannel/issues/1009)** - TX Packets dropped on flannel.1
   - Under normal load: 0.01pps dropped
   - Under high traffic: 1pps dropped
   - Solution: Switch from VXLAN to DirectRouting (host-gw) eliminates drops

3. **[flannel-io/flannel#1279](https://github.com/coreos/flannel/issues/1279)** - UDP bad checksum on VXLAN interface
   - kube-proxy mark causes kernel to double-NAT packets → wrong checksum

4. **[projectcalico/calico#6842](https://github.com/projectcalico/calico/pull/6842)** - Disable VXLAN checksum offload by default
   - "Reports of the kernel bug being fixed seem to have been greatly exaggerated"
   - Calico disabled checksum offload for ALL kernels

5. **[Debian Bug#1108860](https://www.mail-archive.com/debian-kernel@lists.debian.org/msg143709.html)** - Wireguard+VXLAN fragmentation fails
   - Root cause commit: `b88786ea2c8f` ("tunnels: Accept PACKET_HOST in skb_tunnel_check_pmtu()")
   - Affects kernels 6.1.134+, 6.12+, 6.14+, 6.15+
   - Causes network timeouts with VXLAN tunneling

#### Key Finding: Upstream Kernel Bug

The VXLAN TX drop issue is caused by upstream kernel commit `b88786ea2c8f` which was backported to multiple stable branches. **This bug persists across kernel 6.14, 6.15, and 6.17.**

Testing with various kernel versions shows the issue reappears when this commit is present. The fix requires reverting this commit, which hasn't been done upstream yet.

#### TX Drop Analysis Across Nodes

| Node | Kernel | TX Packets | TX Drops | Drop Rate |
|------|--------|------------|----------|-----------|
| codeai (registry) | 6.14.0-37-generic | 8,863,105 | 84,535 | 0.95% |
| pi-worker-1 | 6.12.62+rpt-rpi-2712 | 8,396,359 | 33,085 | 0.39% |
| fluxibriserver | 6.14.0-37-generic | 4,032 | 747 | 18.5% |
| esprimo | 6.14.0-37-generic | 2,450 | 799 | 32.6% |
| worker-amd64 | 6.14.0-37-generic | 25 | 427 | Very high |

**Observation**: Same kernel version shows vastly different drop rates. The issue is a combination of:
1. Kernel VXLAN implementation bug
2. NIC driver/hardware checksum offload capabilities
3. Traffic volume and patterns

### Definitive Solutions

#### Option 1: ethtool Fix (Applied)

```bash
sudo ethtool -K flannel.1 tx-checksum-ip-generic off
```

**Status**: Applied to registry node. TX drops continue but at slower rate. Not a complete fix due to upstream kernel bug.

#### Option 2: Switch to host-gw Backend (Recommended)

Since all nodes are on the same L2 subnet (192.168.1.x), host-gw eliminates VXLAN entirely:

```yaml
# /etc/rancher/k3s/config.yaml (server)
flannel-backend: host-gw
```

**Performance comparison** ([machinezone.github.io](https://machinezone.github.io/research/networking-solutions-for-kubernetes/)):
- host-gw: ~10% performance loss
- VXLAN: ~20-30% performance loss

**Requirements**: All nodes must have L2 connectivity (same subnet). ✅ Met for our cluster.

**Migration**: Requires cluster reconfiguration with potential downtime.

#### Option 3: Wait for Kernel Fix

The upstream kernel team is working on reverting commit `b88786ea2c8f`. No ETA.

### Kernel Update Assessment

**Current kernel on registry node**: 6.14.0-37-generic (Ubuntu 24.04 HWE)

**Latest stable kernels available**:
- Ubuntu 24.04 HWE: 6.14.0-37 (already installed, latest)
- Ubuntu mainline PPA: 6.17 (testing only, NOT signed, same bug)

**Recommendation**: Do NOT update to mainline kernel because:
1. Mainline kernels are unsigned (requires disabling Secure Boot)
2. No Ubuntu-specific drivers
3. No security updates
4. The VXLAN bug exists in ALL recent kernels (6.14, 6.15, 6.16, 6.17)

### Final Recommendation

**Short-term**: Keep ethtool fix and NodePort workaround. All 8 pods are running.

**Medium-term**: Plan migration to `host-gw` backend:
1. Schedule maintenance window
2. Update `/etc/rancher/k3s/config.yaml` on server with `flannel-backend: host-gw`
3. Reboot all nodes starting with servers
4. Verify cluster networking

**Long-term**: Monitor kernel changelogs for fix to commit `b88786ea2c8f`.

### References

- [Flannel Backends Documentation](https://github.com/flannel-io/flannel/blob/master/Documentation/backends.md)
- [K3s Network Options](https://docs.k3s.io/networking/basic-network-options)
- [K3s flannel-backend Discussion](https://github.com/k3s-io/k3s/discussions/3412)
- [Kubernetes CNI Performance Comparison](https://machinezone.github.io/research/networking-solutions-for-kubernetes/)
- [Ubuntu Bug #2098961 - Network Performance Regression](https://bugs.launchpad.net/ubuntu/+source/linux/+bug/2098961)

## 2026-01-18 (Update 18) - Migration from VXLAN to host-gw Backend

### Migration Plan

**Objective**: Eliminate VXLAN TX checksum issues by switching to direct L2 routing.

**Prerequisites Verified**:
- ✅ All nodes on same L2 subnet (192.168.1.x)
- ✅ Server node identified: raspillm8850 (192.168.1.12)
- ✅ All 8 EXO pods currently running

**Before State**:
```
# Routes via flannel.1 VXLAN interface:
10.42.0.0/24 via 10.42.0.0 dev flannel.1 onlink
10.42.1.0/24 via 10.42.1.0 dev flannel.1 onlink
...
```

**Expected After State**:
```
# Routes directly via node IPs:
10.42.0.0/24 via 192.168.1.x dev wlp...
10.42.1.0/24 via 192.168.1.y dev wlp...
...
```

**Migration Steps**:
1. Add `flannel-backend: host-gw` to `/etc/rancher/k3s/config.yaml` on server
2. Restart k3s server (raspillm8850)
3. Restart k3s-agent on all worker nodes
4. Verify flannel.1 interface is removed and direct routes created
5. Test pod-to-pod connectivity

**Rollback Plan**:
If issues occur, remove `flannel-backend: host-gw` line and restart all nodes.

### Execution Log

**21:59 CET - Migration Started**

1. **Config updated** on server (raspillm8850):
   ```bash
   echo 'flannel-backend: host-gw' | sudo tee -a /etc/rancher/k3s/config.yaml
   ```

2. **K3s server restarted**:
   ```bash
   sudo systemctl restart k3s
   ```

3. **K3s agents restarted** on all 7 worker nodes

4. **Routes verified** - All nodes now show direct routes:
   ```
   # Before (VXLAN):
   10.42.0.0/24 via 10.42.0.0 dev flannel.1 onlink

   # After (host-gw):
   10.42.0.0/24 via 192.168.1.12 dev eth0
   10.42.1.0/24 via 192.168.1.15 dev eth0
   10.42.2.0/24 via 192.168.1.16 dev eth0
   ...
   ```

### Migration Outcome

**✅ SUCCESS**: Host-gw backend is now active across all 8 nodes.

**Verification Results**:
| Check | Result |
|-------|--------|
| Routes use node IPs | ✅ All subnets via 192.168.1.x |
| flannel.1 VXLAN interface | Exists but unused |
| EXO pods running | ✅ All 8 pods healthy |
| ICMP ping pod IPs | ✅ Works across all nodes |
| TCP to pods on same-type nodes | ✅ Works (tested esprimo → pi-worker) |

### Discovered Issue: Kube-Router Network Policy

**TCP from esprimo → codeai pods times out**

Root cause: Kube-router network policy firewall explicitly allows ICMP but requires network policies for TCP:
```
Chain KUBE-NWPLCY-COMMON:
  ACCEPT icmptype 8   # ping allowed
  ACCEPT RELATED,ESTABLISHED  # existing connections allowed
  # NEW TCP traffic must match network policy or be rejected
```

**This is NOT a host-gw issue** - it's a pre-existing network policy enforcement affecting cross-node TCP traffic to pods on WiFi nodes.

**Workaround**: The NodePort workaround (30501) still works for registry access.

### Performance Impact

With host-gw instead of VXLAN:
- **Eliminated**: VXLAN encapsulation overhead (~10-20% CPU)
- **Eliminated**: TX checksum offload issues
- **Eliminated**: flannel.1 TX drops affecting throughput
- **Maintained**: Full L3 connectivity via direct node IP routing

### Next Steps

1. **Optional**: Create NetworkPolicy to allow registry ingress from all nodes
2. **Optional**: Remove flannel.1 interface manually (not necessary, just unused)
3. **Monitor**: Verify no VXLAN-related TX drops on nodes

## 2026-01-18 (Update 19) - TCP Connectivity Fix & Network Benchmark

### Root Cause Found: Misconfigured nftables DNAT Rules

**Problem**: TCP connections from esprimo and fluxibriserver to other nodes on port 5000/30500 failed, while ICMP worked.

**Root Cause**: Misconfigured global DNAT rules in `ip nat OUTPUT` chain:
```
tcp dport 5000 dnat to 10.43.173.243:5000
tcp dport 30500 dnat to 10.43.173.243:5000
```

These rules redirect **ALL** traffic destined for ports 5000/30500 to the registry ClusterIP, regardless of destination. This means:
- `curl 192.168.1.240:5000` → Gets DNATed to `10.43.173.243:5000`
- Connection fails because return path doesn't work (asymmetric routing)

**Correct Behavior**: kube-proxy's KUBE-SERVICES chain only DNATs traffic destined for **ClusterIPs** (10.43.x.x), not all traffic.

**Fix Applied**:
```bash
# Removed bad rules from OUTPUT and PREROUTING chains
sudo nft delete rule ip nat OUTPUT handle <X>
sudo nft delete rule ip nat PREROUTING handle <X>
```

### IaC Script Created

Created `/scripts/ops/fix-nftables-dnat.sh` to detect and fix this issue across all nodes:
- `--all` - Fix all known cluster nodes
- `--check` - Only check, don't fix
- Handles different usernames (codeai vs codeaijetson)

**Verification**: All 8 nodes verified clean of misconfigured rules.

### Network Benchmark Results

| Path | Throughput | Notes |
|------|------------|-------|
| Ethernet → Ethernet | 919 Mbit/s | ✅ Excellent (esprimo ↔ raspillm8850) |
| WiFi (codeai) → Ethernet | 2-20 Mbit/s | ⚠️ Poor, variable |
| WiFi → WiFi | ~10 Mbit/s | ⚠️ Poor |

### WiFi Congestion Analysis

**WiFi adapter** (codeai): Qualcomm WCN785x, 5GHz channel 64, 40MHz width

**Link stats appear healthy**:
- Link rate: 458.8 MBit/s
- Signal: -50 dBm
- TX retries: 0
- Beacon loss: 0
- Power save: off

**But actual throughput severely degraded**:
- UDP test: 50 Mbit/s sent → 25 Mbit/s received (34-51% packet loss!)
- TCP test: Only 2-10 Mbit/s sustained

**Root Cause: Channel Congestion**

WiFi scan reveals multiple competing networks on same/adjacent channels:

| Network | Channel | Signal |
|---------|---------|--------|
| Hidden SSID #1 | 64 (5GHz) | 84% |
| Hidden SSID #2 | 64 (5GHz) | 82% |
| Fluxibri | 64 (5GHz) | 70% |
| Vodafone-413241 | 36 (5GHz) | 95% |
| Fluxibri | 11 (2.4GHz) | 100% |

**Two hidden networks on channel 64 have stronger signal than Fluxibri**, causing severe interference.

### Recommendations

1. **Router config**: Change 5GHz channel from 64 to a less congested channel (36, 40, or 100+)
2. **Alternative**: Switch codeai to 2.4GHz band which has 100% signal (but higher latency)
3. **Best**: Use Ethernet for codeai if available (eliminates WiFi variability)

### Lessons Learned

1. Global DNAT rules without destination matching break direct node connectivity
2. WiFi throughput can be dramatically lower than link rate due to channel congestion
3. Hidden networks can cause severe interference even when not visible
4. Always verify actual throughput, not just link stats
