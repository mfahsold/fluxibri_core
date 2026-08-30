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
LITELLM_REL='deploy/compose/litellm-config.yaml'
INVENTORY_REL='docs/3_reference/Local_Runtime_Consolidation_Inventory.md'
LIVE_SETUP_REL='docs/5_development/Development_Environment_Setup.md'
ARCHIVED_SETUP_REL='docs/7_archive/2026-08-28-Development_Environment_Setup.md'
COMPOSE_FILE="$REPO_ROOT/$COMPOSE_REL"
LITELLM_FILE="$REPO_ROOT/$LITELLM_REL"
INVENTORY_FILE="$REPO_ROOT/$INVENTORY_REL"

[[ -f "$COMPOSE_FILE" ]] || {
    printf 'ERROR: missing exact Compose manifest: %s\n' "$COMPOSE_REL" >&2
    exit 2
}
[[ -f "$LITELLM_FILE" ]] || {
    printf 'ERROR: missing LiteLLM route configuration: %s\n' "$LITELLM_REL" >&2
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
    if [[ -e "$REPO_ROOT/$legacy_path" || -L "$REPO_ROOT/$legacy_path" ]]; then
        record_pending "$legacy_path still exists"
    fi
    if rg -q -F -- "${legacy_path##*/}" "${COMPOSE_MANIFESTS[@]}"; then
        record_pending "$legacy_path is referenced by a Compose manifest"
    fi
done

if [[ -e "$REPO_ROOT/$LIVE_SETUP_REL" || -L "$REPO_ROOT/$LIVE_SETUP_REL" ]]; then
    record_pending "$LIVE_SETUP_REL still exists"
fi
if [[ ! -f "$REPO_ROOT/$ARCHIVED_SETUP_REL" ]]; then
    record_pending "missing $ARCHIVED_SETUP_REL"
fi

# The compatibility file intentionally exposes four llama-backed aliases. An
# alias migration must update this contract together with its application smokes.
EXPECTED_LITELLM_ALIAS_ROUTES=4
ACTIVE_LITELLM_ROUTE_COUNT=$(awk '
    /^[[:space:]]+api_base:[[:space:]]+http:\/\/llama-box:8080\/v1[[:space:]]*$/ {
        count++
    }
    END { print count + 0 }
' "$LITELLM_FILE")
if [[ $ACTIVE_LITELLM_ROUTE_COUNT -ne $EXPECTED_LITELLM_ALIAS_ROUTES ]]; then
    record_pending "$LITELLM_REL must contain exactly $EXPECTED_LITELLM_ALIAS_ROUTES active api_base routes to http://llama-box:8080/v1 (found $ACTIVE_LITELLM_ROUTE_COUNT)"
fi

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

for legacy_path in \
    deploy/compose/entrypoint-openwebui.sh \
    deploy/compose/init-models.py
do
    if rg -q -F -- "${legacy_path##*/}" <<< "$RESOLVED_COMPOSE"; then
        record_pending "resolved Compose references $legacy_path"
    fi
done

if rg -q -x -- 'n8n-data' <<< "$VOLUMES_OUTPUT"; then
    record_pending 'resolved Compose contains n8n-data'
fi

RAW_LLAMA_BINDING='      - "127.0.0.1:${LEGACY_LLAMA_BOX_PORT:-18080}:8080"'
RAW_LLAMA_BINDING_COUNT=$(awk -v expected="$RAW_LLAMA_BINDING" '
    $0 == expected { count++ }
    END { print count + 0 }
' "$COMPOSE_FILE")
if [[ $RAW_LLAMA_BINDING_COUNT -ne 1 ]]; then
    record_pending 'llama-box raw binding must be exactly 127.0.0.1:${LEGACY_LLAMA_BOX_PORT:-18080}:8080'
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
REMOVED_STATUS_COUNT=$(awk '
    $0 == "- status: removed" { count++ }
    END { print count + 0 }
' "$INVENTORY_FILE")
if [[ $REMOVED_STATUS_COUNT -ne 3 ]]; then
    record_pending 'inventory missing completed removal status'
fi
ARCHIVED_STATUS_COUNT=$(awk '
    $0 == "- status: archived" { count++ }
    END { print count + 0 }
' "$INVENTORY_FILE")
if [[ $ARCHIVED_STATUS_COUNT -ne 1 ]]; then
    record_pending 'inventory missing completed archive status'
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
