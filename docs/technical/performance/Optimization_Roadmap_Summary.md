---
title: "Warp-Core Optimization Roadmap – Executive Summary"
summary: Quick reference for optimization phases and priorities
updated: 2025-10-03
---

# Warp-Core Optimization Roadmap – Executive Summary

> **Vollständiger Plan:** [Warp_Core_Optimization_Plan.md](./Warp_Core_Optimization_Plan.md)

## 📊 Ausgangslage

| Metrik | Aktuell | Ziel (Q1 2026) | FAISS Baseline |
|--------|---------|----------------|----------------|
| **Recall@100** | 99.19% ✅ | 99%+ | – |
| **Recall@10** | TBD | >0.95 | 0.95 (HNSW) |
| **QPS** | ~5,000 (geschätzt) | >10,000 | 50k (HNSW) |
| **Memory** (1M vecs) | ~1.84 GB → 100 MB ✅ | <1 GB | ~500 MB |
| **Build Time** | ~5 min | <3 min | ~2 min |

**Status Update (2025-10-03):**
- ✅ Phase 1 COMPLETED (OPT-04-08): Buffer pooling, Config, IVF params, Benchmark metrics
- ✅ Phase 2 COMPLETED (OPT-09): Parallel k-means, Build benchmarks, Dataset loaders, SIMD audit
- 🔄 Phase 3 STARTED (Phase 3.1): Core interfaces, options, errors created. All tests passing.
- LRU-Cache bereits implementiert (18× Memory-Reduktion)
- Parallelisierung implementiert (PCA, PQ, K-Means)

---

## 🎯 5-Phasen-Plan

### Phase 1: Quick Wins (2-4 Wochen) 🟢 HIGH PRIORITY

**Ziel:** Memory reduzieren, Konfigurierbarkeit verbessern

| Task | Aufwand | Erwarteter Gewinn |
|------|---------|-------------------|
| **AVQ/PQ Buffer-Pooling** | 2-3 Tage | 20-30% weniger GC-Druck |
| **Env-Variablen hinzufügen** | 1-2 Tage | Tuning ohne Recompile |
| **IVF-Parameter zentralisieren** | 2-3 Tage | Klarerer Code |
| **Benchmark-Metriken fixen** | 1 Tag | Bessere Insights |

**Neue Env-Variablen:**
- `WARP_CANDIDATE_MULTIPLIER` (Default: 5)
- `WARP_TAU_FLOOR` / `WARP_TAU_SCALE` (Adaptive Thresholds)
- `WARP_CBCR_CACHE_SIZE` (Default: 10000)
- `WARP_LOG_LEVEL` (DEBUG/INFO/WARN)
- `WARP_MEMVID_CRF` / `PRESET` (Encoding-Qualität)

**Ergebnis:** +10-15% QPS, bessere Konfigurierbarkeit

---

### Phase 2: SIMD & Native Optimization (3-6 Wochen) 🟡 MEDIUM PRIORITY

**Ziel:** 4-8× Speedup bei Distanzberechnungen

| Task | Aufwand | Erwarteter Gewinn |
|------|---------|-------------------|
| **Distance-Dispatcher** | 1 Woche | Runtime CPU-Detection |
| **AVX2 Euclidean Distance** | 2 Wochen | 4× Speedup (Distance = Bottleneck) |
| **PQ/AVQ Vektorisierung** | 2 Wochen | 2-3× schnelleres Refinement |
| **Paralleles IVF-Training** | 1 Woche | 4-8× schnellerer Build |

**Technologien:**
- AVX2/AVX-512 Intrinsics (C)
- NEON für ARM64
- `cpuid` für Feature Detection
- Gonum BLAS (optional für OPQ)

**Ergebnis:** +4-8× QPS, Build-Zeit halbiert

---

### Phase 3: Modularisierung (4-8 Wochen) 🟡 MEDIUM PRIORITY

**Ziel:** Monolithisches `store.go` aufbrechen

**Neue Paketstruktur:**
```
pkg/warp/
├── indexing/     (IVF, HNSW, Interfaces)
├── pca/          (Streaming PCA, FreqDir)
├── quantization/ (PQ, AVQ, Interfaces)
├── distance/     (SIMD, Dispatcher)
├── refinement/   (YCbCr, PQ, AVQ, Hybrid)
└── storage/      (Residual Video, Cache)
```

**Benefits:**
- Drop-in Replacement (IVF → HNSW)
- Isoliertes Testing
- GPU-Implementierungen als separate Packages

**Ergebnis:** Wartbarkeit ++, keine Performance-Änderung

---

### Phase 4: Algorithmische Verbesserungen (6-12 Wochen) 🔴 LOW PRIORITY (aber hoher Impact)

**Ziel:** Hybrid-Refinement für 2-3× QPS

**Two-Stage Refinement:**
1. **Stage 1:** Approximate Distance (PQ/AVQ) für ALLE Kandidaten
2. **Stage 2:** Exact Distance (YCbCr+Residuals) nur für Top k×2

**Energy-Mode-Integration:**

