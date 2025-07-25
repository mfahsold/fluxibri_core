#!/usr/bin/env bash
set -euo pipefail

# Fetch small subsets of HotpotQA and NaturalQuestions for local benchmarks.
DATA_DIR="${1:-tests/data}"
mkdir -p "$DATA_DIR"

hotpot_url="https://storage.googleapis.com/ai2-mosaic/public/hotpotqa/train.json"
nq_url="https://storage.googleapis.com/natural_questions/v1.0/train/nq-train.tfrecords-00000-of-00001"

for url in "$hotpot_url" "$nq_url"; do
    fname=$(basename "$url")
    if [ ! -f "$DATA_DIR/$fname" ]; then
        curl -L "$url" -o "$DATA_DIR/$fname"
    fi
done

echo "Datasets stored in $DATA_DIR"
