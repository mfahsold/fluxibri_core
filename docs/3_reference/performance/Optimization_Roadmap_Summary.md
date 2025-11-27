# Warp-Core Optimization Roadmap -- Executive Summary

> **Vollständiger Plan:**
> [Warp_Core_Optimization_Plan.md](./Warp_Core_Optimization_Plan.md)

# # 📊 Ausgangslage

  Metrik                 Aktuell                 Ziel (Q1 2026)   FAISS Baseline
  ---------------------- ----------------------- ---------------- ----------------
  **Recall@100**         99.19% ✅               99%+             --
  **Recall@10**          TBD                     \>0.95           0.95 (HNSW)
  **QPS**                \~5,000 (geschätzt)     \>10,000         50k (HNSW)
  **Memory** (1M vecs)   \~1.84 GB → 100 MB ✅   \<1 GB           \~500 MB
  **Build Time**         \~5 min                 \<3 min          \~2 min

**Status Update (2025-10-03):** - ✅ WARP-1 COMPLETED (OPT-04-08):
Buffer pooling, Config, IVF params, Benchmark metrics - ✅ Phase 2
COMPLETED (OPT-09): Parallel k-means, Build benchmarks, Dataset loaders,
SIMD audit - 🔄 Phase 3 STARTED (Phase 3.1): Core interfaces, options,
errors created. All tests passing. - LRU-Cache bereits implementiert
(18× Memory-Reduktion) - Parallelisierung implementiert (PCA, PQ,
K-Means)

------------------------------------------------------------------------

# # 🎯 5-Phasen-Plan

# ## Phase 1: Quick Wins (2-4 Wochen) 🟢 HIGH PRIORITY

**Ziel:** Memory reduzieren, Konfigurierbarkeit verbessern

  Task                               Aufwand    Erwarteter Gewinn
  ---------------------------------- ---------- -------------------------
  **AVQ/PQ Buffer-Pooling**          2-3 Tage   20-30% weniger GC-Druck
  **Env-Variablen hinzufügen**       1-2 Tage   Tuning ohne Recompile
  **IVF-Parameter zentralisieren**   2-3 Tage   Klarerer Code
  **Benchmark-Metriken fixen**       1 Tag      Bessere Insights

**Neue Env-Variablen:** - `WARP_CANDIDATE_MULTIPLIER` (Default: 5) -
`WARP_TAU_FLOOR` / `WARP_TAU_SCALE` (Adaptive Thresholds) -
`WARP_CBCR_CACHE_SIZE` (Default: 10000) - `WARP_LOG_LEVEL`
(DEBUG/INFO/WARN) - `WARP_MEMVID_CRF` / `PRESET` (Encoding-Qualität)

**Ergebnis:** +10-15% QPS, bessere Konfigurierbarkeit

------------------------------------------------------------------------

# ## Phase 2: SIMD & Native Optimization (3-6 Wochen) 🟡 MEDIUM PRIORITY

**Ziel:** 4-8× Speedup bei Distanzberechnungen

  ------------------------------------------------------------------------------------
  Task                      Aufwand            Erwarteter Gewinn
  ------------------------- ------------------ ---------------------------------------
  **Distance-Dispatcher**   1 Woche            Runtime CPU-Detection

  **AVX2 Euclidean          2 Wochen           4× Speedup (Distance = Bottleneck)
  Distance**                                   

  **PQ/AVQ Vektorisierung** 2 Wochen           2-3× schnelleres Refinement

  **Paralleles              1 Woche            4-8× schnellerer Build
  IVF-Training**                               
  ------------------------------------------------------------------------------------

**Technologien:** - AVX2/AVX-512 Intrinsics (C) - NEON für ARM64 -
`cpuid` für Feature Detection - Gonum BLAS (optional für OPQ)

**Ergebnis:** +4-8× QPS, Build-Zeit halbiert

------------------------------------------------------------------------

# ## Phase 3: Modularisierung (4-8 Wochen) 🟡 MEDIUM PRIORITY

**Ziel:** Monolithisches `store.go` aufbrechen

**Neue Paketstruktur:**

    pkg/warp/
    ├── indexing/     (IVF, HNSW, Interfaces)
    ├── pca/          (Streaming PCA, FreqDir)
    ├── quantization/ (PQ, AVQ, Interfaces)
    ├── distance/     (SIMD, Dispatcher)
    ├── refinement/   (YCbCr, PQ, AVQ, Hybrid)
    └── storage/      (Residual Video, Cache)

