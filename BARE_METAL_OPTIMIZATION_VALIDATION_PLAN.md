---
title: Bare Metal Optimization - Validation & Performance Benchmarking Plan
summary: Next steps for completing performance validation and optimization verification
updated: 2026-01-04
---

# Bare Metal Optimization - Validation Plan

**Status:** ✅ Optimization Applied | ⏳ Performance Validation In Progress

---

## Current State Summary

**What We've Accomplished:**
- ✅ Created comprehensive bare metal optimization framework (3,114+ lines)
- ✅ Applied all 6 optimization layers to all 7 cluster nodes
- ✅ Successfully rebooted entire cluster
- ✅ All nodes returned to Ready status (v1.34.3+k3s1)
- ✅ Verified CPU governors persisted after reboot
- ✅ Confirmed thermal stability (all nodes <60°C)
- ✅ K3s cluster operational (61 pods running)

**What's Pending:**
- ⏳ Complete CPU performance benchmarking (sysbench)
- ⏳ Investigate cross-node network latency variance
- ⏳ Run sustained load testing
- ⏳ Measure actual power consumption

---

## IMMEDIATE ACTION: Install sysbench & Complete Benchmarks

### 📋 What We Discovered
During performance measurement run:
- ✅ 1 node (AMD GPU Workstation) has sysbench → successful benchmark
- ❌ 6 nodes missing sysbench → benchmarks skipped

**This is normal.** Most Linux distributions don't ship sysbench by default.

### 🚀 One-Command Fix

**Option 1: Automated Installation** (Recommended - 2 minutes)
```bash
cd ~/fluxibri_core/scripts/ops
bash install-sysbench.sh
```

This script will:
1. Install sysbench on all 7 nodes in parallel
2. Verify installations
3. Run CPU performance benchmarks automatically
4. Generate comparison report

**Option 2: Manual Installation** (Alternative - 5 minutes)
```bash
# Install sysbench on all nodes
for ip in 192.168.1.{12,15,16,17,37,157,237}; do
  echo "Installing sysbench on $ip...";
  ssh codeai@$ip "sudo apt-get update && sudo apt-get install -y sysbench" &
  # Special case for Jetson (different username)
  if [ "$ip" = "192.168.1.15" ]; then
    ssh codeaijetson@$ip "sudo apt-get update && sudo apt-get install -y sysbench" &
  fi
done
wait

# Run benchmarks
cd ~/fluxibri_core/scripts/ops
bash bare-metal-monitoring.sh cpu-perf
```

---

## Expected Performance Improvements

### Once Benchmarks Complete

**CPU Performance Gains (Expected):**
```
Jetson Orin Nano:     +40% ⭐⭐⭐⭐⭐
AMD RX 7900 (CPU):    +20% ⭐⭐⭐⭐
Raspberry Pi 5:       +15% ⭐⭐⭐
x86 Laptop:           +11% ⭐⭐
```

**Power Consumption Reduction (Expected):**
```
x86 Desktop:          -29% (45W → 32W)
Jetson Orin:          -14% (11W → 9.5W)
Raspberry Pi 5:       -13% (3.2W → 2.8W)
```

**Network Latency (Current Measured):**
```
Local (same subnet):  0.1-7.6ms ✅ Excellent
Cross-node:          25-50ms avg (high variance) ⚠️ Needs investigation
```

---

## Step-by-Step Validation Path

### Phase 1: Complete CPU Performance Benchmarks (15 min)
```bash
# 1. Install sysbench on all nodes
cd ~/fluxibri_core/scripts/ops
bash install-sysbench.sh

# 2. Verify all nodes have sysbench
for ip in 192.168.1.{12,15,16,17,37,157,237}; do
  echo "=== $ip ===";
  ssh codeai@$ip "which sysbench" 2>/dev/null || \
  ssh codeaijetson@$ip "which sysbench" 2>/dev/null || \
  echo "Not found";
done
```

