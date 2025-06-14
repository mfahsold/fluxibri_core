# Backlog

This file collects open ideas for improving the documentation structure.

- Split guides into beginner and advanced tracks so new users only see the minimal steps required.
- **Done:** `run_everything.sh` checks prerequisites and prints missing tools.
- **Done:** Added `scripts/run_everything.sh` to wrap `go run ./cmd/fluxibri dev-up`. This simplifies the quickstart after building the images.
- Document the Compose profiles in more detail for common development workflows.
- Add examples for using a remote registry such as GHCR with authentication.
- ✔ Extended System Requirements with verification commands for each prerequisite.
- ✔ Consolidated Quickstart into its own guide for easier onboarding.
- ✔ Integrate `go test ./...` into `scripts/build_everything.sh` for automated
  verification before multi-arch builds.

- ✔ Remove Python energy manager tests after migrating functionality to Go
- ✔ Remove remaining references to the old `fluxibri.energy` package from Python tests
- Consolidate marketing notes into a single playbook for easier navigation.
- **Done:** Extended the marketing playbook with updated **800\u202fW balcony PV** numbers and deeper competitor research.
- Track competitor success metrics (stars, token prices) quarterly and update the playbook as needed.
- Document independent offline-LLM startups like Ollama, LocalAI and GPT4All for comparison.
- Summarize balcony PV regulations across key markets (DE/EU/US) for bundling guidance.
- **Done:** Removed remaining duplicate concept, guide, status and test docs in `private_docs`. Public files are now the single source.
- Update READMEs and archived docs to reference `private_docs` as the location for business files and the new Marketing Playbook.

- Plan Nerdtime channel rollout: blog and Instagram first, then LinkedIn and dev.to.
- ✔ Create Instagram carousel text snippets from the German draft.
- ✔ Remove the German draft after migrating its key points.
- Review the automatic English translation for accuracy and tone.
- Keep the Dev.to and Medium/GitHub summaries in `Channel_Plan.md` until the main blog post is live. Publish separate articles only if the content grows beyond a short summary or professional outreach requires LinkedIn.
- Collect niche developer communities (Hashnode, Hacker Noon, Daily.dev, Lobsters, relevant subreddits) for optional cross-posting once the main article is published.
- Research precise per-query energy metrics for GPT-style models to refine CO₂ savings in marketing materials.
- Investigate PUE values and network overhead to compare local nodes against modern datacentres; update marketing claims accordingly.
- Analyse consumer adoption barriers for edge computing and craft messaging emphasising simplicity and privacy.
