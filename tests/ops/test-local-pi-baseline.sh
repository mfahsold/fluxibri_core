#!/usr/bin/env bash
set -euo pipefail

IFS=$'\n\t'

REPO_ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
COMPARATOR="$REPO_ROOT/scripts/checks/compare-local-pi-baseline.sh"

fail() {
    printf 'FAIL: %s\n' "$*" >&2
    exit 1
}

[[ -x "$COMPARATOR" ]] || fail "production comparator is missing or not executable: $COMPARATOR"

TEST_TMP=$(mktemp -d)
cleanup_test_tmp() {
    chmod -R u+rwX "$TEST_TMP" 2>/dev/null || true
    rm -rf -- "$TEST_TMP"
}
trap cleanup_test_tmp EXIT
TEST_REPO="$TEST_TMP/current repository"
TEST_COMPARATOR="$TEST_REPO/scripts/checks/compare-local-pi-baseline.sh"

mkdir -p "$TEST_REPO/scripts/checks"
cp "$COMPARATOR" "$TEST_COMPARATOR"
git -C "$TEST_REPO" init -q
git -C "$TEST_REPO" config user.email 'baseline-test@example.invalid'
git -C "$TEST_REPO" config user.name 'Baseline Test'
printf 'ancestor\n' > "$TEST_REPO/history.txt"
git -C "$TEST_REPO" add history.txt
git -C "$TEST_REPO" commit -qm 'test ancestor'
ANCESTOR_SHA=$(git -C "$TEST_REPO" rev-parse HEAD)
MAIN_BRANCH=$(git -C "$TEST_REPO" symbolic-ref --short HEAD)

git -C "$TEST_REPO" switch -q -c non-ancestor
printf 'side\n' >> "$TEST_REPO/history.txt"
git -C "$TEST_REPO" add history.txt
git -C "$TEST_REPO" commit -qm 'test side branch'
NON_ANCESTOR_SHA=$(git -C "$TEST_REPO" rev-parse HEAD)
git -C "$TEST_REPO" switch -q "$MAIN_BRANCH"
printf 'head\n' >> "$TEST_REPO/history.txt"
git -C "$TEST_REPO" add history.txt
git -C "$TEST_REPO" commit -qm 'test current head'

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

serialize_argv() {
    local serialized
    printf -v serialized '%q ' "$@"
    printf '%s\n' "${serialized% }"
}

evidence_names() {
    local stem
    for stem in "${STEMS[@]}"; do
        printf '%s\n' \
            "$stem.command" \
            "$stem.exit" \
            "$stem.log" \
            "$stem.sha256"
    done
    printf '%s\n' capture-repo-root starting-sha
}

reseal_baseline() {
    local baseline=$1
    local stem
    local -a evidence=()

    chmod 0755 "$baseline"
    chmod 0755 "$baseline/mkdocs-site"
    find "$baseline" -maxdepth 1 -type f -exec chmod 0644 {} +
    chmod 0644 "${baseline}.manifest.sha256" 2>/dev/null || true

    for stem in "${STEMS[@]}"; do
        sha256sum "$baseline/$stem.log" > "$baseline/$stem.sha256"
    done
    mapfile -t evidence < <(evidence_names)
    (
        cd "$baseline"
        sha256sum "${evidence[@]}"
    ) > "$baseline/manifest.sha256"
    sha256sum "$baseline/manifest.sha256" > "${baseline}.manifest.sha256"

    find "$baseline" -maxdepth 1 -type f -exec chmod 0444 {} +
    chmod 0555 "$baseline/mkdocs-site"
    chmod 0555 "$baseline"
    chmod 0444 "${baseline}.manifest.sha256"
}

seal_baseline() {
    local baseline=$1
    local capture_repo_root=$2
    local selected_name=$3
    local selected_exit=$4
    local selected_log=$5
    shift 5
    local -a selected_command=("$@")
    local stem

    mkdir -p "$baseline/mkdocs-site"
    for stem in "${STEMS[@]}"; do
        if [[ "$stem" == "$selected_name" ]]; then
            serialize_argv "${selected_command[@]}" > "$baseline/$stem.command"
            printf '%s\n' "$selected_exit" > "$baseline/$stem.exit"
            printf '%s' "$selected_log" > "$baseline/$stem.log"
        else
            serialize_argv bash -c true > "$baseline/$stem.command"
            printf '0\n' > "$baseline/$stem.exit"
            : > "$baseline/$stem.log"
        fi
    done
    printf '%s\n' "$capture_repo_root" > "$baseline/capture-repo-root"
    printf '%s\n' "$ANCESTOR_SHA" > "$baseline/starting-sha"
    reseal_baseline "$baseline"
}

BASELINE_COUNTER=0
new_baseline_from_root() {
    local capture_repo_root=$1
    shift
    BASELINE_COUNTER=$((BASELINE_COUNTER + 1))
    CREATED_BASELINE="$TEST_TMP/baseline-$BASELINE_COUNTER"
    seal_baseline \
        "$CREATED_BASELINE" \
        "$capture_repo_root" \
        "$@"
}

new_baseline() {
    new_baseline_from_root "$TEST_REPO" "$@"
}

COMPARE_OUTPUT=
COMPARE_STATUS=0
capture_compare() {
    set +e
    COMPARE_OUTPUT=$("$@" 2>&1)
    COMPARE_STATUS=$?
    set -e
}

assert_pass() {
    local label=$1
    if [[ $COMPARE_STATUS -ne 0 ]]; then
        printf '%s\n' "$COMPARE_OUTPUT" >&2
        fail "$label: expected exit 0, got $COMPARE_STATUS"
    fi
    [[ "$COMPARE_OUTPUT" == *'PASS: baseline comparison'* ]] || {
        printf '%s\n' "$COMPARE_OUTPUT" >&2
        fail "$label: missing PASS diagnostic"
    }
}

assert_fail_with() {
    local label=$1
    local expected=$2
    if [[ $COMPARE_STATUS -eq 0 ]]; then
        fail "$label: expected nonzero exit"
    fi
    [[ "$COMPARE_OUTPUT" == *"$expected"* ]] || {
        printf '%s\n' "$COMPARE_OUTPUT" >&2
        fail "$label: missing diagnostic: $expected"
    }
}

run_with_fake_owner() {
    local target=$1
    shift

    capture_compare env \
        PATH="$OWNER_STAT_BIN:$PATH" \
        REAL_STAT="$REAL_STAT" \
        FAKE_STAT_OWNER_PATH="$target" \
        FAKE_STAT_OWNER_UID="$WRONG_UID" \
        "$@"
}

run_with_owner_change() {
    local target=$1
    local gate_marker=$2
    shift 2

    rm -f -- "$gate_marker"
    capture_compare env \
        PATH="$OWNER_STAT_BIN:$PATH" \
        REAL_STAT="$REAL_STAT" \
        FAKE_STAT_OWNER_PATH="$target" \
        FAKE_STAT_OWNER_UID="$WRONG_UID" \
        FAKE_STAT_OWNER_CHANGE_MARKER="$gate_marker" \
        "$@"
}

