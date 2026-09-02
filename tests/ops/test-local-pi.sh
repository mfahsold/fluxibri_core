#!/usr/bin/env bash
set -euo pipefail

IFS=$'\n\t'

REPO_ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
OPERATOR="$REPO_ROOT/scripts/ops/local-pi.sh"

fail() {
    printf 'FAIL: %s\n' "$*" >&2
    exit 1
}

if [[ $# -gt 1 ]]; then
    printf 'Usage: %s [all|router|safe|service|build|supply-chain|runtime]\n' "${0##*/}" >&2
    exit 2
fi
TEST_SUITE=${1:-all}
case "$TEST_SUITE" in
    all|router|safe|service|build|supply-chain|runtime) ;;
    *)
        printf 'Usage: %s [all|router|safe|service|build|supply-chain|runtime]\n' "${0##*/}" >&2
        exit 2
        ;;
esac

case_start() {
    printf 'CASE: %s\n' "$1"
}

case_pass() {
    printf 'PASS: %s\n' "$1"
}

assert_contains() {
    local haystack=$1
    local needle=$2
    local label=$3

    [[ "$haystack" == *"$needle"* ]] || {
        printf '%s\n' "$haystack" >&2
        fail "$label: missing output: $needle"
    }
}

assert_status() {
    local expected=$1
    local label=$2

    if [[ $RUN_STATUS -ne $expected ]]; then
        printf 'stdout:\n%s\nstderr:\n%s\n' "$RUN_STDOUT" "$RUN_STDERR" >&2
        fail "$label: expected exit $expected, got $RUN_STATUS"
    fi
}

owner_ledger_for() {
    local target=$1
    local target_id

    target_id=$(printf '%s' "$target" | /usr/bin/sha256sum)
    target_id=${target_id%% *}
    printf '%s/fluxibri/pi/managed-files/%s.json' "$TEST_STATE_HOME" "$target_id"
}

owner_intent_for() {
    local target=$1
    local target_id

    target_id=$(printf '%s' "$target" | /usr/bin/sha256sum)
    target_id=${target_id%% *}
    printf '%s/fluxibri/pi/managed-origins/%s.json' "$TEST_STATE_HOME" "$target_id"
}

assert_nonzero_not_usage() {
    local label=$1

    if [[ $RUN_STATUS -eq 0 || $RUN_STATUS -eq 2 ]]; then
        printf 'stdout:\n%s\nstderr:\n%s\n' "$RUN_STDOUT" "$RUN_STDERR" >&2
        fail "$label: expected a recognized but unavailable command to fail outside usage exit 2, got $RUN_STATUS"
    fi
}

TEST_TMP=$(mktemp -d)
cleanup_test_tmp() {
    chmod -R u+rwX "$TEST_TMP" 2>/dev/null || true
    rm -rf -- "$TEST_TMP"
}
trap cleanup_test_tmp EXIT

CASE_NUMBER=0
CASE_ROOT=
TEST_HOME=
TEST_CONFIG_HOME=
TEST_DATA_HOME=
TEST_CACHE_HOME=
TEST_STATE_HOME=
TEST_TMPDIR=
FAKE_BIN=
COMMAND_LOG=
SUDO_SENTINEL=
FAKE_CRONTAB=
FAKE_UNIT=
FAKE_DESKTOP=
LEGACY_UNIT_ID=
LEGACY_DESKTOP_ID=
LEGACY_COMMAND=
FAKE_SYSTEMD_ENABLED_STATE=
FAKE_SYSTEMD_ACTIVE_STATE=
FAKE_SYSTEMD_EFFECTIVE_EXECSTART=
FAKE_SYSTEMD_CAT=
FAKE_SYSTEMD_CAT_AFTER=
FAKE_SYSTEMD_CAT_COUNT=
FAKE_SYSTEMCTL_FAILURE_MODE=
FAKE_CRONTAB_MODE=
TASK5_MANAGER_UNIT_PATH=
TASK5_MANAGER_LOAD_STATE=
TASK5_MANAGER_FRAGMENT_PATH=
TASK5_MANAGER_DROPIN_PATHS=
TASK5_MANAGER_FAILURE_MODE=
TASK5_MANAGER_PROPERTY_OVERRIDES=
TASK5_MANAGER_ENABLED_STATE=
TASK5_MANAGER_ENABLE_LINK_ROOT=
UNRELATED_UNIT_ID=
UNRELATED_UNIT_FILE=
CORRUPT_STAGING_MODE=
SOURCE_HASH_OVERRIDE=
SOURCE_MUTATION_TARGET=
RACE_INVENTORY_TARGET=
RACE_INVENTORY_SOURCE=
RACE_OWNER_TARGET=
RACE_OWNER_SOURCE=
RUN_STDOUT_FILE=
RUN_STDERR_FILE=
RUN_STDOUT=
RUN_STDERR=
RUN_COMBINED=
RUN_STATUS=0
SERVICE_SUITE_RUN_COUNT=0
BUILD_GLSLC_ROOT=
BUILD_GLSLC_PATH=
BUILD_GLSLC_MODE=
BUILD_GIT_FAILURE=
BUILD_CMAKE_FAILURE=
BUILD_APT_FAILURE=
BUILD_ARTIFACT_MODE=
BUILD_LOCK_SUBSTITUTE=
BUILD_BROKEN_GLSLC_SENTINEL=
BUILD_BINARY_TEMPLATE=

write_passthrough_wrapper() {
    local command_name=$1
    local real_command=$2
    local wrapper="$FAKE_BIN/$command_name"

    {
        printf '%s\n' '#!/usr/bin/env bash' 'set -euo pipefail'
        printf 'command_name=%q\n' "$command_name"
        printf 'real_command=%q\n' "$real_command"
        cat <<'WRAPPER'
{
    printf '%s' "$command_name"
    for argument in "$@"; do
        printf '\t%s' "$argument"
    done
    printf '\n'
} >> "${FLUXIBRI_TEST_COMMAND_LOG:?}"
inject_competing_inventory() {
    [[ -n ${FLUXIBRI_TEST_RACE_INVENTORY_TARGET:-} ]] || return 0
    [[ -n ${FLUXIBRI_TEST_RACE_INVENTORY_SOURCE:-} ]] || return 0
    [[ ! -e ${FLUXIBRI_TEST_RACE_INVENTORY_TARGET} ]] || return 0
    [[ -d $(/usr/bin/dirname "${FLUXIBRI_TEST_RACE_INVENTORY_TARGET}") ]] || return 0
    /usr/bin/cp \
        "${FLUXIBRI_TEST_RACE_INVENTORY_SOURCE}" \
        "${FLUXIBRI_TEST_RACE_INVENTORY_TARGET}"
}
inject_competing_owner() {
    [[ -n ${FLUXIBRI_TEST_RACE_OWNER_TARGET:-} ]] || return 0
    [[ -n ${FLUXIBRI_TEST_RACE_OWNER_SOURCE:-} ]] || return 0
    [[ ${!#} == "${FLUXIBRI_TEST_RACE_OWNER_TARGET}" ]] || return 0
    [[ ! -e ${FLUXIBRI_TEST_RACE_OWNER_TARGET} ]] || return 0
    [[ -d $(/usr/bin/dirname "${FLUXIBRI_TEST_RACE_OWNER_TARGET}") ]] || return 0
    /usr/bin/cp \
        "${FLUXIBRI_TEST_RACE_OWNER_SOURCE}" \
        "${FLUXIBRI_TEST_RACE_OWNER_TARGET}"
}
inject_competing_owner_update() {
    [[ $command_name == mv ]] || return 0
    [[ -n ${FLUXIBRI_TEST_RACE_OWNER_TARGET:-} ]] || return 0
    [[ -f ${FLUXIBRI_TEST_RACE_OWNER_SOURCE:-} ]] || return 0
    [[ ${!#} == "${FLUXIBRI_TEST_RACE_OWNER_TARGET}" ]] || return 0
    publication_mode=none; [[ -r "${FLUXIBRI_TEST_CORRUPT_STAGING_MODE:?}" && ! -d "${FLUXIBRI_TEST_CORRUPT_STAGING_MODE:?}" ]] && publication_mode=$(<"${FLUXIBRI_TEST_CORRUPT_STAGING_MODE:?}")
    publication_marker=; [[ -r "${FLUXIBRI_TEST_SOURCE_HASH_OVERRIDE:?}" && ! -d "${FLUXIBRI_TEST_SOURCE_HASH_OVERRIDE:?}" ]] && publication_marker=$(<"${FLUXIBRI_TEST_SOURCE_HASH_OVERRIDE:?}")
    [[ $publication_mode == owner-update-before-exchange && \
       $publication_marker != owner-update-raced ]] || return 0
    /usr/bin/cp \
        "${FLUXIBRI_TEST_RACE_OWNER_SOURCE}" \
        "${FLUXIBRI_TEST_RACE_OWNER_TARGET}"
    printf 'owner-update-raced\n' > "${FLUXIBRI_TEST_SOURCE_HASH_OVERRIDE:?}"
}
if [[ $command_name == 'mv' || $command_name == 'ln' ]]; then
    inject_competing_inventory
    inject_competing_owner "$@"
fi
if [[ $command_name == mv ]]; then
    inject_competing_owner_update "$@"
fi
if [[ $command_name == 'mv' || $command_name == 'ln' ]]; then
    publication_mode=none; [[ -r "${FLUXIBRI_TEST_CORRUPT_STAGING_MODE:?}" && ! -d "${FLUXIBRI_TEST_CORRUPT_STAGING_MODE:?}" ]] && publication_mode=$(<"${FLUXIBRI_TEST_CORRUPT_STAGING_MODE:?}")
    publication_target=; [[ -r "${FLUXIBRI_TEST_SOURCE_MUTATION_TARGET:?}" && ! -d "${FLUXIBRI_TEST_SOURCE_MUTATION_TARGET:?}" ]] && publication_target=$(<"${FLUXIBRI_TEST_SOURCE_MUTATION_TARGET:?}")
    publication_marker=; [[ -r "${FLUXIBRI_TEST_SOURCE_HASH_OVERRIDE:?}" && ! -d "${FLUXIBRI_TEST_SOURCE_HASH_OVERRIDE:?}" ]] && publication_marker=$(<"${FLUXIBRI_TEST_SOURCE_HASH_OVERRIDE:?}")
    if [[ $publication_mode == owner-final-fail-once && \
          $publication_marker != owner-final-failed && \
          -n $publication_target && ${!#} == "$publication_target" ]]; then
        printf 'owner-final-failed\n' > "${FLUXIBRI_TEST_SOURCE_HASH_OVERRIDE:?}"
        printf 'injected owner-ledger publication failure\n' >&2
        exit 76
    fi
fi
if [[ $command_name == mv ]]; then
    publication_mode=none; [[ -r "${FLUXIBRI_TEST_CORRUPT_STAGING_MODE:?}" && ! -d "${FLUXIBRI_TEST_CORRUPT_STAGING_MODE:?}" ]] && publication_mode=$(<"${FLUXIBRI_TEST_CORRUPT_STAGING_MODE:?}")
    publication_target=; [[ -r "${FLUXIBRI_TEST_SOURCE_MUTATION_TARGET:?}" && ! -d "${FLUXIBRI_TEST_SOURCE_MUTATION_TARGET:?}" ]] && publication_target=$(<"${FLUXIBRI_TEST_SOURCE_MUTATION_TARGET:?}")
    publication_marker=; [[ -r "${FLUXIBRI_TEST_SOURCE_HASH_OVERRIDE:?}" && ! -d "${FLUXIBRI_TEST_SOURCE_HASH_OVERRIDE:?}" ]] && publication_marker=$(<"${FLUXIBRI_TEST_SOURCE_HASH_OVERRIDE:?}")
    if [[ $publication_mode == target-at-publication && \
          $publication_marker != publication-mutated && \
          -n $publication_target && ${!#} == "$publication_target" ]]; then
        printf 'concurrent-target-payload-b\n' > "$publication_target"
        printf 'publication-mutated\n' > "${FLUXIBRI_TEST_SOURCE_HASH_OVERRIDE:?}"
    fi
fi
if [[ $command_name == chmod ]]; then
    chmod_mode=none; [[ -r "${FLUXIBRI_TEST_CORRUPT_STAGING_MODE:?}" && ! -d "${FLUXIBRI_TEST_CORRUPT_STAGING_MODE:?}" ]] && chmod_mode=$(<"${FLUXIBRI_TEST_CORRUPT_STAGING_MODE:?}")
    chmod_target=${!#}
    if [[ $chmod_mode == chmod-managed && $chmod_target == */.fluxibri-local-pi.* ]]; then
        printf 'injected managed chmod failure\n' >&2
        exit 77
    fi
fi
if [[ $command_name == 'mkdir' || $command_name == 'install' ]]; then
    set +e
    "$real_command" "$@"
    command_status=$?
    set -e
    if [[ $command_status -eq 0 ]]; then
        inject_competing_inventory
    fi
    exit "$command_status"
fi
if [[ $command_name == cp ]]; then
    set +e
    "$real_command" "$@"
    command_status=$?
    set -e
    if [[ $command_status -eq 0 && $# -ge 2 ]]; then
        destination=${!#}
        corrupt_mode=none; [[ -r "${FLUXIBRI_TEST_CORRUPT_STAGING_MODE:?}" && ! -d "${FLUXIBRI_TEST_CORRUPT_STAGING_MODE:?}" ]] && corrupt_mode=$(<"${FLUXIBRI_TEST_CORRUPT_STAGING_MODE:?}")
        if [[ $corrupt_mode == managed && $destination == */.fluxibri-local-pi.* ]]; then
            printf 'injected-staging-corruption\n' >> "$destination"
        elif [[ $corrupt_mode == source && $destination == */.fluxibri-local-pi.* ]]; then
            printf 'injected-source-change\n' >> "$destination"
            changed_sha=$(/usr/bin/sha256sum "$destination")
            source_argument=${@: -2:1}
            printf '%s\n' "${changed_sha%% *}" > "${FLUXIBRI_TEST_SOURCE_HASH_OVERRIDE:?}"
            printf '%s\n' "$source_argument" > "${FLUXIBRI_TEST_SOURCE_MUTATION_TARGET:?}"
        fi
    fi
    exit "$command_status"
fi
exec "$real_command" "$@"
WRAPPER
    } > "$wrapper"
    chmod 0755 "$wrapper"
}

link_controlled_tool() {
    local command_name=$1
    local real_command

    real_command=$(command -v "$command_name" 2>/dev/null || true)
    [[ -n $real_command ]] || return 0
    /usr/bin/ln -s "$real_command" "$FAKE_BIN/$command_name"
}

write_fake_commands() {
    local command_name

    # The operator sees only this explicit tool inventory. In particular,
    # `ninja` is intentionally absent even on hosts that happen to install it.
    for command_name in \
        awk basename bash cat cmake cut date diff dirname env find flock \
        free git head id jq node npm nproc od paste readlink realpath sed \
        sort stat tail tr uname wc xargs iconv; do
        link_controlled_tool "$command_name"
    done

    # Task 10 generic npm fake: handles Pi install without requiring supply fixture.
    # It is overridden by the supply-chain fixture when that suite runs.
    /usr/bin/rm -f "$FAKE_BIN/npm"
    cat > "$FAKE_BIN/npm" <<'NPM_GENERIC'
#!/usr/bin/env bash
set -euo pipefail
{
    printf 'npm'
    for argument in "$@"; do
        printf '\t%s' "$argument"
    done
    printf '\n'
} >> "${FLUXIBRI_TEST_COMMAND_LOG:?}"
if [[ ${1:-} == "view" ]]; then
    lock_file="${FLUXIBRI_TEST_REPO_ROOT:-}/integrations/pi/runtime.lock.json"
    if [[ -n ${FLUXIBRI_TEST_SUPPLY_LOCK_SUBSTITUTE:-} && -f ${FLUXIBRI_TEST_SUPPLY_LOCK_SUBSTITUTE:-} ]]; then
        lock_file="${FLUXIBRI_TEST_SUPPLY_LOCK_SUBSTITUTE}"
    fi
    if [[ -f $lock_file ]]; then
        /usr/bin/jq -r '{version: .pi.selected.version, dist: {integrity: .pi.selected.integrity}, gitHead: .pi.selected.gitHead}' "$lock_file"
        exit 0
    fi
    printf '{"version":"0.84.2","dist":{"integrity":"sha512-l4E+B7hgXKWddRo8bC/eSue2aWZjEgJ9xIpf5p0Og+lq8a2TArCwJ0HCoCPCgaBP/tN4zbYH/wOwvx9pJpeLCA=="},"gitHead":"914cf1472e715297caa30db4b9535d534a9eb718"}\n'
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
    [[ -n $prefix ]] || { printf 'npm install missing --prefix\n' >&2; exit 1; }
    spec=""
    for arg in "$@"; do
        if [[ $arg == @earendil-works/pi-coding-agent@* ]]; then
            spec=$arg
            break
        fi
    done
    [[ -n $spec ]] || { printf 'npm install missing package spec\n' >&2; exit 1; }
    ver=${spec#*@earendil-works/pi-coding-agent@}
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
NPM_GENERIC
    /usr/bin/chmod 0755 "$FAKE_BIN/npm"

    for command_name in chmod cp install ln mkdir mktemp mv rm rmdir tee touch truncate; do
        write_passthrough_wrapper "$command_name" "/usr/bin/$command_name"
    done

    cat > "$FAKE_BIN/systemctl" <<'SYSTEMCTL'
#!/usr/bin/env bash
set -euo pipefail
{
    printf 'systemctl'
    for argument in "$@"; do
        printf '\t%s' "$argument"
    done
    printf '\n'
} >> "${FLUXIBRI_TEST_COMMAND_LOG:?}"

action=
unit=
property=
for argument in "$@"; do
    case "$argument" in
        start|stop|enable|disable|daemon-reload|is-active|is-enabled|list-unit-files|list-units|cat|show|show-environment)
            [[ -n $action ]] || action=$argument
            ;;
        *.service)
            unit=$argument
            ;;
        --property=*)
            property=${argument#--property=}
            ;;
    esac
done

legacy_enabled=disabled; [[ -r "${FLUXIBRI_TEST_SYSTEMD_ENABLED_STATE:?}" && ! -d "${FLUXIBRI_TEST_SYSTEMD_ENABLED_STATE:?}" ]] && legacy_enabled=$(<"${FLUXIBRI_TEST_SYSTEMD_ENABLED_STATE:?}")
legacy_active=inactive; [[ -r "${FLUXIBRI_TEST_SYSTEMD_ACTIVE_STATE:?}" && ! -d "${FLUXIBRI_TEST_SYSTEMD_ACTIVE_STATE:?}" ]] && legacy_active=$(<"${FLUXIBRI_TEST_SYSTEMD_ACTIVE_STATE:?}")
failure_mode=none; [[ -r "${FLUXIBRI_TEST_SYSTEMCTL_FAILURE_MODE:?}" && ! -d "${FLUXIBRI_TEST_SYSTEMCTL_FAILURE_MODE:?}" ]] && failure_mode=$(<"${FLUXIBRI_TEST_SYSTEMCTL_FAILURE_MODE:?}")
task5_unit='fluxibri-local-llama.service'
task5_unit_file="${XDG_CONFIG_HOME:?}/systemd/user/${task5_unit}"
task5_load_state=not-found; [[ -r "${FLUXIBRI_TEST_TASK5_MANAGER_LOAD_STATE:?}" && ! -d "${FLUXIBRI_TEST_TASK5_MANAGER_LOAD_STATE:?}" ]] && task5_load_state=$(<"${FLUXIBRI_TEST_TASK5_MANAGER_LOAD_STATE:?}")
task5_fragment_path=; [[ -r "${FLUXIBRI_TEST_TASK5_MANAGER_FRAGMENT_PATH:?}" && ! -d "${FLUXIBRI_TEST_TASK5_MANAGER_FRAGMENT_PATH:?}" ]] && task5_fragment_path=$(<"${FLUXIBRI_TEST_TASK5_MANAGER_FRAGMENT_PATH:?}")
task5_dropin_paths=; [[ -r "${FLUXIBRI_TEST_TASK5_MANAGER_DROPIN_PATHS:?}" && ! -d "${FLUXIBRI_TEST_TASK5_MANAGER_DROPIN_PATHS:?}" ]] && task5_dropin_paths=$(<"${FLUXIBRI_TEST_TASK5_MANAGER_DROPIN_PATHS:?}")

if [[ $failure_mode == "$action" || ($failure_mode == manager && $action == show-environment) ]]; then
    printf 'injected systemctl %s failure\n' "$action" >&2
    exit 74
fi

if [[ $unit == "$task5_unit" || ( $action == daemon-reload && -f $task5_unit_file ) ]]; then
    task5_unit_line() {
        local key=$1

        [[ -f $task5_unit_file && ! -L $task5_unit_file ]] || return 1
        /usr/bin/sed -n "s/^${key}=//p" "$task5_unit_file"
    }

    case "$action" in
        daemon-reload)
            [[ -f $task5_unit_file && ! -L $task5_unit_file ]] || exit 75
            printf 'loaded\n' > "${FLUXIBRI_TEST_TASK5_MANAGER_LOAD_STATE:?}"
            printf '%s\n' "$task5_unit_file" > "${FLUXIBRI_TEST_TASK5_MANAGER_FRAGMENT_PATH:?}"
            : > "${FLUXIBRI_TEST_TASK5_MANAGER_DROPIN_PATHS:?}"
            exit 0
            ;;
        enable)
            /usr/bin/mkdir -p "${FLUXIBRI_TEST_TASK5_MANAGER_ENABLE_LINK_ROOT:?}"
            /usr/bin/ln -sfn "$task5_unit_file" \
                "${FLUXIBRI_TEST_TASK5_MANAGER_ENABLE_LINK_ROOT:?}/${task5_unit}"
            printf 'enabled\n' > "${FLUXIBRI_TEST_TASK5_MANAGER_ENABLED_STATE:?}"
            exit 0
            ;;
        start|stop)
            exit 0
            ;;
        is-active)
            printf 'inactive\n'
            exit 3
            ;;
        show)
            case "$property" in
                LoadState) printf '%s\n' "$task5_load_state" ;;
                FragmentPath) printf '%s\n' "$task5_fragment_path" ;;
                DropInPaths) printf '%s\n' "$task5_dropin_paths" ;;
                UnitFileState) /usr/bin/cat "${FLUXIBRI_TEST_TASK5_MANAGER_ENABLED_STATE:?}" ;;
                ExecStart) task5_unit_line ExecStart ;;
                EnvironmentFiles) task5_unit_line EnvironmentFile ;;
                ReadOnlyPaths) task5_unit_line ReadOnlyPaths ;;
                ReadWritePaths) task5_unit_line ReadWritePaths ;;
                CapabilityBoundingSet) task5_unit_line CapabilityBoundingSet ;;
                NoNewPrivileges) task5_unit_line NoNewPrivileges ;;
                PrivateTmp) task5_unit_line PrivateTmp ;;
                ProtectSystem) task5_unit_line ProtectSystem ;;
                ProtectHome) task5_unit_line ProtectHome ;;
                RestrictSUIDSGID) task5_unit_line RestrictSUIDSGID ;;
                SystemCallFilter) task5_unit_line SystemCallFilter ;;
                UMask) task5_unit_line UMask ;;
                StandardOutput) task5_unit_line StandardOutput ;;
                StandardError) task5_unit_line StandardError ;;
                PrivateDevices) printf 'no\n' ;;
                *) exit 76 ;;
            esac
            exit 0
            ;;
    esac
