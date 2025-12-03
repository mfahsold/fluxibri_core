---
title: "Tekton CI/CD Pipeline Setup"
summary: "In-Cluster CI/CD mit Tekton Pipelines und Kaniko für Container-Builds"
updated: 2025-12-03
---

Dieses Guide beschreibt das Setup von Tekton Pipelines für in-cluster Container-Builds mit Kaniko.

## Übersicht

| Komponente       | Version                               | Zweck                        |
| ---------------- | ------------------------------------- | ---------------------------- |
| Tekton Pipelines | v0.65+                                | Task/Pipeline Orchestrierung |
| Kaniko           | gcr.io/kaniko-project/executor:latest | Rootless Container-Builds    |
| Git-Clone        | SSH Deploy Keys                       | Private Repository Zugriff   |

## Architektur

```text
┌─────────────────────────────────────────────────────────────┐
│                     K3s Cluster                              │
│  ┌─────────────┐    ┌──────────────┐    ┌───────────────┐  │
│  │   Tekton    │───▶│  clone-and-  │───▶│    Kaniko     │  │
│  │  TaskRun    │    │    build     │    │    Build      │  │
│  └─────────────┘    └──────────────┘    └───────────────┘  │
│         │                  │                    │           │
│         ▼                  ▼                    ▼           │
│  ┌─────────────┐    ┌──────────────┐    ┌───────────────┐  │
│  │ SSH Secret  │    │  EmptyDir    │    │   Registry    │  │
│  │ (Deploy Key)│    │   Volume     │    │ (Harbor/local)│  │
│  └─────────────┘    └──────────────┘    └───────────────┘  │
└─────────────────────────────────────────────────────────────┘
```

## Prerequisites

### 1. Tekton Pipelines installieren

```bash
# Tekton Pipelines installieren
kubectl apply --filename https://storage.googleapis.com/tekton-releases/pipeline/latest/release.yaml

# Verifizieren
kubectl get pods -n tekton-pipelines
```

### 2. Namespace mit korrekter PodSecurity Policy

Kaniko benötigt privilegierte Pods. Der Standard `restricted` Pod Security Standard blockiert dies:

```yaml
# deploy/k3s/tekton/namespace-and-resources.yaml
apiVersion: v1
kind: Namespace
metadata:
  name: tekton-builds
  labels:
    pod-security.kubernetes.io/enforce: baseline
    pod-security.kubernetes.io/warn: baseline
---
apiVersion: v1
kind: ServiceAccount
metadata:
  name: tekton-build-sa
  namespace: tekton-builds
```

```bash
kubectl apply -f deploy/k3s/tekton/namespace-and-resources.yaml
```

### 3. SSH Deploy Key für Private Repos

```bash
# Deploy Key generieren (ohne Passphrase!)
ssh-keygen -t ed25519 -C "tekton-deploy-key" -f /tmp/tekton-deploy-key -N ""

# Public Key in GitHub/GitLab als Deploy Key hinzufügen
cat /tmp/tekton-deploy-key.pub

# Secret in K8s erstellen
kubectl create secret generic git-ssh-credentials \
  --namespace=tekton-builds \
  --from-file=ssh-privatekey=/tmp/tekton-deploy-key \
  --from-file=known_hosts=<(ssh-keyscan github.com 2>/dev/null)

# Aufräumen
rm /tmp/tekton-deploy-key*
```

### 4. Registry Credentials (optional)

Für private Registries:

```bash
kubectl create secret docker-registry registry-credentials \
  --namespace=tekton-builds \
  --docker-server=harbor.example.com \
  --docker-username=robot\$tekton \
  --docker-password=<token>
```

## Combined Clone-and-Build Task

> **Wichtig**: EmptyDir-Volumes werden NICHT zwischen separaten Tasks geteilt!
> Deshalb verwenden wir einen kombinierten Task mit mehreren Steps.