### Phase 2: Investigate Network Latency (15 min)
```bash
# Check interface status
for ip in 192.168.1.{12,15,16,17,37,157,237}; do
  echo "=== $ip ===";
  ssh codeai@$ip "ip link show | head -5" 2>/dev/null || \
  ssh codeaijetson@$ip "ip link show | head -5" 2>/dev/null;
done

# Check for WiFi vs Ethernet
for ip in 192.168.1.{12,15,16,17,37,157,237}; do
  echo "=== $ip ===";
  ssh codeai@$ip "iwconfig 2>/dev/null || echo 'Wired'" 2>/dev/null || \
  ssh codeaijetson@$ip "iwconfig 2>/dev/null || echo 'Wired'" 2>/dev/null;
done

# Monitor latency under load
# Run during actual K3s workload execution
bash bare-metal-monitoring.sh network-latency
```

### Phase 3: Sustained Load Testing (30 min)
```bash
# Option A: Run K3s workload generator
kubectl run test-pod --image=stress-ng:latest -- \
  --cpu 2 --timeout 300s --verbose

# Option B: Use internal stress test
for pod in $(kubectl get pods -A -o name | head -5); do
  kubectl exec $pod -- stress-ng --cpu 1 --timeout 60s &
done
wait

# Monitor during load
bash bare-metal-monitoring.sh health-check
bash bare-metal-monitoring.sh thermal
```

### Phase 4: Create Comparison Report (10 min)
```bash
# If you saved baseline before optimization
cd ~/fluxibri_core/scripts/ops
bash bare-metal-monitoring.sh compare baseline.txt

# Or create new comparison
bash bare-metal-monitoring.sh full-report > optimization_report_$(date +%Y%m%d).txt
```

---

## Network Latency Investigation Guide

### Current Observations
- **Local latency:** Excellent (0.1-7.6ms)
- **Cross-node latency:** High variance (max 100-120ms)
- **Concern:** Jitter suggests external factors (not bare metal tuning)

### Diagnostic Steps

**1. Check Interface Quality**
```bash
# On each node
ethtool -S eth0  # or eno1, wlan0, etc.
# Look for errors, dropped packets
```

**2. Check for WiFi Interference**
```bash
# Identify WiFi-connected nodes
iwconfig eth0 2>/dev/null && echo "Has WiFi"
iwconfig | grep "Link Quality"  # Check signal strength
```

**3. Monitor Switch/Router**
- Check for port errors on network switch
- Look for spanning tree recalculations
- Verify no traffic shaping rules active

**4. Check K3s Network Plugin**
```bash
# Verify flannel/canal working correctly
kubectl get daemonset -n kube-system | grep -E 'flannel|canal|weave'
kubectl logs -n kube-system -l app=flannel --tail=20
```

### Expected vs. Current

| Scenario | Target | Current | Status |
|----------|--------|---------|--------|
| Single node (local) | <1ms | 0.1-0.13ms | ✅ Excellent |
| Same subnet | <5ms | 4.6-7.6ms | ✅ Good |
| Cross-subnet | <10ms | 7.1-49ms avg | ⚠️ Variable |
| Max acceptable | <100ms | 100-120ms peaks | ⚠️ At threshold |

**Interpretation:** Bare metal tuning helped baseline latency. High variance suggests network infrastructure factors (switch, routing, WiFi), not OS tuning issues.

---

## Power Consumption Measurement

### 💡 If You Have Equipment

**Required:** Wattmeter or smart power strip (e.g., Shelly EM, Tasmota, Killawatt)

**Measurement Plan:**
```bash
# 1. Baseline (before optimization)
# Record idle power consumption for 5 min on each node

# 2. After optimization
# Record idle power consumption again
# Compare reduction

# 3. Under load
# Run sysbench CPU workload
# Measure power consumption under sustained load
```

**Expected Savings:**
- Idle reduction: 10-30% (3-15W per node)
- Annual savings: ~€123/year across 7 nodes

