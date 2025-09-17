#!/usr/bin/env bash
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
source "$script_dir/../lib/common.sh"

cd "$(flux_repo_root)"

DATA_DIR="${1:-tests/data}"
flux_ensure_dir "$DATA_DIR"

urls=(
  "https://storage.googleapis.com/ai2-mosaic/public/hotpotqa/train.json"
  "https://storage.googleapis.com/natural_questions/v1.0/train/nq-train.tfrecords-00000-of-00001"
)

flux_require_command curl

for url in "${urls[@]}"; do
  fname=$(basename "$url")
  dest="$DATA_DIR/$fname"
  if [[ ! -f $dest ]]; then
    flux_log_info "Downloading $fname"
    curl -L "$url" -o "$dest"
  else
    flux_log_info "$fname already present"
  fi
done

flux_log_success "Datasets stored in $DATA_DIR"
