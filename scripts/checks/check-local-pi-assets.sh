#!/usr/bin/env bash
set -euo pipefail

IFS=$'\n\t'
export LC_ALL=C

fail() {
    printf 'FAIL: %s\n' "$*" >&2
    exit 1
}

usage() {
    printf 'Usage: %s [--root REPOSITORY_ROOT|REPOSITORY_ROOT]\n' "${0##*/}" >&2
}

SCRIPT_REPO_ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
case $# in
    0)
        REPO_ROOT=$SCRIPT_REPO_ROOT
        ;;
    1)
        [[ $1 != -* ]] || {
            usage
            exit 2
        }
        REPO_ROOT=$1
        ;;
    2)
        [[ $1 == '--root' ]] || {
            usage
            exit 2
        }
        REPO_ROOT=$2
        ;;
    *)
        usage
        exit 2
        ;;
esac

[[ -d "$REPO_ROOT" ]] || fail "repository root is not a directory: $REPO_ROOT"
REPO_ROOT=$(cd "$REPO_ROOT" && pwd)

ENV_FILE="$REPO_ROOT/config/local/pi-agent.env.example"
PROFILES_FILE="$REPO_ROOT/config/local/pi-agent-profiles.json"
LOCK_FILE="$REPO_ROOT/integrations/pi/runtime.lock.json"
LOCAL_SETTINGS="$REPO_ROOT/integrations/pi/settings/local.json"
SAFE_SETTINGS="$REPO_ROOT/integrations/pi/settings/safe.json"
APPEND_SYSTEM="$REPO_ROOT/integrations/pi/APPEND_SYSTEM.md"
README_FILE="$REPO_ROOT/integrations/pi/README.md"

asset_files=(
    "$ENV_FILE"
    "$PROFILES_FILE"
    "$LOCK_FILE"
    "$LOCAL_SETTINGS"
    "$SAFE_SETTINGS"
    "$APPEND_SYSTEM"
    "$README_FILE"
)
json_files=(
    "$PROFILES_FILE"
    "$LOCK_FILE"
    "$LOCAL_SETTINGS"
    "$SAFE_SETTINGS"
)

for asset_file in "${asset_files[@]}"; do
    [[ -f "$asset_file" ]] || fail "required local Pi asset is missing: ${asset_file#"$REPO_ROOT"/}"
done
command -v jq >/dev/null 2>&1 || fail 'jq is required'

for json_file in "${json_files[@]}"; do
    jq empty "$json_file" >/dev/null 2>&1 || \
        fail "invalid JSON: ${json_file#"$REPO_ROOT"/}"
    jq -se 'length == 1 and (.[0] | type == "object")' \
        "$json_file" >/dev/null 2>&1 || \
        fail "JSON asset must contain exactly one top-level object: ${json_file#"$REPO_ROOT"/}"
    jq -e '[
        .. | objects | keys[] |
        ascii_downcase |
        gsub("[^a-z0-9]"; "") |
        . as $key |
        select(
            ($key | endswith("apikey")) or
            ($key | endswith("privatekey")) or
            ($key | endswith("authorization")) or
            ($key | endswith("oauth")) or
            ($key == "passwd") or
            ($key | endswith("password")) or
            ($key | endswith("credential")) or
            ($key | endswith("credentials")) or
            ($key == "token") or
            ($key | endswith("token")) or
            ($key == "secret") or
            ($key | endswith("secret"))
        )
    ] | length == 0' "$json_file" >/dev/null || \
        fail "credential-like JSON keys are forbidden: ${json_file#"$REPO_ROOT"/}"
done

if grep -Eiq -- \
    '-----BEGIN ([A-Z0-9 ]+ )?PRIVATE KEY-----|(^|[[:space:]])(sk-|gh[pousr]_)[A-Za-z0-9_-]{8,}|^[A-Za-z0-9_]*(TOKEN|SECRET|PASSWORD|PASSWD|API_KEY)[A-Za-z0-9_]*=' \
    "${asset_files[@]}"; then
    fail 'secret-like material is forbidden'
