---
title: "Cluster Infrastructure Status"
summary: "Snapshot of cluster health, network topology, and pending deployments"
updated: 2025-11-20
---

# Cluster Infrastructure Status (2025-11-20)

## 1. Executive Summary
**Status:** ⚠️ PARTIAL OUTAGE / CONFIGURATION MISMATCH
**Impact:** High (Cannot deploy new workloads, Open WebUI inaccessible)
**Root Cause:** 
- **IP Address Confusion:** The K3s Master Node was believed to be `192.168.1.13` (which is offline), but network scanning reveals the active master is **`192.168.1.12`** (`raspiLlm8850`).
- **Missing Credentials:** We lack the `kubeconfig` for the correct master node (`.12`).

## 2. Infrastructure Status
| Node | IP | Role | Status | Notes |
|------|----|------|--------|-------|
| **raspiLlm8850** | **192.168.1.12** | **Master** | **✅ ONLINE** | **Port 6443 Open.** This is the actual master. |
| fluxibri | 192.168.1.13 | (Old Master?) | ❌ OFFLINE | Unreachable. Likely the old IP. |
| fluxibri | 192.168.1.17 | Worker? | ✅ ONLINE | Port 6443 Closed. High latency. |
| Agent (Laptop) | 192.168.1.237 | Agent | ✅ ONLINE | Hosting this session. |

## 3. Immediate Action Items
1.  **[USER ACTION]** Retrieve `/etc/rancher/k3s/k3s.yaml` from `192.168.1.12` (`raspiLlm8850`).
2.  **[AGENT ACTION]** Update local `~/.kube/config` with the new credentials and IP (`192.168.1.12`).
3.  **[AGENT ACTION]** Retry deployment of Depth Anything V3 and Grafana Dashboard.
