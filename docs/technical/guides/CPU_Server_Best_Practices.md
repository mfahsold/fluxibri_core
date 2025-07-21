---
title: CPU Server Best Practices
summary: Logging and smoke testing guidelines for CPU-only nodes
updated: 2026-10-08
---

*A hummingbird hovers over quiet chips, ensuring every flutter is recorded.*

This note distills key steps when running Fluxibri on CPU-based hardware.

## Logging

 - Use the default zap logger with JSON output. Correlation IDs are added automatically so each request can be traced across services.
- Rotate `logs/fluxi.log` regularly or stream logs to Loki via `docker-compose.logging.yml`.
- Keep `LOG_LEVEL=INFO` for regular runs and raise to `DEBUG` only when tracing issues.

## Smoke Tests

- Run `scripts/run_smoke_tests.sh` after each build to verify prompt flow and service health.
- Monitor CPU usage with `top` or `htop` during the tests to catch overload early.
- See [Smoke Test Variables](Environment.md#smoke-test-variables) to trigger the same checks automatically during `devstack`.