fi

if grep -Eq '(^|[^[:alnum:]_])(/home/[^/[:space:]`"]+|/Users/[^/[:space:]`"]+)' \
    "${asset_files[@]}"; then
    fail 'absolute home paths are forbidden'
fi

if grep -Eiq '(^|[^[:alnum:]_])latest([^[:alnum:]_]|$)' "${asset_files[@]}"; then
    fail 'moving latest pins are forbidden'
fi

if grep -Eq \
    '"(scripts|lifecycleScripts|preinstall|install|postinstall|prepare|prepack|postpack)"[[:space:]]*:' \
    "${json_files[@]}"; then
    fail 'lifecycle scripts are forbidden'
fi

for documentation_file in "$APPEND_SYSTEM" "$README_FILE"; do
    grep -Fq 'LLAMA_BASE_URL=http://127.0.0.1:8080' "$documentation_file" || \
        fail 'launcher contract must export LLAMA_BASE_URL=http://127.0.0.1:8080'
    grep -Fq 'PI_OFFLINE=1' "$documentation_file" || \
        fail 'launcher contract must export PI_OFFLINE=1'
    grep -Fq 'PI_TELEMETRY=0' "$documentation_file" || \
        fail 'launcher contract must export PI_TELEMETRY=0'
    grep -Fq 'XDG_CONFIG_HOME' "$documentation_file" || \
        fail 'documentation must describe XDG_CONFIG_HOME derivation'
    grep -Fq 'XDG_DATA_HOME' "$documentation_file" || \
        fail 'documentation must describe XDG_DATA_HOME derivation'
    grep -Fq 'XDG_CACHE_HOME' "$documentation_file" || \
        fail 'documentation must describe XDG_CACHE_HOME derivation'
    grep -Fq 'pi-local' "$documentation_file" || \
        fail 'documentation must describe the trusted pi-local path'
    grep -Fq 'pi-safe' "$documentation_file" || \
        fail 'documentation must describe the pi-safe path'
    grep -Fqi 'fail closed' "$documentation_file" || \
        fail 'documentation must require pi-safe to fail closed'
    grep -Fq 'runtime.lock.json' "$documentation_file" || \
        fail 'documentation must name runtime.lock.json as the pin source'
    grep -Fqi 'Runtime smokes are pending' "$documentation_file" || \
        fail 'documentation must state that runtime smokes are pending'
done

if grep -Eqi 'runtime smokes? (passed|complete|completed|succeeded)' \
    "$APPEND_SYSTEM" "$README_FILE"; then
    fail 'documentation must not claim completed runtime smokes'
fi