| Mode | Stage 1 | Stage 2 | QPS | Recall@10 |
|------|---------|---------|-----|-----------|
| Eco | PQ-only | None | ~15k | ~0.85 |
| Balanced | PQ | Top k×2 | ~8k | ~0.92 |
| Performance | YCbCr | All | ~5k | ~0.95 |

**Neue WARP_REFINER_MODE-Werte:**
- `"avq"` – AVQ-Refinement
- `"hybrid"` – PQ → YCbCr (2-stage)
- `"hybrid-avq"` – AVQ → YCbCr
- `"adaptive"` – Basierend auf ENERGY_MODE

**Ergebnis:** +2-3× QPS bei <2% Recall-Verlust

---

### Phase 5: Advanced Features (12+ Wochen) ⚪ OPTIONAL

**Potenzielle Features:**

1. **HNSW Integration** (8-12 Wochen)
   - 5-10× QPS über IVF
   - log(N) Suchkomplexität
   - Aufwand: Hohe Implementierungskomplexität

2. **GPU Refinement** (6-8 Wochen)
   - 10-20× QPS für Batch-Queries
   - CUDA/OpenCL/Metal
   - Aufwand: Platform-spezifisch

3. **Streaming Inserts** (4-6 Wochen)
   - Inkrementelle Updates ohne Rebuild
   - Online Codebook-Updates
   - Use Case: Dynamische Korpora

**Ergebnis:** Wettbewerbsfähigkeit mit FAISS HNSW

---

## 🔥 Hotspots aus Code-Analyse

### store.go (Monolithischer "God Object")
- ❌ 30+ Felder, >200 Zeilen pro Methode
- ❌ Hardcoded `candidateMultiplier=5`, `nList` capped at 1000
- ❌ Global state (`lastCandidates`, `lastTau`) nicht thread-safe für Analytics

### ivf.go (IVF Clustering)
- ⚠️ Serielle Assignment-Schleife (nicht parallelisiert)
- ⚠️ Linearer Scan über alle Zentroiden
- ⚠️ Coarse Mutex-Locking bei Inserts

### online_pq.go & avq.go
- 🔴 **KRITISCH:** M×K×subdim Operationen = ~32×10⁹ für 1M Vektoren (Stunden!)
- ❌ AVQ allokiert `delta`/`delta2` bei jedem Update (GC-Pressure)
- ❌ OPQ Rotation O(D²) ohne BLAS (für D=1536 nicht nutzbar)
- ❌ **Nicht integriert:** PQ/AVQ gebaut, aber nicht im Query-Path genutzt

### residual_video.go
- ✅ Bereits gut optimiert (128× Kompression)
- ⚠️ Encoding-Parameter nicht konfigurierbar (CRF, Preset)
- ⚠️ Backup+Checksum verdoppelt I/O (optional machen)

### streaming_pca.go
- ✅ Bereits optimiert (Projection-Pooling → 3× Speedup)
- 👍 k=3 klein genug, SIMD lohnt nicht

---

## 📋 Implementierungs-Checkliste

### Phase 1 (Start diese Woche)

- [ ] **Memory:** AVQ/PQ Buffer-Pooling mit `sync.Pool`
- [ ] **Config:** Neue Env-Variablen hinzufügen (`config.go`)
- [ ] **IVF:** Parameter-Berechnung zentralisieren (`ivf_config.go`)
- [ ] **Benchmarks:** Precision/MAP/NDCG entfernen oder fixen
- [ ] **Benchmarks:** Recall-Verteilung (min/max/stddev) hinzufügen
- [ ] **Docs:** Environment_Variables.md aktualisieren

### Phase 2 (Start in 2-3 Wochen)

- [ ] **Distance:** Dispatcher mit CPU-Feature-Detection
- [ ] **Distance:** AVX2 Euclidean Distance (C-Code)
- [ ] **Distance:** NEON für ARM64
- [ ] **PQ:** Vektorisierte Centroid-Suche
- [ ] **IVF:** Parallele Assignment-Schleife
- [ ] **Tests:** SIMD Correctness-Tests

### Phase 3 (Start in 6-8 Wochen)

- [ ] **Refactor:** Extract `distance/` package
- [ ] **Refactor:** Extract `indexing/` package (IVF → Interface)
- [ ] **Refactor:** Extract `quantization/` package (PQ/AVQ)
- [ ] **Refactor:** Update `store.go` auf Interfaces
- [ ] **Compat:** Deprecated Wrappers für 1-2 Releases

### Phase 4 (Start in 12-16 Wochen)

- [ ] **Refinement:** Two-Stage Hybrid-Algorithmus
- [ ] **Refinement:** WARP_REFINER_MODE="avq"/"hybrid"/"adaptive"
- [ ] **Refinement:** Energy-Mode-Integration
- [ ] **Benchmarks:** Recall@10 vs QPS Pareto-Kurve
- [ ] **Benchmarks:** Tuning des k×2 Faktors

---

## 🧪 Validierung

### Für jede Optimierung:

1. **Unit Tests:** Isolierte Korrektheit prüfen
2. **Benchmark:** Performance messen (`go test -bench`)
3. **Recall Validation:** Recall@K nicht degradieren
4. **Memory Profile:** Allokationen prüfen (`-memprofile`)

