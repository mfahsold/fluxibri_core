#!/usr/bin/env bash
# Migrate montage-* PVCs to RWX (nfs-client) by creating new RWX PVCs and rsyncing data.
# DRY-RUN by default. Use --apply to perform actions.

set -euo pipefail
NAMESPACE=${1:-montage-ai}
APPLY=${2:-"false"}
PVCs=(montage-assets montage-cache montage-input montage-music montage-output)
NEW_SUFFIX="-rwx"
DRY_RUN=true
if [ "$APPLY" = "--apply" ] || [ "$APPLY" = "true" ]; then
  DRY_RUN=false
fi

echo "[migrate] namespace=$NAMESPACE dry-run=$DRY_RUN"
for pvc in "${PVCs[@]}"; do
  echo "\n== PVC: $pvc =="
  if ! kubectl -n "$NAMESPACE" get pvc "$pvc" >/dev/null 2>&1; then
    echo "  - PVC $pvc not found; skipping"
    continue
  fi
  newpvc="$pvc${NEW_SUFFIX}"
  echo "  - New PVC: $newpvc (storageClass: nfs-client, accessModes: RWX)"
  cat <<'EOF'
  apiVersion: v1
  kind: PersistentVolumeClaim
  metadata:
    name: PLACEHOLDER
    namespace: PLACEHOLDER_NS
  spec:
    accessModes:
      - ReadWriteMany
    storageClassName: nfs-client
    resources:
      requests:
        storage: 50Gi
EOF
  if [ "$DRY_RUN" = "true" ]; then
    echo "  - DRY-RUN: not creating or copying"
    continue
  fi
  # create new PVC
  kubectl -n "$NAMESPACE" apply -f - <<EOF
apiVersion: v1
kind: PersistentVolumeClaim
metadata:
  name: $newpvc
  namespace: $NAMESPACE
spec:
  accessModes:
    - ReadWriteMany
  storageClassName: nfs-client
  resources:
    requests:
      storage: 50Gi
EOF
  # create a temporary pod that mounts both PVCs and rsyncs
  cat > /tmp/migrate-pod.yaml <<EOF
apiVersion: v1
kind: Pod
metadata:
  name: migrate-${pvc}
  namespace: $NAMESPACE
spec:
  restartPolicy: Never
  containers:
  - name: rsync
    image: alpine:3.18
    command: ["/bin/sh","-c","apk add --no-cache rsync && rsync -a /src/ /dst/"]
    resources:
      requests:
        cpu: "50m"
        memory: "64Mi"
      limits:
        cpu: "250m"
        memory: "256Mi"
    volumeMounts:
    - name: src
      mountPath: /src
    - name: dst
      mountPath: /dst
  volumes:
  - name: src
    persistentVolumeClaim:
      claimName: $pvc
  - name: dst
    persistentVolumeClaim:
      claimName: $newpvc
EOF
  # create the migration pod (respect namespace ResourceQuota by adding requests/limits)
  kubectl -n "$NAMESPACE" apply -f /tmp/migrate-pod.yaml
  kubectl -n "$NAMESPACE" wait --for=condition=Ready pod/migrate-${pvc} --timeout=2m || true
  # Prefer a tar-based copy (no external package required). Fall back to rsync if available.
  if kubectl -n "$NAMESPACE" exec migrate-${pvc} -- sh -c 'command -v rsync >/dev/null 2>&1' >/dev/null 2>&1; then
    kubectl -n "$NAMESPACE" exec migrate-${pvc} -- sh -c 'rsync -a /src/ /dst/' || {
      echo "rsync failed, dumping logs"; kubectl -n "$NAMESPACE" logs migrate-${pvc} || true; kubectl -n "$NAMESPACE" delete pod migrate-${pvc} --wait=true || true; exit 1; }
  else
    kubectl -n "$NAMESPACE" exec migrate-${pvc} -- sh -c 'tar -C /src -cf - . | tar -C /dst -xf -' || {
      echo "tar copy failed, dumping logs"; kubectl -n "$NAMESPACE" logs migrate-${pvc} || true; kubectl -n "$NAMESPACE" delete pod migrate-${pvc} --wait=true || true; exit 1; }
  fi
  kubectl -n "$NAMESPACE" delete pod/migrate-${pvc} --wait=true || true
  echo "  - Data copied to $newpvc. Next: patch Deployment/StatefulSet to use $newpvc and validate before deleting old PVC"
  echo "  - To finalize: kubectl -n $NAMESPACE patch deployment montage-ai-web --type='json' -p='[...replace volume name...]'"
done

echo "\n[migrate] Done. (dry-run=$DRY_RUN)"

echo "Notes:"
echo "- This script creates RWX PVCs and copies data; final cutover requires patching workloads to reference the new PVCs and validation before removing old PVCs."
echo "- For CI/staging, prefer creating overlay (deploy/k3s/overlays/staging) and redeploying workloads to pick up new PVCs." 
