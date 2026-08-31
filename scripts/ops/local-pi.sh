#!/usr/bin/env bash
set -euo pipefail

IFS=$'\n\t'
umask 077

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P)"
REPO_ROOT="$(cd -- "${SCRIPT_DIR}/../.." && pwd -P)"

CONFIG_HOME="${XDG_CONFIG_HOME:-${HOME}/.config}"
DATA_HOME="${XDG_DATA_HOME:-${HOME}/.local/share}"
CACHE_HOME="${XDG_CACHE_HOME:-${HOME}/.cache}"
STATE_HOME="${XDG_STATE_HOME:-${HOME}/.local/state}"

CONFIG_FILE="${CONFIG_HOME}/fluxibri/pi-agent.env"
DATA_ROOT="${DATA_HOME}/fluxibri/pi"
CACHE_ROOT="${CACHE_HOME}/fluxibri/pi"
STATE_ROOT="${STATE_HOME}/fluxibri/pi"
INVENTORY_FILE="${STATE_ROOT}/legacy-autostart.json"
LEGACY_CONTENT_ROOT="${STATE_ROOT}/legacy-content"
MANAGED_STATE_ROOT="${STATE_ROOT}/managed-files"
MANAGED_BACKUP_ROOT="${STATE_ROOT}/managed-backups"
MANAGED_ORIGIN_ROOT="${STATE_ROOT}/managed-origins"
MANAGED_LOCK_ROOT="${STATE_ROOT}/managed-locks"

LOCAL_AGENT_DIR="${HOME}/.pi/agent"
LOCAL_SETTINGS="${LOCAL_AGENT_DIR}/settings.json"
LOCAL_PROMPT="${LOCAL_AGENT_DIR}/APPEND_SYSTEM.md"
SAFE_AGENT_DIR="${DATA_ROOT}/safe-agent"
SAFE_SETTINGS="${SAFE_AGENT_DIR}/settings.json"

CONFIG_EXAMPLE="${REPO_ROOT}/config/local/pi-agent.env.example"
LOCAL_SETTINGS_SOURCE="${REPO_ROOT}/integrations/pi/settings/local.json"
LOCAL_PROMPT_SOURCE="${REPO_ROOT}/integrations/pi/APPEND_SYSTEM.md"
SAFE_SETTINGS_SOURCE="${REPO_ROOT}/integrations/pi/settings/safe.json"
RUNTIME_LOCK="${REPO_ROOT}/integrations/pi/runtime.lock.json"
PROFILE_CATALOG="${REPO_ROOT}/config/local/pi-agent-profiles.json"

declare -ar PUBLIC_COMMANDS=(
    help
    preflight
    inventory-legacy
    resolve-lock
    install-deps
    build-llama
    download-model
    install
    start
    stop
    status
    benchmark
    test
    retire-legacy
    rollback
)

declare -ar CONFIG_KEYS=(
    FLUXIBRI_LOCAL_PI_PROFILE
    FLUXIBRI_LOCAL_LLAMA_HOST
    FLUXIBRI_LOCAL_LLAMA_PORT
    FLUXIBRI_LOCAL_CONTEXT_SIZE
    FLUXIBRI_LOCAL_CONTEXT_RESERVE
    FLUXIBRI_LOCAL_CONTEXT_KEEP
    FLUXIBRI_LOCAL_THREADS
    FLUXIBRI_LOCAL_BUILD_JOBS
    FLUXIBRI_LOCAL_PARALLEL
    FLUXIBRI_LOCAL_DEVICE
    FLUXIBRI_LOCAL_GPU_LAYERS
    FLUXIBRI_LOCAL_FLASH_ATTN
    FLUXIBRI_LOCAL_K_CACHE
    FLUXIBRI_LOCAL_V_CACHE
    FLUXIBRI_LOCAL_BATCH_SIZE
    FLUXIBRI_LOCAL_UBATCH_SIZE
    FLUXIBRI_LOCAL_MODEL_SOURCE_ID
    FLUXIBRI_LOCAL_MODEL_ID
    FLUXIBRI_LOCAL_MODEL_FILE
    FLUXIBRI_LOCAL_MIN_MEM_AVAILABLE_MIB
    FLUXIBRI_LOCAL_MAX_SWAP_GROWTH_MIB
)

declare -A CONFIG_VALUES=()
declare -A CONFIG_SEEN=()
declare -Ar CONFIG_MAX_VALUES=(
    [FLUXIBRI_LOCAL_LLAMA_PORT]=65535
    [FLUXIBRI_LOCAL_CONTEXT_SIZE]=1048576
    [FLUXIBRI_LOCAL_CONTEXT_RESERVE]=1048575
    [FLUXIBRI_LOCAL_CONTEXT_KEEP]=1048575
    [FLUXIBRI_LOCAL_THREADS]=4096
    [FLUXIBRI_LOCAL_BUILD_JOBS]=4096
    [FLUXIBRI_LOCAL_PARALLEL]=128
    [FLUXIBRI_LOCAL_GPU_LAYERS]=10000
    [FLUXIBRI_LOCAL_BATCH_SIZE]=1048576
    [FLUXIBRI_LOCAL_UBATCH_SIZE]=1048576
    [FLUXIBRI_LOCAL_MIN_MEM_AVAILABLE_MIB]=1048576
    [FLUXIBRI_LOCAL_MAX_SWAP_GROWTH_MIB]=1048576
)

print_error() {
    printf 'local-pi: %s\n' "$*" >&2
}

usage_error() {
    print_error "$*"
    return 2
}

runtime_error() {
    print_error "$*"
    return 1
}

print_help() {
    printf '%s\n' \
        'Usage: local-pi.sh COMMAND [OPTIONS]' \
        '' \
        'Commands:' \
        '  help                         Show this command reference' \
        '  preflight                    Report host prerequisites without changing the host' \
        '  inventory-legacy [--dry-run] Capture the original user autostart state once' \
        '  resolve-lock                 Verify upstream pins (not installed in Task 3)' \
        '  install-deps                 Install build dependencies (not installed in Task 3)' \
        '  build-llama                  Build pinned llama.cpp (not installed in Task 3)' \
        '  download-model               Download the pinned GGUF (not installed in Task 3)' \
        '  install [--dry-run]          Install tracked local Pi configuration assets' \
        '  start [--dry-run]            Start the local llama.cpp user service' \
        '  stop [--dry-run]             Stop the local llama.cpp user service' \
        '  status --json                Print read-only machine status' \
        '  benchmark                    Run benchmarks (not installed in Task 3)' \
        '  test                         Run runtime acceptance (not installed in Task 3)' \
        '  retire-legacy                Retire inventoried autostart (not installed in Task 3)' \
        '  rollback --dry-run           Report owned files and immutable legacy state'
}

is_public_command() {
    local requested=$1
    local candidate

    for candidate in "${PUBLIC_COMMANDS[@]}"; do
        [[ $requested == "$candidate" ]] && return 0
    done
    return 1
}

