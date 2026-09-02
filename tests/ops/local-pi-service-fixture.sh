#!/usr/bin/env bash

# This fixture is sourced by test-local-pi.sh. It owns a narrowly scoped fake
# user manager, so the service contract is testable without a real user D-Bus.

setup_task5_service_fixture() {
    setup_case

    /usr/bin/rm -f "$FAKE_BIN/busctl" "$FAKE_BIN/systemd-analyze"
    TASK5_MANAGER_PROPERTY_OVERRIDES="$CASE_ROOT/task5-manager-property-overrides"
    export FLUXIBRI_TEST_TASK5_MANAGER_PROPERTY_OVERRIDES="$TASK5_MANAGER_PROPERTY_OVERRIDES"
    : > "$TASK5_MANAGER_PROPERTY_OVERRIDES"

    cat > "$FAKE_BIN/busctl" <<'BUSCTL'
#!/usr/bin/env bash
set -euo pipefail
{
    printf 'busctl'
    for argument in "$@"; do printf '\t%s' "$argument"; done
    printf '\n'
} >> "${FLUXIBRI_TEST_COMMAND_LOG:?}"

failure_mode=; [[ -r "${FLUXIBRI_TEST_TASK5_MANAGER_FAILURE_MODE:?}" && ! -d "${FLUXIBRI_TEST_TASK5_MANAGER_FAILURE_MODE:?}" ]] && failure_mode=$(<"${FLUXIBRI_TEST_TASK5_MANAGER_FAILURE_MODE:?}")
[[ $failure_mode != busctl ]] || exit 74

action=
interface=
property=
for argument in "$@"; do
    case "$argument" in
        call|get-property) action=$argument ;;
        org.freedesktop.systemd1.Manager|org.freedesktop.systemd1.Service) interface=$argument ;;
    esac
done
property=${!#}

property_override() {
    local requested=$1

    /usr/bin/awk -F '\t' -v requested="$requested" '
        $1 == requested {
            print substr($0, length($1) + 2)
            found = 1
            exit 0
        }
        END { if (!found) exit 1 }
    ' "${FLUXIBRI_TEST_TASK5_MANAGER_PROPERTY_OVERRIDES:?}"
}

mount_syscalls_json() {
    /usr/bin/jq -nc '
        [
            "chroot", "fsconfig", "fsmount", "fsopen", "fspick", "mount",
            "mount_setattr", "move_mount", "open_tree_attr", "pivot_root",
            "umount", "umount2"
        ]
    '
}

service_property() {
    local requested=$1
    local expected_launcher="${HOME:?}/.local/bin/fluxibri-local-llama"

    if [[ -s ${FLUXIBRI_TEST_TASK5_MANAGER_PROPERTY_OVERRIDES:?} ]] && \
       property_override "$requested"; then
        return 0
    fi
    case "$requested" in
        ExecStart)
            /usr/bin/jq -nc --arg launcher "$expected_launcher" '
                {
                    type: "a(sasbttttuii)",
                    data: [[
                        "/usr/bin/env",
                        [
                            "/usr/bin/env", "-i", "PATH=/usr/bin:/bin", "LC_ALL=C",
                            "FLUXIBRI_LOCAL_DATA_ROOT=${FLUXIBRI_LOCAL_DATA_ROOT}",
                            "FLUXIBRI_LOCAL_CACHE_ROOT=${FLUXIBRI_LOCAL_CACHE_ROOT}",
                            "FLUXIBRI_LOCAL_STATE_ROOT=${FLUXIBRI_LOCAL_STATE_ROOT}",
                            "FLUXIBRI_LOCAL_LLAMA_HOST=${FLUXIBRI_LOCAL_LLAMA_HOST}",
                            "FLUXIBRI_LOCAL_LLAMA_PORT=${FLUXIBRI_LOCAL_LLAMA_PORT}",
                            "FLUXIBRI_LOCAL_CONTEXT_SIZE=${FLUXIBRI_LOCAL_CONTEXT_SIZE}",
                            "FLUXIBRI_LOCAL_THREADS=${FLUXIBRI_LOCAL_THREADS}",
                            "FLUXIBRI_LOCAL_PARALLEL=${FLUXIBRI_LOCAL_PARALLEL}",
                            "FLUXIBRI_LOCAL_DEVICE=${FLUXIBRI_LOCAL_DEVICE}",
                            "FLUXIBRI_LOCAL_GPU_LAYERS=${FLUXIBRI_LOCAL_GPU_LAYERS}",
                            "FLUXIBRI_LOCAL_FLASH_ATTN=${FLUXIBRI_LOCAL_FLASH_ATTN}",
                            "FLUXIBRI_LOCAL_K_CACHE=${FLUXIBRI_LOCAL_K_CACHE}",
                            "FLUXIBRI_LOCAL_V_CACHE=${FLUXIBRI_LOCAL_V_CACHE}",
                            "FLUXIBRI_LOCAL_BATCH_SIZE=${FLUXIBRI_LOCAL_BATCH_SIZE}",
                            "FLUXIBRI_LOCAL_UBATCH_SIZE=${FLUXIBRI_LOCAL_UBATCH_SIZE}",
                            "FLUXIBRI_LOCAL_SLEEP_IDLE_SECONDS=${FLUXIBRI_LOCAL_SLEEP_IDLE_SECONDS}",
                            "FLUXIBRI_LOCAL_MODEL_FILE=${FLUXIBRI_LOCAL_MODEL_FILE}",
                            $launcher
                        ],
                        false, 0, 0, 0, 0, 0, 0, 0
                    ]]
                }
            '
            ;;
        EnvironmentFiles)
            /usr/bin/jq -nc --arg path "${XDG_CONFIG_HOME:?}/fluxibri/pi-agent-runtime.env" \
                '{type:"a(sb)",data:[[$path,false]]}'
            ;;
        ReadOnlyPaths)
            /usr/bin/jq -nc \
                --arg runtime_env "${XDG_CONFIG_HOME:?}/fluxibri/pi-agent-runtime.env" \
                --arg data_root "${XDG_DATA_HOME:?}/fluxibri/pi" \
                --arg state_root "${XDG_STATE_HOME:?}/fluxibri/pi" \
                '{type:"as",data:[$runtime_env,$data_root,$state_root]}'
            ;;
        ReadWritePaths)
            /usr/bin/jq -nc --arg cache_root "${XDG_CACHE_HOME:?}/fluxibri/pi" \
                '{type:"as",data:[$cache_root]}'
            ;;
        Type) printf '%s\n' '{"type":"s","data":"simple"}' ;;
        Restart) printf '%s\n' '{"type":"s","data":"on-failure"}' ;;
        RestartUSec) printf '%s\n' '{"type":"t","data":2000000}' ;;
        KillSignal) printf '%s\n' '{"type":"i","data":2}' ;;
        TimeoutStopUSec) printf '%s\n' '{"type":"t","data":90000000}' ;;
        TasksMax) printf '%s\n' '{"type":"t","data":128}' ;;
        TasksAccounting|NoNewPrivileges|PrivateTmp|RestrictSUIDSGID)
            printf '%s\n' '{"type":"b","data":true}'
            ;;
        ProtectSystem) printf '%s\n' '{"type":"s","data":"strict"}' ;;
        ProtectHome) printf '%s\n' '{"type":"s","data":"read-only"}' ;;
        CapabilityBoundingSet) printf '%s\n' '{"type":"t","data":0}' ;;
        SystemCallFilter)
            /usr/bin/jq -nc --argjson syscalls "$(mount_syscalls_json)" \
                '{type:"(bas)",data:[false,$syscalls]}'
            ;;
        UMask) printf '%s\n' '{"type":"u","data":63}' ;;
        StandardOutput|StandardError) printf '%s\n' '{"type":"s","data":"journal"}' ;;
        UnsetEnvironment)
            printf '%s\n' '{"type":"as","data":["LD_PRELOAD","LD_LIBRARY_PATH","LD_AUDIT","GLIBC_TUNABLES"]}'
            ;;
        PrivateDevices) printf '%s\n' '{"type":"b","data":false}' ;;
        *) exit 76 ;;
    esac
}

case "$action:$interface" in
    call:org.freedesktop.systemd1.Manager)
        if [[ $failure_mode == foreign-load-unit-object ]]; then
            printf '%s\n' '{"type":"o","data":["/org/freedesktop/systemd1/unit/foreign_2eservice"]}'
        else
            printf '%s\n' '{"type":"o","data":["/org/freedesktop/systemd1/unit/fluxibri_2dlocal_2dllama_2eservice"]}'
        fi
        ;;
    get-property:org.freedesktop.systemd1.Manager)
        [[ $property == UnitPath ]] || exit 76
        case "$failure_mode" in
            unit-path-string-type)
                printf '{"type":"s","data":"%s"}\n' "${XDG_CONFIG_HOME:?}/systemd/user"
                ;;
            unit-path-nested-object)
                printf '{"type":"as","data":["/other"],"nested":{"type":"s","data":"%s"}}\n' \
                    "${XDG_CONFIG_HOME:?}/systemd/user"
                ;;
            *)
                printf '{"type":"as","data":'
                /usr/bin/jq -Rsc 'split("\n") | map(select(length > 0))' \
                    < "${FLUXIBRI_TEST_TASK5_MANAGER_UNIT_PATH:?}"
                printf '}\n'
                ;;
        esac
        ;;
    get-property:org.freedesktop.systemd1.Service)
        service_property "$property"
        ;;
    *) exit 77 ;;
