# Registry Debug Findings (Node .157)

**Status:** RESPONDING (Resolved)
**Date:** 2026-01-13
**Affected Node:** 192.168.1.157 (codeai-thinkpad-t14s-gen-6)

## Issue Summary
Node .157 was unable to reach the registry (or any TCP service) via the K3s overlay network (VXLAN).
- **Symptoms:**
  - `curl 10.42.1.69` (Registry Pod) -> Time out.
  - `curl registry.registry.svc.cluster.local:5000` (NodePort) -> Time out.
  - `ping` (ICMP) -> WORKED.
  - TCP dump showed TX packets being dropped on the physical interface when encapsulated.

## Root Cause Analysis
- **Diagnosis:** Kernel networking stack corruption affecting TCP encapsulation offloading or VXLAN handling.
- **Evidence:**
  - ICMP packets (small) passed through VXLAN.
  - TCP packets (larger) failed to leave the interface (0 TX on physical).
  - Removing BPF filters did not resolve it.
  - Restarting CNI (Flannel) did not resolve it.

## Resolution
- **Action:** Hard reboot of the node (`sudo reboot`).
- **Outcome:**
  - TCP connectivity restored immediately.
  - `curl` to Registry NodePort 30500 now returns HTTP 400 (TLS handshake successful).
  - `crictl pull` reaches the registry (fails on x509 which proves connectivity).

## Next Steps
- Ensure `Fluxibri Registry CA` is trusted on .157 if strict TLS verification is required.
- Monitor for recurrence (unlikely, likely transient driver/kernel state).