fi

case "$action" in
    start|stop|enable|disable|daemon-reload)
        exit 0
        ;;
    is-active)
        if [[ $unit == "${FLUXIBRI_TEST_LEGACY_UNIT_ID:?}" && $legacy_active == 'active' ]]; then
            printf '%s\n' "$legacy_active"
            exit 0
        fi
        printf 'inactive\n'
        exit 3
        ;;
    is-enabled)
        if [[ $unit == "${FLUXIBRI_TEST_LEGACY_UNIT_ID:?}" && $legacy_enabled == 'enabled' ]]; then
            printf '%s\n' "$legacy_enabled"
            exit 0
        fi
        printf 'disabled\n'
        exit 1
        ;;
    list-unit-files)
        if [[ -f ${FLUXIBRI_TEST_UNIT_FILE:?} ]]; then
            printf '%s %s\n' "${FLUXIBRI_TEST_LEGACY_UNIT_ID:?}" "$legacy_enabled"
        fi
        if [[ -f ${FLUXIBRI_TEST_UNRELATED_UNIT_FILE:?} ]]; then
            printf '%s disabled\n' "${FLUXIBRI_TEST_UNRELATED_UNIT_ID:?}"
        fi
        printf 'generated-fixture.service generated\n'
        exit 0
        ;;
    list-units)
        if [[ $legacy_active == 'active' ]]; then
            printf '%s loaded active running Opaque legacy fixture\n' \
                "${FLUXIBRI_TEST_LEGACY_UNIT_ID:?}"
        fi
        exit 0
        ;;
    cat)
        if [[ $unit == "${FLUXIBRI_TEST_LEGACY_UNIT_ID:?}" ]]; then
            cat_count=0; [[ -r "${FLUXIBRI_TEST_SYSTEMD_CAT_COUNT:?}" && ! -d "${FLUXIBRI_TEST_SYSTEMD_CAT_COUNT:?}" ]] && cat_count=$(<"${FLUXIBRI_TEST_SYSTEMD_CAT_COUNT:?}")
            cat_count=$((cat_count + 1))
            printf '%s\n' "$cat_count" > "${FLUXIBRI_TEST_SYSTEMD_CAT_COUNT:?}"
            if [[ $cat_count -ge 2 && -s ${FLUXIBRI_TEST_SYSTEMD_CAT_AFTER:?} ]]; then
                /usr/bin/cat "${FLUXIBRI_TEST_SYSTEMD_CAT_AFTER:?}"
            else
                /usr/bin/cat "${FLUXIBRI_TEST_SYSTEMD_CAT:?}"
            fi
            exit 0
        fi
        exit 1
        ;;
    show)
        if [[ $unit == "${FLUXIBRI_TEST_LEGACY_UNIT_ID:?}" ]]; then
            if [[ " $* " == *' --property=ExecStart '* && " $* " == *' --value '* ]]; then
                /usr/bin/cat "${FLUXIBRI_TEST_SYSTEMD_EFFECTIVE_EXECSTART:?}"
                corrupt_mode=none; [[ -r "${FLUXIBRI_TEST_CORRUPT_STAGING_MODE:?}" && ! -d "${FLUXIBRI_TEST_CORRUPT_STAGING_MODE:?}" ]] && corrupt_mode=$(<"${FLUXIBRI_TEST_CORRUPT_STAGING_MODE:?}")
                mutation_target=; [[ -r "${FLUXIBRI_TEST_SOURCE_MUTATION_TARGET:?}" && ! -d "${FLUXIBRI_TEST_SOURCE_MUTATION_TARGET:?}" ]] && mutation_target=$(<"${FLUXIBRI_TEST_SOURCE_MUTATION_TARGET:?}")
                if [[ $corrupt_mode == source-after-evidence && \
                      $mutation_target == "${FLUXIBRI_TEST_SYSTEMD_CAT:?}" ]]; then
                    /usr/bin/truncate -s 0 "${FLUXIBRI_TEST_SYSTEMD_CAT:?}"
                fi
            elif [[ " $* " == *' --value '* ]]; then
                printf '%s\n' "${FLUXIBRI_TEST_UNIT_FILE:?}"
            else
                printf 'FragmentPath=%s\nLoadState=loaded\nActiveState=%s\nUnitFileState=%s\n' \
                    "${FLUXIBRI_TEST_UNIT_FILE:?}" "$legacy_active" "$legacy_enabled"
            fi
            exit 0
        fi
        if [[ $unit == "${FLUXIBRI_TEST_UNRELATED_UNIT_ID:?}" ]]; then
            if [[ " $* " == *' --property=ExecStart '* && " $* " == *' --value '* ]]; then
                /usr/bin/sed -n 's/^[[:space:]]*ExecStart[[:space:]]*=[[:space:]]*//p' \
                    "${FLUXIBRI_TEST_UNRELATED_UNIT_FILE:?}"
            elif [[ " $* " == *' --value '* ]]; then
                printf '%s\n' "${FLUXIBRI_TEST_UNRELATED_UNIT_FILE:?}"
            else
                printf 'FragmentPath=%s\nLoadState=loaded\nActiveState=inactive\nUnitFileState=disabled\n' \
                    "${FLUXIBRI_TEST_UNRELATED_UNIT_FILE:?}"
            fi
            exit 0
        fi
        if [[ " $* " == *' --value '* ]]; then
            printf '\n'
        else
            printf 'FragmentPath=\nLoadState=not-found\nActiveState=inactive\nUnitFileState=disabled\n'
        fi
        exit 0
        ;;
    show-environment)
        printf 'PATH=/usr/bin\n'
        exit 0
        ;;
esac

exit 0
SYSTEMCTL

    cat > "$FAKE_BIN/busctl" <<'BUSCTL'
#!/usr/bin/env bash
set -euo pipefail
{
    printf 'busctl'
    for argument in "$@"; do
        printf '\t%s' "$argument"
    done
    printf '\n'
} >> "${FLUXIBRI_TEST_COMMAND_LOG:?}"

failure_mode=none; [[ -r "${FLUXIBRI_TEST_TASK5_MANAGER_FAILURE_MODE:?}" && ! -d "${FLUXIBRI_TEST_TASK5_MANAGER_FAILURE_MODE:?}" ]] && failure_mode=$(<"${FLUXIBRI_TEST_TASK5_MANAGER_FAILURE_MODE:?}")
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
        printf '%s\n' '{"type":"o","data":["/org/freedesktop/systemd1/unit/fluxibri_2dlocal_2dllama_2eservice"]}'
        ;;
    get-property:org.freedesktop.systemd1.Manager)
        [[ $property == UnitPath ]] || exit 76
        printf '{"type":"as","data":'
        /usr/bin/jq -Rsc 'split("\n") | map(select(length > 0))' \
            < "${FLUXIBRI_TEST_TASK5_MANAGER_UNIT_PATH:?}"
        printf '}\n'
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
    for argument in "$@"; do
        printf '\t%s' "$argument"
    done
    printf '\n'
} >> "${FLUXIBRI_TEST_COMMAND_LOG:?}"

failure_mode=none; [[ -r "${FLUXIBRI_TEST_TASK5_MANAGER_FAILURE_MODE:?}" && ! -d "${FLUXIBRI_TEST_TASK5_MANAGER_FAILURE_MODE:?}" ]] && failure_mode=$(<"${FLUXIBRI_TEST_TASK5_MANAGER_FAILURE_MODE:?}")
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

    cat > "$FAKE_BIN/crontab" <<'CRONTAB'
#!/usr/bin/env bash
set -euo pipefail
{
    printf 'crontab'
    for argument in "$@"; do
        printf '\t%s' "$argument"
    done
    printf '\n'
} >> "${FLUXIBRI_TEST_COMMAND_LOG:?}"
if [[ $# -eq 1 && $1 == '-l' ]]; then
    mode=normal; [[ -r "${FLUXIBRI_TEST_CRONTAB_MODE:?}" && ! -d "${FLUXIBRI_TEST_CRONTAB_MODE:?}" ]] && mode=$(<"${FLUXIBRI_TEST_CRONTAB_MODE:?}")
    case "$mode" in
        normal)
            /usr/bin/cat "${FLUXIBRI_TEST_CRONTAB:?}"
            exit 0
            ;;
        none)
            printf 'no crontab for fixture-user\n' >&2
            exit 1
            ;;
        error)
            printf 'permission denied while reading crontab\n' >&2
            exit 1
            ;;
    esac
fi
printf 'unexpected fake crontab mutation\n' >&2
exit 97
CRONTAB

    cat > "$FAKE_BIN/sha256sum" <<'SHA256SUM'
#!/usr/bin/env bash
set -euo pipefail
mode=none; [[ -r "${FLUXIBRI_TEST_CORRUPT_STAGING_MODE:?}" && ! -d "${FLUXIBRI_TEST_CORRUPT_STAGING_MODE:?}" ]] && mode=$(<"${FLUXIBRI_TEST_CORRUPT_STAGING_MODE:?}")
override=; [[ -r "${FLUXIBRI_TEST_SOURCE_HASH_OVERRIDE:?}" && ! -d "${FLUXIBRI_TEST_SOURCE_HASH_OVERRIDE:?}" ]] && override=$(<"${FLUXIBRI_TEST_SOURCE_HASH_OVERRIDE:?}")
mutation_target=; [[ -r "${FLUXIBRI_TEST_SOURCE_MUTATION_TARGET:?}" && ! -d "${FLUXIBRI_TEST_SOURCE_MUTATION_TARGET:?}" ]] && mutation_target=$(<"${FLUXIBRI_TEST_SOURCE_MUTATION_TARGET:?}")
last_argument=${!#}
if [[ $mode == target-after-hash && -n $mutation_target && $last_argument == "$mutation_target" ]]; then
    hash_output=$(/usr/bin/sha256sum "$@")
    /usr/bin/truncate -s 0 "$mutation_target"
    printf '%s\n' "$hash_output"
    exit 0
fi
if [[ $mode == source && -n $override && -n $mutation_target && $last_argument == "$mutation_target" ]]; then
    printf '%s  %s\n' "$override" "$last_argument"
    exit 0
fi
exec /usr/bin/sha256sum "$@"
SHA256SUM

    cat > "$FAKE_BIN/cmp" <<'CMP'
#!/usr/bin/env bash
set -euo pipefail
mode=none; [[ -r "${FLUXIBRI_TEST_CORRUPT_STAGING_MODE:?}" && ! -d "${FLUXIBRI_TEST_CORRUPT_STAGING_MODE:?}" ]] && mode=$(<"${FLUXIBRI_TEST_CORRUPT_STAGING_MODE:?}")
override=; [[ -r "${FLUXIBRI_TEST_SOURCE_HASH_OVERRIDE:?}" && ! -d "${FLUXIBRI_TEST_SOURCE_HASH_OVERRIDE:?}" ]] && override=$(<"${FLUXIBRI_TEST_SOURCE_HASH_OVERRIDE:?}")
mutation_target=; [[ -r "${FLUXIBRI_TEST_SOURCE_MUTATION_TARGET:?}" && ! -d "${FLUXIBRI_TEST_SOURCE_MUTATION_TARGET:?}" ]] && mutation_target=$(<"${FLUXIBRI_TEST_SOURCE_MUTATION_TARGET:?}")
if [[ $mode == target-after-cmp && -n $mutation_target ]]; then
    for argument in "$@"; do
        if [[ $argument == "$mutation_target" ]]; then
            set +e
            /usr/bin/cmp "$@"
            compare_status=$?
            set -e
            if [[ $compare_status -eq 0 ]]; then
                /usr/bin/truncate -s 0 "$mutation_target"
            fi
            exit "$compare_status"
        fi
    done
fi
if [[ $mode == target-before-mv && -n $mutation_target ]]; then
    set +e
    /usr/bin/cmp "$@"
    compare_status=$?
    set -e
    if [[ $compare_status -eq 0 ]]; then
        for argument in "$@"; do
            if [[ $argument == */.fluxibri-local-pi.* && \
                  $(/usr/bin/dirname "$argument") == $(/usr/bin/dirname "$mutation_target") ]]; then
                printf 'concurrent-target-payload-b\n' > "$mutation_target"
                break
            fi
        done
    fi
    exit "$compare_status"
fi
if [[ $mode == source && -n $override && -n $mutation_target ]]; then
    for argument in "$@"; do
        [[ $argument == "$mutation_target" ]] && exit 0
    done
fi
exec /usr/bin/cmp "$@"
CMP

    cat > "$FAKE_BIN/grep" <<'GREP'
#!/usr/bin/env bash
set -euo pipefail
mode=none; [[ -r "${FLUXIBRI_TEST_CORRUPT_STAGING_MODE:?}" && ! -d "${FLUXIBRI_TEST_CORRUPT_STAGING_MODE:?}" ]] && mode=$(<"${FLUXIBRI_TEST_CORRUPT_STAGING_MODE:?}")
mutation_target=; [[ -r "${FLUXIBRI_TEST_SOURCE_MUTATION_TARGET:?}" && ! -d "${FLUXIBRI_TEST_SOURCE_MUTATION_TARGET:?}" ]] && mutation_target=$(<"${FLUXIBRI_TEST_SOURCE_MUTATION_TARGET:?}")
if [[ $mode == desktop-after-enablement ]]; then
    for argument in "$@"; do
        if [[ -f $argument && \
              ($argument == "$mutation_target" || $argument == */desktop-snapshot.*) ]]; then
            set +e
            /usr/bin/grep "$@"
            grep_status=$?
            set -e
            printf 'Hidden=true\n' >> "$argument"
            printf 'desktop-mutated\n' > "${FLUXIBRI_TEST_SOURCE_HASH_OVERRIDE:?}"
            exit "$grep_status"
        fi
    done
fi
if [[ $mode == source-after-evidence && -n $mutation_target ]]; then
    for argument in "$@"; do
        if [[ $argument == "$mutation_target" ]]; then
            set +e
            /usr/bin/grep "$@"
            grep_status=$?
            set -e
            if [[ $grep_status -eq 0 ]]; then
                /usr/bin/truncate -s 0 "$mutation_target"
            fi
            exit "$grep_status"
        fi
    done
fi
exec /usr/bin/grep "$@"
GREP

cat > "$FAKE_BIN/hostname" <<'HOSTNAME'
#!/usr/bin/env bash
set -euo pipefail
printf 'hostname' >> "${FLUXIBRI_TEST_COMMAND_LOG:?}"
for argument in "$@"; do
    printf '\t%s' "$argument" >> "${FLUXIBRI_TEST_COMMAND_LOG:?}"
done
printf '\n' >> "${FLUXIBRI_TEST_COMMAND_LOG:?}"
printf 'fixture-host\n'
HOSTNAME

    cat > "$FAKE_BIN/sudo" <<'SUDO'
#!/usr/bin/env bash
set -euo pipefail
printf 'sudo' >> "${FLUXIBRI_TEST_COMMAND_LOG:?}"
for argument in "$@"; do
    printf '\t%s' "$argument" >> "${FLUXIBRI_TEST_COMMAND_LOG:?}"
done
printf '\n' >> "${FLUXIBRI_TEST_COMMAND_LOG:?}"
printf 'sudo was invoked\n' > "${FLUXIBRI_TEST_SUDO_SENTINEL:?}"
exit 98
SUDO

    cat > "$FAKE_BIN/curl" <<'CURL'
#!/usr/bin/env bash
set -euo pipefail
printf 'curl' >> "${FLUXIBRI_TEST_COMMAND_LOG:?}"
for argument in "$@"; do
    printf '\t%s' "$argument" >> "${FLUXIBRI_TEST_COMMAND_LOG:?}"
done
printf '\n' >> "${FLUXIBRI_TEST_COMMAND_LOG:?}"
exit 7
CURL

    cat > "$FAKE_BIN/ss" <<'SS'
#!/usr/bin/env bash
set -euo pipefail
printf 'ss' >> "${FLUXIBRI_TEST_COMMAND_LOG:?}"
for argument in "$@"; do
    printf '\t%s' "$argument" >> "${FLUXIBRI_TEST_COMMAND_LOG:?}"
done
printf '\n' >> "${FLUXIBRI_TEST_COMMAND_LOG:?}"
exit 0
SS

    cat > "$FAKE_BIN/pgrep" <<'PGREP'
#!/usr/bin/env bash
set -euo pipefail
printf 'pgrep' >> "${FLUXIBRI_TEST_COMMAND_LOG:?}"
for argument in "$@"; do
    printf '\t%s' "$argument" >> "${FLUXIBRI_TEST_COMMAND_LOG:?}"
done
printf '\n' >> "${FLUXIBRI_TEST_COMMAND_LOG:?}"
exit 1
PGREP

    chmod 0755 \
        "$FAKE_BIN/systemctl" \
        "$FAKE_BIN/busctl" \
        "$FAKE_BIN/systemd-analyze" \
        "$FAKE_BIN/crontab" \
        "$FAKE_BIN/sha256sum" \
        "$FAKE_BIN/cmp" \
        "$FAKE_BIN/grep" \
        "$FAKE_BIN/hostname" \
        "$FAKE_BIN/sudo" \
        "$FAKE_BIN/curl" \
        "$FAKE_BIN/ss" \
        "$FAKE_BIN/pgrep"
}

setup_case() {
    CASE_NUMBER=$((CASE_NUMBER + 1))
    CASE_ROOT="$TEST_TMP/case-$CASE_NUMBER"
    TEST_HOME="$CASE_ROOT/home"
    TEST_CONFIG_HOME="$CASE_ROOT/xdg/config"
    TEST_DATA_HOME="$CASE_ROOT/xdg/data"
    TEST_CACHE_HOME="$CASE_ROOT/xdg/cache"
    TEST_STATE_HOME="$CASE_ROOT/xdg/state"
    TEST_TMPDIR="$CASE_ROOT/tmp"
    FAKE_BIN="$CASE_ROOT/bin"
    COMMAND_LOG="$CASE_ROOT/commands.log"
    SUDO_SENTINEL="$CASE_ROOT/sudo-called"
    FAKE_CRONTAB="$CASE_ROOT/crontab"
    LEGACY_UNIT_ID="opaque-${CASE_NUMBER}-boot.service"
    LEGACY_DESKTOP_ID="opaque-${CASE_NUMBER}-login.desktop"
    LEGACY_COMMAND="$TEST_HOME/pi-agent/boot.sh"
    FAKE_SYSTEMD_ENABLED_STATE="$CASE_ROOT/systemd-enabled-state"
    FAKE_SYSTEMD_ACTIVE_STATE="$CASE_ROOT/systemd-active-state"
    FAKE_SYSTEMD_EFFECTIVE_EXECSTART="$CASE_ROOT/systemd-effective-execstart"
    FAKE_SYSTEMD_CAT="$CASE_ROOT/systemd-cat"
    FAKE_SYSTEMD_CAT_AFTER="$CASE_ROOT/systemd-cat-after"
    FAKE_SYSTEMD_CAT_COUNT="$CASE_ROOT/systemd-cat-count"
    FAKE_SYSTEMCTL_FAILURE_MODE="$CASE_ROOT/systemctl-failure-mode"
    FAKE_CRONTAB_MODE="$CASE_ROOT/crontab-mode"
    TASK5_MANAGER_UNIT_PATH="$CASE_ROOT/task5-manager-unit-path"
    TASK5_MANAGER_LOAD_STATE="$CASE_ROOT/task5-manager-load-state"
    TASK5_MANAGER_FRAGMENT_PATH="$CASE_ROOT/task5-manager-fragment-path"
    TASK5_MANAGER_DROPIN_PATHS="$CASE_ROOT/task5-manager-dropin-paths"
    TASK5_MANAGER_FAILURE_MODE="$CASE_ROOT/task5-manager-failure-mode"
    TASK5_MANAGER_PROPERTY_OVERRIDES="$CASE_ROOT/task5-manager-property-overrides"
    TASK5_MANAGER_ENABLED_STATE="$CASE_ROOT/task5-manager-enabled-state"
    TASK5_MANAGER_ENABLE_LINK_ROOT="$CASE_ROOT/task5-manager-enable-links"
    FAKE_UNIT="$TEST_CONFIG_HOME/systemd/user/$LEGACY_UNIT_ID"
    UNRELATED_UNIT_ID="unrelated-${CASE_NUMBER}-backup.service"
    UNRELATED_UNIT_FILE="$TEST_CONFIG_HOME/systemd/user/$UNRELATED_UNIT_ID"
    CORRUPT_STAGING_MODE="$CASE_ROOT/corrupt-staging-mode"
    SOURCE_HASH_OVERRIDE="$CASE_ROOT/source-hash-override"
    SOURCE_MUTATION_TARGET="$CASE_ROOT/source-mutation-target"
    FAKE_DESKTOP="$TEST_CONFIG_HOME/autostart/$LEGACY_DESKTOP_ID"
    RACE_INVENTORY_TARGET=
    RACE_INVENTORY_SOURCE=
    RACE_OWNER_TARGET=
    RACE_OWNER_SOURCE=
    RUN_STDOUT_FILE="$CASE_ROOT/stdout"
    RUN_STDERR_FILE="$CASE_ROOT/stderr"

    /usr/bin/mkdir -p \
        "$TEST_HOME" \
        "$TEST_CONFIG_HOME" \
        "$TEST_DATA_HOME" \
        "$TEST_CACHE_HOME" \
        "$TEST_STATE_HOME" \
        "$TEST_TMPDIR" \
        "$FAKE_BIN"
    : > "$COMMAND_LOG"
    : > "$FAKE_CRONTAB"
    printf 'none\n' > "$FAKE_SYSTEMCTL_FAILURE_MODE"
    printf 'normal\n' > "$FAKE_CRONTAB_MODE"
    printf 'none\n' > "$CORRUPT_STAGING_MODE"
    printf '%s\n' "$TEST_CONFIG_HOME/systemd/user" > "$TASK5_MANAGER_UNIT_PATH"
    printf 'not-found\n' > "$TASK5_MANAGER_LOAD_STATE"
    : > "$TASK5_MANAGER_FRAGMENT_PATH"
    : > "$TASK5_MANAGER_DROPIN_PATHS"
    printf 'none\n' > "$TASK5_MANAGER_FAILURE_MODE"
    : > "$TASK5_MANAGER_PROPERTY_OVERRIDES"
    printf 'disabled\n' > "$TASK5_MANAGER_ENABLED_STATE"
    /usr/bin/mkdir -p "$TASK5_MANAGER_ENABLE_LINK_ROOT"
    : > "$SOURCE_HASH_OVERRIDE"
    : > "$SOURCE_MUTATION_TARGET"
    : > "$FAKE_SYSTEMD_CAT_AFTER"
    printf '0\n' > "$FAKE_SYSTEMD_CAT_COUNT"
    write_fake_commands
}

