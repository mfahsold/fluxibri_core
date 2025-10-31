---
title: "Configuration Management - LLM Quick Reference"
summary: Concise guide for AI assistants on Fluxibri configuration reload workflow
updated: 2025-10-30
---

## Configuration Management - LLM Quick Reference

**For detailed documentation, see: `docs/how-to/operations/Configuration_Management.md`**

## TL;DR: Configuration Reload Workflow

```bash
# 1. Edit config (choose one)
vim .env         # Global defaults (git-tracked)
vim .env.local   # Local overrides (gitignored)

# 2. Reload services
./scripts/reload_config.sh [service...]

# 3. Verify
docker inspect fluxibri-<service>-1 --format='{{range .Config.Env}}{{println .}}{{end}}' | grep VAR_NAME
```

## Critical Rules

1. **ALWAYS use `./scripts/reload_config.sh`** after editing `.env` or `.env.local`
2. **NEVER use `docker compose restart`** - it doesn't reload env_file changes
3. **NEVER hardcode values** in `docker-compose.yml` that belong in `.env` (DRY violation)
4. **ALWAYS verify with `docker inspect`**, NOT `docker exec env`

## Configuration Hierarchy (Highest Priority First)

1. Process environment variables (`export VAR=value`)
2. `.env.local` (gitignored, developer-specific)
3. `config.toml` (optional structured config)
4. `.env` (git-tracked, team defaults)
5. Code defaults (`viper.SetDefault()`)

## Why `--force-recreate` is Required

Docker Compose does **NOT** automatically detect changes to `env_file` content. Environment variables are baked into container config at creation time.

**❌ Wrong** (container keeps old env vars):

```bash
docker compose restart orchestrator
```

**✅ Correct** (container recreated with new env vars):

```bash
docker compose up -d --force-recreate --no-deps orchestrator
# OR use the helper script:
./scripts/reload_config.sh orchestrator
```

## Common Mistakes

| ❌ Don't Do This | ✅ Do This Instead |
|---|---|
| `docker compose restart` after `.env` change | `./scripts/reload_config.sh` |
| `docker exec <container> env \| grep VAR` | `docker inspect <container> --format='{{range .Config.Env}}...'` |
| Hardcode in `docker-compose.yml`: `OLLAMA_MODEL: "qwen"` | Remove hardcode, add to `.env`, reload |
| Edit `.env` without reload | Edit `.env`, then `./scripts/reload_config.sh` |

## Troubleshooting Decision Tree

```text
Configuration not working?
├─ Did you reload after editing?
│  ├─ No → Run ./scripts/reload_config.sh
│  └─ Yes → Continue
├─ Is .env.local overriding .env?
│  ├─ Check: grep -r "^VAR_NAME=" .env .env.local
│  └─ Fix: Remove from .env.local or update value
├─ Is docker-compose.yml hardcoding the value?
│  ├─ Check: grep "VAR_NAME:" docker-compose.yml
│  └─ Fix: Remove hardcode, move to .env, reload
└─ Verify container config:
   docker inspect fluxibri-<service>-1 \
     --format='{{range .Config.Env}}{{println .}}{{end}}' | grep VAR_NAME
```

## Example: Change Ollama Model

```bash
# Step 1: Edit .env.local
echo 'OLLAMA_CODING_MODEL=qwen2.5-coder-cline' >> .env.local
echo 'OLLAMA_CODING_TIMEOUT=300s' >> .env.local

# Step 2: Reload
./scripts/reload_config.sh orchestrator api_server

# Step 3: Verify (should show qwen2.5-coder-cline)
docker inspect fluxibri-orchestrator-1 \
  --format='{{range .Config.Env}}{{println .}}{{end}}' | \
  grep OLLAMA_CODING_MODEL
```

## Script Internals

The `reload_config.sh` script does:

1. Load `.env.compose` for `REGISTRY` and `TAG` variables
2. Run `docker compose up -d --force-recreate --no-deps <services>`
3. Wait 5 seconds for initialization
4. Verify services are running

**Manual equivalent** (if script unavailable):

```bash
export $(grep -v '^#' deploy/compose/.env.compose | xargs)
docker compose -f deploy/compose/docker-compose.yml \
  up -d --force-recreate --no-deps orchestrator api_server
sleep 10
docker logs fluxibri-orchestrator-1 --tail=20
```

## References

- **User Documentation**: `docs/how-to/operations/Configuration_Management.md`
- **AI Agent Rules**: `AGENTS.md` (Integration Specifics section)
- **Config Pattern Guide**: `docs/technical/guides/Config_Pattern_Comparison.md`
- **Reload Script**: `scripts/reload_config.sh`