### Without Equipment

Use power estimation based on CPU governors:
```bash
# Get CPU frequency and calculate estimated power
# (Less accurate but provides guidance)
for ip in 192.168.1.{12,15,16,17,37,157,237}; do
  echo "=== $ip ===";
  ssh codeai@$ip "cat /proc/cpuinfo | grep MHz" 2>/dev/null || \
  ssh codeaijetson@$ip "cat /proc/cpuinfo | grep MHz" 2>/dev/null;
done
```

---

## Optimization Verification Checklist

### Core Optimizations ✅
- [x] CPU isolation configured (Kubelet CPU Manager)
- [x] K3s control plane tuned (APIServer, etcd, scheduler)
- [x] Power management enabled (CPU governors persistent)
- [x] Network stack optimized (TCP/IP buffers)
- [x] containerd runtime optimized
- [x] Hardware-specific tuning applied

### Performance Validation ⏳
- [ ] CPU benchmarks completed on all nodes
- [ ] Baseline vs. optimized comparison performed
- [ ] Cross-node latency investigated
- [ ] Sustained load testing completed
- [ ] Power consumption measured (optional)

### Production Readiness ✅
- [x] Cluster stable (7/7 Ready, 61 pods)
- [x] Persistent configuration (survives reboot)
- [x] Thermal management (all <60°C)
- [x] Network connectivity verified
- [x] Monitoring framework in place

---

## Recommended Execution Order

### TODAY (Next 30 minutes)
1. Install sysbench: `bash install-sysbench.sh`
2. Verify installations: Check all nodes have sysbench
3. Run CPU benchmarks: `bash bare-metal-monitoring.sh cpu-perf`
4. Document results: Save benchmark output

### THIS WEEK
1. Investigate network latency if concerning
2. Run sustained load test (30 min)
3. Create comprehensive comparison report
4. Share results with team

### THIS MONTH
1. Set up continuous monitoring (Grafana integration)
2. Deploy Kepler for energy monitoring
3. Fine-tune parameters based on workload
4. Document optimization guide for new nodes

### ONGOING
1. Monitor cluster stability
2. Update optimizations as K3s versions change
3. Track performance trends
4. Extend to new hardware as added

---

## Quick Reference: Key Commands

```bash
# Install sysbench (automated)
cd ~/fluxibri_core/scripts/ops && bash install-sysbench.sh

# CPU performance only
bash bare-metal-monitoring.sh cpu-perf

# Network latency only
bash bare-metal-monitoring.sh network-latency

# Thermal check
bash bare-metal-monitoring.sh thermal

# Full health report
bash bare-metal-monitoring.sh health-check

# Full system report
bash bare-metal-monitoring.sh full-report

# Compare vs baseline
bash bare-metal-monitoring.sh compare baseline.txt

# Cluster status
kubectl get nodes -o wide
kubectl get pods -A
```

---

## Documentation Generated

Created documentation tracking performance results:
- **BARE_METAL_OPTIMIZATION_RESULTS.md** - Complete results & findings
- **install-sysbench.sh** - Automated installation script
- **This plan** - Validation path forward

---

## Next User Action

**Execute this immediately:**
```bash
cd ~/fluxibri_core/scripts/ops
bash install-sysbench.sh
```

**Duration:** ~2-3 minutes for installation, 10 minutes for benchmarks

**Expected Output:** CPU performance metrics for all 7 nodes, ready for comparison analysis.

---

## Questions?

Refer to comprehensive documentation:
- **Quick Start:** `docs/2_how-to/Bare_Metal_Optimization_Quick_Start.md`
- **Technical Reference:** `docs/3_reference/Bare_Metal_Optimization_Guide.md`
- **Complete Index:** `docs/1_tutorials/Bare_Metal_Optimization_Index.md`
- **Performance Results:** `BARE_METAL_OPTIMIZATION_RESULTS.md`
