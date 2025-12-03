#!/bin/bash
# =============================================================================
# split_private_repo.sh - Separiert Business-Docs in privates Repository
# =============================================================================
# WARNUNG: Führe zuerst BFG Cleanup durch (siehe Repository_Secrets_Cleanup.md)
# =============================================================================

set -euo pipefail

# Konfiguration
SOURCE_REPO="/home/matthias/fluxibri_core"
PRIVATE_REPO_NAME="fluxibri_business"
PRIVATE_REPO_PATH="/home/matthias/${PRIVATE_REPO_NAME}"
GITHUB_ORG="mfahsold"  # oder deine GitHub Organisation

# Zu verschiebende Verzeichnisse
PRIVATE_DIRS=(
    "docs/6_business"
    "customer-projects"
)

# Zu verschiebende Dateien (Pattern)
PRIVATE_FILES=(
    "docs/6_business/nda_*.pdf"
    "docs/6_business/nda_*.odt"
)

# Farben
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

echo -e "${YELLOW}============================================${NC}"
echo -e "${YELLOW}  Fluxibri Private Repo Split Tool${NC}"
echo -e "${YELLOW}============================================${NC}"
echo ""

# Pre-flight Checks
echo -e "${YELLOW}[1/6] Pre-flight Checks...${NC}"

if [ ! -d "$SOURCE_REPO" ]; then
    echo -e "${RED}ERROR: Source repo not found at $SOURCE_REPO${NC}"
    exit 1
fi

if [ -d "$PRIVATE_REPO_PATH" ]; then
    echo -e "${RED}ERROR: Target directory already exists: $PRIVATE_REPO_PATH${NC}"
    echo "Remove it first or choose a different name."
    exit 1
fi

echo -e "${GREEN}✓ Pre-flight checks passed${NC}"

# Privates Repo initialisieren
echo -e "${YELLOW}[2/6] Initializing private repository...${NC}"

mkdir -p "$PRIVATE_REPO_PATH"
cd "$PRIVATE_REPO_PATH"
git init

cat > README.md << 'EOF'
# Fluxibri Business (Private)

Private repository for business documents, customer projects, and confidential materials.

## Contents

- `business/` - Business documentation (strategy, finance, legal)
- `customer-projects/` - Customer-specific configurations and projects
- `legal/` - NDAs, contracts, compliance documents

## Access

This repository is private. Contact the Fluxibri team for access.

## Related

- [fluxibri_core](https://github.com/mfahsold/fluxibri_core) - Public core repository
EOF

git add README.md
git commit -m "init: Initialize private business repository"

echo -e "${GREEN}✓ Private repository initialized${NC}"

# Dateien kopieren
echo -e "${YELLOW}[3/6] Copying private content...${NC}"

cd "$SOURCE_REPO"

for dir in "${PRIVATE_DIRS[@]}"; do
    if [ -d "$dir" ]; then
        # Zielverzeichnis erstellen
        target_dir="$PRIVATE_REPO_PATH/$(basename $dir)"
        mkdir -p "$target_dir"
        
        # Inhalt kopieren (ohne .git)
        cp -r "$dir"/* "$target_dir/" 2>/dev/null || true
        
        echo "  Copied: $dir -> $target_dir"
    else
        echo -e "${YELLOW}  WARN: Directory not found: $dir${NC}"
    fi
done

echo -e "${GREEN}✓ Content copied${NC}"

# Commit im privaten Repo
echo -e "${YELLOW}[4/6] Committing to private repository...${NC}"

cd "$PRIVATE_REPO_PATH"
git add -A
git commit -m "feat: Import business documents from fluxibri_core

Imported directories:
$(printf '- %s\n' "${PRIVATE_DIRS[@]}")

This content was moved from fluxibri_core to prepare for public release."

echo -e "${GREEN}✓ Content committed${NC}"

# Anleitung für Source-Repo Cleanup
echo -e "${YELLOW}[5/6] Source Repository Cleanup Instructions${NC}"
echo ""
echo -e "${YELLOW}Run these commands to remove private content from fluxibri_core:${NC}"
echo ""
echo "  cd $SOURCE_REPO"
for dir in "${PRIVATE_DIRS[@]}"; do
    echo "  git rm -r $dir"
done
echo "  git commit -m 'chore: Move business docs to private repository'"
echo ""

# GitHub Remote Setup Anleitung
echo -e "${YELLOW}[6/6] GitHub Setup Instructions${NC}"
echo ""
echo "1. Create private repository on GitHub:"
echo "   gh repo create ${GITHUB_ORG}/${PRIVATE_REPO_NAME} --private"
echo ""
echo "2. Push to GitHub:"
echo "   cd $PRIVATE_REPO_PATH"
echo "   git remote add origin git@github.com:${GITHUB_ORG}/${PRIVATE_REPO_NAME}.git"
echo "   git push -u origin main"
echo ""
echo "3. Add symlink in fluxibri_core (optional, for local dev):"
echo "   cd $SOURCE_REPO"
echo "   ln -s $PRIVATE_REPO_PATH/business docs/6_business_link"
echo ""

echo -e "${GREEN}============================================${NC}"
echo -e "${GREEN}  Split preparation complete!${NC}"
echo -e "${GREEN}============================================${NC}"
echo ""
echo "Private repo created at: $PRIVATE_REPO_PATH"
echo ""
echo -e "${RED}NEXT STEPS:${NC}"
echo "1. Review content in $PRIVATE_REPO_PATH"
echo "2. Run BFG cleanup on fluxibri_core (see docs/2_how-to/secure/Repository_Secrets_Cleanup.md)"
echo "3. Remove private dirs from fluxibri_core (commands above)"
echo "4. Push private repo to GitHub"
echo "5. Rotate all exposed secrets!"
