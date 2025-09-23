---
title: Contributing to Fluxibri Core
summary: How to contribute to the open-source core of Fluxibri.
updated: 2025-09-23
---

# Contributing to Fluxibri Core

Thank you for your interest in contributing to Fluxibri Core! We welcome contributions from the community. To ensure a smooth and collaborative process, please follow these guidelines.

## Developer Certificate of Origin (DCO)

This project uses the Developer Certificate of Origin (DCO) to manage contributions. It's a lightweight way for contributors to certify that they have the right to submit their work.

To sign your work, simply add a `Signed-off-by` line to your commit messages:

```
git commit -s -m "Your commit message"
```

This will add a line to your commit message that looks like this:

`Signed-off-by: Your Name <your.email@example.com>`

Please use your real name and a valid email address. We cannot accept contributions without a DCO sign-off.

## Commit Message Conventions

We follow the [Conventional Commits](https://www.conventionalcommits.org/en/v1.0.0/) specification. This helps us automate changelog generation and versioning. Please format your commit messages as follows:

`<type>[optional scope]: <description>`

Example: `feat(orchestrator): add support for new model type`

## Pre-commit Hooks

Before pushing your changes, please run the pre-commit hooks to ensure your code meets our quality standards:

```bash
make precommit
```

This will run linters, formatters, and other checks.

## Development Guidelines

- **Documentation:** Keep documentation up to date with any new features or changes.
- **Architectural Changes:** Discuss any significant architectural changes in an issue or pull request before implementation.
- **Dependencies:** Use the latest stable versions of dependencies where possible.

## Test Policy

All contributions must pass the full test suite. Run the tests locally before submitting a pull request:

```bash
make test
```

Thank you for helping us build Fluxibri Core!

   ```bash
   scripts/setup_llama_cpp.sh --arch $(uname -m)
   ```

   The script fetches `third_party/llama.cpp` and produces `libllama.a` so Go
   tests compile.

Run `pre-commit` after these steps to ensure formatting succeeds. Coverage reports such as `coverage.xml` are tracked in Git and must remain in the repository.

## Commit messages
See [docs/contributing/Commit_Guidelines.md](docs/contributing/Commit_Guidelines.md) for our commit style. In short, keep titles short and imperative, then add context after a blank line if needed.

## Windows Support Limitations

Windows is only partially supported. The Go-based `fluxibri up` command generally works, but some shell commands or Docker workflows may require manual tweaks. Contributions that improve Windows compatibility are welcome.
