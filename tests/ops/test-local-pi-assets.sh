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
    integrations/pi/models.json
    integrations/pi/bin/fluxibri-local-llama
    integrations/pi/bin/pi-local
    integrations/pi/bin/pi-safe
    integrations/pi/settings/local.json
    integrations/pi/settings/safe.json
    infra/systemd/fluxibri-local-llama.service.in
    integrations/pi/APPEND_SYSTEM.md
    integrations/pi/README.md
    scripts/checks/check-local-pi-assets.sh
)

documentation_fixture_paths=(
    .env.example
    .github/copilot-instructions.md
    AGENTS.md
    ARCHITECTURE.md
    CHANGELOG.md
    CLAUDE.md
    DEVELOPER_QUICKSTART.md
    README.md
    deploy/compose/docker-compose.yml
    deploy/docker/embedding-server/Dockerfile
    deploy/k3s/CLUSTER_STATE.md
    deploy/k3s/llama-box/models/model-tier-selection.yaml
    infra/systemd/fluxibri-local-llama.service.in
    scripts/ops/README.md
    docs/1_tutorials/Enduser_Feature_Map.md
    docs/1_tutorials/UI_Feature_Guide.md
    docs/1_tutorials/quickstart_tldr.md
    docs/2_how-to/deploy/Open_WebUI_Deployment.md
    docs/2_how-to/deploy/CANONICAL_DEPLOYMENT.md
    docs/2_how-to/deploy/SERVICE_QUICKSTARTS.md
    docs/2_how-to/deployment/Phase_1_Execution_Plan.md
    docs/2_how-to/dev/DX_Quick_Reference.md
    docs/2_how-to/dev/Advanced_Build_Workflows.md
    docs/2_how-to/dev/Environment_Setup.md
    docs/2_how-to/dev/HYBRID_LAPTOP_WORKFLOW.md
    docs/2_how-to/dev/LLM_API_USAGE.md
    docs/2_how-to/dev/README.md
    docs/2_how-to/guides/SmokeTests.md
    docs/2_how-to/integrate/MCP_Gateway_Integration_Guide.md
    docs/2_how-to/ops/GitOps_Disaster_Recovery.md
    docs/2_how-to/ops/Configuration_Management.md
    docs/2_how-to/ops/PHASE3_HARDENING_RUNBOOK.md
    docs/2_how-to/ops/SERVICE_INTEGRATION_TROUBLESHOOTING.md
    docs/2_how-to/ops/PV_Energy_Integration_Rollout.md
    docs/2_how-to/ops/Zero_Trust_Networking_Guide.md
    docs/2_how-to/setup/Node_Baseline_Consistency.md
    docs/2_how-to/testing/MCP_Integration_Test_Guide.md
    docs/3_reference/K3S_HARDENING_GUIDE.md
    docs/3_reference/Commands.md
    docs/3_reference/LLM_Inference_Stack_Guide.md
    docs/3_reference/LLM_Performance_Tuning.md
    docs/3_reference/Local_Workstation_Inference.md
    docs/3_reference/Supported_Runtimes.md
    docs/4_explanation/Why_Local_First.md
    docs/4_explanation/Local_CI_Registry_Concept.md
    docs/4_explanation/architecture/ARCHITECTURE_CONCEPTUAL.md
    docs/5_development/Documentation_Sources.md
    docs/5_development/Project_Definition_of_Done.md
    docs/6_business/Product_Requirements_Document.md
    docs/superpowers/specs/2026-08-27-t14s-local-pi-design.md
    docs/index.md
    docs/cluster-deploy.md
    llms.txt
    mkdocs.yml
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
    }' "$REPO_ROOT/integrations/pi/models.json" >/dev/null || \
    fail 'local Pi model catalog must be the exact single-provider stable contract'

for launcher in \
    "$REPO_ROOT/integrations/pi/bin/fluxibri-local-llama" \
    "$REPO_ROOT/integrations/pi/bin/pi-local" \
    "$REPO_ROOT/integrations/pi/bin/pi-safe"; do
    [[ -x "$launcher" ]] || fail "launcher is not executable: ${launcher#"$REPO_ROOT"/}"