esac
BUSCTL

    cat > "$FAKE_BIN/systemd-analyze" <<'SYSTEMD_ANALYZE'
#!/usr/bin/env bash
set -euo pipefail
{
    printf 'systemd-analyze'
    for argument in "$@"; do printf '\t%s' "$argument"; done
    printf '\n'
} >> "${FLUXIBRI_TEST_COMMAND_LOG:?}"

failure_mode=; [[ -r "${FLUXIBRI_TEST_TASK5_MANAGER_FAILURE_MODE:?}" && ! -d "${FLUXIBRI_TEST_TASK5_MANAGER_FAILURE_MODE:?}" ]] && failure_mode=$(<"${FLUXIBRI_TEST_TASK5_MANAGER_FAILURE_MODE:?}")
case " $* " in
    *' syscall-filter @mount '*)
        printf '%s\n' \
            '@mount' \
            '    # Mounting and unmounting of file systems' \
            '    chroot' \
            '    fsconfig' \
            '    fsmount' \
            '    fsopen' \
            '    fspick' \
            '    mount' \
            '    mount_setattr' \
            '    move_mount' \
            '    open_tree_attr' \
            '    pivot_root' \
            '    umount' \
            '    umount2'
        exit 0
        ;;
    *' unit-paths '*)
        [[ $failure_mode != unit-paths ]] || exit 74
        /usr/bin/cat "${FLUXIBRI_TEST_TASK5_MANAGER_UNIT_PATH:?}"
        exit 0
        ;;
    *' verify '*)
        [[ $failure_mode != verify ]] || exit 74
        candidate=${@: -1}
        [[ -f $candidate && ! -L $candidate ]] || exit 75
        # Template-token cardinality is validated by the renderer. Rendered
        # operator paths may themselves contain token-like literal bytes such
        # as @RUNTIME_ENV_FILE@ and must remain accepted as one argument.
        exit 0
        ;;
esac

exit 77
SYSTEMD_ANALYZE

    cat > "$FAKE_BIN/systemctl" <<'SYSTEMCTL'
#!/usr/bin/env bash
set -euo pipefail
{
    printf 'systemctl'
    for argument in "$@"; do printf '\t%s' "$argument"; done
    printf '\n'
} >> "${FLUXIBRI_TEST_COMMAND_LOG:?}"

unit_file="${XDG_CONFIG_HOME:?}/systemd/user/fluxibri-local-llama.service"
failure_mode=; [[ -r "${FLUXIBRI_TEST_TASK5_MANAGER_FAILURE_MODE:?}" && ! -d "${FLUXIBRI_TEST_TASK5_MANAGER_FAILURE_MODE:?}" ]] && failure_mode=$(<"${FLUXIBRI_TEST_TASK5_MANAGER_FAILURE_MODE:?}")
load_state=; [[ -r "${FLUXIBRI_TEST_TASK5_MANAGER_LOAD_STATE:?}" && ! -d "${FLUXIBRI_TEST_TASK5_MANAGER_LOAD_STATE:?}" ]] && load_state=$(<"${FLUXIBRI_TEST_TASK5_MANAGER_LOAD_STATE:?}")
fragment_path=; [[ -r "${FLUXIBRI_TEST_TASK5_MANAGER_FRAGMENT_PATH:?}" && ! -d "${FLUXIBRI_TEST_TASK5_MANAGER_FRAGMENT_PATH:?}" ]] && fragment_path=$(<"${FLUXIBRI_TEST_TASK5_MANAGER_FRAGMENT_PATH:?}")
dropin_paths=; [[ -r "${FLUXIBRI_TEST_TASK5_MANAGER_DROPIN_PATHS:?}" && ! -d "${FLUXIBRI_TEST_TASK5_MANAGER_DROPIN_PATHS:?}" ]] && dropin_paths=$(<"${FLUXIBRI_TEST_TASK5_MANAGER_DROPIN_PATHS:?}")

action=
property=
for argument in "$@"; do
    case "$argument" in
        show|show-environment|daemon-reload|enable|start|stop|is-active)
            [[ -n $action ]] || action=$argument
            ;;
        --property=*) property=${argument#--property=} ;;
    esac
done
[[ $failure_mode != "$action" ]] || exit 74

unit_line() {
    local key=$1
    [[ -f $unit_file && ! -L $unit_file ]] || return 1
    /usr/bin/sed -n "s/^${key}=//p" "$unit_file"
}

property_override() {
    local requested=$1

    /usr/bin/awk -F '\t' -v requested="$requested" '
        $1 == requested {
            print substr($0, length($1) + 2)
            found = 1
            exit 0
        }
        END { if (!found) exit 1 }
    ' "${FLUXIBRI_TEST_TASK5_MANAGER_PROPERTY_OVERRIDES:?}"
}

case "$action" in
    show-environment)
        printf 'PATH=/host-manager/bin\nBASH_ENV=/host-manager/hook\n'
        exit 0
        ;;
    daemon-reload)
        [[ -f $unit_file && ! -L $unit_file ]] || exit 75
        printf 'loaded\n' > "${FLUXIBRI_TEST_TASK5_MANAGER_LOAD_STATE:?}"
        printf '%s\n' "$unit_file" > "${FLUXIBRI_TEST_TASK5_MANAGER_FRAGMENT_PATH:?}"
        : > "${FLUXIBRI_TEST_TASK5_MANAGER_DROPIN_PATHS:?}"
        exit 0
        ;;
    enable)
        /usr/bin/mkdir -p "${FLUXIBRI_TEST_TASK5_MANAGER_ENABLE_LINK_ROOT:?}"
        /usr/bin/ln -sfn "$unit_file" \
            "${FLUXIBRI_TEST_TASK5_MANAGER_ENABLE_LINK_ROOT:?}/fluxibri-local-llama.service"
        printf 'enabled\n' > "${FLUXIBRI_TEST_TASK5_MANAGER_ENABLED_STATE:?}"
        exit 0
        ;;
    start)
        exit 0
        ;;
    stop)
        exit 0
        ;;
    is-active)
        printf 'inactive\n'
        exit 3
        ;;
    show)
        if [[ -s ${FLUXIBRI_TEST_TASK5_MANAGER_PROPERTY_OVERRIDES:?} ]] && \
           property_override "$property"; then
            exit 0
        fi
        case "$property" in
            LoadState) printf '%s\n' "$load_state" ;;
            FragmentPath) printf '%s\n' "$fragment_path" ;;
            DropInPaths) printf '%s\n' "$dropin_paths" ;;
            UnitFileState) /usr/bin/cat "${FLUXIBRI_TEST_TASK5_MANAGER_ENABLED_STATE:?}" ;;
            # systemctl show exposes resolved values, not the quoted source
            # syntax. Model the manager boundary explicitly so the service
            # contract can exercise roots containing systemd-special bytes.
            ExecStart) printf '/usr/bin/env -i %s\n' "${HOME:?}/.local/bin/fluxibri-local-llama" ;;
            EnvironmentFiles) printf '%s\n' "${XDG_CONFIG_HOME:?}/fluxibri/pi-agent-runtime.env" ;;
            ReadOnlyPaths) printf '%s %s %s\n' \
                "${XDG_CONFIG_HOME:?}/fluxibri/pi-agent-runtime.env" \
                "${XDG_DATA_HOME:?}/fluxibri/pi" \
                "${XDG_STATE_HOME:?}/fluxibri/pi" ;;
            ReadWritePaths) printf '%s\n' "${XDG_CACHE_HOME:?}/fluxibri/pi" ;;
            CapabilityBoundingSet) unit_line CapabilityBoundingSet ;;
            NoNewPrivileges) unit_line NoNewPrivileges ;;
            PrivateTmp) unit_line PrivateTmp ;;
            ProtectSystem) unit_line ProtectSystem ;;
            ProtectHome) unit_line ProtectHome ;;
            RestrictSUIDSGID) unit_line RestrictSUIDSGID ;;
            SystemCallFilter) unit_line SystemCallFilter ;;
            UMask) unit_line UMask ;;
            StandardOutput) unit_line StandardOutput ;;
            StandardError) unit_line StandardError ;;
            PrivateDevices) printf 'no\n' ;;
            *) exit 76 ;;
        esac
        exit 0
        ;;
