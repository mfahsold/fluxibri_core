#!/usr/bin/env bash
# File: scripts/security/generate-secure-password.sh
# Purpose: Generate cryptographically secure passwords for Fluxibri secrets
# Usage: ./generate-secure-password.sh [length] [type]

set -euo pipefail

# Configuration
DEFAULT_LENGTH=32
DEFAULT_TYPE="base64"

# Colors for output
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

# Function: Show usage
usage() {
    cat <<EOF
Usage: $0 [OPTIONS]

Generate cryptographically secure passwords for Fluxibri secrets.

OPTIONS:
    -l, --length LENGTH    Password length (default: 32)
    -t, --type TYPE        Type: base64, hex, alnum (default: base64)
    -h, --help            Show this help message

EXAMPLES:
    # Default (32-char base64)
    $0

    # 64-char base64 (very strong)
    $0 --length 64

    # Hex-encoded (e.g., for API keys)
    $0 --type hex

    # Alphanumeric only (e.g., for basic auth)
    $0 --type alnum --length 24

OUTPUT:
    Prints password to stdout (can be captured in variable or piped)

SECURITY BEST PRACTICES:
    - Never commit generated passwords to git
    - Store in secure secrets management (Vault, ESO)
    - Use .env.local (gitignored) for local development
    - Rotate secrets quarterly or after exposure
EOF
}

# Function: Generate password
generate_password() {
    local length="$1"
    local type="$2"
    
    case "$type" in
        base64)
            # Base64-encoded random bytes (most secure, URL-safe)
            openssl rand -base64 "$length" | tr -d '\n' | cut -c1-"$length"
            ;;
        hex)
            # Hexadecimal-encoded (lowercase a-f, 0-9)
            openssl rand -hex "$((length / 2))"
            ;;
        alnum)
            # Alphanumeric only (A-Z, a-z, 0-9)
            LC_ALL=C tr -dc 'A-Za-z0-9' < /dev/urandom | head -c "$length"
            ;;
        *)
            echo "❌ Error: Unknown type '$type'" >&2
            echo "Valid types: base64, hex, alnum" >&2
            exit 1
            ;;
    esac
}

# Function: Validate password strength
validate_strength() {
    local password="$1"
    local length="${#password}"
    
    # Minimum length check
    if [[ $length -lt 16 ]]; then
        echo -e "${YELLOW}⚠️  Warning: Password length ($length) is below recommended minimum (16)${NC}" >&2
    elif [[ $length -ge 32 ]]; then
        echo -e "${GREEN}✅ Strong: Password length ($length) meets best practices${NC}" >&2
    else
        echo -e "${GREEN}✅ Adequate: Password length ($length)${NC}" >&2
    fi
}

# Parse arguments
LENGTH="$DEFAULT_LENGTH"
TYPE="$DEFAULT_TYPE"

while [[ $# -gt 0 ]]; do
    case "$1" in
        -l|--length)
            LENGTH="$2"
            shift 2
            ;;
        -t|--type)
            TYPE="$2"
            shift 2
            ;;
        -h|--help)
            usage
            exit 0
            ;;
        *)
            echo "❌ Error: Unknown option '$1'" >&2
            usage >&2
            exit 1
            ;;
    esac
done

# Validate length
if ! [[ "$LENGTH" =~ ^[0-9]+$ ]] || [[ "$LENGTH" -lt 8 ]]; then
    echo "❌ Error: Length must be a number >= 8" >&2
    exit 1
fi

# Generate password
PASSWORD=$(generate_password "$LENGTH" "$TYPE")

# Validate strength (to stderr for logging)
validate_strength "$PASSWORD"

# Output password (to stdout for capturing)
echo "$PASSWORD"
