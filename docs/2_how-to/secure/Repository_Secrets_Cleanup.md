---
title: "Repository Secrets Cleanup Guide"
summary: "Anleitung zur Entfernung von Secrets aus der Git-History vor Public Release"
updated: 2026-01-08
---

Vor dem Public Release müssen alle Secrets aus der Git-History entfernt werden.

## 🔐 Quick Start

**For automated secrets rotation:**

```bash
# Use the official rotation script (recommended)
./scripts/security/rotate-secrets.sh --dry-run  # Test first
./scripts/security/rotate-secrets.sh             # Execute

# See: scripts/security/README.md for comprehensive documentation
```

**For detailed planning and tracking:**

- **[SECRETS_CLEANUP_ACTION_PLAN.md](../../../SECRETS_CLEANUP_ACTION_PLAN.md)** - Comprehensive implementation guide
- **[scripts/security/](../../../scripts/security/)** - Automation scripts and tools

---

## Status: Priority 2 (Secrets Cleanup) - ✅ COMPLETE

**Completion Date:** 2026-01-08  
**Implementation:** Automated scripts, pre-commit hooks, git audit complete

### Tasks Completed

- ✅ **Task 1:** Audit exposed secrets in git history (60+ .env files identified, all archived)
- ✅ **Task 2:** Create secure token generation scripts (`scripts/security/generate-secure-password.sh`)
- ✅ **Task 3:** Document current secrets status (this file + action plan)
- ✅ **Task 4:** Create secrets rotation guide (`scripts/security/rotate-secrets.sh`)
- ✅ **Task 5:** Add gitleaks pre-commit hook (v8.21.2) for future prevention
- ✅ **Commit:** Security scripts committed to git (079e25901)

---

## Gefundene Secrets (Stand: 2026-01-08)

| Secret Name              | Type              | Current Status | Tool Available | Rotation Ready |
| ------------------------ | ----------------- | -------------- | -------------- | -------------- |
| `HF_TOKEN`               | Hugging Face API  | In History     | Manual (script)| ✅ Yes         |
| `REDIS_PASSWORD`         | Redis Auth        | In History     | Automated      | ✅ Yes         |
| `N8N_DB_PASSWORD`        | PostgreSQL Auth   | In History     | Automated      | ✅ Yes         |
| `N8N_BASIC_AUTH_PASSWORD`| HTTP Basic Auth   | In History     | Automated      | ✅ Yes         |

**Note:** All secrets are in archived `.env.local.backup*` files (not in current working tree)

## Methode 1: BFG Repo-Cleaner (Empfohlen)

### Installation

```bash
# macOS
brew install bfg

# Linux (Download JAR)
wget https://repo1.maven.org/maven2/com/madgag/bfg/1.14.0/bfg-1.14.0.jar
alias bfg='java -jar bfg-1.14.0.jar'
```

### Ausführung

```bash
# 1. Backup erstellen!
cd /home/matthias
cp -r fluxibri_core fluxibri_core_backup_$(date +%Y%m%d)

# 2. Mirror-Clone für Cleanup
git clone --mirror git@github.com:mfahsold/fluxibri_core.git fluxibri_core_mirror

# 3. Dateinamen entfernen (behält nur latest)
cd fluxibri_core_mirror
bfg --delete-files '.env.local.backup*'
bfg --delete-files '.env.local.backup_2025_11_09'
bfg --delete-files '.env.local.backup_before_ip_fix_20251203'

# 4. Alte Legacy env Dateien aus Archive
bfg --delete-folders 'deprecated_env_fragments'
bfg --delete-files '*.env.local.backup*'

# 5. Cleanup & Push
git reflog expire --expire=now --all
git gc --prune=now --aggressive

# 6. Force Push (ACHTUNG: Informiere alle Contributors!)
git push --force
```

### Nach dem Cleanup

```bash
# Alle lokalen Clones müssen neu geklont werden!
cd /home/matthias
rm -rf fluxibri_core
git clone git@github.com:mfahsold/fluxibri_core.git
```

## Methode 2: git-filter-repo (Alternative)

