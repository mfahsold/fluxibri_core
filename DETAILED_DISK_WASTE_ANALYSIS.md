---
title: Detailed Disk Waste Analysis
summary: Manual audit of all cluster nodes identifying major data waste opportunities
updated: 2026-01-05
---

# Detailed Disk Waste Analysis - All Nodes

**Date:** January 5, 2026  
**Analysis Type:** Manual SSH-based audit of top data consumers

---

## 🔴 CRITICAL FINDINGS

### Node 192.168.1.37 (codeai-worker-amd64) - 72% FULL

**Current:** 318G / 466G (125G free)

#### TOP WASTE SOURCES (Can be removed):

| Item | Size | Status | Action |
|------|------|--------|--------|
| **exo-models** | 54GB | ⚠️ CHECK FIRST | Move to external or LanceDB? |
| **/home/codeai** | 36GB | ⚠️ INSPECT | Docker backups, old projects? |
| **/opt/rocm-7.1.0** | 16GB | ⚠️ CHECK | Only if not using AMD GPU |
| **snapd** | 3.1GB | 🟢 SAFE | snap remove snapd && snap purge |
| **apt cache** | 288M | 🟢 SAFE | apt clean |
| **old kernels** | ~500MB | 🟢 SAFE | Keep only last 2 versions |

**POTENTIAL RECOVERY: 109GB+** (if exo-models can be moved)

**Quick Wins (5GB immediate):**
```bash
# Remove snapd (3.1GB)
sudo snap remove snapd && sudo snap purge

# Clean apt cache (288MB)
apt clean

# Remove old kernels (500MB)
apt autoremove --purge

# Clean old logs
sudo journalctl --vacuum=7d
```

**Action Plan:**
1. ✅ Ask user: Can exo-models (54GB) be moved to external storage or LanceDB?
2. ✅ Ask user: What's in /home/codeai (36GB)?
3. ✅ Ask user: Is /opt/rocm (16GB) still needed for GPU workloads?

---

### Node 192.168.1.16 (codeai-fluxibriserver) - 24% FULL

**Current:** 411G / 1.8T (1.3TB free)

#### BREAKDOWN:

| Item | Size | Status |
|------|------|--------|
| **/var/lib** | 124GB | 🔶 NEEDS INSPECTION |
| **/home** | 3.5GB | 🟢 ACCEPTABLE |

**TO INVESTIGATE:**
```bash
# Get breakdown
du -sh /var/lib/* | sort -rh | head -15
```

---

## 🟡 MEDIUM PRIORITY

### Node 192.168.1.12 (raspillm8850 - Control Plane) - 62% FULL

**Current:** Control plane should stay <50%

**Recommendation:** 
- Monitor closely
- Run cleanup CronJob to keep free space >100GB
- Consider offloading non-critical workloads

---

## ✅ GOOD STATUS

| Node | Usage | Status | Notes |
|------|-------|--------|-------|
| 192.168.1.237 (ThinkPad) | 4% | ✅ EXCELLENT | 862GB free |
| 192.168.1.157 (esprimo) | 10% | ✅ EXCELLENT | 120GB free |
| 192.168.1.17 (pi-worker-1) | 17% | ✅ GOOD | Acceptable for RPi |
| 192.168.1.15 (Jetson) | 34% | ✅ IMPROVED | Was 64%, now 37GB free |

---

## QUICK CLEANUP SCRIPT FOR NODE 37

```bash
#!/bin/bash
# Execute on 192.168.1.37

echo "=== Quick Cleanup Node 37 ==="

# 1. Remove snapd (3.1GB)
echo "[1/4] Removing snapd..."
sudo snap remove snapd 2>/dev/null
sudo snap purge 2>/dev/null

# 2. Clean apt cache (288MB)
echo "[2/4] Cleaning apt cache..."
apt clean

# 3. Remove old kernels (500MB)
echo "[3/4] Removing old kernels..."
apt autoremove --purge -y

# 4. Vacuum journals (already done, but safe to repeat)
echo "[4/4] Vacuuming journals..."
sudo journalctl --vacuum=7d

# Show result
echo ""
echo "[RESULT]"
df -h / | tail -1
```

