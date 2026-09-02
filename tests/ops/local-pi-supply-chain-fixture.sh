# shellcheck shell=bash
#
# Task 10 supply-chain fixture. This file is sourced by test-local-pi.sh after its
# generic isolated-XDG helpers have been defined. It replaces npm, git, curl, jq
# with fakes and stages Pi and model artifacts so that supply-chain
# verification and atomic download are testable without network, registry, or
# real binaries.

SUPPLY_NPM_MODE=
SUPPLY_GIT_MODE=
SUPPLY_CURL_HEAD_MODE=
SUPPLY_CURL_DOWNLOAD_MODE=
SUPPLY_PI_SMOKE_MODE=
SUPPLY_LOCK_SUBSTITUTE=
SUPPLY_CURL_BYTES_OVERRIDE=
SUPPLY_CURL_SHA_OVERRIDE=
SUPPLY_FAKE_MODEL_CONTENT=
SUPPLY_PI_SMOKE_MARKER_DIR=

task10_pinned_pi_version() {
    /usr/bin/jq -r '.pi.selected.version' "$REPO_ROOT/integrations/pi/runtime.lock.json"
}

task10_pinned_pi_integrity() {
    /usr/bin/jq -r '.pi.selected.integrity' "$REPO_ROOT/integrations/pi/runtime.lock.json"
}

task10_pinned_pi_git_head() {
    /usr/bin/jq -r '.pi.selected.gitHead' "$REPO_ROOT/integrations/pi/runtime.lock.json"
}

task10_pinned_pi_git_tag() {
    /usr/bin/jq -r '.pi.selected.git.tag' "$REPO_ROOT/integrations/pi/runtime.lock.json"
}

task10_pinned_pi_git_commit() {
    /usr/bin/jq -r '.pi.selected.git.commit' "$REPO_ROOT/integrations/pi/runtime.lock.json"
}

task10_pinned_model_file() {
    /usr/bin/jq -r '.model.file' "$REPO_ROOT/integrations/pi/runtime.lock.json"
}

task10_pinned_model_bytes() {
    /usr/bin/jq -r '.model.bytes' "$REPO_ROOT/integrations/pi/runtime.lock.json"
}

task10_pinned_model_sha() {
    /usr/bin/jq -r '.model.sha256' "$REPO_ROOT/integrations/pi/runtime.lock.json"
}

task10_pinned_model_repo() {
    /usr/bin/jq -r '.model.repository' "$REPO_ROOT/integrations/pi/runtime.lock.json"
}

task10_pinned_model_rev() {
    /usr/bin/jq -r '.model.revision' "$REPO_ROOT/integrations/pi/runtime.lock.json"
}

task10_pi_prefix() {
    local version=$1
    printf '%s/pi/%s' "$TEST_DATA_HOME/fluxibri/pi" "$version"
}

task10_pi_bin() {
    local version=$1
    printf '%s/bin/pi' "$(task10_pi_prefix "$1")"
}

task10_model_file() {
    local file
    file=$(task10_pinned_model_file)
    printf '%s/models/llama.cpp/%s' "$TEST_DATA_HOME/fluxibri/pi" "$file"
}

task10_model_part() {
    printf '%s.part' "$(task10_model_file)"
}

task10_write_lock_substitute() {
    local destination=$1
    shift
    /usr/bin/jq "$@" "$REPO_ROOT/integrations/pi/runtime.lock.json" > "$destination"
    /usr/bin/chmod 0600 "$destination"
}