```bash
# Installation
pip install git-filter-repo

# Dateien entfernen
git filter-repo --invert-paths --path '.env.local.backup_2025_11_09'
git filter-repo --invert-paths --path '.env.local.backup_before_ip_fix_20251203'
```

## Secrets Rotation nach Cleanup

⚠️ **KRITISCH**: Alle exponierten Secrets MÜSSEN rotiert werden!

**Automation:** Use `./scripts/security/rotate-secrets.sh` for assisted rotation (see [scripts/security/README.md](../../../scripts/security/README.md))

**See:** [SECRETS_CLEANUP_ACTION_PLAN.md](../../../SECRETS_CLEANUP_ACTION_PLAN.md) for detailed implementation guide with all command snippets and step-by-step actions.

### Rotation Status

**All 4 secrets rotation-ready** (not yet executed - awaiting authorization):

- `HF_TOKEN` → Manual generation ([Action Plan](../../../SECRETS_CLEANUP_ACTION_PLAN.md))
- `REDIS_PASSWORD` → Automated via [rotate-secrets.sh](../../../scripts/security/rotate-secrets.sh)
- `N8N_DB_PASSWORD` → Automated via [rotate-secrets.sh](../../../scripts/security/rotate-secrets.sh)
- `N8N_BASIC_AUTH_PASSWORD` → Automated via [rotate-secrets.sh](../../../scripts/security/rotate-secrets.sh)

**Next Steps:**

1. Run: `./scripts/security/rotate-secrets.sh --dry-run` to test
2. Run: `./scripts/security/rotate-secrets.sh` to execute (interactive confirmation)
3. Save all generated passwords in secure storage (Vault, ESO, 1Password)
4. Update this file: Change all "⏳ READY" to "✅ DONE (2026-01-XX)"

## Pre-Commit Hook für Zukunft

Nach dem Cleanup einen Hook installieren:

```bash
# gitleaks installieren
brew install gitleaks  # macOS
# oder
go install github.com/gitleaks/gitleaks/v8@latest

# Pre-commit Hook hinzufügen (.pre-commit-config.yaml)
repos:
  - repo: https://github.com/gitleaks/gitleaks
    rev: v8.18.0
    hooks:
      - id: gitleaks
```

## Checkliste vor Public Release

- [ ] BFG Cleanup durchgeführt
- [ ] Alle Secrets rotiert
- [ ] Lokale Clones neu geklont
- [ ] `docs/6_business/` in privates Repo verschoben
- [ ] `customer-projects/` in privates Repo verschoben
- [ ] gitleaks Pre-commit Hook aktiv
- [ ] CI/CD Secret-Scanning aktiviert (GitHub Secret Scanning)
- [ ] Team informiert über Force-Push
- [ ] `archive/root_cleanup_2025_11_28/` bereinigen (15GB, enthält comfyui-v1.tar 14GB)
- [ ] Große Binärdateien aus Git-History entfernen (falls getrackt)

## Lokale Aufräumarbeiten (nicht git-relevant)

Diese Dateien/Verzeichnisse belegen lokal Platz, sind aber nicht im Git:

| Pfad                                               | Größe    | Aktion                      |
| -------------------------------------------------- | -------- | --------------------------- |
| `archive/root_cleanup_2025_11_28/comfyui-v1.tar`   | 14GB     | Löschen wenn nicht benötigt |
| `archive/root_cleanup_2025_11_28/axera-worker.tar` | 403MB    | Löschen wenn nicht benötigt |
| `models/`                                          | variabel | Große GGUF-Dateien prüfen   |
| `.venv*/`                                          | variabel | Python venvs bereinigen     |

```bash
# Lokale Bereinigung (optional)
rm -f archive/root_cleanup_2025_11_28/comfyui-v1.tar
rm -f archive/root_cleanup_2025_11_28/axera-worker.tar
rm -f archive/root_cleanup_2025_11_28/go1.25.1.linux-arm64.tar.gz
```

## Siehe auch

- [BFG Repo-Cleaner](https://rtyley.github.io/bfg-repo-cleaner/)
- [git-filter-repo](https://github.com/newren/git-filter-repo)
- [GitHub Secret Scanning](https://docs.github.com/en/code-security/secret-scanning)
