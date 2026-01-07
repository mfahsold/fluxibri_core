---
title: "Registry Security & Backup Guide"
summary: "Secure and backup Docker registry in Fluxibri cluster"
updated: 2026-01-06
---

# Registry Security & Backup Guide

**Current Status:** Registry running on LoadBalancer, open access (no authentication)  
**Recommendation:** For production, implement authentication and TLS

---

## Current Registry Setup

```yaml
Service Type: LoadBalancer
Port: 5000 (internal), 30500 (NodePort)
Access: Unrestricted (no authentication)
Storage: Cluster PVC (local-path-provisioner)
Pod: registry-7dbd784d75-6nj8s (in Jetson node 192.168.1.15)
Namespace: registry
```

---

## Part 1: Basic Backup & Recovery

### Automatic Registry Backups

```bash
#!/bin/bash
# backup-registry-daily.sh
# Run daily via cron

BACKUP_DIR="/mnt/nfs-backup/registry"
TIMESTAMP=$(date +%Y%m%d_%H%M%S)
BACKUP_FILE="$BACKUP_DIR/registry-backup-$TIMESTAMP.tar.gz"

mkdir -p $BACKUP_DIR

# Backup registry data
kubectl exec -n registry deployment/registry -- \
  tar czf - /var/lib/registry | \
  gzip > $BACKUP_FILE

# Keep only last 7 days of backups
find $BACKUP_DIR -name "registry-backup-*.tar.gz" -mtime +7 -delete

echo "✅ Registry backed up to $BACKUP_FILE"
```

### Automated Backup CronJob

```yaml
apiVersion: batch/v1
kind: CronJob
metadata:
  name: registry-backup
  namespace: registry
spec:
  schedule: "0 2 * * *"  # Daily at 2 AM
  jobTemplate:
    spec:
      template:
        spec:
          serviceAccountName: registry-backup
          containers:
          - name: backup
            image: busybox:latest
            command:
            - /bin/sh
            - -c
            - |
              BACKUP_DIR="/backups"
              TIMESTAMP=$(date +%Y%m%d_%H%M%S)
              tar czf $BACKUP_DIR/registry-$TIMESTAMP.tar.gz /var/lib/registry
              find $BACKUP_DIR -name "registry-*.tar.gz" -mtime +7 -delete
            volumeMounts:
            - name: registry-data
              mountPath: /var/lib/registry
            - name: backup-storage
              mountPath: /backups
          volumes:
          - name: registry-data
            emptyDir: {}
          - name: backup-storage
            persistentVolumeClaim:
              claimName: registry-backup-pvc
          restartPolicy: OnFailure
---
apiVersion: v1
kind: PersistentVolumeClaim
metadata:
  name: registry-backup-pvc
  namespace: registry
spec:
  accessModes:
  - ReadWriteOnce
  resources:
    requests:
      storage: 500Gi
---
apiVersion: v1
kind: ServiceAccount
metadata:
  name: registry-backup
  namespace: registry
```

### Manual Backup & Restore

```bash
# Backup entire registry
kubectl exec -n registry deployment/registry -- \
  tar czf - /var/lib/registry | \
  gzip > registry-backup-$(date +%Y%m%d).tar.gz

# List backup contents
tar tzf registry-backup-*.tar.gz | head -20

# Restore from backup (requires registry pod to be stopped)
kubectl scale deployment registry -n registry --replicas=0
sleep 5

# Extract backup
tar xzf registry-backup-*.tar.gz

# Restart registry
kubectl scale deployment registry -n registry --replicas=1
kubectl rollout status deployment/registry -n registry
```

---

## Part 2: TLS/HTTPS Setup

### Generate Self-Signed Certificates

```bash
#!/bin/bash
# setup-registry-tls.sh

DOMAIN="registry.fluxibri.lan"
DAYS=365

# Create certificate directory
mkdir -p certs

# Generate private key
openssl genrsa -out certs/registry.key 2048

# Generate certificate
openssl req -new -x509 \
  -key certs/registry.key \
  -out certs/registry.crt \
  -days $DAYS \
  -subj "/C=DE/ST=State/L=City/O=Fluxibri/CN=$DOMAIN" \
  -addext "subjectAltName=DNS:$DOMAIN,DNS:registry,DNS:192.168.1.12"

# Verify certificate
openssl x509 -in certs/registry.crt -text -noout

echo "✅ Certificate generated at certs/registry.crt"
echo "   Valid for: $DAYS days"
echo "   Domain: $DOMAIN"
```

### Deploy Registry with TLS

