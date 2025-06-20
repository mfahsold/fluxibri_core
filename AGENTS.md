# Repo Guidelines

- Coverage reports like `coverage.xml` are intentionally tracked so Codex can analyze local test results. Do not remove them from the repo or add them to `.gitignore`.
- Avoid running tests in this environment unless they provide new insights. Skipping nonessential tests keeps PR feedback quick.

## Writing style

Fluxibri documents follow a playful yet precise tone. Start each section with a short, poetic hook about our hummingbird heritage, then jump straight into the technical details and end with a clear takeaway. Keep all docs in English unless a translation is explicitly required. Code comments may reference the hummingbird or flux theme, but stay concise.

See `docs/business/Flux_Brand_Vision.md` and `docs/guides/Writing_Style_Guide.md` for more background.

## LLM agent usage

Automated contributors must read this file before applying patches or running
analysis on the repository. Mention `AGENTS.md` in pull request descriptions to
confirm you followed the instructions. Keep `coverage.xml` in version control
and skip unnecessary tests so feedback stays quick.

## Pre-commit checks

Run `pre-commit` before committing changes so documentation hooks verify front
matter and regenerate `docs_index.json` when needed. Set `SKIP_DOC_INDEX=1` if
documentation files are untouched and you want to skip that step.