validate_absolute_root() {
    local label=$1
    local value=$2

    [[ -n $value ]] || { usage_error "$label must not be empty"; return 2; }
    [[ $value == /* ]] || { usage_error "$label must be an absolute path"; return 2; }
    [[ $value != / ]] || { usage_error "$label must not be the filesystem root"; return 2; }
    [[ $value != *$'\n'* && $value != *$'\r'* && $value != *$'\t'* ]] || \
        { usage_error "$label contains control characters"; return 2; }
    case "$value" in
        *'|'*)
            usage_error "$label contains unsupported tuple-delimiter syntax"
            return 2
            ;;
        *\\*)
            usage_error "$label contains unsupported escape syntax"
            return 2
            ;;
    esac
    case "/${value#/}/" in
        *'//'*|*'/../'*|*'/./'*)
            usage_error "$label contains an ambiguous path segment"
            return 2
            ;;
    esac
}

validate_runtime_roots() {
    validate_absolute_root HOME "$HOME" || return $?
    validate_absolute_root XDG_CONFIG_HOME "$CONFIG_HOME" || return $?
    validate_absolute_root XDG_DATA_HOME "$DATA_HOME" || return $?
    validate_absolute_root XDG_CACHE_HOME "$CACHE_HOME" || return $?
    validate_absolute_root XDG_STATE_HOME "$STATE_HOME" || return $?
}

is_known_config_key() {
    local requested=$1
    local candidate

    for candidate in "${CONFIG_KEYS[@]}"; do
        [[ $requested == "$candidate" ]] && return 0
    done
    return 1
}

validate_uint() {
    local key=$1
    local allow_zero=${2:-false}
    local value=${CONFIG_VALUES[$key]}
    local canonical
    local maximum=${CONFIG_MAX_VALUES[$key]-}

    [[ $value =~ ^[0-9]+$ ]] || {
        usage_error "$key must be an unsigned integer"
        return 2
    }
    if [[ ${#value} -gt 20 ]]; then
        usage_error "$key exceeds the safe numeric input length"
        return 2
    fi
    canonical=$value
    while [[ ${#canonical} -gt 1 && $canonical == 0* ]]; do
        canonical=${canonical#0}
    done
    if [[ $allow_zero == false && $canonical == 0 ]]; then
        usage_error "$key must be greater than zero"
        return 2
    fi
    [[ -n $maximum ]] || {
        usage_error "$key has no numeric safety bound"
        return 2
    }
    if [[ ${#canonical} -gt ${#maximum} || \
          (${#canonical} -eq ${#maximum} && $canonical > $maximum) ]]; then
        usage_error "$key exceeds the safe maximum $maximum"
        return 2
    fi
}

validate_selected_profile() {
    local profile=${CONFIG_VALUES[FLUXIBRI_LOCAL_PI_PROFILE]}
    local config_key
    local catalog_key
    local expected
    local -a stable_bound_fields=(
        'FLUXIBRI_LOCAL_CONTEXT_SIZE:contextSize'
        'FLUXIBRI_LOCAL_CONTEXT_RESERVE:contextReserve'
        'FLUXIBRI_LOCAL_CONTEXT_KEEP:contextKeep'
        'FLUXIBRI_LOCAL_MODEL_SOURCE_ID:modelSourceId'
        'FLUXIBRI_LOCAL_MODEL_ID:modelId'
        'FLUXIBRI_LOCAL_MODEL_FILE:modelFile'
    )

    [[ -f $PROFILE_CATALOG && ! -L $PROFILE_CATALOG ]] || \
        usage_error "profile catalog is unavailable: $PROFILE_CATALOG" || return $?
    jq -e \
        --arg profile "$profile" '
        .schemaVersion == 1 and
        (.profiles | type == "object") and
        (.profiles[$profile] | type == "object") and
        .profiles[$profile].type == $profile and
        (.profiles[$profile].enabled | type == "boolean")
    ' "$PROFILE_CATALOG" >/dev/null || \
        usage_error "FLUXIBRI_LOCAL_PI_PROFILE is not defined by the profile catalog: $profile" || return $?
    jq -e --arg profile "$profile" '.profiles[$profile].enabled == true' \
        "$PROFILE_CATALOG" >/dev/null || \
        usage_error "FLUXIBRI_LOCAL_PI_PROFILE is disabled: $profile" || return $?

    for catalog_key in "${stable_bound_fields[@]}"; do
        config_key=${catalog_key%%:*}
        catalog_key=${catalog_key#*:}
        expected=$(jq -er \
            --arg profile "$profile" \
            --arg key "$catalog_key" \
            '.profiles[$profile][$key] | scalars | tostring' \
            "$PROFILE_CATALOG") || \
            usage_error "profile catalog is missing locked field $catalog_key for: $profile" || return $?
        [[ ${CONFIG_VALUES[$config_key]} == "$expected" ]] || \
            usage_error "$config_key must match enabled profile $profile: $expected" || return $?
    done

    [[ -f $RUNTIME_LOCK && ! -L $RUNTIME_LOCK ]] || \
        usage_error "runtime lock is unavailable: $RUNTIME_LOCK" || return $?
    jq -e \
        --arg profile "$profile" \
        --slurpfile catalog "$PROFILE_CATALOG" '
        .model.sourceId == $catalog[0].profiles[$profile].modelSourceId and
        .model.file == $catalog[0].profiles[$profile].modelFile
    ' "$RUNTIME_LOCK" >/dev/null || \
        usage_error "enabled profile model source/file do not match the runtime lock: $profile"
}

validate_config_values() {
    local key
    local value

    for key in "${CONFIG_KEYS[@]}"; do
        [[ ${CONFIG_SEEN[$key]+present} ]] || {
            usage_error "missing configuration key: $key"
            return 2
        }
        value=${CONFIG_VALUES[$key]}
        [[ -n $value ]] || {
            usage_error "$key must not be empty"
            return 2
        }
        [[ $value =~ ^[A-Za-z0-9._/@:+-]+$ ]] || \
            { usage_error "$key contains unsupported characters"; return 2; }
    done

    for key in \
        FLUXIBRI_LOCAL_LLAMA_PORT \
        FLUXIBRI_LOCAL_CONTEXT_SIZE \
        FLUXIBRI_LOCAL_CONTEXT_RESERVE \
        FLUXIBRI_LOCAL_CONTEXT_KEEP \
        FLUXIBRI_LOCAL_THREADS \
        FLUXIBRI_LOCAL_BUILD_JOBS \
        FLUXIBRI_LOCAL_PARALLEL \
        FLUXIBRI_LOCAL_BATCH_SIZE \
        FLUXIBRI_LOCAL_UBATCH_SIZE \
        FLUXIBRI_LOCAL_MIN_MEM_AVAILABLE_MIB \
        FLUXIBRI_LOCAL_MAX_SWAP_GROWTH_MIB; do
        validate_uint "$key" || return $?
    done
    validate_uint FLUXIBRI_LOCAL_GPU_LAYERS true || return $?

    [[ ${CONFIG_VALUES[FLUXIBRI_LOCAL_LLAMA_HOST]} == 127.0.0.1 ]] || \
        { usage_error 'FLUXIBRI_LOCAL_LLAMA_HOST must be exactly 127.0.0.1'; return 2; }
    [[ ${CONFIG_VALUES[FLUXIBRI_LOCAL_LLAMA_PORT]} == 8080 ]] || \
        { usage_error 'FLUXIBRI_LOCAL_LLAMA_PORT must be exactly 8080'; return 2; }
    [[ ${CONFIG_VALUES[FLUXIBRI_LOCAL_PARALLEL]} == 1 ]] || \
        { usage_error 'FLUXIBRI_LOCAL_PARALLEL must be exactly 1'; return 2; }
    [[ ${CONFIG_VALUES[FLUXIBRI_LOCAL_PI_PROFILE]} == stable || \
       ${CONFIG_VALUES[FLUXIBRI_LOCAL_PI_PROFILE]} == extended ]] || \
        { usage_error 'FLUXIBRI_LOCAL_PI_PROFILE must be stable or extended'; return 2; }
    validate_selected_profile || return $?
    [[ ${CONFIG_VALUES[FLUXIBRI_LOCAL_FLASH_ATTN]} == off || \
       ${CONFIG_VALUES[FLUXIBRI_LOCAL_FLASH_ATTN]} == on || \
       ${CONFIG_VALUES[FLUXIBRI_LOCAL_FLASH_ATTN]} == auto ]] || \
        { usage_error 'FLUXIBRI_LOCAL_FLASH_ATTN must be off, on, or auto'; return 2; }
    [[ ${CONFIG_VALUES[FLUXIBRI_LOCAL_MODEL_FILE]} =~ ^[A-Za-z0-9._+-]+\.gguf$ ]] || \
        { usage_error 'FLUXIBRI_LOCAL_MODEL_FILE must be a basename ending in .gguf'; return 2; }

    if (( 10#${CONFIG_VALUES[FLUXIBRI_LOCAL_CONTEXT_RESERVE]} >= \
          10#${CONFIG_VALUES[FLUXIBRI_LOCAL_CONTEXT_SIZE]} )); then
        usage_error 'FLUXIBRI_LOCAL_CONTEXT_RESERVE must be smaller than FLUXIBRI_LOCAL_CONTEXT_SIZE'
        return 2
    fi
    if (( 10#${CONFIG_VALUES[FLUXIBRI_LOCAL_CONTEXT_KEEP]} >= \
          10#${CONFIG_VALUES[FLUXIBRI_LOCAL_CONTEXT_SIZE]} )); then
        usage_error 'FLUXIBRI_LOCAL_CONTEXT_KEEP must be smaller than FLUXIBRI_LOCAL_CONTEXT_SIZE'
        return 2
    fi
}

load_config() {
    local source_file=$CONFIG_EXAMPLE
    local line
    local key
    local value

    CONFIG_VALUES=()
    CONFIG_SEEN=()

    if [[ -e $CONFIG_FILE || -L $CONFIG_FILE ]]; then
        [[ -f $CONFIG_FILE && ! -L $CONFIG_FILE ]] || \
            usage_error "configuration must be a regular, non-symlink file: $CONFIG_FILE" || return $?
        source_file=$CONFIG_FILE
    fi
    [[ -f $source_file && ! -L $source_file ]] || \
        usage_error "configuration source is unavailable: $source_file" || return $?

    while IFS= read -r line || [[ -n $line ]]; do
        [[ -z $line || $line == \#* ]] && continue
        [[ $line == *=* ]] || usage_error "invalid configuration line: $line" || return $?
        key=${line%%=*}
        value=${line#*=}
        [[ $key =~ ^[A-Z][A-Z0-9_]*$ ]] || \
            usage_error "invalid configuration key: $key" || return $?
        is_known_config_key "$key" || usage_error "unknown configuration key: $key" || return $?
        [[ ! ${CONFIG_SEEN[$key]+present} ]] || \
            usage_error "duplicate configuration key: $key" || return $?
        CONFIG_SEEN[$key]=1
        CONFIG_VALUES[$key]=$value
    done < "$source_file"

    validate_config_values
}

sha256_file() {
    local output
    local digest

    output=$(sha256sum -- "$1") || {
        runtime_error "failed to hash file: $1"
        return $?
    }
    digest=${output%% *}
    [[ $digest =~ ^[0-9a-f]{64}$ ]] || {
        runtime_error "hash command returned malformed output for: $1"
        return $?
    }
    printf '%s' "$digest"
}

sha256_text() {
    local value=$1
    local output
    local digest

    output=$(printf '%s' "$value" | sha256sum) || {
        runtime_error 'failed to hash text value'
        return $?
    }
    digest=${output%% *}
    [[ $digest =~ ^[0-9a-f]{64}$ ]] || {
        runtime_error 'hash command returned malformed output for text value'
        return $?
    }
    printf '%s' "$digest"
}

stable_regular_file_snapshot() {
    local path=$1
    local sha_variable=$2
    local mode_variable=$3
    local identity_before
    local identity_after
    local snapshot_sha
    local snapshot_mode
    local stat_format='%a|%d|%i|%F|%s|%f|%y|%z'

    ensure_no_symlink_components "$path" || return $?
    [[ -f $path && ! -L $path ]] || \
        runtime_error "stable snapshot source is not a regular file: $path" || return $?
    identity_before=$(LC_ALL=C stat -c "$stat_format" -- "$path") || \
        runtime_error "failed to read pre-hash file identity: $path" || return $?
    snapshot_sha=$(sha256_file "$path") || return $?
    identity_after=$(LC_ALL=C stat -c "$stat_format" -- "$path") || \
        runtime_error "failed to read post-hash file identity: $path" || return $?
    [[ -f $path && ! -L $path && $identity_before == "$identity_after" ]] || \
        runtime_error "file changed while its stable snapshot was captured: $path" || return $?
    snapshot_mode=${identity_before%%|*}
    [[ $snapshot_mode =~ ^[0-7]{3,4}$ ]] || \
        runtime_error "stable snapshot returned an invalid file mode: $path" || return $?
    printf -v "$sha_variable" '%s' "$snapshot_sha"
    printf -v "$mode_variable" '%s' "$snapshot_mode"
}

ensure_regular_target_or_absent() {
    local target=$1

    ensure_no_symlink_components "$target" || return $?
    if [[ -e $target || -L $target ]]; then
        [[ -f $target && ! -L $target ]] || \
            runtime_error "refusing non-regular or symlink target: $target"
    fi
}

ensure_no_symlink_components() {
    local path=$1
    local remainder=${path#/}
    local component
    local current=

    [[ $path == /* && $path != / ]] || \
        runtime_error "unsafe managed path: $path" || return $?
    case "$path" in
        *\\*)
            runtime_error "managed path contains unsupported escape syntax: $path"
            return $?
            ;;
    esac

    while [[ -n $remainder ]]; do
        component=${remainder%%/*}
        if [[ $remainder == */* ]]; then
            remainder=${remainder#*/}
        else
            remainder=
        fi
        [[ -n $component && $component != . && $component != .. ]] || \
            runtime_error "managed path contains an ambiguous component: $path" || return $?
        current="${current}/${component}"
        [[ ! -L $current ]] || \
            runtime_error "refusing symlink component in managed path: $current" || return $?
        if [[ -n $remainder && -e $current && ! -d $current ]]; then
            runtime_error "managed path parent is not a directory: $current"
            return $?
        fi
    done
}

ensure_directory() {
    local directory=$1

    ensure_no_symlink_components "$directory" || return $?
    if [[ -e $directory || -L $directory ]]; then
        [[ -d $directory && ! -L $directory ]] || \
            runtime_error "refusing non-directory or symlink path: $directory"
        return
    fi
    mkdir -p -- "$directory" || \
        runtime_error "failed to create managed directory: $directory" || return $?
    ensure_no_symlink_components "$directory" || return $?
    [[ -d $directory && ! -L $directory ]] || \
        runtime_error "managed directory creation was not safe: $directory"
}

owner_record_json() {
    local target=$1
    local source_id=$2
    local content_sha=$3
    local mode=$4
    local origin_state=$5
    local origin_backup=$6
    local origin_sha=$7
    local origin_mode=$8

    jq -nc \
        --arg target "$target" \
        --arg source "$source_id" \
        --arg content_sha "$content_sha" \
        --arg mode "$mode" \
        --arg origin_state "$origin_state" \
        --arg origin_backup "$origin_backup" \
        --arg origin_sha "$origin_sha" \
        --arg origin_mode "$origin_mode" \
        '{
            schemaVersion: 2,
            managedBy: "fluxibri-local-pi",
            target: $target,
            source: $source,
            contentSha256: $content_sha,
            mode: $mode,
            origin: (
                if $origin_state == "installer-created" then {
                    state: $origin_state,
                    backup: null,
                    contentSha256: null,
                    mode: null
                } else {
                    state: $origin_state,
                    backup: $origin_backup,
                    contentSha256: $origin_sha,
                    mode: $origin_mode
                } end
            )
        }'
}

owner_intent_json() {
    local target=$1
    local source_id=$2
    local planned_sha=$3
    local planned_mode=$4
    local origin_state=$5
    local origin_backup=$6
    local origin_sha=$7
    local origin_mode=$8

    jq -nc \
        --arg target "$target" \
        --arg source "$source_id" \
        --arg planned_sha "$planned_sha" \
        --arg planned_mode "$planned_mode" \
        --arg origin_state "$origin_state" \
        --arg origin_backup "$origin_backup" \
        --arg origin_sha "$origin_sha" \
        --arg origin_mode "$origin_mode" \
        '{
            schemaVersion: 1,
            managedBy: "fluxibri-local-pi",
            purpose: "managed-file-origin-intent",
            target: $target,
            source: $source,
            plannedContentSha256: $planned_sha,
            plannedMode: $planned_mode,
            origin: (
                if $origin_state == "installer-created" then {
                    state: $origin_state,
                    backup: null,
                    contentSha256: null,
                    mode: null
                } else {
                    state: $origin_state,
                    backup: $origin_backup,
                    contentSha256: $origin_sha,
                    mode: $origin_mode
                } end
            )
        }'
}

validate_owner_intent() {
    local intent=$1
    local target=$2
    local source_id=$3
    local target_id
    local expected_intent

    ensure_no_symlink_components "$intent" || return $?
    [[ -f $intent && ! -L $intent ]] || \
        runtime_error "managed-file origin intent is not a regular file: $intent" || return $?
    jq -e \
        --arg target "$target" \
        --arg source "$source_id" '
        (keys == ["managedBy", "origin", "plannedContentSha256", "plannedMode", "purpose", "schemaVersion", "source", "target"]) and
        .schemaVersion == 1 and
        .managedBy == "fluxibri-local-pi" and
        .purpose == "managed-file-origin-intent" and
        .target == $target and
        .source == $source and
        (.plannedContentSha256 | type == "string" and test("^[0-9a-f]{64}$")) and
        (.plannedMode | type == "string" and test("^0[0-7]{3}$")) and
        (.origin | keys == ["backup", "contentSha256", "mode", "state"]) and
        (
            (.origin.state == "installer-created" and
                .origin.backup == null and
                .origin.contentSha256 == null and
                .origin.mode == null)
            or
            (.origin.state == "preexisting" and
                (.origin.backup | type == "string" and length > 0 and
                    test("^/[^\\r\\n\\t\\\\]*\\.backup/original$")) and
                (.origin.contentSha256 | type == "string" and test("^[0-9a-f]{64}$")) and
                (.origin.mode | type == "string" and test("^[0-7]{3,4}$")))
        )
    ' "$intent" >/dev/null || \
        runtime_error "managed-file origin intent does not match target or schema: $intent" || return $?
    target_id=$(sha256_text "$target") || return $?
    expected_intent="${MANAGED_ORIGIN_ROOT}/${target_id}.json"
    [[ $intent == "$expected_intent" ]] || \
        runtime_error "managed-file origin intent filename does not match target: $intent" || return $?
    validate_owner_origin "$intent"
}

validate_origin_fields() {
    local record=$1
    local origin_state=$2
    local origin_backup=$3
    local origin_sha=$4
    local origin_mode=$5

    jq -e \
        --arg state "$origin_state" \
        --arg backup "$origin_backup" \
        --arg sha "$origin_sha" \
        --arg mode "$origin_mode" '
        if $state == "installer-created" then
            .origin.state == $state and
            .origin.backup == null and
            .origin.contentSha256 == null and
            .origin.mode == null
        else
            .origin.state == $state and
            .origin.backup == $backup and
            .origin.contentSha256 == $sha and
            .origin.mode == $mode
        end
    ' "$record" >/dev/null || \
        runtime_error "managed-file records disagree about immutable origin: $record"
}

load_owner_intent() {
    local intent=$1
    local target=$2
    local source_id=$3
    local planned_sha_variable=$4
    local planned_mode_variable=$5
    local origin_state_variable=$6
    local origin_backup_variable=$7
    local origin_sha_variable=$8
    local origin_mode_variable=$9
    local loaded_planned_sha
    local loaded_planned_mode
    local loaded_origin_state
    local loaded_origin_backup
    local loaded_origin_sha
    local loaded_origin_mode

    validate_owner_intent "$intent" "$target" "$source_id" || return $?
    loaded_planned_sha=$(jq -r '.plannedContentSha256' "$intent") || return $?
    loaded_planned_mode=$(jq -r '.plannedMode' "$intent") || return $?
    loaded_origin_state=$(jq -r '.origin.state' "$intent") || return $?
    loaded_origin_backup=$(jq -r '.origin.backup // ""' "$intent") || return $?
    loaded_origin_sha=$(jq -r '.origin.contentSha256 // ""' "$intent") || return $?
    loaded_origin_mode=$(jq -r '.origin.mode // ""' "$intent") || return $?
    printf -v "$planned_sha_variable" '%s' "$loaded_planned_sha"
    printf -v "$planned_mode_variable" '%s' "$loaded_planned_mode"
    printf -v "$origin_state_variable" '%s' "$loaded_origin_state"
    printf -v "$origin_backup_variable" '%s' "$loaded_origin_backup"
    printf -v "$origin_sha_variable" '%s' "$loaded_origin_sha"
    printf -v "$origin_mode_variable" '%s' "$loaded_origin_mode"
}

publish_owner_intent() {
    local intent=$1
    local target=$2
    local source_id=$3
    local planned_sha=$4
    local planned_mode=$5
    local origin_state=$6
    local origin_backup=$7
    local origin_sha=$8
    local origin_mode=$9
    local expected
    local existing
    local staging

    expected=$(owner_intent_json \
        "$target" "$source_id" "$planned_sha" "$planned_mode" \
        "$origin_state" "$origin_backup" "$origin_sha" "$origin_mode") || \
        runtime_error "failed to render managed-file origin intent: $intent" || return $?
    ensure_directory "$MANAGED_ORIGIN_ROOT" || return $?
    ensure_no_symlink_components "$intent" || return $?
    if [[ -e $intent || -L $intent ]]; then
        validate_owner_intent "$intent" "$target" "$source_id" || return $?
        existing=$(<"$intent")
        [[ $existing == "$expected" ]] || \
            runtime_error "competing managed-file origin intent differs from observation: $intent" || return $?
        return 0
    fi
    staging=$(mktemp "${MANAGED_ORIGIN_ROOT}/.origin-intent.XXXXXX") || \
        runtime_error "failed to create managed-file origin-intent staging: $intent" || return $?
    if ! printf '%s\n' "$expected" > "$staging" || ! chmod 0600 "$staging"; then
        rm -f -- "$staging"
        runtime_error "failed to write managed-file origin-intent staging: $intent"
        return $?
    fi
    ensure_no_symlink_components "$intent" || {
        rm -f -- "$staging"
        return 1
    }
    if ! ln -- "$staging" "$intent"; then
        rm -f -- "$staging"
        if [[ -e $intent && ! -L $intent ]]; then
            validate_owner_intent "$intent" "$target" "$source_id" || return $?
            existing=$(<"$intent")
            [[ $existing == "$expected" ]] || \
                runtime_error "competing managed-file origin intent differs from observation: $intent" || return $?
            return 0
        fi
        runtime_error "failed to publish managed-file origin intent create-exclusively: $intent"
        return $?
    fi
    rm -f -- "$staging" || \
        runtime_error "failed to remove linked origin-intent staging file: $staging" || return $?
    validate_owner_intent "$intent" "$target" "$source_id"
}

