*A hummingbird charts the shortest path to nectar-rich blooms.*

# # Goals

-   Raise factual accuracy and recall without breaking the energy
    budget.
-   Shrink response variance across personas (chat, science, voice,
    kiosk).
-   Keep the plan executable through incremental, low-risk iterations.

# # Focus Areas

# ## 1. Retrieval Precision (Warp-Core)

-   **Focus Mode sentences:** Add a sentence-level ranking stage after
    Y-only ANN search; feed the LLM the top sentence slices instead of
    full documents via the `FOCUS_MODE_SENTENCES` feature flag.
-   **Contrastive exemplars:** Store good vs. weak examples per
    recurring query. Surface them through the retriever alongside
    snippets so the LLM learns desired tone and structure.
-   **Aggressive hygiene:** Schedule PCA refits, summariser passes, and
    duplicate filters per corpus to keep recall high even as the
    knowledge base grows.
-   **Energy-aware refinement:** Honour τ heuristics
    (`WARP_REFINE_THRESHOLD`, `WARP_ADAPT_TAU`) by default and widen the
    telemetry exposed in `metrics.Warp*` for dashboards.
-   **GPU refinement finish line:** Complete the nvJPEG/CuFFT pipeline
    so Cb/Cr residuals run fully on device, benchmark p95 latency, and
    expose feature flags for ops checklists.
-   **Adaptive τ heuristics:** Use Y-distance variance and Honey Badger
    energy hints to decide when to trigger expensive refinement, with
    metrics to track adjustments.

# ## 2. Prompt Orchestration

-   **Planner → Retriever → Generator:** Split prompts into structured
    substeps so each module receives an explicit objective and token
    budget.
-   **Template catalogue:** Maintain few-shot, chain-of-thought,
    role-play, and self-critique templates; let the orchestrator pick
    based on role (`chat`, `science`, `voice`).
-   **Self-critique gating:** Trigger a review pass only when confidence
    scores (low logprobs, high entropy, user follow-up) justify the
    extra tokens.
-   **Format & budget guards:** Enforce output schemas, concise
    summaries, and trimmed context in the preprocessor before handing
    off to backends.
-   **Technique selector:** Auto-pick CoT vs concise vs role-play
    responses per persona, recording quality/latency deltas to tune
    defaults.

# ## 3. Scheduler & Node Registry Cooperation

-   **Use-case policies:** Prefer GPU + warm-cache nodes for
    science/research queries; keep lightweight voice/chat flows on
    small/micro tiers.
-   **KV cache reuse:** Track and preserve caches per persona to avoid
    cold starts when switching between user journeys.
-   **Energy hints:** Feed `tokens_per_joule`, NVML wattage, and cache
    hit ratios back into Honey Badger so it can relax refinement or
    self-critique when budgets are tight.

# ## 4. Iteration Strategy

1.  Surface policies and toggles in docs/backlog (✅).
2.  ✅ Add prompt preprocessor scaffolding (`PROMPT-10`, backlog) with
    env toggle `PROMPT_PREPROCESSOR`.
3.  ✅ Roll out Focus Mode sentence ranking behind the
    `FOCUS_MODE_SENTENCES` flag.
4.  Expand scheduler telemetry and persona mapping.
5.  Ship contrastive exemplar storage and LoRA catalog surfacing.

# # Low-Hanging Fruit Candidates

-   Map `science`/`research` personas to GPU-friendly tiers in the
    orchestrator policy (implemented in this update).
-   Roll prompt preprocessor toggle into CLI configuration and add
    self-critique gating.
-   Expose sentence-level retrieval toggle in `config` once Warp-Core
    support lands.

**Takeaway:** Anchor work in three feedback loops---retrieval, prompts,
scheduling---so each sprint measurably improves recall, clarity, and
energy discipline without overwhelming contributors.