tamper_evidence() {
    local baseline=$1
    local relative_path=$2

    chmod 0644 "$baseline/$relative_path"
    printf 'tampered\n' >> "$baseline/$relative_path"
    chmod 0444 "$baseline/$relative_path"
}

ERROR_COMMAND=(
    bash -c
    'printf "%b\n" "${CURRENT_ERRORS:-ERROR: stable failure}" >&2; exit "${CURRENT_EXIT:-1}"'
)
EXIT_COMMAND=(bash -c 'exit "${CURRENT_EXIT:-0}"')
EMPTY_COMMAND=(bash -c 'exit "${CURRENT_EXIT:-7}"')
TRUE_COMMAND=(bash -c true)

NORMALIZED_BASELINE=$'\033[31mERROR at 2026-08-28T20:00:00Z duration=12ms /tmp/baseline-token request-id=123e4567-e89b-12d3-a456-426614174000\033[0m\n'
NORMALIZED_CURRENT=$'\033[32mERROR at 2027-01-02T03:04:05+02:00 duration=99s /tmp/current-token request-id=aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee\033[0m'
KLOG_BASELINE=$'[CHECK] Data Sovereignty... E0828 20:08:16.097141    4893 memcache.go:265] "Unhandled Error"\n'
KLOG_CURRENT=$'[CHECK] Data Sovereignty... E0828 20:46:42.190294     154 memcache.go:265] "Unhandled Error"'
KLOG_FATAL_CURRENT=$'[CHECK] Data Sovereignty... F0828 21:17:03.000111    9876 memcache.go:265] "Unhandled Error"'
KLOG_TRANSPORT_BASELINE=$'E0828 20:08:16.097141    4893 memcache.go:265] "Unhandled Error" err="dial tcp 100.106.27.79:6443: socket: operation not permitted"\n'
KLOG_TRANSPORT_CURRENT=$'E0828 20:46:42.190294     154 memcache.go:265] "Unhandled Error" err="dial tcp 100.106.27.79:6443: i/o timeout"'
ALTERNATE_REPO_ROOT='/opt/fluxibri-baseline-checkout'
REPO_ERROR_ONE='deploy/k3s/apps/optional'
REPO_ERROR_TWO='deploy/k3s/core'
REPO_ROOT_BASELINE=$(printf \
    "ERROR: invalid repository path '%s/%s'\nERROR: missing repository path '%s/%s'\n" \
    "$ALTERNATE_REPO_ROOT" "$REPO_ERROR_ONE" \
    "$ALTERNATE_REPO_ROOT" "$REPO_ERROR_TWO")
REPO_ROOT_CURRENT=$(printf \
    "ERROR: invalid repository path '%s/%s'\nERROR: missing repository path '%s/%s'" \
    "$TEST_REPO" "$REPO_ERROR_ONE" \
    "$TEST_REPO" "$REPO_ERROR_TWO")

new_baseline make-validate 1 "$NORMALIZED_BASELINE" "${ERROR_COMMAND[@]}"
capture_compare env \
    CURRENT_ERRORS="$NORMALIZED_CURRENT" \
    "$TEST_COMPARATOR" "$CREATED_BASELINE" make-validate -- \
    "${ERROR_COMMAND[@]}"
assert_pass 'identical normalized error'

new_baseline_from_root \
    "$ALTERNATE_REPO_ROOT" \
    k3s-diff 1 "$REPO_ROOT_BASELINE" "${ERROR_COMMAND[@]}"
capture_compare env \
    CURRENT_ERRORS="$REPO_ROOT_CURRENT" \
    "$TEST_COMPARATOR" "$CREATED_BASELINE" k3s-diff -- \
    "${ERROR_COMMAND[@]}"
assert_pass 'identical repository-relative errors from different checkout roots'

CURRENT_PREFIX_CAPTURE_ROOT="$TEST_REPO/captured repository"
new_baseline_from_root \
    "$CURRENT_PREFIX_CAPTURE_ROOT" \
    k3s-diff 1 \
    "ERROR: prefixed repository path '$CURRENT_PREFIX_CAPTURE_ROOT/$REPO_ERROR_TWO'" \
    "${ERROR_COMMAND[@]}"
capture_compare env \
    CURRENT_ERRORS="ERROR: prefixed repository path '$TEST_REPO/$REPO_ERROR_TWO'" \
    "$TEST_COMPARATOR" "$CREATED_BASELINE" k3s-diff -- \
    "${ERROR_COMMAND[@]}"
assert_pass 'current checkout root may prefix capture checkout root'

CAPTURE_PREFIX_CURRENT_ROOT="$TEST_TMP"
new_baseline_from_root \
    "$CAPTURE_PREFIX_CURRENT_ROOT" \
    k3s-diff 1 \
    "ERROR: prefixed repository path '$CAPTURE_PREFIX_CURRENT_ROOT/$REPO_ERROR_TWO'" \
    "${ERROR_COMMAND[@]}"
capture_compare env \
    CURRENT_ERRORS="ERROR: prefixed repository path '$TEST_REPO/$REPO_ERROR_TWO'" \
    "$TEST_COMPARATOR" "$CREATED_BASELINE" k3s-diff -- \
    "${ERROR_COMMAND[@]}"
assert_pass 'capture checkout root may prefix current checkout root'

SPACE_CAPTURE_REPO_ROOT='/opt/fluxibri baseline checkout'
new_baseline_from_root \
    "$SPACE_CAPTURE_REPO_ROOT" \
    k3s-diff 1 \
    "ERROR: spaced repository path '$SPACE_CAPTURE_REPO_ROOT/$REPO_ERROR_TWO'" \
    "${ERROR_COMMAND[@]}"
capture_compare env \
    CURRENT_ERRORS="ERROR: spaced repository path '$TEST_REPO/$REPO_ERROR_TWO'" \
    "$TEST_COMPARATOR" "$CREATED_BASELINE" k3s-diff -- \
    "${ERROR_COMMAND[@]}"
assert_pass 'capture and current checkout roots may contain spaces'

new_baseline_from_root \
    "$ALTERNATE_REPO_ROOT" \
    k3s-diff 1 \
    "ERROR: foreign current checkout path '$TEST_REPO/$REPO_ERROR_TWO'" \
    "${ERROR_COMMAND[@]}"
capture_compare env \
    CURRENT_ERRORS="ERROR: foreign current checkout path '$TEST_REPO/$REPO_ERROR_TWO'" \
    "$TEST_COMPARATOR" "$CREATED_BASELINE" k3s-diff -- \
    "${ERROR_COMMAND[@]}"
assert_fail_with \
    'baseline log does not normalize a referenced current checkout root' \
    'new error fingerprint'

new_baseline_from_root \
    "$ALTERNATE_REPO_ROOT" \
    k3s-diff 1 \
    "ERROR: foreign capture checkout path '$ALTERNATE_REPO_ROOT/$REPO_ERROR_TWO'" \
    "${ERROR_COMMAND[@]}"
