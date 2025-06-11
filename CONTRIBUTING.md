# Contributing to Fluxibri

Thank you for considering a contribution. The following pointers should help you get started.

## Documentation
The full project docs live in [docs/README.md](docs/README.md) which serves as the *single point of truth* for Fluxibri. Additional guides and test details can be found under `docs/guides/` and `docs/tests/README.md`.

## Roadmap and Architecture
Please consult [README.md](README.md) before implementing bigger changes. The section titled "4 🚀 Roadmap-Kerne" outlines the current milestones and backlog items. Align your work with these plans and keep the architecture notes in mind.

## Development Guidelines
- Keep documentation up to date when adding features.
- Discuss architectural changes in issues or pull requests so they remain in sync with the README.

## Test Policy
Per the repository guidelines in `AGENTS.md`, avoid running tests locally. Continuous Integration will run the suite and report coverage. Simply ensure your changes do not remove artifacts like `coverage.xml`.

## Windows Support Limitations

Windows is only partially supported. A small smoke test (`windows-smoke.yml`) checks whether `poetry install` succeeds and the Go-based `fluxibri dev-up` command starts, but the full test suite is not executed on Windows. Some shell commands or Docker workflows may require manual tweaks. Contributions that improve Windows compatibility are welcome.
