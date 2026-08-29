#!/usr/bin/env bash
set -euo pipefail

IFS=$'\n\t'

REPO_ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
CHECKER="$REPO_ROOT/scripts/checks/check-local-pi-assets.sh"

fail() {
    printf 'FAIL: %s\n' "$*" >&2
    exit 1
}

required_assets=(
    config/local/pi-agent.env.example
    config/local/pi-agent-profiles.json
    integrations/pi/runtime.lock.json
    integrations/pi/settings/local.json
    integrations/pi/settings/safe.json
    integrations/pi/APPEND_SYSTEM.md
    integrations/pi/README.md
    scripts/checks/check-local-pi-assets.sh
)

missing_assets=()
for relative_path in "${required_assets[@]}"; do
    if [[ ! -f "$REPO_ROOT/$relative_path" ]]; then
        missing_assets+=("$relative_path")
    fi
done
if ((${#missing_assets[@]} > 0)); then
    printf 'FAIL: missing local Pi asset: %s\n' "${missing_assets[@]}" >&2
    exit 1
fi
[[ -x "$CHECKER" ]] || fail "validator is not executable: $CHECKER"

# Keep the acceptance pins visible at the contract boundary rather than only
# testing the validator's implementation choices.
jq -e '.schemaVersion == 1' "$REPO_ROOT/integrations/pi/runtime.lock.json" >/dev/null
jq -e '.pi.selected.version == "0.84.2" and .model.bytes == 16464440224' \
    "$REPO_ROOT/integrations/pi/runtime.lock.json" >/dev/null
jq -e '.pi.rejectedCandidates[0].version == "0.84.3"' \
    "$REPO_ROOT/integrations/pi/runtime.lock.json" >/dev/null
jq -e '.model.sha256 == "322e194ff79741c7baa497c240f677f54b201b0efab44ca8e50f122b39123482"' \
    "$REPO_ROOT/integrations/pi/runtime.lock.json" >/dev/null
jq -e '.model as $model |
    $model.license == {
        spdx: "Apache-2.0",
        source: {
            kind: "hugging-face-card-metadata",
            repository: $model.repository,
            revision: $model.revision,
            baseModel: "Qwen/Qwen3.8-27B"
        }
    }' "$REPO_ROOT/integrations/pi/runtime.lock.json" >/dev/null
jq -e '.defaultProjectTrust == "ask"' \
    "$REPO_ROOT/integrations/pi/settings/local.json" >/dev/null
jq -e '.defaultProjectTrust == "never" and ((.packages // []) | length == 0)' \
    "$REPO_ROOT/integrations/pi/settings/safe.json" >/dev/null

TEST_TMP=$(mktemp -d)
trap 'rm -rf -- "$TEST_TMP"' EXIT
FIXTURE_ROOT="$TEST_TMP/repository"

reset_fixture() {
    rm -rf -- "$FIXTURE_ROOT"
    mkdir -p \
        "$FIXTURE_ROOT/config/local" \
        "$FIXTURE_ROOT/integrations/pi/settings"
    cp "$REPO_ROOT/config/local/pi-agent.env.example" \
        "$FIXTURE_ROOT/config/local/pi-agent.env.example"
    cp "$REPO_ROOT/config/local/pi-agent-profiles.json" \
        "$FIXTURE_ROOT/config/local/pi-agent-profiles.json"
    cp "$REPO_ROOT/integrations/pi/runtime.lock.json" \
        "$FIXTURE_ROOT/integrations/pi/runtime.lock.json"
    cp "$REPO_ROOT/integrations/pi/settings/local.json" \
        "$FIXTURE_ROOT/integrations/pi/settings/local.json"
    cp "$REPO_ROOT/integrations/pi/settings/safe.json" \
        "$FIXTURE_ROOT/integrations/pi/settings/safe.json"
    cp "$REPO_ROOT/integrations/pi/APPEND_SYSTEM.md" \
        "$FIXTURE_ROOT/integrations/pi/APPEND_SYSTEM.md"
    cp "$REPO_ROOT/integrations/pi/README.md" \
        "$FIXTURE_ROOT/integrations/pi/README.md"
}

run_checker() {
    "$CHECKER" --root "$FIXTURE_ROOT"
}

expect_pass() {
    local label=$1
    local output
    local status

    set +e
    output=$(run_checker 2>&1)
    status=$?
    set -e
    if [[ $status -ne 0 ]]; then
        printf '%s\n' "$output" >&2
        fail "$label: expected exit 0, got $status"
    fi
    [[ "$output" == *'PASS: local Pi assets satisfy the static contract'* ]] || {
        printf '%s\n' "$output" >&2
        fail "$label: missing deterministic PASS diagnostic"
    }
}

expect_fail_with() {
    local label=$1
    local expected=$2
    local output
    local status

    set +e
    output=$(run_checker 2>&1)
    status=$?
    set -e
    if [[ $status -eq 0 ]]; then
        fail "$label: expected nonzero exit"
    fi
    [[ "$output" == *"$expected"* ]] || {
        printf '%s\n' "$output" >&2
        fail "$label: missing diagnostic: $expected"
    }
}

mutate_json() {
    local relative_path=$1
    local filter=$2
    local source="$FIXTURE_ROOT/$relative_path"
    local replacement="$source.replacement"

    jq "$filter" "$source" > "$replacement"
    mv "$replacement" "$source"
}

reset_fixture
expect_pass 'canonical assets'

reset_fixture
{
    printf '{}\n'
    cat "$FIXTURE_ROOT/integrations/pi/runtime.lock.json"
} > "$FIXTURE_ROOT/integrations/pi/runtime.lock.json.replacement"
mv "$FIXTURE_ROOT/integrations/pi/runtime.lock.json.replacement" \
    "$FIXTURE_ROOT/integrations/pi/runtime.lock.json"
expect_fail_with \
    'multiple top-level JSON documents' \
    'JSON asset must contain exactly one top-level object: integrations/pi/runtime.lock.json'

reset_fixture
printf 'FLUXIBRI_LOCAL_UNKNOWN=value\n' >> \
    "$FIXTURE_ROOT/config/local/pi-agent.env.example"
expect_fail_with \
    'unknown environment key' \
    'environment key set must match the launcher contract exactly'

reset_fixture
printf 'FLUXIBRI_LOCAL_THREADS=10\n' >> \
    "$FIXTURE_ROOT/config/local/pi-agent.env.example"
expect_fail_with \
    'duplicate environment key' \
    'environment keys must each appear exactly once'

reset_fixture
printf 'FLUXIBRI_LOCAL_API_KEY=secret-value\n' >> \
    "$FIXTURE_ROOT/config/local/pi-agent.env.example"
expect_fail_with \
    'secret-like environment material' \
    'secret-like material is forbidden'

reset_fixture
printf '\nMachine path: /home/alice/models\n' >> \
    "$FIXTURE_ROOT/integrations/pi/README.md"
expect_fail_with \
    'absolute home path' \
    'absolute home paths are forbidden'

reset_fixture
mutate_json integrations/pi/runtime.lock.json '.pi.selected.version = "0.84.3"'
expect_fail_with \
    'selected Pi candidate drift' \
    'selected Pi version must be 0.84.2'

reset_fixture
mutate_json integrations/pi/runtime.lock.json '.pi.rejectedCandidates[0].version = "0.84.4"'
expect_fail_with \
    'rejected Pi candidate drift' \
    'first rejected Pi candidate must be 0.84.3'

reset_fixture
mutate_json integrations/pi/runtime.lock.json '.model.bytes = 1'
expect_fail_with \
    'model byte-size drift' \
    'model bytes must be 16464440224'

reset_fixture
mutate_json integrations/pi/runtime.lock.json '.model.sha256 = "bad"'
expect_fail_with \
    'model digest drift' \
    'model SHA-256 pin is invalid'

reset_fixture
mutate_json integrations/pi/runtime.lock.json '.model.apiKey = "opaque-credential"'
expect_fail_with \
    'credential-like JSON key' \
    'credential-like JSON keys are forbidden: integrations/pi/runtime.lock.json'

reset_fixture
mutate_json integrations/pi/runtime.lock.json \
    '.verification.tokenizer = "local" | .verification.tokenCount = 0'
expect_pass 'non-credential token metadata keys'

reset_fixture
mutate_json integrations/pi/runtime.lock.json '.model.privateKey = "opaque"'
expect_fail_with \
    'private-key JSON key' \
    'credential-like JSON keys are forbidden: integrations/pi/runtime.lock.json'

reset_fixture
mutate_json integrations/pi/runtime.lock.json '.model.note = "untracked metadata"'
expect_fail_with \
    'unknown model lock key' \
    'model lock keys must match the pinned artifact contract exactly'

reset_fixture
mutate_json integrations/pi/runtime.lock.json \
    '.model.license.source.revision = "0000000000000000000000000000000000000000"'
expect_fail_with \
    'model license provenance drift' \
    'model license provenance must match the pinned Hugging Face revision'

reset_fixture
mutate_json integrations/pi/runtime.lock.json '.llamaCpp.commit = "latest"'
expect_fail_with \
    'moving runtime pin' \
    'moving latest pins are forbidden'

reset_fixture
mutate_json integrations/pi/runtime.lock.json '.pi.selected.lifecycleScripts = ["postinstall"]'
expect_fail_with \
    'lifecycle script declaration' \
    'lifecycle scripts are forbidden'

reset_fixture
mutate_json integrations/pi/settings/local.json '.defaultProjectTrust = "always"'
expect_fail_with \
    'local trust drift' \
    'local project trust must be ask'

reset_fixture
mutate_json integrations/pi/settings/safe.json '.defaultProjectTrust = "ask"'
expect_fail_with \
    'safe trust drift' \
    'safe project trust must be never'

reset_fixture
mutate_json integrations/pi/settings/safe.json '.packages = ["unsafe-package"]'
expect_fail_with \
    'safe package surface' \
    'safe packages, extensions, themes, and skills must be empty'

reset_fixture
mutate_json integrations/pi/settings/local.json '.inventedProviderField = true'
expect_fail_with \
    'unknown Pi settings field' \
    'local settings contain unsupported upstream fields'

reset_fixture
sed -i \
    's/FLUXIBRI_LOCAL_CONTEXT_RESERVE=4096/FLUXIBRI_LOCAL_CONTEXT_RESERVE=8192/' \
    "$FIXTURE_ROOT/config/local/pi-agent.env.example"
expect_fail_with \
    '16K compaction reserve drift' \
    'stable context and compaction values must be 16384/4096/8192'

reset_fixture
sed -i \
    's/FLUXIBRI_LOCAL_LLAMA_HOST=127.0.0.1/FLUXIBRI_LOCAL_LLAMA_HOST=0.0.0.0/' \
    "$FIXTURE_ROOT/config/local/pi-agent.env.example"
expect_fail_with \
    'non-loopback host' \
    'llama endpoint must be exactly 127.0.0.1:8080'

reset_fixture
sed -i \
    's/FLUXIBRI_LOCAL_PARALLEL=1/FLUXIBRI_LOCAL_PARALLEL=2/' \
    "$FIXTURE_ROOT/config/local/pi-agent.env.example"
expect_fail_with \
    'parallel inference drift' \
    'parallel inference slots must be 1'

reset_fixture
sed -i \
    's/FLUXIBRI_LOCAL_V_CACHE=f16/FLUXIBRI_LOCAL_V_CACHE=q8_0/' \
    "$FIXTURE_ROOT/config/local/pi-agent.env.example"
expect_fail_with \
    'unsafe V-cache drift' \
    'V cache must remain f16'

reset_fixture
mutate_json config/local/pi-agent-profiles.json '.profiles.stable.threads = 11'
expect_fail_with \
    'stable profile drift from environment source' \
    'stable profile must match the environment defaults'

reset_fixture
mutate_json config/local/pi-agent-profiles.json '.unexpected = true'
expect_fail_with \
    'unknown profile document root key' \
    'profile document top-level keys must be exactly schemaVersion, defaultProfile, and profiles'

reset_fixture
mutate_json config/local/pi-agent-profiles.json '.profiles.extended.enabled = true'
expect_fail_with \
    'unverified extended profile enabled' \
    'extended profile must remain disabled pending load verification'

reset_fixture
sed -i \
    's#LLAMA_BASE_URL=http://127.0.0.1:8080#LLAMA_BASE_URL=http://127.0.0.1:8081#' \
    "$FIXTURE_ROOT/integrations/pi/README.md"
expect_fail_with \
    'documented launcher endpoint drift' \
    'launcher contract must export LLAMA_BASE_URL=http://127.0.0.1:8080'

unexpected_documented_endpoints=(
    'http://localhost:9090'
    'http://llama-router:9091'
    'http://[::1]:9092'
    'http://localhost:9093.'
)
for unexpected_endpoint in "${unexpected_documented_endpoints[@]}"; do
    reset_fixture
    printf '\nAdditional endpoint: %s\n' "$unexpected_endpoint" >> \
        "$FIXTURE_ROOT/integrations/pi/README.md"
    expect_fail_with \
        "unexpected documented endpoint $unexpected_endpoint" \
        'the only documented host and port must be 127.0.0.1:8080'
done

reset_fixture
printf '\nMaintenance window: 12:30\n' >> \
    "$FIXTURE_ROOT/integrations/pi/README.md"
expect_pass 'clock notation is not a documented endpoint'

printf 'PASS: local Pi asset tests\n'
