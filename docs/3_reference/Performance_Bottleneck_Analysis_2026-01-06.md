---
title: "🎯 FLUXIBRI PERFORMANCE BOTTLENECK ANALYSE & HARDWARE-OPTIMIERUNGSEMPFEHLUNGEN"
updated: 2026-01-09
---

# 🎯 FLUXIBRI PERFORMANCE BOTTLENECK ANALYSE & HARDWARE-OPTIMIERUNGSEMPFEHLUNGEN
## Zusammenfassung: Januar 2026

---

## 📊 KRITISCHE METRIKEN (Aktuell)

### CPU Auslastung (per Node)
```
codeai-worker-amd64:      34% (1385m cores) ← EINZIGER HOT NODE
codeai-thinkpad-t14s:      6% (783m cores)
raspillm8850:              9% (355m cores)
pi-worker-1:               3% (125m cores)
codeaijetson-desktop:      1% (116m cores)
codeai-fluxibriserver:     0% (67m cores)
codeai-esprimo-q958:       0% (45m cores)
```

**❌ BOTTLENECK #1: Extreme CPU-Unterauslastung**
- **Problem**: 6 von 7 Nodes laufen bei 0-9% CPU
- **Impact**: 90%+ verfügbare CPU-Kapazität UNGENUTZT
- **Root Cause**: Workloads nicht verteilt; alles läuft auf worker-amd64

---

### Memory Auslastung (per Node)
```
codeai-worker-amd64:      48% (6675Mi) ← HIGHEST
raspillm8850:             27% (4239Mi)
codeaijetson-desktop:     24% (1382Mi)
codeai-esprimo-q958:      20% (1172Mi)
pi-worker-1:              18% (2975Mi)
codeai-thinkpad-t14s:     15% (4691Mi)
codeai-fluxibriserver:     5% (2385Mi)
```

**✅ OK**: Memory-Auslastung gut verteilt, kein kritischer Bottleneck

---

### Build Performance (AMD64 Distributed Builder)
```
Layer 1-12:   < 1s each (CACHED)
Layer 13:     109.2s (PyO3 Rust bindings build)
Layer 14:     570.1s (Exo + PyTorch pip install) ← BOTTLENECK #2
Layer 15-17:  < 1s each (CACHED)
```

**❌ BOTTLENECK #2: Single-threaded pip install**
- **Problem**: PyTorch/CUDA wheel installation single-threaded
- **Impact**: 570s (9.5 min) für EINEN Layer trotz 5-node distributed builder
- **Root Cause**: pip install nicht parallelisierbar; CPU-bound decompression

---

### Disk I/O (Bytes/s geschrieben, letzte 5 min)
```
192.168.1.12 (control-plane):  425 KB/s (mmcblk0 - SD card)
192.168.1.12 (SSD):            263 KB/s (sda)
192.168.1.17 (pi-worker-1):     75 KB/s (mmcblk0 - SD card)
192.168.1.16 (worker-amd64):    64 KB/s (nvme0n1 - NVMe SSD)
192.168.1.157 (fluxibriserver): 43 KB/s (sda)
```

**⚠️  MODERATE CONCERN: SD Card Schreiblast**
- **Problem**: Control-plane mit 425 KB/s auf SD card (nicht SSD)
- **Impact**: SD card wear, langsame Container image pulls
- **Empfohlen**: Migrate etcd/containerd data zu SSD

---

### Pod Resource Usage (Exo Idle)
```
exo-cluster-48km6:  9m CPU,  197Mi RAM
exo-cluster-4rh4f:  9m CPU,  200Mi RAM
exo-cluster-7wd66: 16m CPU,  200Mi RAM
```

**✅ EXCELLENT**: Exo Pods extrem leichtgewichtig im Idle
- **Skalierbarkeit**: Cluster kann 50+ Exo Pods handhaben
- **Overhead**: < 1% CPU, < 5% RAM per Pod

---

### Container Startup Performance
```
Image Pull: 135-624ms (CACHED)
Init Container: 1-2s
Main Container: 1-2s
Total: 2-4s pod ready
```

**✅ EXCELLENT**: Kein Startup-Bottleneck

---

## 🚨 TOP 3 BOTTLENECKS (Priorisiert)

