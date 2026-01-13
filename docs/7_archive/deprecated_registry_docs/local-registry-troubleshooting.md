# Local registry: troubleshooting & recommendations

This note collects practical findings and small remediation steps observed during an attempt to build and push a multi-arch image for the `montage-ai` project.

Summary of the problem
- From a development/CI host we observed:
  - ICMP (ping) to the registry host `192.168.1.12` succeeds (low latency, ~2ms).
  - TCP to port **5000** is *refused* (`nc: connect ... port 5000 ... Connection refused`).
  - TCP to port **30500** times out (no response).
  - `curl http://192.168.1.12:5000/v2/` and `curl https://192.168.1.12:5000/v2/` failed to connect.

What we tried
- Local network checks: `ping`, `nc -zv HOST PORT`, `curl -v HOST:PORT/v2/`.
- In the `montage-ai` repo we added a small helper `scripts/registry_check.sh` and a `make registry-check` target to encapsulate these checks.
- We opened a registry availability issue (initially: `mfahsold/fluxibri_core#3279`) that documented the failure and suggested checks.

Practical recommendations
- On registry host:
  - Verify the registry process is running (docker container or systemd service). Example: `docker ps | grep registry` or `sudo ss -ltnp | grep :5000`.
  - Confirm whether the registry serves HTTP or HTTPS and ensure TLS certs are present when HTTPS is used.
  - Run `curl -v http://127.0.0.1:5000/v2/` locally on the registry host to narrow network vs. service issues.
- Network & firewall:
  - Check host firewall and any network rules (NAT, ACLs) between builder/CI hosts and the registry host.
  - If the registry should be reachable over a non-standard port (e.g., 30500), document that port and ensure firewall rules allow it.
- Reliability & observability:
  - Add a simple liveness/readiness probe to the registry service so failures surface quickly.
  - Consider adding a small healthcheck endpoint that returns registry process / storage status.
- Automation:
  - Add a scheduled job (cron or CI scheduled workflow) that runs `make registry-check` from a builder/CI runner and notifies on failure.

Links & references
- Montage AI helper scripts/docs used:
  - `montage-ai/scripts/registry_check.sh` (simple check script)
  - `montage-ai/docs/REGISTRY_TROUBLESHOOTING.md` (quick how-to)
  - `montage-ai/scripts/cleanup.sh` and `montage-ai/docs/CLEANUP.md` (cleanup policies used during forensics)
  - `montage-ai` branch with the changes: https://github.com/mfahsold/montage-ai/tree/cleanup/add-cleanup-scripts

If you'd like, I can also add a small K8s readiness probe example and a short healthcheck script for the registry service in this repo (PR) — say the word and I'll extend this PR with a `deploy/k3s/registry-health.yaml` example.