mapfile -t documented_endpoints < <(
    grep -Eho '(\[[[:xdigit:]:.]+\]|[[:alnum:].-]*[[:alpha:]][[:alnum:].-]*|([0-9]{1,3}\.){3}[0-9]{1,3}):[0-9]{1,5}(\.([^0-9]|$)|[^0-9.]|$)' \
        "${asset_files[@]}" |
        sed -E 's/[^0-9]+$//' |
        sort -u || true
)
if ((${#documented_endpoints[@]} != 1)) || \
    [[ ${documented_endpoints[0]-} != '127.0.0.1:8080' ]]; then
    fail 'the only documented host and port must be 127.0.0.1:8080'
fi

jq -e '.schemaVersion == 1' "$LOCK_FILE" >/dev/null || \
    fail 'runtime lock schemaVersion must be 1'
jq -e '.verifiedAt == null and .verification.status == "metadata-pinned-runtime-pending" and .verification.runtimeSmokesCompleted == false' \
    "$LOCK_FILE" >/dev/null || \
    fail 'runtime lock must leave verifiedAt unset while runtime smokes are pending'
jq -e '.pi.package == "@earendil-works/pi-coding-agent" and .pi.selected.name == .pi.package and .pi.selected.version == "0.84.2"' \
    "$LOCK_FILE" >/dev/null || \
    fail 'selected Pi version must be 0.84.2'
jq -e '.pi.selected.integrity == "sha512-l4E+B7hgXKWddRo8bC/eSue2aWZjEgJ9xIpf5p0Og+lq8a2TArCwJ0HCoCPCgaBP/tN4zbYH/wOwvx9pJpeLCA=="' \
    "$LOCK_FILE" >/dev/null || \
    fail 'selected Pi integrity pin is invalid'
jq -e '.pi.selected.gitHead == "914cf1472e715297caa30db4b9535d534a9eb718" and .pi.selected.git.tag == "v0.84.2" and .pi.selected.git.commit == .pi.selected.gitHead' \
    "$LOCK_FILE" >/dev/null || \
    fail 'selected Pi Git tag and commit pins are invalid'
jq -e '.pi.selected.npmInstallArgs == ["--ignore-scripts"]' \
    "$LOCK_FILE" >/dev/null || \
    fail 'Pi installation must disable npm lifecycle scripts'
jq -e '.pi.selected.extensionImportSmoke.status == "passed" and .pi.selected.extensionImportSmoke.scope == "published-bin-extension-import" and .pi.selected.extensionImportSmoke.runtimeVerified == false' \
    "$LOCK_FILE" >/dev/null || \
    fail 'selected Pi package-import smoke result is incomplete'
jq -e '.pi.rejectedCandidates[0].name == .pi.package and .pi.rejectedCandidates[0].version == "0.84.3"' \
    "$LOCK_FILE" >/dev/null || \
    fail 'first rejected Pi candidate must be 0.84.3'
jq -e '.pi.rejectedCandidates[0].extensionImportSmoke.status == "failed" and .pi.rejectedCandidates[0].extensionImportSmoke.scope == "published-bin-extension-import" and .pi.rejectedCandidates[0].extensionImportSmoke.upstreamIssue == "earendil-works/pi#8620"' \
    "$LOCK_FILE" >/dev/null || \
    fail 'rejected Pi smoke must identify earendil-works/pi#8620'
jq -e '.pi.gondolinSource.tag == "v0.84.2" and .pi.gondolinSource.commit == "914cf1472e715297caa30db4b9535d534a9eb718" and .pi.gondolinSource.subpath == "packages/coding-agent/examples/extensions/gondolin"' \
    "$LOCK_FILE" >/dev/null || \
    fail 'Pi Gondolin source must match the selected Pi tag and commit'

jq -e '.gondolin.package.name == "@earendil-works/gondolin" and .gondolin.package.version == "0.12.0" and .gondolin.package.integrity == "sha512-BXbvzQKb5QmxY5NtthRDONJTu7+IDKbzqWGrJyyNXMP7N681Tx0Q9TK8pK1ba8nUvYQTipNJyGZOsJfYiZll1A==" and .gondolin.package.gitHead == "628369764fcd2c987b4b99e5159ec90d4febe53a" and .gondolin.package.npmInstallArgs == ["--ignore-scripts"]' \
    "$LOCK_FILE" >/dev/null || \
    fail 'Gondolin package pins are invalid'
jq -e '.gondolin.arm64Guest.reference == "alpine-base:0.2.0" and .gondolin.arm64Guest.architecture == "arm64" and .gondolin.arm64Guest.buildId == "108a1836-bdf3-53f1-a4f1-7c65988152d1" and .gondolin.arm64Guest.sha256 == "153f4994409c250ef80ee5c8ca1be194591fe9adf2ece1c2846027cbc188bdfd"' \
    "$LOCK_FILE" >/dev/null || \
    fail 'Gondolin ARM64 guest pins are invalid'
jq -e '.gondolin.registryManifest.commit == .gondolin.package.gitHead and .gondolin.registryManifest.sha256 == "773fb07170789ebed362b0d9b5037e710750a294d6cdfd2d7476bf777afbd737"' \
    "$LOCK_FILE" >/dev/null || \
    fail 'Gondolin registry manifest pins are invalid'
jq -e '.llamaCpp.repository == "https://github.com/ggml-org/llama.cpp.git" and .llamaCpp.commit == "deae5ee133a3c4c56fbd46c17c8c2103af3bd643"' \
    "$LOCK_FILE" >/dev/null || \
    fail 'llama.cpp repository and commit pins are invalid'

jq -e '.model.sourceId == "unsloth/Qwen3.8-27B-GGUF:UD-Q4_K_M" and .model.repository == "unsloth/Qwen3.8-27B-GGUF" and .model.revision == "4ca720788d1e01f1bff70c033e0d0028fd02e502" and .model.file == "Qwen3.8-27B-UD-Q4_K_M.gguf"' \
    "$LOCK_FILE" >/dev/null || \
    fail 'model source, revision, or file pin is invalid'
jq -e '.model as $model |
    (($model | keys | sort) == ([
        "bytes", "file", "lfsOid", "license", "repository", "revision",
        "sha256", "sourceId"
    ] | sort)) and
    (($model.license | keys | sort) == ["source", "spdx"]) and
    (($model.license.source | keys | sort) == ([
        "baseModel", "kind", "repository", "revision"
    ] | sort))' "$LOCK_FILE" >/dev/null || \
    fail 'model lock keys must match the pinned artifact contract exactly'
jq -e '.model.bytes == 16464440224' "$LOCK_FILE" >/dev/null || \
    fail 'model bytes must be 16464440224'
MODEL_SHA='322e194ff79741c7baa497c240f677f54b201b0efab44ca8e50f122b39123482'
jq -e --arg digest "$MODEL_SHA" '.model.sha256 == $digest and .model.lfsOid == $digest' \
    "$LOCK_FILE" >/dev/null || \
    fail 'model SHA-256 pin is invalid'
jq -e '.model as $model |
    $model.license == {
        spdx: "Apache-2.0",
        source: {
            kind: "hugging-face-card-metadata",
            repository: $model.repository,
            revision: $model.revision,
            baseModel: "Qwen/Qwen3.8-27B"
        }
    }' \
    "$LOCK_FILE" >/dev/null || \
    fail 'model license provenance must match the pinned Hugging Face revision'

expected_env_keys=(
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
declare -A expected_env_values=(
    [FLUXIBRI_LOCAL_PI_PROFILE]='stable'
    [FLUXIBRI_LOCAL_LLAMA_HOST]='127.0.0.1'
    [FLUXIBRI_LOCAL_LLAMA_PORT]='8080'
    [FLUXIBRI_LOCAL_CONTEXT_SIZE]='16384'
    [FLUXIBRI_LOCAL_CONTEXT_RESERVE]='4096'
    [FLUXIBRI_LOCAL_CONTEXT_KEEP]='8192'
    [FLUXIBRI_LOCAL_THREADS]='10'
    [FLUXIBRI_LOCAL_BUILD_JOBS]='12'
    [FLUXIBRI_LOCAL_PARALLEL]='1'
    [FLUXIBRI_LOCAL_DEVICE]='none'
    [FLUXIBRI_LOCAL_GPU_LAYERS]='0'
    [FLUXIBRI_LOCAL_FLASH_ATTN]='off'
    [FLUXIBRI_LOCAL_K_CACHE]='f16'
    [FLUXIBRI_LOCAL_V_CACHE]='f16'
    [FLUXIBRI_LOCAL_BATCH_SIZE]='2048'
    [FLUXIBRI_LOCAL_UBATCH_SIZE]='512'
    [FLUXIBRI_LOCAL_MODEL_SOURCE_ID]='unsloth/Qwen3.8-27B-GGUF:UD-Q4_K_M'
    [FLUXIBRI_LOCAL_MODEL_ID]='Qwen3.8-27B-UD-Q4_K_M'
    [FLUXIBRI_LOCAL_MODEL_FILE]='Qwen3.8-27B-UD-Q4_K_M.gguf'
    [FLUXIBRI_LOCAL_MIN_MEM_AVAILABLE_MIB]='1536'
    [FLUXIBRI_LOCAL_MAX_SWAP_GROWTH_MIB]='512'
)
declare -A env_values=()
declare -A env_counts=()
while IFS= read -r env_line || [[ -n $env_line ]]; do
    [[ $env_line == *=* ]] || fail 'environment example must contain assignments only'
    env_key=${env_line%%=*}
    env_value=${env_line#*=}
    [[ $env_key =~ ^[A-Z][A-Z0-9_]*$ ]] || \
        fail 'environment example contains an invalid key'
    env_counts[$env_key]=$(( ${env_counts[$env_key]:-0} + 1 ))
    env_values[$env_key]=$env_value
done < "$ENV_FILE"

for env_key in "${!env_counts[@]}"; do
    ((${env_counts[$env_key]} == 1)) || \
        fail 'environment keys must each appear exactly once'
done

if ((${#env_values[@]} != ${#expected_env_keys[@]})); then
    fail 'environment key set must match the launcher contract exactly'
fi
for env_key in "${expected_env_keys[@]}"; do
    [[ ${env_values[$env_key]+present} ]] || \
        fail 'environment key set must match the launcher contract exactly'
done
for env_key in "${!env_values[@]}"; do
    [[ ${expected_env_values[$env_key]+present} ]] || \
        fail 'environment key set must match the launcher contract exactly'
done

if [[ ${env_values[FLUXIBRI_LOCAL_LLAMA_HOST]} != '127.0.0.1' || \
      ${env_values[FLUXIBRI_LOCAL_LLAMA_PORT]} != '8080' ]]; then
    fail 'llama endpoint must be exactly 127.0.0.1:8080'
fi
if [[ ${env_values[FLUXIBRI_LOCAL_CONTEXT_SIZE]} != '16384' || \
      ${env_values[FLUXIBRI_LOCAL_CONTEXT_RESERVE]} != '4096' || \
      ${env_values[FLUXIBRI_LOCAL_CONTEXT_KEEP]} != '8192' ]]; then
    fail 'stable context and compaction values must be 16384/4096/8192'
fi
if (( env_values[FLUXIBRI_LOCAL_CONTEXT_RESERVE] >= env_values[FLUXIBRI_LOCAL_CONTEXT_SIZE] ||
      env_values[FLUXIBRI_LOCAL_CONTEXT_KEEP] > env_values[FLUXIBRI_LOCAL_CONTEXT_SIZE] - env_values[FLUXIBRI_LOCAL_CONTEXT_RESERVE] )); then
    fail '16K compaction invariants are invalid'
fi
[[ ${env_values[FLUXIBRI_LOCAL_PARALLEL]} == '1' ]] || \
    fail 'parallel inference slots must be 1'
[[ ${env_values[FLUXIBRI_LOCAL_V_CACHE]} == 'f16' ]] || \
    fail 'V cache must remain f16'

for env_key in "${expected_env_keys[@]}"; do
    [[ ${env_values[$env_key]} == "${expected_env_values[$env_key]}" ]] || \
        fail "environment value mismatch for $env_key"
done

jq -e '(keys | sort) == (["schemaVersion", "defaultProfile", "profiles"] | sort)' \
    "$PROFILES_FILE" >/dev/null || \
    fail 'profile document top-level keys must be exactly schemaVersion, defaultProfile, and profiles'
jq -e '.schemaVersion == 1 and .defaultProfile == "stable"' \
    "$PROFILES_FILE" >/dev/null || \
    fail 'profile schema and default profile are invalid'
jq -e '.profiles.stable == {
    type: "stable",
    enabled: true,
    llamaHost: "127.0.0.1",
    llamaPort: 8080,
    contextSize: 16384,
    contextReserve: 4096,
    contextKeep: 8192,
    threads: 10,
    buildJobs: 12,
    parallel: 1,
    device: "none",
    gpuLayers: 0,
    flashAttention: "off",
    kCache: "f16",
    vCache: "f16",
    batchSize: 2048,
    ubatchSize: 512,
    modelSourceId: "unsloth/Qwen3.8-27B-GGUF:UD-Q4_K_M",
    modelId: "Qwen3.8-27B-UD-Q4_K_M",
    modelFile: "Qwen3.8-27B-UD-Q4_K_M.gguf",
    minMemAvailableMiB: 1536,
    maxSwapGrowthMiB: 512
}' "$PROFILES_FILE" >/dev/null || \
    fail 'stable profile must match the environment defaults'
jq -e '.profiles.extended == {
    type: "extended",
    enabled: false,
    inherits: "stable",
    contextSize: 32768,
    contextReserve: 8192,
    contextKeep: 16384,
    activationGate: "load-verification"
}' "$PROFILES_FILE" >/dev/null || \
    fail 'extended profile must remain disabled pending load verification'

jq -e --arg source_id "${env_values[FLUXIBRI_LOCAL_MODEL_SOURCE_ID]}" \
    --arg model_id "${env_values[FLUXIBRI_LOCAL_MODEL_ID]}" \
    --arg model_file "${env_values[FLUXIBRI_LOCAL_MODEL_FILE]}" \
    '.model.sourceId == $source_id and .model.file == $model_file and $model_id == "Qwen3.8-27B-UD-Q4_K_M"' \
    "$LOCK_FILE" >/dev/null || \
    fail 'lock, environment, and profile model identities must agree'

local_allowed_keys='["compaction","defaultModel","defaultProjectTrust","defaultProvider","defaultTools","enableInstallTelemetry","retry"]'
safe_allowed_keys='["compaction","defaultModel","defaultProjectTrust","defaultProvider","defaultTools","enableInstallTelemetry","extensions","packages","retry","skills","themes"]'
jq -e --argjson allowed "$local_allowed_keys" '(keys | sort) == ($allowed | sort)' \
    "$LOCAL_SETTINGS" >/dev/null || \
    fail 'local settings contain unsupported upstream fields'
jq -e --argjson allowed "$safe_allowed_keys" '(keys | sort) == ($allowed | sort)' \
    "$SAFE_SETTINGS" >/dev/null || \
    fail 'safe settings contain unsupported upstream fields'

jq -e '.defaultProjectTrust == "ask"' "$LOCAL_SETTINGS" >/dev/null || \
    fail 'local project trust must be ask'
jq -e '.defaultProjectTrust == "never"' "$SAFE_SETTINGS" >/dev/null || \
    fail 'safe project trust must be never'
jq -e '.packages == [] and .extensions == [] and .themes == [] and .skills == []' \
    "$SAFE_SETTINGS" >/dev/null || \
    fail 'safe packages, extensions, themes, and skills must be empty'

for settings_file in "$LOCAL_SETTINGS" "$SAFE_SETTINGS"; do
    jq -e '.defaultProvider == "llama.cpp" and .defaultModel == "Qwen3.8-27B-UD-Q4_K_M"' \
        "$settings_file" >/dev/null || \
        fail 'Pi provider and model defaults are invalid'
    jq -e '.defaultTools == ["read", "bash", "edit", "write", "grep", "find", "ls"]' \
        "$settings_file" >/dev/null || \
        fail 'Pi settings must enable exactly the seven configured built-in tools'
    jq -e '.enableInstallTelemetry == false' "$settings_file" >/dev/null || \
        fail 'Pi install telemetry must be disabled'
    jq -e '.retry == {provider: {maxRetries: 0}}' "$settings_file" >/dev/null || \
        fail 'Pi provider retries must be 0'
    jq -e '.compaction == {enabled: true, reserveTokens: 4096, keepRecentTokens: 8192}' \
        "$settings_file" >/dev/null || \
        fail 'Pi compaction must match the stable 4096/8192 contract'
done

printf 'PASS: local Pi assets satisfy the static contract\n'
