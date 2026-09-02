# shellcheck shell=bash
#
# Task 9 build fixture. This file is sourced by test-local-pi.sh after its
# generic isolated-XDG helpers have been defined. It replaces git, cmake, jq,
# apt-get, sudo, and ldd with fakes and stages an explicit absolute shader
# compiler outside the controlled PATH, so host dependency installation and the
# pinned llama.cpp build are testable without root, network, or a real
# toolchain.

BUILD_GLSLC_ROOT=
BUILD_GLSLC_PATH=
BUILD_GLSLC_MODE=
BUILD_GIT_FAILURE=
BUILD_CMAKE_FAILURE=
BUILD_APT_FAILURE=
BUILD_ARTIFACT_MODE=
BUILD_LOCK_SUBSTITUTE=
BUILD_BROKEN_GLSLC_SENTINEL=

task9_pinned_repository() {
    /usr/bin/jq -r '.llamaCpp.repository' \
        "$REPO_ROOT/integrations/pi/runtime.lock.json"
}

task9_pinned_commit() {
    /usr/bin/jq -r '.llamaCpp.commit' \
        "$REPO_ROOT/integrations/pi/runtime.lock.json"
}

task9_build_jobs() {
    /usr/bin/jq -r '.profiles.stable.buildJobs' \
        "$REPO_ROOT/config/local/pi-agent-profiles.json"
}

task9_source_root() {
    printf '%s/fluxibri/pi/sources/llama.cpp' "$TEST_CACHE_HOME"
}

task9_build_dir() {
    printf '%s/fluxibri/pi/build/llama.cpp/%s-vulkan' "$TEST_CACHE_HOME" "$1"
}

task9_bin_dir() {
    printf '%s/fluxibri/pi/llama.cpp/%s/bin' "$TEST_DATA_HOME" "$1"
}

task9_write_lock_substitute() {
    local destination=$1
    shift

    /usr/bin/jq "$@" \
        "$REPO_ROOT/integrations/pi/runtime.lock.json" > "$destination"
    /usr/bin/chmod 0600 "$destination"
}

task9_write_fake_build_binary() {
    local target=$1

    cat > "$target" <<'FAKE_BINARY'
#!/usr/bin/env bash
set -euo pipefail
{
    printf '%s' "${0##*/}"
    for argument in "$@"; do
        printf '\t%s' "$argument"
    done
    printf '\n'
} >> "${FLUXIBRI_TEST_COMMAND_LOG:?}"

mode=none; [[ -r ${FLUXIBRI_TEST_BUILD_ARTIFACT_MODE:?} && ! -d ${FLUXIBRI_TEST_BUILD_ARTIFACT_MODE:?} ]] && mode=$(<"${FLUXIBRI_TEST_BUILD_ARTIFACT_MODE:?}")
lock_substitute=${FLUXIBRI_TEST_BUILD_LOCK_SUBSTITUTE:-}
lock_file="$lock_substitute"
[[ -n $lock_file ]] || lock_file="${FLUXIBRI_TEST_REPO_ROOT:?}/integrations/pi/runtime.lock.json"
expected_commit=$(/usr/bin/jq -r '.llamaCpp.commit' "$lock_file")

case " $* " in
    *' --version '*|*' --version'*)
        # Real llama.cpp prints its version to stderr, not stdout, so the
        # fake must do the same. The verifier captures 2>&1; the fixture would
        # hide the bug if it printed to stdout only.
        [[ $mode != version-mismatch ]] || {
            printf 'version: 6999 (0000000)\n' >&2
            exit 0
        }
        printf 'version: 6999 (%s)\n' "${expected_commit:0:8}" >&2
        printf 'built with cc (Ubuntu 13.3.0) for aarch64-linux-gnu\n' >&2
        exit 0
        ;;
    *' --list-backends '*|*' --list-backends'*)
        # Available backends are also reported on stderr in real builds.
        printf 'Available backends:\n' >&2
        printf '  CPU: fake cpu backend\n' >&2
        [[ $mode == backend-missing-vulkan ]] || printf '  Vulkan0: fake vulkan backend\n' >&2
        exit 0
        ;;
esac

