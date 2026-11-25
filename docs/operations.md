# Operations

One Jetson, two systemd units, one optional Compose file for a UI.

## Layout on the host

```text
/opt/fluxibri/
  models/bonsai-27b.gguf      # outside Git, never in the repository
  llama-server                # ternary-capable aarch64 build
  powergate/                  # this repository, powergate/
  powergate.env               # root-owned, 0600
```

## Units

`deploy/jetson/llama.service` and `deploy/jetson/powergate.service` are
templates. Install them, then:

```bash
sudo systemctl daemon-reload
sudo systemctl enable --now llama powergate
curl -s localhost:8090/healthz
curl -s localhost:8090/power | python3 -m json.tool
```

## Failure modes

| Symptom | Likely cause | Check |
|---|---|---|
| every request `503 not enough surplus` | it is dark, or thresholds are too high | `/power` shows signals and the decision |
| `503 stale power signal` | exporter down or slow | fetch `ENERGY_ENDPOINT` by hand |
| `502 upstream` | llama-server not up, wrong port, model still loading | `systemctl status llama`, `journalctl -u llama -n 50` |
| coherent request, garbage answer | the 27B was loaded by a build without ternary support | restart with the PrismML build |
| `503` although the sun shines | `battery_charge_w` eats the surplus | `/power` shows the subtraction |

## Security

Both units bind to loopback. Expose them through a reverse proxy that owns
TLS and authentication; the gate deliberately has no user model. 
`BYPASS_TOKEN` exists for operators and must be a long random value, not a
shared default.

## Upgrades

The gate is stateless: `git pull`, `systemctl restart powergate`. Model
changes mean a new file and a llama restart; there is no cache to invalidate.

## What is not automated

Model download, exporter deployment, and TLS termination. Each is one step
and they differ per household; automating them would add credentials and
failure modes this layer does not need.
