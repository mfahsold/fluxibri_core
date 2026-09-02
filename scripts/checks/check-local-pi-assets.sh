#!/usr/bin/env bash
set -euo pipefail

IFS=$'\n\t'
export LC_ALL=C

fail() {
    printf 'FAIL: %s\n' "$*" >&2
    exit 1
}

usage() {
    printf 'Usage: %s [docs [REPOSITORY_ROOT]|--root REPOSITORY_ROOT|REPOSITORY_ROOT]\n' "${0##*/}" >&2
}

SCRIPT_REPO_ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
CHECK_DOCUMENTATION=false
case $# in
    0)
        REPO_ROOT=$SCRIPT_REPO_ROOT
        CHECK_DOCUMENTATION=true
        ;;
    1)
        if [[ $1 == 'docs' ]]; then
            REPO_ROOT=$SCRIPT_REPO_ROOT
            CHECK_DOCUMENTATION=true
        elif [[ $1 != -* ]]; then
            REPO_ROOT=$1
        else
            usage
            exit 2
        fi
        ;;
    2)
        if [[ $1 == '--root' ]]; then
            REPO_ROOT=$2
        elif [[ $1 == 'docs' ]]; then
            REPO_ROOT=$2
            CHECK_DOCUMENTATION=true
        else
            usage
            exit 2
        fi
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
MODEL_CATALOG="$REPO_ROOT/integrations/pi/models.json"
LLAMA_LAUNCHER="$REPO_ROOT/integrations/pi/bin/fluxibri-local-llama"
PI_LOCAL_LAUNCHER="$REPO_ROOT/integrations/pi/bin/pi-local"
PI_SAFE_LAUNCHER="$REPO_ROOT/integrations/pi/bin/pi-safe"
USER_SERVICE_TEMPLATE="$REPO_ROOT/infra/systemd/fluxibri-local-llama.service.in"
LOCAL_SETTINGS="$REPO_ROOT/integrations/pi/settings/local.json"
SAFE_SETTINGS="$REPO_ROOT/integrations/pi/settings/safe.json"
APPEND_SYSTEM="$REPO_ROOT/integrations/pi/APPEND_SYSTEM.md"
README_FILE="$REPO_ROOT/integrations/pi/README.md"

asset_files=(
    "$ENV_FILE"
    "$PROFILES_FILE"
    "$LOCK_FILE"
    "$MODEL_CATALOG"
    "$LLAMA_LAUNCHER"
    "$PI_LOCAL_LAUNCHER"
    "$PI_SAFE_LAUNCHER"
    "$USER_SERVICE_TEMPLATE"
    "$LOCAL_SETTINGS"
    "$SAFE_SETTINGS"
    "$APPEND_SYSTEM"
    "$README_FILE"
)
json_files=(
    "$PROFILES_FILE"
    "$LOCK_FILE"
    "$MODEL_CATALOG"
    "$LOCAL_SETTINGS"
    "$SAFE_SETTINGS"
)

for asset_file in "${asset_files[@]}"; do
    [[ -f "$asset_file" ]] || fail "required local Pi asset is missing: ${asset_file#"$REPO_ROOT"/}"
done
command -v jq >/dev/null 2>&1 || fail 'jq is required'

credential_like_json_key() {
    jq -e '
        def credential_key:
            ascii_downcase |
            gsub("[^a-z0-9]"; "") |
            . as $key |
            ($key | endswith("apikey")) or
            ($key | endswith("privatekey")) or
            ($key | endswith("authorization")) or
            ($key | endswith("oauth")) or
            ($key | endswith("authheader")) or
            ($key | endswith("headers")) or
            ($key == "passwd") or
            ($key | endswith("password")) or
            ($key | endswith("credential")) or
            ($key | endswith("credentials")) or
            ($key == "token") or
            ($key | endswith("token")) or
            ($key == "secret") or
            ($key | endswith("secret"));
        [
            paths(objects) as $path |
            getpath($path) | keys[] |
            select(credential_key) |
            $path + [.]
        ]
    ' "$1"
}

for json_file in "${json_files[@]}"; do
    jq empty "$json_file" >/dev/null 2>&1 || \
        fail "invalid JSON: ${json_file#"$REPO_ROOT"/}"
    jq -se 'length == 1 and (.[0] | type == "object")' \
        "$json_file" >/dev/null 2>&1 || \
        fail "JSON asset must contain exactly one top-level object: ${json_file#"$REPO_ROOT"/}"
    if [[ $json_file == "$MODEL_CATALOG" ]]; then
        jq -e '(.providers | type == "object" and keys == ["llama.cpp"])' \
            "$json_file" >/dev/null || \
            fail 'local Pi model catalog must contain exactly one loopback provider'
        credential_paths=$(credential_like_json_key "$json_file") || \
            fail 'failed to inspect local Pi model catalog credential keys'
        [[ $credential_paths == $'[\n  [\n    "providers",\n    "llama.cpp",\n    "apiKey"\n  ]\n]' ]] || \
            fail "credential-like JSON keys are forbidden: ${json_file#"$REPO_ROOT"/}"
        jq -e '.providers["llama.cpp"].apiKey == "local"' "$json_file" >/dev/null || \
            fail 'local Pi catalog API key must be the literal value local'
        jq -e '
            .providers == {
                "llama.cpp": {
                    baseUrl: "http://127.0.0.1:8080/v1",
                    api: "openai-completions",
                    apiKey: "local",
                    models: [{
                        id: "Qwen3.8-27B-UD-Q4_K_M",
                        name: "Qwen3.8 27B UD-Q4_K_M (local)",
                        reasoning: false,
                        input: ["text"],
                        contextWindow: 16384,
                        maxTokens: 4096,
                        cost: {input: 0, output: 0, cacheRead: 0, cacheWrite: 0},
                        compat: {
                            supportsDeveloperRole: false,
                            supportsReasoningEffort: false,
                            supportsUsageInStreaming: true
                        }
                    }]
                }
            }' "$json_file" >/dev/null || \
            fail 'local Pi model catalog must contain exactly one loopback provider'
    else
        credential_paths=$(credential_like_json_key "$json_file") || \
            fail "failed to inspect credential-like JSON keys: ${json_file#"$REPO_ROOT"/}"
        [[ $credential_paths == '[]' ]] || \
            fail "credential-like JSON keys are forbidden: ${json_file#"$REPO_ROOT"/}"
    fi
