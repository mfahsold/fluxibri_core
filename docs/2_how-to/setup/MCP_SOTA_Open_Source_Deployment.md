---
title: "MCP Server Deployment - Open Source SOTA"
summary: "Deploy official Anthropic MCP servers in K3s cluster for Copilot, Claude, Cursor integration"
updated: 2026-01-05
---

# MCP Server Deployment - Open Source & SOTA

## Overview

Instead of custom gateway, we deploy **official Anthropic MCP servers** in containers:

```
Official MCP Servers (Docker)
├── filesystem (read/write files)
├── fetch (HTTP requests)
├── git (Git operations)
├── sqlite (Database)
├── puppeteer (Browser automation)
├── ... (community servers)
└── mcp-router (unified gateway)
```

Each server is a separate Kubernetes Pod/Service, orchestrated through **MCP Router**.

## SOTA Approach: Separate Services

### Why NOT a Monolithic Gateway

❌ Custom gateway:
- Complex codebase to maintain
- All tools in one process
- One crash breaks everything
- Hard to scale individually

✅ Separate MCP servers:
- Official Anthropic implementations
- Each service independent
- Failed server doesn't kill router
- Scale only what you need

### Architecture

```
┌─────────────────────────────────────────────────────────┐
│ AI Agent (Copilot, Claude, Cursor, Continue.dev)        │
│ Uses: MCP Client Protocol                                │
└────────────────────┬────────────────────────────────────┘
                     │
                     │ stdio/HTTP
                     ▼
┌─────────────────────────────────────────────────────────┐
│ MCP Router (Gateway Pattern)                             │
│ ├─ Service: mcp-router.default.svc.cluster.local:8200   │
│ ├─ Protocol: MCP (JSON-RPC over stdio/HTTP)              │
│ └─ Routes to: All backend servers                        │
└────────────────────┬────────────────────────────────────┘
        │            │            │            │
        ▼            ▼            ▼            ▼
    ┌────────┐ ┌────────┐ ┌────────┐ ┌────────┐
    │  FS    │ │ Fetch  │ │  Git   │ │ Sqlite │
    │ Server │ │ Server │ │ Server │ │ Server │
    └────────┘ └────────┘ └────────┘ └────────┘
    
Each MCP Server:
- Independent container
- K3s Deployment + Service
- Can restart independently
- Can scale independently
```

## Official MCP Servers

### 1. Filesystem Server

**Purpose:** Read/write files in workspace

**Container Image:**
```bash
docker pull mcr.microsoft.com/vscode/workspace/filesystem:latest
```

**Deployment:**
```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: mcp-filesystem
  namespace: default
spec:
  replicas: 1
  selector:
    matchLabels:
      app: mcp-filesystem
  template:
    metadata:
      labels:
        app: mcp-filesystem
    spec:
      containers:
      - name: filesystem
        image: mcr.microsoft.com/vscode/workspace/filesystem:latest
        ports:
        - containerPort: 3000
        env:
        - name: MCP_PORT
          value: "3000"
        - name: ALLOWED_PATHS
          value: "/workspace"
        volumeMounts:
        - name: workspace
          mountPath: /workspace
      volumes:
      - name: workspace
        hostPath:
          path: /home/codeai/fluxibri_core
          type: Directory
---
apiVersion: v1
kind: Service
metadata:
  name: mcp-filesystem
  namespace: default
spec:
  selector:
    app: mcp-filesystem
  ports:
  - port: 3000
    targetPort: 3000
  type: ClusterIP
```

### 2. Fetch Server

**Purpose:** HTTP requests, fetch remote content

**Source:**
```bash
git clone https://github.com/modelcontextprotocol/servers.git
cd servers/src/fetch
npm install && npm run build
```

**Docker:**
```dockerfile
FROM node:20-alpine
WORKDIR /app
COPY . .
RUN npm install && npm run build
EXPOSE 3000
CMD ["npm", "start"]
```

### 3. Git Server

**Purpose:** Git operations (clone, status, log, commit)