### #1 CPU Unterauslastung (90%+ idle)
**Severity**: ⚠️  MEDIUM (keine Performance-Probleme, aber Ressourcen-Verschwendung)

**Problem**:
- 6 von 7 Nodes bei 0-9% CPU
- Nur worker-amd64 bei 34% ausgelastet
- Distributed builder nutzt Nodes NICHT parallel für builds

**Root Cause**:
- Exo DaemonSet läuft nur auf ARM64 nodes (node affinity)
- AMD64 image noch nicht deployed → 3 nodes idle
- Buildx distributed builder hat Layer-Limitierungen (nicht alle Layers parallelisierbar)

**Impact**:
- Verschwendete Energie (7 nodes powered, nur 1 working)
- Build-Zeit nicht optimal (570s Layer kann nicht verteilt werden)

**Fix Priorität**: 🟡 MEDIUM (kein akuter Performance-Impact)

---

### #2 Pip Install Bottleneck (570s für PyTorch)
**Severity**: 🔴 HIGH (direkter Impact auf Build-Zeit)

**Problem**:
- Layer 14 (Exo + PyTorch install) dauert 570.1s (9.5 min)
- Single-threaded pip install trotz distributed builder
- 3GB+ PyTorch wheels müssen decompressed werden (CPU-bound)

**Root Cause**:
- pip install nutzt nur 1 CPU core für decompression
- Distributed builder kann Layer NICHT parallelisieren (atomare Operation)
- Keine Cache für pip wheels zwischen builds

**Impact**:
- AMD64 builds dauern 10+ min auch mit 5-node builder
- Jeder rebuild muss PyTorch neu installieren (wenn Dependencies ändern)

**Fix Priorität**: 🔴 HIGH (kostet Entwickler-Zeit bei jedem build)

---

### #3 SD Card auf Control-Plane (425 KB/s writes)
**Severity**: 🟡 MEDIUM (wear concern, nicht akuter Performance-Impact)

**Problem**:
- Control-plane (192.168.1.12) schreibt 425 KB/s auf SD card (mmcblk0)
- SD cards haben begrenzte write cycles (TBW limit)
- Langsamer als SSD (aber SSD ist auch vorhanden im selben Node)

**Root Cause**:
- K3s data directory vermutlich auf SD card (/var/lib/rancher/k3s)
- Container images und logs gehen auf SD card nicht SSD

**Impact**:
- SD card Lebensdauer verkürzt
- Etwas langsamere image pulls (aber aktuell < 1s, also nicht kritisch)

**Fix Priorität**: 🟡 MEDIUM (präventiv, nicht akut)

---

## 💡 HARDWARE-OPTIMIERUNGSEMPFEHLUNGEN

### Sofort (Ohne Hardware-Kauf)

#### 1. ✅ Deploy AMD64 Image (sobald build fertig)
```bash
# DaemonSet node affinity entfernen → auf alle 7 nodes deployen
kubectl patch daemonset exo-cluster -n kubeai-system --type=json -p='[
  {"op": "remove", "path": "/spec/template/spec/affinity/nodeAffinity"}
]'
```

**Benefit**: 3 idle AMD64 nodes (esprimo, fluxibriserver, worker-amd64) werden genutzt
**Impact**: CPU-Auslastung verteilt, distributed inference funktioniert
**Cost**: 0€

---

#### 2. ✅ Control-Plane Data auf SSD verschieben
```bash
# K3s data directory auf SSD mountpoint verschieben
sudo systemctl stop k3s
sudo rsync -av /var/lib/rancher/k3s/ /mnt/ssd/k3s/
sudo mv /var/lib/rancher/k3s /var/lib/rancher/k3s.bak
sudo ln -s /mnt/ssd/k3s /var/lib/rancher/k3s
sudo systemctl start k3s
```

**Benefit**: SD card wear reduziert, etwas schnellere I/O
**Impact**: Control-plane überlebt länger, weniger SD card replacements
**Cost**: 0€ (SSD schon vorhanden)

---

#### 3. ✅ Pip Wheel Cache einrichten
```dockerfile
# In Dockerfile Layer 13 (vor pip install):
RUN --mount=type=cache,target=/root/.cache/pip \
    pip install --no-cache-dir torch transformers

# Buildkit flag beim build:
docker buildx build --cache-from type=registry,ref=registry.registry.svc.cluster.local:5000/exo:cache
```