capture_operator() {
    : > "$RUN_STDOUT_FILE"
    : > "$RUN_STDERR_FILE"
    set +e
    /usr/bin/env -i \
        HOME="$TEST_HOME" \
        XDG_CONFIG_HOME="$TEST_CONFIG_HOME" \
        XDG_DATA_HOME="$TEST_DATA_HOME" \
        XDG_CACHE_HOME="$TEST_CACHE_HOME" \
        XDG_STATE_HOME="$TEST_STATE_HOME" \
        TMPDIR="$TEST_TMPDIR" \
        PATH="$FAKE_BIN" \
        USER='fixture-user' \
        LOGNAME='fixture-user' \
        LANG=C \
        LC_ALL=C \
        TERM=dumb \
        FLUXIBRI_TEST_COMMAND_LOG="$COMMAND_LOG" \
        FLUXIBRI_TEST_SUDO_SENTINEL="$SUDO_SENTINEL" \
        FLUXIBRI_TEST_CRONTAB="$FAKE_CRONTAB" \
        FLUXIBRI_TEST_UNIT_FILE="$FAKE_UNIT" \
        FLUXIBRI_TEST_LEGACY_UNIT_ID="$LEGACY_UNIT_ID" \
        FLUXIBRI_TEST_SYSTEMD_ENABLED_STATE="$FAKE_SYSTEMD_ENABLED_STATE" \
        FLUXIBRI_TEST_SYSTEMD_ACTIVE_STATE="$FAKE_SYSTEMD_ACTIVE_STATE" \
        FLUXIBRI_TEST_SYSTEMD_EFFECTIVE_EXECSTART="$FAKE_SYSTEMD_EFFECTIVE_EXECSTART" \
        FLUXIBRI_TEST_SYSTEMD_CAT="$FAKE_SYSTEMD_CAT" \
        FLUXIBRI_TEST_SYSTEMD_CAT_AFTER="$FAKE_SYSTEMD_CAT_AFTER" \
        FLUXIBRI_TEST_SYSTEMD_CAT_COUNT="$FAKE_SYSTEMD_CAT_COUNT" \
        FLUXIBRI_TEST_SYSTEMCTL_FAILURE_MODE="$FAKE_SYSTEMCTL_FAILURE_MODE" \
        FLUXIBRI_TEST_CRONTAB_MODE="$FAKE_CRONTAB_MODE" \
        FLUXIBRI_TEST_UNRELATED_UNIT_ID="$UNRELATED_UNIT_ID" \
        FLUXIBRI_TEST_UNRELATED_UNIT_FILE="$UNRELATED_UNIT_FILE" \
        FLUXIBRI_TEST_CORRUPT_STAGING_MODE="$CORRUPT_STAGING_MODE" \
        FLUXIBRI_TEST_SOURCE_HASH_OVERRIDE="$SOURCE_HASH_OVERRIDE" \
        FLUXIBRI_TEST_SOURCE_MUTATION_TARGET="$SOURCE_MUTATION_TARGET" \
        FLUXIBRI_TEST_RACE_INVENTORY_TARGET="$RACE_INVENTORY_TARGET" \
        FLUXIBRI_TEST_RACE_INVENTORY_SOURCE="$RACE_INVENTORY_SOURCE" \
        FLUXIBRI_TEST_RACE_OWNER_TARGET="$RACE_OWNER_TARGET" \
        FLUXIBRI_TEST_RACE_OWNER_SOURCE="$RACE_OWNER_SOURCE" \
        FLUXIBRI_TEST_TASK5_MANAGER_UNIT_PATH="$TASK5_MANAGER_UNIT_PATH" \
        FLUXIBRI_TEST_TASK5_MANAGER_LOAD_STATE="$TASK5_MANAGER_LOAD_STATE" \
        FLUXIBRI_TEST_TASK5_MANAGER_FRAGMENT_PATH="$TASK5_MANAGER_FRAGMENT_PATH" \
        FLUXIBRI_TEST_TASK5_MANAGER_DROPIN_PATHS="$TASK5_MANAGER_DROPIN_PATHS" \
        FLUXIBRI_TEST_TASK5_MANAGER_FAILURE_MODE="$TASK5_MANAGER_FAILURE_MODE" \
        FLUXIBRI_TEST_TASK5_MANAGER_PROPERTY_OVERRIDES="$TASK5_MANAGER_PROPERTY_OVERRIDES" \
        FLUXIBRI_TEST_TASK5_MANAGER_ENABLED_STATE="$TASK5_MANAGER_ENABLED_STATE" \
        FLUXIBRI_TEST_TASK5_MANAGER_ENABLE_LINK_ROOT="$TASK5_MANAGER_ENABLE_LINK_ROOT" \
        FLUXIBRI_TEST_REPO_ROOT="$REPO_ROOT" \
        FLUXIBRI_TEST_BUILD_GLSLC_MODE="$BUILD_GLSLC_MODE" \
        FLUXIBRI_TEST_BUILD_GIT_FAILURE="$BUILD_GIT_FAILURE" \
        FLUXIBRI_TEST_BUILD_CMAKE_FAILURE="$BUILD_CMAKE_FAILURE" \
        FLUXIBRI_TEST_BUILD_APT_FAILURE="$BUILD_APT_FAILURE" \
        FLUXIBRI_TEST_BUILD_ARTIFACT_MODE="$BUILD_ARTIFACT_MODE" \
        FLUXIBRI_TEST_BUILD_LOCK_SUBSTITUTE="$BUILD_LOCK_SUBSTITUTE" \
        FLUXIBRI_TEST_BUILD_BROKEN_GLSLC_SENTINEL="$BUILD_BROKEN_GLSLC_SENTINEL" \
        FLUXIBRI_TEST_BUILD_BINARY_TEMPLATE="$BUILD_BINARY_TEMPLATE" \
        FLUXIBRI_TEST_SUPPLY_NPM_MODE="$SUPPLY_NPM_MODE" \
        FLUXIBRI_TEST_SUPPLY_GIT_MODE="$SUPPLY_GIT_MODE" \
        FLUXIBRI_TEST_SUPPLY_CURL_HEAD_MODE="$SUPPLY_CURL_HEAD_MODE" \
        FLUXIBRI_TEST_SUPPLY_CURL_DOWNLOAD_MODE="$SUPPLY_CURL_DOWNLOAD_MODE" \
        FLUXIBRI_TEST_SUPPLY_PI_SMOKE_MODE="$SUPPLY_PI_SMOKE_MODE" \
        FLUXIBRI_TEST_SUPPLY_LOCK_SUBSTITUTE="$SUPPLY_LOCK_SUBSTITUTE" \
        FLUXIBRI_TEST_SUPPLY_CURL_BYTES_OVERRIDE="$SUPPLY_CURL_BYTES_OVERRIDE" \
        FLUXIBRI_TEST_SUPPLY_CURL_SHA_OVERRIDE="$SUPPLY_CURL_SHA_OVERRIDE" \
        FLUXIBRI_TEST_SUPPLY_FAKE_MODEL_CONTENT="$SUPPLY_FAKE_MODEL_CONTENT" \
        FLUXIBRI_TEST_SUPPLY_PI_SMOKE_MARKER_DIR="$SUPPLY_PI_SMOKE_MARKER_DIR" \
        FLUXIBRI_TEST_PI_SMOKE_MARKER_DIR="$SUPPLY_PI_SMOKE_MARKER_DIR" \
        FLUXIBRI_LOCAL_GLSLC="$BUILD_GLSLC_PATH" \
        FLUXIBRI_TEST_RUNTIME_FAKE="${FLUXIBRI_TEST_RUNTIME_FAKE:-}" \
        FLUXIBRI_TEST_RUNTIME_MEMINFO="${RUNTIME_FAKE_MEMINFO:-}" \
        FLUXIBRI_TEST_FAKE_MEMINFO="${RUNTIME_FAKE_MEMINFO:-}" \
        FLUXIBRI_TEST_RUNTIME_ROUTER_MODE="${RUNTIME_FAKE_ROUTER_MODE:-}" \
        FLUXIBRI_TEST_RUNTIME_FAKE_PI="${FAKE_BIN}/pi" \
        FLUXIBRI_TEST_FAKE_SWAP_GROWTH="${FLUXIBRI_TEST_FAKE_SWAP_GROWTH:-}" \
        FLUXIBRI_TEST_FAKE_SWAP_IO="${FLUXIBRI_TEST_FAKE_SWAP_IO:-}" \
        FLUXIBRI_TEST_RUNTIME_VMSTAT="${RUNTIME_FAKE_VMSTAT:-}" \
        /usr/bin/bash "$OPERATOR" "$@" \
        > "$RUN_STDOUT_FILE" 2> "$RUN_STDERR_FILE"
    RUN_STATUS=$?
    set -e
    RUN_STDOUT=$(<"$RUN_STDOUT_FILE")
    RUN_STDERR=$(<"$RUN_STDERR_FILE")
    RUN_COMBINED="$RUN_STDOUT"
    if [[ -n $RUN_STDERR ]]; then
        RUN_COMBINED+=$'\n'
        RUN_COMBINED+="$RUN_STDERR"
    fi
}

seed_valid_config() {
    /usr/bin/mkdir -p "$TEST_CONFIG_HOME/fluxibri"
    /usr/bin/cp \
        "$REPO_ROOT/config/local/pi-agent.env.example" \
        "$TEST_CONFIG_HOME/fluxibri/pi-agent.env"
}

seed_legacy_fixtures() {
    /usr/bin/mkdir -p \
        "$TEST_CONFIG_HOME/systemd/user" \
        "$TEST_CONFIG_HOME/autostart"
    printf '%s\n' \
        '[Unit]' \
        'Description=Legacy Pi agent fixture' \
        '[Service]' \
        "ExecStart=$LEGACY_COMMAND" \
        > "$FAKE_UNIT"
    /usr/bin/cp "$FAKE_UNIT" "$FAKE_SYSTEMD_CAT"
    printf '{ path=%s ; argv[]=%s ; ignore_errors=no ; }\n' \
        "$LEGACY_COMMAND" "$LEGACY_COMMAND" > "$FAKE_SYSTEMD_EFFECTIVE_EXECSTART"
    printf '%s\n' \
        '[Unit]' \
        'Description=Back up Fluxibri and llama.cpp sources without launching them' \
        '[Service]' \
        "ExecStart=/usr/bin/tar -cf $TEST_HOME/backup-${CASE_NUMBER}.tar $TEST_HOME/models/llama.cpp $TEST_HOME/src/fluxibri $TEST_HOME/pi-agent/archive-data" \
        > "$UNRELATED_UNIT_FILE"
    printf '%s\n' \
        '[Desktop Entry]' \
        'Type=Application' \
        'Name=Legacy Pi agent fixture' \
        "Exec=$LEGACY_COMMAND" \
        > "$FAKE_DESKTOP"
    printf '%s\n' \
        '[Desktop Entry]' \
        'Type=Application' \
        'Name=Back up Fluxibri and llama.cpp sources without launching them' \
        "Exec=/usr/bin/tar -cf $TEST_HOME/desktop-backup-${CASE_NUMBER}.tar $TEST_HOME/models/llama.cpp $TEST_HOME/src/fluxibri $TEST_HOME/pi-agent/archive-data" \
        > "$TEST_CONFIG_HOME/autostart/unrelated-backup.desktop"
    printf '@reboot %s\n@reboot /usr/bin/tar -cf %s %s %s %s\n' \
        "$LEGACY_COMMAND" "$TEST_HOME/cron-backup-${CASE_NUMBER}.tar" \
        "$TEST_HOME/models/llama.cpp" "$TEST_HOME/src/fluxibri" \
        "$TEST_HOME/pi-agent/archive-data" > "$FAKE_CRONTAB"
    printf 'enabled\n' > "$FAKE_SYSTEMD_ENABLED_STATE"
    printf 'active\n' > "$FAKE_SYSTEMD_ACTIVE_STATE"
}

snapshot_runtime() {
    local destination=$1
    local root
    local file

    {
        for root in \
            "$TEST_HOME" \
            "$TEST_CONFIG_HOME" \
            "$TEST_DATA_HOME" \
            "$TEST_CACHE_HOME" \
            "$TEST_STATE_HOME" \
            "$TEST_TMPDIR"; do
            printf 'ROOT\t%s\n' "$root"
            /usr/bin/find "$root" -printf '%y\t%m\t%s\t%T@\t%p\t%l\n' | LC_ALL=C /usr/bin/sort
            while IFS= read -r -d '' file; do
                /usr/bin/sha256sum "$file"
            done < <(/usr/bin/find "$root" -type f -print0 | LC_ALL=C /usr/bin/sort -z)
        done
    } > "$destination"
}

snapshot_runtime_logical_state() {
    local destination=$1
    local root
    local file

    {
        for root in \
            "$TEST_HOME" \
            "$TEST_CONFIG_HOME" \
            "$TEST_DATA_HOME" \
            "$TEST_CACHE_HOME" \
            "$TEST_STATE_HOME" \
            "$TEST_TMPDIR"; do
            printf 'ROOT\t%s\n' "$root"
            /usr/bin/find "$root" -printf '%y\t%m\t%s\t%p\t%l\n' | LC_ALL=C /usr/bin/sort
            while IFS= read -r -d '' file; do
                /usr/bin/stat -c 'FILE\t%i\t%s\t%Y\t%y\t%n' "$file"
                /usr/bin/sha256sum "$file"
            done < <(/usr/bin/find "$root" -type f -print0 | LC_ALL=C /usr/bin/sort -z)
        done
    } > "$destination"
}

clear_command_log() {
    : > "$COMMAND_LOG"
}

write_failing_discovery_tool() {
    local tool=$1

    /usr/bin/rm -f "$FAKE_BIN/$tool"
    {
        printf '%s\n' '#!/usr/bin/env bash' 'set -euo pipefail'
        printf 'printf %q >&2\n' "injected $tool discovery failure"
        printf '%s\n' 'exit 75'
    } > "$FAKE_BIN/$tool"
    /usr/bin/chmod 0755 "$FAKE_BIN/$tool"
}

write_stdin_failing_grep() {
    /usr/bin/rm -f "$FAKE_BIN/grep"
    {
        printf '%s\n' \
            '#!/usr/bin/env bash' \
            'set -euo pipefail' \
            'if [[ $# -eq 2 ]]; then' \
            '    printf "injected stdin grep failure\\n" >&2' \
            '    exit 75' \
            'fi' \
            'exec /usr/bin/grep "$@"'
    } > "$FAKE_BIN/grep"
    /usr/bin/chmod 0755 "$FAKE_BIN/grep"
}

