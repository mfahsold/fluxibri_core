---
title: "Container Registry TLS Setup"
summary: Secure container registry deployment with TLS for K3s clusters
updated: 2025-12-02
---

# Container Registry TLS Setup

This guide covers setting up a secure, TLS-enabled container registry in a K3s cluster. This is essential for:
- Secure image distribution across cluster nodes
- In-cluster builds with Kaniko
- Production-grade container management

## Architecture Overview

```
┌─────────────────────────────────────────────────────────────────────┐
│                         K3s Cluster                                  │
│                                                                      │
│  ┌──────────────────┐     ┌──────────────────────────────────────┐ │
│  │   Build Pods     │     │         Registry Pod                  │ │
│  │   (Kaniko)       │────▶│  - TLS enabled (port 5000)           │ │
│  │                  │     │  - NodePort 30500 for external       │ │
│  └──────────────────┘     │  - PVC for image storage             │ │
│          │                └──────────────────────────────────────┘ │
│          │                          ▲                               │
│          │                          │                               │
│          ▼                          │                               │
│  ┌──────────────────┐              │                               │
│  │   CA ConfigMap   │              │                               │
│  │   (ca.crt)       │──────────────┘                               │
│  └──────────────────┘                                               │
│                                                                      │
└─────────────────────────────────────────────────────────────────────┘
         │
         │ NodePort :30500
         ▼
┌─────────────────────────────────────┐
│   External Clients                  │
│   - Docker push/pull                │
│   - Development machines            │
└─────────────────────────────────────┘
```

## Prerequisites

- K3s cluster running (v1.29+)
- `kubectl` configured with cluster access
- `openssl` installed locally
- Namespace `registry` created

## Step 1: Generate TLS Certificates

### 1.1 Create OpenSSL Configuration

Create a configuration file with all required Subject Alternative Names (SANs):

```bash
mkdir -p /tmp/registry-certs
cd /tmp/registry-certs

cat > openssl.cnf << 'EOF'
[req]
distinguished_name = req_distinguished_name
x509_extensions = v3_ca
prompt = no

[req_distinguished_name]
CN = Registry CA

[v3_ca]
basicConstraints = critical, CA:TRUE
keyUsage = critical, digitalSignature, keyCertSign, cRLSign
subjectKeyIdentifier = hash
authorityKeyIdentifier = keyid:always, issuer:always

[v3_req]
basicConstraints = CA:FALSE
keyUsage = critical, digitalSignature, keyEncipherment
extendedKeyUsage = serverAuth
subjectAltName = @alt_names

[alt_names]
# DNS names for in-cluster access
DNS.1 = registry.local
DNS.2 = registry
DNS.3 = registry.registry.svc
DNS.4 = registry.registry.svc.cluster.local
DNS.5 = localhost
# IP addresses - adjust to your network!
IP.1 = 192.168.1.16    # Node hosting registry
IP.2 = 192.168.1.12    # Alternative node IP (if applicable)
IP.3 = 10.43.170.112   # Cluster Service IP (kubectl get svc -n registry)
IP.4 = 127.0.0.1       # Localhost
EOF
```

> **IMPORTANT**: Update the IP addresses to match your cluster:
> - `IP.1`: The node where the registry pod runs
> - `IP.2`: Any additional node IPs that need access
> - `IP.3`: The ClusterIP of the registry service (`kubectl get svc -n registry registry -o jsonpath='{.spec.clusterIP}'`)

### 1.2 Generate CA Certificate

```bash
# Generate CA private key (4096-bit RSA)
openssl genrsa -out ca.key 4096

# Generate self-signed CA certificate (10 year validity)
openssl req -new -x509 -days 3650 -key ca.key -out ca.crt \
  -config openssl.cnf -extensions v3_ca
```

### 1.3 Generate Server Certificate

```bash
# Generate server private key
openssl genrsa -out tls.key 4096

# Generate certificate signing request
openssl req -new -key tls.key -out tls.csr -subj "/CN=registry.local"

# Sign with CA (1 year validity)
openssl x509 -req -days 365 -in tls.csr \
  -CA ca.crt -CAkey ca.key -CAcreateserial \
  -out tls.crt -extfile openssl.cnf -extensions v3_req
```

