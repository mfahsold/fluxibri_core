#!/usr/bin/env bash
# Simple PoC smoke test for the android-emulator StatefulSet
# - waits for a pod ready
# - uses kubectl exec -> adb to verify boot and open a URL
# - exits non-zero on failure

set -euo pipefail
NS="android-emulator"
LABEL="app=android-emulator"
TIMEOUT=${1:-300}   # seconds
TARGET_URL=${2:-https://example.com}
CI_MODE=${CI:-false}

# ensure namespace exists (helpful for first-run)
if ! kubectl get ns "$NS" >/dev/null 2>&1; then
  echo "[smoke][info] namespace $NS not found — creating (temporary)"
  kubectl create namespace "$NS" || true
fi

echo "[smoke] waiting up to ${TIMEOUT}s for emulator pod to be ready in ns=${NS}..."
kubectl -n "$NS" wait --for=condition=ready pod -l "$LABEL" --timeout=${TIMEOUT}s
POD=$(kubectl -n "$NS" get pods -l "$LABEL" -o jsonpath='{.items[0].metadata.name}')
if [ -z "$POD" ]; then
  echo "[smoke][error] no emulator pod found" >&2
  exit 2
fi

echo "[smoke] found pod: $POD — checking adb availability"
# wait for adb binary + server to be usable inside pod (avoid race with supervisord)
end=$((SECONDS + 60))
ADB_OK=0
while [ $SECONDS -lt $end ]; do
  if kubectl -n "$NS" exec "$POD" -- sh -c 'command -v adb >/dev/null 2>&1' >/dev/null 2>&1; then
    # ensure adb responds
    if kubectl -n "$NS" exec "$POD" -- adb devices -l >/dev/null 2>&1; then
      ADB_OK=1
      break
    fi
  fi
  sleep 2
done
if [ $ADB_OK -ne 1 ]; then
  echo "[smoke][error] adb not available inside emulator pod (timed out)" >&2
  kubectl -n "$NS" logs "$POD" --tail=400 || true
  exit 3
fi
echo "[smoke] adb available inside pod"

# wait for device to report as online
echo "[smoke] waiting for device to report as online (adb)"
end=$((SECONDS + TIMEOUT))
while [ $SECONDS -lt $end ]; do
  DEVICES=$(kubectl -n "$NS" exec "$POD" -- adb devices -l || true)
  if echo "$DEVICES" | grep -E "device$" -q; then
    echo "[smoke] device appears online"
    break
  fi
  sleep 3
done

# verify Android boot completed
echo "[smoke] waiting for Android boot-complete property"
end=$((SECONDS + 120))
while [ $SECONDS -lt $end ]; do
  BOOTED=$(kubectl -n "$NS" exec "$POD" -- adb shell getprop sys.boot_completed || echo "0")
  if echo "$BOOTED" | grep -q 1; then
    echo "[smoke] android boot completed"
    break
  fi
  sleep 3
done

if ! echo "$BOOTED" | grep -q 1; then
  echo "[smoke][error] Android did not boot in time" >&2
  kubectl -n "$NS" logs "$POD" --tail=200 || true
  exit 4
fi

# Launch Chrome (best-effort)
echo "[smoke] launching Chrome to ${TARGET_URL}"
kubectl -n "$NS" exec "$POD" -- adb shell am start -a android.intent.action.VIEW -d "$TARGET_URL" com.android.chrome || true
sleep 4

# Check for a Chromium/Chrome process (best-effort)
echo "[smoke] checking for Chrome process"
if kubectl -n "$NS" exec "$POD" -- adb shell ps | grep -E "com.android.chrome|org.chromium" >/dev/null 2>&1; then
  echo "[smoke] Chrome appears running — smoke PASSED"
  exit 0
else
  echo "[smoke][warning] Chrome process not detected; attempting to dump current focus"
  kubectl -n "$NS" exec "$POD" -- adb shell dumpsys window windows | sed -n '1,200p' || true
  echo "[smoke][error] smoke failed — browser did not start or process not visible" >&2
  exit 6
fi