esac
exit 77
SYSTEMCTL

    chmod 0755 "$FAKE_BIN/busctl" "$FAKE_BIN/systemctl" "$FAKE_BIN/systemd-analyze"
}

assert_exact_template_contract() {
    local template=$1
    local token
    local token_count

    /usr/bin/grep -Fxq 'EnvironmentFile=@RUNTIME_ENV_FILE@' "$template" ||
        fail 'service template does not bind exactly the runtime environment file'
    /usr/bin/grep -Fxq 'ExecStart=/usr/bin/env -i PATH=/usr/bin:/bin LC_ALL=C FLUXIBRI_LOCAL_DATA_ROOT=${FLUXIBRI_LOCAL_DATA_ROOT} FLUXIBRI_LOCAL_CACHE_ROOT=${FLUXIBRI_LOCAL_CACHE_ROOT} FLUXIBRI_LOCAL_STATE_ROOT=${FLUXIBRI_LOCAL_STATE_ROOT} FLUXIBRI_LOCAL_LLAMA_HOST=${FLUXIBRI_LOCAL_LLAMA_HOST} FLUXIBRI_LOCAL_LLAMA_PORT=${FLUXIBRI_LOCAL_LLAMA_PORT} FLUXIBRI_LOCAL_CONTEXT_SIZE=${FLUXIBRI_LOCAL_CONTEXT_SIZE} FLUXIBRI_LOCAL_THREADS=${FLUXIBRI_LOCAL_THREADS} FLUXIBRI_LOCAL_PARALLEL=${FLUXIBRI_LOCAL_PARALLEL} FLUXIBRI_LOCAL_DEVICE=${FLUXIBRI_LOCAL_DEVICE} FLUXIBRI_LOCAL_GPU_LAYERS=${FLUXIBRI_LOCAL_GPU_LAYERS} FLUXIBRI_LOCAL_FLASH_ATTN=${FLUXIBRI_LOCAL_FLASH_ATTN} FLUXIBRI_LOCAL_K_CACHE=${FLUXIBRI_LOCAL_K_CACHE} FLUXIBRI_LOCAL_V_CACHE=${FLUXIBRI_LOCAL_V_CACHE} FLUXIBRI_LOCAL_BATCH_SIZE=${FLUXIBRI_LOCAL_BATCH_SIZE} FLUXIBRI_LOCAL_UBATCH_SIZE=${FLUXIBRI_LOCAL_UBATCH_SIZE} FLUXIBRI_LOCAL_SLEEP_IDLE_SECONDS=${FLUXIBRI_LOCAL_SLEEP_IDLE_SECONDS} FLUXIBRI_LOCAL_MODEL_FILE=${FLUXIBRI_LOCAL_MODEL_FILE} @LLAMA_LAUNCHER@' "$template" ||
        fail 'service template does not use the bounded clean-exec contract'
    /usr/bin/grep -Fxq 'ReadOnlyPaths=@RUNTIME_ENV_FILE@ @DATA_ROOT@ @STATE_ROOT@' "$template" ||
        fail 'service template does not bind exactly the read-only runtime paths'
    /usr/bin/grep -Fxq 'ReadWritePaths=@CACHE_ROOT@' "$template" ||
        fail 'service template does not bind exactly the writable cache path'
    /usr/bin/grep -Fq 'PrivateDevices' "$template" &&
        fail 'service template must leave PrivateDevices unset for Vulkan/DRM'
    for token in \
        '@RUNTIME_ENV_FILE@' '@LLAMA_LAUNCHER@' '@DATA_ROOT@' '@STATE_ROOT@' '@CACHE_ROOT@'; do
        token_count=$(/usr/bin/grep -oF -- "$token" "$template" | /usr/bin/wc -l)
        case "$token" in
            @RUNTIME_ENV_FILE@) [[ $token_count -eq 2 ]] ;;
            *) [[ $token_count -eq 1 ]] ;;
        esac || fail "service template has invalid token cardinality: $token"
    done
}

assert_task5_runtime_env_contract() {
    local runtime_env=$1
    local expected_keys=$2
    local actual_keys

    [[ -f $runtime_env && ! -L $runtime_env ]] || fail 'runtime environment file is missing'
    [[ $(/usr/bin/stat -c '%a' "$runtime_env") == 600 ]] ||
        fail 'runtime environment file is not private'
    actual_keys=$(/usr/bin/sed -n 's/^\([A-Z0-9_]*\)=.*/\1/p' "$runtime_env")
    [[ $actual_keys == "$expected_keys" ]] || {
        printf 'expected runtime keys:\n%s\nactual runtime keys:\n%s\n' \
            "$expected_keys" "$actual_keys" >&2
        fail 'runtime environment allowlist differs from the service contract'
    }
    if /usr/bin/grep -Fq 'FLUXIBRI_LOCAL_CONTEXT_RESERVE' "$runtime_env"; then
        fail 'runtime environment leaked compaction reserve into the service'
    fi
    if /usr/bin/grep -Fq 'FLUXIBRI_LOCAL_BUILD_JOBS' "$runtime_env"; then
        fail 'runtime environment leaked build controls into the service'
    fi
}

assert_no_automatic_service_start() {
    local prohibited

    prohibited=$(/usr/bin/awk -F '\t' '
        $1 == "systemctl" {
            for (field = 2; field <= NF; field++) {
                if ($field ~ /^(start|restart|try-restart|reenable|disable)$/ ||
                    $field == "--now") print
            }
        }
        $1 == "loginctl" { print }
    ' "$COMMAND_LOG")
    [[ -z $prohibited ]] || {
        printf '%s\n' "$prohibited" >&2
        fail 'install performed an implicit service/autostart mutation'
    }
}

assert_no_task5_manager_reload() {
    if /usr/bin/grep -Fxq $'systemctl\t--user\tdaemon-reload' "$COMMAND_LOG"; then
        fail 'pre-publication rejection reached systemctl --user daemon-reload'
    fi
}

case_task5_user_unit_namespace_contract() {
    local before="$TEST_TMP/task5-namespace-before"
    local after="$TEST_TMP/task5-namespace-after"
    local scenario

    case_start 'service namespace preflight rejects unverifiable manager state before publication'
    for scenario in verify unit-path unit-path-string-type unit-path-nested-object foreign-load-unit-object foreign-fragment foreign-dropin; do
        setup_task5_service_fixture
        seed_valid_config
        case "$scenario" in
            verify) printf 'verify\n' > "$TASK5_MANAGER_FAILURE_MODE" ;;
            unit-path) printf '%s\n' "$CASE_ROOT/foreign-unit-path" > "$TASK5_MANAGER_UNIT_PATH" ;;
            unit-path-string-type|unit-path-nested-object|foreign-load-unit-object)
                printf '%s\n' "$scenario" > "$TASK5_MANAGER_FAILURE_MODE"
                ;;
            foreign-fragment)
                printf 'loaded\n' > "$TASK5_MANAGER_LOAD_STATE"
                printf '%s\n' "$CASE_ROOT/foreign.service" > "$TASK5_MANAGER_FRAGMENT_PATH"
                ;;
            foreign-dropin)
                printf 'loaded\n' > "$TASK5_MANAGER_LOAD_STATE"
                printf '%s\n' "$TEST_CONFIG_HOME/systemd/user/fluxibri-local-llama.service" > "$TASK5_MANAGER_FRAGMENT_PATH"
                printf '%s\n' "$CASE_ROOT/foreign.conf" > "$TASK5_MANAGER_DROPIN_PATHS"
                ;;
        esac
        snapshot_runtime_logical_state "$before"
        clear_command_log
        capture_operator install
        [[ $RUN_STATUS -ne 0 ]] || fail "Task 5 namespace preflight accepted: $scenario"
        if [[ $scenario == verify ]]; then
            assert_contains "$RUN_COMBINED" \
                'systemd user-service template verification failed before publication' \
                'Task 5 namespace verification reaches the manager preflight'
        fi
        snapshot_runtime_logical_state "$after"
        /usr/bin/cmp -s "$before" "$after" ||
            fail "Task 5 namespace preflight mutated managed roots: $scenario"
        assert_no_task5_manager_reload
    done
    case_pass 'service namespace preflight rejects unverifiable manager state before publication'
}

