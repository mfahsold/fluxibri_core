---
title: Google Wire and go-json
summary: Evaluate compile-time DI with Wire and high-speed JSON via goccy/go-json.
updated: 2025-08-30
---

# Hummingbirds Need Speed

Fluxibri flutters best when every millisecond counts. To keep our microservices light and fast on devices like the Raspberry Pi, we considered two helpers: **Google Wire** for dependency injection and **goccy/go-json** for blazing JSON. This note captures the findings and the first migration steps.

## Why Wire?

Wire generates the wiring code at build time. That means no reflection and no hidden containers at runtime. The DI graph becomes explicit and compile errors show missing pieces early. It suits our many constructor functions and the mostly static setup of workers and services. Drawbacks are the extra generation step and a bit of boilerplate, but the runtime stays lean.

## Why go-json?

Goccy's library speaks the same API as `encoding/json` yet runs roughly four times faster on average. It allocates less memory and works without platform-specific assembly, so the gain is present on ARM as well. We only add a small dependency and can swap back easily if needed.

## Initial integration

- `go.mod` now requires `github.com/goccy/go-json`.
- All imports of `encoding/json` were switched to `github.com/goccy/go-json` using the alias `json`.
- Go code builds as before and existing tests remain valid.

Future commits can introduce Wire gradually, starting with a single service to iron out the generation workflow.

## Takeaway

By embracing Wire and go-json, Fluxibri stays nimble like its namesake bird. The code base remains transparent while runtime overhead melts away.
