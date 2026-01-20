Purpose
-------
PoC: run containerized Android emulator as a Kubernetes service (adb exposed via ClusterIP). This directory contains a minimal StatefulSet, Service and a smoke test runner.

Design notes
------------
- Image: `budtmo/docker-android:emulator_11.0` (PoC). Replace with an organization-approved image for production.
- Node isolation: pods are scheduled onto nodes labelled `fluxibri.ai/android-emulator=true`.
- Security: pod runs privileged (required for /dev/kvm). Isolate nodes with taints in production.
- Readiness: uses `adb shell getprop sys.boot_completed`.

How to deploy (quick)
---------------------
# 1. Ensure nodes are labelled (the PoC automation does this)
kubectl label node <node> fluxibri.ai/android-emulator=true

# 2. Deploy
kubectl apply -f deploy/k3s/android-emulator/statefulset.yaml

# 3. Smoke test (local helper)
./scripts/ops/android-emulator-smoke.sh

Production TODOs
----------------
- Use Play Store system image if you need real Play Services.
- Add NetworkPolicy + RBAC for adb access.
- Add PVC snapshot/backup and image provenance checks.
- Integrate with Moon or Selenoid if you prefer a full browser-farm UI.
