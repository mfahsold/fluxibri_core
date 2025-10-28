# Contributing to Fluxibri Core

Thank you for your interest in contributing to Fluxibri Core! We welcome
contributions from the community. To ensure a smooth and collaborative
process, please follow these guidelines.

# # 🚀 Quick Start for Contributors

New to the project? Start here:

1.  **[Documentation Map](docs/general/Documentation_Map.md)** -
    Complete navigation guide
2.  **[Quickstart Installation
    Guide](docs/technical/guides/Quickstart_Installation_Guide.md)** -
    Get up and running
3.  **[Common Commands](docs/technical/guides/CommonCommands.md)** -
    Frequently used development commands
4.  **[Architecture
    Overview](docs/technical/concepts/DeploymentSetup.md)** - Understand
    the system design

# ## Essential Workflows

``` bash
# 1. Clone and setup
git clone https://github.com/mfahsold/fluxibri_core.git
cd fluxibri_core
./scripts/quickstart.sh  # One-shot setup: deps + build + tests

# 2. Make your changes
git checkout -b feature/my-feature

# 3. Run tests
make test-quick          # Fast tests (no CGO)
make test                # Full test suite

# 4. Lint and format
make precommit           # Run all pre-commit hooks

# 5. Commit with DCO sign-off
git commit -s -m "feat: add new feature"

# 6. Push and create PR
git push origin feature/my-feature
```

# # Developer Certificate of Origin (DCO)

This project uses the Developer Certificate of Origin (DCO) to manage
contributions. It's a lightweight way for contributors to certify that
they have the right to submit their work.

To sign your work, simply add a `Signed-off-by` line to your commit
messages:

    git commit -s -m "Your commit message"

This will add a line to your commit message that looks like this:

`Signed-off-by: Your Name <your.email@example.com>`

Please use your real name and a valid email address. We cannot accept
contributions without a DCO sign-off.

# # Commit Message Conventions

