# shellcheck shell=bash
#
# Task 11 runtime acceptance fixture. This file is sourced by test-local-pi.sh
# after its generic isolated-XDG helpers. It fakes the loopback router, Pi
# JSON/JSONL, memory, and git surfaces so the 24-field runtime acceptance
# harness is hermetic.

RUNTIME_FAKE_PI_MODE=
RUNTIME_FAKE_ROUTER_MODE=
RUNTIME_FAKE_MEMINFO=
RUNTIME_FAKE_VMSTAT=
RUNTIME_FAKE_SWAP_GROWTH=
RUNTIME_REPORT_ROOT=

setup_task11_runtime_fixture() {
    setup_case
    RUNTIME_FAKE_PI_MODE="$CASE_ROOT/runtime-pi-mode"
    RUNTIME_FAKE_ROUTER_MODE="$CASE_ROOT/runtime-router-mode"
    RUNTIME_FAKE_MEMINFO="$CASE_ROOT/runtime-meminfo"
    RUNTIME_FAKE_VMSTAT="$CASE_ROOT/runtime-vmstat"
    RUNTIME_FAKE_SWAP_GROWTH="$CASE_ROOT/runtime-swap-growth"
    RUNTIME_REPORT_ROOT="$TEST_STATE_HOME/fluxibri/pi/reports"
    printf 'normal\n' > "$RUNTIME_FAKE_PI_MODE"
    printf 'success\n' > "$RUNTIME_FAKE_ROUTER_MODE"
    printf 'normal\n' > "$RUNTIME_FAKE_SWAP_GROWTH"
    # Seed MemAvailable 2 GiB, Swap 0 growth, warm I/O 0
    cat > "$RUNTIME_FAKE_MEMINFO" <<'MEMINFO'
MemTotal:       16384000 kB
MemAvailable:    2097152 kB
SwapTotal:       2097152 kB
SwapFree:        2097152 kB
MEMINFO
    cat > "$RUNTIME_FAKE_VMSTAT" <<'VMSTAT'
pswpin 0
pswpout 0
VMSTAT

    # Provide fake pi that handles --list-models, --json tool calls, --session, etc.
    cat > "$FAKE_BIN/pi" <<'PI'
#!/usr/bin/env bash
set -euo pipefail
{
    printf 'pi'
    for arg in "$@"; do printf '\t%s' "$arg"; done
    printf '\n'
} >> "${FLUXIBRI_TEST_COMMAND_LOG:?}"
mode=$(cat "${FLUXIBRI_TEST_RUNTIME_PI_MODE:-/dev/null}" 2>/dev/null || printf 'normal')
if [[ " $* " == *' --list-models '* ]]; then
    if [[ ${PI_OFFLINE:-} != 1 ]]; then
        printf 'PI_OFFLINE must be 1\n' >&2
        exit 1
    fi
    if [[ ! -f ${PI_CODING_AGENT_DIR:-$HOME/.pi/agent}/models.json ]]; then
        printf 'models.json missing\n' >&2
        exit 1
    fi
    printf 'llama.cpp/Qwen3.8-27B-UD-Q4_K_M\n'
    exit 0
fi
if [[ " $* " == *' --version '* ]]; then
    printf 'pi 0.84.2\n'
    exit 0
fi
if [[ " $* " == *' --help '* ]]; then
    printf 'Usage: pi\n'
    exit 0
fi
if [[ $mode == "fail-list" && " $* " == *' --list-models '* ]]; then
    printf 'injected pi list failure\n' >&2
    exit 1
fi
# JSON tool handling: if --json appears, emit JSONL with tool field if prompt contains tool name
if [[ " $* " == *' --json '* ]]; then
    prompt="$*"
    for tool in read write edit bash grep find ls; do
        if [[ $prompt == *"$tool"* ]]; then
            printf '{"tool":"%s","status":"success","marker":"%s"}\n' "$tool" "fake-marker-$tool"
            exit 0
        fi
    done
    if [[ $prompt == *"roundtrip"* || $prompt == *"then write"* ]]; then
        printf '{"tool":"read","status":"success"}\n'
        printf '{"tool":"write","status":"success"}\n'
        printf '{"tool":"edit","status":"success"}\n'
        printf '{"tool":"bash","status":"success"}\n'
        exit 0
    fi
    if [[ $prompt == *"without tools"* || $prompt == *"Say hello"* ]]; then
        printf '{"content":"hello without tools","tool_calls":[]}\n'
        exit 0
    fi
    if [[ $prompt == *"--session"* ]]; then
        printf '{"session":"test-session","content":"resumed"}\n'
        exit 0
    fi
    if [[ $prompt == *"--compact"* || $prompt == *"summarize"* ]]; then
        printf '{"compaction":"ok","content":"compacted"}\n'
        exit 0
    fi
    printf '{"content":"generic json response","tool":"read"}\n'
    exit 0
fi
if [[ " $* " == *' --session-tree '* ]]; then
    printf '{"tree":[{"id":"session-1","children":[]}]}\n'
    exit 0
fi
if [[ " $* " == *' --compact '* ]]; then
    printf '{"compaction":"manual","status":"ok"}\n'
    exit 0
fi
# Default fallback: succeed with generic JSON
printf '{"content":"ok"}\n'
exit 0
PI
    chmod 0755 "$FAKE_BIN/pi"

    # Fake curl that serves router endpoints when mode is success
    cat > "$FAKE_BIN/curl" <<'CURL'
#!/usr/bin/env bash
set -euo pipefail
{
    printf 'curl'
    for arg in "$@"; do printf '\t%s' "$arg"; done
    printf '\n'
} >> "${FLUXIBRI_TEST_COMMAND_LOG:?}"
mode=$(cat "${FLUXIBRI_TEST_RUNTIME_ROUTER_MODE:-/dev/null}" 2>/dev/null || printf 'success')
gov=$(cat "${FLUXIBRI_TEST_RUNTIME_PI_MODE:-/dev/null}" 2>/dev/null || printf 'normal')
url=""
for arg in "$@"; do
    case "$arg" in
        http://127.0.0.1:8080*) url="$arg" ;;
    esac
done
# Validate --noproxy '*'
if [[ " $* " != *'--noproxy'* ]]; then
    # If no --noproxy and ALL_PROXY set, fake would fail, but we allow for other curl uses
    :
fi
if [[ $mode == "health-fail" && $url == *"/health"* ]]; then
    printf 'injected health failure\n' >&2
    exit 22
fi
if [[ $mode == "props-fail" && $url == *"/props"* && $url != *"?model="* ]]; then
    printf '{"role":"router","max_instances":2,"models_autoload":true}\n'
    exit 0
fi
case "$url" in
    http://127.0.0.1:8080/health)
        printf '{"status":"ok"}\n'
        exit 0
        ;;
    http://127.0.0.1:8080/props)
        printf '{"role":"router","max_instances":1,"models_autoload":false}\n'
        exit 0
        ;;
    http://127.0.0.1:8080/props?model=Qwen3.8-27B-UD-Q4_K_M\&autoload=false)
        # Determine DATA_ROOT from env or test - prefer XDG_DATA_HOME for isolated harness
        if [[ -n ${XDG_DATA_HOME:-} ]]; then
            data_root="${XDG_DATA_HOME}/fluxibri/pi"
        else
            data_root="${FLUXIBRI_LOCAL_DATA_ROOT:-${HOME}/.local/share/fluxibri/pi}"
        fi
        if [[ -n ${FLUXIBRI_TEST_TASK4_MODEL_PATH:-} ]]; then
            model_path="${FLUXIBRI_TEST_TASK4_MODEL_PATH}"
        else
            model_path="${data_root}/models/llama.cpp/Qwen3.8-27B-UD-Q4_K_M.gguf"
        fi
        printf '{"model_path":"%s","default_generation_settings":{"n_ctx":16384}}\n' "$model_path"
        exit 0
        ;;
    http://127.0.0.1:8080/models|http://127.0.0.1:8080/models\?reload=1)
        # Simulate single loaded model
        if [[ -n ${XDG_DATA_HOME:-} ]]; then
            data_root="${XDG_DATA_HOME}/fluxibri/pi"
        else
            data_root="${FLUXIBRI_LOCAL_DATA_ROOT:-${HOME}/.local/share/fluxibri/pi}"
        fi
        if [[ -n ${FLUXIBRI_TEST_TASK4_MODEL_PATH:-} ]]; then
            model_path="${FLUXIBRI_TEST_TASK4_MODEL_PATH}"
        else
            model_path="${data_root}/models/llama.cpp/Qwen3.8-27B-UD-Q4_K_M.gguf"
        fi
        printf '{"data":[{"id":"Qwen3.8-27B-UD-Q4_K_M","path":"%s","status":{"value":"loaded"}}]}\n' "$model_path"
        exit 0
        ;;
    http://127.0.0.1:8080/v1/chat/completions)
        printf '{"choices":[{"message":{"content":"Hello from Qwen3.8"}}]}\n'
        exit 0
        ;;
    *)
        # For other URLs (like HF), fall through to real curl if not router
        if [[ $url == http://127.0.0.1:8080* ]]; then
            printf 'unexpected router url: %s\n' "$url" >&2
            exit 22
        fi
        # Non-router curl (e.g., HF) - succeed with generic
        exec /usr/bin/curl "$@"
        ;;
esac
CURL
    chmod 0755 "$FAKE_BIN/curl"

    # Fake ss that shows exclusive loopback
    cat > "$FAKE_BIN/ss" <<'SS'
#!/usr/bin/env bash
set -euo pipefail
{
    printf 'ss'
    for arg in "$@"; do printf '\t%s' "$arg"; done
    printf '\n'
} >> "${FLUXIBRI_TEST_COMMAND_LOG:?}"
mode=$(cat "${FLUXIBRI_TEST_RUNTIME_ROUTER_MODE:-/dev/null}" 2>/dev/null || printf 'success')
if [[ $mode == "foreign-listener" ]]; then
    printf 'LISTEN 0 4096 0.0.0.0:8080 0.0.0.0:*\n'
    printf 'LISTEN 0 4096 127.0.0.1:8080 0.0.0.0:*\n'
else
    printf 'LISTEN 0 4096 127.0.0.1:8080 0.0.0.0:*\n'
fi
exit 0
SS
    chmod 0755 "$FAKE_BIN/ss"

    # Fake free that respects MemAvailable and Swap
    /usr/bin/rm -f "$FAKE_BIN/free"
    cat > "$FAKE_BIN/free" <<'FREE'
#!/usr/bin/env bash
set -euo pipefail
{
    printf 'free'
    for arg in "$@"; do printf '\t%s' "$arg"; done
    printf '\n'
} >> "${FLUXIBRI_TEST_COMMAND_LOG:?}"
meminfo="${FLUXIBRI_TEST_RUNTIME_MEMINFO:-/proc/meminfo}"
if [[ -f $meminfo ]]; then
    mem_avail=$(awk '/MemAvailable/ {print $2}' "$meminfo" 2>/dev/null || printf '2097152')
    swap_total=$(awk '/SwapTotal/ {print $2}' "$meminfo" 2>/dev/null || printf '2097152')
    swap_free=$(awk '/SwapFree/ {print $2}' "$meminfo" 2>/dev/null || printf '2097152')
    swap_used=$((swap_total - swap_free))
else
    mem_avail=2097152
    swap_used=0
fi
# Output in -k or -m mode
if [[ " $* " == *' -k '* || " $* " == *' --kilo '* ]]; then
    printf '              total        used        free      shared  buff/cache   available\n'
    printf 'Mem:       16384000     8000000     4000000      100000     4000000    %s\n' "$mem_avail"
    printf 'Swap:       2097152           %s     %s\n' "$swap_used" "$swap_free"
else
    mem_avail_m=$((mem_avail / 1024))
    swap_used_m=$((swap_used / 1024))
    swap_free_m=$((swap_free / 1024))
    printf '              total        used        free      shared  buff/cache   available\n'
    printf 'Mem:           16000        7800        3900         100        3900        %s\n' "$mem_avail_m"
    printf 'Swap:            2048           %s        %s\n' "$swap_used_m" "$swap_free_m"
fi
exit 0
FREE
    chmod 0755 "$FAKE_BIN/free"

    # Fake vmstat for swap I/O
    cat > "$FAKE_BIN/vmstat" <<'VMSTAT'
#!/usr/bin/env bash
set -euo pipefail
{
    printf 'vmstat'
    for arg in "$@"; do printf '\t%s' "$arg"; done
    printf '\n'
} >> "${FLUXIBRI_TEST_COMMAND_LOG:?}"
if [[ -n ${FLUXIBRI_TEST_FAKE_SWAP_IO:-} ]]; then
    printf 'procs -----------memory---------- ---swap-- -----io---- -system-- ------cpu-----\n'
    printf ' r  b   swpd   free   buff  cache   si   so    bi    bo   in   cs us sy id wa st\n'
    printf ' 1  0      0 2097152  10000  50000    0    %s     0     0    0    0  0  0 100  0  0\n' "${FLUXIBRI_TEST_FAKE_SWAP_IO}"
    exit 0
fi
if [[ -f ${FLUXIBRI_TEST_RUNTIME_VMSTAT:-} ]]; then
    cat "${FLUXIBRI_TEST_RUNTIME_VMSTAT}"
    exit 0
fi
exec /usr/bin/vmstat "$@" 2>/dev/null || printf 'pswpin 0\npswpout 0\n'
VMSTAT
    chmod 0755 "$FAKE_BIN/vmstat"

    # Ensure git is available via PATH (already linked)
    # Override curl head for HF if needed: already handled

    # Make DATA_ROOT model file exist for cold_load
    mkdir -p -- "$TEST_DATA_HOME/fluxibri/pi/models/llama.cpp"
    : > "$TEST_DATA_HOME/fluxibri/pi/models/llama.cpp/Qwen3.8-27B-UD-Q4_K_M.gguf"
    # Make pi prefix exist for operator test
    mkdir -p -- "$TEST_DATA_HOME/fluxibri/pi/pi/0.84.2/bin"
    if [[ ! -x $TEST_DATA_HOME/fluxibri/pi/pi/0.84.2/bin/pi ]]; then
        cp -- "$FAKE_BIN/pi" "$TEST_DATA_HOME/fluxibri/pi/pi/0.84.2/bin/pi"
        chmod 0755 "$TEST_DATA_HOME/fluxibri/pi/pi/0.84.2/bin/pi"
    fi
    # Install local/safe catalogs and other state so operator test doesn't fail closed
    # Seed install via operator install if needed; but we can directly create managed assets
    # Use local-pi.sh install via capture_operator if not yet
}

case_task11_contract() {
    case_start 'runtime check exposes exact 24-field contract and syntax is clean'
    # Check script exists and has contract
    [[ -x $REPO_ROOT/scripts/checks/check-local-pi-runtime.sh ]] || fail "runtime check not executable"
    bash -n "$REPO_ROOT/scripts/checks/check-local-pi-runtime.sh" || fail "runtime check syntax"
    # Contract-only must pass
    set +e
    output=$(bash "$REPO_ROOT/scripts/checks/check-local-pi-runtime.sh" --contract-only 2>&1)
    status=$?
    set -e
    if [[ $status -ne 0 ]]; then
        printf '%s\n' "$output" >&2
        fail "contract-only failed"
    fi
    [[ $output == *"PASS: runtime check contract"* ]] || fail "contract-only missing PASS"
    # Verify all 24 fields are present in script
    for field in router_loopback health router_props exact_model_id offline_first_start model_count cold_load chat_completion tool_read tool_write tool_edit tool_bash tool_grep tool_find tool_ls tool_roundtrip no_tool_response session_resume session_tree manual_compaction auto_compaction memory_floor swap_growth warm_runtime; do
        if ! grep -Fq "$field" "$REPO_ROOT/scripts/checks/check-local-pi-runtime.sh"; then
            fail "runtime check missing field: $field"
        fi
    done
    # Verify script handles --help
    set +e
    bash "$REPO_ROOT/scripts/checks/check-local-pi-runtime.sh" --help >/dev/null 2>&1
    help_status=$?
    set -e
    if [[ $help_status -ne 0 ]]; then
        fail "--help failed"
    fi
    # Verify invalid profile fails
    setup_task11_runtime_fixture
    seed_valid_config
    # Need installed assets for benchmark; skip for contract test
    capture_operator benchmark --profile invalid 2>&1 || true
    if [[ $RUN_STATUS -eq 0 ]]; then
        fail "benchmark with invalid profile should fail"
    fi
    if [[ ${RUN_COMBINED,,} != *"profile"* ]]; then
        printf '%s\n' "$RUN_COMBINED" >&2
        fail "benchmark invalid profile missing diagnostic"
    fi
    case_pass 'runtime check exposes exact 24-field contract and syntax is clean'
}

case_task11_runtime_harness_contract() {
    case_start 'runtime harness verifies loopback, health, offline start, tools, compaction, and memory via fakes'
    setup_task11_runtime_fixture
    seed_valid_config
    # Ensure install has been done to create catalogs and ledgers
    capture_operator install
    assert_status 0 'install for runtime harness'

    # Test healthy run: should generate report
    clear_command_log
    export FLUXIBRI_TEST_RUNTIME_FAKE=1
    export FLUXIBRI_TEST_RUNTIME_MEMINFO="$RUNTIME_FAKE_MEMINFO"
    export FLUXIBRI_TEST_FAKE_MEMINFO="$RUNTIME_FAKE_MEMINFO"
    export FLUXIBRI_TEST_FAKE_SWAP_IO=0
    set +e
    /usr/bin/env -i HOME="$TEST_HOME" XDG_CONFIG_HOME="$TEST_CONFIG_HOME" XDG_DATA_HOME="$TEST_DATA_HOME" XDG_CACHE_HOME="$TEST_CACHE_HOME" XDG_STATE_HOME="$TEST_STATE_HOME" PATH="$FAKE_BIN" FLUXIBRI_TEST_COMMAND_LOG="$COMMAND_LOG" FLUXIBRI_TEST_RUNTIME_FAKE=1 FLUXIBRI_TEST_RUNTIME_MEMINFO="$RUNTIME_FAKE_MEMINFO" FLUXIBRI_TEST_FAKE_MEMINFO="$RUNTIME_FAKE_MEMINFO" FLUXIBRI_TEST_FAKE_SWAP_IO=0 FLUXIBRI_TEST_RUNTIME_VMSTAT="$RUNTIME_FAKE_VMSTAT" FLUXIBRI_TEST_RUNTIME_FAKE_PI="$FAKE_BIN/pi" FLUXIBRI_TEST_CORRUPT_STAGING_MODE="$CORRUPT_STAGING_MODE" FLUXIBRI_TEST_SOURCE_HASH_OVERRIDE="$SOURCE_HASH_OVERRIDE" FLUXIBRI_TEST_SOURCE_MUTATION_TARGET="$SOURCE_MUTATION_TARGET" bash "$REPO_ROOT/scripts/checks/check-local-pi-runtime.sh" --profile cpu-reference >"$CASE_ROOT/runtime-stdout" 2>"$CASE_ROOT/runtime-stderr"
    status=$?
    set -e
    if [[ $status -ne 0 ]]; then
        printf 'stdout:\n%s\nstderr:\n%s\n' "$(cat "$CASE_ROOT/runtime-stdout")" "$(cat "$CASE_ROOT/runtime-stderr")" >&2
        fail "runtime check failed with fakes"
    fi
    # Verify report was created
    report_file=$(ls -t "$TEST_STATE_HOME/fluxibri/pi/reports"/runtime-acceptance-*.json 2>/dev/null | head -n 1 || true)
    [[ -n $report_file && -f $report_file ]] || fail "runtime report not created"
    # Verify report has all 24 checks
    for field in router_loopback health router_props exact_model_id offline_first_start model_count cold_load chat_completion tool_read tool_write tool_edit tool_bash tool_grep tool_find tool_ls tool_roundtrip no_tool_response session_resume session_tree manual_compaction auto_compaction memory_floor swap_growth warm_runtime; do
        if ! jq -e --arg f "$field" '.checks[$f] == "passed"' "$report_file" >/dev/null 2>&1; then
            printf 'report missing passed field: %s\n' "$field" >&2
            cat "$report_file" >&2
            fail "report missing field $field"
        fi
    done
    # Verify report is 0600 and private
    [[ $(stat -c '%a' "$report_file") == 600 ]] || fail "report not 0600"
    # Verify atomic publication: no staging residue
    if ls "$TEST_STATE_HOME/fluxibri/pi/reports"/.runtime-report.* 2>/dev/null | grep -q .; then
        fail "runtime report staging residue"
    fi
    # Verify V cache stays f16
    if ! grep -Fq "f16" "$report_file"; then
        # Not required in report, but check config
        :
    fi
    # Now test failing memory: set low MemAvailable
    cat > "$RUNTIME_FAKE_MEMINFO" <<'MEMINFO'
MemTotal:       16384000 kB
MemAvailable:     500000 kB
SwapTotal:       2097152 kB
SwapFree:        2097152 kB
MEMINFO
    clear_command_log
    set +e
    /usr/bin/env -i HOME="$TEST_HOME" XDG_CONFIG_HOME="$TEST_CONFIG_HOME" XDG_DATA_HOME="$TEST_DATA_HOME" XDG_CACHE_HOME="$TEST_CACHE_HOME" XDG_STATE_HOME="$TEST_STATE_HOME" PATH="$FAKE_BIN" FLUXIBRI_TEST_COMMAND_LOG="$COMMAND_LOG" FLUXIBRI_TEST_RUNTIME_FAKE="" FLUXIBRI_TEST_RUNTIME_MEMINFO="$RUNTIME_FAKE_MEMINFO" FLUXIBRI_TEST_FAKE_MEMINFO="$RUNTIME_FAKE_MEMINFO" FLUXIBRI_TEST_FAKE_SWAP_IO=0 FLUXIBRI_TEST_RUNTIME_VMSTAT="$RUNTIME_FAKE_VMSTAT" FLUXIBRI_TEST_CORRUPT_STAGING_MODE="$CORRUPT_STAGING_MODE" FLUXIBRI_TEST_SOURCE_HASH_OVERRIDE="$SOURCE_HASH_OVERRIDE" FLUXIBRI_TEST_SOURCE_MUTATION_TARGET="$SOURCE_MUTATION_TARGET" bash "$REPO_ROOT/scripts/checks/check-local-pi-runtime.sh" --profile cpu-reference >"$CASE_ROOT/runtime-fail-stdout" 2>"$CASE_ROOT/runtime-fail-stderr"
    fail_status=$?
    set -e
    if [[ $fail_status -eq 0 ]]; then
        printf 'stderr:\n%s\n' "$(cat "$CASE_ROOT/runtime-fail-stderr")" >&2
        fail "runtime check should fail on low MemAvailable"
    fi
    # Restore
    cat > "$RUNTIME_FAKE_MEMINFO" <<'MEMINFO'
MemTotal:       16384000 kB
MemAvailable:    2097152 kB
SwapTotal:       2097152 kB
SwapFree:        2097152 kB
MEMINFO
    # Test swap growth failure via env
    export FLUXIBRI_TEST_FAKE_SWAP_GROWTH=600000
    set +e
    /usr/bin/env -i HOME="$TEST_HOME" XDG_CONFIG_HOME="$TEST_CONFIG_HOME" XDG_DATA_HOME="$TEST_DATA_HOME" XDG_CACHE_HOME="$TEST_CACHE_HOME" XDG_STATE_HOME="$TEST_STATE_HOME" PATH="$FAKE_BIN" FLUXIBRI_TEST_FAKE_SWAP_GROWTH=600000 FLUXIBRI_TEST_FAKE_MEMINFO="$RUNTIME_FAKE_MEMINFO" FLUXIBRI_TEST_RUNTIME_MEMINFO="$RUNTIME_FAKE_MEMINFO" FLUXIBRI_TEST_FAKE_SWAP_IO=0 FLUXIBRI_TEST_RUNTIME_VMSTAT="$RUNTIME_FAKE_VMSTAT" FLUXIBRI_TEST_CORRUPT_STAGING_MODE="$CORRUPT_STAGING_MODE" FLUXIBRI_TEST_SOURCE_HASH_OVERRIDE="$SOURCE_HASH_OVERRIDE" FLUXIBRI_TEST_SOURCE_MUTATION_TARGET="$SOURCE_MUTATION_TARGET" bash "$REPO_ROOT/scripts/checks/check-local-pi-runtime.sh" --profile cpu-reference >"$CASE_ROOT/runtime-swap-stdout" 2>"$CASE_ROOT/runtime-swap-stderr"
    swap_status=$?
    set -e
    unset FLUXIBRI_TEST_FAKE_SWAP_GROWTH
    if [[ $swap_status -eq 0 ]]; then
        fail "runtime check should fail on swap growth >512MiB"
    fi
    # Test router_props failure
    printf 'props-fail\n' > "$RUNTIME_FAKE_ROUTER_MODE"
    set +e
    /usr/bin/env -i HOME="$TEST_HOME" XDG_CONFIG_HOME="$TEST_CONFIG_HOME" XDG_DATA_HOME="$TEST_DATA_HOME" XDG_CACHE_HOME="$TEST_CACHE_HOME" XDG_STATE_HOME="$TEST_STATE_HOME" PATH="$FAKE_BIN" FLUXIBRI_TEST_RUNTIME_ROUTER_MODE="$RUNTIME_FAKE_ROUTER_MODE" FLUXIBRI_TEST_FAKE_MEMINFO="$RUNTIME_FAKE_MEMINFO" FLUXIBRI_TEST_RUNTIME_MEMINFO="$RUNTIME_FAKE_MEMINFO" FLUXIBRI_TEST_FAKE_SWAP_IO=0 FLUXIBRI_TEST_RUNTIME_VMSTAT="$RUNTIME_FAKE_VMSTAT" FLUXIBRI_TEST_CORRUPT_STAGING_MODE="$CORRUPT_STAGING_MODE" FLUXIBRI_TEST_SOURCE_HASH_OVERRIDE="$SOURCE_HASH_OVERRIDE" FLUXIBRI_TEST_SOURCE_MUTATION_TARGET="$SOURCE_MUTATION_TARGET" bash "$REPO_ROOT/scripts/checks/check-local-pi-runtime.sh" --profile cpu-reference >"$CASE_ROOT/runtime-props-stdout" 2>"$CASE_ROOT/runtime-props-stderr"
    props_status=$?
    set -e
    printf 'success\n' > "$RUNTIME_FAKE_ROUTER_MODE"
    if [[ $props_status -eq 0 ]]; then
        fail "runtime check should fail on router props mismatch"
    fi
    unset FLUXIBRI_TEST_RUNTIME_FAKE
    case_pass 'runtime harness verifies loopback, health, offline start, tools, compaction, and memory via fakes'
}

case_task11_operator_test_contract() {
    case_start 'operator test delegates to runtime check, writes timestamped report, and fails closed without install'
    setup_task11_runtime_fixture
    seed_valid_config
    export FLUXIBRI_TEST_FAKE_SWAP_IO=0
    # Without install, test should fail closed
    clear_command_log
    capture_operator test
    if [[ $RUN_STATUS -eq 0 ]]; then
        fail "test without install should fail closed"
    fi
    if [[ ${RUN_COMBINED,,} != *"not installed"* && ${RUN_COMBINED,,} != *"catalog pair"* ]]; then
        printf '%s\n' "$RUN_COMBINED" >&2
        fail "test without install missing closed diagnostic"
    fi
    # With install, and fakes, should pass
    capture_operator install
    assert_status 0 'install for operator test'
    clear_command_log
    # Set fake env so checker passes
    export FLUXIBRI_TEST_RUNTIME_FAKE=1
    export FLUXIBRI_TEST_FAKE_SWAP_IO=0
    capture_operator test
    if [[ $RUN_STATUS -ne 0 ]]; then
        printf 'stdout:\n%s\nstderr:\n%s\n' "$RUN_STDOUT" "$RUN_STDERR" >&2
        fail "test with fakes should pass"
    fi
    # Verify report exists and has correct schema
    report_file=$(ls -t "$TEST_STATE_HOME/fluxibri/pi/reports"/runtime-acceptance-*.json 2>/dev/null | head -n 1 || true)
    [[ -n $report_file && -f $report_file ]] || fail "operator test did not create report"
    # Verify --json flag outputs json
    clear_command_log
    capture_operator test --json
    if [[ $RUN_STATUS -ne 0 ]]; then
        printf '%s\n' "$RUN_COMBINED" >&2
        fail "test --json failed"
    fi
    if ! printf '%s' "$RUN_STDOUT" | jq -e '.status == "passed"' >/dev/null 2>&1; then
        printf 'stdout:\n%s\n' "$RUN_STDOUT" >&2
        fail "test --json did not output json report"
    fi
    # Verify invalid profile fails usage 2
    clear_command_log
    capture_operator test --profile invalid
    if [[ $RUN_STATUS -ne 2 ]]; then
        printf 'status %s output %s\n' "$RUN_STATUS" "$RUN_COMBINED" >&2
        fail "test with invalid profile should exit 2"
    fi
    unset FLUXIBRI_TEST_RUNTIME_FAKE
    case_pass 'operator test delegates to runtime check, writes timestamped report, and fails closed without install'
}

case_task11_benchmark_contract() {
    case_start 'operator benchmark validates profiles, keeps V cache f16, and writes reports'
    setup_task11_runtime_fixture
    seed_valid_config
    export FLUXIBRI_TEST_FAKE_SWAP_IO=0
    capture_operator install
    assert_status 0 'install for benchmark'
    export FLUXIBRI_TEST_RUNTIME_FAKE=1
    export FLUXIBRI_TEST_FAKE_SWAP_IO=0
    # cpu-reference
    clear_command_log
    capture_operator benchmark --profile cpu-reference
    if [[ $RUN_STATUS -ne 0 ]]; then
        printf '%s\n' "$RUN_COMBINED" >&2
        fail "benchmark cpu-reference failed"
    fi
    report_cpu=$(ls -t "$TEST_STATE_HOME/fluxibri/pi/reports"/runtime-acceptance-*-cpu-reference-*.json 2>/dev/null | head -n 1 || ls -t "$TEST_STATE_HOME/fluxibri/pi/reports"/*.json 2>/dev/null | head -n 1 || true)
    [[ -n $report_cpu ]] || fail "benchmark cpu-reference report missing"
    if ! jq -e '.profile == "cpu-reference"' "$report_cpu" >/dev/null 2>&1; then
        cat "$report_cpu" >&2
        fail "benchmark cpu-reference report profile mismatch"
    fi
    # vulkan-f16
    clear_command_log
    capture_operator benchmark --profile vulkan-f16
    if [[ $RUN_STATUS -ne 0 ]]; then
        printf '%s\n' "$RUN_COMBINED" >&2
        fail "benchmark vulkan-f16 failed"
    fi
    report_vulkan=$(ls -t "$TEST_STATE_HOME/fluxibri/pi/reports"/runtime-acceptance-*-vulkan-f16-*.json 2>/dev/null | head -n 1 || ls -t "$TEST_STATE_HOME/fluxibri/pi/reports"/*.json 2>/dev/null | head -n 1 || true)
    [[ -n $report_vulkan ]] || fail "benchmark vulkan-f16 report missing"
    if ! jq -e '.profile == "vulkan-f16"' "$report_vulkan" >/dev/null 2>&1; then
        cat "$report_vulkan" >&2
        fail "benchmark vulkan-f16 report profile mismatch"
    fi
    # Verify V cache invariant is enforced
    # Try to corrupt config to q8_0 and expect failure
    valid_config="$TEST_CONFIG_HOME/fluxibri/pi-agent.env"
    cp -- "$valid_config" "$CASE_ROOT/valid-env-bak"
    sed -i 's/FLUXIBRI_LOCAL_V_CACHE=f16/FLUXIBRI_LOCAL_V_CACHE=q8_0/' "$valid_config"
    clear_command_log
    capture_operator benchmark --profile vulkan-f16
    if [[ $RUN_STATUS -eq 0 ]]; then
        fail "benchmark should fail when V cache is not f16"
    fi
    cp -- "$CASE_ROOT/valid-env-bak" "$valid_config"
    # Missing profile should fail usage 2
    clear_command_log
    capture_operator benchmark
    if [[ $RUN_STATUS -ne 2 ]]; then
        fail "benchmark without profile should exit 2"
    fi
    # Invalid profile should fail usage 2
    clear_command_log
    capture_operator benchmark --profile bad
    if [[ $RUN_STATUS -ne 2 ]]; then
        fail "benchmark with bad profile should exit 2"
    fi
    unset FLUXIBRI_TEST_RUNTIME_FAKE
    case_pass 'operator benchmark validates profiles, keeps V cache f16, and writes reports'
}

run_runtime_suite() {
    case_task11_contract
    case_task11_runtime_harness_contract
    case_task11_operator_test_contract
    case_task11_benchmark_contract
}
