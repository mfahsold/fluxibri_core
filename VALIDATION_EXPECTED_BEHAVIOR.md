---
title: "Configuration Validation: Expected Behavior"
summary: "Understanding why placeholder warnings appear even with real tokens set"
updated: 2025-10-20
---

## Expected Behavior: Placeholder Warnings

When you run `./scripts/bootstrap/quickstart.sh` with a real HF token already set, you may see:

```
⚠️  Placeholder value: HF_TOKEN=hf_your_token_here
⚠️  HF_TOKEN is not set or is a placeholder
```

**This is correct and expected!** Here's why:

### Configuration Hierarchy

Fluxibri uses a **three-tier configuration system**:

```
Priority (Highest → Lowest):
1. .env.local (YOUR machine - gitignored, personal secrets) ← YOUR TOKEN IS HERE ✅
2. .env (Team defaults - tracked in git)                    ← PLACEHOLDER
3. Code defaults (Fallback in Go code)
```

### What's Happening

**Scenario**: You have `HF_TOKEN=hf_abc123xyz` in `.env.local`

1. ✅ **Validation runs**: Checks `.env` file (not `.env.local`)
2. ⚠️ **Finds placeholder**: `.env` still has `HF_TOKEN=hf_your_token_here` (team default)
3. ⚠️ **Warns you**: "This is a placeholder value"
4. ✅ **Continues anyway**: Your real token in `.env.local` takes precedence during build
5. ✅ **Build succeeds**: Uses your actual token from `.env.local`

### Why This Design?

- **`.env`** (tracked): Contains team defaults and documentation
  - Safe to commit, no secrets
  - Shows what variables exist
  - Used for new developers

- **`.env.local`** (gitignored): Your machine-specific overrides
  - Never committed to git
  - Where your real HF token goes
  - Where you configure GPU, custom models, etc.

### Confirmation

Your setup is working correctly when:

```
✅ .env file exists
✓ All 13 required variables present
✓ HF_TOKEN is not set or is a placeholder     ← Expected for .env!
✅ Model cache directory verified
✅ All required tools present
⚠️  Environment validation found issues (non-critical)
ℹ️  Run './scripts/validate_env.sh --fix' to auto-fix simple issues
✅ Preflight checks passed
✅ Build proceeding...
```

The ⚠️ is **non-blocking** (doesn't stop the build) because your actual token in `.env.local` takes precedence.

### If You Want No Warnings

You could add the real token to `.env`:

```bash
# NOT RECOMMENDED - exposes your token in git history
sed -i 's/HF_TOKEN=hf_your_token_here/HF_TOKEN=hf_your_actual_token/' .env
```

**But we don't recommend this** because:
- ❌ Token gets committed to git (security risk)
- ❌ All teammates can see your personal token
- ❌ Token shows up in `git log`

### Recommended Approach ✅

Keep using `.env.local` (which you already are!):

```bash
# ✅ SAFE & RECOMMENDED
echo 'HF_TOKEN=hf_your_actual_token' >> .env.local

# Your token is:
# - Not in git history
# - Not visible to teammates
# - Takes priority over .env
# - Validation shows a warning but build uses your real token
```

### Summary

**Your current setup is perfect!** ✅

- Token is safe in `.env.local`
- Placeholder warning is expected and non-blocking
- Build proceeds successfully using your real token
- All 13 variables validated
- Ready to proceed with `./fluxibri up`

The warning is just a gentle reminder that:
> "The `.env` has a placeholder (which is fine for the team), but make sure you have a real token in `.env.local` (which you do!)."

**No action needed!** Your setup is secure and working as designed. 🚀
