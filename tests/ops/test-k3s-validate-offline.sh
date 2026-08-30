#!/usr/bin/env bash
set -euo pipefail

IFS=$'\n\t'

REPO_ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
TEST_TMP=$(mktemp -d)
trap 'rm -rf -- "$TEST_TMP"' EXIT

fail() {
    printf 'FAIL: %s\n' "$*" >&2
    exit 1
}

FIXTURE_ROOT="$TEST_TMP/repo"
FIXTURE_K3S="$FIXTURE_ROOT/deploy/k3s"
FAKE_BIN="$TEST_TMP/bin"
KUBECTL_LOG="$TEST_TMP/kubectl.log"

mkdir -p \
    "$FIXTURE_K3S/rendered" \
    "$FIXTURE_K3S/manifests" \
    "$FIXTURE_K3S/apps/optional" \
    "$FIXTURE_K3S/apps/immich" \
    "$FIXTURE_ROOT/scripts/checks" \
    "$FAKE_BIN"
cp "$REPO_ROOT/deploy/k3s/Makefile" "$FIXTURE_K3S/Makefile"
cp "$REPO_ROOT/scripts/checks/lint_k8s_manifests.py" \
    "$FIXTURE_ROOT/scripts/checks/lint_k8s_manifests.py"

cat > "$FIXTURE_K3S/rendered/kustomization.yaml" <<'YAML'
apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization
YAML

for skipped_target in apps apps/optional apps/immich; do
    cat > "$FIXTURE_K3S/$skipped_target/kustomization.yaml" <<'YAML'
apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization
YAML
done

cat > "$FIXTURE_K3S/manifests/good.yaml" <<'YAML'
apiVersion: v1
kind: ConfigMap
metadata:
  name: offline-validation-fixture
data:
  status: valid
YAML

cat > "$FIXTURE_K3S/manifests/invalid.yaml" <<'YAML'
apiVersion: v1
kind: ConfigMap
metadata:
  name: [invalid
YAML

cat > "$FIXTURE_K3S/manifests/placeholder.yaml" <<'YAML'
apiVersion: v1
kind: ConfigMap
metadata:
  name: placeholder
data:
  image: <IMAGE_NAME>
YAML

cat > "$FAKE_BIN/kubectl" <<'SCRIPT'
#!/usr/bin/env bash
set -euo pipefail

printf '%s\n' "$*" >> "${KUBECTL_LOG:?}"
case "${1-}" in
    kustomize)
        if [[ ${KUBECTL_FAIL_PATH:-} == "${2-}" ]]; then
            printf 'simulated kustomize render failure: %s\n' "${2-}" >&2
            exit 88
        fi
        exit 0
        ;;
    apply)
        printf 'kubectl apply must not run during offline validation\n' >&2
        exit 86
        ;;
    *)
        printf 'unexpected kubectl invocation: %s\n' "$*" >&2
        exit 87
        ;;
esac
SCRIPT
chmod 0755 "$FAKE_BIN/kubectl"

set +e
output=$(env \
    PATH="$FAKE_BIN:$PATH" \
    KUBECTL_LOG="$KUBECTL_LOG" \
    make -C "$FIXTURE_K3S" validate 2>&1)
status=$?
set -e

[[ $status -ne 0 ]] || {
    printf '%s\n' "$output" >&2
    fail 'validate accepted an invalid individual YAML manifest'
}

[[ -f $KUBECTL_LOG ]] || fail 'validate did not invoke kubectl kustomize'
grep -q '^kustomize ' "$KUBECTL_LOG" || {
    printf '%s\n' "$output" >&2
    fail 'validate did not preserve kubectl kustomize as stage 1'
}
if grep -qv '^kustomize ' "$KUBECTL_LOG"; then
    printf '%s\n' "$output" >&2
    cat "$KUBECTL_LOG" >&2
    fail 'validate invoked a kubectl command other than offline kustomize'
fi

[[ "$output" == *'  ✓ ./manifests/good.yaml'* ]] || {
    printf '%s\n' "$output" >&2
    fail 'valid individual YAML did not report success'
}
[[ "$output" == *'  ✗ ./manifests/invalid.yaml'* ]] || {
    printf '%s\n' "$output" >&2
    fail 'invalid individual YAML did not report failure'
}
[[ "$output" == *'  ⏩ skipping ./manifests/placeholder.yaml (contains placeholders)'* ]] || {
    printf '%s\n' "$output" >&2
    fail 'placeholder skip reporting changed'
}
for skipped_target in \
    '  ⏩ skipping kustomize ./apps (soft-deprecated all-app aggregate)' \
    '  ⏩ skipping kustomize ./apps/immich (requires Helm chart rendering; not offline)' \
    '  ⏩ skipping kustomize ./apps/optional (contains the Helm-backed Immich app)'; do
    [[ "$output" == *"$skipped_target"* ]] || {
        printf '%s\n' "$output" >&2
        fail "validate did not report its explicit offline skip: $skipped_target"
    }
done

set +e
absolute_valid_output=$(python3 "$REPO_ROOT/scripts/checks/lint_k8s_manifests.py" \
    --syntax-only "$FIXTURE_K3S/manifests/good.yaml" 2>&1)
absolute_valid_status=$?
absolute_invalid_output=$(python3 "$REPO_ROOT/scripts/checks/lint_k8s_manifests.py" \
    --syntax-only "$FIXTURE_K3S/manifests/invalid.yaml" 2>&1)
absolute_invalid_status=$?
set -e

[[ $absolute_valid_status -eq 0 ]] || {
    printf '%s\n' "$absolute_valid_output" >&2
    fail 'syntax-only rejected a valid absolute path outside the repository'
}
[[ $absolute_invalid_status -ne 0 ]] || {
    printf '%s\n' "$absolute_invalid_output" >&2
    fail 'syntax-only accepted invalid YAML at an absolute external path'
}
[[ "$absolute_invalid_output" == *'YAML parse error:'* ]] || {
    printf '%s\n' "$absolute_invalid_output" >&2
    fail 'syntax-only did not report a YAML parse diagnostic for an absolute external path'
}
[[ "$absolute_invalid_output" != *'Traceback'* ]] || {
    printf '%s\n' "$absolute_invalid_output" >&2
    fail 'syntax-only crashed instead of reporting an absolute external path error'
}

rm "$FIXTURE_K3S/manifests/invalid.yaml"

set +e
kustomize_failure_output=$(env \
    PATH="$FAKE_BIN:$PATH" \
    KUBECTL_LOG="$KUBECTL_LOG" \
    KUBECTL_FAIL_PATH='./rendered' \
    make -C "$FIXTURE_K3S" validate 2>&1)
kustomize_failure_status=$?
set -e

[[ $kustomize_failure_status -ne 0 ]] || {
    printf '%s\n' "$kustomize_failure_output" >&2
    fail 'validate accepted a failed kustomize render'
}
[[ "$kustomize_failure_output" == *'  ✗ (kustomize) ./rendered'* ]] || {
    printf '%s\n' "$kustomize_failure_output" >&2
    fail 'validate did not identify the failed kustomize render'
}

set +e
success_output=$(env \
    PATH="$FAKE_BIN:$PATH" \
    KUBECTL_LOG="$KUBECTL_LOG" \
    make -C "$FIXTURE_K3S" validate 2>&1)
success_status=$?
set -e

[[ $success_status -eq 0 ]] || {
    printf '%s\n' "$success_output" >&2
    fail "validate rejected a fully valid offline fixture: $success_status"
}

printf 'PASS: K3s validate fails closed for offline render and syntax errors\n'
