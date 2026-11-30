# Fluxibri

Inference on the power a balcony solar plant actually produces. One gate in
front of the household's local model servers — text requests, vision turns,
voice sessions — and a budget that says *not now* when the sun is down and
the battery is empty.

```text
PV + house + battery ──► /energy JSON ──► powergate ──► model server ──► client
                                             │
                                             └── 503 + Retry-After
```

The gate is the product. The model is replaceable, the client speaks OpenAI,
and the only thing that must be true is that a request never quietly pulls
power from the grid.

## Try it

No dependencies beyond Python 3.9.

```bash
make verify-local                     # gate tests, script tests, ACP tests, links
```

For the model path, `make status` shows what is missing and `make setup`
installs it (venv, pinned dependencies, LaunchAgent). Both are described in
[install.md](docs/install.md).

### The gate, without a model

Two terminals: a synthetic plant on `:9100`, the gate reading it on `:8090`.

```bash
# terminal 1
make plant                            # JSON snapshot, half-day curve

# terminal 2, from the repository root
ENERGY_ENDPOINT=http://127.0.0.1:9100/energy python3 powergate/server.py

curl -s localhost:8090/power | python3 -m json.tool
```

`/power` shows what the plant reports, the surplus arithmetic, and the
decision. When the curve dips, a request to `/v1/chat/completions` returns
`503` with `Retry-After` and the same reasoning in the body — that refusal is
the product working. `make powergate` is the same gate with the budget off, for
debugging only.

### The gate in front of a model

The MLX server owns `:8090`, so the gate moves to `:8091` and proxies to it:

```bash
make serve                            # model server on :8090

ENERGY_ENDPOINT=http://127.0.0.1:9100/energy \
  UPSTREAM_BASE=http://127.0.0.1:8090/v1 POWERGATE_PORT=8091 \
  python3 powergate/server.py

curl -s localhost:8091/v1/chat/completions -H 'content-type: application/json' \
  -d '{"messages":[{"role":"user","content":"ping"}]}'
```

Against a real plant, point `ENERGY_ENDPOINT` at your exporter
([contract](docs/power-signals.md)); with no endpoint the gate fails closed on
purpose. `make doctor` reports which service answers and what the gate would
decide right now.

For prompts from an editor, register the ACP bridge as a provider:
[docs/harness-acp-bridge.md](docs/harness-acp-bridge.md). It targets `:8090` —
the model server, or the gate when one sits in front of it.

## Repository map

| Path | Purpose |
|---|---|
| `powergate/` | The gate and its policy: read the plant, decide, proxy or refuse |
| `scripts/local-llm/` | MLX model server, the ACP bridge, and a CLI for the workstation |
| `scripts/setup.py` | `make status` / `make setup`: check and install the workstation path |
| `scripts/doctor.py` | `make doctor`: check the whole chain and say what is broken |
| `scripts/exporter_check.py` | `make check-exporter`: apply the signal contract to a real endpoint |
| `deploy/jetson/` | systemd units and an env template for the target host |
| `models/` | Pack layout; weights are gitignored |
| `docs/` | [Vision](docs/vision.md), [install](docs/install.md), [operations](docs/operations.md), [decisions](docs/decisions.md), [architecture](docs/architecture.md), [signals](docs/power-signals.md), [models](docs/models.md), [ACP bridge](docs/harness-acp-bridge.md) |

## Status

The gate, its policy and the workstation path are implemented and tested. The
Jetson units are written but have never run against a live inverter, and the
real exporter for the plant is not part of this repository — that is one JSON
endpoint per household, see [power-signals.md](docs/power-signals.md).

Measured numbers come from an M2 Pro with 16 GB, not from the Jetson. They are
in [docs/models.md](docs/models.md) with the host and the pack attached.

Earlier incarnations — K3s fleet, Go control plane, Pi agent harness, Cognee
ingestion — are in the git history only. [docs/decisions.md](docs/decisions.md)
records why they are not coming back.
