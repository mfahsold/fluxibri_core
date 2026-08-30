---
title: "Application Troubleshooting Guide"
summary: "Diagnosing and fixing common application deployment issues on Fluxibri"
updated: 2026-08-30
---

# Application Troubleshooting Guide

This guide helps diagnose and fix common issues when deploying applications on the Fluxibri cluster.

## Quick Diagnosis Flowchart

```
Pod not running?
  ├─ Status "Pending"? → Check: Resources, Node affinity
  ├─ Status "ImagePullBackOff"? → Check: Image availability, Registry
  ├─ Status "CrashLoopBackOff"? → Check: Application logs, Configuration
  ├─ Status "OOMKilled"? → Check: Memory limits, Application leak
  └─ Status "Evicted"? → Check: Node resources, Disk space
```

## Pod Status Issues

### 1. Pod Stuck in "Pending"

Pod is waiting to be scheduled on a node.

**Diagnose:**
```bash
kubectl describe pod <pod-name> -n <namespace>
# Look for "Events" section at the bottom
```

**Common causes:**

The scheduler messages below are synthetic examples. Their `0/7` counts illustrate message structure only and must not be read as current topology; use `deploy/k3s/CLUSTER_STATE.md` and `kubectl get nodes` for current state.

#### Insufficient CPU/Memory
```
Events:
  Type     Reason            Message
  ----     ------            -------
  Warning  FailedScheduling  0/7 nodes are available: 2 Insufficient cpu, 5 Insufficient memory
```

**Fix:**
```bash
# Option 1: Reduce pod requests
kubectl set resources deployment/<name> -n <namespace> \
  --requests=cpu=100m,memory=256Mi

# Option 2: Add more nodes (contact cluster admin)

# Option 3: Check if nodes have taints
kubectl describe nodes | grep Taints
```

#### ResourceQuota Exceeded
```
Events:
  Message: Failed to create pod: Pod "app-xyz" is forbidden: exceeded quota
```

**Fix:**
```bash
# Check quota usage
kubectl describe resourcequota -n <namespace>

# See what's consuming resources
kubectl top pods -n <namespace>

# Options:
# 1. Delete unused pods
kubectl delete pod <pod-name> -n <namespace>

# 2. Increase quota (contact cluster admin)
kubectl edit resourcequota <quota-name> -n <namespace>
```

#### Node Not Ready or Has Taints
```
Events:
  Message: 0/7 nodes are available: 7 node(s) had taints that the pod didn't tolerate
```

**Check node status:**
```bash
kubectl get nodes
kubectl describe node <node-name> | grep Taints

# Add toleration to pod if node is intentionally tainted
# (e.g., GPU nodes, high-memory nodes)
```

### 2. ImagePullBackOff or ErrImagePull

Kubernetes cannot pull the container image.

**Diagnose:**
```bash
kubectl describe pod <pod-name> -n <namespace>
# Look for "Failed to pull image" in Events
```

**Common causes:**

#### Image Doesn't Exist
```
Failed to pull image "my-app:latest":
  rpc error: code = Unknown desc = Error response from daemon: manifest not found
```

**Fix:**
```bash
# 1. Verify image exists in registry
kubectl get pods -n registry -l app=registry
REGISTRY_IP=$(kubectl get svc -n registry registry -o jsonpath='{.spec.clusterIP}')
curl http://${REGISTRY_IP}:5000/v2/_catalog | jq '.repositories'

# 2. Check image tag
# Ensure tag exists:
curl http://${REGISTRY_IP}:5000/v2/my-app/tags/list | jq

# 3. Rebuild and push image
make build-my-app
make push-registry

# 4. Update pod image
kubectl set image deployment/my-app \
  my-app=registry.registry.svc.cluster.local:5000/my-app:latest \
  -n <namespace>
```

#### Image Registry Unreachable
```
Failed to pull image: dial tcp: i/o timeout
```

**Check registry health:**
```bash
# Is registry pod running?
kubectl get pods -n registry -l app=registry

# Can you reach it?
kubectl run -it --rm debug --image=nicolaka/netshoot -- \
  curl http://registry.registry.svc.cluster.local:5000/v2/_catalog

# Check registry logs
kubectl logs -n registry -l app=registry --tail=50
```