capture_compare env \
    CURRENT_ERRORS="ERROR: foreign capture checkout path '$ALTERNATE_REPO_ROOT/$REPO_ERROR_TWO'" \
    "$TEST_COMPARATOR" "$CREATED_BASELINE" k3s-diff -- \
    "${ERROR_COMMAND[@]}"
assert_fail_with \
    'current log does not normalize a referenced capture checkout root' \
    'new error fingerprint'

new_baseline_from_root \
    "$ALTERNATE_REPO_ROOT" \
    k3s-diff 1 \
    "ERROR: single repository path '$ALTERNATE_REPO_ROOT/$REPO_ERROR_TWO'" \
    "${ERROR_COMMAND[@]}"
capture_compare env \
    CURRENT_ERRORS="ERROR: single repository path '$TEST_REPO/$REPO_ERROR_TWO'" \
    "$TEST_COMPARATOR" "$CREATED_BASELINE" k3s-diff -- \
    "${ERROR_COMMAND[@]}"
assert_pass 'single repository-relative path from different checkout roots'

BACKSLASH_CAPTURE_REPO_ROOT='/opt/fluxibri\baseline'
new_baseline_from_root \
    "$BACKSLASH_CAPTURE_REPO_ROOT" \
    k3s-diff 1 \
    "ERROR: escaped repository path '$BACKSLASH_CAPTURE_REPO_ROOT/$REPO_ERROR_TWO'" \
    "${ERROR_COMMAND[@]}"
capture_compare env \
    CURRENT_ERRORS="ERROR: escaped repository path '$TEST_REPO/$REPO_ERROR_TWO'" \
    "$TEST_COMPARATOR" "$CREATED_BASELINE" k3s-diff -- \
    "${ERROR_COMMAND[@]}"
assert_pass 'literal capture root survives awk option escaping'

EXTERNAL_COLLISION_ROOT='/srv/foreign-checkout'
EXTERNAL_COLLISION_BASELINE=$(printf \
    "ERROR: invalid repository path '%s/%s'\nERROR: missing repository path '%s/%s'\n" \
    "$EXTERNAL_COLLISION_ROOT" "$REPO_ERROR_ONE" \
    "$EXTERNAL_COLLISION_ROOT" "$REPO_ERROR_TWO")
new_baseline_from_root \
    "$ALTERNATE_REPO_ROOT" \
    k3s-diff 1 "$EXTERNAL_COLLISION_BASELINE" "${ERROR_COMMAND[@]}"
capture_compare env \
    CURRENT_ERRORS="$REPO_ROOT_CURRENT" \
    "$TEST_COMPARATOR" "$CREATED_BASELINE" k3s-diff -- \
    "${ERROR_COMMAND[@]}"
assert_fail_with \
    'external suffix collision is not a repository root' \
    'new error fingerprint'

new_baseline_from_root \
    "$ALTERNATE_REPO_ROOT" \
    k3s-diff 1 \
    "$REPO_ROOT_BASELINE"$'\nERROR: embedded repository root /cache'"$ALTERNATE_REPO_ROOT/$REPO_ERROR_TWO" \
    "${ERROR_COMMAND[@]}"
capture_compare env \
    CURRENT_ERRORS="$REPO_ROOT_CURRENT"$'\nERROR: embedded repository root /cache'"$TEST_REPO/$REPO_ERROR_TWO" \
    "$TEST_COMPARATOR" "$CREATED_BASELINE" k3s-diff -- \
    "${ERROR_COMMAND[@]}"
assert_fail_with \
    'embedded repository-root substring is not a rooted path token' \
    'new error fingerprint'

new_baseline_from_root \
    "$ALTERNATE_REPO_ROOT" \
    k3s-diff 1 \
    "$REPO_ROOT_BASELINE"$'\nERROR: repository path '"$ALTERNATE_REPO_ROOT/deploy/k3s/expected" \
    "${ERROR_COMMAND[@]}"
capture_compare env \
    CURRENT_ERRORS="$REPO_ROOT_CURRENT"$'\nERROR: repository path '"$TEST_REPO/deploy/k3s/changed" \
    "$TEST_COMPARATOR" "$CREATED_BASELINE" k3s-diff -- \
    "${ERROR_COMMAND[@]}"
assert_fail_with \
    'changed repository-relative error remains visible' \
    'new error fingerprint'

new_baseline_from_root \
    "$ALTERNATE_REPO_ROOT" \
    k3s-diff 1 \
    "$REPO_ROOT_BASELINE"$'\nERROR: external path /var/lib/fluxibri/baseline-state' \
    "${ERROR_COMMAND[@]}"
capture_compare env \
    CURRENT_ERRORS="$REPO_ROOT_CURRENT"$'\nERROR: external path /srv/lib/fluxibri/current-state' \
    "$TEST_COMPARATOR" "$CREATED_BASELINE" k3s-diff -- \
    "${ERROR_COMMAND[@]}"
assert_fail_with \
    'changed external absolute path remains visible' \
    'new error fingerprint'

new_baseline gdpr 1 "$KLOG_BASELINE" "${ERROR_COMMAND[@]}"
capture_compare env \
    CURRENT_ERRORS="$KLOG_CURRENT" \
    "$TEST_COMPARATOR" "$CREATED_BASELINE" gdpr -- \
    "${ERROR_COMMAND[@]}"
assert_pass 'inline Kubernetes request prefix normalization'

new_baseline gdpr 1 "$KLOG_TRANSPORT_BASELINE" "${ERROR_COMMAND[@]}"
capture_compare env \
    CURRENT_ERRORS="$KLOG_TRANSPORT_CURRENT" \
    "$TEST_COMPARATOR" "$CREATED_BASELINE" gdpr -- \
    "${ERROR_COMMAND[@]}"
assert_pass 'Kubernetes transport-unavailable normalization'

new_baseline gdpr 1 "$KLOG_BASELINE" "${ERROR_COMMAND[@]}"
capture_compare env \
    CURRENT_ERRORS="$KLOG_FATAL_CURRENT" \
    "$TEST_COMPARATOR" "$CREATED_BASELINE" gdpr -- \
    "${ERROR_COMMAND[@]}"
assert_fail_with \
    'Kubernetes log severity change' \
    'new error fingerprint'

new_baseline make-validate 1 \
    $'ERROR: stable failure\nFATAL: retired failure\n' \
    "${ERROR_COMMAND[@]}"
capture_compare env \
    CURRENT_ERRORS='ERROR: stable failure' \
    "$TEST_COMPARATOR" "$CREATED_BASELINE" make-validate -- \
    "${ERROR_COMMAND[@]}"
assert_pass 'removed baseline error'

new_baseline make-validate 1 $'ERROR: stable failure\n' "${ERROR_COMMAND[@]}"
capture_compare env \
    CURRENT_ERRORS=$'ERROR: stable failure\nFATAL: new failure' \
    "$TEST_COMPARATOR" "$CREATED_BASELINE" make-validate -- \
    "${ERROR_COMMAND[@]}"
assert_fail_with 'new error line' 'new error fingerprint'