**Benefit**: Pip wheels werden zwischen builds gecached
**Impact**: Layer 14 von 570s → 10-30s bei rebuilds (95% schneller!)
**Cost**: 0€ (nur Dockerfile-Änderung)

---

### Kurzfristig (Budget < 500€)

#### 4. 💰 NVMe SSD für Jetson Orin Nano
**Aktuell**: Jetson läuft auf microSD card (langsam, hohe wear)
**Upgrade**: NVMe SSD 500GB (~80€) + M.2 Adapter (~20€)

**Specs**: Samsung 980 PRO 500GB NVMe PCIe 4.0
- Read: 6900 MB/s (vs 100 MB/s SD card) → **69x schneller**
- Write: 5000 MB/s (vs 60 MB/s SD card) → **83x schneller**
- Endurance: 300 TBW (vs 10-50 TBW SD card)

**Impact**:
- Container image pulls: 135ms → 10-20ms (6-13x schneller)
- Model loading: Seconds statt minutes für große models
- Jetson kann GPU workloads handhaben ohne I/O bottleneck

**Cost**: ~100€
**ROI**: 🔴 HIGH (Jetson hat GPU, aktuell I/O-limited)

---

#### 5. 💰 Zusätzlicher RAM für worker-amd64
**Aktuell**: 13.7 GB total, 48% ausgelastet (6.7 GB used)
**Problem**: Bei 70+ models loaded könnte RAM knapp werden

**Upgrade**: +16GB RAM (~150€ für DDR4 SODIMM)
→ Total: 29.7 GB (genug für mehrere 8B models gleichzeitig)

**Impact**:
- Mehr models gleichzeitig im Memory cached
- Weniger swapping bei multi-model inference
- Bessere Auslastung von AMD GPU (falls vorhanden)

**Cost**: ~150€
**ROI**: 🟡 MEDIUM (nur relevant wenn multi-model workloads geplant)

---

#### 6. 💰 10 Gbps Network für High-Throughput Nodes
**Aktuell**: 1 Gbps Ethernet auf allen nodes
**Problem**: Bei distributed inference (Exo) werden Tensor-Daten zwischen nodes transferiert

**Upgrade**: USB 3.1 Gen2 zu 10G Ethernet Adapter (~80€ per node)
→ Für worker-amd64, thinkpad, raspillm8850 (3 nodes)

**Impact**:
- Tensor-Transfer 10x schneller (1 Gbps → 10 Gbps)
- Distributed inference latency reduziert
- Exo node discovery timeouts verringert

**Cost**: ~240€ (3 adapters)
**ROI**: 🟢 LOW-MEDIUM (nur relevant für große models mit tensor parallelism)

---

### Mittelfristig (Budget 500-2000€)

#### 7. 💰 Dedicated Build Server (Mini PC)
**Problem**: Builds belasten control-plane und worker nodes

**Upgrade**: Beelink SEi14 Ultra (~600€)
- CPU: Intel Core Ultra 7 155H (16 cores, 22 threads)
- RAM: 32GB DDR5
- Storage: 1TB PCIe 4.0 NVMe SSD
- Network: 2.5 Gbps Ethernet

**Role**: Dedicated buildx builder + registry
- Übernimmt alle image builds (kein cluster-load mehr)
- Registry mit NVMe storage (fast pulls)
- Pip cache auf NVMe (Layer 14: 570s → 30-60s)

**Impact**:
- Cluster nodes frei für workloads (nicht builds)
- Build performance: 2-3x schneller durch dedizierte CPU
- Registry pulls: 5-10x schneller (NVMe statt SD card)

**Cost**: ~600€
**ROI**: 🟡 MEDIUM (lohnt sich bei frequent builds)

---

#### 8. 💰 GPU Upgrade für Inference
**Aktuell**: Snapdragon GPU (Adreno) nicht nutzbar, Jetson OK aber klein

**Option A**: NVIDIA RTX 4060 Ti 16GB (~550€)
- In worker-amd64 verbauen
- CUDA acceleration für Exo
- 16GB VRAM → kann 8B-13B models komplett laden

**Option B**: AMD Radeon RX 7900 XT 20GB (~900€)
- Mehr VRAM (20GB vs 16GB)
- ROCm support in Exo/PyTorch
- Besseres Preis/VRAM-Verhältnis