---

## QUESTIONS FOR USER

### Question 1: exo-models (54GB on Node 37)
- **Question:** Are you actively using these Exo models from /var/lib/exo-models?
- **Options:**
  - A) Yes, keep them (they're in use)
  - B) Move to external NAS/storage
  - C) Move to LanceDB (if available)
  - D) Delete (models are backed up elsewhere)
- **Impact if deleted:** 54GB free, Node 37: 72% → 60% full

### Question 2: /home/codeai (36GB on Node 37)
- **Question:** What's consuming 36GB in /home/codeai?
- **Investigation needed:** `du -sh /home/codeai/* | sort -rh`
- **Possible items:** Docker backups, old projects, duplicates, caches
- **Impact:** Could recover 10-20GB safely

### Question 3: /opt/rocm (16GB on Node 37)
- **Question:** Is AMD ROCm still used for GPU acceleration?
- **Options:**
  - A) Yes, keep it (GPU workloads depend on it)
  - B) No, remove it (switched to different GPU backend)
- **Impact if deleted:** 16GB free

---

## PRIORITY ORDER

### Immediate (Do Now) - 3.8GB Recovery:
1. Remove snapd: `sudo snap remove snapd && sudo snap purge` (3.1GB)
2. Clean apt: `apt clean` (288MB)
3. Remove old kernels: `apt autoremove --purge -y` (500MB)

### Conditional (Needs User Input) - 106GB+ Potential:
4. Delete exo-models if moved elsewhere (54GB)
5. Clean /home/codeai if duplicates found (10-20GB)
6. Remove /opt/rocm if not needed (16GB)

### This Week:
7. Monitor Node 192.168.1.12 (Control Plane at 62%)
8. Investigate Node 192.168.1.16 (/var/lib at 124GB)

---

## COMMANDS READY TO RUN

### Safe to Run Immediately (All Nodes):
```bash
# Snapd removal (safe if no snaps installed)
for node in 192.168.1.37 192.168.1.237 192.168.1.157 192.168.1.16 192.168.1.17 192.168.1.12; do
  ssh -o ConnectTimeout=5 codeai@$node "sudo snap remove snapd && sudo snap purge"
done
ssh -o ConnectTimeout=5 codeaijetson@192.168.1.15 "sudo snap remove snapd && sudo snap purge"

# Apt cache cleanup (all nodes)
for node in 192.168.1.37 192.168.1.237 192.168.1.157 192.168.1.16 192.168.1.17 192.168.1.12; do
  ssh -o ConnectTimeout=5 codeai@$node "apt clean && apt autoremove --purge -y"
done
ssh -o ConnectTimeout=5 codeaijetson@192.168.1.15 "apt clean && apt autoremove --purge -y"
```

### Inspect Before Deleting:
```bash
# What's in /home/codeai?
ssh codeai@192.168.1.37 "du -sh /home/codeai/* | sort -rh"

# What's in /var/lib on Node 16?
ssh codeai@192.168.1.16 "du -sh /var/lib/* | sort -rh | head -15"

# Is ROCm in use?
ssh codeai@192.168.1.37 "ls -la /opt/ && du -sh /opt/rocm*"
```

---

## SUMMARY

| Node | Current | Target | Recovery Plan |
|------|---------|--------|----------------|
| 37 | 72% | <60% | Safe: 3.8GB, Conditional: 70GB |
| 16 | 24% | <25% | Investigate /var/lib |
| 12 | 62% | <50% | Monitor, use CronJob |
| Others | <20% | - | ✅ Good |

**Next Step:** Ask user about the 3 questions above, then execute accordingly.