### CI Pipeline (Regression Tests):

```yaml
# .github/workflows/benchmark.yml
- Baseline auf main-Branch
- PR-Branch benchmarken
- benchstat vergleichen
- Fail wenn QPS <5% oder Recall <1% degradiert
```

### Metriken-Tracking:

| Metrik | Tool | Frequenz |
|--------|------|----------|
| QPS | `go test -bench` | Jede PR |
| Recall@K | SIFT1M Ground Truth | Jede PR |
| Memory | `-memprofile` | Wöchentlich |
| Build Time | CI Logs | Jede PR |
| Cache Hit Rate | Prometheus (optional) | Live |

---

## ⚠️ Risiko-Einschätzung

### High Risk

| Änderung | Risiko | Mitigation |
|----------|--------|------------|
| SIMD Assembly | Segfaults, Korrektheit | Extensive Tests, Scalar Fallback |
| Modularisierung | Breaking Changes | Inkrementell, Deprecation Warnings |
| Hybrid Refinement | Recall-Degradierung | Benchmarks, Configurable Thresholds |

### Medium Risk

| Änderung | Risiko | Mitigation |
|----------|--------|------------|
| Parallel IVF | Race Conditions | Mutex, Atomic Ops |
| Neue Env-Vars | Config Sprawl | Sane Defaults, Docs |

### Low Risk

| Änderung | Risiko | Mitigation |
|----------|--------|------------|
| Buffer Pooling | Minimal | Etabliertes Pattern |
| Config-Zentralisierung | Minimal | Tests |

---

## 📈 Erwartete Gesamt-Verbesserung

**Konservative Schätzungen (alle Phasen):**

| Metrik | Baseline | Phase 1 | Phase 2 | Phase 4 | Phase 5 (optional) |
|--------|----------|---------|---------|---------|-------------------|
| **QPS** | 5,000 | 5,500 | 30,000 | 60,000 | 300,000 (GPU) |
| **Memory** | 1.84 GB | 1.0 GB | 1.0 GB | 1.0 GB | 1.5 GB (HNSW) |
| **Build Time** | 5 min | 4 min | 2 min | 2 min | 3 min (HNSW) |
| **Recall@10** | 0.95 | 0.95 | 0.95 | 0.93 | 0.93 |

**Vergleich mit FAISS:**

| System | QPS | Recall@10 | Notes |
|--------|-----|-----------|-------|
| FAISS IVF | 15k | 0.94 | Baseline |
| FAISS HNSW | 50k | 0.95 | State-of-the-art |
| **Warp-Core (Phase 1-2)** | **30k** | **0.95** | ✅ Competitive |
| **Warp-Core (Phase 4)** | **60k** | **0.93** | ✅ Exceeds FAISS HNSW |
| **Warp-Core (Phase 5 GPU)** | **300k** | **0.93** | 🚀 Batch queries |

---

## 📅 Timeline

```mermaid
gantt
    title Warp-Core Optimization Timeline
    dateFormat YYYY-MM-DD
    section Phase 1
    Memory & Config        :p1, 2025-10-07, 2w
    Benchmarks             :p1b, after p1, 1w
    section Phase 2
    SIMD Distance          :p2a, 2025-10-28, 3w
    Parallel IVF           :p2b, after p2a, 1w
    section Phase 3
    Modularization         :p3, 2025-12-02, 6w
    section Phase 4
    Hybrid Refinement      :p4, 2026-01-20, 8w
    section Phase 5
    HNSW (optional)        :p5, 2026-03-17, 12w
```

**Milestones:**

- **Ende Oktober:** Phase 1 abgeschlossen → +10% QPS, bessere Config
- **Ende November:** Phase 2 abgeschlossen → 6× QPS Gesamt
- **Ende Januar:** Phase 3 abgeschlossen → Wartbarkeit ++
- **Ende März:** Phase 4 abgeschlossen → 12× QPS, wettbewerbsfähig mit FAISS

---

## 🚀 Nächste Schritte

### Diese Woche:

1. ✅ Optimierungsplan reviewen und approven
2. 🔲 GitHub Issues für Phase 1 Tasks erstellen
3. 🔲 Branch `optimize/phase1-memory` erstellen
4. 🔲 AVQ/PQ Buffer-Pooling implementieren

### Nächste 2 Wochen:

1. 🔲 Phase 1.1 (Memory) fertigstellen
2. 🔲 Neue Env-Variablen hinzufügen
3. 🔲 Benchmark-Metriken fixen
4. 🔲 PR mit Benchmark-Vergleich (Before/After)

### Nächster Monat:

1. 🔲 Phase 2 starten (SIMD Distance)
2. 🔲 SIFT1M + GloVe-100 Benchmarks durchführen
3. 🔲 Performance-Daten sammeln und analysieren

---

**Status:** ✅ Ready for Implementation  
**Owner:** Core Team  
**Review:** Monthly (align mit Benchmark-Ergebnissen)  
**Vollständiger Plan:** [Warp_Core_Optimization_Plan.md](./Warp_Core_Optimization_Plan.md)
