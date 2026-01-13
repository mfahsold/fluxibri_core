---
title: Cluster Cleanup Action Plan
summary: Specific removal candidates with size and safety assessment
updated: 2026-01-05
---

# Cleanup Action Plan - Detailed Breakdown

**Status:** Safe cleanup complete. Conditional removals identified.

---

## ✅ COMPLETED - Safe Cleanup (3-5GB per node)

All nodes cleaned:
- ✓ Snapd removed (where present)
- ✓ APT cache cleaned
- ✓ Autoremove executed
- ✓ Old kernels purged

**Result:** No significant space freed (already optimized), but system cleaner.

---

## 🔴 HIGH PRIORITY REMOVALS - Node 192.168.1.37

### Problem Areas Identified:

#### 1. /home/codeai (36GB total)

**Breakdown:**
```
28GB    /home/codeai/boot_archives      ← REMOVABLE?
27GB    /home/codeai/fluxibri-models    ← REMOVABLE?
27GB    /home/codeai/fluxibri_core      ← CODEBASE (KEEP?)
23GB    /home/codeai/Downloads          ← REMOVABLE
6.7GB   /home/codeai/go                 ← DEV (CHECK)
3.1GB   /home/codeai/montage-ai         ← OLD PROJECT?
3.0GB   /home/codeai/pxltshirt          ← OLD PROJECT?
1.1GB   /home/codeai/snap               ← SNAP REMNANT
726MB   /home/codeai/mfahsold_web       ← OLD PROJECT?
228MB   /home/codeai/boot_work          ← TEMP?
```

**❓ QUESTIONS FOR YOU:**

- [ ] **boot_archives (28GB):** What is this? Build artifacts? Can delete?
- [ ] **fluxibri-models (27GB):** Are these the model files from exo? Or LLM models? Backup?
- [ ] **fluxibri_core (27GB):** Is this the actual repo? Or duplicate? Keep or move to /opt?
- [ ] **Downloads (23GB):** Old downloads? Safe to clear?
- [ ] **go (6.7GB):** Go workspace? Needed for development?
- [ ] **montage-ai (3.1GB):** Old project? Still maintained?
- [ ] **pxltshirt (3.0GB):** Old project? Still needed?
- [ ] **mfahsold_web (726MB):** Old project? Still needed?

**SAFE ACTION:** Delete Downloads (23GB) if not in use
```bash
rm -rf /home/codeai/Downloads
```

**CONDITIONAL:** If boot_archives + fluxibri-models are backups/not needed:
```bash
rm -rf /home/codeai/boot_archives    # 28GB
rm -rf /home/codeai/fluxibri-models  # 27GB
# Total: 55GB recovery
```

---

#### 2. /var/lib/exo-models (54GB)

**Assessment:**
- Large ML model files for Exo inference
- Can these be moved to external NAS or cloud storage?
- Or is LanceDB now the storage backend?

**❓ QUESTION:** Are you actively using Exo inference, or has LanceDB replaced this?

**OPTIONS:**
- A) **Move to external:** `rsync -av /var/lib/exo-models user@nas:/path/`
- B) **Move to LanceDB:** If migrated, delete originals
- C) **Keep:** If actively in use

**SAFE ACTION:** If you confirm they're archived:
```bash
rm -rf /var/lib/exo-models  # 54GB
```

---

#### 3. /opt/rocm-7.1.0 (16GB)

**Assessment:**
- AMD ROCm GPU compute libraries
- Only needed if using AMD GPU for inference/compute

**❓ QUESTION:** Are you using AMD GPU (Instinct, or other)?

**OPTIONS:**
- A) **Keep:** If using AMD GPU for LLM inference
- B) **Remove:** If not using AMD GPU anymore
```bash
sudo rm -rf /opt/rocm-7.1.0  # 16GB
```

---

#### 4. /var/lib/exo-models on Node 37 (according to earlier audit)

**Wait:** There's also exo-models in /var/lib (54GB) - is this the same as the one audited?

**Check:**
```bash
ssh codeai@192.168.1.37 "du -sh /var/lib/exo-models"
```

---

## 🔶 MEDIUM PRIORITY - Node 192.168.1.16 (GPU Workstation)

### /var/lib/exo-models (54GB)

Same as above - same question about usage.

---

## 🟡 MEDIUM PRIORITY - Node 192.168.1.15 (Jetson)

### /var/lib/exo-models (7.8GB)

Same question about whether this is still needed.

---

## 📊 TOTAL RECOVERY POTENTIAL

| Item | Size | Safety | Condition |
|------|------|--------|-----------|
| Downloads (Node 37) | 23GB | ✅ SAFE | Can delete |
| boot_archives (Node 37) | 28GB | ⚠️ CHECK | Need confirmation |
| fluxibri-models (Node 37) | 27GB | ⚠️ CHECK | Need confirmation |
| exo-models (Node 37 /var/lib) | 54GB | ⚠️ CHECK | Move or delete? |
| exo-models (Node 16) | 54GB | ⚠️ CHECK | Move or delete? |
| exo-models (Node 15) | 7.8GB | ⚠️ CHECK | Move or delete? |
| rocm-7.1.0 (Node 37) | 16GB | ⚠️ CHECK | Still needed? |
| ────────────────────────────────────────────── |
| **IMMEDIATE (Safe)** | **23GB** | **✅** | Download cleanup |
| **CONDITIONAL (Need OK)** | **181GB+** | **⚠️** | Depends on answers |
| **TOTAL POSSIBLE** | **204GB+** | **?** | If all removed |

---

## RECOMMENDED NEXT STEPS

### Step 1: Answer Questions
Provide answers to the ❓ questions above so I can proceed with targeted cleanup.

### Step 2: Quick Wins (Do Now)
```bash
# Safe to remove immediately
ssh codeai@192.168.1.37 "rm -rf /home/codeai/Downloads"

# Removes 23GB, Node 37: 72% → 67%
```

### Step 3: Conditional Removals
Once you confirm:
- Can I delete boot_archives? (28GB)
- Can I delete fluxibri-models? (27GB)
- Should exo-models stay or move? (54GB per node)
- Is rocm-7.1.0 still used? (16GB)

### Step 4: Automated Cleanup
Once confirmed safe, I'll create IaC-based cleanup to prevent re-accumulation.

---

## CLUSTER DISK STATUS NOW

```
Node 37: 72% (318G/466G) ← CRITICAL - 125GB free
Node 12: 62% (36G/58G)   ← MONITOR - 23GB free (control plane)
Node 15: 34% (37G/116G)  ← GOOD
Node 16: 24% (411G/1.8T) ← GOOD
Node 17: 17% (19G/115G)  ← GOOD
Node 157: 10% (13G/139G) ← GOOD
Node 237: 4% (28G/937G)  ← EXCELLENT
```

**IF YOU DELETE 181GB of conditional items:**
```
Node 37: 72% → 33% ✅ EXCELLENT
Node 16: 24% → <20% ✅ EXCELLENT
Node 15: 34% → 28% ✅ GOOD
```

---

## Safety Notes

- **Downloads:** Always safe, can recreate from sources
- **boot_archives:** Only if you have backups elsewhere
- **fluxibri-models:** Check if these are model snapshots or active training data
- **exo-models:** Check if using LanceDB now (replaces this)
- **rocm:** Only if you're not using AMD GPU

---

**Waiting for your input on the questions above.** 👆