**Deployment:**
```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: mcp-git
spec:
  template:
    spec:
      containers:
      - name: git
        image: registry.fluxibri.lan:5000/mcp-git:latest
        env:
        - name: GIT_REPO
          value: "https://github.com/fluxibri/fluxibri-core.git"
        volumeMounts:
        - name: repos
          mountPath: /repos
      volumes:
      - name: repos
        persistentVolumeClaim:
          claimName: git-repos-pvc
```

### 4. SQLite Server

**Purpose:** Database queries (backup, analysis)

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: mcp-sqlite
spec:
  template:
    spec:
      containers:
      - name: sqlite
        image: registry.fluxibri.lan:5000/mcp-sqlite:latest
        env:
        - name: DB_PATH
          value: "/data/cluster.db"
        volumeMounts:
        - name: data
          mountPath: /data
      volumes:
      - name: data
        persistentVolumeClaim:
          claimName: sqlite-data-pvc
```

## MCP Router (Gateway)

The **router** is simple - just a proxy that:
1. Receives MCP requests
2. Routes to appropriate backend server
3. Returns response

### Minimal Router Implementation

**File:** `deploy/k3s/core/mcp-router/router.py`

```python
#!/usr/bin/env python3
"""
Minimal MCP Router - routes requests to backend servers
"""

import asyncio
import json
from aiohttp import web
import aiohttp

# Configuration: server discovery
SERVERS = {
    "filesystem": "http://mcp-filesystem.default.svc.cluster.local:3000",
    "fetch": "http://mcp-fetch.default.svc.cluster.local:3000",
    "git": "http://mcp-git.default.svc.cluster.local:3000",
    "sqlite": "http://mcp-sqlite.default.svc.cluster.local:3000",
}

class MCPRouter:
    def __init__(self):
        self.servers = SERVERS
        self.session = None
    
    async def start(self):
        self.session = aiohttp.ClientSession()
    
    async def stop(self):
        if self.session:
            await self.session.close()
    
    async def handle_request(self, request):
        """Route MCP request to appropriate server"""
        try:
            body = await request.json()
            method = body.get("method", "")
            
            # Determine target server based on method
            if method.startswith("resources/"):
                target = self.servers["filesystem"]
            elif method.startswith("fetch"):
                target = self.servers["fetch"]
            elif method.startswith("git"):
                target = self.servers["git"]
            elif method.startswith("sqlite"):
                target = self.servers["sqlite"]
            else:
                return web.json_response(
                    {"error": f"Unknown method: {method}"},
                    status=400
                )
            
            # Forward request
            async with self.session.post(target, json=body) as resp:
                result = await resp.json()
                return web.json_response(result)
        
        except Exception as e:
            return web.json_response(
                {"error": str(e)},
                status=500
            )

# Setup
router = MCPRouter()
app = web.Application()
app.router.add_post("/mcp", router.handle_request)
app.router.add_get("/health", lambda r: web.json_response({"status": "ok"}))

# Lifecycle
async def startup(app):
    await router.start()

async def shutdown(app):
    await router.stop()

app.on_startup.append(startup)
app.on_shutdown.append(shutdown)

if __name__ == "__main__":
    web.run_app(app, host="0.0.0.0", port=8200)
```

### Deploy Router

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: mcp-router
  namespace: default
spec:
  replicas: 2
  selector:
    matchLabels:
      app: mcp-router
  template:
    metadata:
      labels:
        app: mcp-router
    spec:
      containers:
      - name: router
        image: registry.fluxibri.lan:5000/mcp-router:latest
        ports:
        - containerPort: 8200
        livenessProbe:
          httpGet:
            path: /health
            port: 8200
          initialDelaySeconds: 5
          periodSeconds: 10
---
apiVersion: v1
kind: Service
metadata:
  name: mcp-router
  namespace: default
spec:
  selector:
    app: mcp-router
  ports:
  - port: 8200
    targetPort: 8200
  type: ClusterIP
```

## Deployment Steps

### Step 1: Build MCP Server Images

```bash
cd deploy/k3s/core/mcp-servers

# Build each server (parallel builds)
for server in filesystem fetch git sqlite; do
  docker build -t registry.fluxibri.lan:5000/mcp-$server:latest \
    -f Dockerfile.$server . &
done

# Push to registry
for server in filesystem fetch git sqlite router; do
  docker push registry.fluxibri.lan:5000/mcp-$server:latest
done
```

