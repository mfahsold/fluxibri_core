#!/usr/bin/env bash
set -euo pipefail

IFS=$'\n\t'

REPO_ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
CHECKER="$REPO_ROOT/scripts/checks/check-local-runtime-consolidation.sh"
INVENTORY="$REPO_ROOT/docs/3_reference/Local_Runtime_Consolidation_Inventory.md"

fail() {
    printf 'FAIL: %s\n' "$*" >&2
    exit 1
}

[[ -x "$CHECKER" ]] || fail "production checker is missing or not executable: $CHECKER"
[[ -f "$INVENTORY" ]] || fail "missing production inventory: $INVENTORY"

TEST_TMP=$(mktemp -d)
trap 'rm -rf -- "$TEST_TMP"' EXIT
FIXTURE_ROOT="$TEST_TMP/repository"

reset_fixture() {
    rm -rf -- "$FIXTURE_ROOT"
    mkdir -p \
        "$FIXTURE_ROOT/deploy/compose" \
        "$FIXTURE_ROOT/docs/3_reference"
    cp -a "$REPO_ROOT/deploy/compose/." "$FIXTURE_ROOT/deploy/compose/"
    cp "$INVENTORY" \
        "$FIXTURE_ROOT/docs/3_reference/Local_Runtime_Consolidation_Inventory.md"

    sed -i \
        's/${LLAMA_BOX_PORT:-8080}:8080/127.0.0.1:18080:8080/' \
        "$FIXTURE_ROOT/deploy/compose/docker-compose.yml"
    sed -i \
        '/^  n8n-data:$/,+1d' \
        "$FIXTURE_ROOT/deploy/compose/docker-compose.yml"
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
    [[ "$output" == *'PASS: local runtime consolidation contract satisfied'* ]] || {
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

reset_fixture
expect_pass 'desired fixture'

reset_fixture
cat > "$FIXTURE_ROOT/deploy/compose/docker-compose.extra.yaml" <<'YAML'
services:
  n8n-extra:
    image: example.invalid/n8n:test
    volumes:
      - n8n-data:/data
volumes:
  n8n-data:
YAML
expect_fail_with \
    'n8n volume from an additional Compose manifest' \
    'PENDING: resolved Compose contains n8n-data'

reset_fixture
cat > "$FIXTURE_ROOT/deploy/compose/docker-compose.declaration.yaml" <<'YAML'
volumes:
  n8n-data:
YAML
expect_fail_with \
    'unused n8n declaration in an additional Compose manifest' \
    'PENDING: deploy/compose/docker-compose.declaration.yaml declares n8n-data'

reset_fixture
sed -i \
    's#127.0.0.1:18080:8080#127.0.0.1:${LEGACY_LLAMA_BOX_PORT:-18080}:8080#' \
    "$FIXTURE_ROOT/deploy/compose/docker-compose.yml"
printf 'LEGACY_LLAMA_BOX_PORT=18081\n' > "$FIXTURE_ROOT/.env"
set +e
ambient_output=$(LEGACY_LLAMA_BOX_PORT=18082 \
    "$CHECKER" --root "$FIXTURE_ROOT" 2>&1)
ambient_status=$?
set -e
if [[ $ambient_status -ne 0 ]]; then
    printf '%s\n' "$ambient_output" >&2
    fail "ambient Compose variables changed deterministic resolution"
fi
[[ "$ambient_output" == *'PASS: local runtime consolidation contract satisfied'* ]] || {
    printf '%s\n' "$ambient_output" >&2
    fail 'ambient Compose isolation: missing deterministic PASS diagnostic'
}

reset_fixture
FAKE_DOCKER_BIN="$TEST_TMP/fake-docker-bin"
FAKE_DOCKER_OBSERVATION="$TEST_TMP/fake-docker-observation"
DETERMINISTIC_COMPOSE_PATH='/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin'
REAL_DOCKER=$(command -v docker)
mkdir -p "$FAKE_DOCKER_BIN" "$TEST_TMP/caller-home"
cat > "$FAKE_DOCKER_BIN/docker" <<EOF
#!/usr/bin/env bash
set -euo pipefail

EXPECTED_PATH='$DETERMINISTIC_COMPOSE_PATH'
if [[ \${HOME-} != '/nonexistent' ]]; then
    printf 'unexpected HOME=%q\n' "\${HOME-}" > '$FAKE_DOCKER_OBSERVATION'
    exit 86
fi
if [[ \${PATH-} != "\$EXPECTED_PATH" ]]; then
    printf 'unexpected PATH=%q\n' "\${PATH-}" > '$FAKE_DOCKER_OBSERVATION'
    exit 87
fi
if [[ -n \${LOCAL_RUNTIME_AMBIENT_SENTINEL+x} ]]; then
    printf 'ambient sentinel leaked\n' > '$FAKE_DOCKER_OBSERVATION'
    exit 88
fi
printf 'deterministic environment\n' > '$FAKE_DOCKER_OBSERVATION'
exec '$REAL_DOCKER' "\$@"
EOF
chmod 0755 "$FAKE_DOCKER_BIN/docker"
set +e
deterministic_env_output=$(HOME="$TEST_TMP/caller-home" \
    PATH="$FAKE_DOCKER_BIN:$PATH" \
    LOCAL_RUNTIME_AMBIENT_SENTINEL='must-not-leak' \
    "$CHECKER" --root "$FIXTURE_ROOT" 2>&1)
deterministic_env_status=$?
set -e
if [[ $deterministic_env_status -ne 0 ]]; then
    printf '%s\n' "$deterministic_env_output" >&2
    if [[ -f "$FAKE_DOCKER_OBSERVATION" ]]; then
        printf 'fake docker: ' >&2
        cat "$FAKE_DOCKER_OBSERVATION" >&2
    fi
    fail "deterministic Compose subprocess environment: expected exit 0, got $deterministic_env_status"
fi
[[ -f "$FAKE_DOCKER_OBSERVATION" ]] || \
    fail 'deterministic Compose subprocess environment: fake docker was not invoked'
IFS= read -r fake_docker_observation < "$FAKE_DOCKER_OBSERVATION"
[[ "$fake_docker_observation" == 'deterministic environment' ]] || \
    fail "deterministic Compose subprocess environment: $fake_docker_observation"

reset_fixture
printf '\nx-test-entrypoint: ./entrypoint-openwebui.sh\n' >> \
    "$FIXTURE_ROOT/deploy/compose/docker-compose.yml"
expect_fail_with \
    'legacy Open WebUI entrypoint reference' \
    'PENDING: deploy/compose/entrypoint-openwebui.sh is referenced by a Compose manifest'

reset_fixture
cat > "$FIXTURE_ROOT/deploy/compose/docker-compose.override.yaml" <<'YAML'
services:
  legacy-open-webui:
    image: example.invalid/open-webui:test
    entrypoint: ./entrypoint-openwebui.sh
YAML
expect_fail_with \
    'legacy entrypoint reference in a second Compose manifest' \
    'PENDING: deploy/compose/entrypoint-openwebui.sh is referenced by a Compose manifest'

reset_fixture
printf '\nx-test-init: ./init-models.py\n' >> \
    "$FIXTURE_ROOT/deploy/compose/docker-compose.yml"
expect_fail_with \
    'legacy model initializer reference' \
    'PENDING: deploy/compose/init-models.py is referenced by a Compose manifest'

reset_fixture
sed -i '/^volumes:$/a\  n8n-data:\n    driver: local' \
    "$FIXTURE_ROOT/deploy/compose/docker-compose.yml"
expect_fail_with \
    'unused n8n volume declaration' \
    'PENDING: deploy/compose/docker-compose.yml declares n8n-data'

reset_fixture
sed -i 's/127.0.0.1:18080:8080/127.0.0.1:18081:8080/' \
    "$FIXTURE_ROOT/deploy/compose/docker-compose.yml"
expect_fail_with \
    'llama-box loopback binding' \
    'PENDING: llama-box host binding must be exactly 127.0.0.1:18080:8080'

reset_fixture
sed -i 's/replacement: native-workstation/replacement: missing/' \
    "$FIXTURE_ROOT/docs/3_reference/Local_Runtime_Consolidation_Inventory.md"
expect_fail_with \
    'native workstation replacement decision' \
    'PENDING: inventory missing replacement: native-workstation'

reset_fixture
sed -i 's/cluster-action: none/cluster-action: pending/' \
    "$FIXTURE_ROOT/docs/3_reference/Local_Runtime_Consolidation_Inventory.md"
expect_fail_with \
    'cluster isolation decision' \
    'PENDING: inventory missing cluster-action: none'

printf 'PASS: local runtime consolidation tests\n'
