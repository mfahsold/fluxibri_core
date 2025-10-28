# Conservative Open‑Source Business Model

A small hummingbird sips, then waits---measured moves, steady flight.

Fluxibri's business model should mirror that rhythm: pragmatic,
transparent, and paced. We prioritise long‑term trust with operators and
contributors over hyper‑growth. This document outlines a conservative,
service‑led open‑source path aligned with our energy‑aware,
privacy‑first product.

# # Positioning

The value promise remains simple and sober: - Local‑first orchestration
of compact LLMs and retrieval, with energy‑aware scheduling (Honey
Badger) and offline‑capable voice where needed. - Privacy by default;
minimal ops overhead on commodity hardware (Pi + workstation). -
Community‑friendly licensing to encourage integrations and field
feedback.

Takeaway: We sell reliability and stewardship for a practical, frugal AI
stack.

# # Licensing & Governance

Tiny wings, clear rules.

-   Core license: Apache‑2.0 for the orchestrator, workers, and
    retriever integrations.
-   Trademarks: Protect "Fluxibri" and logo; allow fair use for
    community forks that don't imply endorsement.
-   Contributor license: Lightweight DCO (Developer Certificate of
    Origin) preferred over a CLA unless a partner requires a CLA.
-   Optional enterprise add‑ons: Keep the core feature‑complete; if ever
    added, limit "enterprise" scope to operational compliance (e.g.,
    LDAP/RBAC adapters, audit sinks) to avoid open‑core lock‑in.
-   Governance: Technical Steering Committee (TSC) with published RFC
    process and a quarterly community call. Map high‑impact decisions to
    documented RFCs in `docs/plans/`.

Takeaway: Apache‑2.0 + DCO maximises adoption while trademarks keep
brand clarity.

# # Packaging & Tiers

A nimble hover separates blossoms: services here, business modules
there.

-   OSS Core (Apache‑2.0)
    - Orchestrator, workers, retriever/backends, CLI, metrics stubs,
        and docs stay free and complete for local use.
    - Energy modes, basic budget knobs, and offline‑first operation
        remain part of the core promise.
-   Business Tiers (licensed modules)
    - Business Essentials: packaged add‑ons like advanced reranking,
        policy packs, and convenience tooling. Modest per‑node license;
        non‑profits eligible for a free grant (see Non‑Profit License).
    - Business Plus: higher‑touch modules (e.g., Energy Manager Pro,
        compliance adapters) and longer support windows. Per‑node or
        per‑site license; volume pricing for fleets.
-   Service Tiers (support subscriptions)
    - Basic: best‑effort email (48 h), stable install playbooks,
        security notices.
    - Standard: 24 h response, upgrade guidance, LTS channel access,
        incident templates.
    - Enterprise: 4--8 h window, design reviews, runbooks, named
        engineer hours.

Pricing note: Module fees are intentionally small and predictable;
support is optional and separately priced. Validate numbers with pilots;
publish public tier matrices once three customers complete onboarding.

Takeaway: Core remains fully usable; modules and services are additive,
not gates.

# # Non‑Profit License (NPL)

A gentle glide opens free nectar for public‑interest gardens.

-   Eligibility: Registered non‑profits (e.g., e.V./gGmbH/501(c)(3)),
    public education, libraries, and community labs.
-   Scope: Free use of Business‑tier modules for non‑commercial
    projects; internal use only; redistribution prohibited; attribution
    required.
-   Term: 12‑month grant, renewable on request; revocable for misuse.
-   Verification: Provide legal form, registry ID/tax‑exempt proof,
    website, and a short use‑case statement.
-   Application: Submit the template in
    `docs/business/strategy/NonProfit_License_Policy.md` via email or
    the website form; decisions within 10 business days.
-   Data & privacy: No telemetry requirement; optional anonymised
    metrics may be shared to support impact reporting.

Takeaway: We actively support public‑interest work without weakening the
OSS core.