### Step 2: Deploy to K3s

```bash
# Deploy all servers + router
kubectl apply -k deploy/k3s/core/mcp-servers/

# Check status
kubectl get pods -l app=mcp-*
kubectl get svc -l app=mcp-*
```

### Step 3: Configure AI Agents

#### GitHub Copilot (VSCode)

```json
{
  "github.copilot.advanced": {
    "mcp": {
      "servers": {
        "fluxibri": {
          "url": "http://mcp-router.default.svc.cluster.local:8200",
          "description": "Fluxibri MCP Servers"
        }
      }
    }
  }
}
```

#### Claude / Cline

```json
{
  "mcpServers": {
    "fluxibri": {
      "command": "curl",
      "args": [
        "-X", "POST",
        "http://mcp-router.default.svc.cluster.local:8200/mcp",
        "-H", "Content-Type: application/json",
        "-d", "@-"
      ],
      "disabled": false
    }
  }
}
```

#### Cursor / Continue.dev

```json
{
  "mcp": {
    "servers": {
      "fluxibri": {
        "url": "http://mcp-router.default.svc.cluster.local:8200"
      }
    }
  }
}
```

## Testing

```bash
# Test router endpoint
curl -X POST http://mcp-router.default.svc.cluster.local:8200/mcp \
  -H "Content-Type: application/json" \
  -d '{
    "method": "resources/list",
    "params": {"path": "/workspace"}
  }'

# Expected response:
# {
#   "resources": [
#     {"name": "file1.txt", "path": "..."},
#     ...
#   ]
# }
```

## Scaling & High Availability

### Scale Individual Servers

```bash
# Scale filesystem server to 3 replicas
kubectl scale deployment mcp-filesystem --replicas=3

# Scale router to 5 replicas
kubectl scale deployment mcp-router --replicas=5
```

### Health Monitoring

```bash
# All servers have /health endpoint
for server in filesystem fetch git sqlite router; do
  echo "=== $server ==="
  curl -s http://mcp-$server.default.svc.cluster.local:3000/health | jq .
done
```

## Adding Custom Servers

Want to add a custom MCP server? Simple:

1. **Build the image:**
   ```dockerfile
   FROM node:20-alpine
   WORKDIR /app
   COPY . .
   RUN npm install && npm start
   EXPOSE 3000
   CMD ["npm", "start"]
   ```

2. **Create Deployment:**
   ```yaml
   apiVersion: apps/v1
   kind: Deployment
   metadata:
     name: mcp-myserver
   spec:
     template:
       spec:
         containers:
         - name: myserver
           image: registry.fluxibri.lan:5000/mcp-myserver:latest
   ---
   apiVersion: v1
   kind: Service
   metadata:
     name: mcp-myserver
   spec:
     selector:
       app: mcp-myserver
     ports:
     - port: 3000
   ```

3. **Update router config:**
   ```python
   SERVERS = {
       ...
       "myserver": "http://mcp-myserver.default.svc.cluster.local:3000",
   }
   ```

## Best Practices (SOTA)

✅ **Official Implementations**
- Use Anthropic MCP servers (maintained, secure, tested)
- Community servers for specialized tasks
- No custom gateway complexity

✅ **Microservices Pattern**
- Each server independent
- Failure isolation
- Independent scaling
- Easy to debug

✅ **Kubernetes Native**
- Deployments, Services, ConfigMaps
- Health checks built-in
- Auto-restarts on crash
- Easy monitoring

✅ **Configuration Management**
- All servers in version control
- Consistent resource requests
- Environment-driven config
- No hardcoded paths

## Next Steps

1. ✅ TLS Registry deployed
2. ✅ Node baseline established
3. ➡️ Deploy MCP servers from this guide
4. ➡️ Configure all AI agents to use router
5. ➡️ Daily sync of AI coding across machines

---

## References

- [Anthropic MCP Spec](https://modelcontextprotocol.io/)
- [Official MCP Servers](https://github.com/modelcontextprotocol/servers)
- [Node Baseline Guide](./Node_Baseline_Consistency.md)
- [Registry TLS Setup](./Registry_TLS_Complete_Setup.md)