validate_recoverable_target() {
    local target=$1
    local planned_sha=$2
    local planned_mode=$3
    local origin_state=$4
    local origin_sha=$5
    local origin_mode=$6
    local target_sha=$7
    local target_mode=$8

    if [[ -z $target_sha ]]; then
        [[ $origin_state == installer-created ]] || \
            runtime_error "preexisting managed target disappeared after origin intent publication: $target"
        return
    fi
    if [[ $target_sha == "$planned_sha" && $target_mode == "${planned_mode#0}" ]]; then
        return 0
    fi
    if [[ $origin_state == preexisting && \
          $target_sha == "$origin_sha" && $target_mode == "$origin_mode" ]]; then
        return 0
    fi
    runtime_error "managed target does not match either sealed origin or pending publication: $target"
}

validate_owner_record() {
    local ledger=$1
    local target=$2
    local source_id=$3

    ensure_no_symlink_components "$ledger" || return $?
    [[ -f $ledger && ! -L $ledger ]] || \
        runtime_error "managed-file ownership record is not a regular file: $ledger" || return $?
    jq -e \
        --arg target "$target" \
        --arg source "$source_id" '
        (keys == ["contentSha256", "managedBy", "mode", "origin", "schemaVersion", "source", "target"]) and
        .schemaVersion == 2 and
        .managedBy == "fluxibri-local-pi" and
        .target == $target and
        .source == $source and
        (.contentSha256 | type == "string" and test("^[0-9a-f]{64}$")) and
        (.mode | type == "string" and test("^0[0-7]{3}$")) and
        (.origin | keys == ["backup", "contentSha256", "mode", "state"]) and
        (
            (.origin.state == "installer-created" and
                .origin.backup == null and
                .origin.contentSha256 == null and
                .origin.mode == null)
            or
            (.origin.state == "preexisting" and
                (.origin.backup | type == "string" and length > 0 and
                    test("^/[^\\r\\n\\t\\\\]*\\.backup/original$")) and
                (.origin.contentSha256 | type == "string" and test("^[0-9a-f]{64}$")) and
                (.origin.mode | type == "string" and test("^[0-7]{3,4}$")))
        )
    ' "$ledger" >/dev/null || \
        runtime_error "managed-file ownership record does not match target or schema: $ledger" || return $?
    validate_owner_origin "$ledger"
}

validate_owner_origin() {
    local ledger=$1
    local target
    local origin_state
    local origin_backup
    local origin_sha
    local origin_mode
    local target_id
    local expected_bundle
    local expected_backup

    target=$(jq -r '.target' "$ledger") || \
        runtime_error "failed to read managed target origin: $ledger" || return $?
    origin_state=$(jq -r '.origin.state' "$ledger") || \
        runtime_error "failed to read managed origin state: $ledger" || return $?
    [[ $origin_state == preexisting ]] || return 0
    origin_backup=$(jq -r '.origin.backup' "$ledger") || \
        runtime_error "failed to read managed origin backup: $ledger" || return $?
    origin_sha=$(jq -r '.origin.contentSha256' "$ledger") || \
        runtime_error "failed to read managed origin hash: $ledger" || return $?
    origin_mode=$(jq -r '.origin.mode' "$ledger") || \
        runtime_error "failed to read managed origin mode: $ledger" || return $?
    target_id=$(sha256_text "$target") || return $?
    expected_bundle="${MANAGED_BACKUP_ROOT}/${target_id}-${origin_sha}-${origin_mode}.backup"
    expected_backup="${expected_bundle}/original"
    [[ $origin_backup == "$expected_backup" ]] || \
        runtime_error "managed origin backup pointer does not match target/hash/mode: $ledger" || return $?
    validate_existing_backup "$target" "$expected_bundle" "$origin_sha" "$origin_mode"
}

managed_asset_contract() {
    local target=$1
    local source_variable=$2
    local mode_variable=$3
    local source_id
    local mode

    case "$target" in
        "$CONFIG_FILE")
            source_id='config/local/pi-agent.env.example'
            mode=0600
            ;;
        "$LOCAL_SETTINGS")
            source_id='integrations/pi/settings/local.json'
            mode=0644
            ;;
        "$LOCAL_PROMPT")
            source_id='integrations/pi/APPEND_SYSTEM.md'
            mode=0644
            ;;
        "$SAFE_SETTINGS")
            source_id='integrations/pi/settings/safe.json'
            mode=0644
            ;;
        *)
            runtime_error "managed-file ownership target is outside the fixed allowlist: $target"
            return $?
            ;;
    esac
    printf -v "$source_variable" '%s' "$source_id"
    printf -v "$mode_variable" '%s' "$mode"
}

validate_owner_record_current() {
    local ledger=$1
    local target
    local source_id
    local content_sha
    local recorded_mode
    local expected_source
    local expected_mode
    local expected_ledger
    local target_id
    local actual_sha
    local actual_mode

    [[ -f $ledger && ! -L $ledger ]] || \
        runtime_error "managed-file ownership record is not a regular file: $ledger" || return $?
    target=$(jq -r '.target' "$ledger") || \
        runtime_error "failed to read managed target from ownership record: $ledger" || return $?
    source_id=$(jq -r '.source' "$ledger") || \
        runtime_error "failed to read managed source from ownership record: $ledger" || return $?
    content_sha=$(jq -r '.contentSha256' "$ledger") || \
        runtime_error "failed to read managed hash from ownership record: $ledger" || return $?
    recorded_mode=$(jq -r '.mode' "$ledger") || \
        runtime_error "failed to read managed mode from ownership record: $ledger" || return $?
    managed_asset_contract "$target" expected_source expected_mode || return $?
    validate_owner_record "$ledger" "$target" "$expected_source" || return $?
    [[ $source_id == "$expected_source" ]] || \
        runtime_error "managed-file ownership source is outside the fixed allowlist: $ledger" || return $?
    [[ $recorded_mode == "$expected_mode" ]] || \
        runtime_error "managed-file ownership mode is invalid for target: $target" || return $?

    target_id=$(sha256_text "$target") || return $?
    expected_ledger="${MANAGED_STATE_ROOT}/${target_id}.json"
    [[ $ledger == "$expected_ledger" ]] || \
        runtime_error "managed-file ownership filename does not match target: $ledger" || return $?
    ensure_no_symlink_components "$target" || return $?
    [[ -f $target && ! -L $target ]] || \
        runtime_error "managed target is missing or unsafe: $target" || return $?
    stable_regular_file_snapshot "$target" actual_sha actual_mode || return $?
    [[ $actual_sha == "$content_sha" ]] || \
        runtime_error "managed target bytes no longer match ownership evidence: $target" || return $?
    [[ $actual_mode == "${recorded_mode#0}" ]] || \
        runtime_error "managed target mode no longer matches ownership evidence: $target" || return $?
}

write_owner_record() {
    local ledger=$1
    local target=$2
    local source_id=$3
    local content_sha=$4
    local mode=$5
    local origin_state=$6
    local origin_backup=$7
    local origin_sha=$8
    local origin_mode=$9
    local publication_mode=${10}
    local expected
    local existing
    local parent
    local staging
    local observed_sha=
    local observed_mode=
    local confirmed_sha=
    local confirmed_mode=
    local staging_sha=
    local staging_mode=
    local displaced_sha=
    local displaced_mode=
    local restored_ledger_sha=
    local restored_ledger_mode=
    local restored_staging_sha=
    local restored_staging_mode=
    local exchange_status
    local restore_status

    [[ $publication_mode == exclusive || $publication_mode == update ]] || \
        runtime_error "invalid ownership-record publication mode: $publication_mode" || return $?
    ensure_no_symlink_components "$ledger" || return $?
    expected=$(owner_record_json \
        "$target" "$source_id" "$content_sha" "$mode" \
        "$origin_state" "$origin_backup" "$origin_sha" "$origin_mode") || \
        runtime_error "failed to render managed-file ownership record: $ledger" || return $?
    if [[ -e $ledger || -L $ledger ]]; then
        validate_owner_record "$ledger" "$target" "$source_id" || return $?
        validate_origin_fields \
            "$ledger" "$origin_state" "$origin_backup" "$origin_sha" "$origin_mode" || return $?
        existing=$(<"$ledger")
        [[ $existing == "$expected" ]] && return 0
        [[ $publication_mode == update ]] || \
            runtime_error "competing ownership record differs from pending publication: $ledger" || return $?
    elif [[ $publication_mode == update ]]; then
        runtime_error "managed ownership record disappeared before update: $ledger"
        return $?
    fi

    if [[ $publication_mode == update ]]; then
        stable_regular_file_snapshot "$ledger" observed_sha observed_mode || return $?
        validate_owner_record "$ledger" "$target" "$source_id" || return $?
        validate_origin_fields \
            "$ledger" "$origin_state" "$origin_backup" "$origin_sha" "$origin_mode" || return $?
        stable_regular_file_snapshot "$ledger" confirmed_sha confirmed_mode || return $?
        [[ $confirmed_sha == "$observed_sha" && $confirmed_mode == "$observed_mode" ]] || \
            runtime_error "managed ownership record changed while preparing update: $ledger" || return $?
    fi

    parent=$(dirname -- "$ledger") || \
        runtime_error "failed to resolve ownership-record parent: $ledger" || return $?
    ensure_directory "$parent" || return $?
    ensure_directory "$MANAGED_ORIGIN_ROOT" || return $?
    staging=$(mktemp "${MANAGED_ORIGIN_ROOT}/.owner.XXXXXX") || \
        runtime_error "failed to create ownership-record staging file: $ledger" || return $?
    if ! printf '%s\n' "$expected" > "$staging"; then
        rm -f -- "$staging"
        runtime_error "failed to write ownership-record staging file: $ledger"
        return $?
    fi
    if ! chmod 0600 "$staging"; then
        rm -f -- "$staging"
        runtime_error "failed to secure ownership-record staging file: $ledger"
        return $?
    fi
    stable_regular_file_snapshot "$staging" staging_sha staging_mode || {
        rm -f -- "$staging"
        return 1
    }
    ensure_no_symlink_components "$ledger" || {
        rm -f -- "$staging"
        return 1
    }
    if [[ $publication_mode == exclusive ]]; then
        if ! ln -- "$staging" "$ledger"; then
            rm -f -- "$staging"
            if [[ -e $ledger && ! -L $ledger ]]; then
                validate_owner_record "$ledger" "$target" "$source_id" || return $?
                validate_origin_fields \
                    "$ledger" "$origin_state" "$origin_backup" "$origin_sha" "$origin_mode" || return $?
                existing=$(<"$ledger")
                [[ $existing == "$expected" ]] || \
                    runtime_error "competing ownership record differs from pending publication: $ledger" || return $?
                return 0
            fi
            runtime_error "failed to publish ownership record create-exclusively: $ledger"
            return $?
        fi
        rm -f -- "$staging" || \
            runtime_error "failed to remove linked ownership staging file: $staging" || return $?
    else
        set +e
        mv --exchange --no-copy -T -- "$staging" "$ledger" 2>/dev/null
        exchange_status=$?
        set -e
        if [[ $exchange_status -ne 0 ]]; then
            rm -f -- "$staging"
            runtime_error "failed to exchange ownership record atomically: $ledger"
            return $?
        fi
        stable_regular_file_snapshot "$staging" displaced_sha displaced_mode || {
            runtime_error "displaced ownership record is retained for recovery at: $staging"
            return $?
        }
        if [[ $displaced_sha == "$observed_sha" && $displaced_mode == "$observed_mode" ]]; then
            rm -f -- "$staging" || \
                runtime_error "failed to remove verified displaced ownership record: $staging" || return $?
        else
            set +e
            mv --exchange --no-copy -T -- "$staging" "$ledger" 2>/dev/null
            restore_status=$?
            set -e
            if [[ $restore_status -ne 0 ]]; then
                runtime_error "ownership record changed concurrently; displaced bytes are retained for recovery at: $staging"
                return $?
            fi
            stable_regular_file_snapshot \
                "$ledger" restored_ledger_sha restored_ledger_mode || return $?
            stable_regular_file_snapshot \
                "$staging" restored_staging_sha restored_staging_mode || return $?
            if [[ $restored_ledger_sha == "$displaced_sha" && \
                  $restored_ledger_mode == "$displaced_mode" && \
                  $restored_staging_sha == "$staging_sha" && \
                  $restored_staging_mode == "$staging_mode" ]]; then
                rm -f -- "$staging" || \
                    runtime_error "ownership record was restored, but staging cleanup failed: $staging" || return $?
                runtime_error "managed ownership record changed concurrently before atomic exchange: $ledger"
                return $?
            fi
            runtime_error "ownership record changed concurrently; recovery bytes are retained at: $staging"
            return $?
        fi
    fi
    validate_owner_record "$ledger" "$target" "$source_id"
}

backup_metadata_json() {
    local target=$1
    local backup=$2
    local content_sha=$3
    local mode=$4

    jq -nc \
        --arg target "$target" \
        --arg backup "$backup" \
        --arg content_sha "$content_sha" \
        --arg mode "$mode" \
        '{
            schemaVersion: 1,
            managedBy: "fluxibri-local-pi",
            purpose: "foreign-file-backup",
            target: $target,
            backup: $backup,
            contentSha256: $content_sha,
            mode: $mode
        }'
}

