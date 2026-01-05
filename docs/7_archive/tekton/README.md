# Tekton CI/CD Pipeline Infrastructure

Automated multi-architecture build system for the Fluxibri K3s cluster.

## Architecture

```
Git Push → EventListener → Pipeline → TaskRuns → Registry
                                         │
                          ┌──────────────┴──────────────┐
                          │                              │
                     git-clone                      kaniko-build
                     (fetch code)                   (multi-arch)
                                                        │
                                              ┌─────────┴─────────┐
                                           ARM64               AMD64
```

## Components

| Component        | Purpose                                       |
| ---------------- | --------------------------------------------- |
| `git-clone`      | Tekton Hub task for cloning repositories      |
| `kaniko-build`   | Custom task for multi-arch builds             |
| `build-pipeline` | Generic pipeline combining git-clone + kaniko |
| `montage-ai-run` | PipelineRun for montage-ai project            |

## Quick Start

```bash
# Install Tekton (if not installed)
kubectl apply -f https://storage.googleapis.com/tekton-releases/pipeline/latest/release.yaml

# Apply all Tekton resources
kubectl apply -f deploy/k3s/tekton/

# Run a build
kubectl create -f deploy/k3s/tekton/pipelineruns/montage-ai-run.yaml

# Watch progress
kubectl get pipelineruns -n tekton-pipelines -w
```

## Registry Configuration

The cluster uses an insecure local registry at `192.168.1.16:30500`.
Kaniko is configured to push to this registry without TLS.

## Supported Architectures

- `linux/amd64` - x86_64 servers (codeai-fluxibriserver)
- `linux/arm64` - ARM servers (Raspberry Pi, Jetson)

## Files

```
tekton/
├── README.md
├── tasks/
│   └── kaniko-build.yaml      # Multi-arch Kaniko build task
├── pipelines/
│   └── build-pipeline.yaml    # Generic build pipeline
└── pipelineruns/
    └── montage-ai-run.yaml    # montage-ai specific run
```

## Troubleshooting

```bash
# Check pipeline status
kubectl get pipelineruns -n tekton-pipelines

# View logs
kubectl logs -n tekton-pipelines -l tekton.dev/pipelineRun=<name> --all-containers

# Describe failed run
kubectl describe pipelinerun <name> -n tekton-pipelines
```
