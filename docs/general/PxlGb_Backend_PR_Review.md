---
title: PxlGb Go Backend PR Review
summary: Feedback and planning notes for the single-binary server approach.
updated: 2028-07-27
---

*A restless hummingbird inspects the latest branch before the code takes flight.*

## Quick Feedback

- Clear `cmd` and `internal` split keeps packages tidy.
- ServeMux with path parameters reduces dependencies.
- Static Svelte bundle ships from the same origin.

## Improvement Ideas

- Add unit tests for the CORS and error middleware.
- Consider switching to chi once routing grows more complex.
- Inject security headers like CSP via a wrapFS middleware.
- Raise the bcrypt cost to 12 and expose a config flag.
- Set `CGO_ENABLED=0` in the Docker build for a static binary.
- Enable otelhttp tracing for insight without touching handlers.

## Takeaway

The PR lays a solid foundation. Small test suites, stronger headers and basic instrumentation will keep the backend nimble yet production ready.