We follow the [Conventional
Commits](https://www.conventionalcommits.org/en/v1.0.0/) specification.
This helps us automate changelog generation and versioning. Please
format your commit messages as follows:

`<type>[optional scope]: <description>`

Example: `feat(orchestrator): add support for new model type`

# # Pre-commit Hooks

Before pushing your changes, please run the pre-commit hooks to ensure
your code meets our quality standards:

``` bash
make precommit
```

This will run linters, formatters, and other checks.

# # 🧪 Testing Your Changes

All contributions must pass the test suite:

``` bash
# Quick tests (fastest, no CGO)
make test-quick

# Core package tests only
make test-quick-core

# CGO-gated tests (requires llama.cpp)
make test-quick-cgo

# Full test suite
make test

# Smoke tests (integration)
make smoke
```

**Test Tips:** - Run `make test-quick` before committing for fast
feedback - Use `make test` before creating a PR to catch integration
issues - Check `make check-prereqs` if tests fail due to missing
dependencies - See [Testing
Documentation](docs/technical/tests/README.md) for details

# # 🏗️ Building the Project

``` bash
# Build all binaries
make build

# Build without running dependency checks (faster)
make build-only

# Build specific component
go build ./cmd/fluxibri
go build ./cmd/orchestrator
go build ./cmd/worker_small

# Start development stack
./fluxibri up          # TUI mode
./fluxibri up -v       # Verbose output
make devstack          # Alternative (with build)
```

See [Build Performance
Guide](docs/technical/guides/Build_Performance_Guide.md) for
optimization tips.

# # 📋 Pre-commit Hooks

We use pre-commit hooks to maintain code quality. **Always run before
committing:**

``` bash
# Run on staged files
make precommit

# Or use pre-commit directly
pre-commit run --all-files

# Install hooks (runs automatically on git commit)
pre-commit install
```

**What gets checked:** - Go formatting (`goimports`, `gofmt`) - Markdown
front matter validation - YAML/JSON syntax - Line endings and trailing
whitespace - Large file detection

# # 🎯 Development Guidelines

# ## Documentation Requirements

-   **Keep docs synchronized:** Update relevant documentation for any
    feature changes
-   **Front matter mandatory:** All Markdown files require YAML front
    matter (`title`, `summary`, `updated`)
-   **English only:** All documentation must be in English
-   **Reference AGENTS.md:** Mention `AGENTS.md` compliance in PR
    descriptions

Example front matter:

``` yaml
---
title: "Page Title"
summary: One-sentence description of the page
updated: 2025-10-01
---
```

See [Writing Style Guide](docs/technical/guides/Writing_Style_Guide.md)
for detailed guidelines.

# ## Code Quality Standards

-   **Formatting:** Use `make fmt` before committing
-   **Static analysis:** Run `make static` (vet + staticcheck)
-   **Error handling:** Always check and handle errors appropriately
-   **CGO boundaries:** Use build tags for CGO-dependent code
-   **Test coverage:** Add tests for new features and bug fixes

# ## Architectural Changes

For significant architectural changes: 1. **Open an issue first** to
discuss the approach 2. **Document design decisions** in
`docs/technical/concepts/` 3. **Update relevant guides** in
`docs/technical/guides/` 4. **Add examples** if introducing new patterns
5. **Reference related backlog items** when applicable

See [Deployment Setup](docs/technical/concepts/DeploymentSetup.md) for
architecture overview.

# ## Dependency Management

-   **Go modules:** Use `go mod tidy` after adding dependencies
-   **Minimize dependencies:** Prefer standard library when possible
-   **Pin versions:** Use specific versions in `go.mod`, not `latest`
-   **Security:** Run `make precommit` to check for known
    vulnerabilities
-   **License compatibility:** Ensure new dependencies are AGPL-3.0
    compatible

# ## Third-Party Code

**Never modify `third_party/` directly.** Propose changes upstream
instead: - For `llama.cpp`: Submit patches to
[ggerganov/llama.cpp](https://github.com/ggerganov/llama.cpp) - Document
required patches in `docs/technical/guides/` - Link to upstream
issues/PRs in commit messages

# # 📝 Commit Guidelines

# ## Commit Message Format

We follow [Conventional
Commits](https://www.conventionalcommits.org/en/v1.0.0/) with
**mandatory DCO sign-off**:

    <type>[optional scope]: <description>

    [optional body]

    [optional footer(s)]

    Signed-off-by: Your Name <your.email@example.com>

**Always use `-s` flag:**

``` bash
git commit -s -m "feat(orchestrator): add new model support"
```

# ## Commit Types

  -------------------------------------------------------------------------------------------------
  Type            Description                      Example
  --------------- -------------------------------- ------------------------------------------------
  `feat`          New feature                      `feat(retriever): add Warp-Core backend`

  `fix`           Bug fix                          `fix(worker): handle nil pointer in job queue`

  `docs`          Documentation only               `docs: update quickstart guide`

  `refactor`      Code refactoring                 `refactor(orchestrator): simplify job routing`

  `test`          Adding/fixing tests              `test(retriever): add integration tests`

  `chore`         Maintenance tasks                `chore: update dependencies`

  `perf`          Performance improvements         `perf(warp): optimize embedding computation`

  `ci`            CI/CD changes                    `ci: add ARM64 build pipeline`
  -------------------------------------------------------------------------------------------------

# ## Common Scopes

`orchestrator`, `retriever`, `worker`, `api`, `cli`, `warp`, `voice`,
`docs`, `tests`

# ## Best Practices

-   **Imperative mood:** "add feature" not "added feature"
-   **Concise titles:** ≤50 characters
-   **Body for context:** Explain *why*, not *what* (code shows what)
-   **Reference issues:** `Fixes #123` or `Refs #456`
-   **One logical change:** Split unrelated changes into separate
    commits
-   **AGENTS.md mention:** Add `(Refs AGENTS.md)` for substantial
    changes

See [Commit Guidelines](docs/contributing/Commit_Guidelines.md) for
detailed examples.

# # 🔧 Platform-Specific Notes

# ## Linux (Primary Platform)

-   **Recommended:** Ubuntu 22.04 LTS or later
-   **Full support:** All features tested and supported
-   **GPU support:** NVIDIA (CUDA), AMD (ROCm), Intel (Level Zero),
    Qualcomm Adreno (Vulkan)

# ## macOS

-   **Supported:** macOS 12+ (Apple Silicon recommended)
-   **GPU support:** Metal (Apple Silicon only)
-   **Notes:** Some scripts may require `brew install coreutils`

# ## Windows

-   **Partial support:** `fluxibri up` works, some scripts may need
    adaptation
-   **Recommended:** Use WSL2 for full compatibility
-   **Contributions welcome:** Windows-specific improvements encouraged

See [Environment Setup](docs/technical/guides/Environment.md) for
platform-specific instructions.

# # 🐛 Reporting Issues

Before creating an issue: 1. **Search existing issues** to avoid
duplicates 2. **Check troubleshooting guide:**
[Troubleshooting](docs/technical/guides/Troubleshooting.md) 3. **Run
diagnostics:** `make check-prereqs` and `./fluxibri doctor`

**Good issue includes:** - Clear title and description - Steps to
reproduce - Expected vs actual behavior - Environment details (OS, Go
version, GPU) - Relevant logs (use code blocks) - Screenshots/error
messages when applicable

# # 📚 Additional Resources

# ## Documentation

-   **[Documentation Map](docs/general/Documentation_Map.md)** -
    Complete navigation guide
-   **[Backlog](docs/general/backlog.md)** - Planned features and
    improvements
-   **[Changelog](CHANGELOG.md)** - Release history and notable changes
-   **[AGENTS.md](AGENTS.md)** - Guidelines for AI/LLM contributors

# ## Technical Guides

-   **[CLI Quickstart](docs/technical/guides/CLI_Quickstart.md)** -
    Command-line usage
-   **[Docker Compose
    Migration](docs/technical/guides/Docker_Compose_Migration.md)** -
    Profile-based deployment
-   **[GPU
    Auto-Detection](docs/technical/guides/GPU_Auto_Detection.md)** - GPU
    setup automation
-   **[Warp-Core
    Performance](docs/technical/guides/Warp_Core_Performance.md)** -
    Optimization tips
-   **[Local Container
    Registry](docs/technical/guides/LocalContainerRegistry.md)** -
    Multi-arch builds

# ## Development Tools

-   **Make targets:** Run `make help` or see [Makefile](Makefile) header
-   **CLI commands:** Run `./fluxibri --help`
-   **Pre-commit hooks:** Configured in `.pre-commit-config.yaml`
-   **CI/CD:** GitHub Actions workflows in `.github/workflows/`

# # 🤝 Community

-   **Discussions:** Use GitHub Discussions for questions and ideas
-   **Issues:** Use GitHub Issues for bug reports and feature requests
-   **PRs:** Pull requests welcome! Follow the guidelines above

# # 📄 License

By contributing to Fluxibri Core, you agree that your contributions will
be licensed under the **AGPL-3.0-or-later** license. See
[LICENSE](LICENSE) for details.

------------------------------------------------------------------------

**Thank you for helping build Fluxibri Core! 🎉**

For questions or discussions, open an issue or reach out via GitHub
Discussions.