#### ImagePullSecrets Missing
```
Failed to pull image: no credentials provided
```

**Fix (if using private registry):**
```bash
# Create docker-registry secret
kubectl create secret docker-registry regcred \
  --docker-server=<registry-url> \
  --docker-username=<user> \
  --docker-password=<password> \
  -n <namespace>

# Reference in pod spec
spec:
  imagePullSecrets:
  - name: regcred
  containers:
  - image: <private-registry-image>
```

### 3. CrashLoopBackOff

Pod starts but immediately exits/crashes.

**Diagnose:**
```bash
# See what's happening
kubectl logs <pod-name> -n <namespace>

# See previous crash logs
kubectl logs <pod-name> -n <namespace> --previous

# Get detailed status
kubectl describe pod <pod-name> -n <namespace> | grep -A 20 "State:"

# Watch restart loops
kubectl get pods -n <namespace> --watch
```

**Common causes:**

#### Application Error on Startup
**Logs show: Application error, panic, assertion failed**

**Fix:**
```bash
# 1. Check application logs for error
kubectl logs <pod-name> -n <namespace> | tail -50

# 2. Common app issues:
#    - Missing configuration file
#    - Port already in use
#    - Database connection failed
#    - Missing environment variable

# 3. Verify pod configuration
kubectl get deployment <name> -n <namespace> -o yaml | grep -A 20 env:

# 4. Check mounts
kubectl get pod <pod-name> -n <namespace> -o yaml | grep -A 10 volumeMounts:

# 5. Test locally if possible
docker run --rm my-app:latest <command>
```

#### Readiness/Liveness Probe Failing
**Logs show: `Readiness probe failed`, `Liveness probe failed`**

```bash
# Check probe configuration
kubectl get pod <pod-name> -n <namespace> -o yaml | grep -A 10 readinessProbe:

# View recent probe failures
kubectl describe pod <pod-name> -n <namespace> | grep -A 5 "Last Probe"
```

**Fix:**
```bash
# Option 1: Disable probe temporarily to debug
kubectl set probe deployment/<name> -n <namespace> \
  --liveness --initial-delay-seconds=60

# Option 2: Adjust probe timing
kubectl set probe deployment/<name> -n <namespace> \
  --liveness --success-threshold=1 --failure-threshold=5

# Option 3: Check if endpoint actually works
kubectl port-forward pod/<pod-name> 8080:8080 -n <namespace>
curl http://localhost:8080/health
```

#### Out of Memory (OOMKilled)
**Status shows: `OOMKilled` or `Reason: OOMKilled`**

```bash
# Check memory usage
kubectl top pod <pod-name> -n <namespace> --containers

# Check memory limit
kubectl get pod <pod-name> -n <namespace> -o yaml | grep memory:
```

**Fix:**
```bash
# Increase memory limit
kubectl set resources deployment/<name> -n <namespace> \
  --limits=memory=1Gi

# Or check for memory leak in application
# Monitor over time:
for i in {1..10}; do
  kubectl top pod <pod-name> -n <namespace> --containers
  sleep 10
done
```

## Service Connectivity Issues

### Pod Can't Reach Other Service

**Diagnose:**
```bash
# Get into pod and test connectivity
kubectl exec -it <pod-name> -n <namespace> -- /bin/sh

# Inside pod, test DNS
nslookup other-service
nslookup other-service.other-namespace

# Test connectivity
curl http://other-service:8080
curl http://other-service.other-namespace:8080
```

**Common causes:**

#### Service Not Found (DNS Issue)
```
nslookup: can't resolve 'other-service': No address associated with hostname
```

**Fix:**
```bash
# 1. Check if service exists
kubectl get svc -n other-namespace other-service

# 2. Check DNS is working
kubectl get pods -n kube-system | grep coredns
kubectl logs -n kube-system -l k8s-app=kube-dns

# 3. Verify namespace exists
kubectl get namespace other-namespace

# 4. Try using FQDN
curl http://other-service.other-namespace.svc.cluster.local:8080
```

#### Network Policy Blocking
```
Connection refused or timeout
```

