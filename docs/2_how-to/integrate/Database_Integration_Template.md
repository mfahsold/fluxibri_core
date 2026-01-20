---
title: "Database Integration Template"
summary: "Template for integrating external databases with applications on Fluxibri"
updated: 2026-01-20
---

# Database Integration Template

This template shows how to configure your application to connect to a database on the Fluxibri cluster.

## PostgreSQL Example

### 1. Create Database and Credentials

```bash
# Create namespace (if needed)
kubectl create namespace my-project

# Create secret for database credentials
kubectl create secret generic postgres-credentials \
  --from-literal=username=myapp \
  --from-literal=password=secure-password-here \
  -n my-project
```

### 2. Create ConfigMap for Database Connection

```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: postgres-config
  namespace: my-project
data:
  database-host: "postgres.my-project.svc.cluster.local"
  database-port: "5432"
  database-name: "myapp_db"
```

Apply:
```bash
kubectl apply -f postgres-config.yaml
```

### 3. Deployment Referencing Database

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: my-app
  namespace: my-project
spec:
  replicas: 1
  selector:
    matchLabels:
      app: my-app
  template:
    metadata:
      labels:
        app: my-app
    spec:
      serviceAccountName: my-app
      containers:
      - name: app
        image: registry.registry.svc.cluster.local:5000/my-app:latest
        ports:
        - containerPort: 8080
        env:
        # Database host from ConfigMap
        - name: DB_HOST
          valueFrom:
            configMapKeyRef:
              name: postgres-config
              key: database-host
        # Database port
        - name: DB_PORT
          valueFrom:
            configMapKeyRef:
              name: postgres-config
              key: database-port
        # Database name
        - name: DB_NAME
          valueFrom:
            configMapKeyRef:
              name: postgres-config
              key: database-name
        # Database username from Secret
        - name: DB_USER
          valueFrom:
            secretKeyRef:
              name: postgres-credentials
              key: username
        # Database password from Secret
        - name: DB_PASSWORD
          valueFrom:
            secretKeyRef:
              name: postgres-credentials
              key: password
        resources:
          requests:
            cpu: "100m"
            memory: "256Mi"
          limits:
            cpu: "500m"
            memory: "512Mi"
```

### 4. Test Database Connection

```bash
# Port-forward to app
kubectl port-forward deployment/my-app 8080:8080 -n my-project

# Test from your machine
curl http://localhost:8080/health

# If app has database health check endpoint
curl http://localhost:8080/health/db
```

## Redis Example

### 1. Create Redis Secret

```bash
kubectl create secret generic redis-credentials \
  --from-literal=password=redis-password \
  -n my-project
```

### 2. Connection Configuration

```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: redis-config
  namespace: my-project
data:
  redis-host: "redis.my-project.svc.cluster.local"
  redis-port: "6379"
```

### 3. Add to Deployment

```yaml
env:
- name: REDIS_HOST
  valueFrom:
    configMapKeyRef:
      name: redis-config
      key: redis-host
- name: REDIS_PORT
  valueFrom:
    configMapKeyRef:
      name: redis-config
      key: redis-port
- name: REDIS_PASSWORD
  valueFrom:
    secretKeyRef:
      name: redis-credentials
      key: password
```

### 4. Python Client Example

```python
import redis
import os

# Get connection details from environment
redis_host = os.environ.get('REDIS_HOST', 'localhost')
redis_port = int(os.environ.get('REDIS_PORT', 6379))
redis_password = os.environ.get('REDIS_PASSWORD', '')

# Connect to Redis
r = redis.Redis(
    host=redis_host,
    port=redis_port,
    password=redis_password,
    decode_responses=True
)

# Test connection
try:
    r.ping()
    print("✅ Connected to Redis")
except redis.ConnectionError:
    print("❌ Failed to connect to Redis")
```

## Database Endpoint Discovery

### Internal Cluster Access

From inside a pod in the same namespace:
```
<service-name>.svc.cluster.local:<port>
```

From different namespace:
```
<service-name>.<namespace>.svc.cluster.local:<port>
```

### External Access via NodePort

If database Service has NodePort (contact cluster admin):
```bash
# Get NodePort
NODEPORT=$(kubectl get svc <service-name> -n <namespace> \
  -o jsonpath='{.spec.ports[0].nodePort}')

# Get any node IP
NODE_IP=$(kubectl get nodes -o jsonpath='{.items[0].status.addresses[?(@.type=="InternalIP")].address}')

# Connect from external machine
<service-name>://${NODE_IP}:${NODEPORT}
```

## RBAC for Database Access

Your application needs permission to access the database Secret:

```yaml
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata:
  name: my-app-role
  namespace: my-project
rules:
- apiGroups: [""]
  resources: ["secrets"]
  verbs: ["get"]
  resourceNames: ["postgres-credentials", "redis-credentials"]
- apiGroups: [""]
  resources: ["configmaps"]
  verbs: ["get"]
  resourceNames: ["postgres-config", "redis-config"]
```

## Common Connection Strings

### PostgreSQL
```
postgresql://user:password@host:5432/database
```

Environment variables:
```bash
DATABASE_URL=postgresql://myapp:password@postgres.my-project.svc.cluster.local:5432/myapp_db
```

### MySQL
```
mysql://user:password@host:3306/database
```

### MongoDB
```
mongodb://user:password@host:27017/database
```

### Redis
```
redis://:password@host:6379/0
```

## Troubleshooting Database Connectivity

### Test from Inside Pod

```bash
# Enter pod
kubectl exec -it deployment/my-app -n my-project -- /bin/bash

# Test DNS resolution
nslookup postgres.my-project.svc.cluster.local

# Test port connectivity (install netcat)
apt-get install -y netcat
nc -zv postgres.my-project.svc.cluster.local 5432

# Check environment variables
echo $DB_HOST
echo $DB_PORT
echo $DB_USER
```

### Common Issues

**Connection refused:**
```bash
# Check if database service exists
kubectl get svc -n my-project

# Check if database pod is running
kubectl get pods -n my-project -l app=postgres
```

**Authentication failed:**
```bash
# Verify credentials in Secret
kubectl get secret postgres-credentials -n my-project -o yaml

# Check if environment variables are set correctly
kubectl exec -it pod/<pod-name> -n my-project -- env | grep DB_
```

**Timeout:**
```bash
# Check NetworkPolicies
kubectl get networkpolicies -n my-project

# Verify database pod is accessible
kubectl logs -n my-project -l app=postgres
```

## See Also

- [Multi-Tenant Isolation](../secure/Multi_Tenant_Isolation.md) - Network policies
- [RBAC Configuration Guide](../ops/RBAC_Configuration_Guide.md) - Permission setup
- [Resource Limits and Quotas](../ops/Resource_Limits_and_Quotas.md) - Resource constraints