### 1.4 Verify Certificate SANs

```bash
openssl x509 -in tls.crt -noout -text | grep -A2 "Subject Alternative Name"
```

Expected output:
```
X509v3 Subject Alternative Name: 
    DNS:registry.local, DNS:registry, DNS:registry.registry.svc, 
    DNS:registry.registry.svc.cluster.local, DNS:localhost, 
    IP Address:192.168.1.16, IP Address:192.168.1.12, ...
```

## Step 2: Deploy Certificates to Cluster

### 2.1 Create TLS Secret

```bash
# Delete existing secret if present
kubectl delete secret -n registry registry-tls 2>/dev/null

# Create new TLS secret
kubectl create secret tls -n registry registry-tls \
  --cert=/tmp/registry-certs/tls.crt \
  --key=/tmp/registry-certs/tls.key
```

### 2.2 Create CA ConfigMap

The CA certificate needs to be available in namespaces that build/pull images:

```bash
# Create CA ConfigMap in registry namespace
kubectl create configmap -n registry local-registry-ca \
  --from-file=ca.crt=/tmp/registry-certs/ca.crt

# Create CA ConfigMap in build namespaces (e.g., montage-ai)
kubectl create configmap -n montage-ai local-registry-ca \
  --from-file=ca.crt=/tmp/registry-certs/ca.crt
```

### 2.3 Restart Registry

```bash
kubectl rollout restart -n registry deployment/registry
kubectl rollout status -n registry deployment/registry --timeout=120s
```

## Step 3: Configure Registry Deployment

### 3.1 Registry ConfigMap

```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: registry-config
  namespace: registry
data:
  config.yml: |
    version: 0.1
    http:
      addr: :5000
      tls:
        certificate: /certs/tls.crt
        key: /certs/tls.key
    storage:
      filesystem:
        rootdirectory: /var/lib/registry
```

### 3.2 Registry Deployment

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: registry
  namespace: registry
spec:
  replicas: 1
  selector:
    matchLabels:
      app: registry
  template:
    metadata:
      labels:
        app: registry
    spec:
      containers:
      - name: registry
        image: registry:2
        ports:
        - containerPort: 5000
        volumeMounts:
        - name: config
          mountPath: /etc/docker/registry
        - name: certs
          mountPath: /certs
          readOnly: true
        - name: data
          mountPath: /var/lib/registry
      volumes:
      - name: config
        configMap:
          name: registry-config
      - name: certs
        secret:
          secretName: registry-tls
      - name: data
        persistentVolumeClaim:
          claimName: registry-data
```

### 3.3 Registry Service

```yaml
apiVersion: v1
kind: Service
metadata:
  name: registry
  namespace: registry
spec:
  type: NodePort
  ports:
  - port: 5000
    targetPort: 5000
    nodePort: 30500
  selector:
    app: registry
```

## Step 4: Configure Clients

### 4.1 Docker Client (Development Machine)

Add CA certificate to Docker's trusted certificates:

```bash
# Copy CA certificate
sudo mkdir -p /etc/docker/certs.d/192.168.1.16:30500
sudo cp /tmp/registry-certs/ca.crt /etc/docker/certs.d/192.168.1.16:30500/ca.crt

# Test access
docker pull 192.168.1.16:30500/test-image:latest
```

Alternatively, configure as insecure registry in `/etc/docker/daemon.json`:

```json
{
  "insecure-registries": ["192.168.1.16:30500"]
}
```

Then restart Docker: `sudo systemctl restart docker`

### 4.2 K3s Nodes (containerd)

For K3s nodes to trust the registry, create `/etc/rancher/k3s/registries.yaml`:

```yaml
mirrors:
  "192.168.1.16:30500":
    endpoint:
      - "https://192.168.1.16:30500"
configs:
  "192.168.1.16:30500":
    tls:
      ca_file: "/etc/rancher/k3s/registry-ca.crt"