new_baseline make-validate 1 $'ERROR: stable failure\n' "${ERROR_COMMAND[@]}"
capture_compare \
    "$TEST_COMPARATOR" "$CREATED_BASELINE" make-validate -- \
    bash -c 'printf "ERROR: stable failure\n" >&2; exit 1'
assert_fail_with 'changed logical command' 'logical command mismatch'

new_baseline compose-config 0 '' "${EXIT_COMMAND[@]}"
capture_compare env \
    CURRENT_EXIT=1 \
    "$TEST_COMPARATOR" "$CREATED_BASELINE" compose-config -- \
    "${EXIT_COMMAND[@]}"
assert_fail_with \
    'baseline exit zero requires current zero' \
    'baseline exit 0 requires current exit 0'

new_baseline k3s-validate 0 \
    $'ERROR: captured zero-exit failure\nFATAL: retired zero-exit failure\n' \
    "${ERROR_COMMAND[@]}"
capture_compare env \
    CURRENT_EXIT=0 \
    CURRENT_ERRORS='ERROR: captured zero-exit failure' \
    "$TEST_COMPARATOR" "$CREATED_BASELINE" k3s-validate -- \
    "${ERROR_COMMAND[@]}"
assert_pass 'baseline-zero current-zero subset fingerprints'

new_baseline k3s-validate 0 $'ERROR: captured zero-exit failure\n' \
    "${ERROR_COMMAND[@]}"
capture_compare env \
    CURRENT_EXIT=0 \
    CURRENT_ERRORS=$'ERROR: captured zero-exit failure\nERROR: new zero-exit failure' \
    "$TEST_COMPARATOR" "$CREATED_BASELINE" k3s-validate -- \
    "${ERROR_COMMAND[@]}"
assert_fail_with \
    'baseline-zero current-zero new error' \
    'new error fingerprint'

new_baseline make-validate 1 $'ERROR: stable failure\n' "${ERROR_COMMAND[@]}"
capture_compare env \
    CURRENT_EXIT=0 \
    CURRENT_ERRORS=$'ERROR: stable failure\nERROR: new zero-exit failure' \
    "$TEST_COMPARATOR" "$CREATED_BASELINE" make-validate -- \
    "${ERROR_COMMAND[@]}"
assert_fail_with \
    'baseline-nonzero current-zero new error' \
    'new error fingerprint'

new_baseline make-validate 1 $'ERROR: stable failure\n' "${ERROR_COMMAND[@]}"
capture_compare env \
    CURRENT_EXIT=0 \
    "$TEST_COMPARATOR" "$CREATED_BASELINE" make-validate -- \
    "${ERROR_COMMAND[@]}"
assert_pass 'current success removes a baseline failure'

new_baseline make-validate 7 '' "${EMPTY_COMMAND[@]}"
capture_compare \
    "$TEST_COMPARATOR" "$CREATED_BASELINE" make-validate -- \
    "${EMPTY_COMMAND[@]}"
assert_pass 'matching nonzero exit with two empty fingerprint sets'

new_baseline make-validate 7 '' "${EMPTY_COMMAND[@]}"
capture_compare env \
    CURRENT_EXIT=8 \
    "$TEST_COMPARATOR" "$CREATED_BASELINE" make-validate -- \
    "${EMPTY_COMMAND[@]}"
assert_fail_with \
    'changed nonzero exit with empty fingerprints' \
    'nonzero current command produced no comparable error fingerprints'

new_baseline make-validate 7 $'ERROR: retired failure\n' "${EMPTY_COMMAND[@]}"
capture_compare \
    "$TEST_COMPARATOR" "$CREATED_BASELINE" make-validate -- \
    "${EMPTY_COMMAND[@]}"
assert_fail_with \
    'empty current fingerprints cannot silently remove all comparable evidence' \
    'nonzero current command produced no comparable error fingerprints'

new_baseline make-validate 0 '' "${TRUE_COMMAND[@]}"
chmod 0755 "$CREATED_BASELINE"
rm "$CREATED_BASELINE/capture-repo-root"
chmod 0555 "$CREATED_BASELINE"
capture_compare \
    "$TEST_COMPARATOR" "$CREATED_BASELINE" make-validate -- \
    "${TRUE_COMMAND[@]}"
assert_fail_with 'missing capture repository root' 'baseline evidence set mismatch'

new_baseline make-validate 0 '' "${TRUE_COMMAND[@]}"
chmod 0755 "$CREATED_BASELINE"
rm "$CREATED_BASELINE/starting-sha"
chmod 0555 "$CREATED_BASELINE"
capture_compare \
    "$TEST_COMPARATOR" "$CREATED_BASELINE" make-validate -- \
    "${TRUE_COMMAND[@]}"
assert_fail_with 'missing starting SHA' 'baseline evidence set mismatch'

new_baseline make-validate 0 '' "${TRUE_COMMAND[@]}"
tamper_evidence "$CREATED_BASELINE" starting-sha
capture_compare \
    "$TEST_COMPARATOR" "$CREATED_BASELINE" make-validate -- \
    "${TRUE_COMMAND[@]}"
assert_fail_with 'mismatched starting SHA evidence' 'baseline manifest integrity failure'

new_baseline make-validate 0 '' "${TRUE_COMMAND[@]}"
chmod 0644 "$CREATED_BASELINE/starting-sha"
printf '%040d\n' 1 > "$CREATED_BASELINE/starting-sha"
reseal_baseline "$CREATED_BASELINE"
capture_compare \
    "$TEST_COMPARATOR" "$CREATED_BASELINE" make-validate -- \
    "${TRUE_COMMAND[@]}"
assert_fail_with 'unknown starting SHA' 'starting SHA is not a known commit'

new_baseline make-validate 0 '' "${TRUE_COMMAND[@]}"
chmod 0644 "$CREATED_BASELINE/starting-sha"
printf '%s\n' "$NON_ANCESTOR_SHA" > "$CREATED_BASELINE/starting-sha"
reseal_baseline "$CREATED_BASELINE"
capture_compare \
    "$TEST_COMPARATOR" "$CREATED_BASELINE" make-validate -- \
    "${TRUE_COMMAND[@]}"
assert_fail_with \
    'non-ancestor starting SHA' \
    'starting SHA is not an ancestor of current HEAD'

INVALID_CAPTURE_REPO_ROOTS=(
    ''
    'relative/repository'
    '/'
    '/trailing/slash/'
    '//empty-leading-component'
    '/empty//component'
    '/dot/./component'
    '/dotdot/../component'
    $'/control/\tcomponent'
)
invalid_root_index=0
for invalid_capture_repo_root in "${INVALID_CAPTURE_REPO_ROOTS[@]}"; do
    invalid_root_index=$((invalid_root_index + 1))
    new_baseline make-validate 0 '' "${TRUE_COMMAND[@]}"
    chmod 0644 "$CREATED_BASELINE/capture-repo-root"
    printf '%s\n' "$invalid_capture_repo_root" > \
        "$CREATED_BASELINE/capture-repo-root"
    reseal_baseline "$CREATED_BASELINE"
    capture_compare \
        "$TEST_COMPARATOR" "$CREATED_BASELINE" make-validate -- \
        "${TRUE_COMMAND[@]}"
    assert_fail_with \
        "invalid capture repository root $invalid_root_index" \
        'invalid capture repository root'