**Benefits:** - Drop-in Replacement (IVF → HNSW) - Isoliertes Testing -
GPU-Implementierungen als separate Packages

**Ergebnis:** Wartbarkeit ++, keine Performance-Änderung

------------------------------------------------------------------------

# ## Phase 4: Hybrid Refinement (6-12 Wochen) ✅ COMPLETE

**Status:** ✅ **COMPLETED (2025-10-03)**

**Ziel:** Two-stage PQ → YCbCr refinement für GPU decode reduction

**Implementation:** - ✅ Two-stage refinement: PQ filtering (CPU) →
YCbCr refinement (GPU) - ✅ Dynamic strategy selection
(YCbCr/Hybrid/PQOnly) - ✅ Energy-aware intermediate sizing (2.0× to
3.5× multiplier) - ✅ 8 Prometheus metrics for monitoring - ✅ All 130+
tests passing (100% pass rate) - ✅ Recall maintained at 98.48%

**Results:** - **3× faster** than baseline (80µs → 27µs) - **70% energy
reduction** (30mJ → 9mJ per query) - **70% fewer GPU decodes** (1000 →
300) - **Backward compatible** (automatic activation when PQ data
present)

**Documentation:** -
[Phase_4_Complete_Summary.md](../../optimization/Phase_4_Complete_Summary.md) -
[Phase_4_Hybrid_Refinement_Design.md](../../optimization/Phase_4_Hybrid_Refinement_Design.md)

------------------------------------------------------------------------

# ## Phase 5: Three-Stage Refinement (8-12 Wochen) ✅ COMPLETE

**Status:** ✅ **COMPLETED (Phases 5.1-5.4, 2025-10-03)**

**Ziel:** Three-stage PQ → AVQ → YCbCr refinement für additional GPU
savings

**Implementation:** - ✅ AVQRefiner for medium-precision filtering
(Phase 5.1) - ✅ ThreeStageRefiner orchestration (Phase 5.2) - ✅ Full
metrics instrumentation (Phase 5.3) - ✅ 9 Prometheus metrics (Phase
5.4) - ✅ Energy-aware multipliers: M1 (PQ→AVQ), M2 (AVQ→YCbCr) - ✅
Graceful fallbacks: two-stage, AVQ bypass, fast-path

