---
title: "Repository Secrets Cleanup Guide"
summary: "Anleitung zur Entfernung von Secrets aus der Git-History vor Public Release"
updated: 2025-12-03
---

Vor dem Public Release müssen alle Secrets aus der Git-History entfernt werden.

## Gefundene Secrets (Stand: 2025-12-03)

| Datei                               | Secret-Typen                    | Status       |
| ----------------------------------- | ------------------------------- | ------------ |
| `.env.local.backup_2025_11_09`      | HF_TOKEN, REDIS_PASSWORD, N8N_* | ⚠️ In History |
| `.env.local.backup_before_ip_fix_*` | Potentiell weitere              | ⚠️ In History |
| `docs/7_archive/*/.env.*`           | Legacy Fragmente                | Prüfen       |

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

| Secret                    | Aktion                                    | Status |
| ------------------------- | ----------------------------------------- | ------ |
| `HF_TOKEN`                | Neuen Token generieren auf huggingface.co | ⏳ TODO |
| `REDIS_PASSWORD`          | Neues Passwort setzen                     | ⏳ TODO |
| `N8N_DB_PASSWORD`         | Neues Passwort in Postgres + n8n          | ⏳ TODO |
| `N8N_BASIC_AUTH_PASSWORD` | Neues Passwort setzen                     | ⏳ TODO |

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