done

TEST_TMP=$(mktemp -d)
trap 'rm -rf -- "$TEST_TMP"' EXIT
FIXTURE_ROOT="$TEST_TMP/repository"

reset_fixture() {
    rm -rf -- "$FIXTURE_ROOT"
    mkdir -p \
        "$FIXTURE_ROOT/config/local" \
        "$FIXTURE_ROOT/integrations/pi/settings" \
        "$FIXTURE_ROOT/integrations/pi/bin" \
        "$FIXTURE_ROOT/infra/systemd"
    cp "$REPO_ROOT/config/local/pi-agent.env.example" \
        "$FIXTURE_ROOT/config/local/pi-agent.env.example"
    cp "$REPO_ROOT/config/local/pi-agent-profiles.json" \
        "$FIXTURE_ROOT/config/local/pi-agent-profiles.json"
    cp "$REPO_ROOT/integrations/pi/runtime.lock.json" \
        "$FIXTURE_ROOT/integrations/pi/runtime.lock.json"
    cp "$REPO_ROOT/integrations/pi/models.json" \
        "$FIXTURE_ROOT/integrations/pi/models.json"
    cp "$REPO_ROOT/integrations/pi/bin/fluxibri-local-llama" \
        "$FIXTURE_ROOT/integrations/pi/bin/fluxibri-local-llama"
    cp "$REPO_ROOT/integrations/pi/bin/pi-local" \
        "$FIXTURE_ROOT/integrations/pi/bin/pi-local"
    cp "$REPO_ROOT/integrations/pi/bin/pi-safe" \
        "$FIXTURE_ROOT/integrations/pi/bin/pi-safe"
    cp "$REPO_ROOT/integrations/pi/settings/local.json" \
        "$FIXTURE_ROOT/integrations/pi/settings/local.json"
    cp "$REPO_ROOT/integrations/pi/settings/safe.json" \
        "$FIXTURE_ROOT/integrations/pi/settings/safe.json"
    cp "$REPO_ROOT/infra/systemd/fluxibri-local-llama.service.in" \
        "$FIXTURE_ROOT/infra/systemd/fluxibri-local-llama.service.in"
    cp "$REPO_ROOT/integrations/pi/APPEND_SYSTEM.md" \
        "$FIXTURE_ROOT/integrations/pi/APPEND_SYSTEM.md"
    cp "$REPO_ROOT/integrations/pi/README.md" \
        "$FIXTURE_ROOT/integrations/pi/README.md"
}

reset_documentation_fixture() {
    local relative_path

    reset_fixture
    for relative_path in "${documentation_fixture_paths[@]}"; do
        mkdir -p "$FIXTURE_ROOT/$(dirname "$relative_path")"
        cp "$REPO_ROOT/$relative_path" "$FIXTURE_ROOT/$relative_path"
    done
}

run_checker() {
    "$CHECKER" --root "$FIXTURE_ROOT"
}

