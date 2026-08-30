#!/usr/bin/env bash
set -euo pipefail

IFS=$'\n\t'
LC_ALL=C
export LC_ALL

SCRIPT_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
REPO_ROOT=$(cd "$SCRIPT_DIR/../.." && pwd)

usage() {
    cat <<'USAGE'
Usage: compare-local-pi-baseline.sh BASELINE NAME -- COMMAND [ARG ...]

Verifies the sealed local-Pi baseline, reruns the exact recorded logical argv
under a 300-second timeout, and rejects new normalized error fingerprints.
USAGE
}

fail() {
    printf 'FAIL: %s\n' "$*" >&2
    exit 1
}

if (( $# < 4 )); then
    usage >&2
    exit 2
fi

BASELINE=${1%/}
NAME=$2
SEPARATOR=$3
shift 3
COMMAND=("$@")

[[ $SEPARATOR == '--' ]] || {
    printf 'ERROR: expected -- before COMMAND\n' >&2
    usage >&2
    exit 2
}
[[ $BASELINE == /* ]] || {
    printf 'ERROR: BASELINE must be an absolute path\n' >&2
    exit 2
}

STEMS=(
    compose-config
    gdpr
    go-local
    k3s-diff
    k3s-validate
    make-diff
    make-precommit
    make-validate
    mkdocs
)

KNOWN_NAME=0
for stem in "${STEMS[@]}"; do
    if [[ $NAME == "$stem" ]]; then
        KNOWN_NAME=1
        break
    fi
done
(( KNOWN_NAME == 1 )) || {
    printf 'ERROR: unknown evidence name: %s\n' "$NAME" >&2
    exit 2
}

for dependency in git sha256sum stat find sort awk sed timeout realpath id; do
    command -v "$dependency" >/dev/null 2>&1 || {
        printf 'ERROR: required command not found: %s\n' "$dependency" >&2
        exit 2
    }
done

CURRENT_UID=$(id -u)
[[ $CURRENT_UID =~ ^[0-9]+$ ]] || \
    fail 'unable to determine current user ID'

require_current_owner() {
    local path=$1
    local label=$2
    local detail=${3:-}
    local owner

    [[ ! -L $path ]] || fail "$label must not be a symbolic link"
    owner=$(stat -c '%u' -- "$path") || \
        fail "unable to inspect $label owner"
    if [[ $owner != "$CURRENT_UID" ]]; then
        if [[ -n $detail ]]; then
            fail "$label owner must match current user: $detail"
        fi
        fail "$label owner must match current user"
    fi
}

BASELINE_PARENT=${BASELINE%/*}
[[ -n $BASELINE_PARENT ]] || BASELINE_PARENT=/
[[ -d "$BASELINE_PARENT" && ! -L "$BASELINE_PARENT" ]] || \
    fail "baseline parent missing or not a directory: $BASELINE_PARENT"
require_current_owner "$BASELINE_PARENT" 'baseline parent directory'
[[ $(stat -c '%a' -- "$BASELINE_PARENT") == 700 ]] || \
    fail 'baseline parent directory mode must be 0700'

MANIFEST="$BASELINE/manifest.sha256"
ANCHOR="${BASELINE}.manifest.sha256"
ANCHOR_PATTERN='^([0-9a-f]{64})  (.+)$'

[[ -d "$BASELINE" && ! -L "$BASELINE" ]] || \
    fail "baseline missing or not a directory: $BASELINE"
require_current_owner "$BASELINE" 'baseline directory'
CANONICAL_BASELINE=$(realpath -e -- "$BASELINE")
[[ $CANONICAL_BASELINE == "$BASELINE" ]] || \
    fail 'baseline path must be canonical and must not traverse a symlink'
[[ $(stat -c '%a' -- "$BASELINE") == 555 ]] || \
    fail 'baseline directory mode must be 0555'

[[ -f "$ANCHOR" && ! -L "$ANCHOR" ]] || \
    fail "external manifest anchor missing or not a regular file: $ANCHOR"
require_current_owner "$ANCHOR" 'external manifest anchor'
[[ $(stat -c '%a' -- "$ANCHOR") == 444 ]] || \
    fail 'external manifest anchor mode must be 0444'
[[ -f "$MANIFEST" && ! -L "$MANIFEST" ]] || \
    fail "manifest missing or not a regular file: $MANIFEST"
require_current_owner "$MANIFEST" 'baseline manifest'
[[ $(stat -c '%a' -- "$MANIFEST") == 444 ]] || \
    fail 'baseline manifest mode must be 0444'

mapfile -t ANCHOR_LINES < "$ANCHOR"
if (( ${#ANCHOR_LINES[@]} != 1 )) || \
    [[ ! ${ANCHOR_LINES[0]} =~ $ANCHOR_PATTERN ]]; then
    fail 'external manifest anchor verification failed'
fi
ANCHOR_HASH=${BASH_REMATCH[1]}
ANCHOR_PATH=${BASH_REMATCH[2]}
[[ $ANCHOR_PATH == "$MANIFEST" ]] || \
    fail 'external manifest anchor verification failed'
ACTUAL_MANIFEST_HASH=$(sha256sum "$MANIFEST" | awk '{print $1}')
[[ $ACTUAL_MANIFEST_HASH == "$ANCHOR_HASH" ]] || \
    fail 'external manifest anchor verification failed'

[[ -d "$BASELINE/mkdocs-site" && ! -L "$BASELINE/mkdocs-site" ]] || \
    fail 'mkdocs-site must be a directory'
require_current_owner "$BASELINE/mkdocs-site" 'mkdocs-site'
[[ $(stat -c '%a' -- "$BASELINE/mkdocs-site") == 555 ]] || \
    fail 'mkdocs-site mode must be 0555'
[[ -z $(find "$BASELINE/mkdocs-site" -mindepth 1 -print -quit) ]] || \
    fail 'mkdocs-site must be empty before comparison'
CANONICAL_MKDOCS_SITE=$(realpath -e -- "$BASELINE/mkdocs-site") || \
    fail 'mkdocs-site path must remain canonical'
[[ $CANONICAL_MKDOCS_SITE == "$CANONICAL_BASELINE/mkdocs-site" ]] || \
    fail 'mkdocs-site path must remain canonical'
MKDOCS_SITE_IDENTITY=$(stat -c '%d:%i' -- "$BASELINE/mkdocs-site") || \
    fail 'unable to inspect mkdocs-site identity'

EVIDENCE_NAMES=()
EXPECTED_TOP_LEVEL=()
for stem in "${STEMS[@]}"; do
    for suffix in command exit log sha256; do
        EVIDENCE_NAMES+=("$stem.$suffix")
        EXPECTED_TOP_LEVEL+=("$stem.$suffix")
    done
done
EVIDENCE_NAMES+=(capture-repo-root starting-sha)
EXPECTED_TOP_LEVEL+=(capture-repo-root manifest.sha256 mkdocs-site starting-sha)

validate_top_level_evidence_set() {
    local index
    local -a actual_top_level=()
    local -a expected_top_level_sorted=()

    mapfile -t actual_top_level < <(
        find -P "$BASELINE" -xdev -mindepth 1 -maxdepth 1 \
            -printf '%f\n' | sort
    )
    mapfile -t expected_top_level_sorted < <(
        printf '%s\n' "${EXPECTED_TOP_LEVEL[@]}" | sort
    )
    if (( ${#actual_top_level[@]} != ${#expected_top_level_sorted[@]} )); then
        fail 'baseline evidence set mismatch'
    fi
    for (( index = 0; index < ${#expected_top_level_sorted[@]}; index++ )); do
        [[ ${actual_top_level[index]} == "${expected_top_level_sorted[index]}" ]] || \
            fail 'baseline evidence set mismatch'
    done
}

validate_top_level_evidence_set

for evidence_name in "${EVIDENCE_NAMES[@]}"; do
    evidence_path="$BASELINE/$evidence_name"
    [[ -f "$evidence_path" && ! -L "$evidence_path" ]] || \
        fail "baseline evidence is not a regular file: $evidence_name"
    require_current_owner \
        "$evidence_path" 'baseline evidence' "$evidence_name"
    [[ $(stat -c '%a' -- "$evidence_path") == 444 ]] || \
        fail "baseline evidence mode must be 0444: $evidence_name"
done

mapfile -t MANIFEST_LINES < "$MANIFEST"
(( ${#MANIFEST_LINES[@]} == ${#EVIDENCE_NAMES[@]} )) || \
    fail 'baseline manifest entry set or order is invalid'
MANIFEST_PATTERN='^([0-9a-f]{64})  ([A-Za-z0-9.-]+)$'
for (( index = 0; index < ${#EVIDENCE_NAMES[@]}; index++ )); do
    line=${MANIFEST_LINES[index]}
    [[ $line =~ $MANIFEST_PATTERN ]] || \
        fail 'baseline manifest entry format is invalid'
    [[ ${BASH_REMATCH[2]} == "${EVIDENCE_NAMES[index]}" ]] || \
        fail 'baseline manifest entry set or order is invalid'
done
if ! (
    cd "$BASELINE"
    sha256sum -c manifest.sha256 >/dev/null 2>&1
); then
    fail 'baseline manifest integrity failure'
fi

recheck_owned_seal() {
    local current_canonical_baseline
    local current_canonical_mkdocs_site
    local current_mkdocs_site_identity
    local evidence_name
    local evidence_path

    [[ -d "$BASELINE_PARENT" && ! -L "$BASELINE_PARENT" ]] || \
        fail "baseline parent missing or not a directory: $BASELINE_PARENT"
    require_current_owner "$BASELINE_PARENT" 'baseline parent directory'
    [[ $(stat -c '%a' -- "$BASELINE_PARENT") == 700 ]] || \
        fail 'baseline parent directory mode must be 0700'

    [[ -f "$ANCHOR" && ! -L "$ANCHOR" ]] || \
        fail "external manifest anchor missing or not a regular file: $ANCHOR"
    require_current_owner "$ANCHOR" 'external manifest anchor'
    [[ $(stat -c '%a' -- "$ANCHOR") == 444 ]] || \
        fail 'external manifest anchor mode must be 0444'

    [[ -d "$BASELINE" && ! -L "$BASELINE" ]] || \
        fail "baseline missing or not a directory: $BASELINE"
    require_current_owner "$BASELINE" 'baseline directory'
    current_canonical_baseline=$(realpath -e -- "$BASELINE") || \
        fail 'baseline path must be canonical and must not traverse a symlink'
    [[ $current_canonical_baseline == "$CANONICAL_BASELINE" && \
        $current_canonical_baseline == "$BASELINE" ]] || \
        fail 'baseline path must be canonical and must not traverse a symlink'
    [[ $(stat -c '%a' -- "$BASELINE") == 555 ]] || \
        fail 'baseline directory mode must be 0555'
    validate_top_level_evidence_set

    [[ -f "$MANIFEST" && ! -L "$MANIFEST" ]] || \
        fail "manifest missing or not a regular file: $MANIFEST"
    require_current_owner "$MANIFEST" 'baseline manifest'
    [[ $(stat -c '%a' -- "$MANIFEST") == 444 ]] || \
        fail 'baseline manifest mode must be 0444'

    [[ -d "$BASELINE/mkdocs-site" && ! -L "$BASELINE/mkdocs-site" ]] || \
        fail 'mkdocs-site must be a directory'
    require_current_owner "$BASELINE/mkdocs-site" 'mkdocs-site'
    current_canonical_mkdocs_site=$(realpath -e -- \
        "$BASELINE/mkdocs-site") || \
        fail 'mkdocs-site path must remain canonical'
    [[ $current_canonical_mkdocs_site == "$CANONICAL_MKDOCS_SITE" ]] || \
        fail 'mkdocs-site path must remain canonical'
    current_mkdocs_site_identity=$(stat -c '%d:%i' -- \
        "$BASELINE/mkdocs-site") || \
        fail 'unable to inspect mkdocs-site identity'
    [[ $current_mkdocs_site_identity == "$MKDOCS_SITE_IDENTITY" ]] || \
        fail 'mkdocs-site identity changed during comparison'
    [[ $(stat -c '%a' -- "$BASELINE/mkdocs-site") == 555 ]] || \
        fail 'mkdocs-site mode must be 0555'
    [[ -z $(find "$BASELINE/mkdocs-site" -mindepth 1 -print -quit) ]] || \
        fail 'mkdocs-site must be empty before comparison'

    for evidence_name in "${EVIDENCE_NAMES[@]}"; do
        evidence_path="$BASELINE/$evidence_name"
        [[ -f "$evidence_path" && ! -L "$evidence_path" ]] || \
            fail "baseline evidence is not a regular file: $evidence_name"
        require_current_owner \
            "$evidence_path" 'baseline evidence' "$evidence_name"
        [[ $(stat -c '%a' -- "$evidence_path") == 444 ]] || \
            fail "baseline evidence mode must be 0444: $evidence_name"
    done
}

recheck_owned_seal

CAPTURE_REPO_ROOT_FILE="$BASELINE/capture-repo-root"
mapfile -t CAPTURE_REPO_ROOT_LINES < "$CAPTURE_REPO_ROOT_FILE"
(( ${#CAPTURE_REPO_ROOT_LINES[@]} == 1 )) || \
    fail 'invalid capture repository root'
CAPTURE_REPO_ROOT=${CAPTURE_REPO_ROOT_LINES[0]}
CAPTURE_REPO_ROOT_HASH=$(sha256sum "$CAPTURE_REPO_ROOT_FILE" | awk '{print $1}')
SERIALIZED_CAPTURE_REPO_ROOT_HASH=$(printf '%s\n' "$CAPTURE_REPO_ROOT" | \
    sha256sum | awk '{print $1}')
[[ $CAPTURE_REPO_ROOT_HASH == "$SERIALIZED_CAPTURE_REPO_ROOT_HASH" ]] || \
    fail 'invalid capture repository root'
[[ $CAPTURE_REPO_ROOT == /* && $CAPTURE_REPO_ROOT != / ]] || \
    fail 'invalid capture repository root'
[[ $CAPTURE_REPO_ROOT != */ ]] || fail 'invalid capture repository root'
[[ $CAPTURE_REPO_ROOT != *[[:cntrl:]]* ]] || \
    fail 'invalid capture repository root'
[[ $CAPTURE_REPO_ROOT != *//* ]] || fail 'invalid capture repository root'
IFS='/' read -r -a CAPTURE_REPO_ROOT_COMPONENTS <<< \
    "${CAPTURE_REPO_ROOT#/}"
for component in "${CAPTURE_REPO_ROOT_COMPONENTS[@]}"; do
    [[ -n $component && $component != . && $component != .. ]] || \
        fail 'invalid capture repository root'
done

LOG_ANCHOR_PATTERN='^([0-9a-f]{64})  (.+)$'
for stem in "${STEMS[@]}"; do
    mapfile -t LOG_ANCHOR_LINES < "$BASELINE/$stem.sha256"
    if (( ${#LOG_ANCHOR_LINES[@]} != 1 )) || \
        [[ ! ${LOG_ANCHOR_LINES[0]} =~ $LOG_ANCHOR_PATTERN ]]; then
        fail "invalid log SHA evidence: $stem.sha256"
    fi
    [[ ${BASH_REMATCH[2]} == "$BASELINE/$stem.log" ]] || \
        fail "invalid log SHA path: $stem.sha256"
    ACTUAL_LOG_HASH=$(sha256sum "$BASELINE/$stem.log" | awk '{print $1}')
    [[ ${BASH_REMATCH[1]} == "$ACTUAL_LOG_HASH" ]] || \
        fail "log SHA mismatch: $stem.log"
done

mapfile -t STARTING_SHA_LINES < "$BASELINE/starting-sha"
(( ${#STARTING_SHA_LINES[@]} == 1 )) || fail 'invalid starting SHA'
STARTING_SHA=${STARTING_SHA_LINES[0]}
[[ $STARTING_SHA =~ ^[0-9a-f]{40}$ ]] || fail 'invalid starting SHA'
if ! git -C "$REPO_ROOT" cat-file -e "${STARTING_SHA}^{commit}" 2>/dev/null; then
    fail 'starting SHA is not a known commit'
fi
if ! git -C "$REPO_ROOT" merge-base --is-ancestor "$STARTING_SHA" HEAD; then
    fail 'starting SHA is not an ancestor of current HEAD'
fi

mapfile -t COMMAND_LINES < "$BASELINE/$NAME.command"
(( ${#COMMAND_LINES[@]} == 1 )) || fail "invalid logical command evidence: $NAME.command"
printf -v CURRENT_LOGICAL_COMMAND '%q ' "${COMMAND[@]}"
CURRENT_LOGICAL_COMMAND=${CURRENT_LOGICAL_COMMAND% }
[[ $CURRENT_LOGICAL_COMMAND == "${COMMAND_LINES[0]}" ]] || \
    fail "logical command mismatch for $NAME"

mapfile -t EXIT_LINES < "$BASELINE/$NAME.exit"
(( ${#EXIT_LINES[@]} == 1 )) || fail "invalid baseline exit evidence: $NAME.exit"
[[ ${EXIT_LINES[0]} =~ ^[0-9]+$ ]] || fail "invalid baseline exit evidence: $NAME.exit"
BASELINE_EXIT=${EXIT_LINES[0]}
(( BASELINE_EXIT <= 255 )) || fail "invalid baseline exit evidence: $NAME.exit"

TEMP_DIR=$(mktemp -d)
MKDOCS_MANAGED=0

verify_mkdocs_site_identity() {
    local site="$BASELINE/mkdocs-site"
    local canonical_site
    local identity
    local owner

    [[ -d "$site" && ! -L "$site" ]] || return 1
    canonical_site=$(realpath -e -- "$site") || return 1
    [[ $canonical_site == "$CANONICAL_MKDOCS_SITE" ]] || return 1
    identity=$(stat -c '%d:%i' -- "$site") || return 1
    [[ $identity == "$MKDOCS_SITE_IDENTITY" ]] || return 1
    owner=$(stat -c '%u' -- "$site") || return 1
    [[ $owner == "$CURRENT_UID" ]]
}

restore_mkdocs_site() {
    local site="$BASELINE/mkdocs-site"

    verify_mkdocs_site_identity || return 1
    find -P "$site" -xdev -type d \
        -exec chmod u+rwx -- {} + 2>/dev/null || return 1
    verify_mkdocs_site_identity || return 1
    find -P "$site" -xdev -mindepth 1 -depth \
        -delete 2>/dev/null || return 1
    verify_mkdocs_site_identity || return 1
    chmod 0555 "$site" 2>/dev/null || return 1
    verify_mkdocs_site_identity || return 1
    [[ $(stat -c '%a' -- "$site") == 555 ]] || return 1
}

cleanup() {
    local status=$?
    trap - EXIT HUP INT TERM
    if (( MKDOCS_MANAGED == 1 )); then
        if ! restore_mkdocs_site; then
            printf 'FAIL: unable to restore mkdocs-site\n' >&2
            status=1
        fi
    fi
    rm -rf -- "$TEMP_DIR"
    exit "$status"
}
trap cleanup EXIT
trap 'exit 129' HUP
trap 'exit 130' INT
trap 'exit 143' TERM

if [[ $NAME == mkdocs ]]; then
    MKDOCS_MANAGED=1
    verify_mkdocs_site_identity || fail 'unable to prepare mkdocs-site'
    chmod 0755 "$BASELINE/mkdocs-site" || fail 'unable to prepare mkdocs-site'
    verify_mkdocs_site_identity || fail 'unable to prepare mkdocs-site'
fi

CURRENT_LOG="$TEMP_DIR/current.log"
set +e
(
    cd "$REPO_ROOT"
    timeout --foreground 300s "${COMMAND[@]}"
) > "$CURRENT_LOG" 2>&1
CURRENT_EXIT=$?
set -e

if (( MKDOCS_MANAGED == 1 )); then
    restore_mkdocs_site || fail 'unable to restore mkdocs-site'
    MKDOCS_MANAGED=0
fi

recheck_owned_seal
mapfile -t CURRENT_ANCHOR_LINES < "$ANCHOR"
if (( ${#CURRENT_ANCHOR_LINES[@]} != 1 )) || \
    [[ ${CURRENT_ANCHOR_LINES[0]} != "${ANCHOR_LINES[0]}" ]]; then
    fail 'external manifest anchor verification failed'
fi
ACTUAL_MANIFEST_HASH=$(sha256sum "$MANIFEST" | awk '{print $1}')
[[ $ACTUAL_MANIFEST_HASH == "$ANCHOR_HASH" ]] || \
    fail 'external manifest anchor verification failed'
if ! (
    cd "$BASELINE"
    sha256sum -c manifest.sha256 >/dev/null 2>&1
); then
    fail 'baseline manifest integrity failure'
fi

normalize_log() {
    local log_file=$1
    local source_repo_root=$2

    FLUXIBRI_SOURCE_REPO_ROOT="$source_repo_root" \
    awk '
            BEGIN {
                source_root = ENVIRON["FLUXIBRI_SOURCE_REPO_ROOT"]
            }
            function is_token_boundary(character) {
                return character == "" || \
                    character ~ /[[:space:]]/ || \
                    character == "\047" || \
                    index("\"`()[]{}=,:;", character) > 0
            }
            function replace_rooted_token(line, root,    after, before, position, result) {
                result = ""
                while ((position = index(line, root)) > 0) {
                    before = position == 1 ? "" : substr(line, position - 1, 1)
                    after = substr(line, position + length(root), 1)
                    if (is_token_boundary(before) && \
                        (after == "/" || is_token_boundary(after))) {
                        result = result substr(line, 1, position - 1) "<REPO_ROOT>"
                        line = substr(line, position + length(root))
                    } else {
                        result = result substr(line, 1, position)
                        line = substr(line, position + 1)
                    }
                }
                return result line
            }
            {
                line = replace_rooted_token($0, source_root)
                print line
            }
        ' "$log_file" |
    sed -E \
        -e $'s|\033\\[[0-?]*[ -/]*[@-~]||g' \
        -e 's#[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]+)?(Z|[+-][0-9]{2}:[0-9]{2})#<ISO8601>#g' \
        -e 's#duration=[0-9]+(ms|s|m)#duration=<DURATION>#g' \
        -e 's|/tmp/[^[:space:]]+|/tmp/<TMP>|g' \
        -e 's|([Rr]equest[-_ ]?[Ii][Dd][=:][[:space:]]*)[0-9A-Fa-f-]+|\1<K8S_REQUEST_ID>|g' \
        -e 's@(dial tcp [^:[:space:]\"]+:[0-9]+: )(socket: operation not permitted|i/o timeout|connect: network is unreachable|connect: connection refused)@\1<K8S_TRANSPORT_UNAVAILABLE>@g' \
        -e 's|([IWEF])[0-9]{4} [0-9]{2}:[0-9]{2}:[0-9]{2}\.[0-9]+[[:space:]]+[0-9]+[[:space:]]+|\1<K8S_LOG_CONTEXT> |g'
}

extract_fingerprints() {
    local log_file=$1
    local source_repo_root=$2
    local output_file=$3

    normalize_log "$log_file" "$source_repo_root" |
        awk 'tolower($0) ~ /(error|failed|fatal|timed out|no rule to make target)/' |
        sort -u > "$output_file"
}

BASELINE_FINGERPRINTS="$TEMP_DIR/baseline.fingerprints"
CURRENT_FINGERPRINTS="$TEMP_DIR/current.fingerprints"
NEW_FINGERPRINTS="$TEMP_DIR/new.fingerprints"
extract_fingerprints \
    "$BASELINE/$NAME.log" "$CAPTURE_REPO_ROOT" "$BASELINE_FINGERPRINTS"
extract_fingerprints "$CURRENT_LOG" "$REPO_ROOT" "$CURRENT_FINGERPRINTS"

if (( BASELINE_EXIT == 0 && CURRENT_EXIT != 0 )); then
    fail "baseline exit 0 requires current exit 0 for $NAME; current exit was $CURRENT_EXIT"
fi

if (( CURRENT_EXIT != 0 )) && [[ ! -s "$CURRENT_FINGERPRINTS" ]]; then
    if [[ ! -s "$BASELINE_FINGERPRINTS" ]] && (( CURRENT_EXIT == BASELINE_EXIT )); then
        printf 'PASS: baseline comparison %s baseline-exit=%d current-exit=%d\n' \
            "$NAME" "$BASELINE_EXIT" "$CURRENT_EXIT"
        exit 0
    fi
    fail "nonzero current command produced no comparable error fingerprints for $NAME"
fi

comm -23 "$CURRENT_FINGERPRINTS" "$BASELINE_FINGERPRINTS" > "$NEW_FINGERPRINTS"
if [[ -s "$NEW_FINGERPRINTS" ]]; then
    printf 'FAIL: new error fingerprint(s) for %s:\n' "$NAME" >&2
    sed 's/^/  /' "$NEW_FINGERPRINTS" >&2
    exit 1
fi

printf 'PASS: baseline comparison %s baseline-exit=%d current-exit=%d\n' \
    "$NAME" "$BASELINE_EXIT" "$CURRENT_EXIT"