case_task5_systemd_escaping_contract() {
    local special_component='path with space \ " $ ` % @RUNTIME_ENV_FILE@'
    local environment_special='path with space \\ \" \$ \` % @RUNTIME_ENV_FILE@'
    local directive_special='path with space \\ \" $ ` %% @RUNTIME_ENV_FILE@'
    local exec_special='path with space \\ \" $$ ` %% @RUNTIME_ENV_FILE@'
    local runtime_env
    local service_target
    local expected_config_path
    local expected_data_path
    local expected_state_path
    local expected_cache_path
    local expected_launcher_path
    local actual_runtime_line

    case_start 'systemd rendering preserves special-character paths as one exact argument'
    setup_task5_service_fixture
    TEST_HOME="$CASE_ROOT/home-${special_component}"
    TEST_CONFIG_HOME="$CASE_ROOT/config-${special_component}"
    TEST_DATA_HOME="$CASE_ROOT/data-${special_component}"
    TEST_CACHE_HOME="$CASE_ROOT/cache-${special_component}"
    TEST_STATE_HOME="$CASE_ROOT/state-${special_component}"
    TEST_TMPDIR="$CASE_ROOT/tmp-${special_component}"
    FAKE_UNIT="$TEST_CONFIG_HOME/systemd/user/$LEGACY_UNIT_ID"
    UNRELATED_UNIT_FILE="$TEST_CONFIG_HOME/systemd/user/$UNRELATED_UNIT_ID"
    FAKE_DESKTOP="$TEST_CONFIG_HOME/autostart/$LEGACY_DESKTOP_ID"
    LEGACY_COMMAND="$TEST_HOME/pi-agent/boot.sh"
    /usr/bin/mkdir -p \
        "$TEST_HOME" \
        "$TEST_CONFIG_HOME" \
        "$TEST_DATA_HOME" \
        "$TEST_CACHE_HOME" \
        "$TEST_STATE_HOME" \
        "$TEST_TMPDIR"
    printf '%s\n' "$TEST_CONFIG_HOME/systemd/user" > "$TASK5_MANAGER_UNIT_PATH"
    seed_valid_config
    capture_operator install
    assert_status 0 'Task 5 special-character service rendering'

    runtime_env="$TEST_CONFIG_HOME/fluxibri/pi-agent-runtime.env"
    service_target="$TEST_CONFIG_HOME/systemd/user/fluxibri-local-llama.service"
    expected_config_path="$CASE_ROOT/config-${directive_special}/fluxibri/pi-agent-runtime.env"
    expected_data_path="$CASE_ROOT/data-${directive_special}/fluxibri/pi"
    expected_state_path="$CASE_ROOT/state-${directive_special}/fluxibri/pi"
    expected_cache_path="$CASE_ROOT/cache-${directive_special}/fluxibri/pi"
    expected_launcher_path="$CASE_ROOT/home-${exec_special}/.local/bin/fluxibri-local-llama"

    actual_runtime_line=$(/usr/bin/grep -F 'FLUXIBRI_LOCAL_DATA_ROOT=' "$runtime_env")
    [[ $actual_runtime_line == \
        "FLUXIBRI_LOCAL_DATA_ROOT=\"$CASE_ROOT/data-${environment_special}/fluxibri/pi\"" ]] || {
        printf 'expected DATA_ROOT runtime line: %s\nactual: %s\n' \
            "FLUXIBRI_LOCAL_DATA_ROOT=\"$CASE_ROOT/data-${environment_special}/fluxibri/pi\"" \
            "$actual_runtime_line" >&2
        fail 'runtime environment did not use systemd EnvironmentFile escapes for DATA_ROOT'
    }
    /usr/bin/grep -Fqx \
        "FLUXIBRI_LOCAL_CACHE_ROOT=\"$CASE_ROOT/cache-${environment_special}/fluxibri/pi\"" \
        "$runtime_env" || fail 'runtime environment did not use systemd EnvironmentFile escapes for CACHE_ROOT'
    /usr/bin/grep -Fqx \
        "FLUXIBRI_LOCAL_STATE_ROOT=\"$CASE_ROOT/state-${environment_special}/fluxibri/pi\"" \
        "$runtime_env" || fail 'runtime environment did not use systemd EnvironmentFile escapes for STATE_ROOT'
    /usr/bin/grep -Fqx "EnvironmentFile=\"$expected_config_path\"" "$service_target" ||
        fail 'systemd EnvironmentFile path was not rendered as one exact directive argument'
    /usr/bin/grep -Fqx \
        "ReadOnlyPaths=\"$expected_config_path\" \"$expected_data_path\" \"$expected_state_path\"" \
        "$service_target" || fail 'systemd read-only paths were not rendered as exact directive arguments'
    /usr/bin/grep -Fqx "ReadWritePaths=\"$expected_cache_path\"" "$service_target" ||
        fail 'systemd cache path was not rendered as one exact directive argument'
    /usr/bin/grep -Fq " \"$expected_launcher_path\"" "$service_target" ||
        fail 'systemd ExecStart launcher path was not rendered as one exact argument'
    /usr/bin/grep -Fq '@RUNTIME_ENV_FILE@' "$service_target" ||
        fail 'renderer recursively consumed a token-like literal path component'
    case_pass 'systemd rendering preserves special-character paths as one exact argument'
}

case_task5_service_idempotency_contract() {
    local before="$TEST_TMP/task5-idempotent-before"
    local after="$TEST_TMP/task5-idempotent-after"

    case_start 'a committed service transaction is logically idempotent without another manager reload'
    setup_task5_service_fixture
    seed_valid_config
    capture_operator install
    assert_status 0 'initial Task 5 idempotency installation'
    snapshot_runtime_logical_state "$before"
    clear_command_log
    capture_operator install
    assert_status 0 'repeat Task 5 idempotency installation'
    snapshot_runtime_logical_state "$after"
    /usr/bin/cmp -s "$before" "$after" || {
        /usr/bin/diff -u "$before" "$after" >&2 || true
        fail 'repeat Task 5 installation rewrote an already committed transaction'
    }
    assert_no_task5_manager_reload
    assert_no_automatic_service_start
    case_pass 'a committed service transaction is logically idempotent without another manager reload'
}

case_task5_runtime_reconciliation_contract() {
    local runtime_env

    case_start 'a committed service installation reconciles a changed bounded runtime environment'
    setup_task5_service_fixture
    seed_valid_config
    capture_operator install
    assert_status 0 'initial Task 5 runtime reconciliation installation'

    runtime_env="$TEST_CONFIG_HOME/fluxibri/pi-agent-runtime.env"
    /usr/bin/sed -i 's/^FLUXIBRI_LOCAL_THREADS=.*$/FLUXIBRI_LOCAL_THREADS=7/' \
        "$TEST_CONFIG_HOME/fluxibri/pi-agent.env"
    clear_command_log
    capture_operator install
    assert_status 0 'Task 5 runtime reconciliation installation'
    /usr/bin/grep -Fqx 'FLUXIBRI_LOCAL_THREADS="7"' "$runtime_env" ||
        fail 'repeat install did not reconcile the changed bounded runtime environment'
    assert_no_automatic_service_start
    case_pass 'a committed service installation reconciles a changed bounded runtime environment'
}

case_task5_start_identity_contract() {
    local foreign_fragment="$CASE_ROOT/foreign-local-llama.service"

    case_start 'start refuses a foreign same-name user service before lifecycle mutation'
    setup_task5_service_fixture
    seed_valid_config
    capture_operator install
    assert_status 0 'Task 5 start-identity fixture installation'

    printf '%s\n' "$foreign_fragment" > "$TASK5_MANAGER_FRAGMENT_PATH"
    clear_command_log
    capture_operator start
    [[ $RUN_STATUS -ne 0 ]] ||
        fail 'start accepted a foreign same-name user-service fragment'
    /usr/bin/grep -Fq $'systemctl\t--user\tstart\tfluxibri-local-llama' "$COMMAND_LOG" &&
        fail 'start reached the foreign same-name user-service lifecycle action'
    case_pass 'start refuses a foreign same-name user service before lifecycle mutation'
}

case_task5_effective_hardening_contract() {
    local property
    local marker_root
    local marker_count

    case_start 'effective manager hardening values reject a weakened loaded unit before catalog commit'
    for property in NoNewPrivileges PrivateTmp ProtectSystem ProtectHome; do
        setup_task5_service_fixture
        seed_valid_config
        case "$property" in
            NoNewPrivileges|PrivateTmp)
                printf '%s\t%s\n' "$property" '{"type":"b","data":false}' \
                    > "$TASK5_MANAGER_PROPERTY_OVERRIDES"
                ;;
            ProtectSystem|ProtectHome)
                printf '%s\t%s\n' "$property" '{"type":"s","data":"no"}' \
                    > "$TASK5_MANAGER_PROPERTY_OVERRIDES"
                ;;
        esac
        clear_command_log
        capture_operator install
        [[ $RUN_STATUS -ne 0 ]] ||
            fail "Task 5 installation accepted weakened effective property: $property"
        marker_root="$TEST_STATE_HOME/fluxibri/pi/catalog-pairs"
        marker_count=$(
            /usr/bin/find "$marker_root" -type f -name committed.json -print 2>/dev/null |
                /usr/bin/awk 'END { print NR }'
        )
        [[ $marker_count == 0 ]] ||
            fail "weakened effective property committed a catalog pair: $property"
        assert_no_automatic_service_start
    done
    case_pass 'effective manager hardening values reject a weakened loaded unit before catalog commit'
}