if [[ ${0##*/} == test-backend-ops ]]; then
    token=${!#}
    if [[ $mode == test-skip-all ]]; then
        printf 'Testing 2 devices\n\n'
        printf 'Backend 1/2: CPU\n'
        printf '  Skipping\n'
        printf 'Backend 2/2: Vulkan0\n'
        printf '  Skipping\n'
        printf '\n2/2 backends passed\n'
        printf 'OK\n'
        exit 0
    fi
    if [[ ($mode == test-cpu-fail && $token == CPU) || \
          ($mode == test-vulkan-fail && $token == Vulkan*) ]]; then
        printf 'Testing 2 devices\n\n'
        printf 'Backend 1/2: %s\n' "$token"
        printf '  Backend %s: FAIL\n' "$token"
        printf '\n0/2 backends passed\n'
        printf 'FAIL\n'
        exit 1
    fi
    printf 'Testing 2 devices\n\n'
    printf 'Backend 1/2: %s\n' "$token"
    printf '  Device description: fake device\n'
    printf '  Backend %s: OK\n' "$token"
    printf '\n1/2 backends passed\n'
    printf 'OK\n'
    exit 0
fi

printf 'fake %s: unhandled invocation\n' "${0##*/}" >&2
exit 120
FAKE_BINARY
    /usr/bin/chmod 0755 "$target"
}

setup_task9_build_fixture() {
    local shader_compiler

    setup_case

    BUILD_GLSLC_ROOT="$CASE_ROOT/shader-compiler"
    BUILD_GLSLC_PATH="$BUILD_GLSLC_ROOT/glslc"
    BUILD_GLSLC_MODE="$CASE_ROOT/build-glslc-mode"
    BUILD_GIT_FAILURE="$CASE_ROOT/build-git-failure"
    BUILD_CMAKE_FAILURE="$CASE_ROOT/build-cmake-failure"
    BUILD_APT_FAILURE="$CASE_ROOT/build-apt-failure"
    BUILD_ARTIFACT_MODE="$CASE_ROOT/build-artifact-mode"
    BUILD_BROKEN_GLSLC_SENTINEL="$CASE_ROOT/broken-glslc-invoked"
    BUILD_LOCK_SUBSTITUTE=

    /usr/bin/mkdir -p "$BUILD_GLSLC_ROOT"
    printf 'none\n' > "$BUILD_GLSLC_MODE"
    printf 'none\n' > "$BUILD_GIT_FAILURE"
    printf 'none\n' > "$BUILD_CMAKE_FAILURE"
    printf 'none\n' > "$BUILD_APT_FAILURE"
    printf 'none\n' > "$BUILD_ARTIFACT_MODE"

    # The staged /usr/local/bin/glslc wrapper is modelled by a broken glslc
    # that sits first on the controlled PATH. It must never be selected and
    # never be removed; a successful build proves both.
    cat > "$FAKE_BIN/glslc" <<'BROKEN_GLSLC'
#!/usr/bin/env bash
set -euo pipefail
{
    printf 'glslc'
    for argument in "$@"; do
        printf '\t%s' "$argument"
    done
    printf '\n'
} >> "${FLUXIBRI_TEST_COMMAND_LOG:?}"
printf 'staged broken glslc wrapper was invoked\n' \
    > "${FLUXIBRI_TEST_BUILD_BROKEN_GLSLC_SENTINEL:?}"
printf 'glslc-wrapper: shader flags discarded\n' >&2
exit 1
BROKEN_GLSLC
    /usr/bin/chmod 0755 "$FAKE_BIN/glslc"

    # The verified shader compiler is only reachable through its absolute
    # path, exactly like the real distribution package binary.
    shader_compiler="$BUILD_GLSLC_PATH"
    cat > "$shader_compiler" <<'GLSLC'
#!/usr/bin/env bash
set -euo pipefail
{
    printf '%s' "$0"
    for argument in "$@"; do
        printf '\t%s' "$argument"
    done
    printf '\n'
} >> "${FLUXIBRI_TEST_COMMAND_LOG:?}"

mode=none; [[ -r ${FLUXIBRI_TEST_BUILD_GLSLC_MODE:?} && ! -d ${FLUXIBRI_TEST_BUILD_GLSLC_MODE:?} ]] && mode=$(<"${FLUXIBRI_TEST_BUILD_GLSLC_MODE:?}")
case " $* " in
    *' --version '*|*' --version'*)
        [[ $mode != version-fail ]] || {
            printf 'glslc: injected version failure\n' >&2
            exit 1
        }
        printf 'glslc 1.3.0\n'
        printf 'target: SPIR-V 1.0\n'
        exit 0
        ;;
esac

input=
output=
previous=
for argument in "$@"; do
    if [[ $previous == -o ]]; then
        output=$argument
        previous=
        continue
    fi
    previous=$argument
    case "$argument" in
        -o|-O|--version|-fshader-stage=*|--target-env=*|--target-spv=*) ;;
        *) [[ -n $input ]] || input=$argument ;;
    esac
done

[[ -n $input ]] || {
    printf 'glslc: no input file\n' >&2
    exit 1
}
[[ $mode != probe-fail ]] || {
    printf '%s: error: injected shader compilation failure\n' "$input" >&2
    exit 1
}
[[ -f $input && ! -L $input ]] || {
    printf 'glslc: error: cannot read input: %s\n' "$input" >&2
    exit 1
}
if [[ $mode == probe-empty ]]; then
    : > "$output"
    exit 0
fi
printf 'SPV-fake\n' > "$output"
GLSLC
    /usr/bin/chmod 0755 "$shader_compiler"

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

failure=none; [[ -r ${FLUXIBRI_TEST_BUILD_GIT_FAILURE:?} && ! -d ${FLUXIBRI_TEST_BUILD_GIT_FAILURE:?} ]] && failure=$(<"${FLUXIBRI_TEST_BUILD_GIT_FAILURE:?}")
lock_substitute=${FLUXIBRI_TEST_BUILD_LOCK_SUBSTITUTE:-}
lock_file="$lock_substitute"
[[ -n $lock_file ]] || lock_file="${FLUXIBRI_TEST_REPO_ROOT:?}/integrations/pi/runtime.lock.json"
expected_repository=$(/usr/bin/jq -r '.llamaCpp.repository' "$lock_file")
expected_commit=$(/usr/bin/jq -r '.llamaCpp.commit' "$lock_file")

directory=
declare -a operands=()
while [[ $# -gt 0 ]]; do
    if [[ $1 == -C ]]; then
        directory=$2
        shift 2
        continue
    fi
    operands+=("$1")
    shift
done
[[ ${#operands[@]} -gt 0 ]] || exit 118
subcommand=${operands[0]}

case "$subcommand" in
    clone)
        [[ ${operands[1]-} == --no-checkout ]] || {
            printf 'fake git: clone must not check out a moving branch\n' >&2
            exit 111
        }
        target=${operands[${#operands[@]} - 1]}
        repository=${operands[${#operands[@]} - 2]}
        [[ $failure != clone ]] || {
            printf "fatal: injected clone failure for '%s'\n" "$repository" >&2
            exit 128
        }
        [[ $repository == "$expected_repository" ]] || {
            printf "fatal: repository '%s' does not match the pinned upstream\n" "$repository" >&2
            exit 128
        }
        /usr/bin/mkdir -p "$target/.git"
        printf '%s\n' "$repository" > "$target/.git/origin-url"
        printf 'unborn\n' > "$target/.git/HEAD"
        exit 0
        ;;
    checkout)
        [[ ${operands[1]-} == --detach ]] || {
            printf 'fake git: checkout must detach HEAD\n' >&2
            exit 112
        }
        commit=${operands[2]-}
        [[ $failure != checkout ]] || {
            printf "fatal: injected checkout failure for '%s'\n" "$commit" >&2
            exit 1
        }
        [[ $commit == "$expected_commit" ]] || {
            printf "fatal: reference is not a tree: %s\n" "$commit" >&2
            exit 1
        }
        [[ -n $directory && -d $directory/.git ]] || {
            printf 'fake git: checkout outside a repository\n' >&2
            exit 113
        }
        printf '%s\n' "$commit" > "$directory/.git/HEAD"
        printf 'cmake_minimum_required(VERSION 3.14)\n' > "$directory/CMakeLists.txt"
        printf 'project(fake-llama-cpp)\n' >> "$directory/CMakeLists.txt"
        exit 0
        ;;
    config)
        [[ ${operands[1]-} == --get && ${operands[2]-} == remote.origin.url ]] || exit 114
        [[ -f "$directory/.git/origin-url" ]] || exit 1
        if [[ $failure == remote-mismatch ]]; then
            printf 'https://example.invalid/foreign/llama.cpp.git\n'
            exit 0
        fi
        /usr/bin/cat "$directory/.git/origin-url"
        exit 0
        ;;
    rev-parse)
        [[ ${operands[1]-} == HEAD ]] || exit 115
        [[ -f "$directory/.git/HEAD" ]] || exit 128
        if [[ $failure == head-mismatch ]]; then
            printf '0000000000000000000000000000000000000000\n'
            exit 0
        fi
        /usr/bin/cat "$directory/.git/HEAD"
        exit 0
        ;;
    status)
        [[ ${operands[1]-} == --porcelain ]] || exit 116
        /usr/bin/cat "$directory/.git/status-extra" 2>/dev/null || true
        exit 0
        ;;
    submodule)
        [[ ${operands[1]-} == status ]] || exit 117
        /usr/bin/cat "$directory/.git/submodule-extra" 2>/dev/null || true
        exit 0
        ;;
esac

printf 'fake git: unsupported subcommand: %s\n' "$subcommand" >&2
exit 118
GIT
    /usr/bin/chmod 0755 "$FAKE_BIN/git"

    /usr/bin/rm -f "$FAKE_BIN/cmake"
    cat > "$FAKE_BIN/cmake" <<'CMAKE'
#!/usr/bin/env bash
set -euo pipefail
{
    printf 'cmake'
    for argument in "$@"; do
        printf '\t%s' "$argument"
    done
    printf '\n'
} >> "${FLUXIBRI_TEST_COMMAND_LOG:?}"

failure=none; [[ -r ${FLUXIBRI_TEST_BUILD_CMAKE_FAILURE:?} && ! -d ${FLUXIBRI_TEST_BUILD_CMAKE_FAILURE:?} ]] && failure=$(<"${FLUXIBRI_TEST_BUILD_CMAKE_FAILURE:?}")

if [[ ${1:-} == --build ]]; then
    build_dir=${2:-}
    shift 2
    [[ $failure != build ]] || {
        printf 'ninja: build stopped: injected build failure\n' >&2
        exit 1
    }
    [[ -n $build_dir && -d $build_dir ]] || {
        printf 'cmake: missing build directory\n' >&2
        exit 121
    }
    declare -a targets=()
    jobs=
    mode=
    for argument in "$@"; do
        case "$argument" in
            --target) mode=target ;;
            -j) mode=jobs ;;
            -*) mode= ;;
            *)
                case "$mode" in
                    target) targets+=("$argument") ;;
                    jobs)
                        jobs=$argument
                        mode=
                        ;;
                esac
                ;;
        esac
    done
    [[ ${#targets[@]} -gt 0 ]] || {
        printf 'cmake: no build targets\n' >&2
        exit 122
    }
    /usr/bin/mkdir -p "$build_dir/bin"
    {
        for target in "${targets[@]}"; do
            printf '%s\n' "$target"
        done
        printf 'jobs\t%s\n' "$jobs"
    } > "$build_dir/fluxibri-build-targets"
    for target in "${targets[@]}"; do
        /usr/bin/cp "${FLUXIBRI_TEST_BUILD_BINARY_TEMPLATE:?}" "$build_dir/bin/$target"
        /usr/bin/chmod 0755 "$build_dir/bin/$target"
    done
    exit 0
fi

source_dir=
build_dir=
generator=
declare -a definitions=()
previous=
for argument in "$@"; do
    case "$previous" in
        -S) source_dir=$argument ;;
        -B) build_dir=$argument ;;
        -G) generator=$argument ;;
    esac
    previous=$argument
    if [[ $argument == -D* ]]; then
        definitions+=("${argument#-D}")
    fi
