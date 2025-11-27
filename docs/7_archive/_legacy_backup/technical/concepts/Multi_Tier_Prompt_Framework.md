*A nimble hummingbird darts between loops of feedback.*

# # 1 Framework overview

Modern studies show that **iterative, feedback-rich prompting
consistently outperforms one-shot queries**. Techniques such as
**Self-Refine** improve task scores by \~20% without extra training
[1](https://arxiv.org/abs/2303.17651), while **Prompt Chaining** (draft
→ critique → refine) beats monolithic prompts on summarisation and
planning tasks [2](https://aclanthology.org/2024.findings-acl.449.pdf).
Advanced reasoning frameworks---**Graph of Thoughts** and **Tree of
Thoughts**---add branching or graph-based exploration for tougher
problems [3](https://arxiv.org/abs/2308.09687)
[4](https://www.promptingguide.ai/techniques/tot). Retrieval methods
such as **DRAGIN** decide *when* and *what* to fetch during generation
[5](https://arxiv.org/abs/2403.10081). Finally, agentic orchestration
layers specialised sub-agents for robustness and scale
[6](https://www.techradar.com/pro/brainpower-unleashed-agentic-ai-and-beyond-bots)
[7](https://www.vellum.ai/blog/agentic-workflows-emerging-architectures-and-design-patterns).

From a software-engineering view we anchor every tier in **KISS**
[8](https://www.baeldung.com/cs/kiss-software-design-principle)
[9](https://www.geeksforgeeks.org/software-engineering/kiss-principle-in-software-development/)
and maintain a **Single Source of Truth**
[10](https://www.atlassian.com/work-management/knowledge-sharing/documentation/building-a-single-source-of-truth-ssot-for-your-team)
[11](https://tettra.com/article/single-source-of-truth/). The prompt
headers below remind you to link to that SSoT. Where external facts are
critical, the template encourages dynamic retrieval and citations,
mirroring Self-RAG [12](https://aclanthology.org/2025.naacl-long.575/).

# ## ELI5 Quickstart

*A tiny bird flits from step to step.* Imagine building a LEGO tower one
block at a time. Each prompt adds a block, and feedback keeps it steady.
By the end, our hummingbird has a sturdy perch.

# ## 1.1 Tier schema (fill in or delete unused tiers)

  -----------------------------------------------------------------------------
  Tier             Purpose                        Recommended   Typical content
                                                  length        
  ---------------- ------------------------------ ------------- ---------------
  **T1 --- Task    Scope the atomic goal, success 2--4          What/why, key
  Brief**          criteria, SSoT pointers        sentences     constraints,
                                                                links

  **T2 --- First   Let model propose solution or  ≤300 tokens   Raw ideas /
  Pass / Draft**   gather facts                                 candidate
                                                                answers

  **T3 ---         You (or a "critic" agent)      2--5 bullets  What to change,
  Critique /       highlight gaps, inject new                   new angles
  Focus**          constraints                                  

  **T4 --- Refined Model revises per T3 feedback  variable      Polished
  Output**                                                      answer, code
                                                                diff, plan

  **T5 ---         Ask model to audit its own     ≤200 tokens   Risks, test
  Self-Check &     answer, list follow-ups                      plan, checklist
  Next Actions**                                                
  -----------------------------------------------------------------------------

Simple chores stop at T2--T3; strategic docs use all five tiers.

# # 2 Prompt templates by work-stream

Copy the block you need, replace `[…]`, and delete tiers you do not use.

# ## 2.1 On-Going Task -- *3 tiers*

``` markdown
# ### Ongoing Task – Tier 1 (Task Brief)
Goal: List **three** atomic improvements that make “Fluxibri” smarter, more robust, or more complete.
Constraints: Obey KISS; update documentation in SSoT (`/docs/index.md`).
Context links: [repo root], [architecture diagram].

# ### Tier 2 (Draft)
[**MODEL**] Propose three tasks. For each, give:
* 1-sentence description
* Effort (S/M/L)
* Expected impact
* File(s) to touch ⇢ align with SSoT

# ### Tier 3 (Critique + Commit Plan)
Critique each proposal for feasibility & doc impact.
Modify tasks if needed, then output a ready-to-copy Git commit message for the top task.
```

# ## 2.2 Research -- *4 tiers*

``` markdown
# ### Research – Tier 1 (Question)
Research question: […]
Required depth: executive summary + key stats + 5 citations.

# ### Tier 2 (First Pass)
[**MODEL**] Provide initial findings with source URLs.

# ### Tier 3 (Refocus)
Add/replace sources that are <12 months old; highlight conflicting data.

# ### Tier 4 (Synthesis)
Deliver a 250-word synthesis, bullet “Open Questions”, and APA-style bib.
```

# ## 2.3 Debugging -- *3--4 tiers*

Empirical studies hit \~80% strategy accuracy using descriptive + code
prompts [13](https://arxiv.org/html/2502.10953v1) and multi-agent
run-time debugging boosts reliability
[14](https://arxiv.org/html/2505.02133v1).

``` markdown
# ### Debug – Tier 1 (Symptom Snapshot)
Bug summary: […]
Error log excerpt: ```…```
SSoT link: [/CHANGELOG.md#latest].

# ### Tier 2 (Diagnose)
[**MODEL**] Hypothesise root cause(s) and propose minimal repro.

# ### Tier 3 (Fix Draft)
Using your top hypothesis, output a diff-style patch + test case.

# ### Tier 4 (Self-Check)
Review your own patch vs. KISS & unit-test coverage. Output pass/fail criteria.
```

# ## 2.4 Concept Paper -- *5 tiers*

``` markdown
# ### Concept Paper – Tier 1 (Outline Brief)
Objective: draft a 2-page concept for […]
Audience: CTO + investors
SSoT pointers: vision.md, market-fit.md

# ### Tier 2 (Outline)
[**MODEL**] Generate section headers with 1-line abstracts.

# ### Tier 3 (Section Deep-Dive)
Expand “Solution Architecture” to ~300 words including diagram placeholders.

# ### Tier 4 (Critique Pass)
Identify gaps re: scalability & compliance.

# ### Tier 5 (Refined Draft)
Produce the full paper in Markdown, <=800 words, ready for PR.
```

# ## 2.5 Analysis -- *4 tiers*

``` markdown
# ### Analysis – Tier 1 (Scope)
Target metric/process: […]
Data source: link or SQL.

# ### Tier 2 (Exploratory)
[**MODEL**] Summarise current state + anomalies.

# ### Tier 3 (Insight Focus)
Deep-dive on the largest anomaly; fetch supporting literature (RAG).

# ### Tier 4 (Report)
Return concise findings, chart suggestions, decisions required next sprint.
```

# ## 2.6 SWOT -- *4 tiers*

A systematic review frames SWOT as a robust wrapper for prompt
engineering itself [15](https://arxiv.org/abs/2410.12843).

``` markdown
# ### SWOT – Tier 1
Entity: […]
Objective timeframe: next 12 months.

# ### Tier 2 (Draft)
[**MODEL**] Fill SWOT table.

# ### Tier 3 (Critique)
Cross-check ‘Threats’ vs. latest competitor moves; cite sources ≤6 months old.

# ### Tier 4 (Refined + Implications)
Return final SWOT + top-3 strategic actions, each mapped to Strengths to leverage.
```

# ## 2.7 Competitor Analysis -- *5 tiers*

``` markdown
# ### Competitor Analysis – Tier 1
Target market: […]
Key players: […] (list).

# ### Tier 2 (Info Harvest)
[**MODEL**] Provide table: {Company, Product, USP, Pricing, Source}.

# ### Tier 3 (Data Quality Pass)
Replace rows lacking primary sources; trigger RAG as needed.

# ### Tier 4 (Differentiation Matrix)
Score us vs. competitors on {Feature depth, TCO, UX} 1-5.

# ### Tier 5 (Strategic Narrative)
Write a 150-word positioning paragraph for investor deck.
```

# ## 2.8 Future Outlook -- *3--5 tiers*

In agentic settings, planners generate trend trees and critics
stress-test them for plausibility [16](https://arxiv.org/abs/2404.07103)
[5](https://arxiv.org/abs/2403.10081).

``` markdown
# ### Future Outlook – Tier 1
Domain horizon: 3 years, topic: […]

# ### Tier 2 (Trend List)
[**MODEL**] List top-7 trends with indicators.

# ### Tier 3 (Scenario Build)
Combine trends into 3 scenarios (optimistic / base / pessimistic).

# ### Tier 4 (Stress-Test)
Identify two black-swan risks per scenario.

# ### Tier 5 (Action Roadmap)
Propose next-quarter actions hedging against pessimistic path.
```

# # 3 Prompt management & versioning tools

-   **PromptHub** -- git-style versioning and API integration
    [17](https://www.prompthub.us/)
    [18](https://github.com/deepset-ai/prompthub).
-   **Obsidian plugins** -- store templates in vaults and run them via
    OpenAI/ollama [19](https://obsidian.md/plugins?search=prompt)
    [20](https://www.obsidianstats.com/plugins/simple-prompt).
-   **Vellum** & **Pezzo/Agenta** -- manage agentic workflows, track
    metrics, and AB-test prompt variants
    [7](https://www.vellum.ai/blog/agentic-workflows-emerging-architectures-and-design-patterns)
    [21](https://www.reddit.com/r/LangChain/comments/18rb334/any_good_prompt_management_versioning_tools_out/).

These keep your prompt sets **drop-in ready**, traceable, and shareable
across the team---exactly aligning with the SSoT and continuous
improvement ethos.

# ## 4 How to evolve this set

1.  **Log every run** (prompt + output + rating) in your chosen tool.
2.  **Apply Self-Refine** loops automatically when responses score
    \<8/10.
3.  **Periodically prune** tiers or instructions that add complexity
    without measurable benefit (KISS).
4.  **Back-link** each prompt to the authoritative doc/code line so
    updates propagate through searches (SSoT).
5.  **Experiment** with dynamic RAG toggles---trigger DRAGIN only when
    model uncertainty \>threshold.

By following these guidelines, you get a living prompt library that
scales from five-minute chores to founder-level strategic
planning---while remaining simple, consistent and reproducible. \## 5
Integration with Fluxibri

*A soft hum coordinates each tier in turn.*

The framework plugs into the orchestrator via a small **prompt
planner**. Each template tier becomes a loop step: fetch context, run
the LLM, then apply critic feedback before moving on.

# ## Architecture

``` mermaid
flowchart TD
    U(User Query) --> P(Prompt Planner)
    P --> R(Retriever)
    P --> W(LLM Worker)
    W --> P
    P --> C(Critic)
    C --> P
    P --> W
    W --> P
    P --> U
```

# ## Pseudocode

``` go
type Tier struct {
    Prompt string
    Role   string
}

func RunPromptSet(ctx context.Context, tiers []Tier, plan *deepresearch.Planner, w WorkerClient) (string, error) {
    var reply string
    for i, t := range tiers {
        q := fillTemplate(t.Prompt, reply)
        docs, _ := plan.MultiStepSearch(ctx, fmt.Sprintf("job-%d", i), q, 5)
        prompt := attachDocs(q, docs)
        out, err := w.Generate(ctx, prompt)
        if err != nil {
            return "", err
        }
        reply = out
    }
    return reply, nil
}
```

# ## Implementation Notes

The Go snippet above mirrors the existing `pkg/deepresearch` planner. A
future `PromptPlanner` wrapper will shuffle tier labels to reduce
ordering bias and insert an optional bias audit after creative steps.
Workers already expose `Generate` on the `pb.LLMService` gRPC API, so
the planner simply passes each filled prompt. Metrics for chaos runs can
piggyback on the existing `pkg/circuit` counters.

``` go
type PromptPlanner struct {
    Plan  *deepresearch.Planner
    LLM   pb.LLMServiceClient
    Audit pb.LLMServiceClient
}

func (pp *PromptPlanner) Execute(ctx context.Context, tiers []PromptTier) (string, error) {
    var answer string
    for i, t := range shuffleLabels(tiers) {
        q := fillTemplate(t.Template, answer)
        if t.UseRAG {
            docs, _ := pp.Plan.MultiStepSearch(ctx, fmt.Sprintf("job-%d", i), q, 5)
            q = attachDocs(q, docs)
        }
        out, err := pp.LLM.Generate(ctx, &pb.GenerateRequest{Prompt: q, Role: t.Role})
        if err != nil { return "", err }
        answer = out.GetText()
        if t.BiasAudit {
            bprompt := biasCheckPrompt(out.GetText())
            audit, _ := pp.Audit.Generate(ctx, &pb.GenerateRequest{Prompt: bprompt})
            storeAudit(i, audit.GetText())
        }
    }
    return answer, nil
}
```

**Takeaway:** The planner cycles through the template tiers, refining
each answer until the final output satisfies our hummingbird's
standards.

# # 6 Role-Aware Prompt Library

*Our hummingbird dons different hats for every step.*

The latest research suggests binding default parameters and explicit
personas to each tier.

``` markdown
**DEFAULT PARAMETERS**
model: gpt-4o
language: English
tone: Concise, Professional
output_format: Markdown
temperature: 0.25
top_p: 0.9
max_tokens: 800
token_budget_hint: "≤800 tokens total"
retrieval: allowed
citation_style: inline "(source)"
failure_mode: if uncertain, ask clarifying question
```

# ## Role taxonomy

  Stage          Persona            Purpose
  -------------- ------------------ --------------------
  Planner        Project Manager    set scope
  Draft Author   Senior Engineer    first pass
  Critic         QA Lead            spot gaps
  Refiner        Technical Writer   integrate feedback
  Auditor        Risk Engineer      final check

# ## Sample tier

``` markdown
# ### Ongoing Task — Tier 1 (Planner)
[DEFAULT PARAMETERS]
ROLE: Scrum Master
Goal: Identify three atomic improvements for Fluxibri.
```

More templates follow the same pattern for research, debugging and
analysis.

# ## Automation tips

PromptHub or Vellum can version these templates and track token spend.
Retrievers activate only when the critic tier marks a knowledge gap.

# # 7 Peer Review and Chaos Considerations

*A vigilant hummingbird tests every breeze before the next flight.*

Recent peer-review of our creative prompting ideas confirms the benefits
of role-play and defamiliarisation but highlights new risks:

-   **Bias amplification.** Persona prompts can reinforce identity-based
    bias. Insert a dedicated *Bias-Audit Tier* after any fantasy or
    role-play step.
-   **Methodological artefacts.** Prompt order and label wording skew
    results. Shuffle prompts or aggregate multiple variants to reduce
    noise.
-   **Chaos metrics.** Gogolian fault scenarios uncover more defects
    when paired with instrumentation. Track MTTR and error-budget
    burn-down during chaos runs.
-   **ELI5 fatigue.** Overusing simplified explanations can reduce
    critical thinking. Use ELI5 summaries only as a self-check alongside
    the technical answer.
-   **Parallel reasoning.** Multiverse-style branching keeps latency low
    even with extra audit tiers.

**Takeaway:** Blend creative prompts with bias audits and measurable
chaos tests to keep Fluxibri both inventive and reliable.

# # 8 Implementation Strategy Variants

*A hummingbird experiments with new flight paths.*

Different workloads may favour different orchestration styles. Below are
three options that build on the base planner.

# ## 8.1 Sequential Planner

The simplest approach loops through tiers one by one.

``` go
func RunSequential(ctx context.Context, tiers []PromptTier, w pb.LLMServiceClient, p *deepresearch.Planner) (string, error) {
    var ans string
    for i, t := range tiers {
        msg := fill(t.Template, ans)
        if t.UseRAG {
            docs, _ := p.MultiStepSearch(ctx, fmt.Sprintf("job-%d", i), msg, 5)
            msg = attachDocs(msg, docs)
        }
        out, err := w.Generate(ctx, &pb.GenerateRequest{Prompt: msg, Role: t.Role})
        if err != nil { return "", err }
        ans = out.GetText()
    }
    return ans, nil
}
```

# ## 8.2 Concurrent Branches

For heavier tasks a pool of workers can explore multiple branches in
parallel. This mirrors the Multiverse idea.

``` go
func RunConcurrent(ctx context.Context, tiers []PromptTier, w pb.LLMServiceClient, p *deepresearch.Planner) (string, error) {
    g, ctx := errgroup.WithContext(ctx)
    outCh := make(chan string, len(tiers))
    for i, t := range tiers {
        i, t := i, t
        g.Go(func() error {
            msg := fill(t.Template, "")
            if t.UseRAG {
                docs, _ := p.MultiStepSearch(ctx, fmt.Sprintf("job-%d", i), msg, 3)
                msg = attachDocs(msg, docs)
            }
            out, err := w.Generate(ctx, &pb.GenerateRequest{Prompt: msg, Role: t.Role})
            if err == nil { outCh <- out.GetText() }
            return err
        })
    }
    _ = g.Wait()
    close(outCh)
    return mergeAnswers(outCh), nil
}
```

# ## 8.3 Hybrid ToT + RAG

Complex research queries may benefit from Tree-of-Thoughts reasoning
combined with selective retrieval.

``` go
func RunHybrid(ctx context.Context, root PromptTier, w pb.LLMServiceClient, p *deepresearch.Planner) (string, error) {
    queue := []PromptTier{root}
    var best string
    for len(queue) > 0 {
        n := queue[0]
        queue = queue[1:]
        msg := fill(n.Template, best)
        docs, _ := p.MultiStepSearch(ctx, n.Template, 2)
        res, err := w.Generate(ctx, &pb.GenerateRequest{Prompt: attachDocs(msg, docs), Role: n.Role})
        if err != nil { continue }
        best = selectBetter(best, res.GetText())
        if shouldExpand(res.GetText()) {
            queue = append(queue, nextPrompts(res.GetText())...)
        }
    }
    return best, nil
}
```

**Takeaway:** Choose sequential, concurrent or hybrid loops based on
task complexity. Each variant reuses the tier templates while balancing
speed and quality.

# ## 8.4 Pipelined Planner with Retries

*A steady hum keeps each tier in line.*

Longer chains may benefit from a pipelined approach where tiers run in
separate goroutines linked by channels. The planner retries failed tiers
with backoff and emits metrics for each stage.

``` go
func RunPipeline(ctx context.Context, tiers []PromptTier, w pb.LLMServiceClient,
    p *deepresearch.Planner) (string, error) {
    ctx, cancel := context.WithCancel(ctx)
    defer cancel()
    type msg struct{ i int; in string }
    inCh := make(chan msg)
    outCh := make(chan msg)

    go func() {
        defer close(inCh)
        inCh <- msg{0, ""}
    }()

    for i, t := range tiers {
        go func(i int, t PromptTier) {
            for m := range inCh {
                if m.i != i { continue }
                q := fill(t.Template, m.in)
                if t.UseRAG {
                    docs, _ := p.MultiStepSearch(ctx, fmt.Sprintf("job-%d", i), q, 3)
                    q = attachDocs(q, docs)
                }
                var err error
                for retry := 0; retry < 2; retry++ {
                    var out *pb.GenerateResponse
                    out, err = w.Generate(ctx, &pb.GenerateRequest{Prompt: q, Role: t.Role})
                    if err == nil { break }
                    time.Sleep(backoff(retry))
                }
                if err != nil {
                    cancel(); return
                }
                recordStage(i, t.Role)
                outCh <- msg{i + 1, out.GetText()}
            }
        }(i, t)
    }

    for m := range outCh {
        if m.i == len(tiers) {
            cancel();
            return m.in, nil
        }
        inCh <- m
    }
    return "", ctx.Err()
}
```

This pipeline reduces latency when tiers perform heavy retrieval and
makes failures visible to Prometheus via `recordStage()`.

# ## 8.5 Unified Planner Interface

*A wise hummingbird orchestrates every path with one tool.*

To reduce boilerplate we can wrap all strategies in a single planner.
Each strategy reuses the existing functions and exposes a simple enum.
Metrics track latency and failures per tier.

``` go
type Strategy int
const (
    Seq Strategy = iota
    Concurrent
    Pipeline
    Hybrid
)

type Planner struct {
    LLM   pb.LLMServiceClient
    Search *deepresearch.Planner
    Log   Logger
}

func (p *Planner) Execute(ctx context.Context, tiers []PromptTier, s Strategy) (string, error) {
    switch s {
    case Seq:
        return RunSequential(ctx, tiers, p.LLM, p.Search)
    case Concurrent:
        return RunConcurrent(ctx, tiers, p.LLM, p.Search)
    case Pipeline:
        return RunPipeline(ctx, tiers, p.LLM, p.Search)
    case Hybrid:
        if len(tiers) == 0 { return "", nil }
        return RunHybrid(ctx, tiers[0], p.LLM, p.Search)
    }
    return "", errors.New("unknown strategy")
}
```

**Takeaway:** The unified planner hides orchestration details so callers
can swap strategies without extra wiring. \## 9 Extended Four-Tier
Library *Our hummingbird returns with shinier tools.*

Recent research recommends closing the loop between critique and final
output. The following templates embed a fourth **Refiner/Auditor** tier
and bind each **Takeaway:** The unified planner hides orchestration
details so callers can swap strategies without extra wiring. stage to
psycholinguistic guard-rails. Default execution parameters set
temperature, top-p and optional Hansel tokens for length control.

# ## Default execution parameters

``` markdown
model: gpt-4o
language: English
tone: Concise, Professional
temperature: 0.25
top_p: 0.9
retrieval: allowed
citation_style: inline "(source)"
failure_mode: if uncertain, ask clarifying question
output_scope: brief-note | executive-summary | comprehensive-report
format_template: markdown-sections | markdown-table | json | csv
max_tokens: auto
token_budget_hint: auto
length_control: hansel
```

# ## On-Going Task --- Steampunk Code Janitor

``` markdown
# ### Tier 1 — Planner
ROLE: Steampunk Code Janitor
meta_knowledge:
  - KISS principle
  - Boy-Scout Rule
  - Four-Keys DevOps metrics
  - Trunk-based development guard-rail
  - Gricean clarity
output_scope: brief-note
format_template: markdown-table
max_tokens: 300
Goal: List 3 ≤½-day improvements to Fluxibri. Update /docs/index.md.

# ### Tier 2 — Draft Author
ROLE: Apprentice Tinker
temperature: 0.60
Task: Table {Idea | Files | Effort | Impact | Test}.

# ### Tier 3 — Critic
ROLE: Imperial Bureaucrat
Task: Reject ideas breaking KISS/Four-Keys; demand doc links.

# ### Tier 4 — Refiner
ROLE: Master Clock-Smith
Task: Produce final Git commit message + checklist.
```

# ## Research --- Cosmic Librarian

``` markdown
# ### Tier 1 — Planner
ROLE: Cosmic Librarian
meta_knowledge:
  - PRISMA 2024
  - AMSTAR-2 critical appraisal
  - CRAAP bias audit
  - Gricean maxims
output_scope: executive-summary
format_template: markdown-sections
token_budget_hint: 500
Question: …

# ### Tier 2 — Draft Author
ROLE: Star-Charting Archivist
temperature: 0.55
Task: Initial findings ≥5 <12-month sources.

# ### Tier 3 — Critic
ROLE: Scholarly Black Hole
Task: Score each citation with AMSTAR-2 & CRAAP; flag gaps.

# ### Tier 4 — Refiner
ROLE: Nebula Scribe
Task: Synthesise 300-word brief + annotated bibliography.
```

# ## Debugging --- Quantum Mechanic

``` markdown
# ### Tier 1 — Planner
ROLE: Quantum Mechanic
meta_knowledge:
  - Delta Debugging
  - 5 Whys ladder
  - Structured logging
  - Chaos-monkey injection checkpoint
output_scope: comprehensive-report
format_template: json
max_tokens: 800
target_schema:
  hypothesis: string
  minimal_repro: string
  diff_patch: string
  unit_test: string
  chaos_test: string
  risk_notes: string
Symptom: …

# ### Tier 2 — Draft Author
ROLE: Wave-Function Inspector
temperature: 0.35
Task: Fill JSON.

# ### Tier 3 — Critic
ROLE: Curious Rubber Duck
Task: Ask clarifying question if any JSON field unclear.

# ### Tier 4 — Refiner
ROLE: Time-Loop Technician
Task: Produce final patch + chaos-test script snippet.
```

# ## Concept Paper --- Visionary Architect

``` markdown
# ### Tier 1 — Planner
ROLE: Visionary Architect
meta_knowledge:
  - Lean Canvas 9-block
  - PRD core
  - Jobs-to-Be-Done framing
  - MoSCoW prioritisation
  - RST discourse markers
output_scope: executive-summary
format_template: markdown-sections
token_budget_hint: 500
Objective: 800-word concept for …

# ### Tier 2 — Draft Author
ROLE: Cloud Mason
temperature: 0.50
Task: Outline sections + abstracts (JTBD lens).

# ### Tier 3 — Critic
ROLE: Ground-Dwelling Regulator
Task: Verify JTBD coverage & regulatory fit.

# ### Tier 4 — Refiner
ROLE: Wind-Script Scribe
Task: Final 800-word draft with Lean-Canvas references.
```

# ## Analysis --- Data Alchemist

``` markdown
# ### Tier 1 — Planner
ROLE: Data Alchemist
meta_knowledge:
  - CRISP-DM
  - EDA pattern check
  - Causal DAG sanity
  - Minto Pyramid logic
output_scope: comprehensive-report
format_template: markdown-table
max_tokens: 1200
Metric_or_process: …

# ### Tier 2 — Draft Author
ROLE: Crystal-Lens Seer
temperature: 0.45
Task: Table with state, anomalies, hypotheses.

# ### Tier 3 — Critic
ROLE: Rational Philosopher
Task: ELI5 explanation; verify Minto logic (situation-complication-question-answer).

# ### Tier 4 — Refiner
ROLE: Ledger-Keeper
Task: Integrate critic notes; append quick-win recommendations.
```

# ## SWOT --- Strategy Airship Cartographer

``` markdown
# ### Tier 1 — Planner
ROLE: Strategy Airship Cartographer
meta_knowledge:
  - TOWS linkage
  - Porter Five Forces cross-check
  - VRIO asset test
output_scope: brief-note
format_template: markdown-table
max_tokens: 400
Entity: …  Horizon: 12 months

# ### Tier 2 — Draft Author
ROLE: Sextant-Bearing Lookout
temperature: 0.60
Task: Populate SWOT.

# ### Tier 3 — Critic
ROLE: Storm-Forecasting Helmsman
Task: Map factors to Porter/VRIO; propose one TOWS move.

# ### Tier 4 — Refiner
ROLE: Navigator
Task: Deliver final SWOT + VRIO heat-map.
```

# ## Competitor Analysis --- Shadow Broker

``` markdown
# ### Tier 1 — Planner
ROLE: Shadow Broker
meta_knowledge:
  - CI 5-step cycle
  - Game-theory countermove lens
  - Blue-Ocean gap scan
output_scope: comprehensive-report
format_template: csv
max_tokens: 1600
Market: …  Key_players: …

# ### Tier 2 — Draft Author
ROLE: Data Smuggler
temperature: 0.50
Task: CSV rows {Company, USP, Pricing, Source}.

# ### Tier 3 — Critic
ROLE: Firewall Sentinel
Task: Purge rows lacking sources; compute Nash-score.

# ### Tier 4 — Refiner
ROLE: Cipher-Graph Artist
Task: Produce differentiation matrix + blue-ocean quadrant.
```

# ## Future Outlook --- Oracle of Neon Dreams

``` markdown
# ### Tier 1 — Planner
ROLE: Oracle of Neon Dreams
meta_knowledge:
  - Shell triad scenarios
  - PESTEL + STEEP
  - Delphi mini-survey option
  - Black-Swan safeguards
output_scope: executive-summary
format_template: markdown-sections
max_tokens: 800
Domain_horizon: 3 years  Topic: …

# ### Tier 2 — Draft Author
ROLE: Trend Scout
temperature: 0.80
Task: List seven trends + indicators.

# ### Tier 3 — Scenario Builder
ROLE: Multiverse Cartographer
Task: Build optimistic/base/pessimistic scenarios.

# ### Tier 4 — Critic
ROLE: Black-Swan Soothsayer
Task: Stress-test; flag low-prob/high-impact risks; Delphi poll option.

# ### Tier 5 — Refiner
ROLE: Strategic Provocateur
Task: Produce next-quarter hedging roadmap.
```

# ## Appendix --- Meta-knowledge cheat-sheets

  -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------
  Framework               Why it matters          Key citation
  ----------------------- ----------------------- -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------
  **KISS**                Simpler code lowers     ([cs.kenyon.edu](https://cs.kenyon.edu/index.php/scmp-348-00-software-and-system-design-spring-2025/kiss-keep-it-simple-stupid/?utm_source=chatgpt.com))
                          defect density          

  **Four-Keys**           Predicts elite DevOps   ([dora.dev](https://dora.dev/guides/dora-metrics-four-keys/?utm_source=chatgpt.com))
                          performance             

  **PRISMA + AMSTAR-2**   Standardise systematic  ([PRISMA statement](https://www.prisma-statement.org/?utm_source=chatgpt.com))
                          reviews                 

  **Delta Debugging +     Isolate minimal         ([IEEE Computer Society](https://www.computer.org/csdl/journal/ts/2025/03/10859156/23X97jMgYjm?utm_source=chatgpt.com))
  Chaos**                 failure; uncover        
                          concurrency bugs        

  **Lean Canvas + JTBD**  Sharpen value prop for  ([LeanFoundry](https://www.leanfoundry.com/tools/lean-canvas?utm_source=chatgpt.com))
                          investors               

  **CRISP-DM + Minto**    Structured analytics    ([Data Science PM](https://www.datascience-pm.com/crisp-dm-2/?utm_source=chatgpt.com))
                          and storytelling        

  **Porter + VRIO**       Evaluate sustainable    ([oxfordcollegeofprocurementandsupply.com](https://www.oxfordcollegeofprocurementandsupply.com/porters-five-forces-revisited-are-there-really-five-forces/?utm_source=chatgpt.com))
                          advantage               

  **CI 5-step + Nash**    Systematic intel &      ([Competitive Intelligence Alliance](https://www.competitiveintelligencealliance.io/the-competitive-intelligence-cycle/?utm_source=chatgpt.com),
                          stability scoring       [LinkedIn](https://www.linkedin.com/pulse/game-theory-competitive-strategy-outmaneuvering-competitors-hora-hka5f?utm_source=chatgpt.com))

  **Shell Scenario +      Robust foresight &      ([Barron's](https://www.barrons.com/articles/shell-stock-strategy-lng-oil-f5f3934b?utm_source=chatgpt.com))
  Delphi**                consensus               
  -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------

*Takeaway:* The refiner tier and cheat-sheets help each module land
softly on the right solution. \## 8 Five-Tier Prompt Playbook (2027
Update) *A hummingbird loops through ever-tighter circles of review.*

This update folds an explicit **Audit tier** into every template and
clarifies how parameters cooperate.

# ## Global execution parameters (with notes)

``` markdown
model: gpt-4o
language: English
tone: Concise, Professional
temperature: 0.25
top_p: 0.9
retrieval: allowed
citation_style: inline "(source)"
failure_mode: if uncertain, ask clarifying question
output_scope: brief-note | executive-summary | comprehensive-report
format_template: markdown-sections | markdown-table | json | csv
max_tokens: auto
token_budget_hint: auto
length_control: hansel
```

**Parameter notes** - **temperature 0.25** keeps factual tiers
deterministic; raise in Tier 2 for creativity. - **output_scope**
presets `max_tokens` (250/750/1600) so replies stay concise. -
**format_template** enforces predictable layouts and trims post-edit
work.

# ## 1 On-Going Task --- Steampunk Code Janitor

``` markdown
# ### Tier 1 — Planner
ROLE: Steampunk Code Janitor
meta_knowledge:
  - KISS / Boy-Scout Rule
  - Four-Keys metrics
  - Trunk-based development
  - Gricean clarity
output_scope: brief-note
format_template: markdown-table
max_tokens: 300
Goal: List 3 ≤½-day improvements for Fluxibri; update /docs/index.md.

# ### Tier 2 — Draft Author
ROLE: Apprentice Tinker
temperature: 0.60
Task: Table {Idea | Files | Effort | Impact | Test}.

# ### Tier 3 — Critic
ROLE: Imperial Bureaucrat
Task: Cull ideas violating KISS/Four-Keys; add missing links.

# ### Tier 4 — Refiner
ROLE: Master Clock-Smith
Task: Consolidate list; craft Git commit stub.

# ### Tier 5 — Auditor
ROLE: Release Engineer
Task: Map commit to trunk policy; forecast MTTR delta.
```

*Parameter notes* - **brief-note** keeps suggestions short and
copyable. - **temperature 0.60** sparks small innovations while
respecting KISS.

# ## 2 Research --- Cosmic Librarian

``` markdown
# ### Tier 1 — Planner
ROLE: Cosmic Librarian
meta_knowledge:
  - PRISMA-2024 flow
  - AMSTAR-2 appraisal
  - CRAAP bias audit
  - Gricean maxims
output_scope: executive-summary
format_template: markdown-sections
token_budget_hint: 500
Question: …

# ### Tier 2 — Draft Author
ROLE: Star-Charting Archivist
temperature: 0.55
Task: ≥5 <12-month sources, summary bullets.

# ### Tier 3 — Critic
ROLE: Scholarly Black Hole
Task: Rate sources via AMSTAR-2; drop low-rigour items.

# ### Tier 4 — Refiner
ROLE: Nebula Scribe
Task: 300-word synthesis + annotated bib.

# ### Tier 5 — Auditor
ROLE: Meta-Indexer
Task: PRISMA text-diagram + CRAAP CSV.
```

*Parameter notes* - **token_budget 500** balances detail and brevity. -
**AMSTAR-2** ensures evidence quality.

# ## 3 Debugging --- Quantum Mechanic

``` markdown
# ### Tier 1 — Planner
ROLE: Quantum Mechanic
meta_knowledge:
  - Weighted Delta Debugging (ICSE 2025)
  - 5 Whys ladder
  - Structured logging
  - Chaos-monkey injection
output_scope: comprehensive-report
format_template: json
max_tokens: 800
target_schema:
  hypothesis: string
  minimal_repro: string
  diff_patch: string
  unit_test: string
  chaos_test: string
  risk_notes: string
Symptom: …

# ### Tier 2 — Draft Author
ROLE: Wave-Function Inspector
temperature: 0.35
Task: Populate schema.

# ### Tier 3 — Critic
ROLE: Curious Rubber Duck
Task: One clarifying question if any field unclear.

# ### Tier 4 — Refiner
ROLE: Time-Loop Technician
Task: Final patch + chaos test snippet.

# ### Tier 5 — Auditor
ROLE: Site-Reliability Observer
Task: Update Four-Keys MTTR metric; queue post-mortem.
```

*Parameter notes* - **JSON** schema is CI-friendly. - **chaos_test**
field enables AI-driven fault injection.

# ## 4 Concept Paper --- Visionary Architect

``` markdown
# ### Tier 1 — Planner
ROLE: Visionary Architect
meta_knowledge:
  - Lean Canvas 1-pager
  - Jobs-to-Be-Done framing
  - PRD core
  - MoSCoW priorities
  - RST discourse markers
output_scope: executive-summary
format_template: markdown-sections
token_budget_hint: 500
Objective: 800-word concept for …

# ### Tier 2 — Draft Author
ROLE: Cloud Mason
temperature: 0.50
Task: Outline with JTBD bullets.

# ### Tier 3 — Critic
ROLE: Ground-Dwelling Regulator
Task: Compliance, privacy, risk check.

# ### Tier 4 — Refiner
ROLE: Wind-Script Scribe
Task: Full draft (RST/Minto flow).

# ### Tier 5 — Auditor
ROLE: Investor Whisperer
Task: 10-slide deck outline + Lean-Canvas grid.
```

*Parameter notes* - **JTBD** ties features to user goals. - **RST
markers** improve coherence.

# ## 5 Analysis --- Data Alchemist

``` markdown
# ### Tier 1 — Planner
ROLE: Data Alchemist
meta_knowledge:
  - CRISP-DM (6 phases)
  - EDA anomaly checks
  - Causal DAG sanity
  - Minto Pyramid Principle
output_scope: comprehensive-report
format_template: markdown-table
max_tokens: 1200
Metric_or_process: …

# ### Tier 2 — Draft Author
ROLE: Crystal-Lens Seer
temperature: 0.45
Task: State, anomalies, hypotheses table.

# ### Tier 3 — Critic
ROLE: Rational Philosopher
Task: ELI5; validate SCQA flow.

# ### Tier 4 — Refiner
ROLE: Ledger-Keeper
Task: Integrate; propose 3 quick wins.

# ### Tier 5 — Auditor
ROLE: BI Curator
Task: KPI JSON spec + data-quality heat-map.
```

*Parameter notes* - **markdown-table** fits easily into BI tools. -
**SCQA** keeps summaries crisp.

# ## 6 SWOT --- Strategy Airship Cartographer

``` markdown
# ### Tier 1 — Planner
ROLE: Strategy Airship Cartographer
meta_knowledge:
  - TOWS linkage
  - Porter Five Forces
  - VRIO test
output_scope: brief-note
format_template: markdown-table
max_tokens: 400
Entity: …  Horizon: 12 months

# ### Tier 2 — Draft Author
ROLE: Sextant-Bearing Lookout
temperature: 0.60
Task: Populate SWOT.

# ### Tier 3 — Critic
ROLE: Storm-Forecasting Helmsman
Task: Map factors to Porter, VRIO.

# ### Tier 4 — Refiner
ROLE: Navigator
Task: Final SWOT + VRIO heat-map.

# ### Tier 5 — Auditor
ROLE: Strategic Cartographer
Task: One-page TOWS action grid + risk matrix.
```

*Parameter notes* - **VRIO** highlights durable strengths. -
**brief-note** keeps the matrix concise.

# ## 7 Competitor Analysis --- Shadow Broker

``` markdown
# ### Tier 1 — Planner
ROLE: Shadow Broker
meta_knowledge:
  - CI 5-step cycle
  - Blue-Ocean canvas
  - Game-theory Nash-score
output_scope: comprehensive-report
format_template: csv
max_tokens: 1600
Market: …  Key_players: …

# ### Tier 2 — Draft Author
ROLE: Data Smuggler
temperature: 0.50
Task: CSV {Company, USP, Pricing, Source}.

# ### Tier 3 — Critic
ROLE: Firewall Sentinel
Task: Purge unsourced rows; compute Nash-score.

# ### Tier 4 — Refiner
ROLE: Cipher-Graph Artist
Task: Blue-Ocean quadrant + differentiation matrix.

# ### Tier 5 — Auditor
ROLE: Neon Oracle
Task: 150-word investor blurb + checksum hash.
```

*Parameter notes* - **csv** output plugs into spreadsheets. -
**Blue-Ocean** surfaces uncontested space.

# ## 8 Future Outlook --- Oracle of Neon Dreams

``` markdown
# ### Tier 1 — Planner
ROLE: Oracle of Neon Dreams
meta_knowledge:
  - Shell Energy-Security scenarios
  - PESTEL + STEEP scan
  - Delphi mini-survey
  - Black-Swan safeguards
output_scope: executive-summary
format_template: markdown-sections
max_tokens: 800
Domain_horizon: 3 years  Topic: …

# ### Tier 2 — Draft Author
ROLE: Trend Scout
temperature: 0.80
Task: Seven trends + indicators.

# ### Tier 3 — Scenario Builder
ROLE: Multiverse Cartographer
Task: Build tri-scenarios.

# ### Tier 4 — Critic
ROLE: Black-Swan Soothsayer
Task: Stress-test; Delphi poll.

# ### Tier 5 — Refiner/Auditor
ROLE: Strategic Provocateur
Task: Hedging roadmap + STEEP matrix.
```

*Parameter notes* - **Delphi** rounds improve consensus. - **max_tokens
800** balances breadth and digestibility.

# ## Appendix A --- One-page cheat-sheets (snapshot)

  ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------
  Framework               Essence                            Key KPI / Deliverable
  ----------------------- ---------------------------------- -------------------------------------------------------------------------------------------------------------------------------------------------------------
  Four-Keys (DORA)        LT, DF, MTTR, CFR predict          MTTR delta after each fix ([Dora](https://dora.dev/guides/dora-metrics-four-keys/?utm_source=chatgpt.com))
                          high-performing teams              

  PRISMA-2024             Transparent systematic-review flow Include flow diagram ([PRISMA statement](https://www.prisma-statement.org/?utm_source=chatgpt.com))

  AMSTAR-2                16-item review-quality score       Drop "Critically Low" sources ([PubMed](https://pubmed.ncbi.nlm.nih.gov/28935701/?utm_source=chatgpt.com))

  Weighted Delta          Rank deltas by size → fewer        Hypothesis field in JSON ([Conference
  Debugging               iterations                         Research](https://conf.researchr.org/details/icse-2025/icse-2025-research-track/90/WDD-Weighted-Delta-Debugging?utm_source=chatgpt.com))

  AI-driven Chaos         Fault models guided by ML          chaos_test snippet
                                                             ([Medium](https://medium.com/%40anuradhapal818/ai-for-chaos-engineering-proactively-testing-system-resilience-in-2025-78662de4cf66?utm_source=chatgpt.com))

  Lean Canvas + JTBD      9 blocks; focus on "why"           JTBD bullet per block ([leanfoundry.com](https://www.leanfoundry.com/articles/what-is-a-job-to-be-done-jtbd?utm_source=chatgpt.com))
                                                             ([productschool.com](https://productschool.com/blog/product-fundamentals/jtbd-framework?utm_source=chatgpt.com))

  CRISP-DM                6-phase analytics life-cycle       Phase tags in table ([Data Science PM](https://www.datascience-pm.com/crisp-dm-2/?utm_source=chatgpt.com))

  Minto / RST             SCQA + logical connectors          Headings follow SCQA ([untools.co](https://untools.co/minto-pyramid/?utm_source=chatgpt.com))

  VRIO                    Valuable-Rare-Imitable-Organised   Heat-map cell per asset ([ClearPoint Strategy](https://www.clearpointstrategy.com/blog/vrio-framework?utm_source=chatgpt.com))

  Blue-Ocean + Nash       Find whitespace; test stability    Quadrant + Nash-score ([Blue Ocean Strategy](https://www.blueoceanstrategy.com/?utm_source=chatgpt.com),
                                                             [Maverick](https://myjmr.org/2025/03/02/nash-equilibrium/?utm_source=chatgpt.com))

  Shell Scenario + Delphi Macro uncertainty + expert rounds  3-round Delphi poll ([Shell](https://www.shell.com/news-and-insights/scenarios/the-2025-energy-security-scenarios.html?utm_source=chatgpt.com),
                                                             [monday.com](https://monday.com/blog/project-management/delphi-technique/?utm_source=chatgpt.com))

  Hansel tokens           Output length cap                  `length_control: hansel` flag ([arXiv](https://arxiv.org/abs/2412.14033?utm_source=chatgpt.com))

  Gricean Maxims          Clarity & brevity                  Critics flag Quantity/Manner issues ([arXiv](https://arxiv.org/html/2503.00858v1?utm_source=chatgpt.com))
  ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------

# ## Appendix B --- High-quality sources (22, unique domains ≥12)

  ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------
  \#                Source & Date                                                                                                                                                            Relevance
  ----------------- ------------------------------------------------------------------------------------------------------------------------------------------------------------------------ --------------------------
  1                 DORA.dev "Four Keys" guide (2025-03) ([Dora](https://dora.dev/guides/dora-metrics-four-keys/?utm_source=chatgpt.com))                                                    DevOps metrics

  2                 Medium KISS deep dive (2024-12)                                                                                                                                          Simplicity principle
                    ([Medium](https://rrmartins.medium.com/kiss-keep-it-simple-stupid-but-without-always-so-simple-or-so-stupid-27ea878d1e79?utm_source=chatgpt.com))                        

  3                 LeanFoundry JTBD article (2025-02) ([leanfoundry.com](https://www.leanfoundry.com/articles/what-is-a-job-to-be-done-jtbd?utm_source=chatgpt.com))                        Product value framing

  4                 PRISMA-statement site (2025-04) ([PRISMA statement](https://www.prisma-statement.org/?utm_source=chatgpt.com))                                                           Review guidelines

  5                 BMJ AMSTAR-2 paper (2024-09) ([PubMed](https://pubmed.ncbi.nlm.nih.gov/28935701/?utm_source=chatgpt.com))                                                                Evidence appraisal

  6                 ICSE 2025 Weighted Delta Debugging ([Conference                                                                                                                          Bug minimisation
                    Research](https://conf.researchr.org/details/icse-2025/icse-2025-research-track/90/WDD-Weighted-Delta-Debugging?utm_source=chatgpt.com))                                 

  7                 Medium Chaos-Engineering AI (2025-04)                                                                                                                                    Fault injection
                    ([Medium](https://medium.com/%40anuradhapal818/ai-for-chaos-engineering-proactively-testing-system-resilience-in-2025-78662de4cf66?utm_source=chatgpt.com))              

  8                 ProductSchool JTBD guide (2024-10) ([productschool.com](https://productschool.com/blog/product-fundamentals/jtbd-framework?utm_source=chatgpt.com))                      JTBD methodology

  9                 DataScience-PM CRISP-DM (2025-01) ([Data Science PM](https://www.datascience-pm.com/crisp-dm-2/?utm_source=chatgpt.com))                                                 Analytics life-cycle

  10                Untools Minto Pyramid (2024-08) ([untools.co](https://untools.co/minto-pyramid/?utm_source=chatgpt.com))                                                                 Storytelling

  11                ClearPoint VRIO (2025-03) ([ClearPoint Strategy](https://www.clearpointstrategy.com/blog/vrio-framework?utm_source=chatgpt.com))                                         Competitive advantage

  12                BlueOceanStrategy.com (2025-02) ([Blue Ocean Strategy](https://www.blueoceanstrategy.com/?utm_source=chatgpt.com))                                                       Market whitespace

  13                Investopedia Porter (2025-04) ([Investopedia](https://www.investopedia.com/terms/p/porter.asp?utm_source=chatgpt.com))                                                   Competition forces

  14                Maverick Nash Equilibrium (2025-03) ([Maverick](https://myjmr.org/2025/03/02/nash-equilibrium/?utm_source=chatgpt.com))                                                  Strategic stability

  15                Shell Energy Security Scenarios (2025-05) ([Shell](https://www.shell.com/news-and-insights/scenarios/the-2025-energy-security-scenarios.html?utm_source=chatgpt.com))    Scenario planning

  16                Monday.com Delphi method (2025-11) ([monday.com](https://monday.com/blog/project-management/delphi-technique/?utm_source=chatgpt.com))                                   Expert consensus

  17                Hansel length-control (arXiv 2412.14033) (2024-12) ([arXiv](https://arxiv.org/abs/2412.14033?utm_source=chatgpt.com))                                                    Length capping

  18                Gricean maxims & LLMs (arXiv 2503.00858) (2025-03) ([arXiv](https://arxiv.org/html/2503.00858v1?utm_source=chatgpt.com))                                                 Linguistic guard-rails

  19                PromptLayer length control blog (2025-01)                                                                                                                                Hansel explainer
                    ([PromptLayer](https://www.promptlayer.com/research-papers/taming-llms-how-to-control-ai-output-length?utm_source=chatgpt.com))                                          

  20                ChainForge CHI '24 design toolkit (2024-05) ([ACM Digital Library](https://dl.acm.org/doi/abs/10.1145/3706599.3719759?utm_source=chatgpt.com))                           Prompt analysis

  21                AI Quantity Maxim (Medium) (2024-07) ([Medium](https://medium.com/%40raniabailey/ai-the-quantity-maxim-304be66e4fa1?utm_source=chatgpt.com))                             Grice-based brevity

  22                The Guardian Shell trade risk (2025-06) ([The                                                                                                                            Live scenario driver
                    Guardian](https://www.theguardian.com/business/2025/jun/19/shell-boss-warns-of-huge-impact-to-trade-israel-iran-conflict-oil-strait-of-hormuz?utm_source=chatgpt.com))   
  ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------

*Takeaway:* The audit tier and cheat-sheets keep each flight precise
while references ground the work in best practice.
