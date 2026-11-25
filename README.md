# Fluxibri

Inference on the power a balcony solar plant actually produces. One model
server, one gate in front of it, and a budget that says *not now* when the sun
is down and the battery is empty.

```text
PV + house + battery ──► /energy JSON ──► powergate ──► model server ──► client
                                             │
                                             └── 503 + Retry-After
```

The gate is the product. The model is replaceable, the client speaks OpenAI,
and the only thing that must be true is that a request never quietly pulls
power from the grid.

## Try it

```bash
make test                             # policy tests, standard library only
make plant                            # synthetic plant snapshot on :9100
make powergate                        # gate on :8090 with gating bypassed

curl -s localhost:8090/power | python3 -m json.tool     # signals + decision
curl -s localhost:8090/v1/chat/completions \
  -H 'content-type: application/json' \
  -d '{"messages":[{"role":"user","content":"ping"}]}'
```

Against a real signal, drop the bypass and point the gate at your exporter:

```bash
ENERGY_ENDPOINT=http://exporter:9100/energy python3 powergate/server.py
```

Without that endpoint the gate fails closed on purpose. `make doctor` tells you
what is running and what the gate would decide right now.

For a prompt from an editor, run a model server on the same port and add the
ACP bridge as a provider: [docs/models.md](docs/models.md) and
[docs/harness-acp-bridge.md](docs/harness-acp-bridge.md).

## Repository map

| Path | Purpose |
|---|---|
| `powergate/` | The gate and its policy: read the plant, decide, proxy or refuse |
| `scripts/local-llm/` | MLX model server, the ACP bridge, and a CLI for the workstation |
| `scripts/doctor.py` | `make doctor`: check the whole chain and say what is broken |
| `deploy/jetson/` | systemd units and an env template for the target host |
| `models/` | Pack layout; weights are gitignored |
| `docs/` | [Vision](docs/vision.md), [decisions](docs/decisions.md), [architecture](docs/architecture.md), [signals](docs/power-signals.md), [models](docs/models.md), [operations](docs/operations.md) |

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
