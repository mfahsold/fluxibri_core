# Fluxibri

An inference layer that runs on the power a balcony solar plant actually
produces. One model server, one gate in front of it, and a budget that says
"not now" when the sun is down and the battery is empty.

```text
PV + house + battery ──► /energy JSON ──► powergate ──► llama.cpp ──► client
                                             │
                                             └── 503 + Retry-After
```

## What is here

| Path | Purpose |
|---|---|
| `powergate/` | Stdlib HTTP gate: reads the plant signal, decides what may run, proxies OpenAI-compatible requests |
| `docs/` | Architecture, signal contract, models, operations |
| `deploy/jetson/` | systemd units and an optional Compose file for the Jetson |
| `scripts/local-llm/` | MLX runners for the workstation (Bonsai 2.5 27B, Bonsai 2 9B) |
| `models/` | Weights, gitignored |

## Try it

```bash
make test                                        # policy tests, no dependencies
make plant                                       # synthetic plant on :9100
cd powergate && ENERGY_ENDPOINT=http://127.0.0.1:9100/energy python3 server.py
curl -s localhost:8090/power | python3 -m json.tool
```

Without `ENERGY_ENDPOINT` the gate fails closed on purpose. Set
`POWERGATE_MODE=off` to bypass it while developing.

## Status

The gate and its policy are implemented and tested. The Jetson deployment is
documented but not verified against a live plant yet; measured model numbers
in this repository come from an M2 Pro, not from the Jetson.

Previous incarnations (K3s fleet, Go control plane, Pi agent harness) are in
the git history, not on disk. `CHANGELOG.md` records what happened to them.