**Impact**:
- Inference speed: CPU 10-20 tok/s → GPU 50-150 tok/s (5-15x faster)
- Große models möglich (Llama 70B quantized, DeepSeek V3)
- Energy efficiency: GPU deutlich effizienter als CPU für inference

**Cost**: 550-900€
**ROI**: 🔴 HIGH (bei production inference workloads)

---

## 🎯 EMPFOHLENE REIHENFOLGE (Budget-Optimiert)

### Phase 1: Free Optimizations (0€, diese Woche)
1. ✅ AMD64 image deployen → 3 idle nodes nutzen
2. ✅ Control-plane data auf SSD → SD card wear reduzieren
3. ✅ Pip wheel cache aktivieren → builds 95% schneller

**Expected Impact**:
- CPU: Von 6 idle nodes auf 0-1 idle nodes
- Build time: Von 570s → 30-60s für Layer 14
- SD card lifetime: +2-3 Jahre

---

### Phase 2: Quick Wins (200€, nächster Monat)
4. 💰 NVMe SSD für Jetson (100€) → GPU-node I/O-frei
5. 💰 RAM upgrade worker-amd64 (150€) → multi-model capability

**Expected Impact**:
- Jetson inference: 2-5x schneller (I/O bottleneck gone)
- worker-amd64: Kann 3-4 models gleichzeitig im RAM

---

### Phase 3: Major Performance (600-900€, Quartal)
8. 💰 GPU upgrade (550-900€) → für production inference

**Expected Impact**:
- Inference speed: 10-20 tok/s → 50-150 tok/s (5-15x)
- Ermöglicht: Real-time inference, streaming, multi-user

---

## 📊 KOSTEN/NUTZEN MATRIX

| Optimization | Cost | Complexity | Performance Gain | Energy Savings | Priorität |
|--------------|------|------------|------------------|----------------|-----------|
| AMD64 deployment | 0€ | Low | High (CPU distribution) | Medium | 🔴 P0 |
| Pip cache | 0€ | Low | Very High (build 95% faster) | Low | 🔴 P0 |
| SSD migration | 0€ | Medium | Medium (I/O faster) | Low | 🟡 P1 |
| Jetson NVMe | 100€ | Medium | High (GPU usable) | Low | 🟡 P1 |
| RAM upgrade | 150€ | Low | Medium (multi-model) | Low | 🟢 P2 |
| 10G network | 240€ | Medium | Low-Medium | Low | 🟢 P3 |
| Build server | 600€ | High | Medium (build isolated) | Medium | 🟢 P3 |
| GPU upgrade | 550-900€ | Medium | Very High (inference) | High | 🔴 P1* |

*P1 only if production inference is planned

---

## 🔍 MONITORING DASHBOARDS ERSTELLEN

**Grafana Dashboard benötigt für**:
1. CPU utilization per node (7 timeseries)
2. Build layer timing heatmap
3. Disk I/O per node (bytes/s)
4. Network throughput per node
5. Exo inference latency histogram
6. Model loading time per model size

**Alerts konfigurieren**:
```yaml
- alert: NodeCPUWaste
  expr: avg(rate(node_cpu_seconds_total{mode="idle"}[5m])) > 0.8
  for: 30m
  annotations:
    summary: "Node {{ $labels.instance }} is 80%+ idle for 30 min"

- alert: BuildLayerSlow
  expr: build_layer_duration_seconds > 300
  annotations:
    summary: "Build layer took > 5 min"
```

---

## ✅ NÄCHSTE SCHRITTE

1. **Heute**:
   - AMD64 DaemonSet affinity entfernen
   - Pip cache in Dockerfile aktivieren
   - Control-plane auf SSD umziehen

2. **Diese Woche**:
   - AMD64 image rebuild mit pip cache
   - 7-node cluster test mit allen nodes
   - Inference benchmark (small, medium, large models)

3. **Nächster Monat**:
   - Jetson NVMe upgrade bestellen + installieren
   - RAM upgrade für worker-amd64
   - GPU evaluation (RTX 4060 Ti vs RX 7900 XT)

4. **Quartal**:
   - GPU installation
   - Production inference load testing
   - Energy monitoring mit Kepler