```

Then copy the CA certificate and restart K3s agent:

```bash
# On each K3s node:
sudo cp /path/to/ca.crt /etc/rancher/k3s/registry-ca.crt
sudo systemctl restart k3s-agent  # or k3s for server nodes
```

### 4.3 Kaniko Build Jobs

For Kaniko builds, mount the CA certificate:

```yaml
apiVersion: batch/v1
kind: Job
metadata:
  name: kaniko-build
  namespace: montage-ai
spec:
  template:
    spec:
      containers:
      - name: kaniko
        image: gcr.io/kaniko-project/executor:v1.23.2
        args:
          - "--dockerfile=Dockerfile"
          - "--context=git://github.com/org/repo.git"
          - "--destination=registry.registry.svc.cluster.local:5000/image:tag"
          - "--registry-certificate=registry.registry.svc.cluster.local=/kaniko/ssl/ca.crt"
        volumeMounts:
        - name: registry-ca
          mountPath: /kaniko/ssl
      volumes:
      - name: registry-ca
        configMap:
          name: local-registry-ca
      restartPolicy: Never
```

## Step 5: Verification

### 5.1 Test External Access (from laptop)

```bash
# With CA certificate
curl --cacert /tmp/registry-certs/ca.crt https://192.168.1.16:30500/v2/_catalog

# Expected: {"repositories":["image1","image2"]}
```

### 5.2 Test In-Cluster Access

```bash
# Create a debug pod
kubectl run -it --rm debug --image=curlimages/curl -- \
  curl -k https://registry.registry.svc.cluster.local:5000/v2/_catalog
```

### 5.3 Test Image Push

```bash
# Tag and push an image
docker tag alpine:latest 192.168.1.16:30500/alpine:test
docker push 192.168.1.16:30500/alpine:test

# Verify
curl --cacert /tmp/registry-certs/ca.crt \
  https://192.168.1.16:30500/v2/alpine/tags/list
```

## Troubleshooting

### Certificate Verification Failed

**Symptom**: `x509: certificate signed by unknown authority`

**Solution**: Ensure the CA certificate is properly distributed:
1. Check CA ConfigMap exists: `kubectl get configmap -n <namespace> local-registry-ca`
2. Verify it's mounted in the build pod
3. For Docker: Add to `/etc/docker/certs.d/<registry>/ca.crt`

### Connection Refused

**Symptom**: `dial tcp <ip>:30500: connect: connection refused`

**Solution**:
1. Check registry pod is running: `kubectl get pods -n registry`
2. Check service endpoints: `kubectl get endpoints -n registry`
3. Verify NodePort is correct: `kubectl get svc -n registry`

### TLS Handshake Error

**Symptom**: `http: TLS handshake error from <ip>: EOF`

**Solution**: Client is using HTTP instead of HTTPS, or SANs don't match:
1. Verify certificate SANs include the access IP/hostname
2. Regenerate certificate with correct SANs
3. Ensure `--insecure` flags are NOT used with TLS registry

### Images Not Persisted After Restart

**Symptom**: Registry is empty after pod restart

**Solution**: Ensure PVC is properly configured:
1. Check PVC status: `kubectl get pvc -n registry`
2. Verify volume mount in deployment
3. Check storage class supports persistence

## Certificate Renewal

Certificates should be renewed before expiration (default: 1 year for server cert).

```bash
# Check certificate expiration
openssl x509 -in /tmp/registry-certs/tls.crt -noout -enddate

# Regenerate (follow Step 1.3 and Step 2)
```

## Security Considerations

1. **CA Key Protection**: Store `ca.key` securely, ideally in a secrets manager
2. **Certificate Rotation**: Implement automated rotation before expiry
3. **Network Policies**: Restrict registry access to authorized namespaces
4. **Authentication**: Consider adding basic auth or token-based authentication
5. **Audit Logging**: Enable registry access logging for compliance

## Related Documentation

- [K3s Private Registry Configuration](https://docs.k3s.io/installation/private-registry)
- [Kaniko Build Documentation](https://github.com/GoogleContainerTools/kaniko)
- [Docker Registry TLS](https://docs.docker.com/registry/deploying/#get-a-certificate)