```yaml
# deploy/k3s/tekton/tasks/clone-and-build.yaml
apiVersion: tekton.dev/v1
kind: Task
metadata:
  name: clone-and-build
  namespace: tekton-builds
spec:
  params:
    - name: repo-url
      type: string
      description: Git repository URL (SSH format)
    - name: revision
      type: string
      default: main
    - name: image
      type: string
      description: Target image name (e.g., registry/repo:tag)
    - name: dockerfile
      type: string
      default: Dockerfile
    - name: context
      type: string
      default: .
    - name: build-args
      type: array
      default: []
      description: Build arguments (--build-arg format)
  
  workspaces:
    - name: ssh-credentials
      description: SSH credentials for git clone

  steps:
    - name: git-clone
      image: alpine/git:latest
      script: |
        #!/bin/sh
        set -ex
        
        # SSH Setup
        mkdir -p ~/.ssh
        cp $(workspaces.ssh-credentials.path)/ssh-privatekey ~/.ssh/id_ed25519
        chmod 600 ~/.ssh/id_ed25519
        
        if [ -f "$(workspaces.ssh-credentials.path)/known_hosts" ]; then
          cp $(workspaces.ssh-credentials.path)/known_hosts ~/.ssh/known_hosts
        else
          ssh-keyscan github.com >> ~/.ssh/known_hosts 2>/dev/null
        fi
        
        # Clone
        git clone --depth 1 --branch $(params.revision) $(params.repo-url) /workspace/source
        
        echo "Cloned $(params.repo-url) at revision $(params.revision)"
        ls -la /workspace/source
      volumeMounts:
        - name: source
          mountPath: /workspace/source

    - name: kaniko-build
      image: gcr.io/kaniko-project/executor:latest
      args:
        - --dockerfile=/workspace/source/$(params.dockerfile)
        - --context=/workspace/source/$(params.context)
        - --destination=$(params.image)
        - --cache=true
        - --cache-ttl=168h
        - $(params.build-args[*])
      volumeMounts:
        - name: source
          mountPath: /workspace/source

  volumes:
    - name: source
      emptyDir: {}
```

```bash
kubectl apply -f deploy/k3s/tekton/tasks/clone-and-build.yaml
```

## TaskRun Beispiel

```yaml
# deploy/k3s/tekton/taskruns/example-taskrun.yaml
apiVersion: tekton.dev/v1
kind: TaskRun
metadata:
  generateName: build-myapp-
  namespace: tekton-builds
spec:
  taskRef:
    name: clone-and-build
  params:
    - name: repo-url
      value: "git@github.com:myorg/myapp.git"
    - name: revision
      value: "main"
    - name: image
      value: "harbor.example.com/myorg/myapp:latest"
    - name: dockerfile
      value: "Dockerfile"
    - name: build-args
      value:
        - "--build-arg=VERSION=1.0.0"
  workspaces:
    - name: ssh-credentials
      secret:
        secretName: git-ssh-credentials
```

```bash
# TaskRun starten
kubectl create -f deploy/k3s/tekton/taskruns/example-taskrun.yaml

# Logs verfolgen
kubectl logs -n tekton-builds -l tekton.dev/taskRun --tail=100 -f
```

## Multi-Arch Builds

### Problem

Kaniko baut für die Host-Architektur des Build-Pods. In gemischten Clustern (ARM64 + AMD64) kann das zu exec format errors führen.

### Lösung: NodeSelector

```yaml
apiVersion: tekton.dev/v1
kind: TaskRun
metadata:
  name: build-amd64
spec:
  podTemplate:
    nodeSelector:
      kubernetes.io/arch: amd64
  # ... rest der spec
```

### Architektur-spezifische Builds

| Ziel-Arch | NodeSelector                | Nodes                 |
| --------- | --------------------------- | --------------------- |
| amd64     | `kubernetes.io/arch: amd64` | codeai-fluxibriserver |
| arm64     | `kubernetes.io/arch: arm64` | pi5-*, jetson-*       |

## Troubleshooting

### PodSecurity Fehler

```text
Error: pods "build-xxx" is forbidden: violates PodSecurity "restricted:latest"
```

**Lösung**: Namespace mit `baseline` Policy verwenden (siehe Prerequisites).

### SSH Clone Fehler

```text
Permission denied (publickey)
```

**Prüfen**:

1. Deploy Key in GitHub/GitLab als "Deploy Key" (nicht SSH Key) hinzugefügt?
2. Secret korrekt erstellt? `kubectl get secret git-ssh-credentials -n tekton-builds -o yaml`
3. known_hosts vorhanden? `ssh-keyscan github.com`

### EmptyDir nicht geteilt

```text
fatal: not a git repository
```

**Ursache**: Separate Tasks teilen keine Volumes.
**Lösung**: Combined Task mit mehreren Steps verwenden.

### Image nicht gefunden nach Build

```text
ImagePullBackOff: manifest unknown
```

**Prüfen**:

1. Registry erreichbar? `curl -s https://registry/v2/_catalog`
2. Credentials korrekt? `kubectl get secret registry-credentials -o yaml`
3. Image-Tag stimmt? `--destination` Parameter prüfen

## Referenzen

- [Tekton Documentation](https://tekton.dev/docs/)
- [Kaniko GitHub](https://github.com/GoogleContainerTools/kaniko)
- [Kubernetes Pod Security Standards](https://kubernetes.io/docs/concepts/security/pod-security-standards/)

## Siehe auch

- [K3s GitOps Guide](K3s_GitOps_Guide.md) - Flux CD Integration
- [enable-amd-gpu-permissions](../enable-amd-gpu-permissions.md) - GPU Zugriff in Pods
