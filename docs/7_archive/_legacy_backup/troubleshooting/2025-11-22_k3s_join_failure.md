# K3s Worker Join Failure Analysis
**Date:** 2025-11-22
**Status:** Critical / Blocking
**Component:** K3s Cluster (Physical)

## Incident Description
The worker node (`matthias-ThinkPad-T14s-Gen-6`) is failing to join the master node (`raspiLlm8850`) after the master node underwent a `--cluster-reset`. The worker agent is stuck in a restart loop.

## Symptoms
1. **Service Restart Loop:** `systemd` keeps restarting `k3s-agent`.
2. **Log Errors:**
   - `failed to retrieve configuration from server: not authorized`
   - `failed to get CA certs: ... read: connection reset by peer`
   - `503 Service Unavailable` on local load balancer (`127.0.0.1:6444`).

## Root Cause Analysis
The master node was reset using `k3s server --cluster-reset`. This action:
1. Regenerated the Cluster CA certificates.
2. Reset the cluster state (Etcd).
3. Potentially changed the server token (or at least the CA part of the identity).

The worker node still retains:
1. Old CA certificates in `/var/lib/rancher/k3s/agent/`.
2. Old client certificates signed by the *previous* CA.
3. A configuration file (`k3s-agent.service.env`) which now appears to have the correct token, but the *certificates* are the blocker.

**Detailed Error Analysis:**
- `503 Service Unavailable` from `127.0.0.1:6444`: The agent's internal load balancer cannot connect to the upstream master.
- `connection reset by peer`: The master (`192.168.1.12`) is rejecting the TLS handshake because the agent is presenting a client certificate signed by the *old* (now invalid) CA.

## Resolution Plan
To resolve this "split-brain" identity crisis, the worker node must be completely scrubbed of the previous cluster's identity.

1. **Stop Service:** `systemctl stop k3s-agent`
2. **Deep Cleanup:**
   - The research confirms that deleting `/var/lib/rancher/k3s/agent/*.crt`, `*.key`, and `*.kubeconfig` is the minimum required.
   - However, to be absolutely safe and avoid any lingering state, we will perform a full cleanup of the data directory.
3. **Re-Join:**
   - Use the **full** token from the master (`K10...::server:...::server:...`).
   - Re-run the installation/join script.
