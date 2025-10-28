# Startup Backlog and 14‑Day Plan

*A tiny hummingbird plots a bold flight path.*

This document translates the critical OSS gaps into a crisp backlog and
a pragmatic two‑week implementation plan. It prioritises clarity for
newcomers (README, Quickstart), legal safety (licensing), and
credibility (tests, CI, demo), then sharpens branding and community
onboarding.

Takeaway: Ship an OSS‑MVP in two weeks that others can run, trust, and
extend.

# # OSS‑MVP Backlog (Prioritised)

*First, steady the wind beneath our wings.*

-   Value proposition clarity (README front matter): who it's for, what
    it solves, why OSS.
-   Licensing clarity: Apache‑2.0 core; Business modules; NPL for
    eligible non‑profits.
-   Minimum OSS structure: CONTRIBUTING, CODE_OF_CONDUCT, CHANGELOG,
    Roadmap.
-   Quickstart in 5 minutes: one command to boot a local demo
    (orchestrator + worker + kiosk stub).
-   Architecture overview: one diagram showing Orchestrator, Worker,
    Retriever, Energy Manager.
-   CI basics: GitHub Actions (lint + `go test`), smoke E2E, cached
    deps.
-   Benchmarks: initial "tokens per joule" or ops per watt on a dev
    laptop and Pi 5.
-   Community onboarding: labels, "good first issue", CONTRIBUTING
    pointers, issue templates.
-   Storytelling pass: concise "why Fluxibri" narrative across README
    and docs landing.

Takeaway: These are the smallest set of tasks that make Fluxibri feel
real to outsiders.

# # 14‑Day Implementation Plan (Day‑by‑Day)

*One focused hover per day keeps momentum steady.*

-   Day 1 --- Licensing + Value Prop
    - [x] Add licensing section to `README.md` linking `LICENSE`,
        `NOTICE`, NPL, and overview.
    - [x] Create `docs/business/strategy/Licensing_Overview.md`
        (Apache‑2.0 core, Business modules, NPL).
    - [x] Rewrite README top 3 sentences with the clearest value
        proposition.
    - DoD: README opens with "Fluxibri is... for... solves... why OSS"
        in ≤ 3 lines.
-   Day 2 --- Quickstart "5‑Min Run"
    - [x] Ensure `scripts/quickstart.sh` achieves a no‑prompts local
        demo on amd64.
    - [x] Add a minimal "Hello Orchestrator" command to verify a
        round‑trip (`scripts/examples/hello_orchestrator.sh`).
    - DoD: Fresh clone → single command → demo output within 5
        minutes.
-   Day 3 --- Architecture Diagram
    - [ ] Sketch and commit a PNG/SVG showing Orchestrator, Worker,
        Retriever, Energy Manager, Kiosk.
    - [ ] Embed it in README and `docs/technical/concepts/`.
    - DoD: Diagram renders in both README and docs; links pass
        pre‑commit checks.
-   Day 4 --- CI: Lint + Unit Tests
    - [ ] Add GitHub Actions workflow for Go lint/test and Markdown
        links.
    - [ ] Cache Go modules; run `go test ./...` fast path; keep smoke
        tests optional.
    - DoD: CI green on `main` and PRs; badge added to README.
-   Day 5 --- E2E Smoke Test
    - [ ] Add a minimal integration test exercising a kiosk order or
        Ask path.
    - [ ] Provide a `scripts/test_smoke.sh` entrypoint used by CI
        (opt‑in tag).
    - DoD: CI job "Smoke" passes on amd64 with tagged suite.
-   Day 6 --- Energy Bench Baseline
    - [ ] Add a simple benchmark measuring tokens/sec and rough watts.
    - [ ] Document how to run on Pi 5; record a baseline.
    - DoD: README links to a "Tokens per Joule (baseline)" doc.
-   Day 7 --- Community Onboarding
    - [ ] Label \~8 issues as "good first issue", "help wanted".
    - [ ] Add issue templates (bug, feature, question) and a PR
        template.
    - DoD: New contributors can self‑select a first task in minutes.
-   Day 8 --- Roadmap + Milestones
    - [ ] Add/refresh `docs/general/roadmap.md` with 3 milestones and
        acceptance criteria.
    - [ ] Link backlog epics to milestones; prune stale items.
    - DoD: Roadmap page shows 3 crisp releases with goals and gates.
-   Day 9 --- Story & Branding Pass
    - [ ] Align README, landing doc, and elevator pitch with one
        narrative.
    - [ ] Tighten terminology (Fluxibri = platform; Fluxi Kiosk =
        showcase UI).
    - DoD: "What is Fluxibri?" reads consistently across docs.
-   Day 10 --- Demo Media
    - [ ] Record a 30--60s GIF or short video of the local demo.
    - [ ] Embed in README and docs; ensure small file size.
    - DoD: README shows a looping demo that loads quickly.
-   Day 11 --- NPL Publishing
    - [ ] Finalise NPL doc; add nav entry in `mkdocs.yml`.
    - [ ] Add `licensing@fluxibri.org` alias and application template
        link.
    - DoD: Site nav exposes NPL; links validated by pre‑commit.
-   Day 12 --- Packaging & Pricing Notes (Docs)
    - [ ] Draft tier matrix (Service vs Business) in docs; keep
        pricing ranges private if needed.
    - [ ] Define two bundles with deliverables and acceptance tests.
    - DoD: A one‑pager explains how businesses engage; no public hard
        pricing required.
-   Day 13 --- Release Hygiene
    - [ ] Finalise CHANGELOG for v0.1.0; tag a pre‑release.
    - [ ] Ensure `pre-commit` and CI pass; attach demo media to the
        release.
    - DoD: GitHub shows a clean pre‑release others can try.
-   Day 14 --- Buffer, Fixes, Polish
    - [ ] Triage bugs/feedback; fix 2--3 high‑impact papercuts.
    - [ ] Tighten docs; close the loop on open review items.
    - DoD: No red flags left for a public OSS announcement.

Takeaway: One meaningful step per day compounds into an OSS‑MVP people
can run, test, and trust.