done

new_baseline make-validate 0 '' "${TRUE_COMMAND[@]}"
chmod 0644 "$CREATED_BASELINE/capture-repo-root"
printf '%s' "$TEST_REPO" > "$CREATED_BASELINE/capture-repo-root"
reseal_baseline "$CREATED_BASELINE"
capture_compare \
    "$TEST_COMPARATOR" "$CREATED_BASELINE" make-validate -- \
    "${TRUE_COMMAND[@]}"
assert_fail_with \
    'unterminated capture repository root line' \
    'invalid capture repository root'

new_baseline make-validate 0 '' "${TRUE_COMMAND[@]}"
chmod 0644 "$CREATED_BASELINE/capture-repo-root"
printf '%s\n%s\n' "$TEST_REPO" '/second/root' > \
    "$CREATED_BASELINE/capture-repo-root"
reseal_baseline "$CREATED_BASELINE"
capture_compare \
    "$TEST_COMPARATOR" "$CREATED_BASELINE" make-validate -- \
    "${TRUE_COMMAND[@]}"
assert_fail_with \
    'multiple capture repository root lines' \
    'invalid capture repository root'

for tampered_path in \
    capture-repo-root \
    make-validate.command \
    make-validate.exit \
    make-validate.log \
    make-validate.sha256
do
    new_baseline make-validate 0 '' "${TRUE_COMMAND[@]}"
    tamper_evidence "$CREATED_BASELINE" "$tampered_path"
    capture_compare \
        "$TEST_COMPARATOR" "$CREATED_BASELINE" make-validate -- \
        "${TRUE_COMMAND[@]}"
    assert_fail_with \
        "tampered $tampered_path" \
        'baseline manifest integrity failure'
done

new_baseline make-validate 0 '' "${TRUE_COMMAND[@]}"
chmod 0644 "$CREATED_BASELINE/manifest.sha256"
printf 'tampered\n' >> "$CREATED_BASELINE/manifest.sha256"
chmod 0444 "$CREATED_BASELINE/manifest.sha256"
capture_compare \
    "$TEST_COMPARATOR" "$CREATED_BASELINE" make-validate -- \
    "${TRUE_COMMAND[@]}"
assert_fail_with \
    'tampered manifest' \
    'external manifest anchor verification failed'

new_baseline make-validate 0 '' "${TRUE_COMMAND[@]}"
chmod 0644 "${CREATED_BASELINE}.manifest.sha256"
printf 'tampered\n' >> "${CREATED_BASELINE}.manifest.sha256"
chmod 0444 "${CREATED_BASELINE}.manifest.sha256"
capture_compare \
    "$TEST_COMPARATOR" "$CREATED_BASELINE" make-validate -- \
    "${TRUE_COMMAND[@]}"
assert_fail_with \
    'tampered external anchor' \
    'external manifest anchor verification failed'

new_baseline make-validate 0 '' "${TRUE_COMMAND[@]}"
chmod 0644 "$CREATED_BASELINE/make-validate.log"
capture_compare \
    "$TEST_COMPARATOR" "$CREATED_BASELINE" make-validate -- \
    "${TRUE_COMMAND[@]}"
assert_fail_with \
    'unsealed evidence mode' \
    'baseline evidence mode must be 0444'

OWNER_STAT_BIN="$TEST_TMP/owner-stat-bin"
mkdir -p "$OWNER_STAT_BIN"
REAL_STAT=$(command -v stat)
CURRENT_UID=$(id -u)
if [[ $CURRENT_UID == 0 ]]; then
    WRONG_UID=1
else
    WRONG_UID=0
fi
cat > "$OWNER_STAT_BIN/stat" <<'SCRIPT'
#!/usr/bin/env bash
set -euo pipefail
if (( $# == 4 )) && \
    [[ $1 == -c && $2 == %u && $3 == -- && \
        $4 == "${FAKE_STAT_OWNER_PATH:-}" ]]; then
    if [[ -n ${FAKE_STAT_OWNER_CHANGE_MARKER:-} && \
        ! -f ${FAKE_STAT_OWNER_CHANGE_MARKER} ]]; then
        exec "${REAL_STAT:?}" "$@"
    fi
    printf '%s\n' "${FAKE_STAT_OWNER_UID:?}"
    exit 0
fi
exec "${REAL_STAT:?}" "$@"
SCRIPT
chmod 0755 "$OWNER_STAT_BIN/stat"

assert_owner_change_after_gate() {
    local target_kind=$1
    local label=$2
    local expected=$3
    local marker="$TEST_TMP/$target_kind-owner-after-gate.marker"
    local target
    local -a gate_command=(
        bash -c
        'printf "gate-ran\n" > "$1"'
        baseline-owner-change
        "$marker"
    )

    new_baseline make-validate 0 '' "${gate_command[@]}"
    case "$target_kind" in
        parent)
            target=$TEST_TMP
            ;;
        anchor)
            target="${CREATED_BASELINE}.manifest.sha256"
            ;;
        baseline)
            target=$CREATED_BASELINE
            ;;
        manifest)
            target="$CREATED_BASELINE/manifest.sha256"
            ;;
        evidence)
            target="$CREATED_BASELINE/make-validate.log"
            ;;
        mkdocs)
            target="$CREATED_BASELINE/mkdocs-site"
            ;;
        *)
            fail "unknown owner-change target kind: $target_kind"
            ;;
    esac

    run_with_owner_change \
        "$target" "$marker" \
        "$TEST_COMPARATOR" "$CREATED_BASELINE" make-validate -- \
        "${gate_command[@]}"
    [[ -f $marker ]] || \
        fail "$label: gate did not run before owner changed"
    assert_fail_with "$label" "$expected"
}

new_baseline make-validate 0 '' "${TRUE_COMMAND[@]}"
chmod 0755 "$TEST_TMP"
capture_compare \
    "$TEST_COMPARATOR" "$CREATED_BASELINE" make-validate -- \
    "${TRUE_COMMAND[@]}"
chmod 0700 "$TEST_TMP"
assert_fail_with \
    'baseline parent directory mode' \
    'baseline parent directory mode must be 0700'

new_baseline make-validate 0 '' "${TRUE_COMMAND[@]}"
run_with_fake_owner \
    "$TEST_TMP" \
    "$TEST_COMPARATOR" "$CREATED_BASELINE" make-validate -- \
    "${TRUE_COMMAND[@]}"
assert_fail_with \
    'baseline parent directory owner mismatch' \
    'baseline parent directory owner must match current user'

new_baseline make-validate 0 '' "${TRUE_COMMAND[@]}"
run_with_fake_owner \
    "${CREATED_BASELINE}.manifest.sha256" \
    "$TEST_COMPARATOR" "$CREATED_BASELINE" make-validate -- \
    "${TRUE_COMMAND[@]}"