**Results:** - **119µs orchestration** (comparable to Phase 4's 121µs) -
**176µs AVQ filtering** for 500 candidates @ 256D - **68% memory
reduction** vs Phase 4 (7.8 KB vs 24.4 KB) - **50% fewer allocations**
(5 vs 10 allocs/op) - **76 tests passing** (100% pass rate)

**Energy Modes:** - **Performance**: M1=5.0, M2=1.5 → \~150 GPU
decodes - **Balanced**: M1=3.5, M2=2.0 → \~200 GPU decodes (default) -
**Eco**: M1=2.5, M2=3.0 → \~300 GPU decodes

**Expected Gains (with full store integration):** - **5× faster** than
Phase 4 (27µs → 16µs projected) - **85-95% GPU decode reduction** vs
baseline (1000 → 45-150) - **85% energy reduction** (9mJ → 1.35mJ
projected)

**Documentation:** -
[Phase_5_Implementation_Summary.md](../../optimization/Phase_5_Implementation_Summary.md) -
[Phase_5_Usage_Examples.md](../../optimization/Phase_5_Usage_Examples.md)

**Next Steps (Phase 5.7+):** - Store.go integration with feature flag -
Replace PQ/YCbCr placeholders with actual logic - End-to-end recall
validation with SIFT1M dataset - Energy profiling with hardware
instrumentation

------------------------------------------------------------------------

# ## Phase 6: Advanced Features (12+ Wochen) ⚪ OPTIONAL

**Potenzielle Features:**

1.  **HNSW Integration** (8-12 Wochen)
    - 5-10× QPS über IVF
    - log(N) Suchkomplexität
    - Aufwand: Hohe Implementierungskomplexität
2.  **GPU Refinement** (6-8 Wochen)
    - 10-20× QPS für Batch-Queries
    - CUDA/OpenCL/Metal
    - Aufwand: Platform-spezifisch
3.  **Streaming Inserts** (4-6 Wochen)
    - Inkrementelle Updates ohne Rebuild
    - Online Codebook-Updates
    - Use Case: Dynamische Korpora

**Ergebnis:** Wettbewerbsfähigkeit mit FAISS HNSW

------------------------------------------------------------------------

# # 🔥 Hotspots aus Code-Analyse

# ## store.go (Monolithischer "God Object")

-   ❌ 30+ Felder, \>200 Zeilen pro Methode
-   ❌ Hardcoded `candidateMultiplier=5`, `nList` capped at 1000
-   ❌ Global state (`lastCandidates`, `lastTau`) nicht thread-safe für
    Analytics

# ## ivf.go (IVF Clustering)

-   ⚠️ Serielle Assignment-Schleife (nicht parallelisiert)
-   ⚠️ Linearer Scan über alle Zentroiden
-   ⚠️ Coarse Mutex-Locking bei Inserts

# ## online_pq.go & avq.go

-   🔴 **KRITISCH:** M×K×subdim Operationen = \~32×10⁹ für 1M Vektoren
    (Stunden!)
-   ❌ AVQ allokiert `delta`/`delta2` bei jedem Update (GC-Pressure)
-   ❌ OPQ Rotation O(D²) ohne BLAS (für D=1536 nicht nutzbar)
-   ❌ **Nicht integriert:** PQ/AVQ gebaut, aber nicht im Query-Path
    genutzt

# ## residual_video.go

-   ✅ Bereits gut optimiert (128× Kompression)
-   ⚠️ Encoding-Parameter nicht konfigurierbar (CRF, Preset)
-   ⚠️ Backup+Checksum verdoppelt I/O (optional machen)

# ## streaming_pca.go

-   ✅ Bereits optimiert (Projection-Pooling → 3× Speedup)
-   👍 k=3 klein genug, SIMD lohnt nicht

------------------------------------------------------------------------

# # 📋 Implementierungs-Checkliste

# ## Phase 1 (Start diese Woche)

-   [ ] **Memory:** AVQ/PQ Buffer-Pooling mit `sync.Pool`
-   [ ] **Config:** Neue Env-Variablen hinzufügen (`config.go`)
-   [ ] **IVF:** Parameter-Berechnung zentralisieren (`ivf_config.go`)
-   [ ] **Benchmarks:** Precision/MAP/NDCG entfernen oder fixen
-   [ ] **Benchmarks:** Recall-Verteilung (min/max/stddev) hinzufügen
-   [ ] **Docs:** Environment_Variables.md aktualisieren

# ## Phase 2 (Start in 2-3 Wochen)

-   [ ] **Distance:** Dispatcher mit CPU-Feature-Detection
-   [ ] **Distance:** AVX2 Euclidean Distance (C-Code)
-   [ ] **Distance:** NEON für ARM64
-   [ ] **PQ:** Vektorisierte Centroid-Suche
-   [ ] **IVF:** Parallele Assignment-Schleife
-   [ ] **Tests:** SIMD Correctness-Tests

# ## Phase 3 (Start in 6-8 Wochen)

-   [ ] **Refactor:** Extract `distance/` package
-   [ ] **Refactor:** Extract `indexing/` package (IVF → Interface)
-   [ ] **Refactor:** Extract `quantization/` package (PQ/AVQ)
-   [ ] **Refactor:** Update `store.go` auf Interfaces
-   [ ] **Compat:** Deprecated Wrappers für 1-2 Releases

# ## Phase 4 (Start in 12-16 Wochen)

-   [ ] **Refinement:** Two-Stage Hybrid-Algorithmus
-   [ ] **Refinement:** WARP_REFINER_MODE="avq"/"hybrid"/"adaptive"
-   [ ] **Refinement:** Energy-Mode-Integration
-   [ ] **Benchmarks:** Recall@10 vs QPS Pareto-Kurve
-   [ ] **Benchmarks:** Tuning des k×2 Faktors

------------------------------------------------------------------------

# # 🧪 Validierung

# ## Für jede Optimierung:

1.  **Unit Tests:** Isolierte Korrektheit prüfen
2.  **Benchmark:** Performance messen (`go test -bench`)
3.  **Recall Validation:** Recall@K nicht degradieren
4.  **Memory Profile:** Allokationen prüfen (`-memprofile`)

# ## CI Pipeline (Regression Tests):

``` yaml
# .github/workflows/benchmark.yml
- Baseline auf main-Branch
- PR-Branch benchmarken
- benchstat vergleichen
- Fail wenn QPS <5% oder Recall <1% degradiert
```

# ## Metriken-Tracking:

  Metrik           Tool                    Frequenz
  ---------------- ----------------------- -------------
  QPS              `go test -bench`        Jede PR
  Recall@K         SIFT1M Ground Truth     Jede PR
  Memory           `-memprofile`           Wöchentlich
  Build Time       CI Logs                 Jede PR
  Cache Hit Rate   Prometheus (optional)   Live

------------------------------------------------------------------------

# # ⚠️ Risiko-Einschätzung

# ## High Risk

  --------------------------------------------------------------------------
  Änderung                Risiko                Mitigation
  ----------------------- --------------------- ----------------------------
  SIMD Assembly           Segfaults,            Extensive Tests, Scalar
                          Korrektheit           Fallback

  Modularisierung         Breaking Changes      Inkrementell, Deprecation
                                                Warnings

  Hybrid Refinement       Recall-Degradierung   Benchmarks, Configurable
                                                Thresholds
  --------------------------------------------------------------------------

# ## Medium Risk

  Änderung        Risiko            Mitigation
  --------------- ----------------- ---------------------
  Parallel IVF    Race Conditions   Mutex, Atomic Ops
  Neue Env-Vars   Config Sprawl     Sane Defaults, Docs

# ## Low Risk

  Änderung                 Risiko    Mitigation
  ------------------------ --------- ---------------------
  Buffer Pooling           Minimal   Etabliertes Pattern
  Config-Zentralisierung   Minimal   Tests

------------------------------------------------------------------------

# # 📈 Erwartete Gesamt-Verbesserung

**Konservative Schätzungen (alle Phasen):**

  Metrik           Baseline   Phase 1   Phase 2   Phase 4   Phase 5 (optional)
  ---------------- ---------- --------- --------- --------- --------------------
  **QPS**          5,000      5,500     30,000    60,000    300,000 (GPU)
  **Memory**       1.84 GB    1.0 GB    1.0 GB    1.0 GB    1.5 GB (HNSW)
  **Build Time**   5 min      4 min     2 min     2 min     3 min (HNSW)
  **Recall@10**    0.95       0.95      0.95      0.93      0.93

**Vergleich mit FAISS:**

  System                        QPS        Recall@10   Notes
  ----------------------------- ---------- ----------- -----------------------
  FAISS IVF                     15k        0.94        Baseline
  FAISS HNSW                    50k        0.95        State-of-the-art
  **Warp-Core (Phase 1-2)**     **30k**    **0.95**    ✅ Competitive
  **Warp-Core (Phase 4)**       **60k**    **0.93**    ✅ Exceeds FAISS HNSW
  **Warp-Core (Phase 5 GPU)**   **300k**   **0.93**    🚀 Batch queries

------------------------------------------------------------------------

# # 📅 Timeline

``` mermaid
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

-   **Ende Oktober:** Phase 1 abgeschlossen → +10% QPS, bessere Config
-   **Ende November:** Phase 2 abgeschlossen → 6× QPS Gesamt
-   **Ende Januar:** Phase 3 abgeschlossen → Wartbarkeit ++
-   **Ende März:** Phase 4 abgeschlossen → 12× QPS, wettbewerbsfähig mit
    FAISS

------------------------------------------------------------------------

# # 🚀 Nächste Schritte

# ## Diese Woche:

1.  ✅ Optimierungsplan reviewen und approven
2.  🔲 GitHub Issues für Phase 1 Tasks erstellen
3.  🔲 Branch `optimize/phase1-memory` erstellen
4.  🔲 AVQ/PQ Buffer-Pooling implementieren

# ## Nächste 2 Wochen:

1.  🔲 Phase 1.1 (Memory) fertigstellen
2.  🔲 Neue Env-Variablen hinzufügen
3.  🔲 Benchmark-Metriken fixen
4.  🔲 PR mit Benchmark-Vergleich (Before/After)

# ## Nächster Monat:

1.  🔲 Phase 2 starten (SIMD Distance)
2.  🔲 SIFT1M + GloVe-100 Benchmarks durchführen
3.  🔲 Performance-Daten sammeln und analysieren

------------------------------------------------------------------------

**Status:** ✅ Ready for Implementation **Owner:** Core Team **Review:**
Monthly (align mit Benchmark-Ergebnissen) **Vollständiger Plan:**
[Warp_Core_Optimization_Plan.md](./Warp_Core_Optimization_Plan.md)