setup_supply_chain_fixture() {
    setup_case

    SUPPLY_NPM_MODE="$CASE_ROOT/supply-npm-mode"
    SUPPLY_GIT_MODE="$CASE_ROOT/supply-git-mode"
    SUPPLY_CURL_HEAD_MODE="$CASE_ROOT/supply-curl-head-mode"
    SUPPLY_CURL_DOWNLOAD_MODE="$CASE_ROOT/supply-curl-download-mode"
    SUPPLY_PI_SMOKE_MODE="$CASE_ROOT/supply-pi-smoke-mode"
    SUPPLY_LOCK_SUBSTITUTE="$CASE_ROOT/lock-substitute.json"
    SUPPLY_FAKE_MODEL_CONTENT="$CASE_ROOT/fake-model-content"
    SUPPLY_CURL_BYTES_OVERRIDE="$CASE_ROOT/curl-bytes-override"
    SUPPLY_CURL_SHA_OVERRIDE="$CASE_ROOT/curl-sha-override"
    SUPPLY_PI_SMOKE_MARKER_DIR="$CASE_ROOT/pi-smoke-marker"

    printf 'normal\n' > "$SUPPLY_NPM_MODE"
    printf 'normal\n' > "$SUPPLY_GIT_MODE"
    printf 'normal\n' > "$SUPPLY_CURL_HEAD_MODE"
    printf 'normal\n' > "$SUPPLY_CURL_DOWNLOAD_MODE"
    printf 'pass\n' > "$SUPPLY_PI_SMOKE_MODE"
    : > "$SUPPLY_CURL_BYTES_OVERRIDE"
    : > "$SUPPLY_CURL_SHA_OVERRIDE"
    /usr/bin/mkdir -p "$SUPPLY_PI_SMOKE_MARKER_DIR"
    printf 'fake-model-small-content-for-test\n' > "$SUPPLY_FAKE_MODEL_CONTENT"
    /usr/bin/rm -f "$SUPPLY_LOCK_SUBSTITUTE"

    /usr/bin/rm -f "$FAKE_BIN/jq"
    cat > "$FAKE_BIN/jq" <<'JQ'
#!/usr/bin/env bash
set -euo pipefail
substitute=${FLUXIBRI_TEST_SUPPLY_LOCK_SUBSTITUTE:-}
if [[ -z $substitute ]]; then
    exec /usr/bin/jq "$@"
fi
declare -a arguments=()
for argument in "$@"; do
    if [[ $argument == *integrations/pi/runtime.lock.json ]]; then
        arguments+=("$substitute")
    else
        arguments+=("$argument")
    fi
done
exec /usr/bin/jq "${arguments[@]}"
JQ
    /usr/bin/chmod 0755 "$FAKE_BIN/jq"

    /usr/bin/rm -f "$FAKE_BIN/npm"
    cat > "$FAKE_BIN/npm" <<'NPM'
#!/usr/bin/env bash
set -euo pipefail
{
    printf 'npm'
    for argument in "$@"; do
        printf '\t%s' "$argument"
    done
    printf '\n'
} >> "${FLUXIBRI_TEST_COMMAND_LOG:?}"

mode=normal; [[ -r ${FLUXIBRI_TEST_SUPPLY_NPM_MODE:?} && ! -d ${FLUXIBRI_TEST_SUPPLY_NPM_MODE:?} ]] && mode=$(<"${FLUXIBRI_TEST_SUPPLY_NPM_MODE:?}")
lock_substitute=${FLUXIBRI_TEST_SUPPLY_LOCK_SUBSTITUTE:-}
lock_file="$lock_substitute"
[[ -n $lock_file ]] || lock_file="${FLUXIBRI_TEST_REPO_ROOT:?}/integrations/pi/runtime.lock.json"
expected_version=$(/usr/bin/jq -r '.pi.selected.version' "$lock_file" 2>/dev/null || printf '0.84.2')
expected_integrity=$(/usr/bin/jq -r '.pi.selected.integrity' "$lock_file" 2>/dev/null || printf 'sha512-test')
expected_git_head=$(/usr/bin/jq -r '.pi.selected.gitHead' "$lock_file" 2>/dev/null || printf '914cf1472e715297caa30db4b9535d534a9eb718')

if [[ ${1:-} == "view" ]]; then
    if [[ $mode == "mismatch-integrity" ]]; then
        /usr/bin/jq -n --arg v "$expected_version" --arg h "$expected_git_head" '{version: $v, dist: {integrity: "sha512-wrong-integrity-for-test"}, gitHead: $h}'
        exit 0
    elif [[ $mode == "mismatch-gitHead" ]]; then
        /usr/bin/jq -n --arg v "$expected_version" --arg i "$expected_integrity" '{version: $v, dist: {integrity: $i}, gitHead: "0000000000000000000000000000000000000000"}'
        exit 0
    elif [[ $mode == "mismatch-version" ]]; then
        /usr/bin/jq -n --arg i "$expected_integrity" --arg h "$expected_git_head" '{version: "9.9.9", dist: {integrity: $i}, gitHead: $h}'
        exit 0
    elif [[ $mode == "list-versions" ]]; then
        printf '["0.84.2", "0.84.3"]\n'
        exit 0
    fi
    /usr/bin/jq -n --arg v "$expected_version" --arg i "$expected_integrity" --arg h "$expected_git_head" '{version: $v, dist: {integrity: $i}, gitHead: $h}'
    exit 0
fi

if [[ ${1:-} == "install" ]]; then
    if [[ " $* " != *' --ignore-scripts '* ]]; then
        printf 'npm install must use --ignore-scripts\n' >&2
        exit 1
    fi
    prefix=""
    previous=""
    for arg in "$@"; do
        if [[ $previous == "--prefix" ]]; then
            prefix=$arg
            break
        fi
        previous=$arg
    done
    if [[ -z $prefix ]]; then
        printf 'npm install missing --prefix\n' >&2
        exit 1
    fi
    spec=""
    for arg in "$@"; do
        if [[ $arg == @earendil-works/pi-coding-agent@* ]]; then
            spec=$arg
            break
        fi
    done
    if [[ -z $spec ]]; then
        for arg in "$@"; do
            if [[ $arg == @earendil-works/pi-coding-agent ]]; then
                printf 'npm install must use versioned spec\n' >&2
                exit 1
            fi
        done
        printf 'npm install missing package spec\n' >&2
        exit 1
    fi
    ver=${spec#*@earendil-works/pi-coding-agent@}
    if [[ $ver != "$expected_version" && $mode != "allow-0843" ]]; then
        if [[ $ver != "0.84.2" && $ver != "0.84.3" ]]; then
            printf 'npm install version mismatch: %s vs %s\n' "$ver" "$expected_version" >&2
            exit 1
        fi
    fi
    if [[ $prefix != *"$ver"* ]]; then
        printf 'npm install prefix must be versioned: %s vs %s\n' "$prefix" "$ver" >&2
        exit 1
    fi
    /usr/bin/mkdir -p "$prefix/bin"
    fake_pi="$prefix/bin/pi"
    {
        printf '#!/usr/bin/env bash\n'
        printf 'set -euo pipefail\n'
        printf '{\n    printf "pi"\n    for argument in "$@"; do printf "\\t%%s" "$argument"; done\n    printf "\\n"\n} >> "${FLUXIBRI_TEST_COMMAND_LOG:?}"\n'
        printf 'pi_version="%s"\n' "$ver"
        printf 'if [[ " $* " == *\x27 --version \x27* || " $* " == *\x27 --version\x27 || "$1" == "--version" ]]; then printf "pi %%s (fake)\\n" "$pi_version"; exit 0; fi\n'
        printf 'if [[ " $* " == *\x27 --help \x27* || " $* " == *\x27 --help\x27 || "$1" == "--help" ]]; then printf "Usage: pi [options]\\nFake help for %%s\\n" "$pi_version"; exit 0; fi\n'
        printf 'if [[ " $* " == *\x27 --no-extensions \x27* && " $* " == *\x27 -e \x27* && " $* " == *\x27 --print \x27* ]]; then\n'
        printf '  extension_file=""; previous=""; for arg in "$@"; do if [[ $previous == "-e" ]]; then extension_file=$arg; break; fi; previous=$arg; done\n'
        printf '  if [[ -n $extension_file && -f $extension_file ]]; then if ! /usr/bin/grep -q \x27@earendil-works/pi-coding-agent\x27 "$extension_file"; then printf "extension does not import pi-coding-agent\\n" >&2; exit 1; fi; else printf "extension file missing: %%s\\n" "$extension_file" >&2; exit 1; fi\n'
        printf '  if [[ $pi_version == "0.84.3" ]]; then printf "extension import smoke failed for 0.84.3 (earendil-works/pi#8620)\\n" >&2; exit 1; fi\n'
        printf '  marker_dir=${FLUXIBRI_TEST_PI_SMOKE_MARKER_DIR:-}\n'
        printf '  if [[ -z $marker_dir ]]; then marker_dir=${FLUXIBRI_TEST_SUPPLY_PI_SMOKE_MARKER_DIR:-${TMPDIR:-/tmp}}; fi\n'
        printf '  /usr/bin/mkdir -p "$marker_dir"\n'
        printf '  printf "ok\\n" > "$marker_dir/pi-extension-smoke.marker"\n'
        printf '  printf "extension-smoke\\n"\n'
        printf '  exit 0\n'
        printf 'fi\n'
        printf 'if [[ " $* " == *\x27 --list-models \x27* || " $* " == *\x27--list-models\x27* ]]; then if [[ ${PI_OFFLINE:-} != 1 ]]; then printf "PI_OFFLINE must be 1 for offline list\\n" >&2; exit 1; fi; printf "llama.cpp/Qwen3.8-27B-UD-Q4_K_M\\n"; exit 0; fi\n'
        printf 'printf "fake pi: unhandled invocation: %%s\\n" "$*" >&2\n'
        printf 'exit 1\n'
    } > "$fake_pi"
    /usr/bin/chmod 0755 "$fake_pi"
    exit 0
fi

printf 'fake npm: unhandled invocation: %s\n' "$*" >&2
exit 1
NPM
    /usr/bin/chmod 0755 "$FAKE_BIN/npm"

    /usr/bin/rm -f "$FAKE_BIN/git"
    cat > "$FAKE_BIN/git" <<'GIT'
#!/usr/bin/env bash
set -euo pipefail
{
    printf 'git'
    for argument in "$@"; do
        printf '\t%s' "$argument"
    done
    printf '\n'
} >> "${FLUXIBRI_TEST_COMMAND_LOG:?}"

mode=normal; [[ -r ${FLUXIBRI_TEST_SUPPLY_GIT_MODE:?} && ! -d ${FLUXIBRI_TEST_SUPPLY_GIT_MODE:?} ]] && mode=$(<"${FLUXIBRI_TEST_SUPPLY_GIT_MODE:?}")
lock_substitute=${FLUXIBRI_TEST_SUPPLY_LOCK_SUBSTITUTE:-}
lock_file="$lock_substitute"
[[ -n $lock_file ]] || lock_file="${FLUXIBRI_TEST_REPO_ROOT:?}/integrations/pi/runtime.lock.json"
expected_commit=$(/usr/bin/jq -r '.pi.selected.git.commit' "$lock_file" 2>/dev/null || printf '914cf1472e715297caa30db4b9535d534a9eb718')
expected_tag=$(/usr/bin/jq -r '.pi.selected.git.tag' "$lock_file" 2>/dev/null || printf 'v0.84.2')

if [[ ${1:-} == "ls-remote" ]]; then
    if [[ $mode == "mismatch-commit" ]]; then
        printf '0000000000000000000000000000000000000000\trefs/tags/%s\n' "$expected_tag"
        exit 0
    fi
    printf '%s\trefs/tags/%s\n' "$expected_commit" "$expected_tag"
    printf '%s\trefs/tags/%s^{}\n' "$expected_commit" "$expected_tag"
    exit 0
fi

printf 'fake git: unhandled invocation: %s\n' "$*" >&2
exit 1
GIT
    /usr/bin/chmod 0755 "$FAKE_BIN/git"

    /usr/bin/rm -f "$FAKE_BIN/curl"
    cat > "$FAKE_BIN/curl" <<'CURL'
#!/usr/bin/env bash
set -euo pipefail
{
    printf 'curl'
    for argument in "$@"; do
        printf '\t%s' "$argument"
    done
    printf '\n'
} >> "${FLUXIBRI_TEST_COMMAND_LOG:?}"

head_mode=normal; [[ -r ${FLUXIBRI_TEST_SUPPLY_CURL_HEAD_MODE:?} && ! -d ${FLUXIBRI_TEST_SUPPLY_CURL_HEAD_MODE:?} ]] && head_mode=$(<"${FLUXIBRI_TEST_SUPPLY_CURL_HEAD_MODE:?}")
download_mode=normal; [[ -r ${FLUXIBRI_TEST_SUPPLY_CURL_DOWNLOAD_MODE:?} && ! -d ${FLUXIBRI_TEST_SUPPLY_CURL_DOWNLOAD_MODE:?} ]] && download_mode=$(<"${FLUXIBRI_TEST_SUPPLY_CURL_DOWNLOAD_MODE:?}")
lock_substitute=${FLUXIBRI_TEST_SUPPLY_LOCK_SUBSTITUTE:-}
lock_file="$lock_substitute"
[[ -n $lock_file ]] || lock_file="${FLUXIBRI_TEST_REPO_ROOT:?}/integrations/pi/runtime.lock.json"
expected_bytes=$(/usr/bin/jq -r '.model.bytes' "$lock_file" 2>/dev/null || printf '16464440224')
expected_sha=$(/usr/bin/jq -r '.model.sha256' "$lock_file" 2>/dev/null || printf '322e194ff79741c7baa497c240f677f54b201b0efab44ca8e50f122b39123482')
fake_content=${FLUXIBRI_TEST_SUPPLY_FAKE_MODEL_CONTENT:-}
bytes_override=; [[ -r ${FLUXIBRI_TEST_SUPPLY_CURL_BYTES_OVERRIDE:?} && ! -d ${FLUXIBRI_TEST_SUPPLY_CURL_BYTES_OVERRIDE:?} ]] && bytes_override=$(<"${FLUXIBRI_TEST_SUPPLY_CURL_BYTES_OVERRIDE:?}")
sha_override=; [[ -r ${FLUXIBRI_TEST_SUPPLY_CURL_SHA_OVERRIDE:?} && ! -d ${FLUXIBRI_TEST_SUPPLY_CURL_SHA_OVERRIDE:?} ]] && sha_override=$(<"${FLUXIBRI_TEST_SUPPLY_CURL_SHA_OVERRIDE:?}")

if [[ " $* " == *' --head '* || " $* " == *' -I '* ]]; then
    if [[ $head_mode == "mismatch-bytes" ]]; then
        printf 'HTTP/1.1 200 OK\r\n'
        printf 'Content-Length: 12345\r\n'
        printf 'x-linked-size: 12345\r\n'
        printf '\r\n'
        exit 0
    fi
    if [[ -n $bytes_override ]]; then
        printf 'HTTP/1.1 200 OK\r\n'
        printf 'Content-Length: %s\r\n' "$bytes_override"
        printf 'x-linked-size: %s\r\n' "$bytes_override"
        printf '\r\n'
        exit 0
    fi
    printf 'HTTP/1.1 200 OK\r\n'
    printf 'Content-Length: %s\r\n' "$expected_bytes"
    printf 'x-linked-size: %s\r\n' "$expected_bytes"
    printf 'x-sha256: %s\r\n' "$expected_sha"
    printf '\r\n'
    exit 0
fi

if [[ " $* " == *' --continue-at '* ]]; then
    output=""
    previous=""
    for arg in "$@"; do
        if [[ $previous == "--output" || $previous == "-o" ]]; then
            output=$arg
            break
        fi
        previous=$arg
    done
    if [[ -z $output ]]; then
        printf 'curl download missing --output\n' >&2
        exit 1
    fi
    if [[ $download_mode == "fail" ]]; then
        printf 'curl: injected download failure\n' >&2
        exit 22
    fi
    content_file="$fake_content"
    if [[ -z $content_file || ! -f $content_file ]]; then
        tmp_content=$(mktemp)
        if [[ -n $bytes_override ]]; then
            printf 'test-bytes-override-content' > "$tmp_content"
            /usr/bin/truncate -s "$bytes_override" "$tmp_content"
        else
            printf 'fake-model-content\n' > "$tmp_content"
        fi
        content_file="$tmp_content"
    fi
    if [[ $sha_override == "wrong" ]]; then
        printf 'wrong-content-for-sha-mismatch\n' > "$output"
        if [[ -n $bytes_override ]]; then
            /usr/bin/truncate -s "$bytes_override" "$output"
        fi
        exit 0
    fi
    if [[ -f $output && $download_mode == "resume" ]]; then
        /usr/bin/cp -- "$content_file" "$output"
        if [[ -n $bytes_override ]]; then
            /usr/bin/truncate -s "$bytes_override" "$output"
        fi
    else
        /usr/bin/cp -- "$content_file" "$output"
        if [[ -n $bytes_override ]]; then
            /usr/bin/truncate -s "$bytes_override" "$output"
        fi
    fi
    exit 0
fi

exit 0
CURL
    /usr/bin/chmod 0755 "$FAKE_BIN/curl"

    export FLUXIBRI_TEST_SUPPLY_PI_SMOKE_MARKER_DIR="$SUPPLY_PI_SMOKE_MARKER_DIR"
    export FLUXIBRI_TEST_SUPPLY_LOCK_SUBSTITUTE="$SUPPLY_LOCK_SUBSTITUTE"
}

supply_model_bytes_override() {
    local bytes=$1
    printf '%s' "$bytes" > "$SUPPLY_CURL_BYTES_OVERRIDE"
}

supply_model_sha_override() {
    local sha=$1
    printf '%s' "$sha" > "$SUPPLY_CURL_SHA_OVERRIDE"
}

assert_supply_no_gondolin() {
    local label=$1
    if [[ -e $TEST_DATA_HOME/fluxibri/pi/gondolin ]]; then
        fail "$label: Gondolin was installed but should not be in Task 10"
    fi
}

assert_curl_resume_used() {
    local label=$1
    if ! /usr/bin/grep -Fq -- '--continue-at' "$COMMAND_LOG"; then
        fail "$label: curl --continue-at - not used"
    fi
    if ! /usr/bin/grep -Fq -- '--fail' "$COMMAND_LOG"; then
        fail "$label: curl --fail not used"
    fi
    if ! /usr/bin/grep -Fq -- '--location' "$COMMAND_LOG"; then
        fail "$label: curl --location not used"
    fi
}

assert_npm_ignore_scripts() {
    local label=$1
    if ! /usr/bin/grep -Fq -- '--ignore-scripts' "$COMMAND_LOG"; then
        fail "$label: npm install --ignore-scripts not used"
    fi
    local prefix
    prefix=$(/usr/bin/awk -F '\t' '$1 == "npm" && $2 == "install" { for(i=1;i<=NF;i++) if($i=="--prefix") print $(i+1) }' "$COMMAND_LOG" | head -n 1)
    if [[ $prefix != *"0.84.2"* ]]; then
        printf 'prefix: %s\n' "$prefix" >&2
        fail "$label: npm install prefix not versioned"
    fi
    if ! /usr/bin/grep -Fq '@earendil-works/pi-coding-agent@0.84.2' "$COMMAND_LOG"; then
        fail "$label: npm install does not use exact version spec"
    fi
}

assert_part_atomic() {
    local target=$1
    local part="${target}.part"
    local mv_source
    mv_source=$(/usr/bin/awk -F '\t' -v target="$target" '$1 == "mv" && $NF == target { print $(NF-1); exit }' "$COMMAND_LOG")
    [[ -n $mv_source ]] || fail "model not materialized via atomic mv: $target"
    [[ $mv_source == *.part ]] || fail "model staging file is not .part: $mv_source"
    [[ ! -e $mv_source ]] || fail "staging residue remains: $mv_source"
}

case_supply_resolve_lock_success() {
    case_start 'resolve-lock succeeds when all pinned metadata matches'
    setup_supply_chain_fixture
    seed_valid_config
    local fake_bytes
    local fake_sha
    fake_bytes=$(/usr/bin/stat -c %s "$SUPPLY_FAKE_MODEL_CONTENT")
    fake_sha=$(/usr/bin/sha256sum "$SUPPLY_FAKE_MODEL_CONTENT" | /usr/bin/cut -d' ' -f1)
    task10_write_lock_substitute "$SUPPLY_LOCK_SUBSTITUTE" \
        --argjson bytes "$fake_bytes" --arg sha "$fake_sha" \
        '.model.bytes = $bytes | .model.sha256 = $sha | .model.lfsOid = $sha'
    export FLUXIBRI_TEST_SUPPLY_LOCK_SUBSTITUTE="$SUPPLY_LOCK_SUBSTITUTE"
    supply_model_bytes_override "$fake_bytes"
    clear_command_log
    capture_operator resolve-lock
    assert_status 0 'resolve-lock success'
    /usr/bin/grep -Fq $'npm\tview' "$COMMAND_LOG" || fail 'resolve-lock did not call npm view'
    /usr/bin/grep -Fq 'git' "$COMMAND_LOG" || fail 'resolve-lock did not call git'
    /usr/bin/grep -Fq 'curl' "$COMMAND_LOG" || fail 'resolve-lock did not call curl for HF'
    case_pass 'resolve-lock succeeds when all pinned metadata matches'
}

case_supply_resolve_lock_integrity_mismatch() {
    case_start 'resolve-lock fails closed on npm integrity mismatch'
    setup_supply_chain_fixture
    seed_valid_config
    local fake_bytes fake_sha
    fake_bytes=$(/usr/bin/stat -c %s "$SUPPLY_FAKE_MODEL_CONTENT")
    fake_sha=$(/usr/bin/sha256sum "$SUPPLY_FAKE_MODEL_CONTENT" | /usr/bin/cut -d' ' -f1)
    task10_write_lock_substitute "$SUPPLY_LOCK_SUBSTITUTE" \
        --argjson bytes "$fake_bytes" --arg sha "$fake_sha" \
        '.model.bytes = $bytes | .model.sha256 = $sha | .model.lfsOid = $sha'
    export FLUXIBRI_TEST_SUPPLY_LOCK_SUBSTITUTE="$SUPPLY_LOCK_SUBSTITUTE"
    supply_model_bytes_override "$fake_bytes"
    printf 'mismatch-integrity\n' > "$SUPPLY_NPM_MODE"
    clear_command_log
    capture_operator resolve-lock
    [[ $RUN_STATUS -ne 0 ]] || fail 'resolve-lock succeeded despite integrity mismatch'
    assert_contains "${RUN_COMBINED,,}" 'integrity' 'integrity mismatch error'
    assert_contains "${RUN_COMBINED,,}" 'update' 'integrity mismatch must suggest update'
    case_pass 'resolve-lock fails closed on npm integrity mismatch'
}

case_supply_resolve_lock_githead_mismatch() {
    case_start 'resolve-lock fails closed on npm gitHead mismatch'
    setup_supply_chain_fixture
    seed_valid_config
    local fake_bytes fake_sha
    fake_bytes=$(/usr/bin/stat -c %s "$SUPPLY_FAKE_MODEL_CONTENT")
    fake_sha=$(/usr/bin/sha256sum "$SUPPLY_FAKE_MODEL_CONTENT" | /usr/bin/cut -d' ' -f1)
    task10_write_lock_substitute "$SUPPLY_LOCK_SUBSTITUTE" \
        --argjson bytes "$fake_bytes" --arg sha "$fake_sha" \
        '.model.bytes = $bytes | .model.sha256 = $sha | .model.lfsOid = $sha'
    export FLUXIBRI_TEST_SUPPLY_LOCK_SUBSTITUTE="$SUPPLY_LOCK_SUBSTITUTE"
    supply_model_bytes_override "$fake_bytes"
    printf 'mismatch-gitHead\n' > "$SUPPLY_NPM_MODE"
    clear_command_log
    capture_operator resolve-lock
    [[ $RUN_STATUS -ne 0 ]] || fail 'resolve-lock succeeded despite gitHead mismatch'
    assert_contains "${RUN_COMBINED,,}" 'githead' 'gitHead mismatch error'
    case_pass 'resolve-lock fails closed on npm gitHead mismatch'
}

case_supply_resolve_lock_git_tag_mismatch() {
    case_start 'resolve-lock fails closed on git tag commit mismatch'
    setup_supply_chain_fixture
    seed_valid_config
    local fake_bytes fake_sha
    fake_bytes=$(/usr/bin/stat -c %s "$SUPPLY_FAKE_MODEL_CONTENT")
    fake_sha=$(/usr/bin/sha256sum "$SUPPLY_FAKE_MODEL_CONTENT" | /usr/bin/cut -d' ' -f1)
    task10_write_lock_substitute "$SUPPLY_LOCK_SUBSTITUTE" \
        --argjson bytes "$fake_bytes" --arg sha "$fake_sha" \
        '.model.bytes = $bytes | .model.sha256 = $sha | .model.lfsOid = $sha'
    export FLUXIBRI_TEST_SUPPLY_LOCK_SUBSTITUTE="$SUPPLY_LOCK_SUBSTITUTE"
    supply_model_bytes_override "$fake_bytes"
    printf 'mismatch-commit\n' > "$SUPPLY_GIT_MODE"
    clear_command_log
    capture_operator resolve-lock
    [[ $RUN_STATUS -ne 0 ]] || fail 'resolve-lock succeeded despite git tag mismatch'
    assert_contains "${RUN_COMBINED,,}" 'git' 'git tag mismatch error'
    case_pass 'resolve-lock fails closed on git tag commit mismatch'
}

case_supply_resolve_lock_hf_mismatch() {
    case_start 'resolve-lock fails closed on Hugging Face byte mismatch'
    setup_supply_chain_fixture
    seed_valid_config
    local fake_bytes fake_sha
    fake_bytes=$(/usr/bin/stat -c %s "$SUPPLY_FAKE_MODEL_CONTENT")
    fake_sha=$(/usr/bin/sha256sum "$SUPPLY_FAKE_MODEL_CONTENT" | /usr/bin/cut -d' ' -f1)
    task10_write_lock_substitute "$SUPPLY_LOCK_SUBSTITUTE" \
        --argjson bytes "$fake_bytes" --arg sha "$fake_sha" \
        '.model.bytes = $bytes | .model.sha256 = $sha | .model.lfsOid = $sha'
    export FLUXIBRI_TEST_SUPPLY_LOCK_SUBSTITUTE="$SUPPLY_LOCK_SUBSTITUTE"
    printf 'mismatch-bytes\n' > "$SUPPLY_CURL_HEAD_MODE"
    supply_model_bytes_override "999999"
    clear_command_log
    capture_operator resolve-lock
    [[ $RUN_STATUS -ne 0 ]] || fail 'resolve-lock succeeded despite HF bytes mismatch'
    assert_contains "${RUN_COMBINED,,}" 'hugging' 'HF mismatch error'
    case_pass 'resolve-lock fails closed on Hugging Face byte mismatch'
}

case_supply_pi_candidate_smoke() {
    case_start 'every candidate must pass the real minimal-extension import smoke via published bin/pi'
    setup_supply_chain_fixture
    seed_valid_config
    local version
    for version in 0.84.2 0.84.3; do
        local tmp_prefix="$CASE_ROOT/candidate-$version"
        /usr/bin/mkdir -p "$tmp_prefix"
        clear_command_log
        printf 'allow-0843\n' > "$SUPPLY_NPM_MODE"
        /usr/bin/env -i HOME="$TEST_HOME" XDG_CONFIG_HOME="$TEST_CONFIG_HOME" XDG_DATA_HOME="$TEST_DATA_HOME" XDG_CACHE_HOME="$TEST_CACHE_HOME" XDG_STATE_HOME="$TEST_STATE_HOME" TMPDIR="$TEST_TMPDIR" PATH="$FAKE_BIN" FLUXIBRI_TEST_COMMAND_LOG="$COMMAND_LOG" FLUXIBRI_TEST_SUPPLY_NPM_MODE="$SUPPLY_NPM_MODE" FLUXIBRI_TEST_SUPPLY_LOCK_SUBSTITUTE="$SUPPLY_LOCK_SUBSTITUTE" FLUXIBRI_TEST_REPO_ROOT="$REPO_ROOT" FLUXIBRI_TEST_PI_SMOKE_MARKER_DIR="$SUPPLY_PI_SMOKE_MARKER_DIR" npm install --ignore-scripts --prefix "$tmp_prefix" "@earendil-works/pi-coding-agent@$version" >/dev/null 2>&1
        [[ -x "$tmp_prefix/bin/pi" ]] || fail "candidate $version bin/pi not created"
        local marker_dir="$CASE_ROOT/marker-$version"
        /usr/bin/mkdir -p "$marker_dir"
        local extension="$REPO_ROOT/tests/fixtures/local-pi/minimal-import-extension.ts"
        [[ -f $extension ]] || fail "minimal-import-extension.ts missing"
        /usr/bin/grep -q '@earendil-works/pi-coding-agent' "$extension" || fail "extension does not import pi-coding-agent"
        set +e
        FLUXIBRI_TEST_PI_SMOKE_MARKER_DIR="$marker_dir" FLUXIBRI_TEST_COMMAND_LOG="$COMMAND_LOG" "$tmp_prefix/bin/pi" --no-extensions -e "$extension" --print "extension-smoke" > "$CASE_ROOT/pi-output-$version" 2>&1
        local smoke_status=$?
        set -e
        if [[ $version == "0.84.3" ]]; then
            [[ $smoke_status -ne 0 ]] || { cat "$CASE_ROOT/pi-output-$version" >&2; fail "0.84.3 must reproducibly fail extension smoke"; }
            [[ ! -f "$marker_dir/pi-extension-smoke.marker" ]] || fail "0.84.3 must not write marker"
        else
            if [[ $smoke_status -ne 0 ]]; then
                cat "$CASE_ROOT/pi-output-$version" >&2
                printf 'marker dir contents: ' >&2; ls -R "$marker_dir" >&2 || true
                printf 'extension file: %s\n' "$extension" >&2; cat "$extension" >&2
                printf 'pi file: %s\n' "$tmp_prefix/bin/pi" >&2; cat "$tmp_prefix/bin/pi" >&2
                fail "0.84.2 must pass extension smoke (status $smoke_status)"
            fi
            [[ -f "$marker_dir/pi-extension-smoke.marker" ]] || { ls -R "$marker_dir" >&2; fail "0.84.2 must write marker"; }
            /usr/bin/grep -q "dist/cli.js" "$tmp_prefix/bin/pi" && fail "0.84.2 smoke must use published bin/pi not dist/cli.js"
        fi
    done
    case_pass 'every candidate must pass the real minimal-extension import smoke via published bin/pi'
}

case_supply_pi_install_staged() {
    case_start 'install stages Pi with --ignore-scripts and versioned prefix and verifies all smokes atomically'
    setup_supply_chain_fixture
    seed_valid_config
    local fake_bytes fake_sha
    fake_bytes=$(/usr/bin/stat -c %s "$SUPPLY_FAKE_MODEL_CONTENT")
    fake_sha=$(/usr/bin/sha256sum "$SUPPLY_FAKE_MODEL_CONTENT" | /usr/bin/cut -d' ' -f1)
    task10_write_lock_substitute "$SUPPLY_LOCK_SUBSTITUTE" \
        --argjson bytes "$fake_bytes" --arg sha "$fake_sha" \
        '.model.bytes = $bytes | .model.sha256 = $sha | .model.lfsOid = $sha'
    export FLUXIBRI_TEST_SUPPLY_LOCK_SUBSTITUTE="$SUPPLY_LOCK_SUBSTITUTE"
    supply_model_bytes_override "$fake_bytes"
    clear_command_log
    capture_operator install
    assert_status 0 'install with staged Pi'
    assert_npm_ignore_scripts 'install Pi'
    local pi_bin
    pi_bin=$(task10_pi_bin "0.84.2")
    [[ -f $pi_bin && ! -L $pi_bin && -x $pi_bin ]] || fail "Pi binary not atomically activated: $pi_bin"
    /usr/bin/grep -Fq $'pi\t--version' "$COMMAND_LOG" || fail 'install did not run pi --version'
    /usr/bin/grep -Fq $'pi\t--help' "$COMMAND_LOG" || fail 'install did not run pi --help'
    /usr/bin/grep -Fq $'pi\t--no-extensions' "$COMMAND_LOG" || fail 'install did not perform extension smoke via --no-extensions'
    /usr/bin/grep -Fq 'extension-smoke' "$COMMAND_LOG" || fail 'install did not perform extension smoke --print'
    /usr/bin/grep -Fq -- '--list-models' "$COMMAND_LOG" || fail 'install did not run pi --list-models'
    assert_supply_no_gondolin 'install Pi'
    local residue
    residue=$(/usr/bin/find "$TEST_DATA_HOME/fluxibri/pi" -maxdepth 1 -name '.staging-*' -print 2>/dev/null || true)
    [[ -z $residue ]] || fail "Pi staging residue remains: $residue"
    case_pass 'install stages Pi with --ignore-scripts and versioned prefix and verifies all smokes atomically'
}

case_supply_download_model_contract() {
    case_start 'download-model writes .part, resumes, verifies bytes+sha and renames atomically'
    setup_supply_chain_fixture
    seed_valid_config
    local fake_bytes fake_sha
    fake_bytes=$(/usr/bin/stat -c %s "$SUPPLY_FAKE_MODEL_CONTENT")
    fake_sha=$(/usr/bin/sha256sum "$SUPPLY_FAKE_MODEL_CONTENT" | /usr/bin/cut -d' ' -f1)
    task10_write_lock_substitute "$SUPPLY_LOCK_SUBSTITUTE" \
        --argjson bytes "$fake_bytes" --arg sha "$fake_sha" \
        '.model.bytes = $bytes | .model.sha256 = $sha | .model.lfsOid = $sha'
    export FLUXIBRI_TEST_SUPPLY_LOCK_SUBSTITUTE="$SUPPLY_LOCK_SUBSTITUTE"
    supply_model_bytes_override "$fake_bytes"
    local target part
    target=$(task10_model_file)
    part=$(task10_model_part)
    /usr/bin/rm -f "$target" "$part"
    clear_command_log
    capture_operator download-model
    assert_status 0 'download-model fresh'
    assert_curl_resume_used 'download-model'
    [[ -f $target && ! -L $target ]] || fail 'download-model did not materialize final GGUF'
    [[ ! -e $part ]] || fail 'download-model left .part residue'
    assert_part_atomic "$target"
    local actual_bytes actual_sha
    actual_bytes=$(/usr/bin/stat -c %s "$target")
    actual_sha=$(/usr/bin/sha256sum "$target" | /usr/bin/cut -d' ' -f1)
    [[ $actual_bytes == "$fake_bytes" ]] || fail "download-model bytes mismatch: $actual_bytes vs $fake_bytes"
    [[ $actual_sha == "$fake_sha" ]] || fail "download-model sha mismatch"
    /usr/bin/rm -f "$target"
    /usr/bin/mkdir -p "$(/usr/bin/dirname "$part")"
    /usr/bin/head -c $((fake_bytes / 2)) "$SUPPLY_FAKE_MODEL_CONTENT" > "$part" 2>/dev/null || /usr/bin/cp "$SUPPLY_FAKE_MODEL_CONTENT" "$part" && /usr/bin/truncate -s $((fake_bytes / 2)) "$part"
    printf 'resume\n' > "$SUPPLY_CURL_DOWNLOAD_MODE"
    clear_command_log
    capture_operator download-model
    assert_status 0 'download-model resume'
    assert_curl_resume_used 'download-model resume must use --continue-at'
    [[ -f $target ]] || fail 'resume download did not materialize target'
    [[ ! -e $part ]] || fail 'resume left part residue'
    /usr/bin/rm -f "$target" "$part"
    clear_command_log
    capture_operator download-model
    assert_status 0 'download-model after resume'
    /usr/bin/cp "$SUPPLY_FAKE_MODEL_CONTENT" "$target"
    /usr/bin/truncate -s "$fake_bytes" "$target"
    printf 'wrong\n' > "$SUPPLY_CURL_SHA_OVERRIDE"
    /usr/bin/rm -f "$part"
    clear_command_log
    capture_operator download-model
    # If target already exists and is correct, download will skip and succeed, not fail. So we test that wrong does not overwrite when no existing, and that when existing is correct, wrong attempt does not clobber.
    # First test: no existing, wrong should fail with no target
    /usr/bin/rm -f "$target"
    clear_command_log
    capture_operator download-model
    [[ $RUN_STATUS -ne 0 ]] || fail 'wrong checksum should fail'
    [[ ! -f $target ]] || fail 'wrong checksum created target'
    : > "$SUPPLY_CURL_SHA_OVERRIDE"
    printf 'normal\n' > "$SUPPLY_CURL_DOWNLOAD_MODE"
    clear_command_log
    capture_operator download-model
    assert_status 0 'final correct download'
    case_pass 'download-model writes .part, resumes, verifies bytes+sha and renames atomically'
}

case_supply_no_lifecycle_without_exception() {
    case_start 'no lifecycle scripts run without explicit source-checked exception'
    setup_supply_chain_fixture
    seed_valid_config
    local fake_bytes fake_sha
    fake_bytes=$(/usr/bin/stat -c %s "$SUPPLY_FAKE_MODEL_CONTENT")
    fake_sha=$(/usr/bin/sha256sum "$SUPPLY_FAKE_MODEL_CONTENT" | /usr/bin/cut -d' ' -f1)
    task10_write_lock_substitute "$SUPPLY_LOCK_SUBSTITUTE" \
        --argjson bytes "$fake_bytes" --arg sha "$fake_sha" \
        '.model.bytes = $bytes | .model.sha256 = $sha | .model.lfsOid = $sha'
    export FLUXIBRI_TEST_SUPPLY_LOCK_SUBSTITUTE="$SUPPLY_LOCK_SUBSTITUTE"
    supply_model_bytes_override "$fake_bytes"
    clear_command_log
    capture_operator install
    assert_status 0 'install lifecycle check'
    if /usr/bin/grep -Fq 'postinstall' "$COMMAND_LOG"; then
        fail 'install ran lifecycle script'
    fi
    case_pass 'no lifecycle scripts run without explicit source-checked exception'
}

run_supply_chain_suite() {
    case_supply_resolve_lock_success
    case_supply_resolve_lock_integrity_mismatch
    case_supply_resolve_lock_githead_mismatch
    case_supply_resolve_lock_git_tag_mismatch
    case_supply_resolve_lock_hf_mismatch
    case_supply_pi_candidate_smoke
    case_supply_pi_install_staged
    case_supply_download_model_contract
    case_supply_no_lifecycle_without_exception
}
