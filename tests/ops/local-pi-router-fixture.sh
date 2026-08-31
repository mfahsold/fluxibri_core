# shellcheck shell=bash
#
# Task 4 launcher fixture. This file is sourced by test-local-pi.sh after its
# generic isolated-XDG helpers have been defined.

setup_task4_router_fixture() {
    local pi_bin
    local llama_server

    setup_case
    TASK4_DATA_ROOT="$TEST_DATA_HOME/fluxibri/pi"
    TASK4_CACHE_ROOT="$TEST_CACHE_HOME/fluxibri/pi"
    TASK4_STATE_ROOT="$TEST_STATE_HOME/fluxibri/pi"
    TASK4_AGENT_DIR="$TEST_HOME/.pi/agent"
    TASK4_IGNORED_AGENT_DIR="$CASE_ROOT/ignored-pi-agent"
    TASK4_PI_LOCAL_LAUNCHER="$TEST_HOME/.local/bin/pi-local"
    TASK4_SERVICE_STATE="$CASE_ROOT/router-service-state"
    TASK4_READY_LOG="$CASE_ROOT/router-ready.log"
    TASK4_SOCKET_LOG="$CASE_ROOT/router-socket.log"
    TASK4_HEALTH_LOG="$CASE_ROOT/router-health.log"
    TASK4_REQUEST_COUNT="$CASE_ROOT/router-request-count"
    TASK4_SCENARIO="$CASE_ROOT/router-scenario"
    TASK4_ROUTER_LOG="$CASE_ROOT/router.log"
    TASK4_PI_LOG="$CASE_ROOT/pi.log"
    TASK4_LLAMA_LOG="$CASE_ROOT/llama.log"
    TASK4_STDOUT="$CASE_ROOT/task4.stdout"
    TASK4_STDERR="$CASE_ROOT/task4.stderr"
    TASK4_HOST=127.0.0.1
    TASK4_HOME_OVERRIDE=
    TASK4_ALL_PROXY=
    TASK4_REQUIRE_NO_PROXY=false
    TASK4_SAFE_PATH=
    TASK4_SAFE_FAKE_OWNER_PATH=

    /usr/bin/mkdir -p \
        "$TASK4_DATA_ROOT/pi/0.84.2/bin" \
        "$TASK4_DATA_ROOT/llama.cpp/deae5ee133a3c4c56fbd46c17c8c2103af3bd643/bin" \
        "$TASK4_DATA_ROOT/models/llama.cpp" \
        "$TASK4_CACHE_ROOT" \
        "$TASK4_STATE_ROOT" \
        "$TASK4_AGENT_DIR" \
        "$(/usr/bin/dirname "$TASK4_PI_LOCAL_LAUNCHER")"
    /usr/bin/cp "$REPO_ROOT/integrations/pi/models.json" "$TASK4_AGENT_DIR/models.json"
    /usr/bin/cp "$REPO_ROOT/integrations/pi/bin/pi-local" "$TASK4_PI_LOCAL_LAUNCHER"
    /usr/bin/chmod 0755 "$TASK4_PI_LOCAL_LAUNCHER"
    printf 'inactive\n' > "$TASK4_SERVICE_STATE"
    printf '0\n' > "$TASK4_REQUEST_COUNT"
    printf 'success\n' > "$TASK4_SCENARIO"
    : > "$TASK4_ROUTER_LOG"
    : > "$TASK4_PI_LOG"
    : > "$TASK4_LLAMA_LOG"
    : > "$TASK4_READY_LOG"
    : > "$TASK4_SOCKET_LOG"
    : > "$TASK4_HEALTH_LOG"
    : > "$TASK4_DATA_ROOT/models/llama.cpp/Qwen3.8-27B-UD-Q4_K_M.gguf"

    pi_bin="$TASK4_DATA_ROOT/pi/0.84.2/bin/pi"
    cat > "$pi_bin" <<'PI'
#!/usr/bin/env bash
set -euo pipefail
{
    printf 'PI_OFFLINE=%s\n' "${PI_OFFLINE-}"
    printf 'PI_TELEMETRY=%s\n' "${PI_TELEMETRY-}"
    printf 'LLAMA_BASE_URL=%s\n' "${LLAMA_BASE_URL-}"
    printf 'PI_CODING_AGENT_DIR=%s\n' "${PI_CODING_AGENT_DIR-}"
    for argument in "$@"; do
        printf 'ARG\t%s\n' "$argument"
    done
} >> "${FLUXIBRI_TEST_TASK4_PI_LOG:?}"

[[ -f "${PI_CODING_AGENT_DIR:?}/models.json" && ! -L "${PI_CODING_AGENT_DIR}/models.json" ]] || exit 81
/usr/bin/jq -e '
    .providers["llama.cpp"].apiKey == "local" and
    (.providers["llama.cpp"].models | length == 1) and
    .providers["llama.cpp"].models[0].id == "Qwen3.8-27B-UD-Q4_K_M"
' "${PI_CODING_AGENT_DIR}/models.json" >/dev/null || exit 82
for argument in "$@"; do
    [[ $argument != -- ]] || exit 83
done
for argument in "$@"; do
    if [[ $argument == --list-models ]]; then
        printf 'llama.cpp/Qwen3.8-27B-UD-Q4_K_M\n'
    fi
done
exit 0
PI
    /usr/bin/chmod 0755 "$pi_bin"

    llama_server="$TASK4_DATA_ROOT/llama.cpp/deae5ee133a3c4c56fbd46c17c8c2103af3bd643/bin/llama-server"
    cat > "$llama_server" <<'LLAMA'
#!/usr/bin/env bash
set -euo pipefail
{
    printf 'LLAMA_CACHE=%s\n' "${LLAMA_CACHE-}"
    for argument in "$@"; do
        printf 'ARG\t%s\n' "$argument"
    done
} >> "${FLUXIBRI_TEST_TASK4_LLAMA_LOG:?}"
LLAMA
    /usr/bin/chmod 0755 "$llama_server"

    cat > "$FAKE_BIN/systemctl" <<'SYSTEMCTL'
#!/usr/bin/env bash
set -euo pipefail
{
    printf 'systemctl'
    for argument in "$@"; do printf '\t%s' "$argument"; done
    printf '\n'
} >> "${FLUXIBRI_TEST_COMMAND_LOG:?}"

action=
unit=
scenario=$(/usr/bin/cat "${FLUXIBRI_TEST_TASK4_SCENARIO:?}")
for argument in "$@"; do
    case "$argument" in
        start|is-active) [[ -n $action ]] || action=$argument ;;
        fluxibri-local-llama|fluxibri-local-llama.service) unit=$argument ;;
    esac
done
[[ $unit == fluxibri-local-llama || $unit == fluxibri-local-llama.service ]] || exit 91
case "$action" in
    start)
        case "$scenario" in
            cold-start|service-stalled) printf 'starting\n' > "${FLUXIBRI_TEST_TASK4_SERVICE_STATE:?}" ;;
            *) printf 'active\n' > "${FLUXIBRI_TEST_TASK4_SERVICE_STATE:?}" ;;
        esac
        ;;
    is-active)
        state=$(/usr/bin/cat "${FLUXIBRI_TEST_TASK4_SERVICE_STATE:?}")
        if [[ $state == starting ]]; then
            printf 'starting\n' >> "${FLUXIBRI_TEST_TASK4_READY_LOG:?}"
            if [[ $scenario == cold-start ]]; then
                ready_checks=$(/usr/bin/grep -Ec '^starting$' "${FLUXIBRI_TEST_TASK4_READY_LOG:?}" || true)
                if ((ready_checks >= 2)); then
                    printf 'active\n' > "${FLUXIBRI_TEST_TASK4_SERVICE_STATE:?}"
                else
                    exit 3
                fi
            else
                exit 3
            fi
        fi
        [[ $(/usr/bin/cat "${FLUXIBRI_TEST_TASK4_SERVICE_STATE:?}") == active ]] || exit 3
        printf 'active\n'
        ;;
    *) exit 92 ;;
esac
SYSTEMCTL

    cat > "$FAKE_BIN/ss" <<'SS'
#!/usr/bin/env bash
set -euo pipefail
{
    printf 'ss'
    for argument in "$@"; do printf '\t%s' "$argument"; done
    printf '\n'
} >> "${FLUXIBRI_TEST_COMMAND_LOG:?}"
if [[ $(/usr/bin/cat "${FLUXIBRI_TEST_TASK4_SERVICE_STATE:?}") == active ]]; then
    scenario=$(/usr/bin/cat "${FLUXIBRI_TEST_TASK4_SCENARIO:?}")
    if [[ $scenario == socket-delayed ]] && [[ ! -s ${FLUXIBRI_TEST_TASK4_SOCKET_LOG:?} ]]; then
        printf 'delayed\n' >> "${FLUXIBRI_TEST_TASK4_SOCKET_LOG:?}"
        exit 0
    fi
    printf 'LISTEN 0 4096 127.0.0.1:8080 0.0.0.0:*\n'
    if [[ $scenario == foreign-listener ]]; then
        printf 'LISTEN 0 4096 0.0.0.0:8080 0.0.0.0:*\n'
    fi