case_task5_effective_manager_cardinality_contract() {
    local scenario
    local expected_runtime_env
    local expected_data_root
    local expected_state_root
    local expected_cache_root
    local expected_launcher
    local marker_root
    local marker_count

    case_start 'effective manager contract rejects extra argv, environment files, and sandbox paths'
    for scenario in exec environment read-only read-write syscall-filter; do
        setup_task5_service_fixture
        seed_valid_config
        expected_runtime_env="$TEST_CONFIG_HOME/fluxibri/pi-agent-runtime.env"
        expected_data_root="$TEST_DATA_HOME/fluxibri/pi"
        expected_state_root="$TEST_STATE_HOME/fluxibri/pi"
        expected_cache_root="$TEST_CACHE_HOME/fluxibri/pi"
        expected_launcher="$TEST_HOME/.local/bin/fluxibri-local-llama"
        case "$scenario" in
            exec)
                /usr/bin/jq -nc --arg launcher "$expected_launcher" '
                    {
                        type:"a(sasbttttuii)",
                        data:[[
                            "/usr/bin/env",
                            ["/usr/bin/env","-i","PATH=/usr/bin:/bin","LC_ALL=C","--",$launcher,"unexpected-argv"],
                            false,0,0,0,0,0,0,0
                        ]]
                    }
                ' | /usr/bin/awk -v property=ExecStart '{print property "\t" $0}' \
                    > "$TASK5_MANAGER_PROPERTY_OVERRIDES"
                ;;
            environment)
                /usr/bin/jq -nc --arg expected "$expected_runtime_env" --arg foreign "$CASE_ROOT/foreign.env" \
                    '{type:"a(sb)",data:[[$expected,false],[$foreign,false]]}' |
                    /usr/bin/awk -v property=EnvironmentFiles '{print property "\t" $0}' \
                    > "$TASK5_MANAGER_PROPERTY_OVERRIDES"
                ;;
            read-only)
                /usr/bin/jq -nc \
                    --arg runtime_env "$expected_runtime_env" \
                    --arg data_root "$expected_data_root" \
                    --arg state_root "$expected_state_root" \
                    --arg foreign "$CASE_ROOT/foreign-read-only" \
                    '{type:"as",data:[$runtime_env,$data_root,$state_root,$foreign]}' |
                    /usr/bin/awk -v property=ReadOnlyPaths '{print property "\t" $0}' \
                    > "$TASK5_MANAGER_PROPERTY_OVERRIDES"
                ;;
            read-write)
                /usr/bin/jq -nc --arg cache_root "$expected_cache_root" --arg foreign "$CASE_ROOT/foreign-write" \
                    '{type:"as",data:[$cache_root,$foreign]}' |
                    /usr/bin/awk -v property=ReadWritePaths '{print property "\t" $0}' \
                    > "$TASK5_MANAGER_PROPERTY_OVERRIDES"
                ;;
            syscall-filter)
                printf '%s\t%s\n' SystemCallFilter \
                    '{"type":"(bas)","data":[false,["chroot","fsconfig","fsmount","fsopen","fspick","mount","mount_setattr","move_mount","open_tree_attr","pivot_root","umount","umount2","unexpected-syscall"]]}' \
                    > "$TASK5_MANAGER_PROPERTY_OVERRIDES"
                ;;
        esac
        clear_command_log
        capture_operator install
        [[ $RUN_STATUS -ne 0 ]] ||
            fail "Task 5 installation accepted an expanded effective manager contract: $scenario"
        marker_root="$TEST_STATE_HOME/fluxibri/pi/catalog-pairs"
        marker_count=$(
            /usr/bin/find "$marker_root" -type f -name committed.json -print 2>/dev/null |
                /usr/bin/awk 'END { print NR }'
        )
        [[ $marker_count == 0 ]] ||
            fail "expanded effective manager contract committed a catalog pair: $scenario"
        assert_no_automatic_service_start
    done
    case_pass 'effective manager contract rejects extra argv, environment files, and sandbox paths'
}

case_task5_catalog_pair_failure_recovery_contract() {
    local marker_root
    local prepared_directory
    local journal
    local snapshot
    local marker_count
    local prepared_count

    case_start 'a daemon-reload failure leaves only a sealed prepared catalog pair that a retry can commit'
    setup_task5_service_fixture
    seed_valid_config
    marker_root="$TEST_STATE_HOME/fluxibri/pi/catalog-pairs"
    printf 'daemon-reload\n' > "$TASK5_MANAGER_FAILURE_MODE"
    clear_command_log
    capture_operator install
    [[ $RUN_STATUS -ne 0 ]] ||
        fail 'Task 5 installation unexpectedly committed after an injected daemon-reload failure'
    marker_count=$(
        /usr/bin/find "$marker_root" -type f -name committed.json -print 2>/dev/null |
            /usr/bin/awk 'END { print NR }'
    )
    [[ $marker_count == 0 ]] || {
        printf 'daemon-reload fixture output:\n%s\nmarker count: %s\n' "$RUN_COMBINED" "$marker_count" >&2
        /usr/bin/find "$marker_root" -type f -name committed.json -print >&2 || true
        fail 'daemon-reload failure published a catalog-pair committed marker'
    }
    prepared_count=$(
        /usr/bin/find "$marker_root" -type d -name prepared -print 2>/dev/null |
            /usr/bin/awk 'END { print NR }'
    )
    [[ $prepared_count == 1 ]] ||
        fail 'daemon-reload failure did not retain exactly one recoverable prepared catalog pair'
    prepared_directory=$(
        /usr/bin/find "$marker_root" -type d -name prepared -print 2>/dev/null |
            LC_ALL=C /usr/bin/sort
    )
    journal="${prepared_directory}/journal.json"
    snapshot="${prepared_directory}/source/models.json"
    [[ $(/usr/bin/stat -c '%a' "$prepared_directory") == 700 && \
       $(/usr/bin/stat -c '%a' "$journal") == 600 && \
       $(/usr/bin/stat -c '%a' "$snapshot") == 600 ]] ||
        fail 'daemon-reload failure retained an unsafe catalog-pair preparation'
    /usr/bin/jq -e '
        .schemaVersion == 1 and
        .managedBy == "fluxibri-local-pi" and
        .purpose == "prepared-local-safe-model-catalog-pair"
    ' "$journal" >/dev/null ||
        fail 'daemon-reload failure retained an invalid catalog-pair preparation journal'
    assert_no_automatic_service_start

    printf 'none\n' > "$TASK5_MANAGER_FAILURE_MODE"
    clear_command_log
    capture_operator install
    assert_status 0 'Task 5 retry after daemon-reload failure'
    marker_count=$(
        /usr/bin/find "$marker_root" -type f -name committed.json -print 2>/dev/null |
            /usr/bin/awk 'END { print NR }'
    )
    [[ $marker_count == 1 ]] ||
        fail 'Task 5 retry did not publish exactly one catalog-pair committed marker'
    [[ ! -e $prepared_directory && ! -L $prepared_directory ]] ||
        fail 'Task 5 retry retained the completed prepared catalog pair'
    /usr/bin/grep -Fxq $'systemctl\t--user\tdaemon-reload' "$COMMAND_LOG" ||
        fail 'Task 5 retry did not reload the user manager'
    assert_no_automatic_service_start
    case_pass 'a daemon-reload failure leaves only a sealed prepared catalog pair that a retry can commit'
}

case_task5_catalog_pair_marker_race_contract() {
    local local_catalog
    local safe_catalog
    local pair_id
    local committed_marker
    local foreign_marker="$CASE_ROOT/foreign-committed-marker.json"
    local prepared_count
    local staging_count

    case_start 'an early concurrent catalog-pair marker is preserved before prepared publication'
    setup_task5_service_fixture
    seed_valid_config
    local_catalog="$TEST_HOME/.pi/agent/models.json"
    safe_catalog="$TEST_DATA_HOME/fluxibri/pi/safe-agent/models.json"
    pair_id=$(
        printf '%s\0' \
            'fluxibri-local-pi/catalog-pair/v1' "$local_catalog" "$safe_catalog" |
            /usr/bin/sha256sum | /usr/bin/awk '{ print $1 }'
    )
    committed_marker="$TEST_STATE_HOME/fluxibri/pi/catalog-pairs/${pair_id}/committed.json"
    printf '{"owner":"concurrent-sentinel"}\n' > "$foreign_marker"
    /usr/bin/chmod 0600 "$foreign_marker"
    RACE_INVENTORY_TARGET=$committed_marker
    RACE_INVENTORY_SOURCE=$foreign_marker
    clear_command_log
    capture_operator install
    [[ $RUN_STATUS -ne 0 ]] ||
        fail 'Task 5 installation accepted a concurrently published catalog-pair marker'
    assert_contains "$RUN_COMBINED" \
        'catalog-pair committed marker appeared while preparing' \
        'early concurrent marker rejection'
    /usr/bin/cmp -s "$foreign_marker" "$committed_marker" ||
        fail 'Task 5 installation replaced a concurrently published catalog-pair marker'
    [[ $(/usr/bin/stat -c '%a' "$committed_marker") == 600 ]] ||
        fail 'concurrently published catalog-pair marker mode changed during rejection'
    prepared_count=$(
        /usr/bin/find "${committed_marker%/committed.json}" -type d -name prepared -print |
            /usr/bin/awk 'END { print NR }'
    )
    [[ $prepared_count == 0 ]] ||
        fail 'early marker race published a final catalog-pair prepared directory'
    staging_count=$(
        /usr/bin/find "${committed_marker%/committed.json}" -type d -name '.prepared-stage.*' -print |
            /usr/bin/awk 'END { print NR }'
    )
    [[ $staging_count == 0 ]] ||
        fail 'early marker race left an uncommitted catalog-pair staging directory'
    assert_no_task5_manager_reload
    assert_no_automatic_service_start
    case_pass 'an early concurrent catalog-pair marker is preserved before prepared publication'
}

