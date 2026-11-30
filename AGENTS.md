# Fluxibri Agent Guidelines

Fluxibri is a small inference layer: a model server, a power gate, and the
documents that explain them. Read this before changing anything. The direction
is in [docs/vision.md](docs/vision.md); the reasoning behind the current shape
is in [docs/decisions.md](docs/decisions.md).

## Shape

- `powergate/` is the only service with logic. Standard library only, Python 3.9+.
- `deploy/jetson/` describes the host, not the application.
- `scripts/local-llm/` is developer tooling for Apple Silicon.
- `docs/` is the contract surface. Keep it in step with the code.

## Rules

1. No new runtime dependency in `powergate/`. If a feature needs one, it belongs elsewhere.
2. The gate fails closed. Every uncertain signal leads to "no", never to a silent allow.
3. Keep plant thresholds in `policy`, not scattered as literals.
4. Models are artifacts outside Git. Never commit weights or tokens.
5. Measure before claiming. Numbers in `docs/models.md` carry the host and the pack.
6. No cluster, no control plane, no web UI in this repository. Do not reintroduce them.
7. No hosted fallback (Colab, cloud GPU, API provider). If the sun is gone, the answer is no.
8. Changing a shape — a port, a contract, a runtime — means a record in
   `docs/decisions.md`, not a paragraph in a pull request.

## Verification

```bash
make verify-local     # gate tests (policy, config, HTTP, day scenarios),
                      # tool tests (exporter, scheduler), ACP bridge tests,
                      # links and anchors
make doctor           # is the chain actually up, and what is broken if not
```

`make doctor` is for runtime problems; `make verify-local` is the gate before a
commit. Both must pass before you push.
