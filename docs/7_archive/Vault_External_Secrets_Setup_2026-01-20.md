---
title: "Vault External Secrets Setup"
summary: "Install Vault in-cluster and wire External Secrets Operator via Kubernetes auth to serve application secrets."
updated: 2026-01-05
---

## Overview
This guide installs HashiCorp Vault inside the cluster, enables Kubernetes auth, and binds it to the External Secrets Operator (ESO) service account (`external-secrets-kube-api`). Secrets are stored under `secret/data/fluxibri/*` and synced into namespaces via ExternalSecret resources.

## Prerequisites
- kubeconfig with cluster-admin
- Helm installed
- External Secrets Operator deployed (namespace `external-secrets`)

## 1) Install Vault (single Raft server)
```bash
kubectl create namespace vault
helm repo add hashicorp https://helm.releases.hashicorp.com
helm repo update
helm upgrade --install vault hashicorp/vault -n vault \
  --set "server.ha.enabled=false" \
  --set "server.dataStorage.enabled=true" \
  --set "server.dataStorage.size=5Gi" \
  --set "injector.enabled=false" \
  --set "csi.enabled=false"
```

Wait for the pod:
```bash
kubectl -n vault rollout status statefulset/vault
```

## 2) Initialize and unseal
> Store unseal key and initial root token securely (do not commit to git).

```bash
kubectl -n vault exec -it vault-0 -- vault operator init -key-shares=1 -key-threshold=1
# capture Unseal Key 1 and Initial Root Token
kubectl -n vault exec -it vault-0 -- vault operator unseal <UNSEAL_KEY>
```

## 3) Enable Kubernetes auth
```bash
# use the initial root token from step 2
token=<ROOT_TOKEN>

kubectl -n vault exec -it vault-0 -- sh -c "\
  vault login $token && \
  vault auth enable kubernetes && \
  vault write auth/kubernetes/config \
    token_reviewer_jwt=\"$(cat /var/run/secrets/kubernetes.io/serviceaccount/token)\" \
    kubernetes_host=https://kubernetes.default.svc \
    kubernetes_ca_cert=@/var/run/secrets/kubernetes.io/serviceaccount/ca.crt
"
```

## 4) Create policy and role for ESO
Policy (allows secrets under `secret/data/fluxibri/*`):
```bash
cat <<'EOF' | kubectl -n vault exec -i vault-0 -- sh -c "vault login $token && vault policy write fluxibri-external-secrets -"
path "secret/data/fluxibri/*" {
  capabilities = ["create", "update", "read", "delete", "list"]
}
EOF
```

Role bound to ESO service account:
```bash
kubectl -n vault exec -it vault-0 -- sh -c "\
  vault login $token && \
  vault write auth/kubernetes/role/fluxibri-external-secrets \
    bound_service_account_names=external-secrets-kube-api \
    bound_service_account_namespaces=external-secrets \
    policies=fluxibri-external-secrets \
    ttl=24h"
```

## 5) Load application secrets (example: Qdrant)
```bash
kubectl -n vault exec -it vault-0 -- sh -c "\
  vault login $token && \
  vault kv put secret/fluxibri/qdrant \
    tlsCrt='...' \
    tlsKey='...' \
    caCrt='...' \
    apiKey='...'
"
```

## 6) Verify ESO sync
```bash
kubectl get externalsecret -A
kubectl get secret -n fluxibri-data qdrant-api-key
kubectl get secret -n fluxibri-data qdrant-tls
```
The ExternalSecrets should move to `Ready=True` once Vault is reachable and data exists.

## 7) Operational notes
- Rotate secrets by writing new values to Vault; ESO will refresh per `refreshInterval`.
- Backup unseal key and root token offline; consider enabling auto-unseal in production.
- Lock down Vault network access via NetworkPolicies if needed.
