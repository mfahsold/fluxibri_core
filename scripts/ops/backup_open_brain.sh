#!/usr/bin/env bash
set -euo pipefail

BACKUP_DIR="${1:-/home/codeai/fluxibri_core/backups/open_brain}"
TS="$(date +%Y%m%d_%H%M%S)"
OUT_SQL="${BACKUP_DIR}/open_brain_${TS}.sql"
OUT_GZ="${OUT_SQL}.gz"

mkdir -p "${BACKUP_DIR}"

echo "[backup] creating dump: ${OUT_SQL}"
docker exec -i fluxibri-pgvector pg_dump -U brain_user -d open_brain > "${OUT_SQL}"

gzip -f "${OUT_SQL}"

echo "[backup] done: ${OUT_GZ}"
