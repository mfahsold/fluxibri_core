---
title: Manual Smoke Tests
summary: Quick commands to verify basic functions.

updated: 2025-07-24

---

*A hummingbird flutters to verify the basics.*
# Manual Smoke Tests

These smoke tests assume that the setup from the [Quickstart section](../../README.md#quickstart) or
[CLI Quickstart](CLI_Quickstart.md) completed successfully. Start the local
services before running these checks.
The required environment variables are listed in [Environment.md](Environment.md).
You can run the sequence below manually or execute `scripts/run_smoke_tests.sh` to automate it. The script already prints each command. A convenient Makefile target wraps the script:

```bash
make smoke
```


`make smoke` stops immediately when any step returns a non-zero status. As described in [Smoke Test Variables](Environment.md#smoke-test-variables), set `RUN_SMOKE_TESTS=1` before `devstack` to run the same checks automatically. The steps verify the most important components without running the full test suite.

These checks run entirely on the host. No container images are needed because `fluxibri devstack` launches the services directly.
It stops with an error when either command is missing.

```bash
# 1. Prepare environment
# No Python setup required

# 2. Start services with the helper script
fluxibri devstack

# Use `fluxibri up` next time when the images are already built

# confirm docs_index.json exists
ls -l docs_index.json

# check the retriever log or start the service
if [ -f logs/fluxi.log ]; then
  tail logs/fluxi.log
else
  PROM_PORT=8100 go run ./cmd/retriever
fi

# 3. Verify Redis setup
scripts/check_rs_index.sh
# The script prints "emb_idx ready" when the RediSearch index exists.

# 4. Check gRPC health (install grpcurl via brew or apt)
grpcurl -plaintext localhost:9000 grpc.health.v1.Health/Check
# The reply should report a SERVING status when Redis is reachable.

# 5. Quick prompt test
go run ./cmd/fluxibri prompt "Hallo Welt"

# 6. Individual worker
go run ./cmd/worker_small

# 7. Context Builder
# run context builder once to populate the index
go run ./cmd/context_builder

# 8. Energy manager
go run ./cmd/energy_manager

# 9. Prometheus exporter
curl -s http://localhost:8000/metrics
# 10. Chaos Monkey (optional)
cp infra/chaos-monkey.* /etc/systemd/system/
systemctl daemon-reload
systemctl enable --now chaos-monkey.timer
# Use the cron file on systems without systemd
# or add infra/chaos-monkey.cron to /etc/cron.d/
# The timer and cron entry run `/opt/fluxibri/scripts/chaos_monkey.sh`.
```


## Expected Output
The script prints a short "SERVING" line when gRPC health checks pass and ends without errors.
Logs from `fluxibri devstack` land in `logs/fluxi.log` for later review.

## Troubleshooting
If the smoke tests fail:
1. Check `logs/fluxi.log` for startup errors.
2. Verify Redis is running with `docker ps`.
3. Run `scripts/run_smoke_tests.sh --verbose` to see each command.