```yaml
apiVersion: v1
kind: Secret
metadata:
  name: registry-tls
  namespace: registry
type: kubernetes.io/tls
data:
  tls.crt: <base64-encoded-cert>
  tls.key: <base64-encoded-key>
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: registry
  namespace: registry
spec:
  replicas: 1
  template:
    metadata:
      labels:
        app: registry
    spec:
      containers:
      - name: registry
        image: registry:2.8
        ports:
        - containerPort: 5000
          name: http
        - containerPort: 5443
          name: https
        env:
        - name: REGISTRY_HTTP_ADDR
          value: "0.0.0.0:5000"
        - name: REGISTRY_HTTPS_ADDR
          value: "0.0.0.0:5443"
        - name: REGISTRY_HTTP_TLS_CERTIFICATE
          value: /certs/tls.crt
        - name: REGISTRY_HTTP_TLS_KEY
          value: /certs/tls.key
        volumeMounts:
        - name: registry-data
          mountPath: /var/lib/registry
        - name: tls-certs
          mountPath: /certs
      volumes:
      - name: registry-data
        persistentVolumeClaim:
          claimName: registry-pvc
      - name: tls-certs
        secret:
          secretName: registry-tls
---
apiVersion: v1
kind: Service
metadata:
  name: registry
  namespace: registry
spec:
  type: LoadBalancer
  ports:
  - name: http
    port: 5000
    targetPort: 5000
  - name: https
    port: 5443
    targetPort: 5443
  selector:
    app: registry
```

### Configure Docker to Trust Registry Certificate

```bash
#!/bin/bash
# On each node, add registry certificate to trusted CAs

REGISTRY_HOST="registry.fluxibri.lan"
CERT_PATH="certs/registry.crt"

# Copy certificate to all nodes
for ip in 192.168.1.{12,15,16,17,37,157,237}; do
  scp $CERT_PATH codeai@$ip:/tmp/registry.crt
  
  ssh codeai@$ip << EOF
    # Add to system trust store
    sudo cp /tmp/registry.crt /usr/local/share/ca-certificates/registry.crt
    sudo update-ca-certificates
    
    # Add to Docker daemon
    sudo mkdir -p /etc/docker/certs.d/$REGISTRY_HOST:5443
    sudo cp /tmp/registry.crt /etc/docker/certs.d/$REGISTRY_HOST:5443/ca.crt
    
    # Restart Docker
    sudo systemctl restart docker
EOF
done
```

---

## Part 3: Authentication (Basic Auth)

### Setup Basic Authentication

```bash
#!/bin/bash
# setup-registry-auth.sh

REGISTRY_USER="admin"
REGISTRY_PASSWORD="changeme123"
AUTH_FILE="auth/registry-auth.txt"

# Create htpasswd file
mkdir -p auth
docker run --rm --entrypoint htpasswd \
  registry:2.8 -Bbc $AUTH_FILE $REGISTRY_USER $REGISTRY_PASSWORD

# Create Kubernetes secret
kubectl create secret generic registry-auth \
  -n registry \
  --from-file=htpasswd=$AUTH_FILE \
  --dry-run=client -o yaml | kubectl apply -f -

echo "✅ Created registry user: $REGISTRY_USER"
echo "   Password: $REGISTRY_PASSWORD"
echo "   Store securely!"
```

### Deploy Registry with Authentication

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: registry
  namespace: registry
spec:
  template:
    spec:
      containers:
      - name: registry
        image: registry:2.8
        env:
        - name: REGISTRY_AUTH
          value: htpasswd
        - name: REGISTRY_AUTH_HTPASSWD_REALM
          value: "Registry Realm"
        - name: REGISTRY_AUTH_HTPASSWD_PATH
          value: /auth/htpasswd
        volumeMounts:
        - name: auth
          mountPath: /auth
      volumes:
      - name: auth
        secret:
          secretName: registry-auth
```

### Login & Push with Authentication

```bash
# Login to registry
docker login -u admin -p changeme123 192.168.1.12:5000

# Push image
docker push 192.168.1.12:5000/myapp:latest

# Logout
docker logout 192.168.1.12:5000
```

---

## Part 4: Advanced Security

### Registry Garbage Collection

```bash
#!/bin/bash
# Clean up dangling images weekly

kubectl exec -n registry deployment/registry -- \
  registry garbage-collect /etc/docker/registry/config.yml

echo "✅ Registry garbage collection completed"

# Check size after cleanup
kubectl exec -n registry deployment/registry -- \
  du -sh /var/lib/registry
```

### Access Logging

```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: registry-config
  namespace: registry