**Check NetworkPolicies:**
```bash
# List all policies affecting your pod
kubectl get networkpolicies -n <namespace>

# Check what your pod is allowed to do
kubectl describe networkpolicy <policy-name> -n <namespace>

# Test if policy is the issue:
# 1. Temporarily disable egress deny
# 2. Try connection again
# 3. If it works, adjust policy
```

**Fix:**
```yaml
# Allow outbound connection
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: allow-external-api
  namespace: my-project
spec:
  podSelector: {}
  policyTypes:
  - Egress
  egress:
  - to:
    - namespaceSelector: {}
    ports:
    - protocol: TCP
      port: 8080
```

#### Service Doesn't Have Endpoints
```bash
kubectl get svc other-service -n other-namespace
# Shows "ENDPOINTS: <none>"
```

**Fix:**
```bash
# Check if backing pods exist
kubectl get pods -n other-namespace

# Check if pods have matching labels for service selector
kubectl get svc other-service -n other-namespace -o yaml | grep selector: -A 3

# Check pod labels
kubectl get pods -n other-namespace --show-labels
```

## Storage Issues

### PersistentVolumeClaim Not Binding

**Diagnose:**
```bash
kubectl describe pvc <pvc-name> -n <namespace>
# Look for "Events" section
```

**Common causes:**

#### StorageClass Doesn't Exist
```
Events:
  waiting for a volume to be created, either by external provisioner
```

**Fix:**
```bash
# Check available storage classes
kubectl get storageclass

# Specify correct StorageClass
kubectl patch pvc <pvc-name> -n <namespace> \
  -p '{"spec":{"storageClassName":"local-path"}}'
```

#### Pod Waiting for PVC to Bind
```bash
# Check PVC status
kubectl get pvc -n <namespace>
# Shows "Pending"

# Pod is waiting:
kubectl get pods -n <namespace>
# Shows "Pending" reason "PersistentVolumeClaim"
```

**Fix:**
```bash
# Create PVC with correct parameters
cat <<EOF | kubectl apply -f -
apiVersion: v1
kind: PersistentVolumeClaim
metadata:
  name: my-data
  namespace: <namespace>
spec:
  accessModes:
    - ReadWriteOnce
  storageClassName: local-path
  resources:
    requests:
      storage: 1Gi
EOF

# Verify it binds
kubectl get pvc -n <namespace> --watch
```

### Pod Can't Write to Volume

**Diagnose:**
```bash
# Check mount inside pod
kubectl exec -it <pod-name> -n <namespace> -- mount | grep /mnt

# Try writing
kubectl exec -it <pod-name> -n <namespace> -- \
  touch /mnt/data/test-file

# Check permissions
kubectl exec -it <pod-name> -n <namespace> -- \
  ls -la /mnt/
```

**Common causes:**

#### Permission Denied
```
touch: cannot touch '/mnt/data/test-file': Permission denied
```

**Fix:**
```yaml
# Add securityContext to pod
spec:
  securityContext:
    fsGroup: 1000  # Match volume owner GID
  containers:
  - name: app
    volumeMounts:
    - name: data
      mountPath: /mnt/data
```

#### Volume Not Mounted
```bash
# Verify in pod spec
kubectl get pod <pod-name> -n <namespace> -o yaml | grep -A 5 volumeMounts:

# Check volume definition
kubectl get pod <pod-name> -n <namespace> -o yaml | grep -A 5 volumes:
```

## Configuration Issues

### Pod Can't Read ConfigMap/Secret

**Diagnose:**
```bash
# Check if ConfigMap exists
kubectl get configmap <name> -n <namespace>

# Check if pod can access it
kubectl exec -it <pod-name> -n <namespace> -- \
  cat /etc/config/my-config

# Check pod's permissions
kubectl auth can-i get configmaps \
  --as=system:serviceaccount:<namespace>:<sa-name> \
  -n <namespace>
```

**Fix:**
```bash
# 1. Create ConfigMap if missing
kubectl create configmap my-config \
  --from-literal=key=value \
  -n <namespace>

# 2. Grant RBAC permission if needed
kubectl edit role <role-name> -n <namespace>
# Add: - apiGroups: [""]
#       resources: ["configmaps"]
#       verbs: ["get"]

# 3. Update pod to reference it
kubectl set env deployment/<name> \
  --from=configmap/<config-name> \
  -n <namespace>
```

