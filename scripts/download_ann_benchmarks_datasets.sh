#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2025 The Fluxibri Authors
# SPDX-License-Identifier: AGPL-3.0-or-later

# Download official ANN-Benchmarks datasets for Warp-Core evaluation
# Source: https://ann-benchmarks.com/ and http://ann-benchmarks.com/
#
# Usage:
#   bash scripts/download_ann_benchmarks_datasets.sh [dataset_name]
#
# Available datasets:
#   sift        - SIFT-128-Euclidean (1M vectors, 128D) - MOST COMMON
#   glove-100   - GloVe-100-Angular (1.18M vectors, 100D)
#   glove-25    - GloVe-25-Angular (1.18M vectors, 25D)
#   glove-50    - GloVe-50-Angular (1.18M vectors, 50D)
#   glove-200   - GloVe-200-Angular (1.18M vectors, 200D)
#   nytimes     - NYTimes-256-Angular (290k vectors, 256D)
#   fashion     - Fashion-MNIST-784-Euclidean (60k vectors, 784D)
#   gist        - GIST-960-Euclidean (1M vectors, 960D)
#   all         - Download all datasets

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
DATASET_DIR="$PROJECT_ROOT/testdata/ann_benchmarks"

# Base URL for ANN-Benchmarks datasets
BASE_URL="http://ann-benchmarks.com"

# Create dataset directory
mkdir -p "$DATASET_DIR"

# Dataset information (name, URL suffix, file size, description)
declare -A DATASETS=(
    ["sift"]="sift-128-euclidean.hdf5|501MB|SIFT-128-Euclidean: 1M vectors, 128D, 10k queries"
    ["glove-100"]="glove-100-angular.hdf5|463MB|GloVe-100-Angular: 1.18M vectors, 100D, 10k queries"
    ["glove-25"]="glove-25-angular.hdf5|121MB|GloVe-25-Angular: 1.18M vectors, 25D, 10k queries"
    ["glove-50"]="glove-50-angular.hdf5|235MB|GloVe-50-Angular: 1.18M vectors, 50D, 10k queries"
    ["glove-200"]="glove-200-angular.hdf5|918MB|GloVe-200-Angular: 1.18M vectors, 200D, 10k queries"
    ["nytimes"]="nytimes-256-angular.hdf5|301MB|NYTimes-256-Angular: 290k vectors, 256D, 10k queries"
    ["fashion"]="fashion-mnist-784-euclidean.hdf5|217MB|Fashion-MNIST-784-Euclidean: 60k vectors, 784D, 10k queries"
    ["gist"]="gist-960-euclidean.hdf5|3.6GB|GIST-960-Euclidean: 1M vectors, 960D, 1k queries"
)

download_dataset() {
    local name=$1
    local info="${DATASETS[$name]}"
    
    IFS='|' read -r filename size description <<< "$info"
    local url="$BASE_URL/$filename"
    local output="$DATASET_DIR/$filename"
    
    echo "======================================================================"
    echo "Dataset: $name"
    echo "$description"
    echo "Size: $size"
    echo "======================================================================"
    
    if [ -f "$output" ]; then
        echo "✓ Dataset already exists: $output"
        echo "  To re-download, delete the file and run again."
        return 0
    fi
    
    echo "Downloading from: $url"
    echo "Saving to: $output"
    echo ""
    
    if command -v wget &> /dev/null; then
        wget --progress=bar:force:noscroll -O "$output" "$url"
    elif command -v curl &> /dev/null; then
        curl -L --progress-bar -o "$output" "$url"
    else
        echo "ERROR: Neither wget nor curl found. Please install one of them."
        return 1
    fi
    
    echo ""
    echo "✓ Downloaded successfully: $output"
    echo ""
}

show_usage() {
    echo "Usage: $0 [dataset_name]"
    echo ""
    echo "Available datasets:"
    echo ""
    for name in "${!DATASETS[@]}"; do
        info="${DATASETS[$name]}"
        IFS='|' read -r filename size description <<< "$info"
        printf "  %-12s - %s (%s)\n" "$name" "$description" "$size"
    done | sort
    echo ""
    echo "  all          - Download all datasets"
    echo ""
    echo "Examples:"
    echo "  $0 sift         # Download SIFT-128-Euclidean"
    echo "  $0 glove-100    # Download GloVe-100-Angular"
    echo "  $0 all          # Download all datasets"
    echo ""
    echo "Datasets are saved to: $DATASET_DIR"
}

# Main logic
if [ $# -eq 0 ]; then
    show_usage
    exit 1
fi

DATASET_NAME="$1"

if [ "$DATASET_NAME" == "all" ]; then
    echo "Downloading all ANN-Benchmarks datasets..."
    echo "Total estimated size: ~6.5 GB"
    echo ""
    read -p "Continue? (y/N) " -n 1 -r
    echo
    if [[ ! $REPLY =~ ^[Yy]$ ]]; then
        echo "Cancelled."
        exit 0
    fi
    
    for name in "${!DATASETS[@]}"; do
        download_dataset "$name"
    done
    
    echo ""
    echo "======================================================================"
    echo "All datasets downloaded successfully!"
    echo "======================================================================"
    echo ""
    ls -lh "$DATASET_DIR"/*.hdf5
    
elif [ -n "${DATASETS[$DATASET_NAME]:-}" ]; then
    download_dataset "$DATASET_NAME"
    
else
    echo "ERROR: Unknown dataset: $DATASET_NAME"
    echo ""
    show_usage
    exit 1
fi

echo ""
echo "Next steps:"
echo "  1. Verify dataset integrity:"
echo "     python3 -c \"import h5py; f=h5py.File('$DATASET_DIR/[file].hdf5', 'r'); print(list(f.keys()))\""
echo ""
echo "  2. Run benchmarks:"
echo "     bash scripts/run_all_official_benchmarks.sh"
echo ""
echo "  3. Implement Go HDF5 reader if needed:"
echo "     go get github.com/sbinet/go-hdf5/hdf5"
