*A focused hummingbird hovers over the hard questions, then dives in.*

# # Warp‑Core Retrieval

-   PCA Y‑only bound: Prove/estimate Recall loss when ranking on
    `y = u₁·x` before conditional YCbCr refinement. Target: ε‑bound on
    Recall@K as a function of top‑1 variance share Var\[Y\]/Var\[E\].
-   √N tree complexity: Tighten the constant in `O(√N)` active nodes per
    query; construct adversarial distributions and show worst‑case path
    length bounds with/without Bloom filters.
-   Energy vs. recall curve: Formalise the trade‑off between GPU decode
    probability `p_refine` and expected Recall@K; fit a simple model
    (e.g., piecewise linear or logistic) from bench data.
-   MP4 quantisation error: Bound the inner‑product distortion
    introduced by YCbCr subsampling (4:2:0) and DCT/IDCT quantisation;
    derive a maximum angle deviation Δθ impacting cosine similarity.
-   Heuristic thresholds: Derive data‑driven rules for switching
    Y‑only→YCbCr using confidence intervals on `yq` distances (Chebyshev
    vs. empirical CDF) under domain drift.
-   HNSW/PQ parameters: Optimise efSearch/efConstruction or PQ codebook
    size jointly for the Y‑index to minimise latency at fixed Recall
    gate (≥ 0.85).

# # Honey Badger Orchestrator

-   Budget satisfaction (sliding window): Specify sample period Δt and
    prove conditions under which MWU+greedy knapsack respects
    `∑ P(t)·Δt ≤ B` with bounded overshoot; compare to PID cap with
    anti‑windup.
-   Approximation ratio under drift: Show that ordering by marginal
    utility `(Q − γD)/E` maintains a `(1−δ)` ratio when bid
    distributions shift; quantify δ as a function of gradient noise.
-   Fairness vs. efficiency: Formalise fairness constraints (e.g., max
    slowdown per class) and prove feasibility of the auction under a
    power cap; identify counterexamples.
-   Queueing model: M/G/k with energy budgets---derive P95 latency from
    arrival rate λ, service tokens/s, and power cap; validate against
    simulation.
-   Tokens/Joule estimator bias: Analyse variance and bias for TPJ from
    NVML sampling at 100--250 ms; propose an unbiased estimator with
    confidence intervals.

# # Metrics & Methodology

-   TPJ definition: Decide on token boundaries (including/rejecting
    whitespace), streaming gaps, and warmup tokens; standardise across
    workers.
-   J/token integration: Integrate CPU+GPU energy fairly; specify
    fallbacks when only NVML or RAPL is available; align to wall‑clock
    vs. active compute windows.
-   Benchmark corpora: Define minimal, reproducible HotpotQA/NQ/MS MARCO
    subsets; specify seed and pre‑processing; publish checksums.
-   Uncertainty: Add bootstrap CIs for Recall@K and P90; define release
    gates on lower CI bounds.

# # Data Integrity & Compaction

-   Memvid invariants: Define index/frame consistency invariants; prove
    that compaction preserves document‑to‑frame mappings.
-   Rebuild policy: Optimise rebuild cadence as a function of solar
    surplus forecast; formulate as a knapsack over time with penalties.

# # Output & Validation Plan

-   Implement micro‑benches: decode latency vs. batch size; ANN Y‑only
    quality vs. full YCbCr.
-   Add unit proofs/experiments: code snippets validating theorems on
    small synthetic datasets.
-   Ship a public "methods" README with hardware/dataset footnotes for
    every posted KPI.

Takeaway: These crisp questions keep research grounded in the product
gates---solve them to prove Warp‑Core and Honey Badger deliver
measurable, reliable gains.