done

for launcher in "$LLAMA_LAUNCHER" "$PI_LOCAL_LAUNCHER" "$PI_SAFE_LAUNCHER"; do
    [[ -x "$launcher" && ! -L "$launcher" ]] || \
        fail "local Pi launcher must be an executable regular file: ${launcher#"$REPO_ROOT"/}"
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

grep -Fq 'PI_CODING_AGENT_DIR=$HOME/.pi/agent' "$APPEND_SYSTEM" || \
    fail 'APPEND_SYSTEM must document the forced Pi agent directory'
if grep -Fq 'Launchers must export exactly' "$APPEND_SYSTEM"; then
    fail 'APPEND_SYSTEM must not claim that all launcher environment is exhaustive'
fi

if grep -Eqi 'runtime smokes? (passed|complete|completed|succeeded)' \
    "$APPEND_SYSTEM" "$README_FILE"; then
    fail 'documentation must not claim completed runtime smokes'
fi

endpoint_host_pattern='(\[[[:xdigit:]:.]+\]|[[:alnum:].-]*[[:alpha:]][[:alnum:].-]*|([0-9]{1,3}\.){3}[0-9]{1,3})'
endpoint_port_pattern='[0-9]{1,5}'
endpoint_token_pattern="${endpoint_host_pattern}:${endpoint_port_pattern}(\$|[^[:alnum:].:_-])"
endpoint_url_pattern="[[:alpha:]][[:alnum:]+.-]*://${endpoint_host_pattern}:${endpoint_port_pattern}"

extract_endpoint_tokens() {
    grep -Eo "$endpoint_token_pattern" | sed -E 's/[^0-9]+$//'
}

