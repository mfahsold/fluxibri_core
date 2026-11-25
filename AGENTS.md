# Fluxibri Agent Guidelines

Fluxibri is a small inference layer: a model server, a power gate, and the
documents that explain them. Read this before changing anything.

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

## Verification

```bash
cd powergate && python3 -m unittest discover -s . -p "test_*.py"
make verify-local
```

`make verify-local` runs the tests, checks documentation links, and renders
the optional Compose file when `docker compose` is available.