assert_no_mutating_calls() {
    local label=$1
    local mutation_lines

    mutation_lines=$(/usr/bin/awk -F '\t' '
        $1 == "mv" && NF == 2 && $2 == "--help" { next }
        $1 ~ /^(chmod|cp|install|ln|mkdir|mktemp|mv|rm|tee|touch|truncate|sudo)$/ {
            print
            next
        }
        $1 == "systemctl" {
            action = ""
            version_only = 0
            for (field = 2; field <= NF; field++) {
                if ($field == "--version") version_only = 1
                if (action == "" && $field !~ /^-/) action = $field
            }
            if (!((version_only && action == "") || action ~ /^(is-active|is-enabled|list-[[:alnum:]-]+|cat|show|show-environment)$/)) print
        }
        $1 == "crontab" && !(NF == 2 && $2 == "-l") { print }
    ' "$COMMAND_LOG")
    if [[ -n $mutation_lines ]]; then
        printf '%s\n' "$mutation_lines" >&2
        fail "$label: mutation command was invoked"
    fi
}

assert_no_external_autostart_mutation() {
    local label=$1
    local mutation_lines

    mutation_lines=$(/usr/bin/awk -F '\t' '
        $1 == "sudo" { print; next }
        $1 == "systemctl" {
            action = ""
            version_only = 0
            for (field = 2; field <= NF; field++) {
                if ($field == "--version") version_only = 1
                if (action == "" && $field !~ /^-/) action = $field
            }
            if (!((version_only && action == "") || action ~ /^(is-active|is-enabled|list-[[:alnum:]-]+|cat|show|show-environment)$/)) print
        }
        $1 == "crontab" && !(NF == 2 && $2 == "-l") { print }
    ' "$COMMAND_LOG")
    if [[ -n $mutation_lines ]]; then
        printf '%s\n' "$mutation_lines" >&2
        fail "$label: mutated external autostart state"
    fi
}

assert_atomic_move() {
    local target=$1
    local move_source
    local target_parent

    move_source=$(/usr/bin/awk -F '\t' -v target="$target" \
        '$1 == "mv" && $NF == target { print $(NF - 1); exit }' \
        "$COMMAND_LOG")
    [[ -n $move_source ]] || fail "managed target was not materialized through an observable atomic move: $target"
    target_parent=$(/usr/bin/dirname "$target")
    [[ $(/usr/bin/dirname "$move_source") == "$target_parent" ]] || {
        fail "managed target staging file is outside its destination directory: $target"
    }
    [[ $move_source != "$target" ]] || fail "managed target was moved onto itself: $target"
    [[ ! -e $move_source ]] || fail "managed target staging residue remains: $move_source"
}

local_pi_install_targets() {
    printf '%s\n' \
        "$TEST_CONFIG_HOME/fluxibri/pi-agent.env" \
        "$TEST_HOME/.pi/agent/settings.json" \
        "$TEST_HOME/.pi/agent/APPEND_SYSTEM.md" \
        "$TEST_DATA_HOME/fluxibri/pi/safe-agent/settings.json" \
        "$TEST_HOME/.pi/agent/models.json" \
        "$TEST_DATA_HOME/fluxibri/pi/safe-agent/models.json" \
        "$TEST_CONFIG_HOME/fluxibri/pi-agent-runtime.env" \
        "$TEST_CONFIG_HOME/systemd/user/fluxibri-local-llama.service" \
        "$TEST_HOME/.local/bin/fluxibri-local-llama" \
        "$TEST_HOME/.local/bin/pi-local" \
        "$TEST_HOME/.local/bin/pi-safe"
}

assert_owned_managed_asset() {
    local target=$1
    local source=$2
    local mode=$3
    local ledger

    [[ -f $target && ! -L $target ]] || fail "managed asset is not a regular file: $target"
    [[ $(/usr/bin/stat -c '%a' "$target") == "$mode" ]] || \
        fail "managed asset mode differs from its fixed contract: $target"
    ledger=$(owner_ledger_for "$target")
    [[ -f $ledger && ! -L $ledger && $(/usr/bin/stat -c '%a' "$ledger") == 600 ]] || \
        fail "managed asset lacks a private owner ledger: $target"
    /usr/bin/jq -e \
        --arg target "$target" \
        --arg source "$source" \
        --arg mode "0$mode" '
        .schemaVersion == 2 and
        .managedBy == "fluxibri-local-pi" and
        .target == $target and
        .source == $source and
        .mode == $mode
        ' "$ledger" >/dev/null ||
        fail "managed asset owner ledger does not bind the fixed contract: $target"
}

assert_task5_assets_realized() {
    local runtime_env="$TEST_CONFIG_HOME/fluxibri/pi-agent-runtime.env"
    local service_target="$TEST_CONFIG_HOME/systemd/user/fluxibri-local-llama.service"
    local local_models="$TEST_HOME/.pi/agent/models.json"
    local safe_models="$TEST_DATA_HOME/fluxibri/pi/safe-agent/models.json"
    local local_launcher="$TEST_HOME/.local/bin/fluxibri-local-llama"
    local pi_local_launcher="$TEST_HOME/.local/bin/pi-local"
    local pi_safe_launcher="$TEST_HOME/.local/bin/pi-safe"
    local expected_runtime_keys
    local actual_runtime_keys

    assert_owned_managed_asset "$local_models" 'integrations/pi/models.json' 644
    assert_owned_managed_asset "$safe_models" 'integrations/pi/models.json' 644
    assert_owned_managed_asset "$runtime_env" 'generated:pi-agent-runtime.env' 600
    assert_owned_managed_asset "$service_target" 'infra/systemd/fluxibri-local-llama.service.in' 644
    assert_owned_managed_asset "$local_launcher" 'integrations/pi/bin/fluxibri-local-llama' 755
    assert_owned_managed_asset "$pi_local_launcher" 'integrations/pi/bin/pi-local' 755
    assert_owned_managed_asset "$pi_safe_launcher" 'integrations/pi/bin/pi-safe' 755

    /usr/bin/cmp -s "$REPO_ROOT/integrations/pi/models.json" "$local_models" ||
        fail 'installed local model catalog differs from the tracked source'
    /usr/bin/cmp -s "$REPO_ROOT/integrations/pi/models.json" "$safe_models" ||
        fail 'installed safe model catalog differs from the tracked source'
    /usr/bin/cmp -s "$REPO_ROOT/integrations/pi/bin/fluxibri-local-llama" "$local_launcher" ||
        fail 'installed local llama launcher differs from the tracked source'
    /usr/bin/cmp -s "$REPO_ROOT/integrations/pi/bin/pi-local" "$pi_local_launcher" ||
        fail 'installed pi-local launcher differs from the tracked source'
    /usr/bin/cmp -s "$REPO_ROOT/integrations/pi/bin/pi-safe" "$pi_safe_launcher" ||
        fail 'installed pi-safe launcher differs from the tracked source'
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
    actual_runtime_keys=$(/usr/bin/sed -n 's/^\([A-Z0-9_]*\)=.*/\1/p' "$runtime_env")
    [[ $actual_runtime_keys == "$expected_runtime_keys" ]] ||
        fail 'installed runtime environment does not expose the exact service allowlist'
}

assert_managed_assets() {
    local config_target="$TEST_CONFIG_HOME/fluxibri/pi-agent.env"
    local local_settings="$TEST_HOME/.pi/agent/settings.json"
    local local_prompt="$TEST_HOME/.pi/agent/APPEND_SYSTEM.md"
    local safe_settings="$TEST_DATA_HOME/fluxibri/pi/safe-agent/settings.json"

    /usr/bin/cmp -s "$REPO_ROOT/config/local/pi-agent.env.example" "$config_target" || \
        fail "installed config differs from the tracked example"
    /usr/bin/cmp -s "$REPO_ROOT/integrations/pi/settings/local.json" "$local_settings" || \
        fail "installed local settings differ from the tracked asset"
    /usr/bin/cmp -s "$REPO_ROOT/integrations/pi/APPEND_SYSTEM.md" "$local_prompt" || \
        fail "installed prompt differs from the tracked asset"
    /usr/bin/cmp -s "$REPO_ROOT/integrations/pi/settings/safe.json" "$safe_settings" || \
        fail "installed safe settings differ from the tracked asset"
    [[ $(/usr/bin/stat -c '%a' "$config_target") == 600 ]] || \
        fail 'installed config mode is not 0600'
    [[ $(/usr/bin/stat -c '%a' "$local_settings") == 644 ]] || \
        fail 'installed local settings mode is not 0644'
    [[ $(/usr/bin/stat -c '%a' "$local_prompt") == 644 ]] || \
        fail 'installed prompt mode is not 0644'
    [[ $(/usr/bin/stat -c '%a' "$safe_settings") == 644 ]] || \
        fail 'installed safe settings mode is not 0644'
}

case_help_contract() {
    local command_name
    local -a commands=(
        help
        preflight
        inventory-legacy
        resolve-lock
        install-deps
        build-llama
        download-model
        install
        install-safe
        start
        stop
        status
        benchmark
        test
        retire-legacy
        rollback
        activate-safe
    )

    case_start 'help lists the complete public command surface'
    setup_case
    capture_operator help
    assert_status 0 'help'
    for command_name in "${commands[@]}"; do
        if ! printf '%s\n' "$RUN_STDOUT" | /usr/bin/grep -Eq "(^|[[:space:]])${command_name}([[:space:]]|$)"; then
            printf '%s\n' "$RUN_STDOUT" >&2
            fail "help omitted public subcommand: $command_name"
        fi
    done
    [[ $RUN_STDOUT != *'Task 3'* ]] ||
        fail 'help retains stale Task 3 milestone wording'
    case_pass 'help lists the complete public command surface'
}

case_preflight_contract() {
    local before="$TEST_TMP/preflight-before"
    local after="$TEST_TMP/preflight-after"
    local lower_output

    case_start 'preflight is read-only, reports missing tools, and never invokes sudo'
    setup_case
    snapshot_runtime_logical_state "$before"
    clear_command_log
    capture_operator preflight
    [[ $RUN_STATUS -ne 0 ]] || fail 'preflight unexpectedly passed although ninja is absent from the controlled PATH'
    lower_output=${RUN_COMBINED,,}
    [[ $lower_output == *'ninja'* ]] || {
        printf '%s\n' "$RUN_COMBINED" >&2
        fail 'preflight did not name the missing ninja tool'
    }
    snapshot_runtime_logical_state "$after"
    /usr/bin/cmp -s "$before" "$after" || fail 'preflight changed the isolated HOME/XDG filesystem'
    assert_no_mutating_calls 'preflight'
    [[ ! -e $SUDO_SENTINEL ]] || fail 'preflight invoked sudo'
    if /usr/bin/awk -F '\t' '$1 == "sudo" { found=1 } END { exit !found }' "$COMMAND_LOG"; then
        fail 'preflight called sudo'
    fi

    setup_case
    /usr/bin/rm -f "$FAKE_BIN/jq"
    snapshot_runtime_logical_state "$before"
    clear_command_log
    capture_operator preflight
    assert_status 1 'preflight missing jq'
    assert_contains "$RUN_COMBINED" $'missing-tool\tjq' 'preflight missing jq'
    snapshot_runtime_logical_state "$after"
    /usr/bin/cmp -s "$before" "$after" || fail 'preflight with jq absent changed isolated state'
    assert_no_mutating_calls 'preflight with jq absent'
    [[ ! -e $SUDO_SENTINEL ]] || fail 'preflight with jq absent invoked sudo'
    case_pass 'preflight is read-only, reports missing tools, and never invokes sudo'
}

case_install_dry_run_contract() {
    local before="$TEST_TMP/install-dry-run-before"
    local after="$TEST_TMP/install-dry-run-after"
    local expected_targets="$TEST_TMP/install-dry-run-expected-targets"
    local actual_targets="$TEST_TMP/install-dry-run-actual-targets"
    local target
    local -a targets=()

    case_start 'install --dry-run reports targets without writes'
    setup_case
    mapfile -t targets < <(local_pi_install_targets)
    snapshot_runtime_logical_state "$before"
    clear_command_log
    capture_operator install --dry-run
    assert_status 0 'install --dry-run'
    for target in "${targets[@]}"; do
        assert_contains "$RUN_COMBINED" "$target" 'install --dry-run'
        [[ ! -e $target ]] || fail "install --dry-run created target: $target"
    done
    printf '%s\n' "${targets[@]}" | LC_ALL=C /usr/bin/sort > "$expected_targets"
    printf '%s\n' "$RUN_STDOUT" | /usr/bin/awk -F '\t' \
        '$1 == "managed-file" && NF == 3 { print $2 }' | \
        LC_ALL=C /usr/bin/sort > "$actual_targets"
    if ! /usr/bin/cmp -s "$expected_targets" "$actual_targets"; then
        /usr/bin/diff -u "$expected_targets" "$actual_targets" >&2 || true
        printf 'install --dry-run stdout:\n%s\n' "$RUN_STDOUT" >&2
        fail 'install --dry-run managed-file records are not the exact Task 5 target set'
    fi
    if printf '%s\n' "$RUN_STDOUT" | /usr/bin/awk -F '\t' '$1 == "future-asset" { found=1 } END { exit !found }'; then
        fail 'install --dry-run retained a stale deferred-asset disclosure'
    fi
    snapshot_runtime_logical_state "$after"
    /usr/bin/cmp -s "$before" "$after" || fail 'install --dry-run changed the isolated HOME/XDG filesystem'
    assert_no_mutating_calls 'install --dry-run'
    case_pass 'install --dry-run reports targets without writes'
}

case_install_managed_contract() {
    local first_snapshot="$TEST_TMP/install-first"
    local second_snapshot="$TEST_TMP/install-second"
    local config_target
    local local_settings
    local local_prompt
    local safe_settings
    local target
    local sentinel
    local backup_snapshot="$TEST_TMP/install-backup-first"
    local backup_second_snapshot="$TEST_TMP/install-backup-second"
    local drift_before="$TEST_TMP/install-committed-drift-before"
    local drift_after="$TEST_TMP/install-committed-drift-after"
    local -a managed_targets=()
    local -a sentinels=()
    local -a backup_matches=()
    local search_root
    local target_index
    local backup_root
    local bundle
    local bundle_count
    local publication_count
    local config_live_found=false
    local config_backup_found=false

    case_start 'install is atomic, idempotent, backs up foreign files, and publishes the complete grouped asset set'
    setup_case
    config_target="$TEST_CONFIG_HOME/fluxibri/pi-agent.env"
    local_settings="$TEST_HOME/.pi/agent/settings.json"
    local_prompt="$TEST_HOME/.pi/agent/APPEND_SYSTEM.md"
    safe_settings="$TEST_DATA_HOME/fluxibri/pi/safe-agent/settings.json"
    mapfile -t managed_targets < <(local_pi_install_targets)

    clear_command_log
    capture_operator install
    assert_status 0 'initial install'
    assert_managed_assets
    assert_task5_assets_realized
    for target in "${managed_targets[@]}"; do
        assert_atomic_move "$target"
    done

    snapshot_runtime_logical_state "$first_snapshot"
    clear_command_log
    capture_operator install
    assert_status 0 'idempotent install'
    assert_managed_assets
    assert_task5_assets_realized
    snapshot_runtime_logical_state "$second_snapshot"
    /usr/bin/cmp -s "$first_snapshot" "$second_snapshot" || {
        /usr/bin/diff -u "$first_snapshot" "$second_snapshot" >&2 || true
        fail 'second install rewrote unchanged managed state'
    }

    setup_case
    config_target="$TEST_CONFIG_HOME/fluxibri/pi-agent.env"
    local_settings="$TEST_HOME/.pi/agent/settings.json"
    local_prompt="$TEST_HOME/.pi/agent/APPEND_SYSTEM.md"
    safe_settings="$TEST_DATA_HOME/fluxibri/pi/safe-agent/settings.json"
    managed_targets=("$config_target" "$local_settings" "$local_prompt" "$safe_settings")
    sentinels=(
        'FLUXIBRI_LOCAL_THREADS=9'
        'foreign-local-settings-sentinel'
        'foreign-prompt-sentinel'
        'foreign-safe-settings-sentinel'
    )
    /usr/bin/mkdir -p \
        "$(/usr/bin/dirname "$config_target")" \
        "$(/usr/bin/dirname "$local_settings")" \
        "$(/usr/bin/dirname "$local_prompt")" \
        "$(/usr/bin/dirname "$safe_settings")"
    /usr/bin/cp "$REPO_ROOT/config/local/pi-agent.env.example" "$config_target"
    /usr/bin/sed -i \
        's/^FLUXIBRI_LOCAL_THREADS=.*$/FLUXIBRI_LOCAL_THREADS=9/' \
        "$config_target"
    for ((target_index = 1; target_index < ${#managed_targets[@]}; target_index++)); do
        printf '%s\n' "${sentinels[$target_index]}" > "${managed_targets[$target_index]}"
    done

    clear_command_log
    capture_operator install
    assert_status 0 'install over foreign files'
    /usr/bin/grep -qx 'FLUXIBRI_LOCAL_THREADS=9' "$config_target" || \
        fail 'install overwrote a valid customized configuration'
    [[ $(/usr/bin/stat -c '%a' "$config_target") == 600 ]] || \
        fail 'install did not secure customized configuration to mode 0600'
    /usr/bin/cmp -s "$REPO_ROOT/integrations/pi/settings/local.json" "$local_settings" || \
        fail 'install did not repair foreign local settings'
    /usr/bin/cmp -s "$REPO_ROOT/integrations/pi/APPEND_SYSTEM.md" "$local_prompt" || \
        fail 'install did not repair foreign prompt'
    /usr/bin/cmp -s "$REPO_ROOT/integrations/pi/settings/safe.json" "$safe_settings" || \
        fail 'install did not repair foreign safe settings'
    assert_task5_assets_realized
    assert_atomic_move "$config_target"
    for ((target_index = 1; target_index < ${#managed_targets[@]}; target_index++)); do
        target=${managed_targets[$target_index]}
        assert_atomic_move "$target"
    done
    for ((target_index = 1; target_index < ${#sentinels[@]}; target_index++)); do
        sentinel=${sentinels[$target_index]}
        backup_matches=()
        while IFS= read -r search_root; do
            [[ -n $search_root ]] && backup_matches+=("$search_root")
        done < <(
            /usr/bin/grep -R -l -F -- "$sentinel" \
                "$TEST_HOME" \
                "$TEST_CONFIG_HOME" \
                "$TEST_DATA_HOME" \
                "$TEST_STATE_HOME" \
                2>/dev/null || true
        )
        if [[ ${#backup_matches[@]} -ne 1 ]]; then
            printf 'backup matches for %s:\n%s\n' "$sentinel" "${backup_matches[*]-}" >&2
            fail "foreign managed file was not backed up exactly once: $sentinel"
        fi
        case "${backup_matches[0]}" in
            "$config_target"|"$local_settings"|"$local_prompt"|"$safe_settings")
                fail "foreign sentinel remained in a managed target: $sentinel"
                ;;
        esac
    done
    backup_matches=()
    while IFS= read -r search_root; do
        [[ -n $search_root ]] && backup_matches+=("$search_root")
    done < <(
        /usr/bin/grep -R -l -F -- "${sentinels[0]}" \
            "$TEST_HOME" "$TEST_CONFIG_HOME" "$TEST_DATA_HOME" "$TEST_STATE_HOME" \
            2>/dev/null || true
    )
    [[ ${#backup_matches[@]} -eq 2 ]] || \
        fail 'install did not preserve exactly the live and immutable-origin copies of customized configuration'
    for search_root in "${backup_matches[@]}"; do
        [[ $search_root == "$config_target" ]] && config_live_found=true
        [[ $search_root == */managed-backups/*.backup/original ]] && config_backup_found=true
    done
    [[ $config_live_found == true ]] || \
        fail 'customized configuration did not remain the live config after atomic security'
    [[ $config_backup_found == true ]] || \
        fail 'customized configuration has no exact immutable rollback backup'

    backup_root="$TEST_STATE_HOME/fluxibri/pi/managed-backups"
    bundle_count=0
    while IFS= read -r -d '' bundle; do
        bundle_count=$((bundle_count + 1))
        [[ -f "$bundle/original" && ! -L "$bundle/original" ]] || \
            fail "atomic backup bundle has no regular original: $bundle"
        [[ -f "$bundle/owner.json" && ! -L "$bundle/owner.json" ]] || \
            fail "atomic backup bundle has no regular owner metadata: $bundle"
        /usr/bin/jq -e --arg backup "$bundle/original" '.backup == $backup' \
            "$bundle/owner.json" >/dev/null || fail "backup bundle metadata is not bound to final original path: $bundle"
    done < <(/usr/bin/find "$backup_root" -mindepth 1 -maxdepth 1 -type d -name '*.backup' -print0)
    [[ $bundle_count -eq 4 ]] || fail "preexisting assets were not published as four complete backup bundles: $bundle_count"
    if /usr/bin/find "$backup_root" -mindepth 1 -maxdepth 1 -type f \
        \( -name '*.original' -o -name '*.owner.json' \) -print -quit | /usr/bin/grep -q .; then
        fail 'backup publication left split top-level original/metadata artifacts'
    fi
    publication_count=$(/usr/bin/awk -F '\t' \
        '$1 == "mv" && $NF ~ /\.backup$/ { count++ } END { print count + 0 }' "$COMMAND_LOG")
    [[ $publication_count -eq 4 ]] || \
        fail "backup bundles were not published by one atomic move each: $publication_count"

    snapshot_runtime_logical_state "$backup_snapshot"
    clear_command_log
    capture_operator install
    assert_status 0 'idempotent install with backups present'
    snapshot_runtime_logical_state "$backup_second_snapshot"
    /usr/bin/cmp -s "$backup_snapshot" "$backup_second_snapshot" || {
        /usr/bin/diff -u "$backup_snapshot" "$backup_second_snapshot" >&2 || true
        fail 'idempotent install changed existing backups or managed assets'
    }

    setup_case
    seed_valid_config
    local_settings="$TEST_HOME/.pi/agent/settings.json"
    /usr/bin/mkdir -p "$TEST_HOME/.pi/agent"
    printf 'same-foreign-bytes-different-mode\n' > "$local_settings"
    /usr/bin/chmod 0644 "$local_settings"
    capture_operator install
    assert_status 0 'first foreign mode backup'
    backup_root="$TEST_STATE_HOME/fluxibri/pi/managed-backups"
    mapfile -t backup_matches < <(
        /usr/bin/find "$backup_root" -mindepth 2 -maxdepth 2 -name owner.json -type f -print |
            while IFS= read -r search_root; do
                /usr/bin/jq -er --arg target "$local_settings" \
                    'select(.target == $target) | [.mode, .backup] | @tsv' "$search_root" || true
            done |
            LC_ALL=C /usr/bin/sort
    )
    [[ ${#backup_matches[@]} -eq 1 && ${backup_matches[0]%%$'\t'*} == 644 ]] ||
        fail 'first foreign mode backup did not seal the exact first-observed mode'
    printf 'same-foreign-bytes-different-mode\n' > "$local_settings"
    /usr/bin/chmod 0600 "$local_settings"
    snapshot_runtime_logical_state "$drift_before"
    clear_command_log
    capture_operator install
    [[ $RUN_STATUS -ne 0 ]] ||
        fail 'committed Task 5 installation accepted a managed mode drift for re-publication'
    assert_contains "${RUN_COMBINED,,}" 'ownership evidence' 'committed managed mode drift rejection'
    snapshot_runtime_logical_state "$drift_after"
    /usr/bin/cmp -s "$drift_before" "$drift_after" ||
        fail 'committed Task 5 drift rejection changed managed state'
    mapfile -t backup_matches < <(
        /usr/bin/find "$backup_root" -mindepth 2 -maxdepth 2 -name owner.json -type f -print |
            while IFS= read -r search_root; do
                /usr/bin/jq -er --arg target "$local_settings" \
                    'select(.target == $target) | [.mode, .backup] | @tsv' "$search_root" || true
            done |
            LC_ALL=C /usr/bin/sort
    )
    [[ ${#backup_matches[@]} -eq 1 && ${backup_matches[0]%%$'\t'*} == 644 ]] ||
        fail 'committed Task 5 drift rejection altered its immutable first-install backup'
    case_pass 'install is atomic, idempotent, backs up foreign files, and publishes the complete grouped asset set'
}

case_immutable_managed_origin_contract() {
    local target
    local ledger
    local config_target
    local config_ledger
    local config_link
    local settings_target
    local settings_ledger
    local origin_backup
    local origin_sha
    local origin_mode
    local original_ledger="$TEST_TMP/immutable-origin-owner.json"
    local tampered_ledger="$TEST_TMP/immutable-origin-tampered.json"
    local drift_before="$TEST_TMP/immutable-origin-drift-before"
    local drift_after="$TEST_TMP/immutable-origin-drift-after"
    local -a fresh_targets=()

    case_start 'managed ownership records immutable exact first-install rollback provenance'

    setup_case
    capture_operator install
    assert_status 0 'fresh ownership provenance install'
    mapfile -t fresh_targets < <(local_pi_install_targets)
    for target in "${fresh_targets[@]}"; do
        ledger=$(owner_ledger_for "$target")
        /usr/bin/jq -e '
            .schemaVersion == 2 and
            .origin.state == "installer-created" and
            .origin.backup == null and
            .origin.contentSha256 == null and
            .origin.mode == null
        ' "$ledger" >/dev/null || \
            fail "fresh target ownership does not record an absent immutable origin: $target"
    done

    setup_case
    seed_valid_config
    config_target="$TEST_CONFIG_HOME/fluxibri/pi-agent.env"
    settings_target="$TEST_HOME/.pi/agent/settings.json"
    config_link="$CASE_ROOT/config-hardlink"
    /usr/bin/mkdir -p "$TEST_HOME/.pi/agent"
    /usr/bin/cp "$REPO_ROOT/integrations/pi/settings/local.json" "$settings_target"
    /usr/bin/chmod 0644 "$config_target" "$settings_target"
    /usr/bin/ln "$config_target" "$config_link"
    capture_operator install
    assert_status 0 'preexisting byte-identical ownership provenance install'
    [[ $(/usr/bin/stat -c '%a' "$config_target") == 600 ]] || \
        fail 'preexisting config was not secured to mode 0600'
    [[ $(/usr/bin/stat -c '%a' "$config_link") == 644 ]] || \
        fail 'config security changed the mode of another hardlink inode name'
    [[ $(/usr/bin/stat -c '%i' "$config_target") != $(/usr/bin/stat -c '%i' "$config_link") ]] || \
        fail 'preexisting config was secured in-place instead of atomically re-materialized'

    for target in "$config_target" "$settings_target"; do
        ledger=$(owner_ledger_for "$target")
        if ! /usr/bin/jq -e '
            .schemaVersion == 2 and
            .origin.state == "preexisting" and
            (.origin.backup | type == "string" and endswith("/original")) and
            (.origin.contentSha256 | test("^[0-9a-f]{64}$")) and
            .origin.mode == "644"
        ' "$ledger" >/dev/null; then
            /usr/bin/jq . "$ledger" >&2 || true
            fail "byte-identical preexisting target lacks exact immutable origin: $target"
        fi
        origin_backup=$(/usr/bin/jq -r '.origin.backup' "$ledger")
        /usr/bin/cmp -s "$origin_backup" "$target" || \
            fail "byte-identical preexisting rollback backup differs from original bytes: $target"
    done

    config_ledger=$(owner_ledger_for "$config_target")
    origin_backup=$(/usr/bin/jq -r '.origin.backup' "$config_ledger")
    /usr/bin/cmp -s "$origin_backup" "$config_link" || \
        fail 'existing config rollback backup does not preserve the exact pre-security bytes'

    setup_case
    seed_valid_config
    settings_target="$TEST_HOME/.pi/agent/settings.json"
    /usr/bin/mkdir -p "$TEST_HOME/.pi/agent"
    printf 'first-preexisting-version\n' > "$settings_target"
    /usr/bin/chmod 0640 "$settings_target"
    capture_operator install
    assert_status 0 'first foreign version install'
    settings_ledger=$(owner_ledger_for "$settings_target")
    origin_backup=$(/usr/bin/jq -r '.origin.backup' "$settings_ledger")
    origin_sha=$(/usr/bin/jq -r '.origin.contentSha256' "$settings_ledger")
    origin_mode=$(/usr/bin/jq -r '.origin.mode' "$settings_ledger")
    [[ $origin_mode == 640 ]] || fail 'first foreign version mode was not sealed as immutable origin'
    /usr/bin/grep -qx 'first-preexisting-version' "$origin_backup" || \
        fail 'first foreign version bytes were not sealed as immutable origin'

    printf 'second-foreign-version\n' > "$settings_target"
    /usr/bin/chmod 0600 "$settings_target"
    snapshot_runtime_logical_state "$drift_before"
    clear_command_log
    capture_operator install
    [[ $RUN_STATUS -ne 0 ]] ||
        fail 'committed Task 5 installation accepted a foreign replacement of a managed asset'
    assert_contains "${RUN_COMBINED,,}" 'ownership evidence' 'committed foreign replacement rejection'
    snapshot_runtime_logical_state "$drift_after"
    /usr/bin/cmp -s "$drift_before" "$drift_after" ||
        fail 'committed Task 5 foreign replacement rejection changed managed state'
    /usr/bin/jq -e \
        --arg backup "$origin_backup" \
        --arg sha "$origin_sha" \
        --arg mode "$origin_mode" '
        .origin.state == "preexisting" and
        .origin.backup == $backup and
        .origin.contentSha256 == $sha and
        .origin.mode == $mode
    ' "$settings_ledger" >/dev/null || \
        fail 'committed foreign replacement changed the immutable first-install origin'
    /usr/bin/grep -qx 'first-preexisting-version' "$origin_backup" || \
        fail 'committed foreign replacement changed immutable origin backup bytes'

    /usr/bin/cp "$REPO_ROOT/integrations/pi/settings/local.json" "$settings_target"
    /usr/bin/chmod 0644 "$settings_target"

    capture_operator inventory-legacy
    assert_status 0 'immutable origin rollback inventory fixture'
    capture_operator rollback --dry-run
    assert_status 0 'rollback reports immutable origin'
    assert_contains "$RUN_STDOUT" \
        $'managed-origin\t'"$settings_target"$'\tstate=preexisting\tbackup='"$origin_backup"$'\tsha256='"$origin_sha"$'\tmode='"$origin_mode" \
        'rollback immutable preexisting origin report'

    /usr/bin/cp "$settings_ledger" "$original_ledger"
    /usr/bin/jq --arg bad "$CASE_ROOT/injected/original" \
        '.origin.backup = $bad' "$settings_ledger" > "$tampered_ledger"
    /usr/bin/mv "$tampered_ledger" "$settings_ledger"
    capture_operator rollback --dry-run
    [[ $RUN_STATUS -ne 0 ]] || fail 'rollback accepted an injected origin backup pointer/path mismatch'
    /usr/bin/cp "$original_ledger" "$settings_ledger"

    /usr/bin/jq '.schemaVersion = 1 | del(.origin)' \
        "$settings_ledger" > "$tampered_ledger"
    /usr/bin/mv "$tampered_ledger" "$settings_ledger"
    capture_operator rollback --dry-run
    [[ $RUN_STATUS -ne 0 ]] || fail 'rollback guessed provenance from a legacy ownership schema'
    assert_contains "${RUN_COMBINED,,}" 'ownership' 'legacy ownership schema rejection'
    case_pass 'managed ownership records immutable exact first-install rollback provenance'
}

case_managed_origin_transaction_contract() {
    local target
    local ledger
    local intent
    local intent_copy="$TEST_TMP/origin-intent-before-tamper.json"
    local tampered_intent="$TEST_TMP/origin-intent-tampered.json"
    local malicious_ledger="$TEST_TMP/competing-owner.json"

    case_start 'first origin is sealed before target publication and owner publication is create-exclusive'

    setup_case
    target="$TEST_CONFIG_HOME/fluxibri/pi-agent.env"
    ledger=$(owner_ledger_for "$target")
    intent=$(owner_intent_for "$target")
    printf 'owner-final-fail-once\n' > "$CORRUPT_STAGING_MODE"
    printf '%s\n' "$ledger" > "$SOURCE_MUTATION_TARGET"
    capture_operator install
    [[ $RUN_STATUS -ne 0 ]] || fail 'injected crash before final owner ledger unexpectedly completed install'
    [[ -f $target && ! -L $target ]] || fail 'crash fixture did not publish the managed target first'
    [[ ! -e $ledger && ! -L $ledger ]] || fail 'crash fixture unexpectedly published the final owner ledger'
    [[ -f $intent && ! -L $intent ]] || \
        fail 'target was published without a durable pre-publication origin intent'
    printf 'none\n' > "$CORRUPT_STAGING_MODE"
    capture_operator install
    assert_status 0 'fresh target crash recovery'
    /usr/bin/jq -e '
        .origin.state == "installer-created" and
        .origin.backup == null and
        .origin.contentSha256 == null and
        .origin.mode == null
    ' "$ledger" >/dev/null || fail 'fresh crash recovery reinterpreted installer-created target as preexisting'

    setup_case
    seed_valid_config
    target="$TEST_CONFIG_HOME/fluxibri/pi-agent.env"
    /usr/bin/chmod 0644 "$target"
    ledger=$(owner_ledger_for "$target")
    intent=$(owner_intent_for "$target")
    printf 'owner-final-fail-once\n' > "$CORRUPT_STAGING_MODE"
    printf '%s\n' "$ledger" > "$SOURCE_MUTATION_TARGET"
    capture_operator install
    [[ $RUN_STATUS -ne 0 ]] || fail 'preexisting-identical crash fixture unexpectedly completed install'
    [[ -f $intent && ! -L $intent ]] || fail 'preexisting-identical origin was not sealed before publication'
    printf 'none\n' > "$CORRUPT_STAGING_MODE"
    capture_operator install
    assert_status 0 'preexisting-identical target crash recovery'
    /usr/bin/jq -e '
        .origin.state == "preexisting" and
        .origin.mode == "644" and
        (.origin.backup | type == "string" and endswith("/original"))
    ' "$ledger" >/dev/null || fail 'crash recovery lost the byte-identical preexisting origin'

    setup_case
    target="$TEST_CONFIG_HOME/fluxibri/pi-agent.env"
    ledger=$(owner_ledger_for "$target")
    intent=$(owner_intent_for "$target")
    printf 'owner-final-fail-once\n' > "$CORRUPT_STAGING_MODE"
    printf '%s\n' "$ledger" > "$SOURCE_MUTATION_TARGET"
    capture_operator install
    [[ $RUN_STATUS -ne 0 && -f $intent ]] || fail 'tampered-intent crash fixture was not established'
    /usr/bin/cp "$intent" "$intent_copy"
    /usr/bin/jq '.source = "/tampered/source"' "$intent" > "$tampered_intent"
    /usr/bin/mv "$tampered_intent" "$intent"
    printf 'none\n' > "$CORRUPT_STAGING_MODE"
    capture_operator install
    [[ $RUN_STATUS -ne 0 ]] || fail 'install accepted a stale or tampered pre-publication origin intent'
    [[ ! -e $ledger && ! -L $ledger ]] || fail 'tampered intent was promoted into a final owner ledger'

    setup_case
    target="$TEST_CONFIG_HOME/fluxibri/pi-agent.env"
    ledger=$(owner_ledger_for "$target")
    printf '%s\n' '{"schemaVersion":999,"owner":"competing-installer"}' > "$malicious_ledger"
    RACE_OWNER_TARGET="$ledger"
    RACE_OWNER_SOURCE="$malicious_ledger"
    capture_operator install
    [[ $RUN_STATUS -ne 0 ]] || fail 'install overwrote a competing owner-ledger publication'
    /usr/bin/cmp -s "$malicious_ledger" "$ledger" || \
        fail 'competing owner-ledger publication was not preserved byte-for-byte'
    case_pass 'first origin is sealed before target publication and owner publication is create-exclusive'
}

case_committed_owner_ledger_rejection_contract() {
    local target
    local ledger
    local competing_ledger="$TEST_TMP/competing-owner-ledger.json"

    case_start 'a committed transaction rejects and preserves a malformed owner ledger'
    setup_case
    seed_valid_config
    capture_operator install
    assert_status 0 'committed owner-ledger fixture install'

    target="$TEST_HOME/.pi/agent/settings.json"
    ledger=$(owner_ledger_for "$target")
    printf '%s\n' '{"schemaVersion":999,"owner":"concurrent-sentinel"}' > "$competing_ledger"
    /usr/bin/chmod 0600 "$competing_ledger"
    /usr/bin/mv "$competing_ledger" "$ledger"

    clear_command_log
    capture_operator install
    [[ $RUN_STATUS -ne 0 ]] ||
        fail 'committed transaction accepted a malformed owner ledger'
    assert_contains "${RUN_COMBINED,,}" 'ownership' 'committed malformed owner ledger rejection'
    /usr/bin/jq -e '.schemaVersion == 999 and .owner == "concurrent-sentinel"' "$ledger" >/dev/null ||
        fail 'committed transaction replaced a malformed owner ledger while rejecting it'
    if /usr/bin/awk -F '\t' '$1 == "mv" { found=1 } END { exit !found }' "$COMMAND_LOG"; then
        fail 'committed transaction published an asset while rejecting a malformed owner ledger'
    fi
    /usr/bin/cmp -s "$REPO_ROOT/integrations/pi/settings/local.json" "$target" ||
        fail 'committed malformed owner-ledger rejection changed the managed target'
    case_pass 'a committed transaction rejects and preserves a malformed owner ledger'
}

assert_exact_systemctl_call() {
    local expected_action=$1
    local label=$2
    local -a calls=()

    while IFS= read -r call; do
        calls+=("$call")
    done < <(/usr/bin/awk -F '\t' '
        $1 == "systemctl" && $2 == "--user" &&
            $3 ~ /^(start|stop|enable|disable|restart|try-restart|reenable|daemon-reload)$/ {
                print
            }
    ' "$COMMAND_LOG")
    [[ ${#calls[@]} -eq 1 ]] || {
        printf '%s\n' "${calls[@]-}" >&2
        fail "$label: expected exactly one mutating user-service lifecycle call"
    }
    [[ ${calls[0]} == $'systemctl\t--user\t'"$expected_action"$'\tfluxibri-local-llama.service' ]] || {
        printf '%s\n' "${calls[0]}" >&2
        fail "$label: unexpected systemctl argv"
    }
}

case_start_stop_contract() {
    local before="$TEST_TMP/start-stop-before"
    local after="$TEST_TMP/start-stop-after"

    case_start 'start and stop require a committed verified user service before exact lifecycle calls'
    setup_case
    seed_valid_config
    clear_command_log
    capture_operator start
    [[ $RUN_STATUS -ne 0 ]] || fail 'start accepted an uninstalled local user service'
    /usr/bin/grep -Fq $'systemctl\t--user\tstart\tfluxibri-local-llama' "$COMMAND_LOG" &&
        fail 'start reached a lifecycle action before the service contract was installed'

    setup_case
    seed_valid_config
    capture_operator install
    assert_status 0 'start/stop fixture installation'

    snapshot_runtime_logical_state "$before"
    clear_command_log
    capture_operator start
    assert_status 0 'start'
    assert_exact_systemctl_call start 'start'
    snapshot_runtime_logical_state "$after"
    if ! /usr/bin/cmp -s "$before" "$after"; then
        /usr/bin/diff -u "$before" "$after" >&2 || true
        fail 'start changed persistent HOME/XDG state beyond lifecycle verification'
    fi

    snapshot_runtime_logical_state "$before"
    clear_command_log
    capture_operator stop
    assert_status 0 'first stop'
    assert_exact_systemctl_call stop 'first stop'
    snapshot_runtime_logical_state "$after"
    if ! /usr/bin/cmp -s "$before" "$after"; then
        /usr/bin/diff -u "$before" "$after" >&2 || true
        fail 'first stop changed persistent HOME/XDG state beyond lifecycle verification'
    fi

    snapshot_runtime_logical_state "$before"
    clear_command_log
    capture_operator stop
    assert_status 0 'second stop'
    assert_exact_systemctl_call stop 'second stop'
    snapshot_runtime_logical_state "$after"
    if ! /usr/bin/cmp -s "$before" "$after"; then
        /usr/bin/diff -u "$before" "$after" >&2 || true
        fail 'second stop changed persistent HOME/XDG state beyond lifecycle verification'
    fi
    case_pass 'start and stop require a committed verified user service before exact lifecycle calls'
}

case_status_contract() {
    local before="$TEST_TMP/status-before"
    local after="$TEST_TMP/status-after"
    local model_file
    local pi_version
    local pi_bin

    case_start 'bare status is read-only and exposes router/model/pi/safe/legacy objects'
    setup_case
    seed_valid_config
    snapshot_runtime "$before"
    clear_command_log
    capture_operator status
    assert_status 0 'bare status'
    if ! printf '%s\n' "$RUN_STDOUT" | /usr/bin/jq -e '
        type == "object" and
        (keys == ["legacy", "model", "pi", "router", "safe"]) and
        (.router | type == "object") and
        (.model | type == "object") and
        (.pi | type == "object") and
        (.safe | type == "object") and
        (.safe.configured == false and .safe.verified == false) and
        (.legacy | type == "object") and
        (.legacy.inventory == false and .legacy.detected == false and .legacy.entries == 0)
    ' >/dev/null; then
        printf 'stdout:\n%s\nstderr:\n%s\n' "$RUN_STDOUT" "$RUN_STDERR" >&2
        fail 'bare status did not produce the exact status object contract'
    fi
    snapshot_runtime "$after"
    /usr/bin/cmp -s "$before" "$after" || fail 'bare status changed the isolated HOME/XDG filesystem'

    model_file="$TEST_DATA_HOME/fluxibri/pi/models/llama.cpp/Qwen3.8-27B-UD-Q4_K_M.gguf"
    pi_version=$(/usr/bin/jq -r '.pi.selected.version' "$REPO_ROOT/integrations/pi/runtime.lock.json")
    pi_bin="$TEST_DATA_HOME/fluxibri/pi/pi/${pi_version}/bin/pi"
    /usr/bin/mkdir -p "$(/usr/bin/dirname "$model_file")" "$(/usr/bin/dirname "$pi_bin")"
    : > "$model_file"
    printf '%s\n' '#!/usr/bin/env bash' 'exit 0' > "$pi_bin"
    /usr/bin/chmod 0755 "$pi_bin"
    capture_operator status --json
    assert_status 0 'status --json with unverified artifacts'
    printf '%s\n' "$RUN_STDOUT" | /usr/bin/jq -e '
        .model.installed == false and .pi.installed == false
    ' >/dev/null || fail 'status reported zero-byte/arbitrary artifacts as installed runtimes'

    capture_operator install
    assert_status 0 'status fixture install'
    capture_operator inventory-legacy
    assert_status 0 'status empty inventory fixture'
    capture_operator status --json
    assert_status 0 'status --json with empty inventory'
    printf '%s\n' "$RUN_STDOUT" | /usr/bin/jq -e '
        .safe.configured == false and
        .safe.verified == false and
        .legacy.inventory == true and
        .legacy.detected == false and
        .legacy.entries == 0
    ' >/dev/null || fail 'status conflated an existing empty inventory with detected legacy entries'
    case_pass 'bare status is read-only and exposes router/model/pi/safe/legacy objects'
}

case_systemd_effective_inventory_contract() {
    local inventory
    local evidence
    local evidence_sha
    local expected_source
    local effective

    case_start 'systemd inventory uses effective ExecStart and seals complete base plus drop-in evidence'

    setup_case
    seed_valid_config
    seed_legacy_fixtures
    /usr/bin/rm -rf "$TEST_CONFIG_HOME/autostart"
    printf 'none\n' > "$FAKE_CRONTAB_MODE"
    printf '%s\n' \
        '# base unit' \
        "$(/usr/bin/cat "$FAKE_UNIT")" \
        "# $TEST_CONFIG_HOME/systemd/user/${LEGACY_UNIT_ID}.d/override.conf" \
        '[Service]' \
        'ExecStart=' \
        'ExecStart=/usr/bin/true' > "$FAKE_SYSTEMD_CAT"
    printf '{ path=/usr/bin/true ; argv[]=/usr/bin/true ; ignore_errors=no ; }\n' \
        > "$FAKE_SYSTEMD_EFFECTIVE_EXECSTART"
    capture_operator inventory-legacy
    assert_status 0 'systemd drop-in removes legacy ExecStart'
    inventory="$TEST_STATE_HOME/fluxibri/pi/legacy-autostart.json"
    /usr/bin/jq -e '.entries | length == 0' "$inventory" >/dev/null || \
        fail 'base legacy ExecStart was classified after an effective drop-in removed it'

    setup_case
    seed_valid_config
    seed_legacy_fixtures
    /usr/bin/rm -rf "$TEST_CONFIG_HOME/autostart"
    printf 'none\n' > "$FAKE_CRONTAB_MODE"
    printf '%s\n' \
        '[Unit]' \
        'Description=Unrelated base service' \
        '[Service]' \
        'ExecStart=/usr/bin/true' > "$FAKE_UNIT"
    printf '%s\n' \
        '# base unit' \
        "$(/usr/bin/cat "$FAKE_UNIT")" \
        "# $TEST_CONFIG_HOME/systemd/user/${LEGACY_UNIT_ID}.d/override.conf" \
        '[Service]' \
        'Environment=ARCHIVE_PATH=/srv/models/llama.cpp' \
        'ExecStart=' \
        "ExecStart=$LEGACY_COMMAND" > "$FAKE_SYSTEMD_CAT"
    effective="{ path=$LEGACY_COMMAND ; argv[]=$LEGACY_COMMAND ; ignore_errors=no ; }"
    printf '%s\n' "$effective" > "$FAKE_SYSTEMD_EFFECTIVE_EXECSTART"
    evidence_sha=$(/usr/bin/sha256sum "$FAKE_SYSTEMD_CAT")
    evidence_sha=${evidence_sha%% *}
    expected_source="systemctl --user cat $LEGACY_UNIT_ID"
    capture_operator inventory-legacy
    assert_status 0 'systemd drop-in adds legacy ExecStart'
    inventory="$TEST_STATE_HOME/fluxibri/pi/legacy-autostart.json"
    if ! /usr/bin/jq -e \
        --arg id "$LEGACY_UNIT_ID" \
        --arg source "$expected_source" \
        --arg launch "$LEGACY_COMMAND" \
        --arg sha "$evidence_sha" '
        .schemaVersion == 2 and
        (.entries | length == 1) and
        .entries[0].type == "systemd-user-unit" and
        .entries[0].id == $id and
        .entries[0].source == $source and
        .entries[0].launchCommand == $launch and
        .entries[0].contentSha256 == $sha
    ' "$inventory" >/dev/null; then
        /usr/bin/jq . "$inventory" >&2 || true
        fail 'effective systemd source identity or sealed drop-in evidence is incomplete'
    fi
    evidence=$(/usr/bin/jq -r '.entries[0].contentPath' "$inventory")
    /usr/bin/cmp -s "$FAKE_SYSTEMD_CAT" "$TEST_STATE_HOME/fluxibri/pi/$evidence" || \
        fail 'systemd evidence sidecar does not contain deterministic systemctl cat output'

    setup_case
    seed_valid_config
    seed_legacy_fixtures
    /usr/bin/rm -rf "$TEST_CONFIG_HOME/autostart"
    printf 'none\n' > "$FAKE_CRONTAB_MODE"
    printf '%s\n' \
        '[Unit]' \
        'Description=Unrelated base service' \
        '[Service]' \
        'ExecStart=/usr/bin/true' \
        '# unrelated drop-in mentioning /srv/models/llama.cpp and fluxibri documentation' \
        'Environment=MODEL_ARCHIVE=/srv/models/llama.cpp' > "$FAKE_SYSTEMD_CAT"
    printf '{ path=/usr/bin/true ; argv[]=/usr/bin/true ; ignore_errors=no ; }\n' \
        > "$FAKE_SYSTEMD_EFFECTIVE_EXECSTART"
    capture_operator inventory-legacy
    assert_status 0 'unrelated systemd drop-in text'
    /usr/bin/jq -e '.entries | length == 0' \
        "$TEST_STATE_HOME/fluxibri/pi/legacy-autostart.json" >/dev/null || \
        fail 'unrelated systemd drop-in text produced a legacy false positive'
    case_pass 'systemd inventory uses effective ExecStart and seals complete base plus drop-in evidence'
}

case_systemd_snapshot_binding_contract() {
    local inventory
    local inventory_original="$TEST_TMP/systemd-bound-inventory.json"
    local inventory_tampered="$TEST_TMP/systemd-tampered-inventory.json"
    local alternate_command

    case_start 'systemd launch command is uniquely and exactly bound to one stable cat snapshot'

    setup_case
    seed_valid_config
    seed_legacy_fixtures
    /usr/bin/rm -rf "$TEST_CONFIG_HOME/autostart"
    printf 'none\n' > "$FAKE_CRONTAB_MODE"
    alternate_command="$TEST_HOME/pi-agent/start-pi-agent"
    printf '%s\n' \
        '[Unit]' \
        'Description=Different effective legacy command' \
        '[Service]' \
        "ExecStart=$alternate_command" > "$FAKE_SYSTEMD_CAT"
    capture_operator inventory-legacy
    [[ $RUN_STATUS -ne 0 ]] || fail 'inventory accepted ExecStart observation A with cat snapshot B'
    [[ ! -e $TEST_STATE_HOME/fluxibri/pi/legacy-autostart.json ]] || \
        fail 'A-to-B systemd observation race sealed an inventory'

    setup_case
    seed_valid_config
    seed_legacy_fixtures
    /usr/bin/rm -rf "$TEST_CONFIG_HOME/autostart"
    printf 'none\n' > "$FAKE_CRONTAB_MODE"
    alternate_command="$TEST_HOME/pi-agent/start-pi-agent"
    printf '%s\n' \
        '[Unit]' \
        'Description=Changed during observation' \
        '[Service]' \
        "ExecStart=$alternate_command" > "$FAKE_SYSTEMD_CAT_AFTER"
    capture_operator inventory-legacy
    [[ $RUN_STATUS -ne 0 ]] || fail 'inventory accepted systemd cat output that changed around ExecStart observation'
    [[ ! -e $TEST_STATE_HOME/fluxibri/pi/legacy-autostart.json ]] || \
        fail 'drifting systemd cat snapshots produced an inventory'

    setup_case
    seed_valid_config
    seed_legacy_fixtures
    /usr/bin/rm -rf "$TEST_CONFIG_HOME/autostart"
    printf 'none\n' > "$FAKE_CRONTAB_MODE"
    capture_operator inventory-legacy
    assert_status 0 'exact systemd snapshot binding fixture'
    inventory="$TEST_STATE_HOME/fluxibri/pi/legacy-autostart.json"
    /usr/bin/cp "$inventory" "$inventory_original"
    alternate_command="$TEST_HOME/pi-agent/start-pi-agent"
    /usr/bin/jq --arg launch "$alternate_command" '
        (.entries[] | select(.type == "systemd-user-unit") | .launchCommand) = $launch
    ' "$inventory" > "$inventory_tampered"
    /usr/bin/mv "$inventory_tampered" "$inventory"
    capture_operator inventory-legacy
    [[ $RUN_STATUS -ne 0 ]] || fail 'existing inventory accepted a launchCommand not bound to its sealed snapshot'
    /usr/bin/cmp -s "$inventory_original" "$inventory" && \
        fail 'tampered inventory fixture did not change launchCommand'

    setup_case
    seed_valid_config
    seed_legacy_fixtures
    /usr/bin/rm -rf "$TEST_CONFIG_HOME/autostart"
    printf 'none\n' > "$FAKE_CRONTAB_MODE"
    printf '%s\n' \
        '[Unit]' \
        'Description=Ambiguous effective commands' \
        '[Service]' \
        'ExecStart=/usr/bin/true' \
        "ExecStart=$LEGACY_COMMAND" > "$FAKE_SYSTEMD_CAT"
    printf '{ path=/usr/bin/true ; argv[]=/usr/bin/true ; ignore_errors=no ; } { path=%s ; argv[]=%s ; ignore_errors=no ; }\n' \
        "$LEGACY_COMMAND" "$LEGACY_COMMAND" > "$FAKE_SYSTEMD_EFFECTIVE_EXECSTART"
    capture_operator inventory-legacy
    [[ $RUN_STATUS -ne 0 ]] || fail 'inventory silently skipped multiple effective ExecStart serializations with a later legacy command'
    [[ ! -e $TEST_STATE_HOME/fluxibri/pi/legacy-autostart.json ]] || \
        fail 'ambiguous multiple ExecStart commands produced an inventory'
    case_pass 'systemd launch command is uniquely and exactly bound to one stable cat snapshot'
}

case_legacy_wrapper_inventory_contract() {
    local inventory
    local variant
    local wrapped_command
    local -a variants=(
        bash-options
        bash-command-string
        clean-env
        nohup-option-terminator
    )

    case_start 'legacy wrapper options remain command-bearing across systemd, desktop, and cron'
    for variant in "${variants[@]}"; do
        setup_case
        seed_valid_config
        case "$variant" in
            bash-options)
                wrapped_command="/usr/bin/bash -lc $TEST_HOME/pi-agent/boot.sh"
                ;;
            bash-command-string)
                wrapped_command="/usr/bin/bash -lc 'exec $TEST_HOME/pi-agent/boot.sh --foreground'"
                ;;
            clean-env)
                wrapped_command="/usr/bin/env -i FOO=bar $TEST_HOME/pi-agent/boot.sh"
                ;;
            nohup-option-terminator)
                wrapped_command="/usr/bin/nohup -- $TEST_HOME/pi-agent/boot.sh"
                ;;
        esac
        LEGACY_COMMAND=$wrapped_command
        seed_legacy_fixtures
        inventory="$TEST_STATE_HOME/fluxibri/pi/legacy-autostart.json"

        capture_operator inventory-legacy
        assert_status 0 "wrapper inventory: $variant"
        if ! /usr/bin/jq -e --arg launch "$wrapped_command" '
            (.entries | length == 3) and
            ([.entries[].type] | sort == ["crontab", "desktop-autostart", "systemd-user-unit"]) and
            all(.entries[]; .launchCommand == $launch)
        ' "$inventory" >/dev/null; then
            /usr/bin/jq . "$inventory" >&2 || true
            fail "$variant was not classified on all three launch surfaces"
        fi
    done
    case_pass 'legacy wrapper options remain command-bearing across systemd, desktop, and cron'
}

case_desktop_snapshot_race_contract() {
    local inventory
    local content_path

    case_start 'desktop enablement and launch command stay bound to one stable sidecar snapshot'
    setup_case
    seed_valid_config
    seed_legacy_fixtures
    /usr/bin/rm -rf "$TEST_CONFIG_HOME/systemd"
    printf 'none\n' > "$FAKE_CRONTAB_MODE"
    printf 'desktop-after-enablement\n' > "$CORRUPT_STAGING_MODE"
    printf '%s\n' "$FAKE_DESKTOP" > "$SOURCE_MUTATION_TARGET"
    inventory="$TEST_STATE_HOME/fluxibri/pi/legacy-autostart.json"

    capture_operator inventory-legacy
    [[ $(<"$SOURCE_HASH_OVERRIDE") == desktop-mutated ]] || \
        fail 'desktop snapshot race fixture did not mutate evidence after enablement inspection'
    if [[ $RUN_STATUS -eq 0 ]]; then
        content_path=$(/usr/bin/jq -r '.entries[0].contentPath' "$inventory")
        /usr/bin/jq -e '
            (.entries | length == 1) and
            .entries[0].type == "desktop-autostart" and
            .entries[0].enabled == false
        ' "$inventory" >/dev/null || \
            fail 'desktop inventory enablement contradicts its concurrently changed sidecar'
        /usr/bin/grep -Eqi '^[[:space:]]*Hidden[[:space:]]*=[[:space:]]*true[[:space:]]*$' \
            "$TEST_STATE_HOME/fluxibri/pi/$content_path" || \
            fail 'desktop race success did not preserve the matching disabled sidecar'
    else
        [[ ! -e $inventory ]] || fail 'desktop snapshot race failed after publishing an inventory'
    fi
    case_pass 'desktop enablement and launch command stay bound to one stable sidecar snapshot'
}

case_inventory_contract() {
    local inventory
    local original_copy="$TEST_TMP/legacy-original.json"
    local original_stat
    local second_stat
    local original_sha
    local second_sha
    local unit_sha
    local desktop_sha
    local crontab_sha
    local crontab_id
    local effective_launch
    local mismatched_copy="$TEST_TMP/legacy-host-mismatch.json"
    local race_source

    case_start 'legacy inventory snapshots fake systemd/crontab/autostart once with create-exclusive semantics'
    setup_case
    seed_valid_config
    seed_legacy_fixtures
    inventory="$TEST_STATE_HOME/fluxibri/pi/legacy-autostart.json"
    unit_sha=$(/usr/bin/sha256sum "$FAKE_SYSTEMD_CAT")
    unit_sha=${unit_sha%% *}
    desktop_sha=$(/usr/bin/sha256sum "$FAKE_DESKTOP")
    desktop_sha=${desktop_sha%% *}
    crontab_sha=$(/usr/bin/sha256sum "$FAKE_CRONTAB")
    crontab_sha=${crontab_sha%% *}
    crontab_id="@reboot $LEGACY_COMMAND"
    effective_launch=$LEGACY_COMMAND

    clear_command_log
    capture_operator inventory-legacy
    assert_status 0 'first inventory-legacy'
    [[ -f $inventory ]] || fail "inventory-legacy did not create: $inventory"
    if ! /usr/bin/jq -e \
        --arg unit_sha "$unit_sha" \
        --arg desktop_sha "$desktop_sha" \
        --arg crontab_sha "$crontab_sha" \
        --arg unit_id "$LEGACY_UNIT_ID" \
        --arg unit_source "systemctl --user cat $LEGACY_UNIT_ID" \
        --arg unit_launch "$effective_launch" \
        --arg desktop_id "$LEGACY_DESKTOP_ID" \
        --arg desktop_source "$FAKE_DESKTOP" \
        --arg crontab_id "$crontab_id" '
        .schemaVersion == 2 and
        (.capturedAt | type == "string" and length > 0) and
        .host == "fixture-host" and
        (.entries | type == "array" and length == 3) and
        ([.entries[].type] | sort == ["crontab", "desktop-autostart", "systemd-user-unit"]) and
        (all(.entries[]; (.id | type == "string" and length > 0))) and
        (all(.entries[]; (.source | type == "string" and length > 0))) and
        (all(.entries[]; (.launchCommand | type == "string" and length > 0))) and
        (all(.entries[]; (.enabled | type == "boolean"))) and
        (all(.entries[]; (.active | type == "boolean"))) and
        (all(.entries[]; (.contentSha256 | test("^[0-9a-f]{64}$")))) and
        (any(.entries[];
            .type == "systemd-user-unit" and
            .id == $unit_id and
            .source == $unit_source and
            .launchCommand == $unit_launch and
            .enabled == true and
            .active == true and
            .contentSha256 == $unit_sha
        )) and
        (any(.entries[];
            .type == "desktop-autostart" and
            .id == $desktop_id and
            .source == $desktop_source and
            .launchCommand == $crontab_id[8:] and
            .enabled == true and
            .active == false and
            .contentSha256 == $desktop_sha
        )) and
        (any(.entries[];
            .type == "crontab" and
            .id == $crontab_id and
            .source == "crontab -l" and
            .launchCommand == $crontab_id[8:] and
            .enabled == true and
            .active == false and
            .contentSha256 == $crontab_sha
        ))
    ' "$inventory" >/dev/null; then
        /usr/bin/jq . "$inventory" >&2 || true
        fail 'legacy inventory schema or fixture evidence is invalid'
    fi
    assert_no_external_autostart_mutation 'first inventory-legacy'

    /usr/bin/cp "$inventory" "$original_copy"
    original_stat=$(/usr/bin/stat -c '%i|%s|%Y|%y' "$inventory")
    original_sha=$(/usr/bin/sha256sum "$inventory")
    original_sha=${original_sha%% *}

    printf '\n# changed after the original snapshot\n' >> "$FAKE_UNIT"
    printf '\n# changed after the original snapshot\n' >> "$FAKE_DESKTOP"
    printf '@reboot %s.changed\n' "$LEGACY_COMMAND" > "$FAKE_CRONTAB"
    clear_command_log
    capture_operator inventory-legacy
    assert_status 0 'second inventory-legacy'
    assert_no_external_autostart_mutation 'second inventory-legacy'
    second_stat=$(/usr/bin/stat -c '%i|%s|%Y|%y' "$inventory")
    second_sha=$(/usr/bin/sha256sum "$inventory")
    second_sha=${second_sha%% *}
    [[ $second_stat == "$original_stat" ]] || fail 'second inventory-legacy replaced or rewrote the original snapshot'
    [[ $second_sha == "$original_sha" ]] || fail 'second inventory-legacy changed original snapshot bytes'
    /usr/bin/cmp -s "$original_copy" "$inventory" || fail 'second inventory-legacy changed original snapshot content'

    /usr/bin/jq '.host = "different-host"' "$inventory" > "$mismatched_copy"
    /usr/bin/mv "$mismatched_copy" "$inventory"
    /usr/bin/cp "$inventory" "$original_copy"
    clear_command_log
    capture_operator inventory-legacy
    [[ $RUN_STATUS -ne 0 ]] || fail 'inventory-legacy accepted an existing snapshot captured on a different host'
    assert_no_external_autostart_mutation 'host-mismatched inventory-legacy'
    assert_contains "${RUN_COMBINED,,}" 'host' 'inventory-legacy host validation'
    /usr/bin/cmp -s "$original_copy" "$inventory" || fail 'inventory-legacy overwrote a host-mismatched create-exclusive snapshot'

    /usr/bin/jq \
        '.host = "fixture-host" | .schemaVersion = 999' \
        "$inventory" > "$mismatched_copy"
    /usr/bin/mv "$mismatched_copy" "$inventory"
    /usr/bin/cp "$inventory" "$original_copy"
    clear_command_log
    capture_operator inventory-legacy
    [[ $RUN_STATUS -ne 0 ]] || fail 'inventory-legacy accepted an existing snapshot with an unsupported schema'
    assert_no_external_autostart_mutation 'schema-mismatched inventory-legacy'
    assert_contains "${RUN_COMBINED,,}" 'schema' 'inventory-legacy schema validation'
    /usr/bin/cmp -s "$original_copy" "$inventory" || fail 'inventory-legacy overwrote a schema-mismatched create-exclusive snapshot'

    setup_case
    seed_valid_config
    seed_legacy_fixtures
    inventory="$TEST_STATE_HOME/fluxibri/pi/legacy-autostart.json"
    race_source="$CASE_ROOT/racing-inventory.json"
    printf '%s\n' \
        '{' \
        '  "schemaVersion": 2,' \
        '  "capturedAt": "2026-08-29T12:34:56Z",' \
        '  "host": "fixture-host",' \
        '  "entries": []' \
        '}' > "$race_source"
    RACE_INVENTORY_TARGET="$inventory"
    RACE_INVENTORY_SOURCE="$race_source"
    clear_command_log
    capture_operator inventory-legacy
    assert_status 0 'racing inventory-legacy publication'
    assert_no_external_autostart_mutation 'racing inventory-legacy publication'
    [[ -f $inventory ]] || fail 'inventory-legacy race fixture did not publish a competing snapshot'
    /usr/bin/cmp -s "$race_source" "$inventory" || {
        /usr/bin/diff -u "$race_source" "$inventory" >&2 || true
        fail 'inventory-legacy overwrote a snapshot created concurrently during first publication'
    }
    case_pass 'legacy inventory snapshots fake systemd/crontab/autostart once with create-exclusive semantics'
}

case_rollback_dry_run_contract() {
    local before="$TEST_TMP/rollback-before"
    local after="$TEST_TMP/rollback-after"
    local expected_managed="$TEST_TMP/rollback-expected-managed"
    local actual_managed="$TEST_TMP/rollback-actual-managed"
    local expected_legacy="$TEST_TMP/rollback-expected-legacy"
    local actual_legacy="$TEST_TMP/rollback-actual-legacy"
    local -a targets=()

    case_start 'rollback --dry-run reports managed targets and the captured legacy autostart state without mutation'
    setup_case
    seed_legacy_fixtures
    capture_operator install
    assert_status 0 'rollback fixture install'
    clear_command_log
    capture_operator inventory-legacy
    assert_status 0 'rollback fixture inventory'
    assert_no_external_autostart_mutation 'rollback fixture inventory'

    # Live state now contradicts the immutable snapshot. Dry-run must report
    # the captured original, never re-read these changed fixtures as truth.
    printf 'disabled\n' > "$FAKE_SYSTEMD_ENABLED_STATE"
    printf 'inactive\n' > "$FAKE_SYSTEMD_ACTIVE_STATE"
    printf '%s\n' \
        '[Unit]' \
        'Description=Changed after inventory' \
        '[Service]' \
        "ExecStart=$LEGACY_COMMAND.changed" \
        > "$FAKE_UNIT"
    printf '%s\n' \
        '[Desktop Entry]' \
        'Type=Application' \
        'Name=Changed after inventory' \
        "Exec=$LEGACY_COMMAND.changed" \
        'X-GNOME-Autostart-enabled=false' \
        > "$FAKE_DESKTOP"
    printf '@reboot %s.changed\n' "$LEGACY_COMMAND" > "$FAKE_CRONTAB"
    mapfile -t targets < <(local_pi_install_targets)
    snapshot_runtime "$before"
    clear_command_log
    capture_operator rollback --dry-run
    assert_status 0 'rollback --dry-run'
    printf '%s\n' "${targets[@]}" | LC_ALL=C /usr/bin/sort > "$expected_managed"
    printf '%s\n' "$RUN_STDOUT" | /usr/bin/awk -F '\t' \
        '$1 == "managed-file" && NF == 2 { print $2 }' | \
        LC_ALL=C /usr/bin/sort > "$actual_managed"
    if ! /usr/bin/cmp -s "$expected_managed" "$actual_managed"; then
        /usr/bin/diff -u "$expected_managed" "$actual_managed" >&2 || true
        printf 'rollback stdout:\n%s\n' "$RUN_STDOUT" >&2
        fail 'rollback --dry-run managed-file records are not the exact installed target set'
    fi

    printf 'legacy-entry\tsystemd-user-unit\t%s\tsource=systemctl --user cat %s\tenabled=true\tactive=true\n' \
        "$LEGACY_UNIT_ID" "$LEGACY_UNIT_ID" > "$expected_legacy"
    printf 'legacy-entry\tdesktop-autostart\t%s\tsource=%s\tenabled=true\tactive=false\n' \
        "$LEGACY_DESKTOP_ID" "$FAKE_DESKTOP" >> "$expected_legacy"
    printf 'legacy-entry\tcrontab\t@reboot %s\tsource=crontab -l\tenabled=true\tactive=false\n' \
        "$LEGACY_COMMAND" >> "$expected_legacy"
    LC_ALL=C /usr/bin/sort -o "$expected_legacy" "$expected_legacy"
    printf '%s\n' "$RUN_STDOUT" | /usr/bin/awk -F '\t' \
        '$1 == "legacy-entry" { print }' | \
        LC_ALL=C /usr/bin/sort > "$actual_legacy"
    if ! /usr/bin/cmp -s "$expected_legacy" "$actual_legacy"; then
        /usr/bin/diff -u "$expected_legacy" "$actual_legacy" >&2 || true
        printf 'rollback stdout:\n%s\n' "$RUN_STDOUT" >&2
        fail 'rollback --dry-run legacy-entry records are not the exact immutable three-entry snapshot'
    fi
    snapshot_runtime "$after"
    /usr/bin/cmp -s "$before" "$after" || fail 'rollback --dry-run changed the isolated HOME/XDG filesystem'
    assert_no_mutating_calls 'rollback --dry-run'
    case_pass 'rollback --dry-run reports managed targets and the captured legacy autostart state without mutation'
}

case_invalid_config_contract() {
    local before="$TEST_TMP/invalid-config-before"
    local after="$TEST_TMP/invalid-config-after"
    local config
    local evaluation_sentinel

    case_start 'unknown and invalid configuration exits 2 before any mutation or shell evaluation'
    setup_case
    seed_valid_config
    config="$TEST_CONFIG_HOME/fluxibri/pi-agent.env"
    evaluation_sentinel="$CASE_ROOT/config-was-evaluated"
    printf 'FLUXIBRI_LOCAL_UNKNOWN=$(touch %s)\n' "$evaluation_sentinel" >> "$config"
    snapshot_runtime "$before"
    clear_command_log
    capture_operator start
    assert_status 2 'unknown config key'
    assert_contains "$RUN_COMBINED" 'FLUXIBRI_LOCAL_UNKNOWN' 'unknown config key'
    [[ ! -e $evaluation_sentinel ]] || fail 'unknown configuration value was evaluated as shell code'
    snapshot_runtime "$after"
    /usr/bin/cmp -s "$before" "$after" || fail 'unknown config key mutated isolated state before exit 2'
    assert_no_mutating_calls 'unknown config key'

    setup_case
    seed_valid_config
    config="$TEST_CONFIG_HOME/fluxibri/pi-agent.env"
    /usr/bin/sed -i \
        's/^FLUXIBRI_LOCAL_THREADS=.*$/FLUXIBRI_LOCAL_THREADS=ten/' \
        "$config"
    snapshot_runtime "$before"
    clear_command_log
    capture_operator install
    assert_status 2 'invalid numeric config value'
    assert_contains "$RUN_COMBINED" 'FLUXIBRI_LOCAL_THREADS' 'invalid numeric config value'
    snapshot_runtime "$after"
    /usr/bin/cmp -s "$before" "$after" || fail 'invalid numeric config mutated isolated state before exit 2'
    assert_no_mutating_calls 'invalid numeric config value'
    case_pass 'unknown and invalid configuration exits 2 before any mutation or shell evaluation'
}

case_numeric_bounds_and_profile_contract() {
    local config
    local key
    local before="$TEST_TMP/config-bounds-before"
    local after="$TEST_TMP/config-bounds-after"
    local -a numeric_keys=(
        FLUXIBRI_LOCAL_LLAMA_PORT
        FLUXIBRI_LOCAL_CONTEXT_SIZE
        FLUXIBRI_LOCAL_CONTEXT_RESERVE
        FLUXIBRI_LOCAL_CONTEXT_KEEP
        FLUXIBRI_LOCAL_THREADS
        FLUXIBRI_LOCAL_BUILD_JOBS
        FLUXIBRI_LOCAL_PARALLEL
        FLUXIBRI_LOCAL_GPU_LAYERS
        FLUXIBRI_LOCAL_BATCH_SIZE
        FLUXIBRI_LOCAL_UBATCH_SIZE
        FLUXIBRI_LOCAL_SLEEP_IDLE_SECONDS
        FLUXIBRI_LOCAL_MIN_MEM_AVAILABLE_MIB
        FLUXIBRI_LOCAL_MAX_SWAP_GROWTH_MIB
    )
    local mismatch
    local key_name
    local -a stable_contract_mismatches=(
        'FLUXIBRI_LOCAL_CONTEXT_SIZE=1048576'
        'FLUXIBRI_LOCAL_CONTEXT_RESERVE=4097'
        'FLUXIBRI_LOCAL_CONTEXT_KEEP=8193'
        'FLUXIBRI_LOCAL_MODEL_SOURCE_ID=unsloth/Other-GGUF:UD-Q4_K_M'
        'FLUXIBRI_LOCAL_MODEL_ID=Other-Model-UD-Q4_K_M'
        'FLUXIBRI_LOCAL_MODEL_FILE=Other-Model-UD-Q4_K_M.gguf'
    )

    case_start 'numeric inputs are bounded before arithmetic and disabled profiles fail closed'
    for key in "${numeric_keys[@]}"; do
        setup_case
        seed_valid_config
        config="$TEST_CONFIG_HOME/fluxibri/pi-agent.env"
        /usr/bin/sed -i \
            "s/^${key}=.*/${key}=999999999999999999999999999999999999999999999999/" \
            "$config"
        snapshot_runtime "$before"
        clear_command_log
        capture_operator status --json
        assert_status 2 "huge numeric value for $key"
        assert_contains "$RUN_COMBINED" "$key" "huge numeric value for $key"
        snapshot_runtime "$after"
        /usr/bin/cmp -s "$before" "$after" || fail "$key mutated state before bounded validation"
        assert_no_mutating_calls "huge numeric value for $key"
    done

    for mismatch in "${stable_contract_mismatches[@]}"; do
        setup_case
        seed_valid_config
        config="$TEST_CONFIG_HOME/fluxibri/pi-agent.env"
        key_name=${mismatch%%=*}
        /usr/bin/sed -i "s#^${key_name}=.*#${mismatch}#" "$config"
        snapshot_runtime "$before"
        clear_command_log
        capture_operator status --json
        assert_status 2 "stable profile mismatch for $key_name"
        assert_contains "$RUN_COMBINED" "$key_name" "stable profile mismatch for $key_name"
        snapshot_runtime "$after"
        /usr/bin/cmp -s "$before" "$after" || \
            fail "$key_name profile mismatch mutated state before exit 2"
        assert_no_mutating_calls "stable profile mismatch for $key_name"
    done

    setup_case
    seed_valid_config
    config="$TEST_CONFIG_HOME/fluxibri/pi-agent.env"
    /usr/bin/sed -i \
        -e 's/^FLUXIBRI_LOCAL_THREADS=.*/FLUXIBRI_LOCAL_THREADS=9/' \
        -e 's/^FLUXIBRI_LOCAL_BUILD_JOBS=.*/FLUXIBRI_LOCAL_BUILD_JOBS=8/' \
        -e 's/^FLUXIBRI_LOCAL_DEVICE=.*/FLUXIBRI_LOCAL_DEVICE=vulkan:0/' \
        "$config"
    capture_operator status --json
    assert_status 0 'stable profile permits host tuning overrides'

    setup_case
    seed_valid_config
    config="$TEST_CONFIG_HOME/fluxibri/pi-agent.env"
    /usr/bin/sed -i \
        's/^FLUXIBRI_LOCAL_PI_PROFILE=stable$/FLUXIBRI_LOCAL_PI_PROFILE=extended/' \
        "$config"
    snapshot_runtime "$before"
    clear_command_log
    capture_operator status --json
    assert_status 2 'disabled extended profile'
    assert_contains "${RUN_COMBINED,,}" 'disabled' 'disabled extended profile'
    snapshot_runtime "$after"
    /usr/bin/cmp -s "$before" "$after" || fail 'disabled profile mutated state before exit 2'
    assert_no_mutating_calls 'disabled extended profile'
    case_pass 'numeric inputs are bounded and enabled profile identity stays catalog-bound'
}

case_managed_path_and_staging_contract() {
    local escape_root
    local outside_file
    local target
    local config
    local source_asset
    local source_before
    local source_after
    local target_id
    local target_ledger
    local before="$TEST_TMP/path-before"
    local after="$TEST_TMP/path-after"

    case_start 'managed targets reject unsafe paths, preserve config, verify staging bytes, and fail closed after commit'

    setup_case
    TEST_CONFIG_HOME="$CASE_ROOT/xdg/config|segment"
    /usr/bin/mkdir -p "$TEST_CONFIG_HOME"
    snapshot_runtime "$before"
    clear_command_log
    capture_operator install --dry-run
    assert_status 2 'pipe-delimited config root dry-run'
    capture_operator install
    assert_status 2 'pipe-delimited config root apply'
    snapshot_runtime "$after"
    /usr/bin/cmp -s "$before" "$after" || fail 'pipe-delimited root caused partial managed mutation'
    assert_no_mutating_calls 'pipe-delimited config root'

    setup_case
    escape_root="$CASE_ROOT/config-escape"
    /usr/bin/mkdir -p "$escape_root"
    printf 'outside-config-sentinel\n' > "$escape_root/sentinel"
    /usr/bin/ln -s "$escape_root" "$TEST_CONFIG_HOME/fluxibri"
    capture_operator install --dry-run
    [[ $RUN_STATUS -ne 0 ]] || fail 'install --dry-run accepted a symlinked config parent'
    [[ ! -e "$escape_root/pi-agent.env" ]] || fail 'install --dry-run wrote config through a symlink component'
    capture_operator install
    [[ $RUN_STATUS -ne 0 ]] || fail 'install accepted a symlinked config parent'
    [[ $(<"$escape_root/sentinel") == outside-config-sentinel ]] || fail 'config symlink escape changed outside bytes'
    [[ ! -e "$escape_root/pi-agent.env" ]] || fail 'install wrote config through a symlink component'

    setup_case
    seed_valid_config
    escape_root="$CASE_ROOT/settings-escape"
    /usr/bin/mkdir -p "$TEST_HOME/.pi/agent" "$escape_root"
    outside_file="$escape_root/settings.json"
    printf 'outside-settings-sentinel\n' > "$outside_file"
    /usr/bin/ln -s "$outside_file" "$TEST_HOME/.pi/agent/settings.json"
    capture_operator install
    [[ $RUN_STATUS -ne 0 ]] || fail 'install accepted a symlinked local-settings target'
    [[ $(<"$outside_file") == outside-settings-sentinel ]] || fail 'settings target symlink changed outside bytes'

    setup_case
    seed_valid_config
    escape_root="$CASE_ROOT/prompt-parent-escape"
    /usr/bin/mkdir -p "$TEST_HOME/.pi" "$escape_root"
    printf 'outside-prompt-sentinel\n' > "$escape_root/sentinel"
    /usr/bin/ln -s "$escape_root" "$TEST_HOME/.pi/agent"
    capture_operator install
    [[ $RUN_STATUS -ne 0 ]] || fail 'install accepted a symlinked prompt/settings parent'
    [[ $(<"$escape_root/sentinel") == outside-prompt-sentinel ]] || fail 'prompt parent symlink changed outside bytes'
    [[ ! -e "$escape_root/settings.json" && ! -e "$escape_root/APPEND_SYSTEM.md" ]] || \
        fail 'install wrote local assets through a symlinked parent'

    setup_case
    seed_valid_config
    escape_root="$CASE_ROOT/safe-escape"
    /usr/bin/mkdir -p "$TEST_DATA_HOME/fluxibri/pi/safe-agent" "$escape_root"
    outside_file="$escape_root/safe.json"
    printf 'outside-safe-sentinel\n' > "$outside_file"
    /usr/bin/ln -s "$outside_file" "$TEST_DATA_HOME/fluxibri/pi/safe-agent/settings.json"
    snapshot_runtime "$before"
    capture_operator install --dry-run
    [[ $RUN_STATUS -ne 0 ]] || fail 'install --dry-run accepted a symlinked late managed target'
    [[ $(<"$outside_file") == outside-safe-sentinel ]] || fail 'install --dry-run changed a symlinked late target'
    capture_operator install
    [[ $RUN_STATUS -ne 0 ]] || fail 'install accepted a symlinked safe-settings target'
    [[ $(<"$outside_file") == outside-safe-sentinel ]] || fail 'safe target symlink changed outside bytes'
    snapshot_runtime "$after"
    /usr/bin/cmp -s "$before" "$after" || \
        fail 'late managed-target symlink was discovered only after earlier assets mutated'

    setup_case
    seed_valid_config
    printf 'managed\n' > "$CORRUPT_STAGING_MODE"
    clear_command_log
    capture_operator install
    [[ $RUN_STATUS -ne 0 ]] || fail 'install published a staging file whose bytes changed after copy'
    target="$TEST_HOME/.pi/agent/settings.json"
    [[ ! -e $target ]] || fail 'install published a corrupt managed staging file'
    if /usr/bin/awk -F '\t' -v target="$target" \
        '$1 == "mv" && $NF == target { found=1 } END { exit !found }' "$COMMAND_LOG"; then
        fail 'install moved a corrupt staging file into place'
    fi

    setup_case
    seed_valid_config
    source_asset="$REPO_ROOT/integrations/pi/settings/local.json"
    source_before=$(/usr/bin/sha256sum "$source_asset")
    source_before=${source_before%% *}
    printf 'source\n' > "$CORRUPT_STAGING_MODE"
    clear_command_log
    capture_operator install
    [[ $RUN_STATUS -ne 0 ]] || \
        fail 'install accepted source bytes that changed across the copy boundary'
    target="$TEST_HOME/.pi/agent/settings.json"
    [[ ! -e $target ]] || fail 'install published a target from a changed source snapshot'
    target_id=$(printf '%s' "$target" | /usr/bin/sha256sum)
    target_id=${target_id%% *}
    target_ledger="$TEST_STATE_HOME/fluxibri/pi/managed-files/${target_id}.json"
    [[ ! -e $target_ledger ]] || fail 'install wrote an ownership ledger coupled to stale source bytes'
    source_after=$(/usr/bin/sha256sum "$source_asset")
    source_after=${source_after%% *}
    [[ $source_after == "$source_before" ]] || fail 'source-change fixture modified the tracked repository asset'

    setup_case
    seed_valid_config
    capture_operator install
    assert_status 0 'post-cmp race fixture install'
    target="$TEST_HOME/.pi/agent/settings.json"
    target_id=$(printf '%s' "$target" | /usr/bin/sha256sum)
    target_id=${target_id%% *}
    target_ledger="$TEST_STATE_HOME/fluxibri/pi/managed-files/${target_id}.json"
    printf '%s\n' "$target" > "$SOURCE_MUTATION_TARGET"
    printf 'target-after-cmp\n' > "$CORRUPT_STAGING_MODE"
    capture_operator install
    [[ $RUN_STATUS -ne 0 ]] || fail 'install reported unchanged after target mutation at cmp-to-ledger boundary'
    [[ $(/usr/bin/stat -c '%s' "$target") -eq 0 ]] || fail 'post-cmp race fixture did not mutate the managed target'
    [[ $(/usr/bin/jq -r '.contentSha256' "$target_ledger") != \
       "$(/usr/bin/sha256sum "$target" | /usr/bin/awk '{ print $1 }')" ]] || \
        fail 'post-cmp race did not create the intended stale-ledger adversarial state'

    setup_case
    seed_valid_config
    config="$TEST_CONFIG_HOME/fluxibri/pi-agent.env"
    target_id=$(printf '%s' "$config" | /usr/bin/sha256sum)
    target_id=${target_id%% *}
    target_ledger="$TEST_STATE_HOME/fluxibri/pi/managed-files/${target_id}.json"
    printf '%s\n' "$config" > "$SOURCE_MUTATION_TARGET"
    printf 'target-after-hash\n' > "$CORRUPT_STAGING_MODE"
    capture_operator install
    [[ $RUN_STATUS -ne 0 ]] || fail 'install reported preserved after config mutation at hash-to-ledger boundary'
    [[ $(/usr/bin/stat -c '%s' "$config") -eq 0 ]] || fail 'post-hash race fixture did not mutate the config target'
    [[ ! -e $target_ledger ]] || \
        fail 'post-hash config race published ownership without first sealing stable origin provenance'

    setup_case
    seed_valid_config
    target="$TEST_HOME/.pi/agent/settings.json"
    target_id=$(printf '%s' "$target" | /usr/bin/sha256sum)
    target_id=${target_id%% *}
    target_ledger="$TEST_STATE_HOME/fluxibri/pi/managed-files/${target_id}.json"
    printf '%s\n' "$target" > "$SOURCE_MUTATION_TARGET"
    printf 'target-after-hash\n' > "$CORRUPT_STAGING_MODE"
    capture_operator install
    [[ $RUN_STATUS -ne 0 ]] || \
        fail 'install accepted target mutation during final ownership validation'
    [[ $(/usr/bin/stat -c '%s' "$target") -eq 0 ]] || \
        fail 'final-validation race fixture did not mutate the managed target'
    [[ -f $target_ledger ]] || \
        fail 'final-validation race fixture did not reach ownership publication'
    [[ $(/usr/bin/jq -r '.contentSha256' "$target_ledger") != \
       "$(/usr/bin/sha256sum "$target" | /usr/bin/awk '{ print $1 }')" ]] || \
        fail 'final-validation race did not create the intended stale-ledger state'

    setup_case
    seed_valid_config
    target="$TEST_HOME/.pi/agent/settings.json"
    /usr/bin/mkdir -p "$(/usr/bin/dirname "$target")"
    printf 'observed-foreign-payload-a\n' > "$target"
    printf '%s\n' "$target" > "$SOURCE_MUTATION_TARGET"
    printf 'target-before-mv\n' > "$CORRUPT_STAGING_MODE"
    capture_operator install
    [[ $RUN_STATUS -ne 0 ]] || fail 'install overwrote a concurrent target update after backing up stale bytes'
    /usr/bin/grep -qx 'concurrent-target-payload-b' "$target" || \
        fail 'install did not preserve the concurrent target update when replacement validation failed'
    [[ $(/usr/bin/grep -R -l -x 'observed-foreign-payload-a' \
        "$TEST_STATE_HOME/fluxibri/pi/managed-backups" 2>/dev/null | /usr/bin/wc -l) -eq 1 ]] || \
        fail 'install did not retain exactly one backup of the originally observed foreign target'

    setup_case
    seed_valid_config
    target="$TEST_HOME/.pi/agent/settings.json"
    /usr/bin/mkdir -p "$TEST_HOME/.pi/agent"
    printf 'observed-foreign-payload-a\n' > "$target"
    printf '%s\n' "$target" > "$SOURCE_MUTATION_TARGET"
    printf 'target-at-publication\n' > "$CORRUPT_STAGING_MODE"
    capture_operator install
    [[ $RUN_STATUS -ne 0 ]] || \
        fail 'install overwrote a concurrent target update at the publication boundary'
    /usr/bin/grep -qx 'concurrent-target-payload-b' "$target" || \
        fail 'publication-boundary race did not restore the displaced concurrent target'
    if /usr/bin/find "$TEST_HOME/.pi/agent" -maxdepth 1 \
        -name '.fluxibri-local-pi.*' -print -quit | /usr/bin/grep -q .; then
        fail 'publication-boundary race left displaced target staging residue'
    fi

    setup_case
    target="$TEST_CONFIG_HOME/fluxibri/pi-agent.env"
    target_id=$(printf '%s' "$target" | /usr/bin/sha256sum)
    target_id=${target_id%% *}
    target_ledger="$TEST_STATE_HOME/fluxibri/pi/managed-files/${target_id}.json"
    printf '%s\n' "$target" > "$SOURCE_MUTATION_TARGET"
    printf 'target-before-mv\n' > "$CORRUPT_STAGING_MODE"
    capture_operator install
    [[ $RUN_STATUS -ne 0 ]] || fail 'install overwrote a target that appeared after the absent snapshot'
    /usr/bin/grep -qx 'concurrent-target-payload-b' "$target" || \
        fail 'install did not preserve the target that appeared before first publication'
    [[ ! -e $target_ledger ]] || \
        fail 'install published ownership for a target that appeared concurrently'

    setup_case
    seed_valid_config
    target="$TEST_HOME/.pi/agent/settings.json"
    target_id=$(printf '%s' "$target" | /usr/bin/sha256sum)
    target_id=${target_id%% *}
    target_ledger="$TEST_STATE_HOME/fluxibri/pi/managed-files/${target_id}.json"
    printf 'chmod-managed\n' > "$CORRUPT_STAGING_MODE"
    capture_operator install
    [[ $RUN_STATUS -ne 0 ]] || fail 'install ignored a managed staging chmod failure'
    [[ ! -e $target ]] || fail 'install published a target after managed staging chmod failed'
    [[ ! -e $target_ledger ]] || fail 'install published ownership after managed staging chmod failed'
    if [[ -d $(/usr/bin/dirname "$target") ]] && \
       /usr/bin/find "$(/usr/bin/dirname "$target")" -maxdepth 1 \
           -name '.fluxibri-local-pi.*' -print -quit | /usr/bin/grep -q .; then
        fail 'install left managed staging residue after chmod failure'
    fi

    setup_case
    seed_valid_config
    capture_operator install
    assert_status 0 'committed mode-drift fixture install'
    target="$TEST_HOME/.pi/agent/settings.json"
    /usr/bin/chmod 0600 "$target"
    snapshot_runtime_logical_state "$before"
    clear_command_log
    capture_operator install
    [[ $RUN_STATUS -ne 0 ]] || fail 'committed installation accepted a local-settings mode drift'
    assert_contains "${RUN_COMBINED,,}" 'ownership evidence' 'committed mode drift rejection'
    snapshot_runtime_logical_state "$after"
    /usr/bin/cmp -s "$before" "$after" ||
        fail 'committed local-settings mode drift rejection changed managed state'
    [[ $(/usr/bin/stat -c '%a' "$target") == 600 ]] ||
        fail 'committed local-settings mode drift rejection changed the externally modified target'
    case_pass 'managed targets reject unsafe paths, preserve config, verify staging bytes, and fail closed after commit'
}

case_preflight_manager_contract() {
    case_start 'preflight verifies the complete tool surface and reachable user manager without sudo'
    setup_case
    /usr/bin/ln -s /usr/bin/true "$FAKE_BIN/ninja"
    cat > "$FAKE_BIN/mv" <<'MV_NO_EXCHANGE'
#!/usr/bin/env bash
set -euo pipefail
{
    printf 'mv'
    for argument in "$@"; do printf '\t%s' "$argument"; done
    printf '\n'
} >> "${FLUXIBRI_TEST_COMMAND_LOG:?}"
if [[ ${1:-} == --help ]]; then
    printf 'Usage: mv SOURCE DEST\n'
    exit 0
fi
exec /usr/bin/mv "$@"
MV_NO_EXCHANGE
    /usr/bin/chmod 0755 "$FAKE_BIN/mv"
    clear_command_log
    capture_operator preflight
    [[ $RUN_STATUS -ne 0 ]] || fail 'preflight accepted mv without atomic exchange support'
    assert_contains "${RUN_COMBINED,,}" 'atomic exchange' 'mv capability preflight'
    assert_no_mutating_calls 'mv capability preflight'

    setup_case
    /usr/bin/ln -s /usr/bin/true "$FAKE_BIN/ninja"
    printf 'manager\n' > "$FAKE_SYSTEMCTL_FAILURE_MODE"
    clear_command_log
    capture_operator preflight
    [[ $RUN_STATUS -ne 0 ]] || fail 'preflight accepted an unreachable systemd user manager'
    assert_contains "${RUN_COMBINED,,}" 'user manager' 'unreachable user manager preflight'
    [[ ! -e $SUDO_SENTINEL ]] || fail 'preflight invoked sudo for the user manager'
    assert_no_mutating_calls 'unreachable user manager preflight'

    printf 'none\n' > "$FAKE_SYSTEMCTL_FAILURE_MODE"
    clear_command_log
    capture_operator preflight
    assert_status 0 'complete preflight'
    assert_no_mutating_calls 'complete preflight'
    [[ ! -e $SUDO_SENTINEL ]] || fail 'complete preflight invoked sudo'
    case_pass 'preflight verifies the complete tool surface and reachable user manager without sudo'
}

case_mutator_dry_run_contract() {
    local command_name
    local before="$TEST_TMP/mutator-dry-before"
    local after="$TEST_TMP/mutator-dry-after"
    local -a future_mutators=(
        retire-legacy
    )
    # install-deps, build-llama, download-model, test and benchmark are implemented. None of
    # them accepts --dry-run: they report package list, perform explicit
    # operator actions, or require --profile.
    local -a implemented_mutators=(
        install-deps
        build-llama
        download-model
        test
        benchmark
    )

    case_start 'all pending local-stack mutators support non-mutating dry-run behavior'
    setup_case
    seed_valid_config
    for command_name in start stop; do
        snapshot_runtime "$before"
        clear_command_log
        capture_operator "$command_name" --dry-run
        assert_status 0 "$command_name --dry-run"
        assert_contains "${RUN_COMBINED,,}" 'would' "$command_name --dry-run"
        snapshot_runtime "$after"
        /usr/bin/cmp -s "$before" "$after" || fail "$command_name --dry-run changed isolated state"
        assert_no_mutating_calls "$command_name --dry-run"
    done

    snapshot_runtime "$before"
    clear_command_log
    capture_operator inventory-legacy --dry-run
    assert_status 0 'inventory-legacy --dry-run'
    assert_contains "${RUN_COMBINED,,}" 'would' 'inventory-legacy --dry-run'
    snapshot_runtime "$after"
    /usr/bin/cmp -s "$before" "$after" || fail 'inventory-legacy --dry-run changed isolated state'
    assert_no_mutating_calls 'inventory-legacy --dry-run'

    for command_name in "${future_mutators[@]}"; do
        snapshot_runtime "$before"
        clear_command_log
        capture_operator "$command_name" --dry-run
        assert_nonzero_not_usage "$command_name --dry-run"
        assert_contains "${RUN_COMBINED,,}" 'not installed' "$command_name --dry-run"
        snapshot_runtime "$after"
        /usr/bin/cmp -s "$before" "$after" || fail "$command_name --dry-run mutated state"
        assert_no_mutating_calls "$command_name --dry-run"
    done

    for command_name in "${implemented_mutators[@]}"; do
        snapshot_runtime "$before"
        clear_command_log
        capture_operator "$command_name" --dry-run
        assert_status 2 "$command_name --dry-run"
        snapshot_runtime "$after"
        /usr/bin/cmp -s "$before" "$after" || fail "$command_name --dry-run mutated state"
        assert_no_mutating_calls "$command_name --dry-run"
    done
    case_pass 'all pending local-stack mutators support non-mutating dry-run behavior'
}

case_inventory_fail_closed_contract() {
    local inventory
    local failure
    local discovery_tool
    local real_unit
    local real_systemd_root

    case_start 'legacy discovery is evidence-based and fails closed on ambiguous command failures'
    for failure in list-unit-files show cat is-enabled is-active; do
        setup_case
        seed_valid_config
        seed_legacy_fixtures
        inventory="$TEST_STATE_HOME/fluxibri/pi/legacy-autostart.json"
        printf '%s\n' "$failure" > "$FAKE_SYSTEMCTL_FAILURE_MODE"
        capture_operator inventory-legacy
        [[ $RUN_STATUS -ne 0 ]] || fail "inventory sealed after systemctl $failure failed"
        [[ ! -e $inventory ]] || fail "inventory was sealed after systemctl $failure failed"
    done

    for discovery_tool in find awk sort grep; do
        setup_case
        seed_valid_config
        seed_legacy_fixtures
        inventory="$TEST_STATE_HOME/fluxibri/pi/legacy-autostart.json"
        write_failing_discovery_tool "$discovery_tool"
        capture_operator inventory-legacy
        [[ $RUN_STATUS -ne 0 ]] || \
            fail "inventory sealed after $discovery_tool discovery processing failed"
        [[ ! -e $inventory ]] || \
            fail "inventory was published after $discovery_tool discovery processing failed"
    done

    setup_case
    seed_valid_config
    seed_legacy_fixtures
    inventory="$TEST_STATE_HOME/fluxibri/pi/legacy-autostart.json"
    printf '%s\n' "$FAKE_SYSTEMD_CAT" > "$SOURCE_MUTATION_TARGET"
    printf 'source-after-evidence\n' > "$CORRUPT_STAGING_MODE"
    capture_operator inventory-legacy
    [[ $RUN_STATUS -ne 0 ]] || \
        fail 'inventory published after systemd source changed between evidence check and sidecar capture'
    [[ ! -e $inventory ]] || \
        fail 'inventory sealed sidecar bytes that no longer contain classified systemd evidence'
    [[ $(/usr/bin/stat -c '%s' "$FAKE_SYSTEMD_CAT") -eq 0 ]] || \
        fail 'source-after-evidence fixture did not mutate the systemd source'

    setup_case
    seed_valid_config
    seed_legacy_fixtures
    inventory="$TEST_STATE_HOME/fluxibri/pi/legacy-autostart.json"
    real_unit="$CASE_ROOT/real-legacy.service"
    /usr/bin/mv "$FAKE_UNIT" "$real_unit"
    /usr/bin/ln -s "$real_unit" "$FAKE_UNIT"
    capture_operator inventory-legacy
    [[ $RUN_STATUS -ne 0 ]] || fail 'inventory accepted a symlink FragmentPath'
    [[ ! -e $inventory ]] || fail 'inventory sealed a symlink FragmentPath as stable source evidence'

    setup_case
    seed_valid_config
    seed_legacy_fixtures
    inventory="$TEST_STATE_HOME/fluxibri/pi/legacy-autostart.json"
    real_systemd_root="$CASE_ROOT/real-systemd"
    /usr/bin/mv "$TEST_CONFIG_HOME/systemd" "$real_systemd_root"
    /usr/bin/ln -s "$real_systemd_root" "$TEST_CONFIG_HOME/systemd"
    capture_operator inventory-legacy
    [[ $RUN_STATUS -ne 0 ]] || fail 'inventory accepted a symlink ancestor in FragmentPath'
    [[ ! -e $inventory ]] || fail 'inventory sealed a FragmentPath with symlink ancestors'

    setup_case
    seed_valid_config
    seed_legacy_fixtures
    inventory="$TEST_STATE_HOME/fluxibri/pi/legacy-autostart.json"
    /usr/bin/ln -s "$FAKE_DESKTOP" "$TEST_CONFIG_HOME/autostart/symlinked.desktop"
    capture_operator inventory-legacy
    [[ $RUN_STATUS -ne 0 ]] || fail 'inventory silently skipped a symlinked *.desktop entry'
    [[ ! -e $inventory ]] || fail 'inventory was published with a symlinked *.desktop entry'

    setup_case
    seed_valid_config
    seed_legacy_fixtures
    inventory="$TEST_STATE_HOME/fluxibri/pi/legacy-autostart.json"
    /usr/bin/mkdir "$TEST_CONFIG_HOME/autostart/directory.desktop"
    capture_operator inventory-legacy
    [[ $RUN_STATUS -ne 0 ]] || fail 'inventory silently skipped a non-regular *.desktop entry'
    [[ ! -e $inventory ]] || fail 'inventory was published with a non-regular *.desktop entry'

    setup_case
    seed_valid_config
    seed_legacy_fixtures
    inventory="$TEST_STATE_HOME/fluxibri/pi/legacy-autostart.json"
    /usr/bin/mv "$TEST_CONFIG_HOME/autostart" "$CASE_ROOT/real-autostart"
    /usr/bin/ln -s "$CASE_ROOT/real-autostart" "$TEST_CONFIG_HOME/autostart"
    capture_operator inventory-legacy
    [[ $RUN_STATUS -ne 0 ]] || fail 'inventory silently skipped a symlinked autostart directory'
    [[ ! -e $inventory ]] || fail 'inventory was published with a symlinked autostart source directory'

    setup_case
    seed_valid_config
    seed_legacy_fixtures
    inventory="$TEST_STATE_HOME/fluxibri/pi/legacy-autostart.json"
    /usr/bin/mv "$TEST_CONFIG_HOME/autostart" "$CASE_ROOT/real-autostart"
    printf 'not-a-directory\n' > "$TEST_CONFIG_HOME/autostart"
    capture_operator inventory-legacy
    [[ $RUN_STATUS -ne 0 ]] || fail 'inventory silently skipped a non-directory autostart path'
    [[ ! -e $inventory ]] || fail 'inventory was published with a non-directory autostart source path'

    setup_case
    seed_valid_config
    seed_legacy_fixtures
    inventory="$TEST_STATE_HOME/fluxibri/pi/legacy-autostart.json"
    printf 'error\n' > "$FAKE_CRONTAB_MODE"
    capture_operator inventory-legacy
    [[ $RUN_STATUS -ne 0 ]] || fail 'inventory sealed after an ambiguous crontab failure'
    [[ ! -e $inventory ]] || fail 'inventory was sealed after an ambiguous crontab failure'

    setup_case
    seed_valid_config
    seed_legacy_fixtures
    inventory="$TEST_STATE_HOME/fluxibri/pi/legacy-autostart.json"
    printf 'none\n' > "$FAKE_CRONTAB_MODE"
    capture_operator inventory-legacy
    assert_status 0 'inventory with explicit no-crontab state'
    /usr/bin/jq -e '
        (.entries | length == 2) and
        (all(.entries[]; .type == "systemd-user-unit" or .type == "desktop-autostart"))
    ' "$inventory" >/dev/null || fail 'explicit no-crontab state was not distinguished from a command error'

    setup_case
    seed_valid_config
    seed_legacy_fixtures
    printf 'Hidden=true\n' >> "$FAKE_DESKTOP"
    printf 'none\n' > "$FAKE_CRONTAB_MODE"
    capture_operator inventory-legacy
    assert_status 0 'inventory hidden desktop'
    /usr/bin/jq -e --arg id "$LEGACY_DESKTOP_ID" '
        any(.entries[]; .type == "desktop-autostart" and .id == $id and .enabled == false)
    ' "$TEST_STATE_HOME/fluxibri/pi/legacy-autostart.json" >/dev/null || \
        fail 'Hidden=true desktop entry was not recorded as disabled'
    case_pass 'legacy discovery is evidence-based and fails closed on ambiguous command failures'
}

case_inventory_schema_contract() {
    local inventory
    local pristine="$TEST_TMP/schema-pristine.json"
    local tampered="$TEST_TMP/schema-tampered.json"
    local expression
    local -a corruptions=(
        '.capturedAt = "race-winner"'
        '.host = "bad\\nhost"'
        '.entries[0].type = "foreign-autostart"'
        '.entries[0].source = "/tmp/not-a-service.txt"'
        '.entries[0].enabled = "yes"'
        '.entries[0].active = 1'
        '.entries[0].contentSha256 = "bad"'
        '.entries[0].contentPath = "../../etc/passwd"'
        '(.entries[] | select(.type == "crontab")).source = "/tmp/crontab"'
        '.entries[0] |= (.type = "crontab" | .id = "@reboot /tmp/pi-agent/boot.sh" | .source = "crontab -l" | .enabled = true | .active = false)'
        '.entries[0].contentPath = .entries[1].contentPath | .entries[0].contentSha256 = .entries[1].contentSha256'
    )

    case_start 'existing legacy inventories require the complete typed and host-bound schema'
    setup_case
    seed_valid_config
    seed_legacy_fixtures
    inventory="$TEST_STATE_HOME/fluxibri/pi/legacy-autostart.json"
    capture_operator inventory-legacy
    assert_status 0 'schema fixture inventory'
    /usr/bin/cp "$inventory" "$pristine"

    for expression in "${corruptions[@]}"; do
        /usr/bin/jq "$expression" "$pristine" > "$tampered"
        /usr/bin/mv "$tampered" "$inventory"
        capture_operator inventory-legacy
        [[ $RUN_STATUS -ne 0 ]] || fail "inventory accepted schema corruption: $expression"
        /usr/bin/cp "$pristine" "$inventory"
    done
    case_pass 'existing legacy inventories require the complete typed and host-bound schema'
}

case_rollback_owner_allowlist_contract() {
    local inventory
    local ledger_root
    local malicious_ledger
    local malicious_id
    local target
    local target_id
    local target_ledger
    local original_ledger="$TEST_TMP/original-owner.json"
    local tampered_ledger="$TEST_TMP/tampered-owner.json"
    local passwd_sha
    local passwd_mode

    case_start 'rollback dry-run validates exact target/source ownership and current bytes before reporting'
    setup_case
    seed_legacy_fixtures
    capture_operator install
    assert_status 0 'rollback ownership fixture install'
    capture_operator inventory-legacy
    assert_status 0 'rollback ownership fixture inventory'
    inventory="$TEST_STATE_HOME/fluxibri/pi/legacy-autostart.json"
    ledger_root="$TEST_STATE_HOME/fluxibri/pi/managed-files"

    malicious_id=$(printf '%s' /etc/passwd | /usr/bin/sha256sum)
    malicious_id=${malicious_id%% *}
    malicious_ledger="$ledger_root/${malicious_id}.json"
    passwd_sha=$(/usr/bin/sha256sum /etc/passwd)
    passwd_sha=${passwd_sha%% *}
    passwd_mode=$(/usr/bin/stat -c '%a' /etc/passwd)
    /usr/bin/jq -n \
        --arg target /etc/passwd \
        --arg sha "$passwd_sha" \
        --arg mode "$passwd_mode" '
        {
            schemaVersion: 1,
            managedBy: "fluxibri-local-pi",
            target: $target,
            source: "config/local/pi-agent.env.example",
            contentSha256: $sha,
            mode: $mode
        }
    ' > "$malicious_ledger"
    capture_operator rollback --dry-run
    [[ $RUN_STATUS -ne 0 ]] || fail 'rollback accepted an injected /etc/passwd ownership record'
    [[ $RUN_STDOUT != *$'managed-file\t/etc/passwd'* ]] || fail 'rollback reported injected /etc/passwd as owned'
    /usr/bin/rm -f "$malicious_ledger"

    target="$TEST_HOME/.pi/agent/settings.json"
    target_id=$(printf '%s' "$target" | /usr/bin/sha256sum)
    target_id=${target_id%% *}
    target_ledger="$ledger_root/${target_id}.json"
    /usr/bin/cp "$target_ledger" "$original_ledger"

    printf 'tampered-after-install\n' >> "$target"
    capture_operator rollback --dry-run
    [[ $RUN_STATUS -ne 0 ]] || fail 'rollback accepted target bytes that no longer match ownership evidence'
    /usr/bin/cp "$REPO_ROOT/integrations/pi/settings/local.json" "$target"
    /usr/bin/chmod 0644 "$target"

    /usr/bin/chmod 0600 "$target"
    capture_operator rollback --dry-run
    [[ $RUN_STATUS -ne 0 ]] || fail 'rollback accepted a target mode that no longer matches ownership evidence'
    /usr/bin/chmod 0644 "$target"

    /usr/bin/jq '.source = "/etc/passwd"' "$original_ledger" > "$tampered_ledger"
    /usr/bin/mv "$tampered_ledger" "$target_ledger"
    capture_operator rollback --dry-run
    [[ $RUN_STATUS -ne 0 ]] || fail 'rollback accepted a source outside the fixed managed-asset allowlist'
    /usr/bin/cp "$original_ledger" "$target_ledger"

    printf 'previous-valid-installed-settings\n' > "$target"
    passwd_sha=$(/usr/bin/sha256sum "$target")
    passwd_sha=${passwd_sha%% *}
    /usr/bin/jq --arg sha "$passwd_sha" '.contentSha256 = $sha' \
        "$original_ledger" > "$tampered_ledger"
    /usr/bin/mv "$tampered_ledger" "$target_ledger"
    capture_operator rollback --dry-run
    assert_status 0 'rollback accepts owned bytes from an earlier tracked source revision'
    /usr/bin/jq -e '.entries | length == 3' "$inventory" >/dev/null || fail 'ownership tests changed immutable inventory'
    case_pass 'rollback dry-run validates exact target/source ownership and current bytes before reporting'
}

case_unimplemented_contract() {
    local command_name
    local before="$TEST_TMP/unimplemented-before"
    local after="$TEST_TMP/unimplemented-after"
    local -a commands=(
        retire-legacy
    )

    # install-deps and build-llama are implemented by Task 9,
    # resolve-lock and download-model by Task 10, and test/benchmark by Task 11.
    # They own dedicated fake-command suites in their respective fixtures.
    case_start 'recognized future commands fail honestly as not installed'
    setup_case
    seed_valid_config
    for command_name in "${commands[@]}"; do
        snapshot_runtime "$before"
        clear_command_log
        capture_operator "$command_name"
        assert_nonzero_not_usage "$command_name"
        assert_contains "${RUN_COMBINED,,}" 'not installed' "$command_name"
        snapshot_runtime "$after"
        /usr/bin/cmp -s "$before" "$after" || fail "$command_name mutated state while unavailable"
        assert_no_mutating_calls "$command_name"
    done
    case_pass 'recognized future commands fail honestly as not installed'
}

case_unknown_command_contract() {
    local before="$TEST_TMP/unknown-command-before"
    local after="$TEST_TMP/unknown-command-after"

    case_start 'unknown commands exit 2 before mutation'
    setup_case
    snapshot_runtime "$before"
    clear_command_log
    capture_operator definitely-not-a-command
    assert_status 2 'unknown command'
    snapshot_runtime "$after"
    /usr/bin/cmp -s "$before" "$after" || fail 'unknown command mutated isolated state'
    assert_no_mutating_calls 'unknown command'
    case_pass 'unknown commands exit 2 before mutation'
}

# Kept separately so the legacy ownership suite remains readable while
# Task 4 exercises an independent, stateful router fixture.
# shellcheck source=tests/ops/local-pi-router-fixture.sh
source "$REPO_ROOT/tests/ops/local-pi-router-fixture.sh"
# Task 5 uses a separate fake user-manager contract instead of changing the
# legacy inventory fixture shared by the earlier operator tests.
# shellcheck source=tests/ops/local-pi-service-fixture.sh
source "$REPO_ROOT/tests/ops/local-pi-service-fixture.sh"
# Task 9 owns a separate fake toolchain contract so host dependency
# installation and the pinned llama.cpp build stay hermetic.
# shellcheck source=tests/ops/local-pi-build-fixture.sh
source "$REPO_ROOT/tests/ops/local-pi-build-fixture.sh"
# Task 10 owns a separate supply-chain contract for Pi and model pinning.
# shellcheck source=tests/ops/local-pi-supply-chain-fixture.sh
source "$REPO_ROOT/tests/ops/local-pi-supply-chain-fixture.sh"
# Task 11 owns the runtime acceptance harness for API, tool-calls, sessions and compaction.
# shellcheck source=tests/ops/local-pi-runtime-fixture.sh
source "$REPO_ROOT/tests/ops/local-pi-runtime-fixture.sh"
# Task 12 owns the safe isolation harness for Gondolin VM, path escapes, and activation receipts.
# shellcheck source=tests/ops/local-pi-safe-fixture.sh
source "$REPO_ROOT/tests/ops/local-pi-safe-fixture.sh"

run_operator_suite() {
    case_start 'operator entrypoint exists before behavior cases run'
    [[ -x "$OPERATOR" ]] || fail "local Pi operator is missing or not executable: $OPERATOR"
    case_pass 'operator entrypoint exists before behavior cases run'

    case_help_contract
    case_preflight_contract
    case_preflight_manager_contract
    case_install_dry_run_contract
    case_install_managed_contract
    case_immutable_managed_origin_contract
    case_managed_origin_transaction_contract
    case_committed_owner_ledger_rejection_contract
    case_managed_path_and_staging_contract
    case_start_stop_contract
    case_mutator_dry_run_contract
    case_status_contract
    case_systemd_effective_inventory_contract
    case_systemd_snapshot_binding_contract
    case_legacy_wrapper_inventory_contract
    case_desktop_snapshot_race_contract
    case_inventory_contract
    case_inventory_fail_closed_contract
    case_inventory_schema_contract
    case_rollback_dry_run_contract
    case_rollback_owner_allowlist_contract
    case_invalid_config_contract
    case_numeric_bounds_and_profile_contract
    case_unimplemented_contract
    case_unknown_command_contract
}

run_router_suite() {
    case_start 'router launcher assets exist before router behavior cases run'
    [[ -x "$REPO_ROOT/integrations/pi/bin/fluxibri-local-llama" ]] || \
        fail 'local llama launcher is missing or not executable'
    [[ -x "$REPO_ROOT/integrations/pi/bin/pi-local" ]] || \
        fail 'local Pi launcher is missing or not executable'
    case_pass 'router launcher assets exist before router behavior cases run'
    case_task4_router_launcher_contract
    case_task5_pi_local_runtime_contract
}

run_safe_suite() {
    case_start 'safe launcher asset exists before safe behavior cases run'
    [[ -x "$REPO_ROOT/integrations/pi/bin/pi-safe" ]] || \
        fail 'safe Pi launcher is missing or not executable'
    case_pass 'safe launcher asset exists before safe behavior cases run'
    case_task4_safe_launcher_contract
    # Task 12 safe isolation: path policy, Gondolin VM, release, reports, receipts
    run_safe_suite_extra
}

run_service_suite() {
    SERVICE_SUITE_RUN_COUNT=$((SERVICE_SUITE_RUN_COUNT + 1))
    case_task5_user_unit_namespace_contract
    case_task5_systemd_escaping_contract
    case_task5_service_installation_contract
    case_task5_service_idempotency_contract
    case_task5_runtime_reconciliation_contract
    case_task5_start_identity_contract
    case_task5_effective_hardening_contract
    case_task5_effective_manager_cardinality_contract
    case_task5_catalog_pair_failure_recovery_contract
    case_task5_catalog_pair_marker_race_contract
    case_task5_committed_pair_cleanup_recovery_contract
    case_task5_catalog_pair_ledger_privacy_contract
    case_task5_enable_provenance_contract
    case_task5_malformed_enable_preparation_contract
    case_task5_enable_rollback_contract
    case_task5_preexisting_enablement_contract
    case_task5_unowned_enablement_state_contract
    case_task5_disabled_links_enablement_contract
    case_task5_make_delegation_contract
}

case "$TEST_SUITE" in
    all)
        run_operator_suite
        run_router_suite
        run_safe_suite
        run_service_suite
        run_build_suite
        run_supply_chain_suite
        run_runtime_suite
        [[ $SERVICE_SUITE_RUN_COUNT -eq 1 ]] || \
            fail 'all selector must run the service suite exactly once'
        ;;
    router) run_router_suite ;;
    safe) run_safe_suite ;;
    service) run_service_suite ;;
    build) run_build_suite ;;
    supply-chain) run_supply_chain_suite ;;
    runtime) run_runtime_suite ;;
esac

printf 'PASS: local Pi operator behavior contract\n'