data:
  config.yml: |
    version: 0.1
    log:
      level: info
      formatter: json
      fields:
        service: registry
        version: 2.8
    storage:
      filesystem:
        rootdirectory: /var/lib/registry
    http:
      addr: :5000
      headers:
        X-Content-Type-Options:
        - nosniff
        Access-Control-Allow-Origin:
        - '*'
```

### Network Policy

```yaml
# Restrict access to registry to specific namespaces
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: registry-access
  namespace: registry
spec:
  podSelector:
    matchLabels:
      app: registry
  policyTypes:
  - Ingress
  ingress:
  - from:
    - namespaceSelector: {}  # Allow from all namespaces in cluster
    - podSelector:
        matchLabels:
          registry-access: "true"
    ports:
    - protocol: TCP
      port: 5000
```

---

## Part 5: Monitoring & Maintenance

### Monitor Registry Health

```bash
#!/bin/bash
# monitor-registry.sh

echo "=== Registry Health Check ==="

# Check pod status
echo ""
echo "Pod Status:"
kubectl get pods -n registry

# Check PVC
echo ""
echo "Persistent Volumes:"
kubectl get pvc -n registry

# Check service
echo ""
echo "Service:"
kubectl get svc -n registry

# Check disk usage
echo ""
echo "Disk Usage:"
kubectl exec -n registry deployment/registry -- du -sh /var/lib/registry

# Test connectivity
echo ""
echo "Connectivity Test:"
curl -s http://192.168.1.12:5000/v2/_catalog | jq '.repositories | length' | \
  xargs -I {} echo "Images in registry: {}"

# Check image size
echo ""
echo "Largest Images:"
curl -s http://192.168.1.12:5000/v2/_catalog | jq -r '.repositories[]' | while read repo; do
  SIZE=$(curl -s http://192.168.1.12:5000/v2/$repo/blobs | jq -r '.layers[].size' | \
    awk '{sum += $1} END {print sum}')
  echo "$repo: $((SIZE / 1024 / 1024 / 1024)) GB"
done | sort -rn | head -10
```

### Storage Management

```bash
# Check current usage
kubectl exec -n registry deployment/registry -- \
  du -sh /var/lib/registry/*

# Expand PVC if needed
kubectl patch pvc registry-pvc -n registry \
  -p '{"spec":{"resources":{"requests":{"storage":"1Ti"}}}}'

# Monitor growth
while true; do
  clear
  echo "Registry Size: $(kubectl exec -n registry deployment/registry -- du -sh /var/lib/registry)"
  kubectl exec -n registry deployment/registry -- \
    du -sh /var/lib/registry/* | sort -hr | head -5
  sleep 60
done
```

---

## Part 6: Disaster Recovery Checklist

### Daily Checks

- [ ] Registry pod is running: `kubectl get pods -n registry`
- [ ] PVC has free space: `kubectl exec -n registry deployment/registry -- df -h`
- [ ] Backup completed: `ls -la /mnt/nfs-backup/registry/registry-backup-*.tar.gz | tail -1`

### Weekly Tasks

- [ ] Test backup restoration (on test cluster)
- [ ] Review access logs: `kubectl logs -n registry deployment/registry`
- [ ] Run garbage collection: `kubectl exec -n registry deployment/registry -- registry garbage-collect`
- [ ] Verify replication to secondary registry (if configured)

### Monthly Tasks

- [ ] Full backup to external storage
- [ ] Certificate renewal check (if using TLS)
- [ ] Capacity planning (verify growth rate)
- [ ] Security audit (check access patterns)

---

## Useful Commands Reference

```bash
# List all images
curl http://192.168.1.12:5000/v2/_catalog | jq '.repositories | sort'

# Show image tags
curl http://192.168.1.12:5000/v2/<repo>/tags/list | jq

# Delete image (requires DELETE method enabled)
curl -X DELETE http://192.168.1.12:5000/v2/<repo>/manifests/<digest>

# Get image digest
curl -s -H "Accept: application/vnd.docker.distribution.manifest.v2+json" \
  http://192.168.1.12:5000/v2/<repo>/manifests/latest | jq '.config.digest'

# Check registry version
curl http://192.168.1.12:5000/v2/ && echo "Registry is healthy"
```

---

## See Also

- [Distributed Multi-Architecture Build Guide](./docs/3_reference/Multi_Arch_Build_Complete_Reference.md)
- [Registry & Build Quick Reference](./docs/3_reference/REGISTRY_BUILD_QUICKREF.md)
- [Official Docker Registry Documentation](https://docs.docker.com/registry/)
