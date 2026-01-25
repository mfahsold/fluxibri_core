# IaC Robustness & Agnosticism Improvements (2026-01-20)

## 1. Hardware & Distro Agnostic Node Baseline

- Refactored `deploy/k3s/iac/node-baseline-daemonset.yaml` to be fully adaptive.
- **Package Management:** Added support for `apt` (Debian/Ubuntu), `dnf` (Fedora/RHEL), and `pacman` (Arch).
- **Hardware Detection:**
  - **Raspberry Pi:** Optimizes CPU governor to `performance`.
  - **NVIDIA GPU:** Automatically enables persistence mode via `nvidia-smi`.
  - **AMD GPU:** Added ROCm detection logic.
- **Idempotency:** Uses a marker file `/etc/fluxibri-baseline-applied` and non-destructive checks.

## 2. Configuration Reconciliation (Single Source of Truth)

- Added `make reconcile-config` to `deploy/k3s/Makefile`.
- **DRY Enforcement:** This target automatically updates hardcoded IPs and ports in:
  - `templates/containerd/registries-nodeport-30501.yaml` (Registry Host/Port)
  - `core/storage/nfs-client-provisioner.yaml` (NFS Server IP)
  - `core/storage/kustomization.yaml` (NFS Server IP)
- This ensures that changing `config-global.yaml` propagates to all brittle manifests.

## 3. Robust Infrastructure Monitoring

- Verified `host-baseline` DS for CNI and pause-binary linking reliability.
- Improved `cleanup-cronjob` logic for safe failed pod and stale resource removal.

## 4. Summary of Philosophy

- **Agnostic:** Does not assume specific node distributions or IP addresses.
