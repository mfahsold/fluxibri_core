---
title: ""
updated: 2026-01-09
---

## Brief overview
This set of guidelines captures the successful approach to systematic codebase modernization through incremental, high-impact quality improvements. Applicable to Go projects focused on long-term maintainability and team productivity.

## Development workflow
- Prefer incremental improvements over large refactoring projects
- Focus on high-impact, low-effort "quick wins" that provide lasting value
- Implement automated quality gates (linting, formatting, documentation checks)
- Commit frequently with descriptive conventional commit messages that reference improvements

## Code quality standards
- Require complete documentation for exported pkg/ APIs using Go docstring conventions
- Use modern Go type system features (any instead of interface{})
- Enforce consistent error handling with proper wrapping (%w)
- Standardize configuration management with environment hierarchy and validation

## Testing practices
- Create reusable test helpers in dedicated files (tests/test_helpers.go)
- Use SkipIfNoCommand() and similar guards for optional dependencies
- Prefer TempDir() for temporary test resources with automatic cleanup
- Focus on practical test patterns rather than elaborate mocking frameworks

## Team productivity
- Automate quality checks to prevent regression (golangci-lint pre-commit)
- Provide standardized development environments (VS Code settings, debug configurations)
- Create living documentation that evolves with code patterns
- Establish metrics tracking for quality improvements over time

## Tooling preferences
- golangci-lint as primary quality enforcement with --fast for development
- VS Code with committed team settings and specialized debug configurations
- Automated health check scripts that catch issues early
- Conventional commits for traceability and automated changelog generation

## Quality mindset
- Treat documentation as code that requires regular maintenance
- Implement "guardrails" to prevent quality drift rather than fixing retrospectively
- Build quality metrics to measure improvement over time
- Focus on team-wide standards that scale beyond individual contributors
