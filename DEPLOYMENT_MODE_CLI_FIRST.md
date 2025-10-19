---
title: "Deployment Mode - CLI-First Development Workflow"
summary: "Establishing KISS principle for development: build CLI completely before adding TUI"
updated: 2025-10-19
---

# Deployment Mode - CLI-First Development Workflow

## Executive Summary

**Problem**: TUI abstraction was masking critical debugging information during active development, hiding exact error messages, exit codes, and Docker logs behind an abstraction layer.

**Example Failure**:
- TUI showed: `✖ Start Stack (37s) — exit status 1`
- Real issue (hidden): `Error: manifest for localhost:5000/fluxibri-embed_server:latest not found`

**Solution**: Established "CLI-First, TUI-Last" development workflow following KISS principle.

**Philosophy**: "Build the CLI first completely and resiliently, then add the TUI at the last step."

## What Changed

### Documentation Updates

1. **AGENTS.md** - Added "Deployment Mode" section (70 lines)
   - Why CLI-first approach during development
   - When to use TUI vs when to avoid it
   - Deployment mode command examples
   - Benefits: transparency, debuggability, scriptability

2. **CHANGELOG.md** - Added CLI-FIRST-TUI-LAST entry
   - Problem statement with concrete example
   - Solution summary
   - Benefits breakdown
   - Command examples
   - Reference to separation of concerns doc

3. **docs/general/backlog.md** - Added TUI-14 task
   - Status: ✅ DOCUMENTED (2025-10-19)
   - Complete problem/solution/benefits documentation
   - Impact statement

## When to Use Each Approach

### ✅ Use TUI When:
- **After CLI is 100% stable** (all tests passing, no startup failures)
- **Production/staging environments** (established reliability)
- **Stakeholder demos** (polished UX)
- **End-user installations** (guided setup experience)

### ❌ Avoid TUI When:
- **Active development** (need direct error messages)
- **Debugging failures** (TUI masks underlying issues)
- **Integration testing** (need scriptable commands)
- **CI/CD pipelines** (automated workflows)
- **Troubleshooting builds** (need exact build output)

## Deployment Mode Workflow

### Standard Development Flow (CLI-First)

```bash
# 1. Build everything
./scripts/quickstart.sh --force-build --prebuild-all

# 2. Verify images built and pushed to registry
docker images | grep fluxibri
curl -s http://localhost:5000/v2/_catalog | jq '.repositories[]' | grep fluxibri

# 3. Deploy stack directly (skip TUI)
docker compose -f deploy/compose/docker-compose.yml up -d

# 4. Check service status
docker compose -f deploy/compose/docker-compose.yml ps

# 5. Monitor logs (see errors immediately)
docker compose -f deploy/compose/docker-compose.yml logs -f orchestrator
docker compose -f deploy/compose/docker-compose.yml logs --tail=50

# 6. Test inference directly
./fluxibri ask "test query"

# 7. Debug specific service
docker logs compose-orchestrator-1 --tail=100 -f

# 8. Teardown
docker compose -f deploy/compose/docker-compose.yml down
```

### Quick Iteration Flow (for code changes)

```bash
# After making code changes:

# 1. Rebuild only what changed (smart incremental build)
./scripts/quickstart.sh

# 2. Restart affected services
docker compose -f deploy/compose/docker-compose.yml restart orchestrator

# 3. Watch logs for errors
docker compose -f deploy/compose/docker-compose.yml logs -f orchestrator

# 4. Test change
./fluxibri ask "test that the change works"
```

## Benefits

### ✅ Transparent Error Messages
- See exact exit codes immediately
- Full stack traces visible
- No abstraction layer hiding details
- Can copy/paste error messages directly

### ✅ Direct Debugging Access
- `docker logs <service>` shows everything
- `docker compose ps` shows real status
- Raw output from commands
- Can inspect containers directly

### ✅ Scriptable/Automatable
- Works in CI/CD pipelines
- No TTY requirements
- Can be automated in scripts
- Reproducible commands

### ✅ Faster Iteration
- No TUI startup overhead
- Direct feedback loops
- Can run commands in parallel
- Easier to script common workflows

## Common TUI Failure Pattern