write_task5_recoverable_prepared_pair() {
    local marker=$1
    local local_catalog=$2
    local safe_catalog=$3
    local pair_directory
    local prepared_directory
    local source_sha
    local pair_id
    local local_ledger
    local safe_ledger

    pair_directory=${marker%/committed.json}
    prepared_directory="${pair_directory}/prepared"
    source_sha=$(/usr/bin/jq -er '.source.contentSha256' "$marker")
    pair_id=$(/usr/bin/jq -er '.pairId' "$marker")
    local_ledger=$(owner_ledger_for "$local_catalog")
    safe_ledger=$(owner_ledger_for "$safe_catalog")
    /usr/bin/mkdir -p "${prepared_directory}/source"
    /usr/bin/chmod 0700 "$prepared_directory" "${prepared_directory}/source"
    /usr/bin/cp "$REPO_ROOT/integrations/pi/models.json" \
        "${prepared_directory}/source/models.json"
    /usr/bin/chmod 0600 "${prepared_directory}/source/models.json"
    /usr/bin/jq -n \
        --arg pair_id "$pair_id" \
        --arg source_sha "$source_sha" \
        --arg local_target "$local_catalog" \
        --arg safe_target "$safe_catalog" \
        --arg local_ledger "$local_ledger" \
        --arg safe_ledger "$safe_ledger" '
        {
            schemaVersion: 1,
            managedBy: "fluxibri-local-pi",
            purpose: "prepared-local-safe-model-catalog-pair",
            pairId: $pair_id,
            source: {
                id: "integrations/pi/models.json",
                contentSha256: $source_sha,
                snapshot: "source/models.json"
            },
            members: [
                {
                    role: "local-model-catalog",
                    target: $local_target,
                    ledger: $local_ledger,
                    expected: {contentSha256: $source_sha, mode: "0644"}
                },
                {
                    role: "safe-model-catalog",
                    target: $safe_target,
                    ledger: $safe_ledger,
                    expected: {contentSha256: $source_sha, mode: "0644"}
                }
            ]
        }
    ' > "${prepared_directory}/journal.json"
    /usr/bin/chmod 0600 "${prepared_directory}/journal.json"
}

case_task5_committed_pair_cleanup_recovery_contract() {
    local marker_root
    local marker
    local local_catalog
    local safe_catalog
    local prepared_directory

    case_start 'a valid committed pair recovers an interrupted prepared-directory cleanup without reload'
    setup_task5_service_fixture
    seed_valid_config
    capture_operator install
    assert_status 0 'initial Task 5 cleanup-recovery installation'

    marker_root="$TEST_STATE_HOME/fluxibri/pi/catalog-pairs"
    marker=$(/usr/bin/find "$marker_root" -type f -name committed.json -print -quit)
    [[ -n $marker ]] || fail 'cleanup-recovery fixture has no committed catalog marker'
    local_catalog="$TEST_HOME/.pi/agent/models.json"
    safe_catalog="$TEST_DATA_HOME/fluxibri/pi/safe-agent/models.json"
    write_task5_recoverable_prepared_pair "$marker" "$local_catalog" "$safe_catalog"
    prepared_directory="${marker%/committed.json}/prepared"

    clear_command_log
    capture_operator install
    assert_status 0 'Task 5 recovery from a completed prepared directory'
    [[ ! -e $prepared_directory && ! -L $prepared_directory ]] ||
        fail 'retry retained a valid completed catalog-pair prepared directory'
    assert_no_task5_manager_reload
    assert_no_automatic_service_start
    case_pass 'a valid committed pair recovers an interrupted prepared-directory cleanup without reload'
}

case_task5_catalog_pair_ledger_privacy_contract() {
    local local_catalog
    local local_ledger

    case_start 'catalog-pair commit validation rejects an ownership ledger whose private mode changed'
    setup_task5_service_fixture
    seed_valid_config
    capture_operator install
    assert_status 0 'Task 5 catalog-pair ledger privacy fixture installation'

    local_catalog="$TEST_HOME/.pi/agent/models.json"
    local_ledger=$(owner_ledger_for "$local_catalog")
    /usr/bin/chmod 0644 "$local_ledger"
    clear_command_log
    capture_operator install
    [[ $RUN_STATUS -ne 0 ]] ||
        fail 'install accepted a catalog-pair ownership ledger whose mode is no longer private'
    assert_no_task5_manager_reload
    case_pass 'catalog-pair commit validation rejects an ownership ledger whose private mode changed'
}

