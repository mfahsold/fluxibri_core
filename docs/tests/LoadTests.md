---
title: Load Tests with Locust
summary: Guide for running load tests against the gRPC interface using Locust.
updated: 2025-06-06
---

# Load Tests with Locust

This guide shows how to test the orchestrator's gRPC interface under load using **Locust**. The script `loadtests/locustfile.py` simulates multiple users calling `GenerateStream`.

## Preparation

Ensure the development dependencies are installed and the orchestrator is running:

```bash
poetry install --with dev
poetry run python scripts/gen_proto.py
# Required for Python load-test scripts to access the Go API.
bash scripts/run_everything.sh
```

## Start Locust


For local hardware without a large GPU it is advisable to start with few users:

```bash
poetry run locust -f loadtests/locustfile.py --headless -u 5 -r 2 -t 30s
```

This keeps CPU usage moderate while still providing initial latency values.

Increase `-u` and `-r` if needed to gradually raise the load:

```bash
poetry run locust -f loadtests/locustfile.py --headless -u 50 -r 50 -t 1m
```

If the orchestrator is reachable at a different address, set `GRPC_HOST` and `GRPC_PORT`:

```bash
GRPC_HOST=192.168.2.20 GRPC_PORT=9000 \
  poetry run locust -f loadtests/locustfile.py --headless -u 5 -r 2 -t 30s
```
After the run Locust reports the p95 latency and the test process's memory usage.

## Automated tests

The workflow `.github/workflows/nightly-loadtest.yml` starts a short test run every night and uses the same script.