validate_existing_backup() {
    local target=$1
    local bundle=$2
    local content_sha=$3
    local expected_mode=$4
    local backup="${bundle}/original"
    local metadata="${bundle}/owner.json"
    local actual_sha
    local actual_mode

    ensure_no_symlink_components "$bundle" || return $?
    ensure_no_symlink_components "$backup" || return $?
    ensure_no_symlink_components "$metadata" || return $?
    [[ -d $bundle && ! -L $bundle && \
       -f $backup && ! -L $backup && -f $metadata && ! -L $metadata ]] || \
        runtime_error "foreign backup bundle is incomplete: $bundle" || return $?
    actual_sha=$(sha256_file "$backup") || return $?
    actual_mode=$(stat -c '%a' "$backup") || \
        runtime_error "failed to read foreign backup mode: $backup" || return $?
    [[ $actual_sha == "$content_sha" ]] || \
        runtime_error "foreign backup content does not match its name: $backup" || return $?
    [[ $actual_mode == "$expected_mode" ]] || \
        runtime_error "foreign backup mode does not match its identity: $backup" || return $?
    jq -e \
        --arg target "$target" \
        --arg backup "$backup" \
        --arg content_sha "$content_sha" \
        --arg mode "$actual_mode" '
        (keys == ["backup", "contentSha256", "managedBy", "mode", "purpose", "schemaVersion", "target"]) and
        .schemaVersion == 1 and
        .managedBy == "fluxibri-local-pi" and
        .purpose == "foreign-file-backup" and
        .target == $target and
        .backup == $backup and
        .contentSha256 == $content_sha and
        .mode == $mode
    ' "$metadata" >/dev/null || \
        runtime_error "foreign backup ownership evidence is invalid: $metadata"
}

backup_foreign_target() {
    local target=$1
    local content_sha=$2
    local mode=$3
    local output_variable=${4:-}
    local target_id
    local live_sha
    local live_mode
    local bundle
    local backup
    local metadata
    local staging_bundle
    local staging_backup
    local staging_metadata
    local metadata_json
    local publish_status

    [[ -f $target && ! -L $target ]] || \
        runtime_error "foreign target is no longer a regular file: $target" || return $?
    live_sha=$(sha256_file "$target") || return $?
    live_mode=$(stat -c '%a' "$target") || \
        runtime_error "failed to read foreign target mode: $target" || return $?
    [[ $live_sha == "$content_sha" && $live_mode == "$mode" ]] || \
        runtime_error "foreign target changed before backup capture: $target" || return $?
    target_id=$(sha256_text "$target") || return $?
    bundle="${MANAGED_BACKUP_ROOT}/${target_id}-${content_sha}-${mode}.backup"
    backup="${bundle}/original"
    metadata="${bundle}/owner.json"

    if [[ -e $bundle || -L $bundle ]]; then
        validate_existing_backup "$target" "$bundle" "$content_sha" "$mode" || return $?
        [[ -z $output_variable ]] || printf -v "$output_variable" '%s' "$backup"
        return
    fi

    ensure_directory "$MANAGED_BACKUP_ROOT" || return $?
    ensure_no_symlink_components "$bundle" || return $?
    staging_bundle=$(mktemp -d "${MANAGED_BACKUP_ROOT}/.backup-bundle.XXXXXX") || \
        runtime_error "failed to create foreign-backup staging directory: $target" || return $?
    staging_backup="${staging_bundle}/original"
    staging_metadata="${staging_bundle}/owner.json"
    if ! cp -- "$target" "$staging_backup"; then
        rm -rf -- "$staging_bundle"
        runtime_error "failed to copy foreign target into backup staging: $target"
        return $?
    fi
    if ! chmod "$mode" "$staging_backup"; then
        rm -rf -- "$staging_bundle"
        runtime_error "failed to preserve foreign target mode in backup staging: $target"
        return $?
    fi
    local staged_sha
    staged_sha=$(sha256_file "$staging_backup") || {
        rm -rf -- "$staging_bundle"
        return 1
    }
    [[ $staged_sha == "$content_sha" ]] || {
        rm -rf -- "$staging_bundle"
        runtime_error "foreign backup verification failed before publication: $target"
        return $?
    }

    metadata_json=$(backup_metadata_json "$target" "$backup" "$content_sha" "$mode") || {
        rm -rf -- "$staging_bundle"
        runtime_error "failed to render foreign-backup ownership evidence: $target"
        return $?
    }
    if ! printf '%s\n' "$metadata_json" > "$staging_metadata"; then
        rm -rf -- "$staging_bundle"
        runtime_error "failed to write foreign-backup ownership evidence: $target"
        return $?
    fi
    if ! chmod 0600 "$staging_metadata"; then
        rm -rf -- "$staging_bundle"
        runtime_error "failed to secure foreign-backup ownership evidence: $target"
        return $?
    fi
    [[ -f $staging_backup && ! -L $staging_backup && \
       -f $staging_metadata && ! -L $staging_metadata ]] || {
        rm -rf -- "$staging_bundle"
        runtime_error "foreign backup bundle staging is incomplete: $target"
        return 1
    }

    ensure_no_symlink_components "$bundle" || {
        rm -rf -- "$staging_bundle"
        return 1
    }
    set +e
    mv -T -- "$staging_bundle" "$bundle" 2>/dev/null
    publish_status=$?
    set -e
    if [[ $publish_status -ne 0 ]]; then
        rm -rf -- "$staging_bundle"
        validate_existing_backup "$target" "$bundle" "$content_sha" "$mode" || return $?
        [[ -z $output_variable ]] || printf -v "$output_variable" '%s' "$backup"
        return
    fi
    validate_existing_backup "$target" "$bundle" "$content_sha" "$mode" || return $?
    [[ -z $output_variable ]] || printf -v "$output_variable" '%s' "$backup"
}

materialize_managed_asset() {
    local source=$1
    local target=$2
    local mode=$3
    local expected_sha=$4
    local observed_target_present=$5
    local observed_target_sha=$6
    local observed_target_mode=$7
    local displacement_variable=$8
    local parent
    local staging
    local staging_sha
    local displaced_sha=
    local displaced_mode=
    local displaced_hash_status=1
    local displaced_mode_status=1
    local exchange_status
    local restore_status
    local restored_target_sha=
    local restored_target_mode=
    local restored_stage_sha=
    local restored_stage_mode=

    printf -v "$displacement_variable" '%s' ''

    parent=$(dirname -- "$target") || \
        runtime_error "failed to resolve managed target parent: $target" || return $?
    ensure_directory "$parent" || return $?
    staging=$(mktemp "${parent}/.fluxibri-local-pi.XXXXXX") || \
        runtime_error "failed to create managed staging file: $target" || return $?
    if ! cp -- "$source" "$staging"; then
        rm -f -- "$staging"
        runtime_error "failed to copy managed source into staging: $target"
        return $?
    fi
    if ! chmod "$mode" "$staging"; then
        rm -f -- "$staging"
        runtime_error "failed to set managed staging mode: $target"
        return $?
    fi
    staging_sha=$(sha256_file "$staging") || {
        rm -f -- "$staging"
        runtime_error "failed to hash managed staging file: $target"
        return $?
    }
    if [[ $staging_sha != "$expected_sha" ]] || ! cmp -s -- "$source" "$staging"; then
        rm -f -- "$staging"
        runtime_error "managed staging verification failed: $target"
        return $?
    fi
    ensure_no_symlink_components "$target" || {
        rm -f -- "$staging"
        return 1
    }
    if [[ $observed_target_present == false ]]; then
        set +e
        mv --no-copy --update=none-fail -T -- "$staging" "$target" 2>/dev/null
        exchange_status=$?
        set -e
        if [[ $exchange_status -ne 0 ]]; then
            rm -f -- "$staging"
            runtime_error "managed target appeared or publication failed before create-exclusive installation: $target"
            return $?
        fi
        return 0
    fi

    set +e
    mv --exchange --no-copy -T -- "$staging" "$target" 2>/dev/null
    exchange_status=$?
    set -e
    if [[ $exchange_status -ne 0 ]]; then
        rm -f -- "$staging"
        runtime_error "failed to exchange managed target atomically: $target"
        return $?
    fi

    if [[ -f $staging && ! -L $staging ]]; then
        set +e
        displaced_sha=$(sha256_file "$staging")
        displaced_hash_status=$?
        displaced_mode=$(stat -c '%a' "$staging")
        displaced_mode_status=$?
        set -e
    fi
    if [[ $displaced_hash_status -eq 0 && $displaced_mode_status -eq 0 && \
          $displaced_sha == "$observed_target_sha" && \
          $displaced_mode == "$observed_target_mode" ]]; then
        printf -v "$displacement_variable" '%s' "$staging"
        return 0
    fi

    # The atomic exchange preserves the exact path entry that would otherwise
    # have been overwritten. Restore it before failing if it does not match the
    # caller's observed bytes and mode.
    set +e
    mv --exchange --no-copy -T -- "$staging" "$target" 2>/dev/null
    restore_status=$?
    set -e
    if [[ $restore_status -ne 0 ]]; then
        runtime_error "managed target changed concurrently; displaced bytes are retained for recovery at: $staging"
        return $?
    fi

    if [[ -f $target && ! -L $target && -f $staging && ! -L $staging ]]; then
        set +e
        restored_target_sha=$(sha256_file "$target")
        displaced_hash_status=$?
        restored_target_mode=$(stat -c '%a' "$target")
        displaced_mode_status=$?
        restored_stage_sha=$(sha256_file "$staging")
        exchange_status=$?
        restored_stage_mode=$(stat -c '%a' "$staging")
        restore_status=$?
        set -e
        if [[ $displaced_hash_status -eq 0 && $displaced_mode_status -eq 0 && \
              $exchange_status -eq 0 && $restore_status -eq 0 && \
              $restored_target_sha == "$displaced_sha" && \
              $restored_target_mode == "$displaced_mode" && \
              $restored_stage_sha == "$expected_sha" && \
              $restored_stage_mode == "${mode#0}" ]]; then
            if ! rm -f -- "$staging"; then
                runtime_error "managed target was restored, but staging cleanup failed: $staging"
                return $?
            fi
            runtime_error "managed target changed concurrently before atomic exchange: $target"
            return $?
        fi
    fi
    runtime_error "managed target changed concurrently; recovery bytes are retained at: $staging"
    return $?
}

discard_displaced_target() {
    local displaced=$1
    local expected_sha=$2
    local expected_mode=$3
    local actual_sha
    local actual_mode

    ensure_no_symlink_components "$displaced" || return $?
    [[ -f $displaced && ! -L $displaced ]] || \
        runtime_error "displaced managed target is unsafe or missing: $displaced" || return $?
    actual_sha=$(sha256_file "$displaced") || return $?
    actual_mode=$(stat -c '%a' "$displaced") || \
        runtime_error "failed to read displaced managed target mode: $displaced" || return $?
    [[ $actual_sha == "$expected_sha" && $actual_mode == "$expected_mode" ]] || \
        runtime_error "displaced managed target changed before cleanup; retained at: $displaced" || return $?
    if ! rm -f -- "$displaced"; then
        runtime_error "failed to remove verified displaced managed target: $displaced"
        return $?
    fi
    [[ ! -e $displaced && ! -L $displaced ]] || \
        runtime_error "displaced managed target still exists after cleanup: $displaced"
}

with_managed_target_lock() {
    local target=$1
    shift
    local target_id
    local lock_file
    local lock_fd
    local command_status
    local lock_identity
    local descriptor_identity

    target_id=$(sha256_text "$target") || \
        runtime_error "failed to derive managed target lock id: $target" || return $?
    ensure_directory "$MANAGED_LOCK_ROOT" || return $?
    lock_file="${MANAGED_LOCK_ROOT}/${target_id}.lock"
    ensure_no_symlink_components "$lock_file" || return $?
    if [[ -e $lock_file || -L $lock_file ]]; then
        [[ -f $lock_file && ! -L $lock_file ]] || \
            runtime_error "managed target lock is not a regular file: $lock_file" || return $?
    fi
    if ! exec {lock_fd}>> "$lock_file"; then
        runtime_error "failed to open managed target lock: $lock_file"
        return $?
    fi
    ensure_no_symlink_components "$lock_file" || {
        exec {lock_fd}>&-
        return 1
    }
    [[ -f $lock_file && ! -L $lock_file ]] || {
        exec {lock_fd}>&-
        runtime_error "managed target lock became unsafe: $lock_file"
        return $?
    }
    if ! flock -x "$lock_fd"; then
        exec {lock_fd}>&-
        runtime_error "failed to acquire managed target lock: $lock_file"
        return $?
    fi
    lock_identity=$(stat -Lc '%d:%i' -- "$lock_file") || {
        flock -u "$lock_fd" || true
        exec {lock_fd}>&-
        runtime_error "failed to identify managed target lock path: $lock_file"
        return $?
    }
    descriptor_identity=$(stat -Lc '%d:%i' -- "/proc/$$/fd/${lock_fd}") || {
        flock -u "$lock_fd" || true
        exec {lock_fd}>&-
        runtime_error "failed to identify managed target lock descriptor: $lock_file"
        return $?
    }
    [[ $lock_identity == "$descriptor_identity" ]] || {
        flock -u "$lock_fd" || true
        exec {lock_fd}>&-
        runtime_error "managed target lock path changed while acquiring it: $lock_file"
        return $?
    }
    if "$@"; then
        command_status=0
    else
        command_status=$?
    fi
    flock -u "$lock_fd" || {
        exec {lock_fd}>&-
        runtime_error "failed to release managed target lock: $lock_file"
        return $?
    }
    exec {lock_fd}>&-
    return "$command_status"
}