fi
SS

    cat > "$FAKE_BIN/sleep" <<'SLEEP'
#!/usr/bin/env bash
set -euo pipefail
exit 0
SLEEP

    cat > "$FAKE_BIN/curl" <<'CURL'
#!/usr/bin/env bash
set -euo pipefail

method=GET
data=
url=
while (($# > 0)); do
    case "$1" in
        -X|--request) method=$2; shift 2 ;;
        -d|--data|--data-raw|--data-binary) data=$2; shift 2 ;;
        --url) url=$2; shift 2 ;;
        --noproxy) no_proxy=$2; shift 2 ;;
        -H|--header|--connect-timeout|--max-time) shift 2 ;;
        --fail|--silent|--show-error|--no-progress-meter) shift ;;
        --*) shift ;;
        *) url=$1; shift ;;
    esac
done

base='http://127.0.0.1:8080'
[[ $url == "$base"/* ]] || exit 93
if [[ ${FLUXIBRI_TEST_TASK4_REQUIRE_NO_PROXY:-false} == true && \
      -n ${ALL_PROXY-} && ${no_proxy-} != '*' ]]; then
    printf 'router request did not explicitly bypass the inherited proxy\n' >&2
    exit 92
fi
printf '%s\t%s\t%s\n' "$method" "$url" "$data" >> "${FLUXIBRI_TEST_TASK4_ROUTER_LOG:?}"
scenario=$(/usr/bin/cat "${FLUXIBRI_TEST_TASK4_SCENARIO:?}")
[[ $scenario != foreign-listener ]] || scenario=success

if [[ $url == "$base/health" && $scenario == health-delayed ]] && \
    [[ ! -s ${FLUXIBRI_TEST_TASK4_HEALTH_LOG:?} ]]; then
    printf 'delayed\n' >> "${FLUXIBRI_TEST_TASK4_HEALTH_LOG:?}"
    printf '[]\n'
    exit 0
fi

request=$(/usr/bin/cat "${FLUXIBRI_TEST_TASK4_REQUEST_COUNT:?}")
request=$((request + 1))
printf '%s\n' "$request" > "${FLUXIBRI_TEST_TASK4_REQUEST_COUNT:?}"

expect() {
    local expected_method=$1
    local expected_url=$2
    local expected_data=${3-}
    [[ $method == "$expected_method" && $url == "$expected_url" && $data == "$expected_data" ]] || {
        printf 'unexpected router request %s: %s %s %s\n' "$request" "$method" "$url" "$data" >&2
        exit 94
    }
}

emit_models() {
    local first_foreign=$1
    local target_state=$2
    local index
    local id
    local value
    local separator=
    local -a ids=(foreign-loaded foreign-sleeping foreign-loading foreign-downloading)
    local -a values=(loaded sleeping loading downloading)

    printf '{"data":['
    for ((index = first_foreign; index < ${#ids[@]}; index++)); do
        id=${ids[$index]}
        value=${values[$index]}
        printf '%s{"id":"%s","path":"/foreign/%s.gguf","status":{"value":"%s"}}' \
            "$separator" "$id" "$id" "$value"
        separator=,
    done
    printf '%s{"id":"Qwen3.8-27B-UD-Q4_K_M","path":"%s","status":{"value":"%s"}}]}' \
        "$separator" "${FLUXIBRI_TEST_TASK4_MODEL_PATH:?}" "$target_state"
}

emit_final_models() {
    local target_state=$1
    local separator=
    local id
    local -a ids=(foreign-loaded foreign-sleeping foreign-loading foreign-downloading)

    printf '{"data":['
    for id in "${ids[@]}"; do
        printf '%s{"id":"%s","path":"/foreign/%s.gguf","status":{"value":"unloaded"}}' \
            "$separator" "$id" "$id"
        separator=,
    done
    printf '%s{"id":"Qwen3.8-27B-UD-Q4_K_M","path":"%s","status":{"value":"%s"}}]}' \
        "$separator" "${FLUXIBRI_TEST_TASK4_MODEL_PATH:?}" "$target_state"
}

initial_target_state() {
    case "$scenario" in
        target-loaded) printf 'loaded\n' ;;
        target-sleeping) printf 'sleeping\n' ;;
        target-loading) printf 'loading\n' ;;
        target-downloading) printf 'downloading\n' ;;
        *) printf 'unloaded\n' ;;
    esac
}

if [[ $scenario == foreign-unexpected ]]; then
    case "$request" in
        1)
            expect GET "$base/health"
            printf '{"status":"ok"}\n'
            ;;
        2)
            expect GET "$base/models?reload=1"
            printf '{"data":[{"id":"foreign-mystery","status":{"value":"mystery"}},{"id":"Qwen3.8-27B-UD-Q4_K_M","status":{"value":"unloaded"}}]}\n'
            ;;
        3)
            expect GET "$base/models"
            printf '{"data":[{"id":"foreign-mystery","status":{"value":"mystery"}},{"id":"Qwen3.8-27B-UD-Q4_K_M","status":{"value":"unloaded"}}]}\n'
            ;;
        4)
            expect GET "$base/props"
            printf '{"role":"router","max_instances":1,"models_autoload":false}\n'
            ;;
        5)
            expect POST "$base/models/load" '{"model":"Qwen3.8-27B-UD-Q4_K_M"}'
            printf '{"success":true}\n'
            ;;
        6)
            expect GET "$base/models"
            emit_final_models loading
            ;;
        7)
            expect GET "$base/models"
            emit_final_models loaded
            ;;
        8)
            expect GET "$base/props?model=Qwen3.8-27B-UD-Q4_K_M&autoload=false"
            printf '{"model_path":"%s","default_generation_settings":{"n_ctx":16384}}\n' \
                "${FLUXIBRI_TEST_TASK4_MODEL_PATH:?}"
            ;;
        *) exit 100 ;;
    esac
    exit 0
fi

case "$request" in
    1)
        expect GET "$base/health"
        printf '{"status":"ok"}\n'
        ;;
    2)
        expect GET "$base/models?reload=1"
        case "$scenario" in
            http-failed) exit 22 ;;
            json-invalid) printf '{\n' ;;
            *) emit_models 0 "$(initial_target_state)" ;;
        esac
        ;;
    3)
        expect GET "$base/props"
        case "$scenario" in
            router-props-invalid)
                printf '{"role":"router","max_instances":2,"models_autoload":false}\n'
                ;;
            *) printf '{"role":"router","max_instances":1,"models_autoload":false}\n' ;;
        esac
        ;;
    4)
        expect POST "$base/models/unload" '{"model":"foreign-loaded"}'
        if [[ $scenario == post-failed ]]; then
            printf '{"success":false}\n'
        else
            printf '{"success":true}\n'
        fi
        ;;
    5)
        expect GET "$base/models"
        emit_models 1 unloaded
        ;;
    6)
        expect GET "$base/props"
        printf '{"role":"router","max_instances":1,"models_autoload":false}\n'
        ;;
    7)
        expect POST "$base/models/unload" '{"model":"foreign-sleeping"}'
        printf '{"success":true}\n'
        ;;
    8)
        expect GET "$base/models"
        emit_models 2 unloaded
        ;;
    9)
        expect GET "$base/props"
        printf '{"role":"router","max_instances":1,"models_autoload":false}\n'
        ;;
    10)
        expect POST "$base/models/unload" '{"model":"foreign-loading"}'
        printf '{"success":true}\n'
        ;;
    11)
        expect GET "$base/models"
        emit_models 3 unloaded
        ;;
    12)
        expect GET "$base/props"
        printf '{"role":"router","max_instances":1,"models_autoload":false}\n'
        ;;
    13)
        expect POST "$base/models/unload" '{"model":"foreign-downloading"}'
        printf '{"success":true}\n'
        ;;
    14)
        expect GET "$base/models"
        emit_models 4 unloaded
        ;;
    15)
        expect GET "$base/models"
        emit_final_models "$(initial_target_state)"
        ;;
    16)
        case "$scenario" in
            success|cold-start|socket-delayed|health-delayed|status-failed|exit-code|unexpected|stalled|service-inactive)
                expect GET "$base/props"
                printf '{"role":"router","max_instances":1,"models_autoload":false}\n'
                ;;
            target-loaded|target-sleeping)
                expect GET "$base/props?model=Qwen3.8-27B-UD-Q4_K_M&autoload=false"
                printf '{"model_path":"%s","default_generation_settings":{"n_ctx":16384}}\n' \
                    "${FLUXIBRI_TEST_TASK4_MODEL_PATH:?}"
                ;;
            target-loading|target-downloading)
                expect GET "$base/models"
                emit_final_models loaded
                ;;
            *) exit 95 ;;
        esac
        ;;
    17)
        case "$scenario" in
            success|cold-start|socket-delayed|health-delayed|status-failed|exit-code|unexpected|stalled|service-inactive)
                expect POST "$base/models/load" '{"model":"Qwen3.8-27B-UD-Q4_K_M"}'
                if [[ $scenario == service-inactive ]]; then
                    printf 'inactive\n' > "${FLUXIBRI_TEST_TASK4_SERVICE_STATE:?}"
                fi
                printf '{"success":true}\n'
                ;;
            target-loading|target-downloading)
                expect GET "$base/props?model=Qwen3.8-27B-UD-Q4_K_M&autoload=false"
                printf '{"model_path":"%s","default_generation_settings":{"n_ctx":16384}}\n' \
                    "${FLUXIBRI_TEST_TASK4_MODEL_PATH:?}"
                ;;
            *) exit 96 ;;
        esac
        ;;
    18)
        expect GET "$base/models"
        case "$scenario" in
            success|cold-start|socket-delayed|health-delayed)
                emit_final_models loading
                ;;
            status-failed)
                printf '{"data":[{"id":"Qwen3.8-27B-UD-Q4_K_M","status":{"value":"unloaded","failed":true}}]}\n'
                ;;
            exit-code)
                printf '{"data":[{"id":"Qwen3.8-27B-UD-Q4_K_M","status":{"value":"unloaded","exit_code":1}}]}\n'
                ;;
            unexpected)
                emit_final_models mystery
                ;;
            stalled)
                emit_final_models loading
                ;;
            *) exit 97 ;;
        esac
        ;;
    19)
        if [[ $scenario == success || $scenario == cold-start || $scenario == socket-delayed || $scenario == health-delayed ]]; then
            expect GET "$base/models"
            emit_final_models loaded
        elif [[ $scenario == stalled ]]; then
            expect GET "$base/models"
            emit_final_models loading
        else
            exit 98
        fi
        ;;
    20)
        expect GET "$base/props?model=Qwen3.8-27B-UD-Q4_K_M&autoload=false"
        printf '{"model_path":"%s","default_generation_settings":{"n_ctx":16384}}\n' \
            "${FLUXIBRI_TEST_TASK4_MODEL_PATH:?}"
        ;;
    *)
        if [[ $scenario == stalled ]]; then
            expect GET "$base/models"
            emit_final_models loading
        else
            exit 99
        fi
        ;;
esac
CURL
    /usr/bin/chmod 0755 "$FAKE_BIN/systemctl" "$FAKE_BIN/ss" \
        "$FAKE_BIN/sleep" "$FAKE_BIN/curl"
}

capture_task4_pi_local() {
    local scenario=$1
    shift

    printf '%s\n' "$scenario" > "$TASK4_SCENARIO"
    : > "$TASK4_STDOUT"
    : > "$TASK4_STDERR"
    set +e
    /usr/bin/env -i \
        HOME="${TASK4_HOME_OVERRIDE:-$TEST_HOME}" \
        XDG_CONFIG_HOME="$CASE_ROOT/irrelevant-config" \
        XDG_DATA_HOME="$CASE_ROOT/irrelevant-data" \
        XDG_CACHE_HOME="$CASE_ROOT/irrelevant-cache" \
        XDG_STATE_HOME="$CASE_ROOT/irrelevant-state" \
        PATH="$FAKE_BIN:/usr/bin:/bin" \
        ALL_PROXY="$TASK4_ALL_PROXY" \
        FLUXIBRI_LOCAL_DATA_ROOT="$TASK4_DATA_ROOT" \
        FLUXIBRI_LOCAL_CACHE_ROOT="$TASK4_CACHE_ROOT" \
        FLUXIBRI_LOCAL_STATE_ROOT="$TASK4_STATE_ROOT" \
        FLUXIBRI_LOCAL_LLAMA_HOST="$TASK4_HOST" \
        FLUXIBRI_LOCAL_LLAMA_PORT=8080 \
        FLUXIBRI_LOCAL_CONTEXT_SIZE=16384 \
        FLUXIBRI_LOCAL_CONTEXT_RESERVE=4096 \
        FLUXIBRI_LOCAL_THREADS=10 \
        FLUXIBRI_LOCAL_PARALLEL=1 \
        FLUXIBRI_LOCAL_DEVICE=none \
        FLUXIBRI_LOCAL_GPU_LAYERS=0 \
        FLUXIBRI_LOCAL_FLASH_ATTN=off \
        FLUXIBRI_LOCAL_K_CACHE=f16 \
        FLUXIBRI_LOCAL_V_CACHE=f16 \
        FLUXIBRI_LOCAL_BATCH_SIZE=2048 \
        FLUXIBRI_LOCAL_UBATCH_SIZE=512 \
        FLUXIBRI_LOCAL_MODEL_FILE=Qwen3.8-27B-UD-Q4_K_M.gguf \
        PI_CODING_AGENT_DIR="$TASK4_IGNORED_AGENT_DIR" \
        FLUXIBRI_TEST_COMMAND_LOG="$COMMAND_LOG" \
        FLUXIBRI_TEST_CORRUPT_STAGING_MODE="$CORRUPT_STAGING_MODE" \
        FLUXIBRI_TEST_SOURCE_HASH_OVERRIDE="$SOURCE_HASH_OVERRIDE" \
        FLUXIBRI_TEST_SOURCE_MUTATION_TARGET="$SOURCE_MUTATION_TARGET" \
        FLUXIBRI_TEST_RACE_INVENTORY_TARGET="$RACE_INVENTORY_TARGET" \
        FLUXIBRI_TEST_RACE_INVENTORY_SOURCE="$RACE_INVENTORY_SOURCE" \
        FLUXIBRI_TEST_RACE_OWNER_TARGET="$RACE_OWNER_TARGET" \
        FLUXIBRI_TEST_RACE_OWNER_SOURCE="$RACE_OWNER_SOURCE" \
        FLUXIBRI_TEST_TASK4_SERVICE_STATE="$TASK4_SERVICE_STATE" \
        FLUXIBRI_TEST_TASK4_READY_LOG="$TASK4_READY_LOG" \
        FLUXIBRI_TEST_TASK4_SOCKET_LOG="$TASK4_SOCKET_LOG" \
        FLUXIBRI_TEST_TASK4_HEALTH_LOG="$TASK4_HEALTH_LOG" \
        FLUXIBRI_TEST_TASK4_REQUEST_COUNT="$TASK4_REQUEST_COUNT" \
        FLUXIBRI_TEST_TASK4_SCENARIO="$TASK4_SCENARIO" \
        FLUXIBRI_TEST_TASK4_ROUTER_LOG="$TASK4_ROUTER_LOG" \
        FLUXIBRI_TEST_TASK4_REQUIRE_NO_PROXY="$TASK4_REQUIRE_NO_PROXY" \
        FLUXIBRI_TEST_TASK4_MODEL_PATH="$TASK4_DATA_ROOT/models/llama.cpp/Qwen3.8-27B-UD-Q4_K_M.gguf" \
        FLUXIBRI_TEST_TASK4_PI_LOG="$TASK4_PI_LOG" \
        "$TASK4_PI_LOCAL_LAUNCHER" "$@" \
        > "$TASK4_STDOUT" 2> "$TASK4_STDERR"
    TASK4_STATUS=$?
    set -e
    TASK4_OUTPUT=$(<"$TASK4_STDOUT")
    TASK4_ERROR=$(<"$TASK4_STDERR")
    TASK4_COMBINED="$TASK4_OUTPUT"
    [[ -z $TASK4_ERROR ]] || TASK4_COMBINED+=$'\n'"$TASK4_ERROR"
}

capture_task4_llama() {
    : > "$TASK4_STDOUT"
    : > "$TASK4_STDERR"
    set +e
    /usr/bin/env -i \
        HOME="$CASE_ROOT/hostile-home" \
        XDG_CONFIG_HOME="$CASE_ROOT/hostile-config" \
        XDG_DATA_HOME="$CASE_ROOT/hostile-data" \
        XDG_CACHE_HOME="$CASE_ROOT/hostile-cache" \
        XDG_STATE_HOME="$CASE_ROOT/hostile-state" \
        PATH="$FAKE_BIN:/usr/bin:/bin" \
        FLUXIBRI_LOCAL_DATA_ROOT="$TASK4_DATA_ROOT" \
        FLUXIBRI_LOCAL_CACHE_ROOT="$TASK4_CACHE_ROOT" \
        FLUXIBRI_LOCAL_STATE_ROOT="$TASK4_STATE_ROOT" \
        FLUXIBRI_LOCAL_LLAMA_HOST=127.0.0.1 \
        FLUXIBRI_LOCAL_LLAMA_PORT=8080 \
        FLUXIBRI_LOCAL_CONTEXT_SIZE=16384 \
        FLUXIBRI_LOCAL_THREADS=10 \
        FLUXIBRI_LOCAL_PARALLEL=1 \
        FLUXIBRI_LOCAL_DEVICE=none \
        FLUXIBRI_LOCAL_GPU_LAYERS=0 \
        FLUXIBRI_LOCAL_FLASH_ATTN=off \
        FLUXIBRI_LOCAL_K_CACHE=f16 \
        FLUXIBRI_LOCAL_V_CACHE=f16 \
        FLUXIBRI_LOCAL_BATCH_SIZE=2048 \
        FLUXIBRI_LOCAL_UBATCH_SIZE=512 \
        FLUXIBRI_LOCAL_MODEL_FILE=Qwen3.8-27B-UD-Q4_K_M.gguf \
        FLUXIBRI_TEST_COMMAND_LOG="$COMMAND_LOG" \
        FLUXIBRI_TEST_CORRUPT_STAGING_MODE="$CORRUPT_STAGING_MODE" \
        FLUXIBRI_TEST_SOURCE_HASH_OVERRIDE="$SOURCE_HASH_OVERRIDE" \
        FLUXIBRI_TEST_SOURCE_MUTATION_TARGET="$SOURCE_MUTATION_TARGET" \
        FLUXIBRI_TEST_RACE_INVENTORY_TARGET="$RACE_INVENTORY_TARGET" \
        FLUXIBRI_TEST_RACE_INVENTORY_SOURCE="$RACE_INVENTORY_SOURCE" \
        FLUXIBRI_TEST_RACE_OWNER_TARGET="$RACE_OWNER_TARGET" \
        FLUXIBRI_TEST_RACE_OWNER_SOURCE="$RACE_OWNER_SOURCE" \
        FLUXIBRI_TEST_TASK4_LLAMA_LOG="$TASK4_LLAMA_LOG" \
        "$REPO_ROOT/integrations/pi/bin/fluxibri-local-llama" \
        > "$TASK4_STDOUT" 2> "$TASK4_STDERR"
    TASK4_STATUS=$?
    set -e
    TASK4_OUTPUT=$(<"$TASK4_STDOUT")
    TASK4_ERROR=$(<"$TASK4_STDERR")
    TASK4_COMBINED="$TASK4_OUTPUT"
    [[ -z $TASK4_ERROR ]] || TASK4_COMBINED+=$'\n'"$TASK4_ERROR"
}

case_task4_router_launcher_contract() {
    local expected_args
    local actual_args
    local required_argument
    local scenario
    local external_cache

    case_start 'router lifecycle is loopback-only, offline, and single-model'
    setup_task4_router_fixture
    capture_task4_pi_local success --user-argument -- --literal --list-models
    [[ $TASK4_STATUS -eq 0 ]] || {
        printf '%s\n' "$TASK4_COMBINED" >&2
        fail 'cold router lifecycle failed'
    }
    /usr/bin/cmp -s "$REPO_ROOT/integrations/pi/models.json" \
        "$TASK4_AGENT_DIR/models.json" || \
        fail 'Pi did not use the explicitly staged static model catalog'
    assert_contains "$TASK4_OUTPUT" 'llama.cpp/Qwen3.8-27B-UD-Q4_K_M' 'offline model catalog'
    /usr/bin/grep -Fqx $'systemctl\t--user\tstart\tfluxibri-local-llama' "$COMMAND_LOG" || \
        fail 'pi-local did not start the owned router service'
    /usr/bin/grep -Fqx $'GET\thttp://127.0.0.1:8080/models?reload=1\t' "$TASK4_ROUTER_LOG" || \
        fail 'pi-local did not refresh the router model list'
    /usr/bin/grep -Fqx \
        $'GET\thttp://127.0.0.1:8080/props?model=Qwen3.8-27B-UD-Q4_K_M&autoload=false\t' \
        "$TASK4_ROUTER_LOG" || fail 'pi-local did not verify final model path and context'
    /usr/bin/grep -Fq 'unsloth/Qwen3.8-27B-GGUF' "$TASK4_ROUTER_LOG" && \
        fail 'router lifecycle used the download source ID'
    /usr/bin/grep -Fq '.gguf"}' "$TASK4_ROUTER_LOG" && \
        fail 'router lifecycle used a model filename instead of the router model ID'
    /usr/bin/grep -Fqx 'PI_OFFLINE=1' "$TASK4_PI_LOG" || fail 'Pi did not run offline'
    /usr/bin/grep -Fqx 'PI_TELEMETRY=0' "$TASK4_PI_LOG" || fail 'Pi telemetry was enabled'
    /usr/bin/grep -Fqx 'LLAMA_BASE_URL=http://127.0.0.1:8080' "$TASK4_PI_LOG" || \
        fail 'Pi did not receive a fixed loopback base URL'
    /usr/bin/grep -Fqx "PI_CODING_AGENT_DIR=$TASK4_AGENT_DIR" "$TASK4_PI_LOG" || \
        fail 'pi-local accepted an inherited agent-directory override'
    [[ ! -e $TASK4_IGNORED_AGENT_DIR ]] || \
        fail 'pi-local created or used the inherited agent-directory override'
    actual_args=$(/usr/bin/awk -F '\t' '$1 == "ARG" { print $0 }' "$TASK4_PI_LOG")
    expected_args=$'ARG\t--user-argument\nARG\t--literal\nARG\t--list-models\nARG\t--offline\nARG\t--provider\nARG\tllama.cpp\nARG\t--model\nARG\tQwen3.8-27B-UD-Q4_K_M'
    [[ $actual_args == "$expected_args" ]] || {
        printf 'actual Pi arguments:\n%s\n' "$actual_args" >&2
        fail 'Pi user and fixed arguments are not in the required order'
    }
    /usr/bin/grep -Fqx $'ARG\t--' "$TASK4_PI_LOG" && fail 'Pi received a literal -- sentinel'
    [[ $(/usr/bin/grep -Fc $'POST\thttp://127.0.0.1:8080/models/load\t{"model":"Qwen3.8-27B-UD-Q4_K_M"}' "$TASK4_ROUTER_LOG") -eq 1 ]] || \
        fail 'unloaded target must receive exactly one load mutation'

    setup_task4_router_fixture
    TASK4_ALL_PROXY='http://proxy.invalid:3128'
    TASK4_REQUIRE_NO_PROXY=true
    capture_task4_pi_local success --list-models
    [[ $TASK4_STATUS -eq 0 ]] || \
        fail 'pi-local did not explicitly bypass an inherited proxy for router calls'
    [[ -s $TASK4_PI_LOG ]] || \
        fail 'pi-local did not invoke Pi after proving proxy-bypassed router lifecycle'

    capture_task4_llama
    [[ $TASK4_STATUS -eq 0 ]] || {
        printf '%s\n' "$TASK4_COMBINED" >&2
        fail 'llama launcher rejected valid bound roots'
    }
    /usr/bin/grep -Fqx "LLAMA_CACHE=$TASK4_CACHE_ROOT/llama.cpp/model-cache" "$TASK4_LLAMA_LOG" || \
        fail 'llama launcher used an unbound cache directory'
    for required_argument in \
        --host 127.0.0.1 --port 8080 --models-dir "$TASK4_DATA_ROOT/models/llama.cpp" \
        --no-models-autoload --models-max 1 --offline --no-ui --parallel 1 --jinja \
        --ctx-size 16384 --threads 10 --batch-size 2048 --ubatch-size 512 \
        --cache-type-k f16 --cache-type-v f16 --flash-attn off --device none --n-gpu-layers 0; do
        /usr/bin/grep -Fqx $'ARG\t'"$required_argument" "$TASK4_LLAMA_LOG" || \
            fail "llama launcher omitted required argument: $required_argument"
    done
    /usr/bin/grep -Fqx $'ARG\t--model' "$TASK4_LLAMA_LOG" && \
        fail 'llama launcher passed a single-model flag'
    /usr/bin/grep -Fqx $'ARG\t--server-tools' "$TASK4_LLAMA_LOG" && \
        fail 'llama launcher enabled server-side tools'

    setup_task4_router_fixture
    external_cache="$CASE_ROOT/external-cache"
    /usr/bin/mkdir -p "$external_cache"
    /usr/bin/ln -s "$external_cache" "$TASK4_CACHE_ROOT/llama.cpp"
    capture_task4_llama
    [[ $TASK4_STATUS -ne 0 ]] || fail 'llama launcher followed a cache-path symlink'
    [[ ! -e $external_cache/model-cache ]] || \
        fail 'llama launcher created cache state outside its bound cache root'

    setup_task4_router_fixture
    TASK4_HOST=0.0.0.0
    capture_task4_pi_local success --list-models
    [[ $TASK4_STATUS -ne 0 ]] || fail 'pi-local accepted a non-loopback host'
    /usr/bin/grep -Fq $'systemctl\t--user\tstart' "$COMMAND_LOG" && \
        fail 'pi-local started a service after rejecting a non-loopback host'

    setup_task4_router_fixture
    capture_task4_pi_local foreign-listener --list-models
    [[ $TASK4_STATUS -ne 0 ]] || fail 'pi-local accepted a concurrent non-loopback router listener'
    [[ ! -s $TASK4_PI_LOG ]] || fail 'pi-local invoked Pi while a foreign router listener existed'
    [[ ! -s $TASK4_ROUTER_LOG ]] || fail 'pi-local queried a router before rejecting a foreign listener'

    setup_task4_router_fixture
    /usr/bin/mkdir -p "$CASE_ROOT/real-home/.pi/agent"
    /usr/bin/cp "$REPO_ROOT/integrations/pi/models.json" "$CASE_ROOT/real-home/.pi/agent/models.json"
    /usr/bin/ln -s "$CASE_ROOT/real-home" "$CASE_ROOT/home-link"
    TASK4_HOME_OVERRIDE="$CASE_ROOT/home-link"
    capture_task4_pi_local success --list-models
    [[ $TASK4_STATUS -ne 0 ]] || fail 'pi-local accepted a symlinked HOME path'
    /usr/bin/grep -Fq $'systemctl\t--user\tstart' "$COMMAND_LOG" && \
        fail 'pi-local started a service after accepting a symlinked HOME path'

    setup_task4_router_fixture
    /usr/bin/mv "$TASK4_DATA_ROOT/pi" "$CASE_ROOT/external-pi"
    /usr/bin/ln -s "$CASE_ROOT/external-pi" "$TASK4_DATA_ROOT/pi"
    capture_task4_pi_local success --list-models
    [[ $TASK4_STATUS -ne 0 ]] || fail 'pi-local followed a pinned Pi binary path symlink'
    /usr/bin/grep -Fq $'systemctl\t--user\tstart' "$COMMAND_LOG" && \
        fail 'pi-local started a service after accepting an escaped Pi binary path'

    for scenario in cold-start socket-delayed health-delayed target-loaded target-sleeping target-loading target-downloading; do
        setup_task4_router_fixture
        capture_task4_pi_local "$scenario" --list-models
        [[ $TASK4_STATUS -eq 0 ]] || fail "pi-local did not converge scenario: $scenario"
        [[ -s $TASK4_PI_LOG ]] || fail "pi-local did not invoke Pi after scenario: $scenario"
        case "$scenario" in
            cold-start) [[ -s $TASK4_READY_LOG ]] || fail 'pi-local did not wait for a starting service' ;;
            socket-delayed) [[ -s $TASK4_SOCKET_LOG ]] || fail 'pi-local did not wait for the router socket' ;;
            health-delayed) [[ -s $TASK4_HEALTH_LOG ]] || fail 'pi-local did not wait for router health' ;;
            target-loaded|target-sleeping|target-loading|target-downloading)
                /usr/bin/grep -Fq $'POST\thttp://127.0.0.1:8080/models/load\t{"model":"Qwen3.8-27B-UD-Q4_K_M"}' "$TASK4_ROUTER_LOG" && \
                    fail "pi-local reloaded an already active target: $scenario"
                ;;
        esac
    done

    for scenario in status-failed exit-code unexpected stalled service-inactive service-stalled router-props-invalid post-failed http-failed json-invalid; do
        setup_task4_router_fixture
        capture_task4_pi_local "$scenario" --list-models
        [[ $TASK4_STATUS -ne 0 ]] || fail "pi-local accepted scenario: $scenario"
        [[ ! -s $TASK4_PI_LOG ]] || fail "pi-local invoked Pi after scenario: $scenario"
    done

    setup_task4_router_fixture
    capture_task4_pi_local foreign-unexpected --list-models
    [[ $TASK4_STATUS -ne 0 ]] || fail 'pi-local accepted an unknown foreign router model state'
    assert_contains "$TASK4_COMBINED" 'invalid or failed model status' 'unknown foreign router state'
    [[ ! -s $TASK4_PI_LOG ]] || fail 'pi-local invoked Pi after an unknown foreign router model state'

    setup_task4_router_fixture
    /usr/bin/rm -f "$TASK4_AGENT_DIR/models.json"
    capture_task4_pi_local success --list-models
    [[ $TASK4_STATUS -ne 0 ]] || fail 'pi-local accepted a missing operator-installed model catalog'
    assert_contains "$TASK4_COMBINED" 'install the managed local catalog first' 'missing managed model catalog'
    [[ ! -s $TASK4_PI_LOG ]] || fail 'pi-local invoked Pi without an installed model catalog'
    case_pass 'router lifecycle is loopback-only, offline, and single-model'
}

capture_task4_pi_safe() {
    : > "$TASK4_STDOUT"
    : > "$TASK4_STDERR"
    set +e
    /usr/bin/env -i \
        HOME="$TEST_HOME" \
        PATH="${TASK4_SAFE_PATH:-/usr/bin:/bin}" \
        FLUXIBRI_LOCAL_DATA_ROOT="$TASK4_DATA_ROOT" \
        FLUXIBRI_LOCAL_STATE_ROOT="$TASK4_STATE_ROOT" \
        PI_CODING_AGENT_DIR="${TASK4_SAFE_AGENT_DIR:-$TASK4_DATA_ROOT/safe-agent}" \
        FLUXIBRI_TEST_TASK4_SAFE_FAKE_OWNER_PATH="$TASK4_SAFE_FAKE_OWNER_PATH" \
        FLUXIBRI_TEST_TASK4_PI_LOG="$TASK4_PI_LOG" \
        "$REPO_ROOT/integrations/pi/bin/pi-safe" "$@" \
        > "$TASK4_STDOUT" 2> "$TASK4_STDERR"
    TASK4_STATUS=$?
    set -e
    TASK4_OUTPUT=$(<"$TASK4_STDOUT")
    TASK4_ERROR=$(<"$TASK4_STDERR")
    TASK4_COMBINED="$TASK4_OUTPUT"
    [[ -z $TASK4_ERROR ]] || TASK4_COMBINED+=$'\n'"$TASK4_ERROR"
}

case_task4_safe_launcher_contract() {
    local argument
    local tree_sha
    local manifest_sha
    local receipt
    local release_path
    local embedded_state
    local report
    local report_sha
    local wrong_sha
    local runtime_lock
    local image_registry_lock
    local runtime_lock_sha
    local image_registry_lock_sha
    local newline_entry

    case_start 'safe launcher rejects every argument and remains receipt-gated'
    /usr/bin/grep -Fq 'treeSha256' "$REPO_ROOT/integrations/pi/bin/pi-safe" || \
        fail 'pi-safe does not use the Task 12 treeSha256 receipt contract'
    /usr/bin/grep -Fq 'releaseManifestSha256' "$REPO_ROOT/integrations/pi/bin/pi-safe" || \
        fail 'pi-safe does not use the Task 12 manifest receipt contract'
    /usr/bin/grep -Fq 'imageRegistryLockSha256' "$REPO_ROOT/integrations/pi/bin/pi-safe" || \
        fail 'pi-safe does not use the Task 12 image-registry receipt contract'
    /usr/bin/grep -Fq 'cd -- "$release_path" || exit 1' "$REPO_ROOT/integrations/pi/bin/pi-safe" || \
        fail 'pi-safe does not fail closed when the resolved release cannot be entered'
    if /usr/bin/grep -Fq 'treeDigest' "$REPO_ROOT/integrations/pi/bin/pi-safe"; then
        fail 'pi-safe retains the incompatible treeDigest receipt field'
    fi

    setup_task4_router_fixture
    capture_task4_pi_safe
    [[ $TASK4_STATUS -ne 0 ]] || fail 'pi-safe activated before a Task 12 receipt exists'
    assert_contains "$TASK4_COMBINED" 'safe profile is not activated' 'missing safe receipt'
    [[ ! -s $TASK4_PI_LOG ]] || fail 'pi-safe invoked Pi without a receipt'
    for argument in \
        -e --extension --provider --model --agent-dir --package --skill --theme --session --trust; do
        : > "$TASK4_PI_LOG"
        capture_task4_pi_safe "$argument"
        [[ $TASK4_STATUS -eq 2 ]] || fail "pi-safe accepted argument: $argument"
        assert_contains "$TASK4_COMBINED" 'safe profile accepts no arguments' "safe argument rejection: $argument"
        [[ ! -s $TASK4_PI_LOG ]] || fail "pi-safe invoked Pi after argument: $argument"
    done

    setup_task4_router_fixture
    /usr/bin/mkdir -p \
        "$TASK4_DATA_ROOT/safe-agent" \
        "$TASK4_DATA_ROOT/gondolin/releases/release-a/embedded-state/safe/activation-receipts"
    /usr/bin/chmod 0700 \
        "$TASK4_DATA_ROOT/gondolin/releases/release-a/embedded-state" \
        "$TASK4_DATA_ROOT/gondolin/releases/release-a/embedded-state/safe" \
        "$TASK4_DATA_ROOT/gondolin/releases/release-a/embedded-state/safe/activation-receipts"
    printf '{"release":"descriptive only"}\n' > \
        "$TASK4_DATA_ROOT/gondolin/releases/release-a/release-manifest.json"
    /usr/bin/ln -s releases/release-a "$TASK4_DATA_ROOT/gondolin/current"
    embedded_state="$TASK4_DATA_ROOT/gondolin/releases/release-a/embedded-state"
    TASK4_STATE_ROOT=$embedded_state
    capture_task4_pi_safe
    [[ $TASK4_STATUS -eq 18 ]] || \
        fail 'pi-safe did not reject a receipt state directory inside the active release'
    [[ ! -s $TASK4_PI_LOG ]] || \
        fail 'pi-safe invoked Pi with a receipt directory inside the active release'

    setup_task4_router_fixture
    /usr/bin/mkdir -p \
        "$TASK4_DATA_ROOT/safe-agent" \
        "$TASK4_DATA_ROOT/gondolin/releases/release-a" \
        "$TASK4_DATA_ROOT/gondolin/releases/release-a/locks" \
        "$TASK4_STATE_ROOT/safe/activation-receipts" \
        "$TASK4_STATE_ROOT/safe/reports"
    /usr/bin/chmod 0700 \
        "$TASK4_STATE_ROOT" \
        "$TASK4_STATE_ROOT/safe" \
        "$TASK4_STATE_ROOT/safe/activation-receipts" \
        "$TASK4_STATE_ROOT/safe/reports"
    printf '{"self":"asserted"}\n' > \
        "$TASK4_DATA_ROOT/gondolin/releases/release-a/verification.json"
    runtime_lock="$TASK4_DATA_ROOT/gondolin/releases/release-a/locks/runtime.lock.json"
    image_registry_lock="$TASK4_DATA_ROOT/gondolin/releases/release-a/locks/image-registry.lock.json"
    printf '{"kind":"runtime-lock"}\n' > "$runtime_lock"
    printf '{"kind":"image-registry-lock"}\n' > "$image_registry_lock"
    printf '{"release":"descriptive only"}\n' > \
        "$TASK4_DATA_ROOT/gondolin/releases/release-a/release-manifest.json"
    /usr/bin/ln -s releases/release-a "$TASK4_DATA_ROOT/gondolin/current"
    release_path=$(realpath -e -- "$TASK4_DATA_ROOT/gondolin/current")
    newline_entry="${release_path}/metadata"$'\n'"line.json"
    printf '{"name":"NUL-delimited tree record"}\n' > "$newline_entry"
    /usr/bin/chmod 0600 "$newline_entry"
    tree_sha=$( (
        cd -- "$release_path" || exit 1
        set -o pipefail
        find -P . -type f -print0 | LC_ALL=C sort -z | while IFS= read -r -d '' entry; do
            [[ $entry == ./release-manifest.json ]] && continue
            mode=$(stat -c '%a' -- "$entry") || exit 1
            digest=$(sha256sum < "$entry") || exit 1
            digest=${digest%% *}
            [[ $digest =~ ^[0-9a-f]{64}$ ]] || exit 1
            printf '%s\0%s\0%s\0' "$digest" "$mode" "${entry#./}"
        done
    ) | sha256sum | awk '{print $1}')
    manifest_sha=$(sha256sum "$release_path/release-manifest.json" | awk '{print $1}')
    runtime_lock_sha=$(sha256sum "$runtime_lock" | awk '{print $1}')
    image_registry_lock_sha=$(sha256sum "$image_registry_lock" | awk '{print $1}')
    receipt="$TASK4_STATE_ROOT/safe/activation-receipts/${tree_sha}.json"
    report="$TASK4_STATE_ROOT/safe/reports/${tree_sha}.json"
    printf '{"schemaVersion":1,"status":"passed","releasePath":"%s","treeSha256":"%s","releaseManifestSha256":"%s","runtimeLockSha256":"%s","imageRegistryLockSha256":"%s","completedAt":"2026-08-30T00:00:00Z","checks":{}}\n' \
        "$release_path" "$tree_sha" "$manifest_sha" "$runtime_lock_sha" "$image_registry_lock_sha" > "$report"
    /usr/bin/chmod 0600 "$report"
    report_sha=$(sha256sum "$report" | awk '{print $1}')

    capture_task4_pi_safe
    [[ $TASK4_STATUS -eq 19 ]] || \
        fail 'pi-safe did not reject a self-asserted release without an external receipt'
    [[ ! -s $TASK4_PI_LOG ]] || \
        fail 'pi-safe invoked Pi for a self-asserted release without an external receipt'

    printf '{"receipt":"inside release only"}\n' > "$release_path/activation-receipt.json"
    capture_task4_pi_safe
    [[ $TASK4_STATUS -eq 19 ]] || \
        fail 'pi-safe accepted a receipt stored inside the release instead of its external receipt root'
    [[ ! -s $TASK4_PI_LOG ]] || \
        fail 'pi-safe invoked Pi for a receipt stored inside the release'
    /usr/bin/rm -f -- "$release_path/activation-receipt.json"

    printf '{"schemaVersion":1,"releasePath":"%s","treeSha256":"%s","releaseManifestSha256":"%s","runtimeLockSha256":"%064d","imageRegistryLockSha256":"%064d","acceptanceReportSha256":"%s","acceptedByUid":%s,"acceptedAt":"2026-08-30T00:00:00Z"}\n' \
        "$release_path" "$tree_sha" "$manifest_sha" 0 0 "$report_sha" "$(id -u)" > "$receipt"
    /usr/bin/chmod 0600 "$receipt"
    : > "$TASK4_PI_LOG"
    capture_task4_pi_safe
    [[ $TASK4_STATUS -eq 25 ]] || fail 'pi-safe did not bind the receipt to the release lock files'
    [[ ! -s $TASK4_PI_LOG ]] || fail 'pi-safe invoked Pi from a receipt with unbound lock digests'

    printf '{"schemaVersion":1,"releasePath":"%s","treeSha256":"%s","releaseManifestSha256":"%s","runtimeLockSha256":"%s","imageRegistryLockSha256":"%s","acceptanceReportSha256":"%s","acceptedByUid":%s,"acceptedAt":"2026-08-30T00:00:00Z"}\n' \
        "$release_path" "$tree_sha" "$manifest_sha" "$runtime_lock_sha" "$image_registry_lock_sha" "$report_sha" "$(id -u)" > "$receipt"
    /usr/bin/chmod 0600 "$receipt"
    capture_task4_pi_safe
    [[ $TASK4_STATUS -eq 1 ]] || fail 'pi-safe activated before Task 12 owns activation'
    assert_contains "$TASK4_COMBINED" 'safe profile is not activated' 'fully bound external receipt'
    [[ ! -s $TASK4_PI_LOG ]] || fail 'pi-safe invoked Pi from a pre-Task-12 receipt'

    /usr/bin/chmod 0644 "$receipt"
    : > "$TASK4_PI_LOG"
    capture_task4_pi_safe
    [[ $TASK4_STATUS -eq 20 ]] || fail 'pi-safe did not reject an unsafe receipt mode before activation'
    [[ ! -s $TASK4_PI_LOG ]] || fail 'pi-safe invoked Pi from an unsafe receipt'

    /usr/bin/chmod 0600 "$receipt"
    wrong_sha=$(printf '%064d' 1)
    jq --arg wrong_sha "$wrong_sha" '.treeSha256 = $wrong_sha' "$receipt" > "${receipt}.next"
    /usr/bin/mv -T -- "${receipt}.next" "$receipt"
    /usr/bin/chmod 0600 "$receipt"
    capture_task4_pi_safe
    [[ $TASK4_STATUS -eq 21 ]] || \
        fail 'pi-safe did not reject an external receipt for a different release tree'
    [[ ! -s $TASK4_PI_LOG ]] || \
        fail 'pi-safe invoked Pi for a receipt with a different release tree digest'

    printf '{"schemaVersion":1,"releasePath":"%s","treeSha256":"%s","releaseManifestSha256":"%s","runtimeLockSha256":"%s","imageRegistryLockSha256":"%s","acceptanceReportSha256":"%s","acceptedByUid":%s,"acceptedAt":"2026-08-30T00:00:00Z"}\n' \
        "$release_path" "$tree_sha" "$manifest_sha" "$runtime_lock_sha" "$image_registry_lock_sha" "$wrong_sha" "$(id -u)" > "$receipt"
    /usr/bin/chmod 0600 "$receipt"
    capture_task4_pi_safe
    [[ $TASK4_STATUS -eq 24 ]] || \
        fail 'pi-safe did not reject an external receipt with a false acceptance-report hash'
    [[ ! -s $TASK4_PI_LOG ]] || \
        fail 'pi-safe invoked Pi for a receipt with a false acceptance-report hash'

    printf '{"schemaVersion":1,"status":"failed","releasePath":"%s","treeSha256":"%s","releaseManifestSha256":"%s","runtimeLockSha256":"%s","imageRegistryLockSha256":"%s","completedAt":"2026-08-30T00:00:00Z","checks":{}}\n' \
        "$release_path" "$tree_sha" "$manifest_sha" "$runtime_lock_sha" "$image_registry_lock_sha" > "$report"
    /usr/bin/chmod 0600 "$report"
    report_sha=$(sha256sum "$report" | awk '{print $1}')
    printf '{"schemaVersion":1,"releasePath":"%s","treeSha256":"%s","releaseManifestSha256":"%s","runtimeLockSha256":"%s","imageRegistryLockSha256":"%s","acceptanceReportSha256":"%s","acceptedByUid":%s,"acceptedAt":"2026-08-30T00:00:00Z"}\n' \
        "$release_path" "$tree_sha" "$manifest_sha" "$runtime_lock_sha" "$image_registry_lock_sha" "$report_sha" "$(id -u)" > "$receipt"
    /usr/bin/chmod 0600 "$receipt"
    capture_task4_pi_safe
    [[ $TASK4_STATUS -eq 26 ]] || \
        fail 'pi-safe did not reject an external report without passed status'
    [[ ! -s $TASK4_PI_LOG ]] || \
        fail 'pi-safe invoked Pi from an external report without passed status'

    printf '{"schemaVersion":1,"status":"passed","releasePath":"%s","treeSha256":"%s","releaseManifestSha256":"%s","runtimeLockSha256":"%s","imageRegistryLockSha256":"%s","completedAt":"2026-08-30T00:00:00Z","checks":{}}\n' \
        "$release_path" "$tree_sha" "$manifest_sha" "$runtime_lock_sha" "$image_registry_lock_sha" > "$report"
    /usr/bin/chmod 0600 "$report"
    report_sha=$(sha256sum "$report" | awk '{print $1}')
    printf '{"schemaVersion":1,"releasePath":"%s","treeSha256":"%s","releaseManifestSha256":"%s","runtimeLockSha256":"%s","imageRegistryLockSha256":"%s","acceptanceReportSha256":"%s","acceptedByUid":%s,"acceptedAt":"2026-08-30T00:00:00Z"}\n' \
        "$release_path" "$tree_sha" "$manifest_sha" "$runtime_lock_sha" "$image_registry_lock_sha" "$report_sha" "$(id -u)" > "$receipt"
    /usr/bin/chmod 0600 "$receipt"

    /usr/bin/mkdir -p "$CASE_ROOT/safe-find-bin"
    cat > "$CASE_ROOT/safe-find-bin/find" <<'FIND'
#!/usr/bin/env bash
set -euo pipefail

/usr/bin/find "$@"
exit 97
FIND
    /usr/bin/chmod 0755 "$CASE_ROOT/safe-find-bin/find"
    TASK4_SAFE_PATH="$CASE_ROOT/safe-find-bin:/usr/bin:/bin"
    capture_task4_pi_safe
    [[ $TASK4_STATUS -eq 27 ]] || \
        fail 'pi-safe did not reject a release tree whose traversal failed'
    [[ ! -s $TASK4_PI_LOG ]] || \
        fail 'pi-safe invoked Pi after a release-tree traversal failure'
    TASK4_SAFE_PATH=

    jq '.acceptedAt = "2026-02-30T00:00:00Z"' "$receipt" > "${receipt}.next"
    /usr/bin/mv -T -- "${receipt}.next" "$receipt"
    /usr/bin/chmod 0600 "$receipt"
    capture_task4_pi_safe
    [[ $TASK4_STATUS -eq 21 ]] || \
        fail 'pi-safe accepted an impossible receipt timestamp'
    [[ ! -s $TASK4_PI_LOG ]] || \
        fail 'pi-safe invoked Pi from an impossible receipt timestamp'

    printf '{"schemaVersion":1,"releasePath":"%s","treeSha256":"%s","releaseManifestSha256":"%s","runtimeLockSha256":"%s","imageRegistryLockSha256":"%s","acceptanceReportSha256":"%s","acceptedByUid":%s,"acceptedAt":"2026-08-30T00:00:00Z"}\n' \
        "$release_path" "$tree_sha" "$manifest_sha" "$runtime_lock_sha" "$image_registry_lock_sha" "$report_sha" "$(id -u)" > "$receipt"
    /usr/bin/chmod 0600 "$receipt"

    jq '.completedAt = "2026-02-30T00:00:00Z"' "$report" > "${report}.next"
    /usr/bin/mv -T -- "${report}.next" "$report"
    /usr/bin/chmod 0600 "$report"
    report_sha=$(sha256sum "$report" | awk '{print $1}')
    jq --arg report_sha "$report_sha" '.acceptanceReportSha256 = $report_sha' \
        "$receipt" > "${receipt}.next"
    /usr/bin/mv -T -- "${receipt}.next" "$receipt"
    /usr/bin/chmod 0600 "$receipt"
    capture_task4_pi_safe
    [[ $TASK4_STATUS -eq 26 ]] || \
        fail 'pi-safe accepted an impossible acceptance-report timestamp'
    [[ ! -s $TASK4_PI_LOG ]] || \
        fail 'pi-safe invoked Pi from an impossible acceptance-report timestamp'

    jq '.completedAt = "2026-08-30T00:00:00.1234567890Z"' "$report" > "${report}.next"
    /usr/bin/mv -T -- "${report}.next" "$report"
    /usr/bin/chmod 0600 "$report"
    report_sha=$(sha256sum "$report" | awk '{print $1}')
    jq --arg report_sha "$report_sha" \
        '.acceptedAt = "2026-08-30T00:00:00.1234567890Z" | .acceptanceReportSha256 = $report_sha' \
        "$receipt" > "${receipt}.next"
    /usr/bin/mv -T -- "${receipt}.next" "$receipt"
    /usr/bin/chmod 0600 "$receipt"
    capture_task4_pi_safe
    [[ $TASK4_STATUS -eq 1 ]] || \
        fail 'pi-safe rejected a valid long fractional-second UTC receipt/report timestamp'
    [[ ! -s $TASK4_PI_LOG ]] || \
        fail 'pi-safe invoked Pi from a long fractional-second receipt before Task 12 activation'

    printf '{"schemaVersion":1,"status":"passed","releasePath":"%s","treeSha256":"%s","releaseManifestSha256":"%s","runtimeLockSha256":"%s","imageRegistryLockSha256":"%s","completedAt":"2026-08-30T00:00:00Z","checks":{}}\n' \
        "$release_path" "$tree_sha" "$manifest_sha" "$runtime_lock_sha" "$image_registry_lock_sha" > "$report"
    /usr/bin/chmod 0600 "$report"
    report_sha=$(sha256sum "$report" | awk '{print $1}')
    printf '{"schemaVersion":1,"releasePath":"%s","treeSha256":"%s","releaseManifestSha256":"%s","runtimeLockSha256":"%s","imageRegistryLockSha256":"%s","acceptanceReportSha256":"%s","acceptedByUid":%s,"acceptedAt":"2026-08-30T00:00:00Z"}\n' \
        "$release_path" "$tree_sha" "$manifest_sha" "$runtime_lock_sha" "$image_registry_lock_sha" "$report_sha" "$(id -u)" > "$receipt"
    /usr/bin/chmod 0600 "$receipt"

    jq '.acceptedAt = "2026-08-30T00:00:00Z\u0000"' "$receipt" > "${receipt}.next"
    /usr/bin/mv -T -- "${receipt}.next" "$receipt"
    /usr/bin/chmod 0600 "$receipt"
    capture_task4_pi_safe
    [[ $TASK4_STATUS -eq 21 ]] || \
        fail 'pi-safe accepted a receipt timestamp with a trailing NUL byte'
    [[ ! -s $TASK4_PI_LOG ]] || \
        fail 'pi-safe invoked Pi from a receipt timestamp with a trailing NUL byte'

    jq '.acceptedAt = "2026-08-30T00:00:00Z\n"' "$receipt" > "${receipt}.next"
    /usr/bin/mv -T -- "${receipt}.next" "$receipt"
    /usr/bin/chmod 0600 "$receipt"
    capture_task4_pi_safe
    [[ $TASK4_STATUS -eq 21 ]] || \
        fail 'pi-safe accepted a receipt timestamp with a trailing newline'
    [[ ! -s $TASK4_PI_LOG ]] || \
        fail 'pi-safe invoked Pi from a receipt timestamp with a trailing newline'

    printf '{"schemaVersion":1,"releasePath":"%s","treeSha256":"%s","releaseManifestSha256":"%s","runtimeLockSha256":"%s","imageRegistryLockSha256":"%s","acceptanceReportSha256":"%s","acceptedByUid":%s,"acceptedAt":"2026-08-30T00:00:00Z"}\n' \
        "$release_path" "$tree_sha" "$manifest_sha" "$runtime_lock_sha" "$image_registry_lock_sha" "$report_sha" "$(id -u)" > "$receipt"
    /usr/bin/chmod 0600 "$receipt"

    jq '.completedAt = "2026-08-30T00:00:00Z\u0000"' "$report" > "${report}.next"
    /usr/bin/mv -T -- "${report}.next" "$report"
    /usr/bin/chmod 0600 "$report"
    report_sha=$(sha256sum "$report" | awk '{print $1}')
    jq --arg report_sha "$report_sha" '.acceptanceReportSha256 = $report_sha' \
        "$receipt" > "${receipt}.next"
    /usr/bin/mv -T -- "${receipt}.next" "$receipt"
    /usr/bin/chmod 0600 "$receipt"
    capture_task4_pi_safe
    [[ $TASK4_STATUS -eq 26 ]] || \
        fail 'pi-safe accepted an acceptance-report timestamp with a trailing NUL byte'
    [[ ! -s $TASK4_PI_LOG ]] || \
        fail 'pi-safe invoked Pi from an acceptance-report timestamp with a trailing NUL byte'

    jq '.completedAt = "2026-08-30T00:00:00Z\n"' "$report" > "${report}.next"
    /usr/bin/mv -T -- "${report}.next" "$report"
    /usr/bin/chmod 0600 "$report"
    report_sha=$(sha256sum "$report" | awk '{print $1}')
    jq --arg report_sha "$report_sha" '.acceptanceReportSha256 = $report_sha' \
        "$receipt" > "${receipt}.next"
    /usr/bin/mv -T -- "${receipt}.next" "$receipt"
    /usr/bin/chmod 0600 "$receipt"
    capture_task4_pi_safe
    [[ $TASK4_STATUS -eq 26 ]] || \
        fail 'pi-safe accepted an acceptance-report timestamp with a trailing newline'
    [[ ! -s $TASK4_PI_LOG ]] || \
        fail 'pi-safe invoked Pi from an acceptance-report timestamp with a trailing newline'

    printf '{"schemaVersion":1,"status":"passed","releasePath":"%s","treeSha256":"%s","releaseManifestSha256":"%s","runtimeLockSha256":"%s","imageRegistryLockSha256":"%s","completedAt":"2026-08-30T00:00:00Z","checks":{}}\n' \
        "$release_path" "$tree_sha" "$manifest_sha" "$runtime_lock_sha" "$image_registry_lock_sha" > "$report"
    /usr/bin/chmod 0600 "$report"
    report_sha=$(sha256sum "$report" | awk '{print $1}')
    printf '{"schemaVersion":1,"releasePath":"%s","treeSha256":"%s","releaseManifestSha256":"%s","runtimeLockSha256":"%s","imageRegistryLockSha256":"%s","acceptanceReportSha256":"%s","acceptedByUid":%s,"acceptedAt":"2026-08-30T00:00:00Z"}\n' \
        "$release_path" "$tree_sha" "$manifest_sha" "$runtime_lock_sha" "$image_registry_lock_sha" "$report_sha" "$(id -u)" > "$receipt"
    /usr/bin/chmod 0600 "$receipt"

    printf '{}\n' > "${receipt}.multi"
    /usr/bin/cat "$receipt" >> "${receipt}.multi"
    /usr/bin/mv -T -- "${receipt}.multi" "$receipt"
    /usr/bin/chmod 0600 "$receipt"
    capture_task4_pi_safe
    [[ $TASK4_STATUS -eq 21 ]] || \
        fail 'pi-safe accepted a receipt JSON stream instead of exactly one document'
    [[ ! -s $TASK4_PI_LOG ]] || \
        fail 'pi-safe invoked Pi from a multi-document receipt stream'

    printf '{"schemaVersion":1,"releasePath":"%s","treeSha256":"%s","releaseManifestSha256":"%s","runtimeLockSha256":"%s","imageRegistryLockSha256":"%s","acceptanceReportSha256":"%s","acceptedByUid":%s,"acceptedAt":"2026-08-30T00:00:00Z"}\n' \
        "$release_path" "$tree_sha" "$manifest_sha" "$runtime_lock_sha" "$image_registry_lock_sha" "$report_sha" "$(id -u)" > "$receipt"
    /usr/bin/chmod 0600 "$receipt"

    printf '{}\n' > "${report}.multi"
    /usr/bin/cat "$report" >> "${report}.multi"
    /usr/bin/mv -T -- "${report}.multi" "$report"
    /usr/bin/chmod 0600 "$report"
    report_sha=$(sha256sum "$report" | awk '{print $1}')
    printf '{"schemaVersion":1,"releasePath":"%s","treeSha256":"%s","releaseManifestSha256":"%s","runtimeLockSha256":"%s","imageRegistryLockSha256":"%s","acceptanceReportSha256":"%s","acceptedByUid":%s,"acceptedAt":"2026-08-30T00:00:00Z"}\n' \
        "$release_path" "$tree_sha" "$manifest_sha" "$runtime_lock_sha" "$image_registry_lock_sha" "$report_sha" "$(id -u)" > "$receipt"
    /usr/bin/chmod 0600 "$receipt"
    capture_task4_pi_safe
    [[ $TASK4_STATUS -eq 26 ]] || \
        fail 'pi-safe accepted an acceptance-report JSON stream instead of exactly one document'
    [[ ! -s $TASK4_PI_LOG ]] || \
        fail 'pi-safe invoked Pi from a multi-document acceptance-report stream'

    printf '{"schemaVersion":1,"status":"passed","releasePath":"%s","treeSha256":"%s","releaseManifestSha256":"%s","runtimeLockSha256":"%s","imageRegistryLockSha256":"%s","completedAt":"2026-08-30T00:00:00Z","checks":{}}\n' \
        "$release_path" "$tree_sha" "$manifest_sha" "$runtime_lock_sha" "$image_registry_lock_sha" > "$report"
    /usr/bin/chmod 0600 "$report"
    report_sha=$(sha256sum "$report" | awk '{print $1}')
    printf '{"schemaVersion":1,"releasePath":"%s","treeSha256":"%s","releaseManifestSha256":"%s","runtimeLockSha256":"%s","imageRegistryLockSha256":"%s","acceptanceReportSha256":"%s","acceptedByUid":%s,"acceptedAt":"2026-08-30T00:00:00Z"}\n' \
        "$release_path" "$tree_sha" "$manifest_sha" "$runtime_lock_sha" "$image_registry_lock_sha" "$report_sha" "$(id -u)" > "$receipt"
    /usr/bin/chmod 0600 "$receipt"

    /usr/bin/mkdir -p "$CASE_ROOT/safe-sort-bin"
    cat > "$CASE_ROOT/safe-sort-bin/sort" <<'SORT'
#!/usr/bin/env bash
set -euo pipefail

[[ ${LC_ALL-} == C ]] || exit 98
exec /usr/bin/sort "$@"
SORT
    /usr/bin/chmod 0755 "$CASE_ROOT/safe-sort-bin/sort"
    TASK4_SAFE_PATH="$CASE_ROOT/safe-sort-bin:/usr/bin:/bin"
    capture_task4_pi_safe
    [[ $TASK4_STATUS -eq 1 ]] || \
        fail 'pi-safe did not force byte collation for its release tree digest'
    [[ ! -s $TASK4_PI_LOG ]] || \
        fail 'pi-safe invoked Pi after the byte-collated receipt check'
    TASK4_SAFE_PATH=

    /usr/bin/mkdir -p "$CASE_ROOT/safe-owner-bin"
    cat > "$CASE_ROOT/safe-owner-bin/stat" <<'STAT'
#!/usr/bin/env bash
set -euo pipefail

if [[ ${1-} == -c && ${2-} == '%u' && ${3-} == -- && \
      ${4-} == "${FLUXIBRI_TEST_TASK4_SAFE_FAKE_OWNER_PATH-}" ]]; then
    printf '4242\n'
    exit 0
fi
exec /usr/bin/stat "$@"
STAT
    /usr/bin/chmod 0755 "$CASE_ROOT/safe-owner-bin/stat"
    TASK4_SAFE_PATH="$CASE_ROOT/safe-owner-bin:/usr/bin:/bin"
    TASK4_SAFE_FAKE_OWNER_PATH=$receipt
    capture_task4_pi_safe
    [[ $TASK4_STATUS -eq 20 ]] || \
        fail 'pi-safe did not reject an externally owned receipt'
    [[ ! -s $TASK4_PI_LOG ]] || \
        fail 'pi-safe invoked Pi for an externally owned receipt'
    TASK4_SAFE_PATH=
    TASK4_SAFE_FAKE_OWNER_PATH=

    /usr/bin/chmod 0755 "$TASK4_STATE_ROOT/safe"
    capture_task4_pi_safe
    [[ $TASK4_STATUS -eq 20 ]] || \
        fail 'pi-safe did not reject an unsafe external receipt parent directory'
    [[ ! -s $TASK4_PI_LOG ]] || \
        fail 'pi-safe invoked Pi with an unsafe external receipt parent directory'
    /usr/bin/chmod 0700 "$TASK4_STATE_ROOT/safe"

    setup_task4_router_fixture
    /usr/bin/mkdir -p "$TASK4_DATA_ROOT/safe-agent" "$TASK4_DATA_ROOT/gondolin/releases" "$CASE_ROOT/release-escape"
    /usr/bin/ln -s "$CASE_ROOT/release-escape" "$TASK4_DATA_ROOT/gondolin/current"
    : > "$TASK4_PI_LOG"
    capture_task4_pi_safe
    [[ $TASK4_STATUS -ne 0 ]] || fail 'pi-safe followed a Gondolin current symlink escape'
    [[ ! -s $TASK4_PI_LOG ]] || fail 'pi-safe invoked Pi from an escaped Gondolin release'
    case_pass 'safe launcher rejects every argument and remains receipt-gated'
}