done
[[ $failure != configure ]] || {
    printf 'cmake: injected configure failure\n' >&2
    exit 1
}
[[ -n $source_dir && -n $build_dir && $generator == Ninja ]] || {
    printf 'cmake: unsupported configure invocation\n' >&2
    exit 123
}
[[ -d $source_dir ]] || {
    printf 'cmake: source directory does not exist: %s\n' "$source_dir" >&2
    exit 124
}
/usr/bin/mkdir -p "$build_dir"
{
    printf 'CMAKE_HOME_DIRECTORY:INTERNAL=%s\n' "$source_dir"
    for definition in "${definitions[@]}"; do
        key=${definition%%=*}
        value=${definition#*=}
        case "$value" in
            /*) type=FILEPATH ;;
            ON|OFF|TRUE|FALSE) type=BOOL ;;
            *) type=STRING ;;
        esac
        printf '%s:%s=%s\n' "$key" "$type" "$value"
    done
} > "$build_dir/CMakeCache.txt"
exit 0
CMAKE
    /usr/bin/chmod 0755 "$FAKE_BIN/cmake"

    /usr/bin/rm -f "$FAKE_BIN/jq"
    cat > "$FAKE_BIN/jq" <<'JQ'
#!/usr/bin/env bash
set -euo pipefail
substitute=${FLUXIBRI_TEST_BUILD_LOCK_SUBSTITUTE:-}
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

    cat > "$FAKE_BIN/apt-get" <<'APT_GET'
#!/usr/bin/env bash
set -euo pipefail
{
    printf 'apt-get'
    for argument in "$@"; do
        printf '\t%s' "$argument"
    done
    printf '\n'
} >> "${FLUXIBRI_TEST_COMMAND_LOG:?}"

failure=none; [[ -r ${FLUXIBRI_TEST_BUILD_APT_FAILURE:?} && ! -d ${FLUXIBRI_TEST_BUILD_APT_FAILURE:?} ]] && failure=$(<"${FLUXIBRI_TEST_BUILD_APT_FAILURE:?}")
action=
for argument in "$@"; do
    case "$argument" in
        install|update|remove|purge) [[ -n $action ]] || action=$argument ;;
    esac
done
[[ $action == install ]] || {
    printf 'fake apt-get: unexpected action: %s\n' "${action:-none}" >&2
    exit 119
}
[[ $failure != install ]] || {
    printf 'E: injected apt-get install failure\n' >&2
    exit 100
}
printf 'Reading package lists... Done\n'
printf '0 upgraded, 0 newly installed, 0 to remove.\n'
exit 0
APT_GET
    /usr/bin/chmod 0755 "$FAKE_BIN/apt-get"

    cat > "$FAKE_BIN/ldd" <<'LDD'
#!/usr/bin/env bash
set -euo pipefail
{
    printf 'ldd'
    for argument in "$@"; do
        printf '\t%s' "$argument"
    done
    printf '\n'
} >> "${FLUXIBRI_TEST_COMMAND_LOG:?}"

mode=none; [[ -r ${FLUXIBRI_TEST_BUILD_ARTIFACT_MODE:?} && ! -d ${FLUXIBRI_TEST_BUILD_ARTIFACT_MODE:?} ]] && mode=$(<"${FLUXIBRI_TEST_BUILD_ARTIFACT_MODE:?}")
if [[ $mode == ldd-missing ]]; then
    printf '\tlibvulkan.so.1 => not found\n'
    exit 0
fi
printf '\tlinux-vdso.so.1 (0x0000fffff7fc0000)\n'
printf '\tlibvulkan.so.1 => /usr/lib/aarch64-linux-gnu/libvulkan.so.1 (0x0000fffff7d00000)\n'
printf '\tlibstdc++.so.6 => /usr/lib/aarch64-linux-gnu/libstdc++.so.6 (0x0000fffff7a00000)\n'
printf '\tlibc.so.6 => /lib/aarch64-linux-gnu/libc.so.6 (0x0000fffff7800000)\n'
exit 0
LDD
    /usr/bin/chmod 0755 "$FAKE_BIN/ldd"

    /usr/bin/rm -f "$FAKE_BIN/sudo"
    cat > "$FAKE_BIN/sudo" <<'SUDO'
#!/usr/bin/env bash
set -euo pipefail
{
    printf 'sudo'
    for argument in "$@"; do
        printf '\t%s' "$argument"
    done
    printf '\n'
} >> "${FLUXIBRI_TEST_COMMAND_LOG:?}"
printf 'sudo was invoked\n' > "${FLUXIBRI_TEST_SUDO_SENTINEL:?}"
while [[ $# -gt 0 ]]; do
    case "$1" in
        -n|--non-interactive) shift ;;
        --) shift; break ;;
        *) break ;;
    esac
done
[[ $# -gt 0 ]] || {
    printf 'usage: sudo command\n' >&2
    exit 1
}
exec "$@"
SUDO
    /usr/bin/chmod 0755 "$FAKE_BIN/sudo"

    BUILD_BINARY_TEMPLATE="$CASE_ROOT/fake-build-binary"
    task9_write_fake_build_binary "$BUILD_BINARY_TEMPLATE"
}

BUILD_BINARY_TEMPLATE=

seed_task9_source_tree() {
    local commit=$1
    local state=${2:-verified}
    local tree
    local repository

    tree="$(task9_source_root)/$commit"
    repository=$(task9_pinned_repository)
    /usr/bin/mkdir -p "$tree/.git"
    printf '%s\n' "$repository" > "$tree/.git/origin-url"
    printf '%s\n' "$commit" > "$tree/.git/HEAD"
    printf 'cmake_minimum_required(VERSION 3.14)\n' > "$tree/CMakeLists.txt"
    : > "$tree/.git/status-extra"
    : > "$tree/.git/submodule-extra"
    case "$state" in
        verified) ;;
        wrong-remote)
            printf 'https://example.invalid/foreign/llama.cpp.git\n' > "$tree/.git/origin-url"
            ;;
        wrong-head)
            printf '0000000000000000000000000000000000000000\n' > "$tree/.git/HEAD"
            ;;
        dirty)
            printf ' M CMakeLists.txt\n' > "$tree/.git/status-extra"
            ;;
        submodule)
            printf '+0000000000000000000000000000000000000000 ggml\n' > \
                "$tree/.git/submodule-extra"
            printf '[submodule "ggml"]\n' > "$tree/.gitmodules"
            ;;
        empty-gitmodules)
            # Upstream llama.cpp keeps an empty .gitmodules file at the pinned
            # commit. It declares no submodule, so the tree stays acceptable.
            : > "$tree/.gitmodules"
            ;;
        *)
            fail "unknown seeded source tree state: $state"
            ;;
    esac
}

assert_task9_staging_residue() {
    local label=$1
    local residue

    residue=$(/usr/bin/find "$(task9_source_root)" -maxdepth 1 -name '.staging-*' -print 2>/dev/null || true)
    [[ -z $residue ]] || {
        printf '%s\n' "$residue" >&2
        fail "$label left llama.cpp staging residue"
    }
}

assert_task9_no_broken_shader_compiler() {
    local label=$1

    [[ ! -e $BUILD_BROKEN_GLSLC_SENTINEL ]] || \
        fail "$label selected the staged broken glslc wrapper"
    [[ -f $FAKE_BIN/glslc && ! -L $FAKE_BIN/glslc ]] || \
        fail "$label removed the staged broken glslc wrapper"
    if /usr/bin/awk -F '\t' '$1 == "glslc" { found = 1 } END { exit !found }' "$COMMAND_LOG"; then
        fail "$label resolved the shader compiler through PATH"
    fi
    if /usr/bin/awk -F '\t' \
        '$1 == "rm" { for (field = 2; field <= NF; field++) if ($field ~ /glslc$/) { found = 1 } }
         END { exit !found }' "$COMMAND_LOG"; then
        fail "$label removed a glslc binary"
    fi
}

assert_task9_installed_binaries() {
    local commit=$1
    local label=$2
    local bin_dir
    local binary
    local residue
    local -a binaries=(llama-server llama-cli llama-bench test-backend-ops)

    bin_dir=$(task9_bin_dir "$commit")
    [[ -d $bin_dir && ! -L $bin_dir ]] || fail "$label did not publish an installation directory"
    for binary in "${binaries[@]}"; do
        [[ -f "$bin_dir/$binary" && ! -L "$bin_dir/$binary" && \
           -x "$bin_dir/$binary" && \
           $(/usr/bin/stat -c '%a' "$bin_dir/$binary") == 755 ]] || \
            fail "$label did not publish an executable 0755 binary: $binary"
    done
    residue=$(/usr/bin/find "$(/usr/bin/dirname "$bin_dir")" -maxdepth 1 -name '.staging-*' -print 2>/dev/null || true)
    [[ -z $residue ]] || {
        printf '%s\n' "$residue" >&2
        fail "$label left installation staging residue"
    }
}

assert_task9_clone_record() {
    local source_root=$1
    local commit=$2
    local repository=$3
    local label=$4

    /usr/bin/awk -F '\t' \
        -v repository="$repository" \
        -v source_root="$source_root" \
        -v commit="$commit" '
        $1 == "git" && $2 == "clone" && $3 == "--no-checkout" && $4 == "--" && $5 == repository {
            prefix = source_root "/.staging-" commit "-"
            if (substr($6, 1, length(prefix)) == prefix && \
                substr($6, length(prefix) + 1) ~ /^[0-9]+$/) {
                cloned = 1
            }
        }
        $1 == "git" && $2 == "-C" && $4 == "checkout" && $5 == "--detach" && $6 == commit {
            prefix = source_root "/.staging-" commit "-"
            if (substr($3, 1, length(prefix)) == prefix && \
                substr($3, length(prefix) + 1) ~ /^[0-9]+$/) {
                checked_out = 1
            }
        }
        END { exit !(cloned && checked_out) }
    ' "$COMMAND_LOG" || {
        printf 'command log:\n' >&2
        /usr/bin/cat "$COMMAND_LOG" >&2
        fail "$label did not clone the pinned repository into a commit-named staging directory and check the pinned commit out detached"
    }
}

assert_task9_no_installed_binaries() {
    local commit=$1
    local label=$2
    local bin_dir

    bin_dir=$(task9_bin_dir "$commit")
    [[ ! -e $bin_dir && ! -L $bin_dir ]] || \
        fail "$label published installation artifacts despite a failed verification"
}

case_task9_install_deps_dry_run_contract() {
    local before="$TEST_TMP/install-deps-dry-run-before"
    local after="$TEST_TMP/install-deps-dry-run-after"
    local -a packages=(
        build-essential
        cmake
        ninja-build
        git
        curl
        jq
        glslc
        libvulkan-dev
        vulkan-tools
        glslang-tools
        qemu-system-arm
        qemu-utils
    )
    local package

    case_start 'install-deps reports the pinned package list without mutating the host'
    setup_task9_build_fixture
    seed_valid_config
    snapshot_runtime "$before"
    clear_command_log
    capture_operator install-deps
    assert_status 0 'install-deps dry run'
    for package in "${packages[@]}"; do
        assert_contains "$RUN_COMBINED" "$package" "install-deps package $package"
    done
    [[ $RUN_STDOUT == *$'build-dependency\tbuild-essential'* ]] || {
        printf '%s\n' "$RUN_STDOUT" >&2
        fail 'install-deps did not report the package list as build-dependency records'
    }
    snapshot_runtime "$after"
    /usr/bin/cmp -s "$before" "$after" || \
        fail 'install-deps without --apply changed isolated state'
    assert_no_mutating_calls 'install-deps without --apply'
    [[ ! -e $SUDO_SENTINEL ]] || fail 'install-deps without --apply escalated privileges'
    if /usr/bin/awk -F '\t' '$1 == "apt-get" { found = 1 } END { exit !found }' "$COMMAND_LOG"; then
        fail 'install-deps without --apply invoked apt-get'
    fi

    setup_task9_build_fixture
    seed_valid_config
    capture_operator install-deps --enable
    assert_status 2 'install-deps rejects unknown flags'
    capture_operator install-deps --apply extra
    assert_status 2 'install-deps rejects extra operands'
    case_pass 'install-deps reports the pinned package list without mutating the host'
}

case_task9_install_deps_apply_contract() {
    local -a packages=(
        build-essential
        cmake
        ninja-build
        git
        curl
        jq
        glslc
        libvulkan-dev
        vulkan-tools
        glslang-tools
        qemu-system-arm
        qemu-utils
    )
    local expected
    local sudo_count

    case_start 'install-deps --apply escalates explicitly and installs exactly the pinned packages'
    setup_task9_build_fixture
    seed_valid_config
    clear_command_log
    capture_operator install-deps --apply
    assert_status 0 'install-deps --apply'
    [[ -e $SUDO_SENTINEL ]] || fail 'install-deps --apply did not escalate privileges'
    for package in "${packages[@]}"; do
        /usr/bin/awk -F '\t' -v package="$package" '
            $1 == "apt-get" {
                for (field = 2; field <= NF; field++) if ($field == package) found = 1
            }
            END { exit !found }
        ' "$COMMAND_LOG" || fail "install-deps --apply omitted package: $package"
    done
    expected=$'apt-get\tinstall\t-y\t--no-install-recommends'
    for package in "${packages[@]}"; do
        expected+=$'\t'"$package"
    done
    /usr/bin/grep -Fxq "$expected" "$COMMAND_LOG" || {
        printf 'expected apt-get invocation:\n%s\ncommand log:\n' "$expected" >&2
        /usr/bin/cat "$COMMAND_LOG" >&2
        fail 'install-deps --apply did not issue the exact pinned apt-get invocation'
    }
    sudo_count=$(/usr/bin/awk -F '\t' '$1 == "sudo" { count++ } END { print count + 0 }' "$COMMAND_LOG")
    [[ $sudo_count -eq 1 ]] || {
        printf 'command log:\n' >&2
        /usr/bin/cat "$COMMAND_LOG" >&2
        fail "install-deps --apply escalated $sudo_count times instead of exactly once"
    }

    setup_task9_build_fixture
    seed_valid_config
    printf 'install\n' > "$BUILD_APT_FAILURE"
    clear_command_log
    capture_operator install-deps --apply
    [[ $RUN_STATUS -ne 0 ]] || fail 'install-deps --apply succeeded although apt-get failed'
    assert_contains "$RUN_COMBINED" 'apt-get' 'install-deps --apply failure'
    case_pass 'install-deps --apply escalates explicitly and installs exactly the pinned packages'
}

case_task9_shader_compiler_selection_contract() {
    local commit

    case_start 'the broken glslc is never selected or removed and a failing compiler fails closed'
    setup_task9_build_fixture
    seed_valid_config
    commit=$(task9_pinned_commit)
    clear_command_log
    capture_operator build-llama
    assert_status 0 'build-llama with a verified shader compiler'
    assert_task9_no_broken_shader_compiler 'build-llama'
    /usr/bin/grep -Fq "$(printf '%s\t--version' "$BUILD_GLSLC_PATH")" "$COMMAND_LOG" || {
        printf 'command log:\n' >&2
        /usr/bin/cat "$COMMAND_LOG" >&2
        fail 'build-llama did not probe the shader compiler version'
    }
    /usr/bin/grep -Fq "$(printf '%s\t-fshader-stage=compute\t--target-env=vulkan1.2\t-O\t' "$BUILD_GLSLC_PATH")" "$COMMAND_LOG" || {
        printf 'command log:\n' >&2
        /usr/bin/cat "$COMMAND_LOG" >&2
        fail 'build-llama did not compile a minimal shader with the llama.cpp target arguments'
    }
    [[ -e $(task9_source_root)/$commit ]] || fail 'build-llama did not materialize the pinned source tree'

    setup_task9_build_fixture
    seed_valid_config
    BUILD_GLSLC_PATH="$CASE_ROOT/missing/glslc"
    clear_command_log
    capture_operator build-llama
    [[ $RUN_STATUS -ne 0 ]] || fail 'build-llama succeeded without a shader compiler'
    assert_contains "$RUN_COMBINED" "$BUILD_GLSLC_PATH" 'missing shader compiler'
    [[ ! -e $(task9_source_root)/$commit ]] || \
        fail 'build-llama cloned the pinned source without a shader compiler'
    if /usr/bin/awk -F '\t' '$1 == "cmake" { found = 1 } END { exit !found }' "$COMMAND_LOG"; then
        fail 'build-llama configured a build without a shader compiler'
    fi
    assert_task9_no_broken_shader_compiler 'build-llama without a shader compiler'

    setup_task9_build_fixture
    seed_valid_config
    BUILD_GLSLC_PATH='/usr/local/bin/glslc'
    clear_command_log
    capture_operator build-llama
    [[ $RUN_STATUS -ne 0 ]] || fail 'build-llama accepted the broken /usr/local/bin/glslc wrapper'
    assert_contains "$RUN_COMBINED" '/usr/local/bin/glslc' 'broken glslc wrapper rejection'
    assert_task9_no_broken_shader_compiler 'build-llama with the broken wrapper path'

    setup_task9_build_fixture
    seed_valid_config
    printf 'version-fail\n' > "$BUILD_GLSLC_MODE"
    clear_command_log
    capture_operator build-llama
    [[ $RUN_STATUS -ne 0 ]] || fail 'build-llama accepted a shader compiler without a version'

    setup_task9_build_fixture
    seed_valid_config
    printf 'probe-fail\n' > "$BUILD_GLSLC_MODE"
    clear_command_log
    capture_operator build-llama
    [[ $RUN_STATUS -ne 0 ]] || fail 'build-llama accepted a shader compiler that cannot compile a shader'
    assert_task9_no_installed_binaries "$commit" 'a failing shader probe'
    case_pass 'the broken glslc is never selected or removed and a failing compiler fails closed'
}

case_task9_source_pin_contract() {
    local commit
    local repository
    local source_root
    local substituted_commit='1111111111111111111111111111111111111111'
    local substitute

    case_start 'build-llama materializes the pinned source tree atomically from the runtime lock'
    setup_task9_build_fixture
    seed_valid_config
    commit=$(task9_pinned_commit)
    repository=$(task9_pinned_repository)
    source_root=$(task9_source_root)
    clear_command_log
    capture_operator build-llama
    assert_status 0 'build-llama fresh source materialization'
    assert_task9_clone_record "$source_root" "$commit" "$repository" 'build-llama'
    [[ -d "$source_root/$commit" && ! -L "$source_root/$commit" ]] || \
        fail 'build-llama did not publish the pinned source tree'
    [[ -f "$source_root/$commit/CMakeLists.txt" ]] || \
        fail 'published source tree is incomplete'
    assert_task9_staging_residue 'successful source materialization'
    printf '%s\n' "$RUN_STDOUT" | /usr/bin/grep -Fq "$(printf 'llama-source\t%s/%s' "$source_root" "$commit")" || {
        printf '%s\n' "$RUN_STDOUT" >&2
        fail 'build-llama did not report the pinned source tree'
    }

    setup_task9_build_fixture
    seed_valid_config
    source_root=$(task9_source_root)
    substitute="$CASE_ROOT/runtime-lock-foreign-commit.json"
    task9_write_lock_substitute "$substitute" \
        --arg commit "$substituted_commit" '.llamaCpp.commit = $commit'
    BUILD_LOCK_SUBSTITUTE="$substitute"
    clear_command_log
    capture_operator build-llama
    assert_status 0 'build-llama with a substituted lock commit'
    [[ -d "$source_root/$substituted_commit" && ! -L "$source_root/$substituted_commit" ]] || \
        fail 'build-llama did not follow the substituted lock commit'
    [[ ! -e "$source_root/$commit" ]] || \
        fail 'build-llama materialized the tracked commit although the lock named another one'
    /usr/bin/grep -Fq "$(printf 'checkout\t--detach\t%s' "$substituted_commit")" "$COMMAND_LOG" || \
        fail 'build-llama did not check out the substituted lock commit'
    assert_task9_installed_binaries "$substituted_commit" 'a substituted lock commit'

    setup_task9_build_fixture
    seed_valid_config
    source_root=$(task9_source_root)
    substitute="$CASE_ROOT/runtime-lock-foreign-repository.json"
    task9_write_lock_substitute "$substitute" \
        --arg repository 'https://example.invalid/foreign/llama.cpp.git' \
        '.llamaCpp.repository = $repository'
    BUILD_LOCK_SUBSTITUTE="$substitute"
    clear_command_log
    capture_operator build-llama
    [[ $RUN_STATUS -ne 0 ]] || fail 'build-llama accepted a foreign repository pin'
    assert_contains "$RUN_COMBINED" 'llama.cpp' 'foreign repository pin'
    [[ ! -e "$source_root/$commit" ]] || \
        fail 'build-llama materialized a tree for a foreign repository pin'
    assert_task9_staging_residue 'a foreign repository pin'
    case_pass 'build-llama materializes the pinned source tree atomically from the runtime lock'
}

case_task9_existing_source_tree_contract() {
    local commit
    local source_root
    local state
    local before="$TEST_TMP/build-source-tree-before"
    local after="$TEST_TMP/build-source-tree-after"

    case_start 'an existing verified source tree is reused and an unexpected one aborts'
    setup_task9_build_fixture
    seed_valid_config
    commit=$(task9_pinned_commit)
    source_root=$(task9_source_root)
    seed_task9_source_tree "$commit" verified
    clear_command_log
    capture_operator build-llama
    assert_status 0 'build-llama reusing a verified source tree'
    if /usr/bin/awk -F '\t' '$1 == "git" && $2 == "clone" { found = 1 } END { exit !found }' "$COMMAND_LOG"; then
        fail 'build-llama cloned although a verified source tree was present'
    fi
    assert_task9_staging_residue 'a reused source tree'
    printf '%s\n' "$RUN_STDOUT" | /usr/bin/grep -Fq "$(printf 'llama-source\t%s/%s\treused' "$source_root" "$commit")" || {
        printf '%s\n' "$RUN_STDOUT" >&2
        fail 'build-llama did not report the reused source tree'
    }

    for state in wrong-remote wrong-head dirty submodule; do
        setup_task9_build_fixture
        seed_valid_config
        source_root=$(task9_source_root)
        seed_task9_source_tree "$commit" "$state"
        snapshot_runtime_logical_state "$before"
        clear_command_log
        capture_operator build-llama
        [[ $RUN_STATUS -ne 0 ]] || fail "build-llama accepted a $state source tree"
        assert_contains "$RUN_COMBINED" 'source tree' "build-llama $state source tree"
        snapshot_runtime_logical_state "$after"
        /usr/bin/cmp -s "$before" "$after" || \
            fail "build-llama mutated isolated state for a $state source tree"
        if /usr/bin/awk -F '\t' '$1 == "git" && $2 == "clone" { found = 1 } END { exit !found }' "$COMMAND_LOG"; then
            fail "build-llama cloned over a $state source tree"
        fi
        if /usr/bin/awk -F '\t' '$1 == "cmake" { found = 1 } END { exit !found }' "$COMMAND_LOG"; then
            fail "build-llama configured a build for a $state source tree"
        fi
        [[ -d "$source_root/$commit" && ! -L "$source_root/$commit" ]] || \
            fail "build-llama removed the $state source tree"
        assert_task9_no_installed_binaries "$commit" "a $state source tree"
    done
    case_pass 'an existing verified source tree is reused and an unexpected one aborts'
}

case_task9_clone_failure_isolation_contract() {
    local commit
    local source_root
    local bin_dir
    local build_dir
    local mode

    case_start 'a clone or checkout failure removes only the staging tree'
    for mode in clone checkout remote-mismatch head-mismatch; do
        setup_task9_build_fixture
        seed_valid_config
        commit=$(task9_pinned_commit)
        source_root=$(task9_source_root)
        build_dir=$(task9_build_dir "$commit")
        bin_dir=$(task9_bin_dir "$commit")
        # Pre-seed a previous successful installation that must survive.
        /usr/bin/mkdir -p "$bin_dir"
        printf 'previous-installation\n' > "$bin_dir/llama-cli"
        /usr/bin/chmod 0755 "$bin_dir/llama-cli"
        /usr/bin/mkdir -p "$build_dir"
        printf 'previous-build\n' > "$build_dir/CMakeCache.txt"
        printf '%s\n' "$mode" > "$BUILD_GIT_FAILURE"
        if [[ $mode == remote-mismatch || $mode == head-mismatch ]]; then
            seed_task9_source_tree "$commit" verified
        fi
        clear_command_log
        capture_operator build-llama
        [[ $RUN_STATUS -ne 0 ]] || fail "build-llama succeeded although git reported: $mode"
        assert_contains "$RUN_COMBINED" 'llama.cpp' "build-llama $mode failure"
        assert_task9_staging_residue "a $mode failure"
        if [[ $mode == clone || $mode == checkout ]]; then
            [[ ! -e "$source_root/$commit" && ! -L "$source_root/$commit" ]] || \
                fail "a $mode failure published an unverified source tree"
        else
            [[ -d "$source_root/$commit" && ! -L "$source_root/$commit" ]] || \
                fail "a $mode failure damaged the existing source tree"
        fi
        [[ $(/usr/bin/cat "$bin_dir/llama-cli") == previous-installation ]] || \
            fail "a $mode failure damaged the existing installation"
        [[ $(/usr/bin/cat "$build_dir/CMakeCache.txt") == previous-build ]] || \
            fail "a $mode failure damaged the existing build tree"
        if /usr/bin/awk -F '\t' '$1 == "cmake" { found = 1 } END { exit !found }' "$COMMAND_LOG"; then
            fail "a $mode failure still configured a build"
        fi
    done
    case_pass 'a clone or checkout failure removes only the staging tree'
}

case_task9_cmake_contract() {
    local commit
    local build_dir
    local source_root
    local expected_configure
    local expected_build
    local stale_commit='2222222222222222222222222222222222222222'

    case_start 'build-llama creates a fresh commit-named build tree with the exact pinned CMake contract'
    setup_task9_build_fixture
    seed_valid_config
    commit=$(task9_pinned_commit)
    source_root=$(task9_source_root)
    build_dir=$(task9_build_dir "$commit")
    [[ ! -e $build_dir ]] || fail 'build tree exists before build-llama runs'
    clear_command_log
    capture_operator build-llama
    assert_status 0 'build-llama'
    [[ -d $build_dir && ! -L $build_dir ]] || \
        fail 'build-llama did not create the commit-named build tree'
    expected_configure=$(
        printf 'cmake\t-S\t%s/%s\t-B\t%s\t-G\tNinja\t-DCMAKE_BUILD_TYPE=Release\t-DGGML_NATIVE=ON\t-DGGML_VULKAN=ON\t-DVulkan_GLSLC_EXECUTABLE=%s\t-DLLAMA_BUILD_SERVER=ON\t-DLLAMA_BUILD_TOOLS=ON\t-DLLAMA_BUILD_TESTS=ON' \
            "$source_root" "$commit" "$build_dir" "$BUILD_GLSLC_PATH"
    )
    /usr/bin/grep -Fxq "$expected_configure" "$COMMAND_LOG" || {
        printf 'expected configure:\n%s\ncommand log:\n' "$expected_configure" >&2
        /usr/bin/cat "$COMMAND_LOG" >&2
        fail 'build-llama did not issue the exact pinned CMake configure invocation'
    }
    expected_build=$(
        printf 'cmake\t--build\t%s\t--target\tllama-server\tllama-cli\tllama-bench\ttest-backend-ops\t-j\t%s' \
            "$build_dir" "$(task9_build_jobs)"
    )
    /usr/bin/grep -Fxq "$expected_build" "$COMMAND_LOG" || {
        printf 'expected build:\n%s\ncommand log:\n' "$expected_build" >&2
        /usr/bin/cat "$COMMAND_LOG" >&2
        fail 'build-llama did not issue the exact pinned CMake build invocation'
    }
    /usr/bin/grep -Fxq "CMAKE_HOME_DIRECTORY:INTERNAL=$source_root/$commit" "$build_dir/CMakeCache.txt" || \
        fail 'build tree is not bound to the pinned source tree'
    /usr/bin/grep -Fq "Vulkan_GLSLC_EXECUTABLE:FILEPATH=$BUILD_GLSLC_PATH" "$build_dir/CMakeCache.txt" || \
        fail 'build tree does not record the verified shader compiler'

    setup_task9_build_fixture
    seed_valid_config
    source_root=$(task9_source_root)
    build_dir=$(task9_build_dir "$commit")
    seed_task9_source_tree "$commit" verified
    /usr/bin/mkdir -p "$build_dir"
    printf 'CMAKE_HOME_DIRECTORY:INTERNAL=%s/%s\n' "$source_root" "$stale_commit" > \
        "$build_dir/CMakeCache.txt"
    clear_command_log
    capture_operator build-llama
    [[ $RUN_STATUS -ne 0 ]] || fail 'build-llama reused a build tree from another source tree'
    assert_contains "$RUN_COMBINED" 'build' 'stale build tree rejection'

    setup_task9_build_fixture
    seed_valid_config
    printf 'configure\n' > "$BUILD_CMAKE_FAILURE"
    clear_command_log
    capture_operator build-llama
    [[ $RUN_STATUS -ne 0 ]] || fail 'build-llama succeeded although CMake configure failed'
    assert_task9_no_installed_binaries "$commit" 'a configure failure'
    case_pass 'build-llama creates a fresh commit-named build tree with the exact pinned CMake contract'
}

case_task9_artifact_contract() {
    local commit
    local build_dir
    local bin_dir
    local binary
    local mode

    case_start 'build-llama verifies every artifact before it publishes the pinned installation'
    setup_task9_build_fixture
    seed_valid_config
    commit=$(task9_pinned_commit)
    build_dir=$(task9_build_dir "$commit")
    bin_dir=$(task9_bin_dir "$commit")
    clear_command_log
    capture_operator build-llama
    assert_status 0 'build-llama artifact verification'
    assert_task9_installed_binaries "$commit" 'build-llama'
    for binary in llama-server llama-cli llama-bench test-backend-ops; do
        /usr/bin/cmp -s "$build_dir/bin/$binary" "$bin_dir/$binary" || \
            fail "installed binary differs from the verified build artifact: $binary"
        /usr/bin/grep -Fq "$(printf 'ldd\t--\t%s/bin/%s' "$build_dir" "$binary")" "$COMMAND_LOG" || \
            fail "build-llama did not inspect dynamic linkage: $binary"
    done
    /usr/bin/grep -Fq "$(printf 'test-backend-ops\t-b\tCPU')" "$COMMAND_LOG" || \
        fail 'build-llama did not run test-backend-ops for the CPU backend'
    /usr/bin/grep -Fq "$(printf 'test-backend-ops\t-b\tVulkan0')" "$COMMAND_LOG" || \
        fail 'build-llama did not run test-backend-ops for the Vulkan backend'
    printf '%s\n' "$RUN_STDOUT" | /usr/bin/grep -Fq "$(printf 'llama-artifact\t%s/llama-cli\tinstalled' "$bin_dir")" || {
        printf '%s\n' "$RUN_STDOUT" >&2
        fail 'build-llama did not report the installed artifacts'
    }

    for mode in version-mismatch backend-missing-vulkan ldd-missing test-cpu-fail \
                test-skip-all; do
        setup_task9_build_fixture
        seed_valid_config
        printf '%s\n' "$mode" > "$BUILD_ARTIFACT_MODE"
        clear_command_log
        capture_operator build-llama
        [[ $RUN_STATUS -ne 0 ]] || fail "build-llama published artifacts despite: $mode"
        assert_task9_no_installed_binaries "$commit" "artifact verification mode $mode"
    done

    # Vulkan device-lost is a soft failure per Task 9 Step 4: the build
    # succeeds with CPU-only and documents the finding.
    setup_task9_build_fixture
    seed_valid_config
    printf '%s\n' 'test-vulkan-fail' > "$BUILD_ARTIFACT_MODE"
    clear_command_log
    capture_operator build-llama
    assert_status 0 'build-llama with Vulkan device lost (soft failure, CPU-only)'
    assert_task9_installed_binaries "$commit" 'a Vulkan soft failure'
    assert_contains "$RUN_COMBINED" 'vulkan-backend' 'a Vulkan soft failure documents the finding'

    setup_task9_build_fixture
    seed_valid_config
    printf 'build\n' > "$BUILD_CMAKE_FAILURE"
    clear_command_log
    capture_operator build-llama
    [[ $RUN_STATUS -ne 0 ]] || fail 'build-llama succeeded although the build failed'
    assert_task9_no_installed_binaries "$commit" 'a build failure'
    case_pass 'build-llama verifies every artifact before it publishes the pinned installation'
}

case_task9_build_idempotency_contract() {
    local commit
    local bin_dir
    local build_dir
    local first
    local second

    case_start 'a second build reuses the verified source tree and republishes the pinned binaries'
    setup_task9_build_fixture
    seed_valid_config
    commit=$(task9_pinned_commit)
    bin_dir=$(task9_bin_dir "$commit")
    build_dir=$(task9_build_dir "$commit")
    capture_operator build-llama
    assert_status 0 'first build-llama'
    first=$(
        {
            /usr/bin/find "$bin_dir" -printf '%y\t%m\t%p\n'
            /usr/bin/sha256sum "$bin_dir"/*
        } | LC_ALL=C /usr/bin/sort
    )
    clear_command_log
    capture_operator build-llama
    assert_status 0 'second build-llama'
    if /usr/bin/awk -F '\t' '$1 == "git" && $2 == "clone" { found = 1 } END { exit !found }' "$COMMAND_LOG"; then
        fail 'a second build cloned the pinned source tree again'
    fi
    second=$(
        {
            /usr/bin/find "$bin_dir" -printf '%y\t%m\t%p\n'
            /usr/bin/sha256sum "$bin_dir"/*
        } | LC_ALL=C /usr/bin/sort
    )
    [[ $first == "$second" ]] || {
        /usr/bin/diff -u <(printf '%s\n' "$first") <(printf '%s\n' "$second") >&2 || true
        fail 'a second build changed the published installation'
    }
    assert_task9_staging_residue 'a second build'
    [[ -d $build_dir && ! -L $build_dir ]] || fail 'a second build removed the build tree'
    case_pass 'a second build reuses the verified source tree and republishes the pinned binaries'
}

case_task9_empty_gitmodules_contract() {
    local commit
    local source_root

    case_start 'an empty .gitmodules file declares no submodule and stays acceptable'
    setup_task9_build_fixture
    seed_valid_config
    commit=$(task9_pinned_commit)
    source_root=$(task9_source_root)
    seed_task9_source_tree "$commit" empty-gitmodules
    clear_command_log
    capture_operator build-llama
    assert_status 0 'build-llama with an empty .gitmodules file'
    if /usr/bin/awk -F '\t' '$1 == "git" && $2 == "clone" { found = 1 } END { exit !found }' "$COMMAND_LOG"; then
        fail 'build-llama cloned although a source tree with an empty .gitmodules was present'
    fi
    printf '%s\n' "$RUN_STDOUT" | /usr/bin/grep -Fq "$(printf 'llama-source\t%s/%s\treused' "$source_root" "$commit")" || {
        printf '%s\n' "$RUN_STDOUT" >&2
        fail 'build-llama did not reuse the source tree carrying an empty .gitmodules'
    }
    assert_task9_staging_residue 'an empty .gitmodules source tree'
    case_pass 'an empty .gitmodules file declares no submodule and stays acceptable'
}

run_build_suite() {
    case_task9_install_deps_dry_run_contract
    case_task9_install_deps_apply_contract
    case_task9_shader_compiler_selection_contract
    case_task9_source_pin_contract
    case_task9_existing_source_tree_contract
    case_task9_empty_gitmodules_contract
    case_task9_clone_failure_isolation_contract
    case_task9_cmake_contract
    case_task9_artifact_contract
    case_task9_build_idempotency_contract
}