## Resource Exhaustion

### Node Running Out of Disk Space

**Diagnose:**
```bash
kubectl get nodes -o custom-columns=NAME:.metadata.name,DISK:.status.allocatable.ephemeralStorage
kubectl describe node <node-name> | grep "DiskPressure\|MemoryPressure"
```

**Fix:**
```bash
# Check what's using space
kubectl exec -it <pod-name> -n <namespace> -- df -h

# Clean up old images/volumes
kubectl node debug <node-name> -it --image=ubuntu
# Inside node:
df -h
du -sh /var/lib/docker/

# Delete old pods (logs are typically the culprit)
kubectl delete pod <old-pod> -n <namespace>
```

### All Nodes Reporting "NotReady"

**Diagnose:**
```bash
kubectl get nodes
# All show "NotReady"

kubectl describe node <node-name> | grep "Conditions:" -A 10
```

**Common causes:**

#### Networking Issue
```
Conditions:
  Ready            False   Mon, 20 Jan 2026 10:00:00 +0000   Mon, 20 Jan 2026 10:00:00 +0000
  NetworkUnavailable True   Node had a pod disruption
```

**Fix:**
```bash
# Restart networking on affected nodes
# Contact cluster admin to restart node
```

#### kubelet Crashed
```bash
# Check kubelet status on node
kubectl node debug <node-name> -it --image=ubuntu
# Inside node:
systemctl status k3s
journalctl -u k3s --no-pager | tail -50
```

## Performance Issues

### Pod CPU Being Throttled

**Diagnose:**
```bash
# Check CPU limit
kubectl get pod <pod-name> -n <namespace> -o yaml | grep cpu:

# Check actual usage
kubectl top pod <pod-name> -n <namespace> --containers

# Monitor over time
for i in {1..20}; do
  kubectl top pod <pod-name> -n <namespace> --containers
  sleep 10
done
```

**Fix:**
```bash
# Increase CPU limit
kubectl set resources deployment/<name> -n <namespace> \
  --limits=cpu=2000m
```

### Pod Slow/Hanging

**Diagnose:**
```bash
# Check if pod is responsive
kubectl exec -it <pod-name> -n <namespace> -- date

# Check network connectivity
kubectl exec -it <pod-name> -n <namespace> -- \
  ping 8.8.8.8

# Check process status
kubectl exec -it <pod-name> -n <namespace> -- \
  ps aux

# Check logs for errors
kubectl logs <pod-name> -n <namespace> --tail=100
```

**Common causes:**
- Waiting for network/database connection
- DNS resolution slow (try FQDN)
- Disk I/O bottleneck
- Memory pressure causing swapping

## Getting Help

### Collect Diagnostic Information

```bash
# 1. Pod status and logs
kubectl describe pod <pod-name> -n <namespace>
kubectl logs <pod-name> -n <namespace> --all-containers=true
kubectl logs <pod-name> -n <namespace> --previous

# 2. Node information
kubectl describe nodes

# 3. Events in namespace
kubectl get events -n <namespace> --sort-by='.lastTimestamp'

# 4. ResourceQuota usage
kubectl describe resourcequota -n <namespace>

# 5. Application configuration
kubectl get deployment <name> -n <namespace> -o yaml
```

### Example Debug Commands

```bash
# Enter pod for debugging
kubectl exec -it <pod-name> -n <namespace> -- /bin/bash

# Copy files from pod
kubectl cp <namespace>/<pod-name>:/path/to/file /local/path

# Port-forward for local testing
kubectl port-forward pod/<pod-name> 8080:8080 -n <namespace>

# Stream logs in real-time
kubectl logs -f <pod-name> -n <namespace>

# Watch pod status
kubectl get pods -n <namespace> --watch
```

## See Also

- [Resource Limits and Quotas](../ops/Resource_Limits_and_Quotas.md) - Resource configuration
- [RBAC Configuration Guide](../ops/RBAC_Configuration_Guide.md) - Permission issues
- [Multi-Tenant Isolation](../secure/Multi_Tenant_Isolation.md) - Namespace/network setup
- [Kubernetes Troubleshooting Docs](https://kubernetes.io/docs/tasks/debug-application-cluster/debugging-pod-replication-controller/)