run_documentation_checker() {
    "$CHECKER" docs "$FIXTURE_ROOT"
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

expect_documentation_pass() {
    local label=$1
    local output
    local status

    set +e
    output=$(run_documentation_checker 2>&1)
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

expect_documentation_fail_with() {
    local label=$1
    local expected=$2
    local output
    local status

    set +e
    output=$(run_documentation_checker 2>&1)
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
printf '\nencoded=endpoint-safe\nparser_probe=${encoded:0:1}\n' >> \
    "$FIXTURE_ROOT/integrations/pi/bin/pi-local"
expect_pass 'Bash parameter slices are not endpoint declarations'

reset_fixture
printf '\nLISTEN_ENDPOINT=0.0.0.0:9090\n' >> \
    "$FIXTURE_ROOT/integrations/pi/bin/pi-local"
expect_fail_with \
    'non-loopback listener endpoint declaration' \
    'the only documented host and port must be 127.0.0.1:8080'

reset_fixture
expect_pass 'canonical assets'

reset_fixture
rm -f "$FIXTURE_ROOT/infra/systemd/fluxibri-local-llama.service.in"
expect_fail_with \
    'missing local Pi user-service template' \
    'required local Pi asset is missing: infra/systemd/fluxibri-local-llama.service.in'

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
mutate_json integrations/pi/models.json '.providers["llama.cpp"].apiKey = "secret"'
expect_fail_with \
    'non-literal local provider marker' \
    'local Pi catalog API key must be the literal value local'

reset_fixture
mutate_json integrations/pi/models.json '.providers["llama.cpp"].models[0].apiKey = "local"'
expect_fail_with \
    'credential marker at an untrusted path' \
    'credential-like JSON keys are forbidden: integrations/pi/models.json'

reset_fixture
mutate_json integrations/pi/models.json '.providers["llama.cpp"].headers = {"Authorization": "local"}'
expect_fail_with \
    'provider headers' \
    'credential-like JSON keys are forbidden: integrations/pi/models.json'

reset_fixture
mutate_json integrations/pi/runtime.lock.json '.pi.selected.authHeader = "local"'
expect_fail_with \
    'auth-header field outside the static catalog' \
    'credential-like JSON keys are forbidden: integrations/pi/runtime.lock.json'

reset_fixture
mutate_json integrations/pi/runtime.lock.json '.pi.selected.headers = {"Authorization": "local"}'
expect_fail_with \
    'headers field outside the static catalog' \
    'credential-like JSON keys are forbidden: integrations/pi/runtime.lock.json'

reset_fixture
mutate_json integrations/pi/models.json '.providers.other = .providers["llama.cpp"]'
expect_fail_with \
    'additional provider' \
    'local Pi model catalog must contain exactly one loopback provider'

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

reset_documentation_fixture
expect_documentation_pass 'canonical documentation and Compose contract'

reset_documentation_fixture
sed -i 's/the Task 5 user-service source integration are implemented/the Task 5 user-service source integration remain pending/' \
    "$FIXTURE_ROOT/llms.txt"
expect_documentation_fail_with \
    'stale Task 5 source checkpoint in llms map' \
    'llms.txt must record the implemented Task 5 user-service source integration'

reset_documentation_fixture
sed -i 's/user-service source integration are implemented/user-service source integration remain pending/' \
    "$FIXTURE_ROOT/docs/2_how-to/guides/SmokeTests.md"
expect_documentation_fail_with \
    'stale Task 5 source checkpoint in smoke guide' \
    'SmokeTests must distinguish implemented Task 5 source integration from pending host acceptance'

reset_documentation_fixture
sed -i 's/The verified committed local\/safe catalog pair is required before pi-local starts the service or Pi\./A catalog pair is useful before pi-local starts./' \
    "$FIXTURE_ROOT/docs/3_reference/Local_Workstation_Inference.md"
expect_documentation_fail_with \
    'missing committed catalog-pair gate disclosure' \
    'Local_Workstation_Inference must require the verified catalog pair before pi-local starts'

reset_documentation_fixture
sed -i 's/Rollback --apply removes only recorded Fluxibri-created enable links; full asset restoration remains deferred\./Rollback --apply restores all managed assets./' \
    "$FIXTURE_ROOT/docs/3_reference/Local_Workstation_Inference.md"
expect_documentation_fail_with \
    'overbroad rollback-apply claim' \
    'Local_Workstation_Inference must bound rollback --apply to recorded enable links'

reset_documentation_fixture
sed -i 's/Systemd\/runtime source integration: implemented/Systemd\/runtime source integration: pending/' \
    "$FIXTURE_ROOT/docs/3_reference/Local_Workstation_Inference.md"
expect_documentation_fail_with \
    'pending Task 5 source integration claim' \
    'Local_Workstation_Inference must record the implemented systemd/runtime source integration'

reset_documentation_fixture
sed -i 's/Host installation and runtime acceptance: pending/Host installation and runtime acceptance: implemented/' \
    "$FIXTURE_ROOT/docs/3_reference/Local_Workstation_Inference.md"
expect_documentation_fail_with \
    'premature host runtime acceptance claim' \
    'Local_Workstation_Inference must keep host installation and runtime acceptance pending'

reset_documentation_fixture
sed -i 's/Task 5 source integration/Task 5 host runtime acceptance/' \
    "$FIXTURE_ROOT/scripts/ops/README.md"
expect_documentation_fail_with \
    'missing Task 5 source boundary in operator README' \
    'scripts/ops README must describe the Task 5 source integration boundary'

reset_documentation_fixture
sed -i '/PI_CODING_AGENT_DIR=\$HOME\/\.pi\/agent/d' \
    "$FIXTURE_ROOT/integrations/pi/APPEND_SYSTEM.md"
expect_documentation_fail_with \
    'missing Pi agent-directory boundary' \
    'APPEND_SYSTEM must document the forced Pi agent directory'

reset_documentation_fixture
sed -i 's/Task 4 prüft diese Quelle; erst Task 5 veröffentlicht/Task 4 publishes this source directly/' \
    "$FIXTURE_ROOT/docs/superpowers/specs/2026-08-27-t14s-local-pi-design.md"
expect_documentation_fail_with \
    'stale source-only catalog design' \
    'approved local Pi design must preserve the Task 4 source and Task 5 pair boundary'

reset_documentation_fixture
sed -i 's/| `extended` |/| `extended-deferred-disabled` |/' \
    "$FIXTURE_ROOT/docs/3_reference/Local_Workstation_Inference.md"
expect_documentation_fail_with \
    'invented extended profile identifier' \
    'Local_Workstation_Inference must use the actual extended profile identifier'

reset_documentation_fixture
printf '\nCurrent 7-node cluster status.\n' >> "$FIXTURE_ROOT/README.md"
expect_documentation_fail_with \
    'static current node count' \
    'active documentation must delegate current node counts to CLUSTER_STATE.md'

reset_documentation_fixture
sed -i '0,/^make -C deploy\/k3s validate$/s//make -C deploy\/k3s reconcile-config/' \
    "$FIXTURE_ROOT/DEVELOPER_QUICKSTART.md"
expect_documentation_fail_with \
    'cluster command ordering' \
    'cluster workflow must inspect context, validate, diff, then explicitly reconcile'

reset_documentation_fixture
sed -i 's/reconcile-config.*mutating/reconcile-config is read-only/' \
    "$FIXTURE_ROOT/AGENTS.md"
expect_documentation_fail_with \
    'reconcile mutation classification' \
    'reconcile-config must be labelled as mutating'

reset_documentation_fixture
sed -i '0,/profiles: \["ui"\]/s//profiles: ["cognee"]/' \
    "$FIXTURE_ROOT/deploy/compose/docker-compose.yml"
expect_documentation_fail_with \
    'Open WebUI profile drift' \
    'Compose open-webui must belong to the ui profile'

reset_documentation_fixture
sed -i 's/ENABLE_RAG: "true"/ENABLE_RAG: "false"/' \
    "$FIXTURE_ROOT/deploy/compose/docker-compose.yml"
expect_documentation_fail_with \
    'built-in document RAG disabled' \
    'Compose ui must keep built-in document RAG on the embedding server'

reset_documentation_fixture
sed -i '/^    depends_on:/,/^    networks:/ { /^      embedding-server:/,+1d }' \
    "$FIXTURE_ROOT/deploy/compose/docker-compose.yml"
expect_documentation_fail_with \
    'built-in document RAG dependency missing' \
    'Compose ui must start the embedding server before Open WebUI'

reset_documentation_fixture
sed -i '/^      DEFAULT_SYSTEM_PROMPT: |/i\      MCP_SERVERS: '\''{"cognee":{"url":"http://cognee-mcp-user-proxy:8010/sse"}}'\''' \
    "$FIXTURE_ROOT/deploy/compose/docker-compose.yml"
expect_documentation_fail_with \
    'inactive Cognee tool registration' \
    'Compose ui must not register inactive Cognee or SearXNG tools'

reset_documentation_fixture
sed -i '/"content":/c\            "content": "Cognee ist optional. Web-Suche und persistente Memory sind immer verfügbar.",' \
    "$FIXTURE_ROOT/deploy/compose/docker-compose.yml"
expect_documentation_fail_with \
    'misleading local UI banner' \
    'Compose UI copy must mark web search and persistent memory unavailable in the local ui profile'

reset_documentation_fixture
sed -i 's/Sie ist nicht Teil des lokalen `ui`-Profils\. Nutze sie erst über die abgenommene Cluster-Integration\./Sie ist immer verfügbar./' \
    "$FIXTURE_ROOT/deploy/compose/docker-compose.yml"
sed -i 's/Sie ist nicht Teil des lokalen `ui`-Profils\. Ohne eine abgenommene Cluster-Integration behaupte ich keine chatübergreifende Erinnerung\./Sie ist immer verfügbar. Cognee ist optional./' \
    "$FIXTURE_ROOT/deploy/compose/docker-compose.yml"
expect_documentation_fail_with \
    'misleading local UI prompt' \
    'Compose UI copy must mark web search and persistent memory unavailable in the local ui profile'

reset_documentation_fixture
sed -i '0,/profiles: \["cognee"\]/s//profiles: ["ui"]/' \
    "$FIXTURE_ROOT/deploy/compose/docker-compose.yml"
expect_documentation_fail_with \
    'search backend exposed through ui' \
    'Compose cognee profile must render successfully'

reset_documentation_fixture
sed -i '/mcp-searxng:/,/profiles:/ s/profiles: \["cognee"\]/profiles: ["ui"]/' \
    "$FIXTURE_ROOT/deploy/compose/docker-compose.yml"
expect_documentation_fail_with \
    'search MCP missing from cognee profile' \
    'Compose ui profile must render successfully'

reset_documentation_fixture
sed -i 's/The local `cognee` profile retains backend services only; it does not register web search or persistent Cognee memory in Open WebUI\. Those end-user capabilities are accepted only through configured Cluster services\./The local `cognee` profile registers web search and persistent Cognee memory in Open WebUI./' \
    "$FIXTURE_ROOT/docs/2_how-to/deploy/Open_WebUI_Deployment.md"
expect_documentation_fail_with \
    'local Cognee UI integration claim' \
    'Open WebUI docs must mark the local Cognee profile as backend-only'

reset_documentation_fixture
sed -i 's/The local `cognee` profile does not register a memory tool in Open WebUI\./The local `cognee` profile registers persistent memory in Open WebUI./' \
    "$FIXTURE_ROOT/docs/1_tutorials/Enduser_Feature_Map.md"
expect_documentation_fail_with \
    'end-user map local Cognee claim' \
    'Enduser Feature Map must not advertise local Cognee UI tools'

reset_documentation_fixture
sed -i 's/it does not register `MCP_SERVERS`,/it registers `MCP_SERVERS`,/' \
    "$FIXTURE_ROOT/docs/2_how-to/testing/MCP_Integration_Test_Guide.md"
expect_documentation_fail_with \
    'MCP guide local registration claim' \
    'MCP integration guide must preserve the local UI boundary'

reset_documentation_fixture
sed -i 's/starts backend components only; it does not add user-facing/adds user-facing/' \
    "$FIXTURE_ROOT/docs/1_tutorials/UI_Feature_Guide.md"
expect_documentation_fail_with \
    'UI feature guide local Cognee claim' \
    'UI Feature Guide must not advertise local Cognee UI tools'

reset_documentation_fixture
sed -i 's/It intentionally does not register/It automatically registers/' \
    "$FIXTURE_ROOT/docs/4_explanation/architecture/ARCHITECTURE_CONCEPTUAL.md"
expect_documentation_fail_with \
    'conceptual architecture local MCP claim' \
    'Conceptual architecture must preserve the local UI tool boundary'

reset_documentation_fixture
sed -i 's/There is currently no supported, repository-owned PVC sync entrypoint\./A supported repository-owned PVC sync entrypoint is available./' \
    "$FIXTURE_ROOT/docs/2_how-to/deploy/CANONICAL_DEPLOYMENT.md"
expect_documentation_fail_with \
    'removed sync script presented as available' \
    'Canonical deployment docs must mark the missing PVC sync entrypoint as pending'

reset_documentation_fixture
sed -i 's#scripts/ops/push-registry-config\.sh#scripts/ops/push-registries.sh#' \
    "$FIXTURE_ROOT/docs/4_explanation/Local_CI_Registry_Concept.md"
expect_documentation_fail_with \
    'removed registry client entrypoint' \
    'registry architecture must name the implemented client configuration entrypoint'

reset_documentation_fixture
printf '\nAuth for Pushing: Only the CI pipeline/admins push.\n' >> \
    "$FIXTURE_ROOT/docs/4_explanation/Local_CI_Registry_Concept.md"
expect_documentation_fail_with \
    'unimplemented registry push authorization claim' \
    'registry architecture must not claim unimplemented push authorization'

reset_documentation_fixture
sed -i 's/go run \.\/cmd\/fluxibri deployment deploy <service> --build/go run .\/cmd\/fluxibri deployment deploy <service>/' \
    "$FIXTURE_ROOT/docs/2_how-to/dev/Advanced_Build_Workflows.md"
expect_documentation_fail_with \
    'default CLI apply presented as canonical' \
    'CLI documentation must not present the default deployment command as a canonical Cluster apply path: docs/2_how-to/dev/Advanced_Build_Workflows.md'

reset_documentation_fixture
printf '\nmake -C deploy/k3s deploy-core\n' >> \
    "$FIXTURE_ROOT/docs/3_reference/Commands.md"
expect_documentation_fail_with \
    'direct K3s deployment target presented as primary' \
    'command reference must not present a direct K3s deployment target as a primary path'

reset_documentation_fixture
printf '\n[stale deploy helper](../../../scripts/deploy.sh)\n' >> \
    "$FIXTURE_ROOT/docs/2_how-to/dev/Advanced_Build_Workflows.md"
expect_documentation_fail_with \
    'missing deployment script link' \
    'active documentation must not link to removed deployment helper scripts'

reset_documentation_fixture
printf '\nSEARXNG_QUERY_URL=http://searxng/search?q=<query>\n' >> \
    "$FIXTURE_ROOT/docs/2_how-to/ops/SERVICE_INTEGRATION_TROUBLESHOOTING.md"
expect_documentation_fail_with \
    'retired SearXNG environment activation' \
    'retired integration records must not revive removed SearXNG activation paths'

reset_documentation_fixture
sed -i 's/Historical \/ non-operational\./Current operational runbook./' \
    "$FIXTURE_ROOT/docs/2_how-to/ops/PHASE3_HARDENING_RUNBOOK.md"
expect_documentation_fail_with \
    'historical hardening record presented as active' \
    'retired integration record must be marked non-operational: docs/2_how-to/ops/PHASE3_HARDENING_RUNBOOK.md'

reset_documentation_fixture
printf '\n## Unreleased\n\n### Added\n\n- stale duplicate\n' >> \
    "$FIXTURE_ROOT/CHANGELOG.md"
expect_documentation_fail_with \
    'duplicate unreleased heading' \
    'CHANGELOG.md must have exactly one active Unreleased heading'

reset_documentation_fixture
printf '\n# NOTE: Qwen3 has tool-calling bugs with llama.cpp\n' >> \
    "$FIXTURE_ROOT/deploy/k3s/llama-box/models/model-tier-selection.yaml"
expect_documentation_fail_with \
    'broad Qwen3 tool-calling claim' \
    'cluster model documentation must scope the historical Qwen3 observation narrowly'

reset_documentation_fixture
printf '\nNetbird Mesh: Already deployed for internal node-to-node communication.\n' >> \
    "$FIXTURE_ROOT/docs/2_how-to/ops/Zero_Trust_Networking_Guide.md"
expect_documentation_fail_with \
    'active Netbird deployment claim' \
    'Zero Trust documentation must not claim Netbird is currently deployed'

reset_documentation_fixture
printf '\nmake reconcile-config\n' >> \
    "$FIXTURE_ROOT/docs/2_how-to/ops/Configuration_Management.md"
expect_documentation_fail_with \
    'root cluster make target' \
    'documentation must not advertise nonexistent root cluster Make targets'

printf 'PASS: local Pi asset tests\n'
