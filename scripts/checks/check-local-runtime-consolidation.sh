#!/usr/bin/env bash
set -euo pipefail

IFS=$'\n\t'
LC_ALL=C
export LC_ALL

SCRIPT_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
DEFAULT_REPO_ROOT=$(cd "$SCRIPT_DIR/../.." && pwd)

usage() {
    cat <<'USAGE'
Usage: check-local-runtime-consolidation.sh [--root REPOSITORY]

Checks the repository-only local runtime consolidation contract. --root is an
explicit test-fixture override; it must name an existing repository directory.
The command never reads ambient configuration or changes repository/runtime state.
USAGE
}

case $# in
    0)
        REPO_ROOT=$DEFAULT_REPO_ROOT
        ;;
    1)
        if [[ $1 == '--help' || $1 == '-h' ]]; then
            usage
            exit 0
        fi
        printf 'ERROR: unknown argument: %s\n' "$1" >&2
        usage >&2
        exit 2
        ;;
    2)
        if [[ $1 != '--root' ]]; then
            printf 'ERROR: expected --root REPOSITORY\n' >&2
            usage >&2
            exit 2
        fi
        REPO_ROOT=$2
        ;;
    *)
        usage >&2
        exit 2
        ;;
esac

[[ -d "$REPO_ROOT" ]] || {
    printf 'ERROR: repository root is not a directory: %s\n' "$REPO_ROOT" >&2
    exit 2
}
REPO_ROOT=$(realpath -e -- "$REPO_ROOT")

for dependency in rg docker awk find sort env; do
    command -v "$dependency" >/dev/null 2>&1 || {
        printf 'ERROR: required command not found: %s\n' "$dependency" >&2
        exit 2
    }
done
DOCKER_BIN=$(command -v docker)
DETERMINISTIC_COMPOSE_PATH='/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin'

COMPOSE_REL='deploy/compose/docker-compose.yml'
INVENTORY_REL='docs/3_reference/Local_Runtime_Consolidation_Inventory.md'
COMPOSE_FILE="$REPO_ROOT/$COMPOSE_REL"
INVENTORY_FILE="$REPO_ROOT/$INVENTORY_REL"

[[ -f "$COMPOSE_FILE" ]] || {
    printf 'ERROR: missing exact Compose manifest: %s\n' "$COMPOSE_REL" >&2
    exit 2
}
[[ -f "$INVENTORY_FILE" ]] || {
    printf 'ERROR: missing consolidation inventory: %s\n' "$INVENTORY_REL" >&2
    exit 2
}

COMPOSE_MANIFESTS=("$COMPOSE_FILE")
mapfile -t ADDITIONAL_COMPOSE_MANIFESTS < <(
    find "$REPO_ROOT/deploy/compose" \
        -maxdepth 1 \
        -type f \
        \( \
            -name 'docker-compose*.yml' -o \
            -name 'docker-compose*.yaml' -o \
            -name 'compose*.yml' -o \
            -name 'compose*.yaml' \
        \) \
        ! -path "$COMPOSE_FILE" \
        ! -name 'litellm-config.yaml' \
        ! -name 'searxng-settings.yml' \
        -print |
        sort
)
COMPOSE_MANIFESTS+=("${ADDITIONAL_COMPOSE_MANIFESTS[@]}")

PENDING=()
record_pending() {
    PENDING+=("$1")
}

for legacy_path in \
    deploy/compose/entrypoint-openwebui.sh \
    deploy/compose/init-models.py
do
    if rg -q -F -- "${legacy_path##*/}" "${COMPOSE_MANIFESTS[@]}"; then
        record_pending "$legacy_path is referenced by a Compose manifest"
    fi
done