install_managed_asset() {
    local source=$1
    local source_id=$2
    local target=$3
    local mode=$4
    local target_id
    local ledger
    local intent
    local source_sha
    local target_sha=
    local target_mode=
    local target_present=false
    local recorded_sha=
    local displaced_target=
    local intent_present=false
    local recovering_origin=false
    local intent_planned_sha=
    local intent_planned_mode=
    local intent_origin_state=
    local intent_origin_backup=
    local intent_origin_sha=
    local intent_origin_mode=
    local publication_mode=exclusive
    local origin_state=installer-created
    local origin_backup=
    local origin_sha=
    local origin_mode=

    [[ -f $source && ! -L $source ]] || \
        runtime_error "managed source is unavailable or unsafe: $source" || return $?
    ensure_regular_target_or_absent "$target" || return $?

    source_sha=$(sha256_file "$source") || \
        runtime_error "failed to hash managed source: $source" || return $?
    target_id=$(sha256_text "$target") || \
        runtime_error "failed to derive managed target id: $target" || return $?
    ledger="${MANAGED_STATE_ROOT}/${target_id}.json"
    intent="${MANAGED_ORIGIN_ROOT}/${target_id}.json"

    if [[ -e $ledger || -L $ledger ]]; then
        validate_owner_record "$ledger" "$target" "$source_id" || return $?
        recorded_sha=$(jq -r '.contentSha256' "$ledger") || \
            runtime_error "failed to read managed ownership record: $ledger" || return $?
        origin_state=$(jq -r '.origin.state' "$ledger") || return $?
        origin_backup=$(jq -r '.origin.backup // ""' "$ledger") || return $?
        origin_sha=$(jq -r '.origin.contentSha256 // ""' "$ledger") || return $?
        origin_mode=$(jq -r '.origin.mode // ""' "$ledger") || return $?
        publication_mode=update
    fi

    if [[ -e $intent || -L $intent ]]; then
        load_owner_intent \
            "$intent" "$target" "$source_id" \
            intent_planned_sha intent_planned_mode \
            intent_origin_state intent_origin_backup intent_origin_sha intent_origin_mode || return $?
        intent_present=true
        if [[ -n $recorded_sha ]]; then
            validate_origin_fields \
                "$intent" "$origin_state" "$origin_backup" "$origin_sha" "$origin_mode" || return $?
        else
            origin_state=$intent_origin_state
            origin_backup=$intent_origin_backup
            origin_sha=$intent_origin_sha
            origin_mode=$intent_origin_mode
            recovering_origin=true
        fi
    fi

    if [[ -e $target ]]; then
        target_present=true
        stable_regular_file_snapshot "$target" target_sha target_mode || return $?
        if [[ $recovering_origin == true ]]; then
            validate_recoverable_target \
                "$target" "$intent_planned_sha" "$intent_planned_mode" \
                "$origin_state" "$origin_sha" "$origin_mode" \
                "$target_sha" "$target_mode" || return $?
        elif [[ -z $recorded_sha ]]; then
            backup_foreign_target \
                "$target" "$target_sha" "$target_mode" origin_backup || return $?
            origin_state=preexisting
            origin_sha=$target_sha
            origin_mode=$target_mode
        fi
    elif [[ $recovering_origin == true ]]; then
        validate_recoverable_target \
            "$target" "$intent_planned_sha" "$intent_planned_mode" \
            "$origin_state" "$origin_sha" "$origin_mode" "" "" || return $?
    fi

    if [[ $intent_present == false ]]; then
        publish_owner_intent \
            "$intent" "$target" "$source_id" "$source_sha" "$mode" \
            "$origin_state" "$origin_backup" "$origin_sha" "$origin_mode" || return $?
        intent_present=true
    fi

    if [[ $target_present == true ]] && cmp -s -- "$source" "$target" && \
       [[ $target_sha == "$source_sha" && $target_mode == "${mode#0}" ]]; then
        write_owner_record \
            "$ledger" "$target" "$source_id" "$source_sha" "$mode" \
            "$origin_state" "$origin_backup" "$origin_sha" "$origin_mode" \
            "$publication_mode" || return $?
        validate_owner_record_current "$ledger" || return $?
        printf 'managed-file\t%s\tunchanged\n' "$target"
        return
    fi
    if [[ $target_present == true && -n $recorded_sha && $target_sha != "$recorded_sha" ]]; then
        backup_foreign_target "$target" "$target_sha" "$target_mode" || return $?
    fi

    materialize_managed_asset \
        "$source" "$target" "$mode" "$source_sha" \
        "$target_present" "$target_sha" "$target_mode" displaced_target || return $?
    write_owner_record \
        "$ledger" "$target" "$source_id" "$source_sha" "$mode" \
        "$origin_state" "$origin_backup" "$origin_sha" "$origin_mode" \
        "$publication_mode" || return $?
    validate_owner_record_current "$ledger" || return $?
    if [[ -n $displaced_target ]]; then
        discard_displaced_target \
            "$displaced_target" "$target_sha" "$target_mode" || return $?
    fi
    printf 'managed-file\t%s\tinstalled\n' "$target"
}

install_config_asset() {
    local source=$1
    local source_id=$2
    local target=$3
    local target_id
    local ledger
    local intent
    local actual_sha
    local actual_mode
    local recorded_sha=
    local intent_present=false
    local recovering_origin=false
    local intent_planned_sha=
    local intent_planned_mode=
    local intent_origin_state=
    local intent_origin_backup=
    local intent_origin_sha=
    local intent_origin_mode=
    local publication_mode=exclusive
    local origin_state=installer-created
    local origin_backup=
    local origin_sha=
    local origin_mode=
    local displaced_target=

    [[ -f $source && ! -L $source ]] || \
        runtime_error "configuration seed is unavailable or unsafe: $source" || return $?
    ensure_regular_target_or_absent "$target" || return $?

    if [[ ! -e $target ]]; then
        install_managed_asset "$source" "$source_id" "$target" 0600
        return
    fi

    stable_regular_file_snapshot "$target" actual_sha actual_mode || return $?
    target_id=$(sha256_text "$target") || \
        runtime_error "failed to derive configuration target id: $target" || return $?
    ledger="${MANAGED_STATE_ROOT}/${target_id}.json"
    intent="${MANAGED_ORIGIN_ROOT}/${target_id}.json"
    if [[ -e $ledger || -L $ledger ]]; then
        validate_owner_record "$ledger" "$target" "$source_id" || return $?
        recorded_sha=$(jq -r '.contentSha256' "$ledger") || return $?
        origin_state=$(jq -r '.origin.state' "$ledger") || return $?
        origin_backup=$(jq -r '.origin.backup // ""' "$ledger") || return $?
        origin_sha=$(jq -r '.origin.contentSha256 // ""' "$ledger") || return $?
        origin_mode=$(jq -r '.origin.mode // ""' "$ledger") || return $?
        publication_mode=update
    fi

    if [[ -e $intent || -L $intent ]]; then
        load_owner_intent \
            "$intent" "$target" "$source_id" \
            intent_planned_sha intent_planned_mode \
            intent_origin_state intent_origin_backup intent_origin_sha intent_origin_mode || return $?
        intent_present=true
        if [[ -n $recorded_sha ]]; then
            validate_origin_fields \
                "$intent" "$origin_state" "$origin_backup" "$origin_sha" "$origin_mode" || return $?
        else
            origin_state=$intent_origin_state
            origin_backup=$intent_origin_backup
            origin_sha=$intent_origin_sha
            origin_mode=$intent_origin_mode
            recovering_origin=true
        fi
    fi

    if [[ -n $recorded_sha ]]; then
        if [[ $actual_sha != "$recorded_sha" || $actual_mode != 600 ]]; then
            backup_foreign_target "$target" "$actual_sha" "$actual_mode" || return $?
        fi
    elif [[ $recovering_origin == true ]]; then
        validate_recoverable_target \
            "$target" "$intent_planned_sha" "$intent_planned_mode" \
            "$origin_state" "$origin_sha" "$origin_mode" \
            "$actual_sha" "$actual_mode" || return $?
    else
        backup_foreign_target \
            "$target" "$actual_sha" "$actual_mode" origin_backup || return $?
        origin_state=preexisting
        origin_sha=$actual_sha
        origin_mode=$actual_mode
    fi

    if [[ $intent_present == false ]]; then
        publish_owner_intent \
            "$intent" "$target" "$source_id" "$actual_sha" 0600 \
            "$origin_state" "$origin_backup" "$origin_sha" "$origin_mode" || return $?
        intent_present=true
    fi

    if [[ -n $recorded_sha && $actual_sha == "$recorded_sha" && $actual_mode == 600 ]]; then
        validate_owner_record_current "$ledger" || return $?
        printf 'managed-file\t%s\tunchanged\n' "$target"
        return
    fi

    materialize_managed_asset \
        "$target" "$target" 0600 "$actual_sha" \
        true "$actual_sha" "$actual_mode" displaced_target || return $?
    write_owner_record \
        "$ledger" "$target" "$source_id" "$actual_sha" 0600 \
        "$origin_state" "$origin_backup" "$origin_sha" "$origin_mode" \
        "$publication_mode" || return $?
    validate_owner_record_current "$ledger" || return $?
    discard_displaced_target \
        "$displaced_target" "$actual_sha" "$actual_mode" || return $?
    printf 'managed-file\t%s\tpreserved\n' "$target"
}

report_future_assets() {
    printf 'future-asset\t%s\ttracked source; host copy not installed (Task 5 transaction pending)\n' \
        'integrations/pi/models.json' \
        'integrations/pi/bin/fluxibri-local-llama' \
        'integrations/pi/bin/pi-local' \
        'integrations/pi/bin/pi-safe' \
        'infra/systemd/fluxibri-local-llama.service.in'
}