This is the exact failure we experienced that triggered this change:

**What TUI Showed**:
```
✖ Start Stack (37s) — exit status 1
✖ Self-Check (36s) — exit status 1
```

**What Was Actually Wrong** (hidden by TUI):
```bash
Error response from daemon: manifest for localhost:5000/fluxibri-embed_server:latest not found: manifest unknown: manifest unknown
```

The TUI abstraction **masked the specific image name** (`embed_server`) that was missing. Direct CLI would have shown this immediately, saving debugging time.

## Root Cause Analysis

### Why Images Were Missing

1. **Quickstart ran** successfully but didn't create `:latest` tags
2. **Docker-compose looked for** `localhost:5000/fluxibri-embed_server:latest`
3. **Registry had** `localhost:5000/fluxibri-embed_server:f4cec0ff7` (git hash tag)
4. **No `:latest` tag** was present in registry

### Fix Applied

```bash
# Manually tagged and pushed latest
docker tag localhost:5000/fluxibri-embed_server:5a1e87109 localhost:5000/fluxibri-embed_server:latest
docker push localhost:5000/fluxibri-embed_server:latest
```

This is a band-aid. The real fix is ensuring quickstart always creates `:latest` tags OR docker-compose uses git hash tags.

## Integration with Existing Docs

### Related Documentation
- `AGENTS.md` - Canonical deployment mode workflow (Section: "Deployment Mode - CLI-First Development")
- `docs/how-to/deploy/quickstart_vs_up.md` - Separation of concerns (installer vs runtime CLI vs TUI)
- `CHANGELOG.md` - CLI-FIRST-TUI-LAST entry with full context

### References
- **Commit**: eddc35430 - "docs(workflow): add CLI-First deployment mode guidance (KISS principle)"
- **Backlog Task**: TUI-14 - "Establish CLI-First Development Workflow (KISS Principle)"
- **Philosophy**: KISS (Keep It Simple, Stupid) - complexity should be added incrementally, not upfront

## Next Actions

### Immediate (Completed ✅)
- [x] Document deployment mode workflow in AGENTS.md
- [x] Add CHANGELOG.md entry
- [x] Add backlog task TUI-14
- [x] Create this summary document

### Short-Term (Next Steps)
- [ ] Fix quickstart to always create `:latest` tags
- [ ] Add `TAG` validation to quickstart
- [ ] Consider adding `DEPLOYMENT_MODE` env var to skip TUI
- [ ] Update README.md with deployment mode quick start
- [ ] Add CI check that validates CLI works without TUI

### Long-Term (Future)
- [ ] Add `fluxibri deploy` command that wraps deployment mode workflow
- [ ] Create deployment mode helper script (`scripts/deploy.sh`)
- [ ] Add deployment mode documentation to contributor guide
- [ ] Consider moving TUI to separate optional package

## Lessons Learned

### ✅ What Worked
- **KISS principle**: Questioning complexity early prevents technical debt
- **User feedback**: "TUI didn't come up as expected" led to architectural discussion
- **Honest assessment**: Recognizing TUI was premature optimization
- **Documentation-first**: Writing down the workflow clarified thinking

### ❌ What Didn't Work
- **TUI-first approach**: Added abstraction before core stability
- **Implicit assumptions**: Assumed TUI would "just work" without CLI foundation
- **Hidden errors**: Abstraction masked critical debugging information

### 🎯 Takeaways
1. **Build core functionality first**, polish UX later
2. **Transparency is more important than polish** during development
3. **Document workflows** before building automation
4. **KISS principle applies to developer UX** too, not just code

## Conclusion

The CLI-First development workflow ensures developers have **full visibility** into what's happening during active development. The TUI is still valuable for production deployments and demos, but **should not be used** during debugging or integration testing phases.

This aligns with the KISS principle: start simple (direct CLI commands), prove it works, **then** add abstraction layers (TUI) once the foundation is solid.

**Status**: ✅ DOCUMENTED - Ready for implementation and testing

**Impact**: Developers can now iterate faster with transparent error messages and direct debugging access.

**Next**: Complete event-based timeout integration testing using deployment mode workflow (direct CLI commands).
