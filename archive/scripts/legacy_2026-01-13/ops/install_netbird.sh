#!/bin/bash
set -e

# Install Netbird Agent
# Usage: ./install_netbird.sh <setup-key>

SETUP_KEY=$1

if [ -z "$SETUP_KEY" ]; then
    echo "Usage: $0 <setup-key>"
    echo "Please provide a Netbird setup key."
    exit 1
fi

echo "Installing Netbird..."
curl -fsSL https://pkgs.netbird.io/install.sh | sh

echo "Connecting to Netbird..."
netbird up --setup-key "$SETUP_KEY"

echo "Netbird installed and connected!"
netbird status