assert_fail_with \
    'external anchor owner mismatch' \
    'external manifest anchor owner must match current user'

new_baseline make-validate 0 '' "${TRUE_COMMAND[@]}"
run_with_fake_owner \
    "$CREATED_BASELINE" \
    "$TEST_COMPARATOR" "$CREATED_BASELINE" make-validate -- \
    "${TRUE_COMMAND[@]}"
assert_fail_with \
    'baseline directory owner mismatch' \
    'baseline directory owner must match current user'

new_baseline make-validate 0 '' "${TRUE_COMMAND[@]}"
run_with_fake_owner \
    "$CREATED_BASELINE/manifest.sha256" \
    "$TEST_COMPARATOR" "$CREATED_BASELINE" make-validate -- \
    "${TRUE_COMMAND[@]}"
assert_fail_with \
    'baseline manifest owner mismatch' \
    'baseline manifest owner must match current user'

new_baseline make-validate 0 '' "${TRUE_COMMAND[@]}"
run_with_fake_owner \
    "$CREATED_BASELINE/make-validate.log" \
    "$TEST_COMPARATOR" "$CREATED_BASELINE" make-validate -- \
    "${TRUE_COMMAND[@]}"
assert_fail_with \
    'baseline evidence owner mismatch' \
    'baseline evidence owner must match current user: make-validate.log'

new_baseline make-validate 0 '' "${TRUE_COMMAND[@]}"
run_with_fake_owner \
    "$CREATED_BASELINE/mkdocs-site" \
    "$TEST_COMPARATOR" "$CREATED_BASELINE" make-validate -- \
    "${TRUE_COMMAND[@]}"
assert_fail_with \
    'mkdocs-site owner mismatch' \
    'mkdocs-site owner must match current user'

assert_owner_change_after_gate \
    parent \
    'baseline parent directory owner changed during validation' \
    'baseline parent directory owner must match current user'

assert_owner_change_after_gate \
    anchor \
    'external anchor owner changed during validation' \
    'external manifest anchor owner must match current user'

assert_owner_change_after_gate \
    baseline \
    'baseline directory owner changed during validation' \
    'baseline directory owner must match current user'

assert_owner_change_after_gate \
    manifest \
    'baseline manifest owner changed during validation' \
    'baseline manifest owner must match current user'

assert_owner_change_after_gate \
    evidence \
    'baseline evidence owner changed during validation' \
    'baseline evidence owner must match current user: make-validate.log'

assert_owner_change_after_gate \
    mkdocs \
    'mkdocs-site owner changed during validation' \
    'mkdocs-site owner must match current user'

new_baseline make-validate 0 '' "${TRUE_COMMAND[@]}"
chmod 0755 "$CREATED_BASELINE"
printf 'unexpected\n' > "$CREATED_BASELINE/unknown-evidence"
chmod 0444 "$CREATED_BASELINE/unknown-evidence"
chmod 0555 "$CREATED_BASELINE"
capture_compare \
    "$TEST_COMPARATOR" "$CREATED_BASELINE" make-validate -- \
    "${TRUE_COMMAND[@]}"
assert_fail_with 'unknown evidence name' 'baseline evidence set mismatch'

POST_GATE_TOP_LEVEL_BASELINE="$TEST_TMP/baseline-$((BASELINE_COUNTER + 1))"
POST_GATE_TOP_LEVEL_MARKER="$TEST_TMP/post-gate-top-level.marker"
POST_GATE_TOP_LEVEL_COMMAND=(
    bash -c
    'chmod 0755 "$1"; printf "unexpected\n" > "$1/unexpected-post-gate"; chmod 0444 "$1/unexpected-post-gate"; chmod 0555 "$1"; printf "gate-ran\n" > "$2"'
    baseline-top-level-tamper
    "$POST_GATE_TOP_LEVEL_BASELINE"
    "$POST_GATE_TOP_LEVEL_MARKER"
)
new_baseline \
    make-validate 0 '' "${POST_GATE_TOP_LEVEL_COMMAND[@]}"
[[ $CREATED_BASELINE == "$POST_GATE_TOP_LEVEL_BASELINE" ]] || \
    fail 'post-gate top-level fixture predicted the wrong baseline path'
capture_compare \
    "$TEST_COMPARATOR" "$CREATED_BASELINE" make-validate -- \
    "${POST_GATE_TOP_LEVEL_COMMAND[@]}"
[[ -f $POST_GATE_TOP_LEVEL_MARKER ]] || \
    fail 'post-gate top-level fixture did not execute its gate'
assert_fail_with \
    'post-gate added top-level evidence' \
    'baseline evidence set mismatch'

CANONICAL_CONTAINER="$TEST_TMP/canonical-substitution"
CANONICAL_PARENT="$CANONICAL_CONTAINER/private"
CANONICAL_BASELINE="$CANONICAL_PARENT/baseline"
CANONICAL_MARKER="$TEST_TMP/canonical-substitution.marker"
CANONICAL_COMMAND=(
    bash -c
    'mv -- "$1" "$1-original"; ln -s -- "$1-original" "$1"; printf "gate-ran\n" > "$2"'
    baseline-canonical-substitution
    "$CANONICAL_CONTAINER"
    "$CANONICAL_MARKER"
)
mkdir -p "$CANONICAL_PARENT"
chmod 0700 "$CANONICAL_PARENT"
seal_baseline \
    "$CANONICAL_BASELINE" "$TEST_REPO" make-validate 0 '' \
    "${CANONICAL_COMMAND[@]}"
capture_compare \
    "$TEST_COMPARATOR" "$CANONICAL_BASELINE" make-validate -- \
    "${CANONICAL_COMMAND[@]}"
[[ -f $CANONICAL_MARKER ]] || \
    fail 'canonical substitution fixture did not execute its gate'
assert_fail_with \
    'post-gate canonical baseline ancestor substitution' \
    'baseline path must be canonical and must not traverse a symlink'

BASELINE_COUNTER=$((BASELINE_COUNTER + 1))
MKDOCS_ROOT_SWAP_BASELINE="$TEST_TMP/baseline-$BASELINE_COUNTER"
MKDOCS_ROOT_SWAP_SITE="$MKDOCS_ROOT_SWAP_BASELINE/mkdocs-site"
MKDOCS_ROOT_SWAP_EXTERNAL="$TEST_TMP/mkdocs-root-swap-external"
MKDOCS_ROOT_SWAP_SENTINEL="$MKDOCS_ROOT_SWAP_EXTERNAL/sentinel"
MKDOCS_ROOT_SWAP_MARKER="$TEST_TMP/mkdocs-root-swap.marker"
mkdir -p "$MKDOCS_ROOT_SWAP_EXTERNAL"
printf 'external-sentinel\n' > "$MKDOCS_ROOT_SWAP_SENTINEL"
chmod 0400 "$MKDOCS_ROOT_SWAP_SENTINEL"
chmod 0500 "$MKDOCS_ROOT_SWAP_EXTERNAL"
MKDOCS_ROOT_SWAP_EXTERNAL_MODE=$(stat -c '%a' "$MKDOCS_ROOT_SWAP_EXTERNAL")
MKDOCS_ROOT_SWAP_SENTINEL_MODE=$(stat -c '%a' "$MKDOCS_ROOT_SWAP_SENTINEL")
MKDOCS_ROOT_SWAP_SENTINEL_HASH=$(sha256sum \
    "$MKDOCS_ROOT_SWAP_SENTINEL" | awk '{print $1}')