command_preflight() {
    local tool
    local mv_help
    local -a required_tools=(
        awk
        basename
        bash
        cat
        chmod
        cmake
        cmp
        cp
        crontab
        curl
        date
        dirname
        find
        flock
        ninja
        git
        grep
        hostname
        jq
        ln
        mkdir
        mktemp
        mv
        node
        npm
        rm
        sha256sum
        sort
        stat
        systemctl
    )
    local -a missing=()

    [[ $# -eq 0 ]] || usage_error 'preflight accepts no arguments' || return $?
    for tool in "${required_tools[@]}"; do
        command -v "$tool" >/dev/null 2>&1 || missing+=("$tool")
    done
    if [[ ${#missing[@]} -gt 0 ]]; then
        printf 'missing-tool\t%s\n' "${missing[@]}"
        return 1
    fi
    mv_help=$(mv --help 2>&1) || \
        runtime_error 'mv capability discovery failed' || return $?
    if ! grep -Fq -- '--exchange' <<< "$mv_help" || \
       ! grep -Fq -- 'none-fail' <<< "$mv_help"; then
        runtime_error 'mv lacks required atomic exchange/create-exclusive capabilities'
        return $?
    fi
    if ! systemctl --user show-environment >/dev/null 2>&1; then
        runtime_error 'systemd user manager is not reachable without sudo'
        return $?
    fi
    printf 'preflight\tready\n'
}

command_install() {
    local dry_run=false
    local source
    local source_id
    local target
    local mode
    local -a sources=(
        "$CONFIG_EXAMPLE"
        "$LOCAL_SETTINGS_SOURCE"
        "$LOCAL_PROMPT_SOURCE"
        "$SAFE_SETTINGS_SOURCE"
    )
    local -a source_ids=(
        'config/local/pi-agent.env.example'
        'integrations/pi/settings/local.json'
        'integrations/pi/APPEND_SYSTEM.md'
        'integrations/pi/settings/safe.json'
    )
    local -a targets=(
        "$CONFIG_FILE"
        "$LOCAL_SETTINGS"
        "$LOCAL_PROMPT"
        "$SAFE_SETTINGS"
    )
    local -a modes=(0600 0644 0644 0644)
    local index

    if [[ $# -eq 1 && $1 == --dry-run ]]; then
        dry_run=true
    elif [[ $# -ne 0 ]]; then
        usage_error 'install accepts only --dry-run' || return $?
    fi

    ensure_no_symlink_components "$MANAGED_STATE_ROOT" || return $?
    ensure_no_symlink_components "$MANAGED_BACKUP_ROOT" || return $?
    ensure_no_symlink_components "$MANAGED_ORIGIN_ROOT" || return $?
    ensure_no_symlink_components "$MANAGED_LOCK_ROOT" || return $?
    for index in "${!sources[@]}"; do
        source=${sources[$index]}
        target=${targets[$index]}
        [[ -f $source && ! -L $source ]] || \
            runtime_error "managed source is unavailable or unsafe: $source" || return $?
        ensure_regular_target_or_absent "$target" || return $?
    done

    if [[ $dry_run == true ]]; then
        for index in "${!sources[@]}"; do
            source=${sources[$index]}
            source_id=${source_ids[$index]}
            target=${targets[$index]}
            mode=${modes[$index]}
            if [[ $target == "$CONFIG_FILE" && ( -e $target || -L $target ) ]]; then
                printf 'managed-file\t%s\twould preserve and secure existing configuration\n' "$target"
            elif [[ $target == "$CONFIG_FILE" ]]; then
                printf 'managed-file\t%s\twould seed from %s\n' "$target" "$source_id"
            else
                printf 'managed-file\t%s\twould install from %s\n' "$target" "$source_id"
            fi
        done
        report_future_assets
        return 0
    fi

    for index in "${!sources[@]}"; do
        source=${sources[$index]}
        source_id=${source_ids[$index]}
        target=${targets[$index]}
        mode=${modes[$index]}
        if [[ $target == "$CONFIG_FILE" ]]; then
            with_managed_target_lock \
                "$target" install_config_asset "$source" "$source_id" "$target" || return $?
        else
            with_managed_target_lock \
                "$target" install_managed_asset "$source" "$source_id" "$target" "$mode" || return $?
        fi
    done
    report_future_assets
}

validate_existing_inventory() {
    local inventory_file=${1:-$INVENTORY_FILE}
    local current_host
    local captured_host
    local content_path
    local content_sha
    local absolute_content
    local actual_sha
    local validated_sha
    local entry_rows

    ensure_no_symlink_components "$inventory_file" || return $?
    [[ -f $inventory_file && ! -L $inventory_file ]] || \
        runtime_error "legacy inventory is not a regular file: $inventory_file" || return $?
    jq -e \
        --arg desktop_prefix "${CONFIG_HOME}/autostart/" '
        (keys == ["capturedAt", "entries", "host", "schemaVersion"]) and
        .schemaVersion == 2 and
        (.capturedAt | type == "string" and
            test("^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z$")) and
        (.host | type == "string" and length > 0 and
            (test("[[:cntrl:]]") | not)) and
        (.entries | type == "array") and
        all(.entries[];
            (keys == ["active", "contentPath", "contentSha256", "enabled", "id", "launchCommand", "source", "type"]) and
            (.type == "systemd-user-unit" or .type == "desktop-autostart" or .type == "crontab") and
            (.id | type == "string" and length > 0 and
                (test("[[:cntrl:]]") | not)) and
            (.source | type == "string" and length > 0 and
                (test("[[:cntrl:]]") | not)) and
            (.launchCommand | type == "string" and length > 0 and
                (test("[[:cntrl:]]") | not)) and
            (.enabled | type == "boolean") and
            (.active | type == "boolean") and
            (.contentSha256 | type == "string" and test("^[0-9a-f]{64}$")) and
            (.contentPath | type == "string") and
            .contentPath == ("legacy-content/" + .contentSha256) and
            (
                (.type == "systemd-user-unit" and
                    (.id | test("^[A-Za-z0-9_.@:-]+\\.service$")) and
                    .source == ("systemctl --user cat " + .id))
                or
                (.type == "desktop-autostart" and
                    (.id | test("^[^/]+\\.desktop$")) and
                    (.source == ($desktop_prefix + .id)))
                or
                (.type == "crontab" and
                    .source == "crontab -l" and
                    (.id | test("^@reboot[[:space:]]+")) and
                    .active == false)
            )
        )
    ' "$inventory_file" >/dev/null || \
        runtime_error "legacy inventory schema is invalid: $inventory_file" || return $?

    current_host=$(hostname) || \
        runtime_error 'failed to resolve current hostname for legacy inventory validation' || return $?
    captured_host=$(jq -er '.host | select(type == "string" and length > 0)' "$inventory_file") || {
        runtime_error "legacy inventory host is missing: $inventory_file"
        return $?
    }
    [[ $captured_host == "$current_host" ]] || \
        runtime_error "legacy inventory host mismatch: captured=$captured_host current=$current_host" || return $?

    local entry_type
    local entry_id
    local entry_enabled
    entry_rows=$(jq -r '.entries[] | [.type, .id, .source, .launchCommand, .enabled, .contentPath, .contentSha256] | @tsv' \
        "$inventory_file") || \
        runtime_error "failed to read legacy inventory entries: $inventory_file" || return $?
    local entry_source
    local launch_command
    while IFS=$'\t' read -r entry_type entry_id entry_source launch_command entry_enabled content_path content_sha; do
        [[ -n $content_path ]] || continue
        absolute_content="${STATE_ROOT}/${content_path}"
        ensure_no_symlink_components "$absolute_content" || return $?
        [[ -f $absolute_content && ! -L $absolute_content ]] || \
            runtime_error "legacy inventory content evidence is missing: $absolute_content" || return $?
        actual_sha=$(sha256_file "$absolute_content") || return $?
        [[ $actual_sha == "$content_sha" ]] || \
            runtime_error "legacy inventory content evidence is corrupt: $absolute_content" || return $?
        validate_inventory_sidecar_binding \
            "$entry_type" "$entry_id" "$entry_source" "$launch_command" \
            "$absolute_content" "$entry_enabled" || return $?
        validated_sha=$(sha256_file "$absolute_content") || return $?
        [[ $validated_sha == "$content_sha" ]] || \
            runtime_error "legacy inventory content evidence changed during validation: $absolute_content" || return $?
    done <<< "$entry_rows"
}

publish_content_sidecar() {
    local source_file=$1
    local content_sha=$2
    local sidecar="${LEGACY_CONTENT_ROOT}/${content_sha}"
    local staging
    local existing_sha
    local staging_sha

    ensure_no_symlink_components "$sidecar" || return $?
    if [[ -e $sidecar || -L $sidecar ]]; then
        [[ -f $sidecar && ! -L $sidecar ]] || \
            runtime_error "legacy content evidence is not a regular file: $sidecar" || return $?
        existing_sha=$(sha256_file "$sidecar") || return $?
        [[ $existing_sha == "$content_sha" ]] || \
            runtime_error "legacy content evidence hash collision: $sidecar" || return $?
        return 0
    fi

    ensure_directory "$LEGACY_CONTENT_ROOT" || return $?
    staging=$(mktemp "${LEGACY_CONTENT_ROOT}/.content.XXXXXX") || \
        runtime_error "failed to create legacy-evidence staging file: $sidecar" || return $?
    if ! cp -- "$source_file" "$staging"; then
        rm -f -- "$staging"
        runtime_error "failed to copy legacy source into evidence staging: $source_file"
        return $?
    fi
    if ! chmod 0600 "$staging"; then
        rm -f -- "$staging"
        runtime_error "failed to secure legacy-evidence staging file: $sidecar"
        return $?
    fi
    staging_sha=$(sha256_file "$staging") || {
        rm -f -- "$staging"
        return 1
    }
    [[ $staging_sha == "$content_sha" ]] || {
        rm -f -- "$staging"
        runtime_error "legacy content evidence failed verification: $source_file"
        return $?
    }
    ensure_no_symlink_components "$sidecar" || {
        rm -f -- "$staging"
        return 1
    }
    if ! ln -- "$staging" "$sidecar" 2>/dev/null; then
        rm -f -- "$staging"
        [[ -f $sidecar && ! -L $sidecar ]] || \
            runtime_error "legacy content evidence publication raced with invalid content: $sidecar" || return $?
        existing_sha=$(sha256_file "$sidecar") || return $?
        [[ $existing_sha == "$content_sha" ]] || \
            runtime_error "legacy content evidence publication raced with invalid content: $sidecar" || return $?
        return 0
    fi
    rm -f -- "$staging"
}

append_inventory_entry() {
    local entries_file=$1
    local type=$2
    local id=$3
    local source=$4
    local enabled=$5
    local active=$6
    local launch_command=$7
    local content_file=$8
    local content_sha
    local sidecar
    local published_sha

    [[ $id != *$'\n'* && $id != *$'\r'* && $id != *$'\t'* ]] || \
        runtime_error "legacy entry id contains control characters: $type" || return $?
    [[ $source != *$'\n'* && $source != *$'\r'* && $source != *$'\t'* ]] || \
        runtime_error "legacy entry source contains control characters: $type" || return $?
    [[ -n $launch_command && $launch_command != *$'\n'* && \
       $launch_command != *$'\r'* && $launch_command != *$'\t'* ]] || \
        runtime_error "legacy launch command is empty or contains control characters: $type" || return $?
    content_sha=$(sha256_file "$content_file") || return $?
    publish_content_sidecar "$content_file" "$content_sha" || return $?
    sidecar="${LEGACY_CONTENT_ROOT}/${content_sha}"
    published_sha=$(sha256_file "$sidecar") || return $?
    [[ $published_sha == "$content_sha" ]] || \
        runtime_error "published legacy evidence no longer matches its content address: $sidecar" || return $?
    validate_inventory_sidecar_binding \
        "$type" "$id" "$source" "$launch_command" "$sidecar" "$enabled" || return $?
    published_sha=$(sha256_file "$sidecar") || return $?
    [[ $published_sha == "$content_sha" ]] || \
        runtime_error "published legacy evidence changed during validation: $sidecar" || return $?
    jq -nc \
        --arg type "$type" \
        --arg id "$id" \
        --arg source "$source" \
        --arg launch_command "$launch_command" \
        --argjson enabled "$enabled" \
        --argjson active "$active" \
        --arg content_sha "$content_sha" \
        --arg content_path "legacy-content/${content_sha}" '
        {
            type: $type,
            id: $id,
            source: $source,
            launchCommand: $launch_command,
            enabled: $enabled,
            active: $active,
            contentSha256: $content_sha,
            contentPath: $content_path
        }
    ' >> "$entries_file" || \
        runtime_error "failed to append legacy inventory entry: $type $id" || return $?
}

normalize_command_token() {
    local token=$1
    local output_variable=$2

    token=${token#\"}
    token=${token#\'}
    token=${token%\"}
    token=${token%\'}
    token=${token%;}
    token=${token%\}}
    printf -v "$output_variable" '%s' "$token"
}

is_legacy_launch_token() {
    local token=$1
    local normalized
    local basename

    normalize_command_token "$token" normalized
    basename=${normalized##*/}
    case "$basename" in
        pi-agent|start-pi-agent|llama-server)
            return 0
            ;;
    esac
    [[ $normalized == */pi-agent/* ]]
}

has_legacy_command_token() {
    local command_text=$1
    local token
    local candidate
    local basename
    local index=0
    local shell_command_string=false
    local -a tokens=()

    # systemctl serializes ExecStart as `{ path=... ; argv[]=... ; ... }`.
    # Classify the effective argv, not arbitrary unit text or argument paths.
    if [[ $command_text == *'argv[]='* ]]; then
        command_text=${command_text#*'argv[]='}
        command_text=${command_text%%' ;'*}
    fi
    command_text=${command_text#@reboot}
    command_text=${command_text#${command_text%%[![:space:]]*}}
    local IFS=$' \t'
    read -r -a tokens <<< "$command_text"
    [[ ${#tokens[@]} -gt 0 ]] || return 1

    while (( index < ${#tokens[@]} )); do
        token=${tokens[$index]}
        normalize_command_token "$token" candidate
        # A leading '-' is systemd's ignore-failure executable prefix. It is
        # meaningful only on the first executable, never on later options.
        if (( index == 0 )); then
            candidate=${candidate#-}
        fi
        if [[ $candidate == env || $candidate == /usr/bin/env ]]; then
            index=$((index + 1))
            while (( index < ${#tokens[@]} )); do
                normalize_command_token "${tokens[$index]}" candidate
                if [[ $candidate == -i || $candidate == --ignore-environment || \
                      $candidate == -- ]]; then
                    index=$((index + 1))
                elif [[ $candidate =~ ^[A-Za-z_][A-Za-z0-9_]*= ]]; then
                    index=$((index + 1))
                elif [[ $candidate == -* ]]; then
                    return 1
                else
                    break
                fi
            done
            continue
        fi
        if [[ $candidate == nohup || $candidate == */nohup || \
              $candidate == setsid || $candidate == */setsid ]]; then
            index=$((index + 1))
            if (( index < ${#tokens[@]} )); then
                normalize_command_token "${tokens[$index]}" candidate
                if [[ $candidate == -- ]]; then
                    index=$((index + 1))
                elif [[ $candidate == -* ]]; then
                    return 1
                fi
            fi
            continue
        fi
        break
    done
    (( index < ${#tokens[@]} )) || return 1
    is_legacy_launch_token "$candidate" && return 0

    basename=${candidate##*/}
    case "$basename" in
        sh|bash|dash|zsh)
            index=$((index + 1))
            while (( index < ${#tokens[@]} )); do
                token=${tokens[$index]}
                normalize_command_token "$token" candidate
                if [[ $candidate == -- ]]; then
                    index=$((index + 1))
                    break
                elif [[ $candidate =~ ^-[abefhkmnptuvxBCEHPTl]*c[abefhkmnptuvxBCEHPTl]*$ ]]; then
                    shell_command_string=true
                    index=$((index + 1))
                    break
                elif [[ $candidate =~ ^-[abefhkmnptuvxBCEHPTl]+$ || $candidate == --login ]]; then
                    index=$((index + 1))
                elif [[ $candidate == -* ]]; then
                    return 1
                else
                    break
                fi
            done
            (( index < ${#tokens[@]} )) || return 1
            normalize_command_token "${tokens[$index]}" candidate
            if [[ $shell_command_string == true && $candidate == exec ]]; then
                index=$((index + 1))
                (( index < ${#tokens[@]} )) || return 1
                normalize_command_token "${tokens[$index]}" candidate
            fi
            is_legacy_launch_token "$candidate"
            return $?
            ;;
        python|python[0-9]*|node)
            index=$((index + 1))
            (( index < ${#tokens[@]} )) || return 1
            normalize_command_token "${tokens[$index]}" candidate
            [[ $candidate != -* ]] || return 1
            is_legacy_launch_token "$candidate"
            return $?
            ;;
    esac
    return 1
}

canonicalize_systemd_execstart() {
    local serialized=$1
    local output_variable=$2
    local remaining
    local canonical
    local count=0

    [[ $serialized != *$'\n'* && $serialized != *$'\r'* && $serialized != *$'\t'* ]] || \
        runtime_error 'systemd effective ExecStart contains unsupported control characters' || return $?
    serialized=${serialized#"${serialized%%[![:space:]]*}"}
    serialized=${serialized%"${serialized##*[![:space:]]}"}
    [[ -n $serialized && $serialized != '[]' ]] || return 3

    if [[ $serialized == *'argv[]='* ]]; then
        remaining=$serialized
        while [[ $remaining == *'argv[]='* ]]; do
            count=$((count + 1))
            remaining=${remaining#*'argv[]='}
        done
        [[ $count -eq 1 ]] || \
            runtime_error "systemd effective ExecStart is ambiguous: found $count command serializations" || return $?
        canonical=${serialized#*'argv[]='}
        [[ $canonical == *' ;'* ]] || \
            runtime_error 'systemd effective ExecStart serialization has no bounded argv field' || return $?
        canonical=${canonical%%' ;'*}
    else
        [[ $serialized != *'{'* && $serialized != *'}'* ]] || \
            runtime_error 'systemd effective ExecStart serialization has no argv field' || return $?
        canonical=$serialized
    fi
    canonical=${canonical#"${canonical%%[![:space:]]*}"}
    canonical=${canonical%"${canonical##*[![:space:]]}"}
    [[ -n $canonical ]] || \
        runtime_error 'systemd effective ExecStart resolved to an empty command' || return $?
    printf -v "$output_variable" '%s' "$canonical"
}

resolve_systemd_snapshot_execstart() {
    local source_file=$1
    local output_variable=$2
    local line
    local command_text
    local -a effective_commands=()

    while IFS= read -r line || [[ -n $line ]]; do
        [[ $line =~ ^[[:space:]]*ExecStart[[:space:]]*= ]] || continue
        command_text=${line#*=}
        command_text=${command_text#"${command_text%%[![:space:]]*}"}
        command_text=${command_text%"${command_text##*[![:space:]]}"}
        if [[ -z $command_text ]]; then
            effective_commands=()
        else
            effective_commands+=("$command_text")
        fi
    done < "$source_file"
    [[ ${#effective_commands[@]} -eq 1 ]] || \
        runtime_error "systemd snapshot does not resolve to exactly one ExecStart command: $source_file" || return $?
    printf -v "$output_variable" '%s' "${effective_commands[0]}"
}

has_desktop_legacy_evidence() {
    local source_file=$1
    local line
    local command_text

    while IFS= read -r line || [[ -n $line ]]; do
        [[ $line =~ ^[[:space:]]*Exec[[:space:]]*= ]] || continue
        command_text=${line#*=}
        has_legacy_command_token "$command_text" && return 0
    done < "$source_file"
    return 1
}

has_legacy_runtime_text_evidence() {
    local value=$1

    has_legacy_command_token "$value"
}

validate_inventory_sidecar_binding() {
    local entry_type=$1
    local entry_id=$2
    local entry_source=$3
    local launch_command=$4
    local sidecar=$5
    local entry_enabled=$6
    local line
    local sidecar_command
    local command_matches=0
    local expected_cron_command
    local enablement_status
    local sidecar_enabled=true

    case "$entry_type" in
        systemd-user-unit)
            [[ $entry_source == "systemctl --user cat $entry_id" ]] || \
                runtime_error "systemd inventory source identity does not match its unit: $entry_id" || return $?
            has_legacy_command_token "$launch_command" || \
                runtime_error "systemd inventory has no effective legacy launch command: $entry_id" || return $?
            resolve_systemd_snapshot_execstart "$sidecar" sidecar_command || return $?
            [[ $sidecar_command == "$launch_command" ]] || \
                runtime_error "systemd launch command is not exactly bound to its sealed snapshot: $entry_id" || return $?
            ;;
        desktop-autostart)
            has_legacy_command_token "$launch_command" || \
                runtime_error "desktop inventory has no effective legacy launch command: $entry_id" || return $?
            has_desktop_legacy_evidence "$sidecar" || \
                runtime_error "desktop inventory sidecar has no launch-command evidence: $sidecar" || return $?
            while IFS= read -r line || [[ -n $line ]]; do
                [[ $line =~ ^[[:space:]]*Exec[[:space:]]*= ]] || continue
                sidecar_command=${line#*=}
                [[ $sidecar_command == "$launch_command" ]] && command_matches=$((command_matches + 1))
            done < "$sidecar"
            [[ $command_matches -eq 1 ]] || \
                runtime_error "desktop launch command is not uniquely bound to its sidecar: $entry_id" || return $?
            set +e
            grep -Eqi \
                '^[[:space:]]*(Hidden[[:space:]]*=[[:space:]]*true|X-GNOME-Autostart-enabled[[:space:]]*=[[:space:]]*false)[[:space:]]*$' \
                "$sidecar"
            enablement_status=$?
            set -e
            if [[ $enablement_status -eq 0 ]]; then
                sidecar_enabled=false
            elif [[ $enablement_status -ne 1 ]]; then
                runtime_error "failed to validate desktop enablement evidence: $sidecar"
                return $?
            fi
            [[ $entry_enabled == "$sidecar_enabled" ]] || \
                runtime_error "desktop enablement is not bound to its sealed sidecar: $entry_id" || return $?
            ;;
        crontab)
            [[ $entry_id == @reboot[[:space:]]* ]] || \
                runtime_error "crontab inventory id is not an @reboot command: $entry_id" || return $?
            has_legacy_runtime_text_evidence "$launch_command" || \
                runtime_error "crontab inventory id has no launch-command evidence: $entry_id" || return $?
            expected_cron_command=${entry_id#@reboot}
            expected_cron_command=${expected_cron_command#${expected_cron_command%%[![:space:]]*}}
            [[ $launch_command == "$expected_cron_command" ]] || \
                runtime_error "crontab launch command is not bound to its id: $entry_id" || return $?
            grep -Fqx -- "$entry_id" "$sidecar" || \
                runtime_error "crontab inventory id is not bound to its sidecar: $entry_id" || return $?
            ;;
        *)
            runtime_error "unsupported legacy inventory entry type: $entry_type"
            return $?
            ;;
    esac
}

query_systemd_boolean() {
    local action=$1
    local unit=$2
    local result_variable=$3
    local output
    local status
    local value

    set +e
    output=$(systemctl --user "$action" "$unit" 2>&1)
    status=$?
    set -e
    [[ $output != *$'\n'* && -n $output ]] || \
        runtime_error "systemctl $action returned an ambiguous state for $unit" || return $?
    value=${output,,}

    case "$action:$value:$status" in
        is-enabled:enabled:0|is-enabled:enabled-runtime:0|is-enabled:linked:0|\
        is-enabled:linked-runtime:0|is-enabled:alias:0)
            printf -v "$result_variable" '%s' true
            ;;
        is-enabled:disabled:1|is-enabled:static:1|is-enabled:indirect:1|\
        is-enabled:generated:1|is-enabled:transient:1|is-enabled:masked:1|\
        is-enabled:masked-runtime:1)
            printf -v "$result_variable" '%s' false
            ;;
        is-active:active:0)
            printf -v "$result_variable" '%s' true
            ;;
        is-active:inactive:3|is-active:failed:3|is-active:deactivating:3)
            printf -v "$result_variable" '%s' false
            ;;
        *)
            runtime_error "systemctl $action failed or returned an unknown state for $unit: status=$status state=$output"
            return $?
            ;;
    esac
}

command_inventory_legacy() {
    local dry_run=false
    local staging_dir
    local entries_file
    local inventory_staging
    local crontab_snapshot
    local crontab_error
    local unit_list
    local unit_candidates
    local unit_sorted
    local desktop_candidates
    local desktop_sorted
    local autostart_root="${CONFIG_HOME}/autostart"
    local command_status
    local evidence_status
    local unit
    local source
    local source_identity
    local launch_command
    local probe_command
    local probe_serialized
    local effective_serialized
    local snapshot_command
    local systemd_cat
    local systemd_cat_after
    local fragment_path
    local enabled
    local active
    local desktop_id
    local desktop_exec_count
    local desktop_snapshot
    local desktop_source_sha_before
    local desktop_source_mode_before
    local desktop_source_sha_after
    local desktop_source_mode_after
    local desktop_snapshot_sha_before
    local desktop_snapshot_mode_before
    local desktop_snapshot_sha_after
    local desktop_snapshot_mode_after
    local line
    local captured_at
    local captured_host
    local publish_status
    local -a units=()

    if [[ $# -eq 1 && $1 == --dry-run ]]; then
        dry_run=true
    elif [[ $# -ne 0 ]]; then
        usage_error 'inventory-legacy accepts only --dry-run' || return $?
    fi

    if [[ $dry_run == true ]]; then
        if [[ -e $INVENTORY_FILE || -L $INVENTORY_FILE ]]; then
            validate_existing_inventory || return $?
            printf 'legacy-inventory\t%s\twould preserve existing immutable snapshot\n' "$INVENTORY_FILE"
        else
            printf 'legacy-inventory\t%s\twould capture evidence-based legacy state\n' "$INVENTORY_FILE"
        fi
        return 0
    fi

    if [[ -e $INVENTORY_FILE || -L $INVENTORY_FILE ]]; then
        validate_existing_inventory
        return
    fi

    ensure_directory "$STATE_ROOT" || return $?
    if [[ -e $INVENTORY_FILE || -L $INVENTORY_FILE ]]; then
        validate_existing_inventory
        return
    fi

    staging_dir=$(mktemp -d "${STATE_ROOT}/.legacy-inventory.XXXXXX") || \
        runtime_error 'failed to create legacy-inventory staging directory' || return $?
    entries_file="${staging_dir}/entries.jsonl"
    inventory_staging="${staging_dir}/legacy-autostart.json"
    crontab_snapshot="${staging_dir}/crontab"
    crontab_error="${staging_dir}/crontab.error"
    unit_list="${staging_dir}/systemd-unit-files"
    unit_candidates="${staging_dir}/systemd-unit-candidates"
    unit_sorted="${staging_dir}/systemd-unit-sorted"
    desktop_candidates="${staging_dir}/desktop-candidates"
    desktop_sorted="${staging_dir}/desktop-sorted"
    if ! : > "$entries_file"; then
        rm -rf -- "$staging_dir"
        runtime_error 'failed to initialize legacy-inventory entry staging'
        return $?
    fi

    if ! systemctl --user list-unit-files --type=service --no-legend --no-pager > "$unit_list" 2>&1; then
        rm -rf -- "$staging_dir"
        runtime_error 'failed to enumerate systemd user unit files; legacy inventory was not sealed'
        return $?
    fi
    if ! awk '$1 ~ /^[A-Za-z0-9_.@:-]+\.service$/ { print $1 }' \
        "$unit_list" > "$unit_candidates"; then
        rm -rf -- "$staging_dir"
        runtime_error 'failed to parse systemd user unit discovery; legacy inventory was not sealed'
        return $?
    fi
    if ! LC_ALL=C sort -u "$unit_candidates" > "$unit_sorted"; then
        rm -rf -- "$staging_dir"
        runtime_error 'failed to sort systemd user unit discovery; legacy inventory was not sealed'
        return $?
    fi
    if ! mapfile -t units < "$unit_sorted"; then
        rm -rf -- "$staging_dir"
        runtime_error 'failed to load sorted systemd user unit discovery'
        return $?
    fi
    for unit in "${units[@]}"; do
        [[ $unit != fluxibri-local-llama.service ]] || continue
        set +e
        probe_serialized=$(systemctl --user show --property=ExecStart --value "$unit" 2>&1)
        command_status=$?
        set -e
        if [[ $command_status -ne 0 ]]; then
            rm -rf -- "$staging_dir"
            runtime_error "failed to resolve an unambiguous effective ExecStart for user unit: $unit"
            return $?
        fi
        set +e
        canonicalize_systemd_execstart "$probe_serialized" probe_command
        evidence_status=$?
        set -e
        if [[ $evidence_status -eq 3 ]]; then
            continue
        elif [[ $evidence_status -ne 0 ]]; then
            rm -rf -- "$staging_dir"
            runtime_error "failed to resolve exactly one effective systemd ExecStart: $unit"
            return $?
        fi
        set +e
        has_legacy_command_token "$probe_command"
        evidence_status=$?
        set -e
        if [[ $evidence_status -eq 1 ]]; then
            continue
        elif [[ $evidence_status -ne 0 ]]; then
            rm -rf -- "$staging_dir"
            runtime_error "failed to inspect effective systemd ExecStart: $unit"
            return $?
        fi
        set +e
        fragment_path=$(systemctl --user show --property=FragmentPath --value "$unit" 2>&1)
        command_status=$?
        set -e
        if [[ $command_status -ne 0 || -z $fragment_path || $fragment_path == *$'\n'* || \
              $fragment_path == *$'\r'* || $fragment_path == *$'\t'* || \
              $fragment_path != /* || $fragment_path == *\\* || \
              "/${fragment_path#/}/" == *'//'* || \
              "/${fragment_path#/}/" == *'/../'* || \
              "/${fragment_path#/}/" == *'/./'* ]]; then
            rm -rf -- "$staging_dir"
            runtime_error "failed to resolve a safe FragmentPath for legacy user unit: $unit"
            return $?
        fi
        ensure_no_symlink_components "$fragment_path" || {
            rm -rf -- "$staging_dir"
            return 1
        }
        [[ -f $fragment_path && ! -L $fragment_path && \
           ${fragment_path##*/} == "$unit" ]] || {
            rm -rf -- "$staging_dir"
            runtime_error "systemd FragmentPath is not a bound regular file for $unit: $fragment_path"
            return $?
        }
        systemd_cat="${staging_dir}/systemd-cat-${unit}"
        systemd_cat_after="${staging_dir}/systemd-cat-after-${unit}"
        if ! systemctl --user cat "$unit" > "$systemd_cat" 2>&1; then
            rm -rf -- "$staging_dir"
            runtime_error "failed to capture systemd unit before effective ExecStart observation: $unit"
            return $?
        fi
        [[ -s $systemd_cat && -f $systemd_cat && ! -L $systemd_cat ]] || {
            rm -rf -- "$staging_dir"
            runtime_error "systemd cat returned no regular content evidence: $unit"
            return $?
        }
        set +e
        effective_serialized=$(systemctl --user show --property=ExecStart --value "$unit" 2>&1)
        command_status=$?
        set -e
        if [[ $command_status -ne 0 ]]; then
            rm -rf -- "$staging_dir"
            runtime_error "failed to observe effective ExecStart inside stable snapshot: $unit"
            return $?
        fi
        set +e
        canonicalize_systemd_execstart "$effective_serialized" launch_command
        evidence_status=$?
        set -e
        if [[ $evidence_status -ne 0 ]]; then
            rm -rf -- "$staging_dir"
            runtime_error "effective ExecStart became empty or ambiguous during observation: $unit"
            return $?
        fi
        if ! systemctl --user cat "$unit" > "$systemd_cat_after" 2>&1; then
            rm -rf -- "$staging_dir"
            runtime_error "failed to capture systemd unit after effective ExecStart observation: $unit"
            return $?
        fi
        [[ -s $systemd_cat_after && -f $systemd_cat_after && ! -L $systemd_cat_after ]] || {
            rm -rf -- "$staging_dir"
            runtime_error "second systemd cat returned no regular content evidence: $unit"
            return $?
        }
        if ! cmp -s -- "$systemd_cat" "$systemd_cat_after"; then
            rm -rf -- "$staging_dir"
            runtime_error "systemd unit or drop-ins changed during ExecStart observation: $unit"
            return $?
        fi
        [[ $probe_command == "$launch_command" ]] || {
            rm -rf -- "$staging_dir"
            runtime_error "effective ExecStart changed during systemd observation: $unit"
            return $?
        }
        resolve_systemd_snapshot_execstart "$systemd_cat" snapshot_command || {
            rm -rf -- "$staging_dir"
            return 1
        }
        [[ $snapshot_command == "$launch_command" ]] || {
            rm -rf -- "$staging_dir"
            runtime_error "effective ExecStart is not bound to captured unit and drop-ins: $unit"
            return $?
        }
        source_identity="systemctl --user cat $unit"
        query_systemd_boolean is-enabled "$unit" enabled || {
            rm -rf -- "$staging_dir"
            return 1
        }
        query_systemd_boolean is-active "$unit" active || {
            rm -rf -- "$staging_dir"
            return 1
        }
        append_inventory_entry \
            "$entries_file" systemd-user-unit "$unit" "$source_identity" \
            "$enabled" "$active" "$launch_command" "$systemd_cat" || {
            rm -rf -- "$staging_dir"
            return 1
        }
    done

    if [[ -e $autostart_root || -L $autostart_root ]]; then
        ensure_no_symlink_components "$autostart_root" || {
            rm -rf -- "$staging_dir"
            return 1
        }
        [[ -d $autostart_root && ! -L $autostart_root ]] || {
            rm -rf -- "$staging_dir"
            runtime_error "desktop autostart source is not a regular directory: $autostart_root"
            return $?
        }
        if ! find "$autostart_root" -mindepth 1 -maxdepth 1 -name '*.desktop' -print0 \
            > "$desktop_candidates"; then
            rm -rf -- "$staging_dir"
            runtime_error 'failed to enumerate desktop autostart files; legacy inventory was not sealed'
            return $?
        fi
        if ! LC_ALL=C sort -z "$desktop_candidates" > "$desktop_sorted"; then
            rm -rf -- "$staging_dir"
            runtime_error 'failed to sort desktop autostart discovery; legacy inventory was not sealed'
            return $?
        fi
        while IFS= read -r -d '' source; do
            ensure_no_symlink_components "$source" || {
                rm -rf -- "$staging_dir"
                return 1
            }
            [[ -f $source && ! -L $source ]] || {
                rm -rf -- "$staging_dir"
                runtime_error "desktop autostart entry is not a regular file: $source"
                return $?
            }
            stable_regular_file_snapshot \
                "$source" desktop_source_sha_before desktop_source_mode_before || {
                rm -rf -- "$staging_dir"
                return 1
            }
            desktop_snapshot=$(mktemp "${staging_dir}/desktop-snapshot.XXXXXX") || {
                rm -rf -- "$staging_dir"
                runtime_error "failed to create desktop-autostart snapshot: $source"
                return $?
            }
            if ! cp -- "$source" "$desktop_snapshot" || ! chmod 0600 "$desktop_snapshot"; then
                rm -rf -- "$staging_dir"
                runtime_error "failed to capture desktop-autostart snapshot: $source"
                return $?
            fi
            stable_regular_file_snapshot \
                "$desktop_snapshot" desktop_snapshot_sha_before desktop_snapshot_mode_before || {
                rm -rf -- "$staging_dir"
                return 1
            }
            stable_regular_file_snapshot \
                "$source" desktop_source_sha_after desktop_source_mode_after || {
                rm -rf -- "$staging_dir"
                return 1
            }
            [[ $desktop_source_sha_before == "$desktop_source_sha_after" && \
               $desktop_source_mode_before == "$desktop_source_mode_after" && \
               $desktop_snapshot_sha_before == "$desktop_source_sha_before" ]] || {
                rm -rf -- "$staging_dir"
                runtime_error "desktop autostart changed while its snapshot was captured: $source"
                return $?
            }
            launch_command=
            desktop_exec_count=0
            while IFS= read -r line || [[ -n $line ]]; do
                [[ $line =~ ^[[:space:]]*Exec[[:space:]]*= ]] || continue
                desktop_exec_count=$((desktop_exec_count + 1))
                launch_command=${line#*=}
            done < "$desktop_snapshot"
            if [[ $desktop_exec_count -eq 0 ]]; then
                continue
            elif [[ $desktop_exec_count -ne 1 || -z $launch_command ]]; then
                rm -rf -- "$staging_dir"
                runtime_error "desktop autostart has an ambiguous Exec command: $source"
                return $?
            fi
            set +e
            has_legacy_command_token "$launch_command"
            evidence_status=$?
            set -e
            if [[ $evidence_status -eq 1 ]]; then
                continue
            elif [[ $evidence_status -ne 0 ]]; then
                rm -rf -- "$staging_dir"
                runtime_error "failed to inspect desktop autostart evidence: $source"
                return $?
            fi
            desktop_id=$(basename -- "$source") || {
                rm -rf -- "$staging_dir"
                runtime_error "failed to derive desktop autostart id: $source"
                return $?
            }
            enabled=true
            set +e
            grep -Eqi \
                '^[[:space:]]*(Hidden[[:space:]]*=[[:space:]]*true|X-GNOME-Autostart-enabled[[:space:]]*=[[:space:]]*false)[[:space:]]*$' \
                "$desktop_snapshot"
            evidence_status=$?
            set -e
            if [[ $evidence_status -eq 0 ]]; then
                enabled=false
            elif [[ $evidence_status -ne 1 ]]; then
                rm -rf -- "$staging_dir"
                runtime_error "failed to read desktop autostart enablement: $source"
                return $?
            fi
            stable_regular_file_snapshot \
                "$desktop_snapshot" desktop_snapshot_sha_after desktop_snapshot_mode_after || {
                rm -rf -- "$staging_dir"
                return 1
            }
            [[ $desktop_snapshot_sha_after == "$desktop_snapshot_sha_before" && \
               $desktop_snapshot_mode_after == "$desktop_snapshot_mode_before" ]] || {
                rm -rf -- "$staging_dir"
                runtime_error "desktop autostart snapshot changed during classification: $source"
                return $?
            }
            append_inventory_entry \
                "$entries_file" desktop-autostart "$desktop_id" "$source" \
                "$enabled" false "$launch_command" "$desktop_snapshot" || {
                rm -rf -- "$staging_dir"
                return 1
            }
        done < "$desktop_sorted"
    fi

    set +e
    LC_ALL=C crontab -l > "$crontab_snapshot" 2> "$crontab_error"
    command_status=$?
    set -e
    if [[ $command_status -eq 0 ]]; then
        while IFS= read -r line || [[ -n $line ]]; do
            [[ $line == @reboot[[:space:]]* ]] || continue
            launch_command=${line#@reboot}
            launch_command=${launch_command#${launch_command%%[![:space:]]*}}
            set +e
            has_legacy_runtime_text_evidence "$launch_command"
            evidence_status=$?
            set -e
            if [[ $evidence_status -eq 1 ]]; then
                continue
            elif [[ $evidence_status -ne 0 ]]; then
                rm -rf -- "$staging_dir"
                runtime_error 'failed to inspect crontab legacy evidence; inventory was not sealed'
                return $?
            fi
            append_inventory_entry \
                "$entries_file" crontab "$line" 'crontab -l' \
                true false "$launch_command" "$crontab_snapshot" || {
                rm -rf -- "$staging_dir"
                return 1
            }
        done < "$crontab_snapshot"
    elif [[ $command_status -eq 1 && ! -s $crontab_snapshot ]] && \
         grep -Eq '^no crontab for [^[:space:]]+[[:space:]]*$' "$crontab_error"; then
        if ! : > "$crontab_snapshot"; then
            rm -rf -- "$staging_dir"
            runtime_error 'failed to normalize the explicit no-crontab snapshot'
            return $?
        fi
    else
        rm -rf -- "$staging_dir"
        runtime_error "crontab discovery failed ambiguously; legacy inventory was not sealed"
        return $?
    fi

    captured_at=$(date -u +'%Y-%m-%dT%H:%M:%SZ') || {
        rm -rf -- "$staging_dir"
        runtime_error 'failed to capture legacy-inventory timestamp'
        return $?
    }
    captured_host=$(hostname) || {
        rm -rf -- "$staging_dir"
        runtime_error 'failed to capture legacy-inventory hostname'
        return $?
    }
    if ! jq -s \
        --arg captured_at "$captured_at" \
        --arg host "$captured_host" '
        {
            schemaVersion: 2,
            capturedAt: $captured_at,
            host: $host,
            entries: .
        }
    ' "$entries_file" > "$inventory_staging"; then
        rm -rf -- "$staging_dir"
        runtime_error 'failed to render legacy-inventory candidate'
        return $?
    fi
    if ! chmod 0600 "$inventory_staging"; then
        rm -rf -- "$staging_dir"
        runtime_error 'failed to secure legacy-inventory candidate'
        return $?
    fi
    validate_existing_inventory "$inventory_staging" || {
        rm -rf -- "$staging_dir"
        return 1
    }

    set +e
    ensure_no_symlink_components "$INVENTORY_FILE"
    publish_status=$?
    if [[ $publish_status -ne 0 ]]; then
        set -e
        rm -rf -- "$staging_dir"
        return "$publish_status"
    fi
    ln -- "$inventory_staging" "$INVENTORY_FILE" 2>/dev/null
    publish_status=$?
    set -e
    if [[ $publish_status -ne 0 ]]; then
        rm -rf -- "$staging_dir"
        validate_existing_inventory
        return
    fi
    rm -rf -- "$staging_dir"
    printf 'legacy-inventory\t%s\tcreated\n' "$INVENTORY_FILE"
}

command_start_stop() {
    local action=$1
    local dry_run=false
    shift

    if [[ $# -eq 1 && $1 == --dry-run ]]; then
        dry_run=true
    elif [[ $# -ne 0 ]]; then
        usage_error "$action accepts only --dry-run" || return $?
    fi
    if [[ $dry_run == true ]]; then
        printf 'user-service\tfluxibri-local-llama\twould %s\n' "$action"
        return 0
    fi
    systemctl --user "$action" fluxibri-local-llama
}

boolean_json() {
    [[ $1 == true ]] && printf 'true' || printf 'false'
}

command_status() {
    local model_file
    local pi_version
    local pi_bin
    local model_installed=false
    local pi_installed=false
    local safe_configured=false
    local safe_verified=false
    local inventory_exists=false
    local legacy_detected=false
    local legacy_entries=0

    [[ $# -eq 1 && $1 == --json ]] || usage_error 'status currently requires --json' || return $?

    model_file="${DATA_ROOT}/models/llama.cpp/${CONFIG_VALUES[FLUXIBRI_LOCAL_MODEL_FILE]}"
    pi_version=$(jq -er '.pi.selected.version' "$RUNTIME_LOCK") || \
        runtime_error 'runtime lock has no selected Pi version' || return $?
    pi_bin="${DATA_ROOT}/pi/${pi_version}/bin/pi"
    # Task 3 has no verified model-download or Pi-install receipts yet. Mere
    # path existence, size, or executable mode is not installation evidence.
    # Safe-mode runtime verification is introduced only in Task 12. Tracked
    # settings alone must never be reported as a configured or verified sandbox.
    if [[ -e $INVENTORY_FILE || -L $INVENTORY_FILE ]]; then
        validate_existing_inventory || return $?
        inventory_exists=true
        legacy_entries=$(jq -r '.entries | length' "$INVENTORY_FILE")
        [[ $legacy_entries -gt 0 ]] && legacy_detected=true
    fi

    jq -n \
        --arg base_url "http://${CONFIG_VALUES[FLUXIBRI_LOCAL_LLAMA_HOST]}:${CONFIG_VALUES[FLUXIBRI_LOCAL_LLAMA_PORT]}" \
        --arg model_id "${CONFIG_VALUES[FLUXIBRI_LOCAL_MODEL_ID]}" \
        --arg model_file "$model_file" \
        --arg pi_bin "$pi_bin" \
        --argjson model_installed "$(boolean_json "$model_installed")" \
        --argjson pi_installed "$(boolean_json "$pi_installed")" \
        --argjson safe_configured "$(boolean_json "$safe_configured")" \
        --argjson safe_verified "$(boolean_json "$safe_verified")" \
        --argjson inventory_exists "$(boolean_json "$inventory_exists")" \
        --argjson legacy_detected "$(boolean_json "$legacy_detected")" \
        --argjson legacy_entries "$legacy_entries" '
        {
            router: {
                installed: false,
                healthy: false,
                baseUrl: $base_url
            },
            model: {
                id: $model_id,
                file: $model_file,
                installed: $model_installed
            },
            pi: {
                binary: $pi_bin,
                installed: $pi_installed
            },
            safe: {
                configured: $safe_configured,
                verified: $safe_verified
            },
            legacy: {
                inventory: $inventory_exists,
                detected: $legacy_detected,
                entries: $legacy_entries
            }
        }
    '
}

command_rollback() {
    local ledger
    local target
    local entry
    local basename
    local origin_state
    local origin_backup
    local origin_sha
    local origin_mode
    local -a ledger_entries=()
    local -a targets=()
    local -a origin_lines=()
    local -A seen_targets=()

    [[ $# -eq 1 && $1 == --dry-run ]] || {
        if [[ $# -eq 0 || $1 == --apply ]]; then
            runtime_error 'rollback --apply is not installed in Task 3'
            return 1
        fi
        usage_error 'rollback accepts --dry-run in Task 3'
        return $?
    }

    ensure_no_symlink_components "$MANAGED_STATE_ROOT" || return $?
    [[ -d $MANAGED_STATE_ROOT && ! -L $MANAGED_STATE_ROOT ]] || \
        runtime_error 'no Fluxibri-managed files are installed' || return $?
    shopt -s nullglob dotglob
    ledger_entries=("$MANAGED_STATE_ROOT"/*)
    shopt -u nullglob dotglob
    [[ ${#ledger_entries[@]} -gt 0 ]] || \
        runtime_error 'no Fluxibri-managed ownership records are installed' || return $?

    for entry in "${ledger_entries[@]}"; do
        basename=$(basename -- "$entry")
        [[ $basename =~ ^[0-9a-f]{64}\.json$ && -f $entry && ! -L $entry ]] || \
            runtime_error "unexpected entry in managed ownership directory: $entry" || return $?
        ledger=$entry
        validate_owner_record_current "$ledger" || return $?
        target=$(jq -r '.target' "$ledger")
        [[ ! ${seen_targets[$target]+present} ]] || \
            runtime_error "duplicate managed target ownership record: $target" || return $?
        seen_targets[$target]=1
        targets+=("$target")
        origin_state=$(jq -r '.origin.state' "$ledger") || return $?
        if [[ $origin_state == preexisting ]]; then
            origin_backup=$(jq -r '.origin.backup' "$ledger") || return $?
            origin_sha=$(jq -r '.origin.contentSha256' "$ledger") || return $?
            origin_mode=$(jq -r '.origin.mode' "$ledger") || return $?
        else
            origin_backup=null
            origin_sha=null
            origin_mode=null
        fi
        origin_lines+=("managed-origin"$'\t'"$target"$'\t'"state=$origin_state"$'\t'"backup=$origin_backup"$'\t'"sha256=$origin_sha"$'\t'"mode=$origin_mode")
    done

    validate_existing_inventory || return $?
    for target in "${targets[@]}"; do
        printf 'managed-file\t%s\n' "$target"
    done
    printf '%s\n' "${origin_lines[@]}"
    jq -r '
        .entries[] |
        [
            "legacy-entry",
            .type,
            .id,
            ("source=" + .source),
            ("enabled=" + (.enabled | tostring)),
            ("active=" + (.active | tostring))
        ] | @tsv
    ' "$INVENTORY_FILE"
}

future_command() {
    local command_name=$1
    shift

    if [[ $# -gt 1 ]]; then
        usage_error "$command_name accepts only --dry-run in Task 3" || return $?
    fi
    if [[ $# -eq 1 && $1 != --dry-run ]]; then
        usage_error "$command_name accepts only --dry-run in Task 3" || return $?
    fi
    runtime_error "$command_name is recognized but not installed in Task 3"
}

main() {
    local command_name=${1:-help}
    local config_status

    if ! is_public_command "$command_name"; then
        usage_error "unknown command: $command_name"
        return $?
    fi
    shift || true

    if [[ $command_name == help ]]; then
        [[ $# -eq 0 ]] || usage_error 'help accepts no arguments' || return $?
        print_help
        return 0
    fi

    validate_runtime_roots || return $?
    if [[ $command_name == preflight ]]; then
        command_preflight "$@"
        return $?
    fi
    set +e
    load_config
    config_status=$?
    set -e
    [[ $config_status -eq 0 ]] || return "$config_status"

    case "$command_name" in
        install) command_install "$@" ;;
        inventory-legacy) command_inventory_legacy "$@" ;;
        start) command_start_stop start "$@" ;;
        stop) command_start_stop stop "$@" ;;
        status) command_status "$@" ;;
        rollback) command_rollback "$@" ;;
        resolve-lock|install-deps|build-llama|download-model|benchmark|test|retire-legacy)
            future_command "$command_name" "$@"
            ;;
    esac
}

main "$@"