# # Offerings (Services First)

A careful glide over known blossoms.

1)  Support subscriptions (annual)

-   Basic: community builds, 48‑h best‑effort email, security notices,
    stable install playbooks.
-   Standard: 24‑h email, quarterly upgrade guidance, LTS channel
    access, incident templates.
-   Enterprise: 4--8‑h email/on‑call window, design reviews, upgrade
    runbooks, named engineer hours.

2)  Enablement & training

-   One‑day operator workshop: install, energy settings, model hygiene,
    troubleshooting.
-   Two‑day developer workshop: plugin APIs, observability, build flags,
    performance tuning.

3)  Integration packages (fixed‑fee)

-   Connectors and adapters (e.g., Home Assistant, Samba/FluxShare, K3s
    manifests) delivered upstream‑first when licenses allow.

4)  Managed update packs (offline‑friendly)

-   Quarterly "safe bundle": security patches, pinned models, migration
    notes, with optional detached signatures and air‑gap docs.

5)  Certified hardware kits (low margin, credibility play)

-   Reference BOMs and occasional kits for pilots; the goal is
    confidence, not hardware profits.

Takeaway: Revenue leans on predictable support and enablement, not gated
features.

# # Go‑to‑Market (Conservative Targets)

Short, precise flights; avoid storms.

-   Initial verticals: Offline voice kiosk (Speakeasy bridge), SMB
    document RAG, community PV labs.
-   6‑month target: 25 paid nodes across 10 orgs; 1 LTS cut; ≤ 2
    supported hardware tracks (amd64, arm64).
-   12‑month target: 100--150 paid nodes; 2 LTS cuts; two repeatable
    workshops; one certified kit.
-   Pricing strawman (validate and adjust):
    - Basic €600/yr/node; Standard €1,200/yr/node; Enterprise
        €3,000+/yr/cluster.

Takeaway: Slow build‑up with proof points beats premature scaling.

# # Operating Model & Metrics

Beat steady; measure what matters.

-   Cadence: minor releases quarterly, one LTS per year. Security
    backports for N‑1 LTS.
-   SLAs (targets): response within tier limits; CVE advisories under
    48 h for LTS.
-   Metrics: active paid nodes, time‑to‑first‑fix, LTS adoption rate,
    workshop satisfaction, mean upgrade lead‑time.

Takeaway: Health is adoption + timely fixes, not downloads alone.

# # Risks & Mitigations

Light frame, clear escape routes.

-   Support load spikes: limit scope to supported distros/hardware;
    publish hard boundaries in docs.
-   Model licensing drift: pin model sources and add a model policy
    appendix; publish SHA256s.
-   Energy telemetry variability: provide graceful degradation when
    sensors go dark; document fallbacks.
-   Over‑promising: keep a public "not yet" list; de‑risk with pilots
    before productising.

Takeaway: Define boundaries early; publish them.

# # Roadmap Alignment

Two wings, one airflow---product and business.

-   PRD alignment: Energy modes, budget CLI
    (`fluxibri energy budget --set`), offline‑first flows are central
    and should stay in the OSS core.
-   Docs & community: maintain "operator‑first" runbooks and a crisp
    troubleshooting guide; keep AGENTS.md visible for contributors.

Takeaway: We keep the core useful without paywalls; services monetise
expertise.

# # Next Steps

The bird circles back, guiding the flock.

1)  Validate pricing and the split between Business tiers and Service
    tiers with 3 pilots; adjust within 60 days.
2)  Publish the Non‑Profit License page and application form; list
    approved criteria and SLA for responses.
3)  Publish support policy and LTS cadence page in `docs/business`.
4)  Package two bundles (Starter, Integration) with clear deliverables
    and acceptance criteria.
5)  Schedule the first two workshops; capture feedback and update
    materials.
6)  Define the TSC roster and RFC template; announce quarterly community
    calls.

Takeaway: Ship support structure, not hype---steady growth follows.