for compose_manifest in "${COMPOSE_MANIFESTS[@]}"; do
    if rg -q -- '^[[:space:]]{2}n8n-data:[[:space:]]*$' "$compose_manifest"; then
        manifest_relative=${compose_manifest#"$REPO_ROOT"/}
        record_pending "$manifest_relative declares n8n-data"
    fi
done

COMPOSE_FILE_ARGS=()
for compose_manifest in "${COMPOSE_MANIFESTS[@]}"; do
    COMPOSE_FILE_ARGS+=(-f "$compose_manifest")
done

COMPOSE=(
    /usr/bin/env -i
    HOME=/nonexistent
    "PATH=$DETERMINISTIC_COMPOSE_PATH"
    "$DOCKER_BIN" compose
    --env-file /dev/null
    "${COMPOSE_FILE_ARGS[@]}"
)
if ! PROFILES_OUTPUT=$("${COMPOSE[@]}" config --profiles 2>/dev/null); then
    printf 'ERROR: docker compose config --profiles failed\n' >&2
    exit 2
fi

PROFILE_ARGS=()
while IFS= read -r profile; do
    [[ -n "$profile" ]] || continue
    PROFILE_ARGS+=(--profile "$profile")
done <<< "$PROFILES_OUTPUT"

if ! SERVICES_OUTPUT=$("${COMPOSE[@]}" "${PROFILE_ARGS[@]}" config --services 2>/dev/null); then
    printf 'ERROR: docker compose config --services failed\n' >&2
    exit 2
fi
if ! VOLUMES_OUTPUT=$("${COMPOSE[@]}" "${PROFILE_ARGS[@]}" config --volumes 2>/dev/null); then
    printf 'ERROR: docker compose config --volumes failed\n' >&2
    exit 2
fi
if ! RESOLVED_COMPOSE=$("${COMPOSE[@]}" "${PROFILE_ARGS[@]}" config 2>/dev/null); then
    printf 'ERROR: docker compose config failed\n' >&2
    exit 2
fi

if rg -q -x -- 'n8n-data' <<< "$VOLUMES_OUTPUT"; then
    record_pending 'resolved Compose contains n8n-data'
fi

if ! rg -q -x -- 'llama-box' <<< "$SERVICES_OUTPUT"; then
    record_pending 'resolved Compose is missing the llama-box service'
elif ! awk '
    function finish_port() {
        if (in_port) {
            port_count++
            if (host_ip == "127.0.0.1" && published == "18080" && target == "8080") {
                exact_count++
            }
        }
        in_port = 0
        host_ip = published = target = ""
    }
    $0 == "  llama-box:" {
        in_service = 1
        next
    }
    in_service && /^  [[:alnum:]_.-]+:$/ {
        finish_port()
        in_service = 0
    }
    in_service && $0 == "    ports:" {
        in_ports = 1
        next
    }
    in_service && in_ports && /^    [[:alnum:]_.-]+:/ {
        finish_port()
        in_ports = 0
    }
    in_service && in_ports && /^      - mode:/ {
        finish_port()
        in_port = 1
        next
    }
    in_service && in_ports && /host_ip:/ {
        host_ip = $0
        sub(/^.*host_ip:[[:space:]]*/, "", host_ip)
    }
    in_service && in_ports && /published:/ {
        published = $0
        sub(/^.*published:[[:space:]]*/, "", published)
        gsub(/"/, "", published)
    }
    in_service && in_ports && /target:/ {
        target = $0
        sub(/^.*target:[[:space:]]*/, "", target)
        gsub(/"/, "", target)
    }
    END {
        finish_port()
        exit !(port_count == 1 && exact_count == 1)
    }
' <<< "$RESOLVED_COMPOSE"; then
    record_pending 'llama-box host binding must be exactly 127.0.0.1:18080:8080'
fi

if ! rg -q -F -- 'replacement: native-workstation' "$INVENTORY_FILE"; then
    record_pending 'inventory missing replacement: native-workstation'
fi
if ! rg -q -F -- 'cluster-action: none' "$INVENTORY_FILE"; then
    record_pending 'inventory missing cluster-action: none'
fi

if (( ${#PENDING[@]} > 0 )); then
    for diagnostic in "${PENDING[@]}"; do
        printf 'PENDING: %s\n' "$diagnostic" >&2
    done
    printf 'FAIL: local runtime consolidation has %d pending candidate(s)\n' \
        "${#PENDING[@]}" >&2
    exit 1
fi

printf 'PASS: local runtime consolidation contract satisfied\n'
