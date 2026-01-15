# Contributing to Fluxibri

Thank you for your interest in contributing to Fluxibri! This document provides guidelines for contributing to the project.

## License

Fluxibri is licensed under the **GNU Affero General Public License v3.0 (AGPL-3.0)**. By contributing, you agree that your contributions will be licensed under the same license.

**Important**: The AGPL-3.0 is a copyleft license. Any modifications or derivative works must also be released under AGPL-3.0, including when the software is used to provide services over a network.

## Getting Started

1. **Read the docs**: Start with [AGENTS.md](AGENTS.md) for architecture and workflows
2. **Set up your environment**: Follow [Developer_One_Stop_Guide.md](docs/2_how-to/dev/Developer_One_Stop_Guide.md)
3. **Understand the codebase**: Review [ARCHITECTURE.md](ARCHITECTURE.md)

## Development Setup

```bash
# Clone the repository
git clone git@github.com:fluxibri/fluxibri_core.git
cd fluxibri_core

# Run the quickstart script
bash scripts/dev-quickstart.sh

# Verify your setup
make -C deploy/k3s dev-deploy
```

## Code Style

### Go
- Follow standard Go conventions (`gofmt`, `golint`)
- Use meaningful variable and function names
- Run `golangci-lint run ./...` before committing

### Python
- Follow PEP 8
- Use type hints where possible
- Run linters via pre-commit hooks

### General
- Write clear commit messages
- Keep changes focused and atomic
- Add tests for new functionality

## Pull Request Process

1. **Create a feature branch** from `main`
2. **Make your changes** following the code style guidelines
3. **Test locally** using `make test` or equivalent
4. **Update documentation** if needed
5. **Submit a PR** with a clear description of changes

### PR Requirements

- [ ] Code builds without errors
- [ ] Tests pass
- [ ] Documentation updated (if applicable)
- [ ] Commit messages are clear and descriptive

## Reporting Issues

When reporting issues, please include:

- A clear, descriptive title
- Steps to reproduce the issue
- Expected vs actual behavior
- Environment details (OS, versions, etc.)
- Relevant logs or error messages

## Community Guidelines

- Be respectful and constructive
- Focus on the technical merits of contributions
- Help others learn and grow

## Questions?

- Open an issue for bugs or feature requests
- Check existing documentation before asking questions
- See [docs/index.md](docs/index.md) for the full documentation hub
