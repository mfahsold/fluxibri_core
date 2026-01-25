---
# Shared RWX volume for model cache (NFS-backed)
apiVersion: v1
kind: PersistentVolume
metadata:
  name: ${PV_NAME}
  labels:
    app.kubernetes.io/name: shared-model-cache
spec:
  capacity:
    storage: ${CAPACITY}
  accessModes:
    - ReadWriteMany
  persistentVolumeReclaimPolicy: Retain
  nfs:
    server: ${NFS_SERVER}
    path: ${NFS_PATH}
  mountOptions:
    - nfsvers=${NFS_VERS}
    - hard
    - timeo=600
    - retrans=3
---
apiVersion: v1
kind: PersistentVolumeClaim
metadata:
  name: ${PVC_NAME}
  namespace: ${NAMESPACE}
  labels:
    app.kubernetes.io/name: shared-model-cache
spec:
  accessModes:
    - ReadWriteMany
  resources:
    requests:
      storage: ${CAPACITY}
  storageClassName: ""
  volumeName: ${PV_NAME}