case_task5_enable_provenance_contract() {
    local enable_link_root
    local enable_link
    local service_target
    local service_sha
    local provenance_root
    local provenance
    local recorded_target
    local before_provenance="$TEST_TMP/task5-enable-provenance-before"
    local -a provenances=()

    case_start 'install --enable records only Fluxibri-created user-service enablement without starting the service'
    setup_task5_service_fixture
    enable_link_root="$TEST_CONFIG_HOME/systemd/user/default.target.wants"
    TASK5_MANAGER_ENABLE_LINK_ROOT=$enable_link_root
    /usr/bin/mkdir -p "$enable_link_root"
    seed_valid_config

    clear_command_log
    capture_operator install --enable
    assert_status 0 'Task 5 install --enable'

    service_target="$TEST_CONFIG_HOME/systemd/user/fluxibri-local-llama.service"
    service_sha=$(/usr/bin/sha256sum "$service_target")
    service_sha=${service_sha%% *}
    enable_link="${enable_link_root}/fluxibri-local-llama.service"
    [[ -L $enable_link && $(/usr/bin/realpath -e -- "$enable_link") == "$service_target" ]] ||
        fail 'install --enable did not create the expected user-service enable link'
    recorded_target=$(/usr/bin/readlink -- "$enable_link")
    provenance_root="$TEST_STATE_HOME/fluxibri/pi/enable-provenance"
    mapfile -t provenances < <(/usr/bin/find "$provenance_root" -type f -name committed.json -print | LC_ALL=C /usr/bin/sort)
    [[ ${#provenances[@]} -eq 1 ]] ||
        fail 'install --enable did not create exactly one immutable enablement provenance record'
    provenance=${provenances[0]}
    [[ $(/usr/bin/stat -c '%a' "$provenance") == 600 ]] ||
        fail 'enablement provenance record is not private'
    /usr/bin/jq -e \
        --arg unit_name fluxibri-local-llama.service \
        --arg unit_path "$service_target" \
        --arg unit_sha "$service_sha" \
        --arg link_path "$enable_link" \
        --arg link_target "$recorded_target" \
        '
        (keys == ["after", "before", "createdLinks", "managedBy", "purpose", "schemaVersion", "unit"]) and
        .schemaVersion == 1 and
        .managedBy == "fluxibri-local-pi" and
        .purpose == "user-service-enable-provenance" and
        .unit == {name: $unit_name, path: $unit_path, contentSha256: $unit_sha} and
        .before == {unitFileState: "disabled", links: []} and
        .after == {unitFileState: "enabled", links: [{path: $link_path, target: $link_target}]} and
        .createdLinks == .after.links
        ' "$provenance" >/dev/null ||
        fail 'enablement provenance does not bind the initial state and exact created link'
    /usr/bin/cp "$provenance" "$before_provenance"
    [[ $(/usr/bin/awk -F '\t' '$1 == "systemctl" && $2 == "--user" && $3 == "enable" && $4 == "fluxibri-local-llama.service" { count++ } END { print count + 0 }' "$COMMAND_LOG") == 1 ]] ||
        fail 'install --enable did not execute exactly one explicit systemctl --user enable action'
    assert_no_automatic_service_start

    clear_command_log
    capture_operator install --enable
    assert_status 0 'repeat Task 5 install --enable'
    /usr/bin/cmp -s "$before_provenance" "$provenance" ||
        fail 'repeat install --enable rewrote immutable enablement provenance'
    [[ $(/usr/bin/awk -F '\t' '$1 == "systemctl" && $2 == "--user" && $3 == "enable" { count++ } END { print count + 0 }' "$COMMAND_LOG") == 0 ]] ||
        fail 'repeat install --enable replayed an already-proven enable mutation'
    assert_no_automatic_service_start
    case_pass 'install --enable records only Fluxibri-created user-service enablement without starting the service'
}

case_task5_malformed_enable_preparation_contract() {
    local service_target
    local provenance_root
    local provenance_identity
    local prepared

    case_start 'a malformed enablement preparation fails closed before a user-service enable mutation'
    setup_task5_service_fixture
    TASK5_MANAGER_ENABLE_LINK_ROOT="$TEST_CONFIG_HOME/systemd/user/default.target.wants"
    /usr/bin/mkdir -p "$TASK5_MANAGER_ENABLE_LINK_ROOT"
    seed_valid_config
    capture_operator install
    assert_status 0 'Task 5 malformed-enablement preparation fixture installation'

    service_target="$TEST_CONFIG_HOME/systemd/user/fluxibri-local-llama.service"
    provenance_identity=$(printf '%s' \
        "fluxibri-local-pi/user-service-enable/v1:${service_target}" | \
        /usr/bin/sha256sum | /usr/bin/awk '{print $1}')
    provenance_root="$TEST_STATE_HOME/fluxibri/pi/enable-provenance/${provenance_identity}"
    prepared="$provenance_root/prepared.json"
    /usr/bin/mkdir -p "$provenance_root"
    /usr/bin/chmod 0700 "$TEST_STATE_HOME/fluxibri/pi/enable-provenance" "$provenance_root"
    /usr/bin/jq -n \
        --arg unit_name fluxibri-local-llama.service \
        --arg unit_path "$service_target" \
        --arg bad_unit_sha "$(printf '%064d' 1)" '
        {
            schemaVersion: 1,
            managedBy: "fluxibri-local-pi",
            purpose: "prepared-user-service-enable-provenance",
            unit: {name: $unit_name, path: $unit_path, contentSha256: $bad_unit_sha},
            before: {unitFileState: "disabled", links: []}
        }
    ' > "$prepared"
    /usr/bin/chmod 0600 "$prepared"

    clear_command_log
    capture_operator install --enable
    [[ $RUN_STATUS -ne 0 ]] ||
        fail 'install --enable accepted a malformed enablement preparation'
    [[ -f $prepared && ! -L $prepared ]] ||
        fail 'install --enable removed malformed enablement provenance instead of failing closed'
    /usr/bin/grep -Fq $'systemctl\t--user\tenable\tfluxibri-local-llama.service' "$COMMAND_LOG" &&
        fail 'install --enable enabled a service after a malformed preparation'
    assert_no_automatic_service_start
    case_pass 'a malformed enablement preparation fails closed before a user-service enable mutation'
}

case_task5_enable_rollback_contract() {
    local enable_link_root
    local enable_link
    local provenance_root

    case_start 'rollback --apply removes only the exact Fluxibri-created user-service enable link'
    setup_task5_service_fixture
    enable_link_root="$TEST_CONFIG_HOME/systemd/user/default.target.wants"
    TASK5_MANAGER_ENABLE_LINK_ROOT=$enable_link_root
    /usr/bin/mkdir -p "$enable_link_root"
    seed_valid_config
    capture_operator install --enable
    assert_status 0 'Task 5 enablement rollback fixture installation'

    enable_link="${enable_link_root}/fluxibri-local-llama.service"
    provenance_root="$TEST_STATE_HOME/fluxibri/pi/enable-provenance"
    [[ -L $enable_link ]] || fail 'enablement rollback fixture has no Fluxibri-created enable link'
    clear_command_log
    capture_operator rollback --apply
    assert_status 0 'Task 5 enablement rollback'
    [[ ! -e $enable_link && ! -L $enable_link ]] ||
        fail 'rollback --apply retained the exact Fluxibri-created enable link'
    [[ -d $provenance_root && ! -L $provenance_root ]] ||
        fail 'rollback --apply removed the enablement provenance parent instead of only its completed record'
    if /usr/bin/find "$provenance_root" -type f -name committed.json -print -quit | /usr/bin/grep -q .; then
        fail 'rollback --apply retained completed enablement provenance after its recorded link was removed'
    fi
    /usr/bin/awk -F '\t' '
        $1 == "systemctl" {
            for (field = 2; field <= NF; field++) {
                if ($field == "disable" || $field == "--now" ||
                    $field == "start" || $field == "stop" || $field == "restart" ||
                    $field == "try-restart" || $field == "reenable") exit 1
            }
        }
        $1 == "loginctl" { exit 1 }
    ' "$COMMAND_LOG" ||
        fail 'rollback --apply used a broad systemd lifecycle or linger mutation instead of removing recorded links'
    case_pass 'rollback --apply removes only the exact Fluxibri-created user-service enable link'
}

case_task5_preexisting_enablement_contract() {
    local enable_link_root
    local enable_link
    local service_target
    local provenance_root
    local -a provenances=()

    case_start 'preexisting user-service enablement remains outside Fluxibri rollback ownership'
    setup_task5_service_fixture
    enable_link_root="$TEST_CONFIG_HOME/systemd/user/default.target.wants"
    TASK5_MANAGER_ENABLE_LINK_ROOT=$enable_link_root
    service_target="$TEST_CONFIG_HOME/systemd/user/fluxibri-local-llama.service"
    enable_link="${enable_link_root}/fluxibri-local-llama.service"
    /usr/bin/mkdir -p "$enable_link_root"
    /usr/bin/ln -s "$service_target" "$enable_link"
    printf 'enabled\n' > "$TASK5_MANAGER_ENABLED_STATE"
    seed_valid_config

    clear_command_log
    capture_operator install --enable
    assert_status 0 'Task 5 preexisting enablement installation'
    [[ -L $enable_link && $(/usr/bin/realpath -e -- "$enable_link") == "$service_target" ]] ||
        fail 'install --enable altered a preexisting user-service enable link'
    [[ $(/usr/bin/awk -F '\t' '$1 == "systemctl" && $2 == "--user" && $3 == "enable" { count++ } END { print count + 0 }' "$COMMAND_LOG") == 0 ]] ||
        fail 'install --enable replayed a preexisting user-service activation'
    provenance_root="$TEST_STATE_HOME/fluxibri/pi/enable-provenance"
    mapfile -t provenances < <(/usr/bin/find "$provenance_root" -type f -name committed.json -print | LC_ALL=C /usr/bin/sort)
    [[ ${#provenances[@]} -eq 1 ]] || fail 'preexisting enablement did not retain one provenance record'
    /usr/bin/jq -e '
        .before == .after and .before.unitFileState == "enabled" and
        (.before.links | length) == 1 and .createdLinks == []
    ' "${provenances[0]}" >/dev/null ||
        fail 'preexisting enablement provenance incorrectly claimed Fluxibri ownership'

    clear_command_log
    capture_operator rollback --apply
    assert_status 0 'Task 5 preexisting enablement rollback'
    [[ -L $enable_link && $(/usr/bin/realpath -e -- "$enable_link") == "$service_target" ]] ||
        fail 'rollback --apply removed a preexisting user-service enable link'
    /usr/bin/awk -F '\t' '$1 == "systemctl" && $2 == "--user" && ($3 == "stop" || $3 == "disable") { exit 1 }' "$COMMAND_LOG" ||
        fail 'rollback --apply changed a preexisting user-service lifecycle state'
    case_pass 'preexisting user-service enablement remains outside Fluxibri rollback ownership'
}

case_task5_unowned_enablement_state_contract() {
    local service_target
    local provenance_identity
    local provenance_root

    case_start 'install --enable rejects an unowned non-enabled user-service state before mutation'
    setup_task5_service_fixture
    TASK5_MANAGER_ENABLE_LINK_ROOT="$TEST_CONFIG_HOME/systemd/user/default.target.wants"
    /usr/bin/mkdir -p "$TASK5_MANAGER_ENABLE_LINK_ROOT"
    printf 'masked\n' > "$TASK5_MANAGER_ENABLED_STATE"
    seed_valid_config
    capture_operator install
    assert_status 0 'Task 5 unowned-enablement state fixture installation'

    service_target="$TEST_CONFIG_HOME/systemd/user/fluxibri-local-llama.service"
    provenance_identity=$(printf '%s' \
        "fluxibri-local-pi/user-service-enable/v1:${service_target}" | \
        /usr/bin/sha256sum | /usr/bin/awk '{print $1}')
    provenance_root="$TEST_STATE_HOME/fluxibri/pi/enable-provenance/${provenance_identity}"
    clear_command_log
    capture_operator install --enable
    [[ $RUN_STATUS -ne 0 ]] ||
        fail 'install --enable accepted an unowned non-enabled user-service state'
    [[ ! -e "$provenance_root/prepared.json" && ! -L "$provenance_root/prepared.json" && \
       ! -e "$provenance_root/committed.json" && ! -L "$provenance_root/committed.json" ]] ||
        fail 'install --enable wrote enablement provenance for an unowned non-enabled state'
    /usr/bin/grep -Fq $'systemctl\t--user\tenable\tfluxibri-local-llama.service' "$COMMAND_LOG" &&
        fail 'install --enable mutated an unowned non-enabled user-service state'
    assert_no_automatic_service_start
    case_pass 'install --enable rejects an unowned non-enabled user-service state before mutation'
}

case_task5_disabled_links_enablement_contract() {
    local enable_link_root
    local enable_link
    local service_target

    case_start 'install --enable rejects disabled state that already contains a user-service enable link'
    setup_task5_service_fixture
    enable_link_root="$TEST_CONFIG_HOME/systemd/user/default.target.wants"
    TASK5_MANAGER_ENABLE_LINK_ROOT=$enable_link_root
    /usr/bin/mkdir -p "$enable_link_root"
    seed_valid_config
    capture_operator install
    assert_status 0 'Task 5 disabled-link fixture installation'

    service_target="$TEST_CONFIG_HOME/systemd/user/fluxibri-local-llama.service"
    enable_link="${enable_link_root}/fluxibri-local-llama.service"
    /usr/bin/ln -s "$service_target" "$enable_link"
    printf 'disabled\n' > "$TASK5_MANAGER_ENABLED_STATE"
    clear_command_log
    capture_operator install --enable
    [[ $RUN_STATUS -ne 0 ]] ||
        fail 'install --enable accepted disabled state with an unowned enable link'
    /usr/bin/grep -Fq $'systemctl\t--user\tenable\tfluxibri-local-llama.service' "$COMMAND_LOG" &&
        fail 'install --enable mutated disabled state with a preexisting enable link'
    case_pass 'install --enable rejects disabled state that already contains a user-service enable link'
}

case_task5_make_delegation_contract() {
    local output
    local status
    local expected

    case_start 'Make exposes exact local Pi operator delegations without hidden flags'
    set +e
    output=$(make -C "$REPO_ROOT" -n \
        local-pi-preflight local-pi-install local-pi-start local-pi-stop \
        local-pi-status local-pi-benchmark local-pi-test local-pi-check 2>&1)
    status=$?
    set -e
    if [[ $status -ne 0 ]]; then
        printf '%s\n' "$output" >&2
        fail 'local Pi Make targets are not all declared'
    fi

    for expected in \
        'bash scripts/ops/local-pi.sh preflight' \
        'bash scripts/ops/local-pi.sh install' \
        'bash scripts/ops/local-pi.sh start' \
        'bash scripts/ops/local-pi.sh stop' \
        'bash scripts/ops/local-pi.sh status' \
        'bash scripts/ops/local-pi.sh benchmark' \
        'bash scripts/ops/local-pi.sh test' \
        'bash -n scripts/ops/local-pi.sh' \
        'bash -n integrations/pi/bin/fluxibri-local-llama' \
        'bash -n integrations/pi/bin/pi-local' \
        'bash -n integrations/pi/bin/pi-safe' \
        'bash tests/ops/test-local-pi-assets.sh' \
        'bash scripts/checks/check-local-pi-assets.sh' \
        'bash tests/ops/test-local-pi.sh'; do
        [[ $output == *"$expected"* ]] || fail "local Pi Make delegation is missing: $expected"
    done
    if [[ $output == *'--enable'* || $output == *'--now'* ]]; then
        fail 'local Pi Make delegation appended a hidden lifecycle flag'
    fi
    case_pass 'Make exposes exact local Pi operator delegations without hidden flags'
}

case_task5_service_installation_contract() {
    local service_template="$REPO_ROOT/infra/systemd/fluxibri-local-llama.service.in"
    local service_target
    local runtime_env
    local local_catalog
    local safe_catalog
    local marker_root
    local expected_runtime_keys
    local launcher
    local cache_root
    local -a markers=()

    case_start 'service installation publishes a verified unit, runtime environment, and catalog pair'
    [[ -f $service_template && ! -L $service_template ]] || \
        fail 'local Pi systemd service template is missing'
    assert_exact_template_contract "$service_template"

    setup_task5_service_fixture
    seed_valid_config
    capture_operator install
    assert_status 0 'Task 5 service installation'

    service_target="$TEST_CONFIG_HOME/systemd/user/fluxibri-local-llama.service"
    runtime_env="$TEST_CONFIG_HOME/fluxibri/pi-agent-runtime.env"
    local_catalog="$TEST_HOME/.pi/agent/models.json"
    safe_catalog="$TEST_DATA_HOME/fluxibri/pi/safe-agent/models.json"
    cache_root="$TEST_CACHE_HOME/fluxibri/pi"
    [[ -f $service_target && ! -L $service_target && $(/usr/bin/stat -c '%a' "$service_target") == 644 ]] ||
        fail 'install did not publish a regular 0644 local llama.cpp user service'
    [[ -f $local_catalog && ! -L $local_catalog && $(/usr/bin/stat -c '%a' "$local_catalog") == 644 ]] ||
        fail 'install did not publish a regular 0644 local model catalog member'
    [[ -f $safe_catalog && ! -L $safe_catalog && $(/usr/bin/stat -c '%a' "$safe_catalog") == 644 ]] ||
        fail 'install did not publish a regular 0644 safe model catalog member'
    [[ -d $cache_root && ! -L $cache_root && $(/usr/bin/stat -c '%a' "$cache_root") == 700 ]] ||
        fail 'install did not create a private cache root required by the service launcher'
    /usr/bin/cmp -s "$REPO_ROOT/integrations/pi/models.json" "$local_catalog" ||
        fail 'local catalog differs from the tracked model catalog'
    /usr/bin/cmp -s "$REPO_ROOT/integrations/pi/models.json" "$safe_catalog" ||
        fail 'safe catalog differs from the tracked model catalog'

    expected_runtime_keys=$(printf '%s\n' \
        FLUXIBRI_LOCAL_BATCH_SIZE FLUXIBRI_LOCAL_CACHE_ROOT \
        FLUXIBRI_LOCAL_CONTEXT_SIZE FLUXIBRI_LOCAL_DATA_ROOT \
        FLUXIBRI_LOCAL_DEVICE FLUXIBRI_LOCAL_FLASH_ATTN \
        FLUXIBRI_LOCAL_GPU_LAYERS FLUXIBRI_LOCAL_K_CACHE \
        FLUXIBRI_LOCAL_LLAMA_HOST FLUXIBRI_LOCAL_LLAMA_PORT \
        FLUXIBRI_LOCAL_MODEL_FILE FLUXIBRI_LOCAL_PARALLEL \
        FLUXIBRI_LOCAL_SLEEP_IDLE_SECONDS \
        FLUXIBRI_LOCAL_STATE_ROOT FLUXIBRI_LOCAL_THREADS \
        FLUXIBRI_LOCAL_UBATCH_SIZE FLUXIBRI_LOCAL_V_CACHE)
    assert_task5_runtime_env_contract "$runtime_env" "$expected_runtime_keys"

    for launcher in fluxibri-local-llama pi-local pi-safe; do
        [[ -f "$TEST_HOME/.local/bin/$launcher" && ! -L "$TEST_HOME/.local/bin/$launcher" && \
           -x "$TEST_HOME/.local/bin/$launcher" ]] ||
            fail "install did not publish executable launcher: $launcher"
    done
    marker_root="$TEST_STATE_HOME/fluxibri/pi/catalog-pairs"
    mapfile -t markers < <(/usr/bin/find "$marker_root" -type f -name committed.json -print 2>/dev/null | LC_ALL=C /usr/bin/sort)
    [[ ${#markers[@]} -eq 1 ]] || fail 'catalog pair does not have exactly one committed marker'
    [[ $(/usr/bin/stat -c '%a' "${markers[0]}") == 600 ]] ||
        fail 'catalog pair committed marker is not private'
    [[ ! -e "${markers[0]%committed.json}prepared" ]] ||
        fail 'successful catalog pair install retained a prepared journal'
    for launcher in "$service_target" "$runtime_env" "$local_catalog" "$safe_catalog"; do
        [[ -f $(owner_ledger_for "$launcher") ]] ||
            fail "service installation did not publish owner evidence: $launcher"
    done

    /usr/bin/grep -Fxq $'systemctl\t--user\tdaemon-reload' "$COMMAND_LOG" ||
        fail 'service installation did not reload the user manager exactly through systemctl --user daemon-reload'
    assert_no_automatic_service_start
    case_pass 'service installation publishes a verified unit, runtime environment, and catalog pair'
}