mapfile -t documented_endpoints < <(
    {
        grep -Eho "$endpoint_url_pattern" "${asset_files[@]}" || true
        grep -Ehi \
            '^[[:space:]]*[[:alnum:]_]*(LISTEN|BIND|ENDPOINT|ADDRESS|ADDR|HOSTPORT)[[:alnum:]_]*[[:space:]]*[:=]' \
            "${asset_files[@]}" |
            sed -E 's/^[^:=]*[:=][[:space:]]*["'"'"']?//' |
            extract_endpoint_tokens || true
        grep -Ehi -- '--(listen|bind|endpoint|address|addr|hostport)(=|[[:space:]])' \
            "${asset_files[@]}" |
            grep -Ev '^[[:space:]]*#' |
            sed -E 's/^.*--[^=[:space:]]+(=|[[:space:]])[[:space:]]*["'"'"']?//' |
            extract_endpoint_tokens || true
    } |
        sed -E 's#^[[:alpha:]][[:alnum:]+.-]*://##; s/[^0-9]+$//' |
        sort -u || true
)
if ((${#documented_endpoints[@]} != 1)) || \
    [[ ${documented_endpoints[0]-} != '127.0.0.1:8080' ]]; then
    fail 'the only documented host and port must be 127.0.0.1:8080'
fi

jq -e '.schemaVersion == 1' "$LOCK_FILE" >/dev/null || \
    fail 'runtime lock schemaVersion must be 1'
jq -e '(.verifiedAt | test("^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z$")) and .verification.status == "verified" and .verification.runtimeSmokesCompleted == true' \
    "$LOCK_FILE" >/dev/null || \
    fail 'runtime lock must be verified with verifiedAt and completed smokes'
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
jq -e '.pi.selected.extensionImportSmoke.status == "passed" and .pi.selected.extensionImportSmoke.scope == "published-bin-extension-import" and .pi.selected.extensionImportSmoke.runtimeVerified == true' \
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
    FLUXIBRI_LOCAL_SLEEP_IDLE_SECONDS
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
    [FLUXIBRI_LOCAL_THREADS]='6'
    [FLUXIBRI_LOCAL_BUILD_JOBS]='7'
    [FLUXIBRI_LOCAL_PARALLEL]='1'
    [FLUXIBRI_LOCAL_DEVICE]='none'
    [FLUXIBRI_LOCAL_GPU_LAYERS]='0'
    [FLUXIBRI_LOCAL_FLASH_ATTN]='off'
    [FLUXIBRI_LOCAL_K_CACHE]='f16'
    [FLUXIBRI_LOCAL_V_CACHE]='f16'
    [FLUXIBRI_LOCAL_BATCH_SIZE]='308'
    [FLUXIBRI_LOCAL_UBATCH_SIZE]='308'
    [FLUXIBRI_LOCAL_SLEEP_IDLE_SECONDS]='600'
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
    threads: 6,
    buildJobs: 7,
    parallel: 1,
    device: "none",
    gpuLayers: 0,
    flashAttention: "off",
    kCache: "f16",
    vCache: "f16",
    batchSize: 308,
    ubatchSize: 308,
    sleepIdleSeconds: 600,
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

if [[ $CHECK_DOCUMENTATION == true ]]; then
    documentation_files=(
        .env.example
        README.md
        ARCHITECTURE.md
        CHANGELOG.md
        DEVELOPER_QUICKSTART.md
        AGENTS.md
        CLAUDE.md
        .github/copilot-instructions.md
        docs/3_reference/Local_Workstation_Inference.md
        docs/3_reference/Supported_Runtimes.md
        docs/3_reference/LLM_Inference_Stack_Guide.md
        docs/3_reference/Commands.md
        docs/1_tutorials/Enduser_Feature_Map.md
        docs/1_tutorials/UI_Feature_Guide.md
        docs/2_how-to/dev/HYBRID_LAPTOP_WORKFLOW.md
        docs/5_development/Documentation_Sources.md
        docs/index.md
        docs/cluster-deploy.md
        docs/3_reference/LLM_Performance_Tuning.md
        docs/2_how-to/dev/LLM_API_USAGE.md
        docs/4_explanation/Why_Local_First.md
        docs/4_explanation/Local_CI_Registry_Concept.md
        docs/4_explanation/architecture/ARCHITECTURE_CONCEPTUAL.md
        docs/6_business/Product_Requirements_Document.md
        docs/2_how-to/dev/DX_Quick_Reference.md
        docs/2_how-to/dev/Advanced_Build_Workflows.md
        docs/2_how-to/deploy/Open_WebUI_Deployment.md
        docs/2_how-to/testing/MCP_Integration_Test_Guide.md
        docs/2_how-to/deploy/CANONICAL_DEPLOYMENT.md
        docs/2_how-to/deploy/SERVICE_QUICKSTARTS.md
        docs/2_how-to/deployment/Phase_1_Execution_Plan.md
        docs/2_how-to/dev/Environment_Setup.md
        docs/2_how-to/dev/README.md
        docs/2_how-to/guides/SmokeTests.md
        docs/2_how-to/integrate/MCP_Gateway_Integration_Guide.md
        docs/2_how-to/ops/GitOps_Disaster_Recovery.md
        docs/2_how-to/ops/Configuration_Management.md
        docs/2_how-to/ops/PHASE3_HARDENING_RUNBOOK.md
        docs/2_how-to/ops/SERVICE_INTEGRATION_TROUBLESHOOTING.md
        docs/2_how-to/ops/PV_Energy_Integration_Rollout.md
        docs/2_how-to/setup/Node_Baseline_Consistency.md
        docs/3_reference/K3S_HARDENING_GUIDE.md
        docs/5_development/Project_Definition_of_Done.md
        deploy/compose/docker-compose.yml
        deploy/k3s/CLUSTER_STATE.md
        deploy/k3s/llama-box/models/model-tier-selection.yaml
        scripts/ops/README.md
        docs/superpowers/specs/2026-08-27-t14s-local-pi-design.md
        llms.txt
        mkdocs.yml
    )
    for documentation_path in "${documentation_files[@]}"; do
        [[ -f "$REPO_ROOT/$documentation_path" ]] || \
            fail "required local/cluster documentation is missing: $documentation_path"
    done

    SUPPORTED_RUNTIMES="$REPO_ROOT/docs/3_reference/Supported_Runtimes.md"
    LOCAL_WORKSTATION="$REPO_ROOT/docs/3_reference/Local_Workstation_Inference.md"
    STACK_GUIDE="$REPO_ROOT/docs/3_reference/LLM_Inference_Stack_Guide.md"
    QUICKSTART="$REPO_ROOT/DEVELOPER_QUICKSTART.md"
    OPEN_WEBUI_GUIDE="$REPO_ROOT/docs/2_how-to/deploy/Open_WebUI_Deployment.md"
    ENDUSER_FEATURE_MAP="$REPO_ROOT/docs/1_tutorials/Enduser_Feature_Map.md"
    MCP_INTEGRATION_GUIDE="$REPO_ROOT/docs/2_how-to/testing/MCP_Integration_Test_Guide.md"
    UI_FEATURE_GUIDE="$REPO_ROOT/docs/1_tutorials/UI_Feature_Guide.md"
    CONCEPTUAL_ARCHITECTURE="$REPO_ROOT/docs/4_explanation/architecture/ARCHITECTURE_CONCEPTUAL.md"
    PHASE3_HARDENING_RUNBOOK="$REPO_ROOT/docs/2_how-to/ops/PHASE3_HARDENING_RUNBOOK.md"
    SERVICE_TROUBLESHOOTING="$REPO_ROOT/docs/2_how-to/ops/SERVICE_INTEGRATION_TROUBLESHOOTING.md"
    ADVANCED_WORKFLOWS="$REPO_ROOT/docs/2_how-to/dev/Advanced_Build_Workflows.md"
    CANONICAL_DEPLOYMENT="$REPO_ROOT/docs/2_how-to/deploy/CANONICAL_DEPLOYMENT.md"
    LOCAL_CI_REGISTRY="$REPO_ROOT/docs/4_explanation/Local_CI_Registry_Concept.md"
    COMMAND_REFERENCE="$REPO_ROOT/docs/3_reference/Commands.md"
    API_GUIDE="$REPO_ROOT/docs/2_how-to/dev/LLM_API_USAGE.md"
    SMOKE_TESTS="$REPO_ROOT/docs/2_how-to/guides/SmokeTests.md"
    DEVELOPER_HUB="$REPO_ROOT/docs/2_how-to/dev/README.md"
    OPERATIONS_GUIDE="$REPO_ROOT/scripts/ops/README.md"
    LOCAL_PI_SPEC="$REPO_ROOT/docs/superpowers/specs/2026-08-27-t14s-local-pi-design.md"
    LLMS_MAP="$REPO_ROOT/llms.txt"
    COMPOSE_FILE="$REPO_ROOT/deploy/compose/docker-compose.yml"
    PRD_FILE="$REPO_ROOT/docs/6_business/Product_Requirements_Document.md"

    mapfile -t runtime_families < <(
        sed -n 's/^## Runtime family: //p' "$SUPPORTED_RUNTIMES"
    )
    [[ ${runtime_families[*]} == $'Local\nCluster' ]] || \
        fail 'Supported_Runtimes must contain exactly the Local and Cluster runtime families'
    for profile_name in native-workstation compose-apps cluster-k3s; do
        grep -Fqx "### Profile: $profile_name" "$SUPPORTED_RUNTIMES" || \
            fail "Supported_Runtimes is missing profile: $profile_name"
    done

    for required_term in loopback stable pi-local pi-safe rollback; do
        grep -Fq "$required_term" "$LOCAL_WORKSTATION" || \
            fail "Local_Workstation_Inference is missing contract term: $required_term"
    done
    grep -Eq '^\|[[:space:]]*`extended`[[:space:]]*\|.*(disabled|deferred)' \
        "$LOCAL_WORKSTATION" || \
        fail 'Local_Workstation_Inference must use the actual extended profile identifier'
    grep -Eiq '`extended`.*(disabled.*deferred|deferred.*disabled)' \
        "$LOCAL_WORKSTATION" || \
        fail 'Local_Workstation_Inference must mark extended disabled and deferred'
    if grep -Fq 'extended-deferred-disabled' "$LOCAL_WORKSTATION"; then
        fail 'Local_Workstation_Inference must use the actual extended profile identifier'
    fi
    grep -Eiq '`inventory-legacy`.*(mutates|writes|creates).*(private|Fluxibri)|\b(mutates|writes|creates).*[` ]inventory-legacy.*(private|Fluxibri)' \
        "$LOCAL_WORKSTATION" || \
        fail 'inventory-legacy must disclose its private Fluxibri state mutation'
    grep -Eiq '`inventory-legacy --dry-run`.*read-only|read-only.*`inventory-legacy --dry-run`' \
        "$LOCAL_WORKSTATION" || \
        fail 'inventory-legacy --dry-run must be documented as fully read-only'
    grep -Fq 'implementation-status: verified' "$LOCAL_WORKSTATION" || \
        fail 'Local_Workstation_Inference must expose the verified implementation status'
    grep -Fq 'Router/launcher contract | implemented source contract; `pi-local` validates the private runtime file and committed local/safe catalog pair before it reaches systemd or Pi' "$LOCAL_WORKSTATION" || \
        fail 'Local_Workstation_Inference must record the implemented router/launcher gate contract'
    grep -Fq 'Systemd/runtime source integration: implemented' "$LOCAL_WORKSTATION" || \
        fail 'Local_Workstation_Inference must record the implemented systemd/runtime source integration'
    grep -Fq 'Host installation and runtime acceptance' "$LOCAL_WORKSTATION" || \
        fail 'Local_Workstation_Inference must keep host installation and runtime acceptance'
    grep -Fq 'The verified committed local/safe catalog pair is required before pi-local starts the service or Pi.' "$LOCAL_WORKSTATION" || \
        fail 'Local_Workstation_Inference must require the verified catalog pair before pi-local starts'
    grep -Fq 'Rollback --apply removes only recorded Fluxibri-created enable links; full asset restoration remains deferred.' "$LOCAL_WORKSTATION" || \
        fail 'Local_Workstation_Inference must bound rollback --apply to recorded enable links'
    grep -Fq 'the Task 5 user-service source integration are implemented' "$LLMS_MAP" || \
        fail 'llms.txt must record the implemented Task 5 user-service source integration'
    grep -Fq 'user-service source integration are implemented' "$SMOKE_TESTS" || \
        fail 'SmokeTests must distinguish implemented Task 5 source integration from pending host acceptance'
    grep -Fq 'committed catalog-pair gate' "$DEVELOPER_HUB" || \
        fail 'developer workflow hub must disclose the committed catalog-pair gate'
    grep -Fq 'Task 5 source integration' "$OPERATIONS_GUIDE" || \
        fail 'scripts/ops README must describe the Task 5 source integration boundary'
    grep -Fzq $'A tracked source contract is not proof that this host has an\ninstalled service, model, or accepted llama.cpp runtime.' "$OPERATIONS_GUIDE" || \
        fail 'scripts/ops README must distinguish source integration from host acceptance'
    grep -Fq 'Task 4 prüft diese Quelle; erst Task 5 veröffentlicht' "$LOCAL_PI_SPEC" || \
        fail 'approved local Pi design must preserve the Task 4 source and Task 5 pair boundary'

    grep -Fq 'Local_Workstation_Inference.md' "$STACK_GUIDE" || \
        fail 'LLM_Inference_Stack_Guide must link the native local runtime'
    grep -Fq '../../deploy/compose/README.md' "$STACK_GUIDE" || \
        fail 'LLM_Inference_Stack_Guide must link the Compose application stack'
    grep -Fq '../../deploy/k3s/CLUSTER_STATE.md' "$STACK_GUIDE" || \
        fail 'LLM_Inference_Stack_Guide must link the dynamic cluster state'

    if grep -Eiq '(native|systemd).{0,48}(unsupported|not supported)|(unsupported|not supported).{0,48}(native|systemd)' \
        "$SUPPORTED_RUNTIMES" "$STACK_GUIDE"; then
        fail 'active runtime documentation must not call the native systemd runtime unsupported'
    fi
    dynamic_status_docs=(
        README.md
        ARCHITECTURE.md
        DEVELOPER_QUICKSTART.md
        AGENTS.md
        CLAUDE.md
        docs/2_how-to/deployment/Phase_1_Execution_Plan.md
        docs/2_how-to/ops/GitOps_Disaster_Recovery.md
        docs/2_how-to/ops/PV_Energy_Integration_Rollout.md
        docs/2_how-to/ops/Zero_Trust_Networking_Guide.md
        docs/2_how-to/setup/Node_Baseline_Consistency.md
        docs/3_reference/K3S_HARDENING_GUIDE.md
        docs/3_reference/Supported_Runtimes.md
        docs/6_business/Product_Requirements_Document.md
    )
    dynamic_status_paths=()
    for documentation_path in "${dynamic_status_docs[@]}"; do
        dynamic_status_paths+=("$REPO_ROOT/$documentation_path")
    done
    if grep -Eiq \
        '((current|currently|active|existing|running|all).{0,48}[0-9]+[ -]?(node|nodes|Knoten))|([0-9]+[ -]?(node|nodes|Knoten).{0,48}(current|currently|active|existing|running))' \
        "${dynamic_status_paths[@]}"; then
        fail 'active documentation must delegate current node counts to CLUSTER_STATE.md'
    fi
    root_target_docs=(
        "$REPO_ROOT/README.md"
        "$REPO_ROOT/DEVELOPER_QUICKSTART.md"
        "$REPO_ROOT/AGENTS.md"
        "$REPO_ROOT/CLAUDE.md"
        "$REPO_ROOT/.github/copilot-instructions.md"
        "$REPO_ROOT/docs/2_how-to/ops/Configuration_Management.md"
        "$REPO_ROOT/docs/cluster-deploy.md"
    )
    if grep -Eq '(^|[[:space:]])make (validate|diff|deploy-core|reconcile-config)([[:space:]#]|$)' \
        "${root_target_docs[@]}"; then
        fail 'documentation must not advertise nonexistent root cluster Make targets'
    fi

    grep -Fq 'claude-local -> Cluster LiteLLM' "$REPO_ROOT/CLAUDE.md" || \
        fail 'CLAUDE.md must define claude-local as the Cluster LiteLLM path'
    grep -Fq 'pi-local -> native workstation llama.cpp' "$REPO_ROOT/CLAUDE.md" || \
        fail 'CLAUDE.md must define pi-local as the native workstation path'
    grep -Fq 'native-workstation' "$REPO_ROOT/docs/6_business/Product_Requirements_Document.md" || \
        fail 'the PRD must include the native workstation product path'
    grep -Eiq '`ui`.*(built-in|integrated).*(document|RAG)|built-in.*(document|RAG).*`ui`' \
        "$OPEN_WEBUI_GUIDE" || \
        fail 'Open WebUI docs must describe built-in document RAG in the ui profile'
    grep -Fq 'The local `cognee` profile retains backend services only; it does not register web search or persistent Cognee memory in Open WebUI.' \
        "$OPEN_WEBUI_GUIDE" || \
        fail 'Open WebUI docs must mark the local Cognee profile as backend-only'
    grep -Eiq '(accepted only|only).{0,80}(Cluster|cluster)|(Cluster|cluster).{0,80}(accepted only|only)' \
        "$OPEN_WEBUI_GUIDE" || \
        fail 'Open WebUI docs must route end-user search and memory to the accepted Cluster path'
    grep -Fq 'The local `cognee` profile does not register a memory tool in Open WebUI.' \
        "$ENDUSER_FEATURE_MAP" || \
        fail 'Enduser Feature Map must not advertise local Cognee UI tools'
    grep -Fq 'Cluster-owned end-user capabilities' "$ENDUSER_FEATURE_MAP" || \
        fail 'Enduser Feature Map must route advanced knowledge features to the Cluster path'
    grep -Fq 'it does not register `MCP_SERVERS`' "$MCP_INTEGRATION_GUIDE" || \
        fail 'MCP integration guide must preserve the local UI boundary'
    grep -Fq 'Cluster-owned end-user' "$MCP_INTEGRATION_GUIDE" || \
        fail 'MCP integration guide must route end-user tools to the Cluster path'
    grep -Fq 'starts backend components only; it does not add user-facing' \
        "$UI_FEATURE_GUIDE" || \
        fail 'UI Feature Guide must not advertise local Cognee UI tools'
    grep -Fq 'It intentionally does not register' "$CONCEPTUAL_ARCHITECTURE" || \
        fail 'Conceptual architecture must preserve the local UI tool boundary'
    grep -Fq 'There is currently no supported, repository-owned PVC sync entrypoint.' \
        "$CANONICAL_DEPLOYMENT" || \
        fail 'Canonical deployment docs must mark the missing PVC sync entrypoint as pending'
    grep -Fq 'scripts/ops/push-registry-config.sh' \
        "$REPO_ROOT/docs/4_explanation/Local_CI_Registry_Concept.md" || \
        fail 'registry architecture must name the implemented client configuration entrypoint'
    if grep -Fq 'scripts/ops/push-registries.sh' \
        "$REPO_ROOT/docs/4_explanation/Local_CI_Registry_Concept.md"; then
        fail 'registry architecture must not advertise the removed registry client entrypoint'
    fi
    grep -Fq 'does **not** configure registry' "$LOCAL_CI_REGISTRY" || \
        fail 'registry architecture must disclose the missing registry authentication contract'
    if grep -Eiq 'Only the CI pipeline/admins push|Auth for Pushing' "$LOCAL_CI_REGISTRY"; then
        fail 'registry architecture must not claim unimplemented push authorization'
    fi
    for cli_documentation in "$ADVANCED_WORKFLOWS" "$CANONICAL_DEPLOYMENT" "$LOCAL_CI_REGISTRY" "$COMMAND_REFERENCE"; do
        if grep -Eq '^[[:space:]]*(go run \./cmd/)?fluxibri deployment deploy [^[:space:]]+[[:space:]]*$' \
            "$cli_documentation"; then
            fail "CLI documentation must not present the default deployment command as a canonical Cluster apply path: ${cli_documentation#"$REPO_ROOT"/}"
        fi
    done
    if grep -Eq '^[[:space:]]*make -C deploy/k3s (deploy|deploy-core|deploy-apps)([[:space:]]*(#.*)?)?$' \
        "$COMMAND_REFERENCE"; then
        fail 'command reference must not present a direct K3s deployment target as a primary path'
    fi
    for historical_record in "$PHASE3_HARDENING_RUNBOOK" "$SERVICE_TROUBLESHOOTING"; do
        grep -Fq 'Historical / non-operational.' "$historical_record" || \
            fail "retired integration record must be marked non-operational: ${historical_record#"$REPO_ROOT"/}"
    done
    if grep -Eq 'SEARXNG_QUERY_URL|--profile open-brain|ingress-searxng\.yaml' \
        "$PHASE3_HARDENING_RUNBOOK" "$SERVICE_TROUBLESHOOTING"; then
        fail 'retired integration records must not revive removed SearXNG activation paths'
    fi
    if rg -n --glob '*.md' '\]\([^)]*scripts/(deploy|ops/fluxibri-sync)\.sh' \
        "$REPO_ROOT/docs" >/dev/null; then
        fail 'active documentation must not link to removed deployment helper scripts'
    fi
    grep -Fq 'Local workstation inference' "$REPO_ROOT/llms.txt" || \
        fail 'llms.txt must map the native workstation reference'
    grep -Fq 'Local Workstation Inference: 3_reference/Local_Workstation_Inference.md' \
        "$REPO_ROOT/mkdocs.yml" || \
        fail 'MkDocs navigation must expose local workstation inference'

    for required_heading in \
        '## Prerequisites' \
        '## Configuration management' \
        '## Distributed Buildx (Cluster Build Pool)' \
        '## Native workstation: current checkpoint' \
        '## Local applications with Compose' \
        '## K3s cluster'; do
        grep -Fqx "$required_heading" "$QUICKSTART" || \
            fail "Developer Quickstart is missing actionable section: $required_heading"
    done

    stale_fragments=(
        '#tldr---local-first-wenn-kein-cluster-verf%C3%BCgbar'
        '#tldr---one-command-dev-cluster'
        'AGENTS.md#ai-agent-integration'
        '#step-1-deploy-kepler)'
    )
    for stale_fragment in "${stale_fragments[@]}"; do
        if grep -Fq "$stale_fragment" \
            "$REPO_ROOT/docs/1_tutorials/quickstart_tldr.md" \
            "$REPO_ROOT/docs/2_how-to/dev/Environment_Setup.md" \
            "$REPO_ROOT/docs/2_how-to/integrate/MCP_Gateway_Integration_Guide.md" \
            "$REPO_ROOT/docs/2_how-to/ops/PV_Energy_Integration_Rollout.md"; then
            fail "active documentation contains a stale fragment link: $stale_fragment"
        fi
    done

    cluster_workflow_docs=(
        README.md
        AGENTS.md
        DEVELOPER_QUICKSTART.md
        docs/2_how-to/dev/Advanced_Build_Workflows.md
        docs/2_how-to/deploy/Open_WebUI_Deployment.md
        docs/2_how-to/deploy/CANONICAL_DEPLOYMENT.md
        docs/2_how-to/dev/DX_Quick_Reference.md
        docs/2_how-to/dev/HYBRID_LAPTOP_WORKFLOW.md
        docs/2_how-to/ops/Configuration_Management.md
        docs/3_reference/Commands.md
        docs/3_reference/Supported_Runtimes.md
        docs/cluster-deploy.md
        docs/4_explanation/Local_CI_Registry_Concept.md
    )
    for documentation_path in "${cluster_workflow_docs[@]}"; do
        documentation_file="$REPO_ROOT/$documentation_path"
        context_line=$(grep -nEm1 '^[[:space:]]*kubectl config current-context[[:space:]]*$' \
            "$documentation_file" | cut -d: -f1 || true)
        validate_line=$(grep -nEm1 '^[[:space:]]*make -C deploy/k3s validate[[:space:]]*$' \
            "$documentation_file" | cut -d: -f1 || true)
        diff_line=$(grep -nEm1 '^[[:space:]]*make -C deploy/k3s diff[[:space:]]*$' \
            "$documentation_file" | cut -d: -f1 || true)
        reconcile_line=$(grep -nEm1 '^[[:space:]]*make -C deploy/k3s reconcile-config[[:space:]]*$' \
            "$documentation_file" | cut -d: -f1 || true)
        health_line=$(grep -nEm1 '^[[:space:]]*make -C deploy/k3s health[[:space:]]*$' \
            "$documentation_file" | cut -d: -f1 || true)
        if [[ -z $context_line || -z $validate_line || -z $diff_line || \
              -z $reconcile_line || -z $health_line ]] || \
            ! ((context_line < validate_line && validate_line < diff_line && \
                diff_line < reconcile_line && reconcile_line < health_line)); then
            fail "cluster workflow must inspect context, validate, diff, then explicitly reconcile: $documentation_path"
        fi
        if ! grep -Eiq \
            'reconcile-config.{0,100}(mutating|mutation|mutiert)|\b(mutating|mutation|mutiert).{0,100}reconcile-config' \
            "$documentation_file"; then
            fail "reconcile-config must be labelled as mutating: $documentation_path"
        fi
    done

    compose_workflow_docs=(
        README.md
        DEVELOPER_QUICKSTART.md
        docs/2_how-to/deploy/Open_WebUI_Deployment.md
        docs/2_how-to/dev/DX_Quick_Reference.md
        docs/2_how-to/dev/HYBRID_LAPTOP_WORKFLOW.md
        docs/2_how-to/dev/LLM_API_USAGE.md
        docs/3_reference/Supported_Runtimes.md
    )
    for documentation_path in "${compose_workflow_docs[@]}"; do
        documentation_file="$REPO_ROOT/$documentation_path"
        config_line=$(grep -nEm1 '^[[:space:]]*docker compose.*config --quiet[[:space:]]*$' \
            "$documentation_file" | cut -d: -f1 || true)
        up_line=$(grep -nEm1 '^[[:space:]]*docker compose.*up([[:space:]]|$)' \
            "$documentation_file" | cut -d: -f1 || true)
        if [[ -z $config_line || -z $up_line ]] || ! ((config_line < up_line)); then
            fail "Compose workflow must render config before up: $documentation_path"
        fi
    done

    command -v docker >/dev/null 2>&1 || \
        fail 'docker is required for documentation Compose contract validation'
    docker compose version >/dev/null 2>&1 || \
        fail 'docker compose is required for documentation Compose contract validation'
    compose_ui_json=$(docker compose -f "$COMPOSE_FILE" --profile ui \
        config --format json 2>/dev/null) || \
        fail 'Compose ui profile must render successfully'
    compose_cognee_json=$(docker compose -f "$COMPOSE_FILE" --profile cognee \
        config --format json 2>/dev/null) || \
        fail 'Compose cognee profile must render successfully'
    jq -e '.services["open-webui"].profiles == ["ui"]' \
        <<<"$compose_ui_json" >/dev/null || \
        fail 'Compose open-webui must belong to the ui profile'
    jq -e '.services["embedding-server"] != null and
        .services["open-webui"].environment.ENABLE_RAG == "true" and
        .services["open-webui"].environment.RAG_OPENAI_API_BASE_URL == "http://embedding-server:8000/v1"' \
        <<<"$compose_ui_json" >/dev/null || \
        fail 'Compose ui must keep built-in document RAG on the embedding server'
    jq -e '.services["open-webui"].depends_on["embedding-server"].condition == "service_healthy"' \
        <<<"$compose_ui_json" >/dev/null || \
        fail 'Compose ui must start the embedding server before Open WebUI'
    jq -e '.services.searxng == null and .services["mcp-searxng"] == null and
        .services["cognee-mcp"] == null and .services["cognee-mcp-user-proxy"] == null and
        .services["ingest-status-api"] == null and
        (.services["open-webui"].depends_on | has("cognee-mcp-user-proxy") | not) and
        (.services["open-webui"].environment | has("MCP_SERVERS") | not) and
        (.services["open-webui"].environment | has("SEARXNG_QUERY_URL") | not)' \
        <<<"$compose_ui_json" >/dev/null || \
        fail 'Compose ui must not register inactive Cognee or SearXNG tools'
    jq -e '.services.searxng != null and .services["mcp-searxng"] != null and
        .services["cognee-mcp"] != null' <<<"$compose_cognee_json" >/dev/null || \
        fail 'Compose cognee profile must provide search and persistent memory backends'
    jq -e '.services["open-webui"].environment as $environment |
        def unavailable_local_cognee_copy:
            test("(?i)web[- ]?suche.{0,220}(nicht teil|nicht verfügbar|cluster)") and
            test("(?i)(persistente?.{0,40}(cognee-)?memory|memory|erinnerung).{0,220}(nicht teil|nicht verfügbar|cluster)");
        ($environment.WEBUI_BANNERS | unavailable_local_cognee_copy) and
        ($environment.DEFAULT_SYSTEM_PROMPT | unavailable_local_cognee_copy)' \
        <<<"$compose_ui_json" >/dev/null || \
        fail 'Compose UI copy must mark web search and persistent memory unavailable in the local ui profile'

    compose_ui_plan=$(docker compose -f "$COMPOSE_FILE" --dry-run --profile ui \
        up -d open-webui 2>&1) || \
        fail 'Compose ui startup plan must render successfully'
    grep -Eiq 'embedding-server|fluxibri-embedding-server-local' <<<"$compose_ui_plan" || \
        fail 'Compose ui startup plan must include the embedding server'

    unreleased_heading_count=$(grep -Ec '^#{1,2} Unreleased$' \
        "$REPO_ROOT/CHANGELOG.md" || true)
    [[ $unreleased_heading_count -eq 1 ]] || \
        fail 'CHANGELOG.md must have exactly one active Unreleased heading'

    grep -Fq 'kubectl apply -k deploy/k3s/apps/open-webui' "$OPEN_WEBUI_GUIDE" || \
        fail 'Open WebUI guide must include the actual targeted K3s deploy command'
    grep -Eiq 'integrations/pi/models\.json.{0,100}(tracked|repository asset|implemented)|(tracked|repository asset|implemented).{0,100}integrations/pi/models\.json' \
        "$API_GUIDE" || \
        fail 'LLM API guide must describe integrations/pi/models.json as a tracked current asset'
    if grep -Eiq 'integrations/pi/models\.json.{0,100}(planned|pending)|(planned|pending).{0,100}integrations/pi/models\.json' \
        "$API_GUIDE"; then
        fail 'LLM API guide must not describe integrations/pi/models.json as planned or pending'
    fi

    grep -Fq 'bash scripts/ops/audit_gdpr.sh' "$REPO_ROOT/AGENTS.md" || \
        fail 'AGENTS.md must retain the GDPR audit gate'
    grep -Fq 'SECURITY.md' "$REPO_ROOT/AGENTS.md" || \
        fail 'AGENTS.md must map the security owner'
    grep -Fq 'SECURITY.md' "$REPO_ROOT/llms.txt" || \
        fail 'llms.txt must map the security owner'

    if grep -Eq '^(LITELLM_ENDPOINT|DEFAULT_MODEL|MCP_MEMORY_ENABLED|MCP_SEARCH_ENABLED|BUILD_DRIVER)=' \
        "$REPO_ROOT/.env.example"; then
        fail '.env.example must not publish unused local stack variables'
    fi
    if grep -Eq 'Status Update \(2026-08-30\)|Current implementation status|Current - Q1 2026|0 problem pods|10-model configuration|local inference without proxy complexity' \
        "$PRD_FILE"; then
        fail 'the PRD must not masquerade dynamic cluster observations as current requirements'
    fi
    grep -Eiq 'claude-local.{0,100}Cluster LiteLLM|Cluster LiteLLM.{0,100}claude-local' \
        "$PRD_FILE" || \
        fail 'the PRD must route claude-local through Cluster LiteLLM'

    if grep -Eq 'validate-baseline|init-baseline|make -C deploy/k3s add-node|scripts/audit-cluster-consistency\.sh|deploy/k3s/node-baseline/' \
        "$REPO_ROOT/docs/2_how-to/setup/Node_Baseline_Consistency.md"; then
        fail 'Node baseline documentation must use implemented operator contracts'
    fi
    if grep -Eq '/home/codeai/fluxibri_core|ssh [^[:space:]]+@192\.168\.' \
        "$REPO_ROOT/docs/2_how-to/ops/GitOps_Disaster_Recovery.md"; then
        fail 'disaster recovery documentation must not copy a live machine checkout or SSH endpoint'
    fi
    if grep -Eq 'Status:.*Production-Ready|Kubernetes 1\.34\.x|^## ✅ Implementation Status' \
        "$REPO_ROOT/docs/3_reference/K3S_HARDENING_GUIDE.md"; then
        fail 'K3s hardening documentation must not present an old snapshot as current state'
    fi
    if grep -Fq 'Qwen3 has bugs with llama.cpp autoparser' \
        "$REPO_ROOT/deploy/k3s/CLUSTER_STATE.md"; then
        fail 'CLUSTER_STATE must scope the historical Qwen3 tool-calling incident narrowly'
    fi
    if grep -Fq 'Qwen3 has tool-calling bugs with llama.cpp' \
        "$REPO_ROOT/deploy/k3s/llama-box/models/model-tier-selection.yaml"; then
        fail 'cluster model documentation must scope the historical Qwen3 observation narrowly'
    fi
    if grep -Eiq 'Netbird Mesh.*Already deployed|Already deployed.*Netbird Mesh' \
        "$REPO_ROOT/docs/2_how-to/ops/Zero_Trust_Networking_Guide.md"; then
        fail 'Zero Trust documentation must not claim Netbird is currently deployed'
    fi
    if grep -Fq '5_development/Ingest_Pipeline_Incident_2026-03-07.md' \
        "$REPO_ROOT/mkdocs.yml"; then
        fail 'MkDocs navigation must not reference the removed ingest incident page'
    fi
fi

printf 'PASS: local Pi assets satisfy the static contract\n'