MKDOCS_ROOT_SWAP_COMMAND=(
    bash -c
    'chmod 0755 "$4"; rmdir -- "$1"; ln -s -- "$2" "$1"; chmod 0555 "$4"; printf "gate-ran\n" > "$3"'
    baseline-mkdocs-root-swap
    "$MKDOCS_ROOT_SWAP_SITE"
    "$MKDOCS_ROOT_SWAP_EXTERNAL"
    "$MKDOCS_ROOT_SWAP_MARKER"
    "$MKDOCS_ROOT_SWAP_BASELINE"
)
seal_baseline \
    "$MKDOCS_ROOT_SWAP_BASELINE" "$TEST_REPO" mkdocs 0 '' \
    "${MKDOCS_ROOT_SWAP_COMMAND[@]}"
capture_compare \
    "$TEST_COMPARATOR" "$MKDOCS_ROOT_SWAP_BASELINE" mkdocs -- \
    "${MKDOCS_ROOT_SWAP_COMMAND[@]}"
[[ -f $MKDOCS_ROOT_SWAP_MARKER ]] || \
    fail 'mkdocs root-symlink fixture did not execute its gate'
[[ $COMPARE_STATUS -ne 0 ]] || \
    fail 'mkdocs root-symlink fixture unexpectedly passed'
[[ $(stat -c '%a' "$MKDOCS_ROOT_SWAP_EXTERNAL") == \
    "$MKDOCS_ROOT_SWAP_EXTERNAL_MODE" ]] || \
    fail 'mkdocs root-symlink cleanup changed the external directory mode'
[[ $(stat -c '%a' "$MKDOCS_ROOT_SWAP_SENTINEL") == \
    "$MKDOCS_ROOT_SWAP_SENTINEL_MODE" ]] || \
    fail 'mkdocs root-symlink cleanup changed the external sentinel mode'
[[ $(sha256sum "$MKDOCS_ROOT_SWAP_SENTINEL" | awk '{print $1}') == \
    "$MKDOCS_ROOT_SWAP_SENTINEL_HASH" ]] || \
    fail 'mkdocs root-symlink cleanup changed the external sentinel content'

BASELINE_COUNTER=$((BASELINE_COUNTER + 1))
MKDOCS_NESTED_LINK_BASELINE="$TEST_TMP/baseline-$BASELINE_COUNTER"
MKDOCS_NESTED_LINK_SITE="$MKDOCS_NESTED_LINK_BASELINE/mkdocs-site"
MKDOCS_NESTED_LINK_EXTERNAL="$TEST_TMP/mkdocs-nested-link-external"
MKDOCS_NESTED_LINK_SENTINEL="$MKDOCS_NESTED_LINK_EXTERNAL/sentinel"
MKDOCS_NESTED_LINK_MARKER="$TEST_TMP/mkdocs-nested-link.marker"
mkdir -p "$MKDOCS_NESTED_LINK_EXTERNAL"
printf 'nested-external-sentinel\n' > "$MKDOCS_NESTED_LINK_SENTINEL"
chmod 0400 "$MKDOCS_NESTED_LINK_SENTINEL"
chmod 0500 "$MKDOCS_NESTED_LINK_EXTERNAL"
MKDOCS_NESTED_LINK_EXTERNAL_MODE=$(stat -c '%a' \
    "$MKDOCS_NESTED_LINK_EXTERNAL")
MKDOCS_NESTED_LINK_SENTINEL_MODE=$(stat -c '%a' \
    "$MKDOCS_NESTED_LINK_SENTINEL")
MKDOCS_NESTED_LINK_SENTINEL_HASH=$(sha256sum \
    "$MKDOCS_NESTED_LINK_SENTINEL" | awk '{print $1}')
MKDOCS_NESTED_LINK_COMMAND=(
    bash -c
    'mkdir "$1/generated"; ln -s -- "$2" "$1/generated/external"; printf "gate-ran\n" > "$3"'
    baseline-mkdocs-nested-link
    "$MKDOCS_NESTED_LINK_SITE"
    "$MKDOCS_NESTED_LINK_EXTERNAL"
    "$MKDOCS_NESTED_LINK_MARKER"
)
seal_baseline \
    "$MKDOCS_NESTED_LINK_BASELINE" "$TEST_REPO" mkdocs 0 '' \
    "${MKDOCS_NESTED_LINK_COMMAND[@]}"
capture_compare \
    "$TEST_COMPARATOR" "$MKDOCS_NESTED_LINK_BASELINE" mkdocs -- \
    "${MKDOCS_NESTED_LINK_COMMAND[@]}"
[[ -f $MKDOCS_NESTED_LINK_MARKER ]] || \
    fail 'mkdocs nested-symlink fixture did not execute its gate'
assert_pass 'mkdocs nested symlink is removed without following it'
[[ $(stat -c '%a' "$MKDOCS_NESTED_LINK_EXTERNAL") == \
    "$MKDOCS_NESTED_LINK_EXTERNAL_MODE" ]] || \
    fail 'mkdocs nested-symlink cleanup changed the external directory mode'
[[ $(stat -c '%a' "$MKDOCS_NESTED_LINK_SENTINEL") == \
    "$MKDOCS_NESTED_LINK_SENTINEL_MODE" ]] || \
    fail 'mkdocs nested-symlink cleanup changed the external sentinel mode'
[[ $(sha256sum "$MKDOCS_NESTED_LINK_SENTINEL" | awk '{print $1}') == \
    "$MKDOCS_NESTED_LINK_SENTINEL_HASH" ]] || \
    fail 'mkdocs nested-symlink cleanup changed the external sentinel content'

