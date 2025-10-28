# Alpha Evolve Naming Plan

This memo outlines how we adapt the "Alpha Evolve" idea for our naming
workshop side project.

1.  **Evolution principle**
    - Starting from existing name ideas, we create small mutations.

-   Similar to program evolution in "AlphaEvolve", only here we optimise
    short names instead of algorithms.

2.  **Heuristic evaluation**

-   The simple `AlphaEvolveNamePlanner` logs every mutation via the
    `AlphaEvolveLearner`.
-   Later rounds can prioritise suggestions that received positive
    feedback in earlier sessions.

3.  **gRPC-based workers**
    - Over time several small workers can comment on and rate the
        mutations, enabling a cooperative search process.
4.  **Mutation workflow**
    - The current `mutate()` function randomly replaces the middle
        letter of a name with a vowel. Very short names get an `X`
        appended.
    - Every mutated result is stored via `record_feedback()` in the
        learner log.
    - The method `suggest_top_k()` averages the hit counts and
        increases or lowers `top_k` according to previous resonance.
    - `rate_candidate()` can score how clear a name is using a
        cross-encoder.
5.  **Metrics for name ideas**
    - Initially we only count the number of positive comments (hits).
        Later we can add metrics such as **uniqueness** via embedding
        distance, **readability** or a **relevance score** from a
        cross-encoder.
6.  **Outlook on new research**
    - Recent projects like **CRAG** or **SELF-RAG** use
        self-reflective feedback loops to evaluate retrieval results and
        refine them if needed. Such ideas can inform the naming workflow
        as well, e.g. by letting a second model check how understandable
        suggestions are.
    - "NeuSym-RAG" mixes vector and symbol indices. A similar blend
        could help derive creative names from structured data (word
        lists, topic tags) and semantic search at the same time.
7.  **Game-theoretic impulses**
    - Current papers on multi-agent RL treat collaborative naming
        search as a repeated game. Each worker implicitly sets a utility
        signal through feedback.
    - A simple majority mechanism can be seen as a "Nash equilibrium":
        if consensus remains stable the learner increases `top_k` for
        broadly supported ideas.

This document serves as a basis for further experiments. The current
implementation is only a stub but can easily tie into the workshop
feature.
