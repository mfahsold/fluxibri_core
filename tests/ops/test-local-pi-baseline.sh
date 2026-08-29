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

new_baseline make-validate 0 '' "${TRUE_COMMAND[@]}"
chmod 0755 "$CREATED_BASELINE"
printf 'unexpected\n' > "$CREATED_BASELINE/unknown-evidence"
chmod 0444 "$CREATED_BASELINE/unknown-evidence"
chmod 0555 "$CREATED_BASELINE"
capture_compare \
    "$TEST_COMPARATOR" "$CREATED_BASELINE" make-validate -- \
    "${TRUE_COMMAND[@]}"
assert_fail_with 'unknown evidence name' 'baseline evidence set mismatch'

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