MKDOCS_SIGNAL_BIN="$TEST_TMP/mkdocs-signal-bin"
mkdir -p "$MKDOCS_SIGNAL_BIN"
cat > "$MKDOCS_SIGNAL_BIN/chmod" <<'SCRIPT'
#!/usr/bin/env bash
set -euo pipefail
if (( $# == 2 )) && \
    [[ $1 == 0755 && $2 == "${SIGNAL_MKDOCS_SITE:?}" ]]; then
    printf '%s\n' "$PPID" > "${COMPARATOR_PID_FILE:?}"
fi
exec "${REAL_CHMOD:?}" "$@"
SCRIPT
chmod 0755 "$MKDOCS_SIGNAL_BIN/chmod"

BASELINE_COUNTER=$((BASELINE_COUNTER + 1))
MKDOCS_SIGNAL_BASELINE="$TEST_TMP/baseline-$BASELINE_COUNTER"
MKDOCS_SIGNAL_SITE="$MKDOCS_SIGNAL_BASELINE/mkdocs-site"
MKDOCS_SIGNAL_EXTERNAL="$TEST_TMP/mkdocs-signal-external"
MKDOCS_SIGNAL_SENTINEL="$MKDOCS_SIGNAL_EXTERNAL/sentinel"
MKDOCS_SIGNAL_MARKER="$TEST_TMP/mkdocs-signal.marker"
MKDOCS_SIGNAL_PID_FILE="$TEST_TMP/mkdocs-signal.pid"
mkdir -p "$MKDOCS_SIGNAL_EXTERNAL"
printf 'signal-external-sentinel\n' > "$MKDOCS_SIGNAL_SENTINEL"
chmod 0400 "$MKDOCS_SIGNAL_SENTINEL"
chmod 0500 "$MKDOCS_SIGNAL_EXTERNAL"
MKDOCS_SIGNAL_EXTERNAL_MODE=$(stat -c '%a' "$MKDOCS_SIGNAL_EXTERNAL")
MKDOCS_SIGNAL_SENTINEL_MODE=$(stat -c '%a' "$MKDOCS_SIGNAL_SENTINEL")
MKDOCS_SIGNAL_SENTINEL_HASH=$(sha256sum \
    "$MKDOCS_SIGNAL_SENTINEL" | awk '{print $1}')
MKDOCS_SIGNAL_COMMAND=(
    bash -c
    'chmod 0755 "$5"; rmdir -- "$1"; ln -s -- "$2" "$1"; chmod 0555 "$5"; printf "gate-ran\n" > "$3"; comparator_pid=$(cat "$4"); kill -TERM "$comparator_pid"; sleep 0.1'
    baseline-mkdocs-signal-root-swap
    "$MKDOCS_SIGNAL_SITE"
    "$MKDOCS_SIGNAL_EXTERNAL"
    "$MKDOCS_SIGNAL_MARKER"
    "$MKDOCS_SIGNAL_PID_FILE"
    "$MKDOCS_SIGNAL_BASELINE"
)
seal_baseline \
    "$MKDOCS_SIGNAL_BASELINE" "$TEST_REPO" mkdocs 0 '' \
    "${MKDOCS_SIGNAL_COMMAND[@]}"
capture_compare env \
    PATH="$MKDOCS_SIGNAL_BIN:$PATH" \
    REAL_CHMOD="$(command -v chmod)" \
    SIGNAL_MKDOCS_SITE="$MKDOCS_SIGNAL_SITE" \
    COMPARATOR_PID_FILE="$MKDOCS_SIGNAL_PID_FILE" \
    "$TEST_COMPARATOR" "$MKDOCS_SIGNAL_BASELINE" mkdocs -- \
    "${MKDOCS_SIGNAL_COMMAND[@]}"
[[ -f $MKDOCS_SIGNAL_MARKER ]] || \
    fail 'mkdocs signal-cleanup fixture did not execute its gate'
[[ $COMPARE_STATUS -ne 0 ]] || \
    fail 'mkdocs signal-cleanup fixture unexpectedly passed'
[[ $(stat -c '%a' "$MKDOCS_SIGNAL_EXTERNAL") == \
    "$MKDOCS_SIGNAL_EXTERNAL_MODE" ]] || \
    fail 'mkdocs signal cleanup changed the external directory mode'
[[ $(stat -c '%a' "$MKDOCS_SIGNAL_SENTINEL") == \
    "$MKDOCS_SIGNAL_SENTINEL_MODE" ]] || \
    fail 'mkdocs signal cleanup changed the external sentinel mode'
[[ $(sha256sum "$MKDOCS_SIGNAL_SENTINEL" | awk '{print $1}') == \
    "$MKDOCS_SIGNAL_SENTINEL_HASH" ]] || \
    fail 'mkdocs signal cleanup changed the external sentinel content'

BASELINE_COUNTER=$((BASELINE_COUNTER + 1))
MKDOCS_BASELINE="$TEST_TMP/baseline-$BASELINE_COUNTER"
MKDOCS_COMMAND=(
    bash -c
    'printf "generated\n" > "$1/generated"; exit 7'
    baseline-mkdocs
    "$MKDOCS_BASELINE/mkdocs-site"
)
seal_baseline \
    "$MKDOCS_BASELINE" "$TEST_REPO" mkdocs 7 '' "${MKDOCS_COMMAND[@]}"
capture_compare \
    "$TEST_COMPARATOR" "$MKDOCS_BASELINE" mkdocs -- \
    "${MKDOCS_COMMAND[@]}"
assert_pass 'mkdocs output directory restoration'
[[ $(stat -c '%a' "$MKDOCS_BASELINE/mkdocs-site") == 555 ]] || \
    fail 'mkdocs-site mode was not restored to 0555'
[[ -z $(find "$MKDOCS_BASELINE/mkdocs-site" -mindepth 1 -print -quit) ]] || \
    fail 'mkdocs-site was not restored to an empty directory'
(
    cd "$MKDOCS_BASELINE"
    sha256sum -c manifest.sha256 >/dev/null
) || fail 'mkdocs comparison changed baseline evidence'
sha256sum -c "${MKDOCS_BASELINE}.manifest.sha256" >/dev/null || \
    fail 'mkdocs comparison changed the external anchor'

SIGNAL_BIN="$TEST_TMP/signal-bin"
mkdir -p "$SIGNAL_BIN"
cat > "$SIGNAL_BIN/chmod" <<'SCRIPT'
#!/usr/bin/env bash
set -euo pipefail
if [[ ${1:-} == 0755 && ${2:-} == */mkdocs-site ]]; then
    "${REAL_CHMOD:?}" "$@"
    kill -TERM "$PPID"
    "${REAL_SLEEP:?}" 0.1
    exit 0
fi
exec "${REAL_CHMOD:?}" "$@"
SCRIPT
chmod 0755 "$SIGNAL_BIN/chmod"

BASELINE_COUNTER=$((BASELINE_COUNTER + 1))
SIGNAL_BASELINE="$TEST_TMP/baseline-$BASELINE_COUNTER"
SIGNAL_COMMAND=(bash -c true)
seal_baseline \
    "$SIGNAL_BASELINE" "$TEST_REPO" mkdocs 0 '' "${SIGNAL_COMMAND[@]}"
capture_compare env \
    PATH="$SIGNAL_BIN:$PATH" \
    REAL_CHMOD="$(command -v chmod)" \
    REAL_SLEEP="$(command -v sleep)" \
    "$TEST_COMPARATOR" "$SIGNAL_BASELINE" mkdocs -- \
    "${SIGNAL_COMMAND[@]}"
[[ $(stat -c '%a' "$SIGNAL_BASELINE/mkdocs-site") == 555 ]] || \
    fail 'signal during mkdocs preparation left mkdocs-site writable'
[[ -z $(find "$SIGNAL_BASELINE/mkdocs-site" -mindepth 1 -print -quit) ]] || \
    fail 'signal during mkdocs preparation left generated output'
[[ $COMPARE_STATUS -ne 0 ]] || fail 'signal-window fixture unexpectedly completed successfully'

printf 'PASS: local Pi baseline comparator tests\n'
