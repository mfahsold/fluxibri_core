---
title: "Phase 3 Hardening Runbook"
summary: "Load test, security smoke audit, SearXNG re-enable path, and backup/recovery for local deployment"
updated: 2026-03-05
---

# Phase 3 Hardening Runbook

This runbook operationalizes Phase 3 for local Docker Compose mode.

## 1) Load Testing (Concurrent Users)

Run concurrent inference load against LiteLLM:

```bash
/home/codeai/fluxibri_core/.venv/bin/python scripts/ops/load_test_litellm.py --concurrency 10 --requests 50
```

Target success criteria:
- Error rate: 0%
- Stable p95 latency over repeated runs
- No container restarts (`docker ps --format '{{.Names}} {{.Status}}'`)

## 2) Security Audit (Penetration Smoke)

Run security smoke checks:

```bash
/home/codeai/fluxibri_core/.venv/bin/python scripts/ops/security_audit_phase3.py
```

Checks include:
- Invalid login rejection
- Unauthenticated tools API rejection
- Secure RAG SQL-injection-style probe does not break isolation
- Alice/Bob private data boundary remains intact

## 3) SearXNG Re-enablement Path

Current status: disabled in `deploy/compose/docker-compose.yml` due validation issues.

Re-enable sequence:
1. Validate SearXNG settings file against expected schema.
2. Uncomment `searxng` service.
3. Uncomment `mcp-searxng` service.
4. Start profile and verify health:
   ```bash
   cd deploy/compose
   docker compose --profile open-brain up -d searxng mcp-searxng
   curl -fsS http://localhost:8888/health
   ```
5. Re-run `install_tools.py` if web tool config changed.

Fallback (if still failing): keep SearXNG disabled and retain org-RAG as primary path.

## 4) Backup & Recovery Procedures

Backup Open Brain database:

```bash
bash scripts/ops/backup_open_brain.sh
```

Restore from backup:

```bash
bash scripts/ops/restore_open_brain.sh /home/codeai/fluxibri_core/backups/open_brain/open_brain_<timestamp>.sql.gz
```

Post-restore verification:
- Run `tests/test_rls_deployment.py`
- Run `tests/test_phase2_tool_integration.py`

## 5) Minimal Go-Live Gate

Before production rollout, all of the following should pass:
- Phase 2 integration test suite
- Phase 3 security smoke audit
- One load test with target concurrency
- Backup + restore dry run on non-production data
