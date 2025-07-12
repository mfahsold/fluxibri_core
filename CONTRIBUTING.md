---
title: Contributing
summary: Guidelines for community contributions.
updated: 2026-05-20
---

# Contributing to Fluxibri

Thank you for considering a contribution. The following pointers should help you get started.

## Documentation
The full project docs live in [docs/README.md](docs/README.md) which serves as the *single point of truth* for Fluxibri. Additional guides and test details can be found under `docs/technical/guides/` and `docs/tests/README.md`.
See [docs/Documentation_Checklist.md](docs/Documentation_Checklist.md) for required root files and metadata conventions.

## Roadmap and Architecture
Please consult [README.md](README.md) before implementing bigger changes. The section titled "4 🚀 Roadmap-Kerne" outlines the current milestones and backlog items. Align your work with these plans and keep the architecture notes in mind.

## Development Guidelines
- Keep documentation up to date when adding features.
- Discuss architectural changes in issues or pull requests so they remain in sync with the README.
- Use the newest stable versions of dependencies whenever possible. If an upgrade breaks a key feature or platform, document the reason for pinning an older release in your pull request.

## Test Policy
Per the repository guidelines in `AGENTS.md`, run the full test suite locally before committing. Continuous Integration repeats the tests and reports coverage. Ensure your changes keep `coverage.xml` up to date so coverage trends remain accurate.

## Pre-commit hooks
*A nimble hummingbird keeps our links from tangling.*

Run `scripts/check_links.sh` before each commit to verify documentation links.
Then run `pre-commit` to format code and validate front matter. The front-matter
validation hook also checks that staged Markdown contains English text, skipping
files under `docs/business/nerdtime`.

## Environment Setup for Pre-commit
*A quick flutter prepares our nest for testing.*

Before running the hooks make sure the required binaries and the `llama.cpp`
library are available:

1. Install core packages via `./fluxibri install --yes`. This step sets up Docker,
   Redis, ffmpeg and other tools checked by `fluxibri check`.
2. Copy `.env.example` to `.env` and adjust the model paths so the hooks can
   verify them.
3. Build the C library once after cloning:

   ```bash
   scripts/setup_llama_cpp.sh --arch $(uname -m)
   ```

   The script fetches `third_party/llama.cpp` and produces `libllama.a` so Go
   tests compile.

Run `pre-commit` after these steps to ensure formatting and tests succeed.
Coverage reports such as `coverage.xml` are tracked in Git and must remain in the
repository.

## Commit messages
See [docs/contributing/Commit_Guidelines.md](docs/contributing/Commit_Guidelines.md) for our commit style. In short, keep titles short and imperative, then add context after a blank line if needed.

## Windows Support Limitations

Windows is only partially supported. The Go-based `fluxibri dev-up` command generally works, but some shell commands or Docker workflows may require manual tweaks. Contributions that improve Windows compatibility are welcome.
