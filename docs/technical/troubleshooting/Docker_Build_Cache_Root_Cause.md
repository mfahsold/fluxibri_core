---
title: "Docker Build Cache Root Cause Analysis"
summary: "Why pinning TAG in .env.local breaks the build system"
updated: 2025-10-13
---

# Docker Build Cache Root Cause Analysis

## TL;DR - The Real Problem

**Pinning `TAG=7f4584e2` in `.env.local` is WRONG.**

When you pin a TAG:
1. You make code changes → git hash becomes `abc123de`
2. You run `./scripts/quickstart.sh --build-only` → builds image tagged `abc123de`
3. You run `docker compose up -d` → reads `TAG=7f4584e2` from `.env.local` → pulls **old** image!
4. Your new code never runs!

## How TAG Should Work

### Design Intent (from `AGENTS.md` and `prepare.sh`)

```bash
# prepare.sh lines 97-110
current_tag=$(git rev-parse --short HEAD 2>/dev/null || echo "unknown")
export TAG="$current_tag"
```

**Intent**: TAG should **automatically track the current git commit**. Every time you:
- Make code changes → git commit → git hash changes → TAG changes → new image built → Compose uses new image

### Why `.env.local` Breaks This

Docker Compose loads environment variables in this order:
1. Shell environment
2. `.env.local` (highest priority for file-based config)
3. `.env`
4. Compose file defaults

When `TAG=7f4584e2` exists in `.env.local`:
- `prepare.sh` sets `export TAG=abc123de` → **ignored** by Compose (shell env doesn't persist)
- Compose reads `.env.local` → sees `TAG=7f4584e2` → uses old image
- New code never loads!

## The Correct Workflow

### Option 1: Dynamic TAG (Recommended)

**Never pin TAG in `.env` or `.env.local`**. Let the build system manage it:

```bash
# .env.local should NOT contain TAG
# Remove this line:
# TAG=7f4584e2

# Let prepare.sh handle it dynamically via shell export
```

**Build and run:**
```bash
# 1. Build (sets TAG to current git hash)
./scripts/quickstart.sh --build-only

# 2. Run with TAG from build
TAG=$(git rev-parse --short HEAD) docker compose up -d
```

### Option 2: Explicit TAG Management (For CI/CD)

Only set TAG explicitly for deployments:

```bash
# Build with explicit tag
TAG=v1.2.3 docker buildx bake orchestrator --push

# Deploy with same tag
TAG=v1.2.3 docker compose up -d orchestrator
```

## Root Cause: Misunderstanding ENV Variable Precedence

### What We Thought Would Happen

```bash
# prepare.sh exports TAG
export TAG=$(git rev-parse --short HEAD)

# We thought Compose would see this
docker compose up -d  # ❌ WRONG: Shell exports don't persist to compose
```

### What Actually Happens

```bash
# prepare.sh exports TAG in its subprocess
export TAG=abc123de  # Only exists in prepare.sh's shell

# Compose reads from files, NOT from prepare.sh's shell
docker compose up -d
# Reads: .env.local → TAG=7f4584e2 (old value)
# Result: Uses old image!
```

## The Fix: Three Strategies

### Strategy A: Always Pass TAG to Compose (Simple)

```bash
# Build
./scripts/quickstart.sh --build-only

# Run with current git hash
TAG=$(git rev-parse --short HEAD) docker compose up -d
```

**Pros**: Explicit, clear, no .env.local pollution  
**Cons**: Must remember to pass TAG every time

### Strategy B: TUI Handles TAG Automatically (Current Design)

The `./fluxibri up` TUI already does this correctly:

```bash
# TUI workflow (from scripts/bootstrap/quickstart.sh)
ensure_docker_tag() {
  TAG=$(git rev-parse --short HEAD)
  export TAG  # Available to child processes
}

# Then launches compose with inherited TAG
docker compose up -d
```

**Pros**: Automatic, no manual TAG management  
**Cons**: Only works through TUI, not manual `docker compose` commands

### Strategy C: Build Script Writes TAG to Temp File (Best for Dev)

Modify `build.sh` to write TAG to a temporary override file:

```bash
# build.sh (after building)
TAG=$(git rev-parse --short HEAD)
echo "TAG=${TAG}" > .env.build.local

# .gitignore
.env.build.local

# Compose file (update)
env_file:
  - .env
  - .env.local
  - .env.build.local  # Build system writes this
```

**Pros**: Automatic, works with manual `docker compose`, persists across sessions  
**Cons**: Requires Compose file changes

## Immediate Fix

Remove TAG from `.env.local`:

```bash
cd /home/matthias/fluxibri_core

# Backup current .env.local
cp .env.local .env.local.bak

# Remove TAG line
sed -i '/^TAG=/d' .env.local

# Verify
grep TAG .env.local  # Should be empty
```

Then use the TUI or pass TAG explicitly:

```bash
# Option 1: Use TUI (handles TAG automatically)
./fluxibri up

# Option 2: Pass TAG manually
TAG=$(git rev-parse --short HEAD) docker compose -f deploy/compose/simple-compose.yml up -d
```

## Why deploy_service.sh Was Wrong

The `deploy_service.sh` script I created writes TAG to `.env.local`:

```bash
# BAD: This breaks subsequent builds!
echo "TAG=${TAG}" >> .env.local
```

This creates a chicken-and-egg problem:
1. Deploy script writes `TAG=abc123de` to `.env.local`
2. You make more code changes → git hash becomes `xyz456fg`
3. Build creates image `xyz456fg`
4. Compose reads `.env.local` → still sees `TAG=abc123de` → uses old image!

**Fix**: Remove the `.env.local` write from `deploy_service.sh`.

## Best Practice Going Forward

**NEVER pin TAG in `.env` or `.env.local` for development.**

Only pin TAG for:
- Production deployments (`TAG=v1.2.3`)
- CI/CD pipelines (`TAG=$CI_COMMIT_SHA`)
- Rollback scenarios (`TAG=known-good-commit`)

For development, always use:
```bash
TAG=$(git rev-parse --short HEAD)
```

And pass it explicitly or use the TUI which handles it automatically.

## Testing the Fix

After removing TAG from `.env.local`:

```bash
# 1. Make a code change
echo "// test" >> pkg/orchestrator/query_complexity.go

# 2. Commit it
git add pkg/orchestrator/query_complexity.go
git commit -m "test: verify TAG tracking"

# 3. Build (creates image with NEW git hash)
./scripts/quickstart.sh --build-only

# 4. Check current git hash
git rev-parse --short HEAD
# Output: e.g., abc123de

# 5. Run with current hash
TAG=$(git rev-parse --short HEAD) docker compose up -d orchestrator

# 6. Verify container uses NEW image
docker inspect compose-orchestrator-1 --format '{{.Config.Image}}'
# Should show: localhost:5000/fluxibri-orchestrator:abc123de (NEW hash!)
```

If the container shows the NEW hash → ✅ Fixed!  
If it shows an OLD hash → ❌ TAG still pinned somewhere

## References

- `scripts/quickstart/prepare.sh`: Auto-sets TAG from git hash
- `docker-bake.hcl`: Uses TAG variable for image tags
- `AGENTS.md`: Documents TAG=latest is forbidden
- `CHANGELOG_docker_tagging_fix.md`: Original TAG fix documentation
