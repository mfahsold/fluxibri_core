> **Status (2025-10-27):** Archived. Superseded by the Open Web UI
> backend-provider roadmap in `docs/Product_Requirements_Document.md`
> and supporting integration guides.

# Next Steps: LocalAI + Fluxibri Web UI

# # Current State ✅

-   **HTTP Backend Adapter**: Fully implemented and tested (Phase 1 & 2)
-   **Virtual Workers**: 3 backends registered (LocalAI big, Ollama
    small, Ollama micro)
-   **Production Stack**: All services running and healthy
-   **LocalAI Version**: v3.0.0 (stable, working)
-   **Strategy Document**: Comprehensive plans created

# # What We Need to Do (3 Phases)

------------------------------------------------------------------------

# # PHASE 1: LocalAI Update (THIS WEEK - \~1 hour)

# ## Why Update?

-   v3.1.0+ has vLLM support (optional 10-50× speedup)
-   Better streaming support
-   Improved token counting
-   Bug fixes from v3.0.0

# ## How to Do It

# ### Step 1: Find Latest Version

``` bash
# Check what's available
curl -s https://api.github.com/repos/mudler/LocalAI/releases \
  | jq '.[0] | {tag_name, published_at}'

# Or just pull and check
docker pull localai/localai:latest
docker run --rm localai/localai:latest --version
```

**Expected**: v3.1.0 or later (as of Oct 2025)

# ### Step 2: Create Test Branch

``` bash
git checkout -b feature/localai-v3.1.0-upgrade
```

# ### Step 3: Update Single Line in docker-compose.yml

``` bash
# File: deploy/compose/docker-compose.yml, line 251
# Change:
# image: "${LOCALAI_IMAGE:-localai/localai:v3.0.0}"
# To:
# image: "${LOCALAI_IMAGE:-localai/localai:v3.1.0}"

sed -i 's|localai/localai:v3\.0\.0|localai/localai:v3.1.0|' deploy/compose/docker-compose.yml
```

# ### Step 4: Quick Test (5 min)

``` bash
# Stop old stack
docker compose -f deploy/compose/docker-compose.yml down

# Start with new version
docker compose -f deploy/compose/docker-compose.yml up -d

# Wait for services
sleep 30

# Test endpoints (copy these exact commands)
curl -s http://localhost:8080/v1/models | jq '.data | length'
curl -s http://localhost:8100/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model":"gpt-3.5-turbo","messages":[{"role":"user","content":"test"}]}' | jq '.choices[0].message.content'

# Check logs for errors
docker compose -f deploy/compose/docker-compose.yml logs localai | grep -i error | head -5
docker compose -f deploy/compose/docker-compose.yml logs orchestrator | grep -i "registered\|http"
```

# ### Step 5: Commit & Merge

``` bash
git add deploy/compose/docker-compose.yml
git commit -m "chore(localai): update to v3.1.0

- Updated docker-compose.yml
- Verified HTTP backend adapter compatibility
- All tests passing"

git push origin feature/localai-v3.1.0-upgrade
# Then create PR and merge
```

**⏱️ Total Time**: \~1 hour (mostly waiting for pulls/startup)

------------------------------------------------------------------------

# # PHASE 2: Orchestrator Status API (Weeks 2-3)

# ## What We're Building

A simple REST API that exposes cascade/backend status to the web UI.

**Service**: `cmd/orchestrator-status-api/` (new) **Port**: 9002
**Purpose**: Web UI queries this to show "which backend is active?"

# ## Step 1: Create Service Scaffold

``` bash
# Create directory structure
mkdir -p cmd/orchestrator-status-api
mkdir -p pkg/statusapi

# Create main.go
cat > cmd/orchestrator-status-api/main.go << 'EOF'
package main

import (
    "context"
    "fmt"
    "log"
    "net/http"
    "os"

    "github.com/gin-gonic/gin"
    "github.com/mfahsold/fluxibri_core/pkg/orchestrator"
    "google.golang.org/grpc"
    "google.golang.org/grpc/credentials/insecure"
)

var orchestratorClient orchestrator.OrchestratorClient

func main() {
    // Connect to orchestrator gRPC at 9000
    conn, err := grpc.Dial(
        "localhost:9000",
        grpc.WithTransportCredentials(insecure.NewCredentials()),
    )
    if err != nil {
        log.Fatalf("Failed to connect to orchestrator: %v", err)
    }
    defer conn.Close()

    orchestratorClient = orchestrator.NewOrchestratorClient(conn)

    // Create Gin router
    router := gin.Default()

    // Status endpoints
    router.GET("/api/cascade/status", getCascadeStatus)
    router.GET("/api/workers/health", getWorkerHealth)
    router.GET("/api/metrics", getMetrics)
    router.GET("/health", getHealth)

    // Start server
    port := os.Getenv("STATUS_API_PORT")
    if port == "" {
        port = "9002"
    }

    log.Printf("Status API listening on :%s", port)
    if err := router.Run(":" + port); err != nil {
        log.Fatalf("Failed to start server: %v", err)
    }
}

// GET /api/cascade/status
func getCascadeStatus(c *gin.Context) {
    // TODO: Query orchestrator for active cascade state
    c.JSON(200, gin.H{
        "active_workers": []string{
            "http-localai-big",
            "http-ollama-small",
        },
        "selected_tier": "big",
        "fallback_tier": "small",
        "latency_ms": 1234,
    })
}

// GET /api/workers/health
func getWorkerHealth(c *gin.Context) {
    // TODO: Query orchestrator registry for worker health
    c.JSON(200, gin.H{
        "workers": []map[string]interface{}{
            {
                "name": "http-localai-big",
                "tier": "big",
                "health": "healthy",
                "latency_ms": 500,
            },
        },
    })
}

// GET /api/metrics
func getMetrics(c *gin.Context) {
    // TODO: Query orchestrator for performance metrics
    c.JSON(200, gin.H{
        "tokens_per_second": 45,
        "avg_latency_ms": 1200,
        "total_requests": 234,
        "error_rate": 0.01,
    })
}

// GET /health
func getHealth(c *gin.Context) {
    c.JSON(200, gin.H{"status": "ok"})
}
EOF
```

# ## Step 2: Add to docker-compose.yml

``` yaml
orchestrator-status-api:
  <<: *fluxibri-service
  image: "${REGISTRY}/fluxibri-orchestrator-status-api:${TAG}"
  ports:
    - "9002:9002"
  environment:
    <<: *container-env
    STATUS_API_PORT: "9002"
  depends_on:
    orchestrator:
      condition: service_started
```

# ## Step 3: Build & Test

``` bash
# Build the Docker image (docker-bake.hcl will need update)
docker buildx bake orchestrator-status-api -f docker-bake.hcl --load

# Or build locally
go build -o cmd/orchestrator-status-api/orchestrator-status-api ./cmd/orchestrator-status-api

# Test locally
./cmd/orchestrator-status-api/orchestrator-status-api &
sleep 2
curl http://localhost:9002/api/cascade/status | jq
```

**Time**: \~2 hours (mostly scaffolding + testing)

------------------------------------------------------------------------

# # PHASE 3: Fluxibri Web UI (Weeks 3-4)

# ## What We're Building

A beautiful, responsive Next.js web UI at port 3000 that shows: - Chat
interface - Active backend visualization - Performance metrics - Cascade
status

# ## Technology Stack

-   **Next.js 14** (App Router)
-   **TypeScript**
-   **Tailwind CSS**
-   **Shadcn/ui** (for components)
-   **SWR** or **React Query** (data fetching)

# ## Step 1: Create Next.js Project

``` bash
# Scaffold
cd apps  # (create if not exists)
npx create-next-app@latest fluxibri-web \
  --typescript \
  --tailwind \
  --eslint \
  --app

# Or use the built-in command
yarn create next-app fluxibri-web --typescript --app --tailwind

cd fluxibri-web
```

# ## Step 2: Create API Integration

``` typescript
// apps/fluxibri-web/lib/api.ts
export interface CascadeStatus {
  active_workers: string[]
  selected_tier: string
  fallback_tier: string
  latency_ms: number
}

export async function getCascadeStatus(): Promise<CascadeStatus> {
  const res = await fetch('http://localhost:9002/api/cascade/status')
  return res.json()
}

export async function getWorkerHealth() {
  const res = await fetch('http://localhost:9002/api/workers/health')
  return res.json()
}

export async function chat(message: string, model: string = 'gpt-3.5-turbo') {
  const res = await fetch('http://localhost:8100/v1/chat/completions', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({
      model,
      messages: [{ role: 'user', content: message }],
      stream: true,
    }),
  })
  return res
}
```

# ## Step 3: Create Components

``` typescript
// apps/fluxibri-web/components/ChatInterface.tsx
'use client'

import { useState } from 'react'
import { chat } from '@/lib/api'

export function ChatInterface() {
  const [message, setMessage] = useState('')
  const [responses, setResponses] = useState<string[]>([])

  const handleSend = async () => {
    const res = await chat(message)
    const reader = res.body?.getReader()
    // Handle streaming response
  }

  return (
    <div className="flex flex-col h-screen">
      <div className="flex-1 overflow-auto p-4">
        {/* Messages */}
      </div>
      <div className="p-4 border-t">
        <input
          value={message}
          onChange={(e) => setMessage(e.target.value)}
          placeholder="Type a message..."
          className="w-full p-2 border rounded"
        />
        <button
          onClick={handleSend}
          className="mt-2 bg-blue-500 text-white px-4 py-2 rounded"
        >
          Send
        </button>
      </div>
    </div>
  )
}
```

# ## Step 4: Create Dashboard

``` typescript
// apps/fluxibri-web/components/Dashboard.tsx
'use client'

import { useEffect, useState } from 'react'
import { getCascadeStatus, getWorkerHealth } from '@/lib/api'

export function Dashboard() {
  const [cascade, setCascade] = useState(null)
  const [workers, setWorkers] = useState([])

  useEffect(() => {
    // Poll every 2 seconds
    const interval = setInterval(async () => {
      const c = await getCascadeStatus()
      const w = await getWorkerHealth()
      setCascade(c)
      setWorkers(w.workers)
    }, 2000)

    return () => clearInterval(interval)
  }, [])

  return (
    <div className="p-4">
      <h2 className="text-2xl font-bold mb-4">Cascade Status</h2>
      <div className="grid grid-cols-2 gap-4">
        <div className="p-4 bg-blue-100 rounded">
          <div className="text-sm text-gray-700">Selected Tier</div>
          <div className="text-2xl font-bold">{cascade?.selected_tier}</div>
        </div>
        <div className="p-4 bg-green-100 rounded">
          <div className="text-sm text-gray-700">Active Workers</div>
          <div className="text-2xl font-bold">{workers.length}</div>
        </div>
      </div>
    </div>
  )
}
```

# ## Step 5: Add Docker Support

``` dockerfile
# apps/fluxibri-web/Dockerfile
FROM node:20-alpine AS builder
WORKDIR /app
COPY package*.json ./
RUN npm ci
COPY . .
RUN npm run build

FROM node:20-alpine
WORKDIR /app
COPY --from=builder /app/package*.json ./
COPY --from=builder /app/.next ./.next
COPY --from=builder /app/public ./public
RUN npm ci --only=production
EXPOSE 3000
CMD ["npm", "start"]
```

# ## Step 6: Add to docker-compose.yml

``` yaml
fluxibri-web:
  <<: *fluxibri-service
  image: "${REGISTRY}/fluxibri-web:${TAG}"
  ports:
    - "3000:3000"
  environment:
    NEXT_PUBLIC_API_URL: "http://localhost:9002"
    NEXT_PUBLIC_CHAT_URL: "http://localhost:8100"
  depends_on:
    orchestrator-status-api:
      condition: service_started
```

**Time**: \~2 weeks (iterative development + testing)

------------------------------------------------------------------------

# # EXECUTION TIMELINE

# ## Week 1: Foundation

-   [ ] Update LocalAI to v3.1.0 ✅ (Phase 1)
-   [ ] Start Orchestrator Status API scaffolding
-   [ ] Begin Next.js project setup

# ## Week 2: Integration

-   [ ] Complete Status API implementation
-   [ ] Connect Web UI to Status API
-   [ ] Basic chat interface working

# ## Week 3: Polish

-   [ ] Dashboard visualization
-   [ ] Performance metrics display
-   [ ] Cascade visualization

# ## Week 4: Deployment

-   [ ] Docker build chain working
-   [ ] Full stack tests passing
-   [ ] Merge to main

------------------------------------------------------------------------

# # Quick Reference: Key Files to Modify

    fluxibri_core/
    ├─ deploy/compose/docker-compose.yml
    │  └─ Update LocalAI version (line 251)
    │  └─ Add orchestrator-status-api service
    │  └─ Add fluxibri-web service
    ├─ cmd/
    │  └─ orchestrator-status-api/
    │     └─ main.go (new)
    ├─ apps/
    │  └─ fluxibri-web/
    │     ├─ app/
    │     │  ├─ layout.tsx
    │     │  ├─ chat/
    │     │  │  └─ page.tsx
    │     │  ├─ dashboard/
    │     │  │  └─ page.tsx
    │     │  └─ page.tsx
    │     ├─ components/
    │     │  ├─ ChatInterface.tsx
    │     │  └─ Dashboard.tsx
    │     ├─ lib/
    │     │  └─ api.ts
    │     ├─ package.json
    │     ├─ tsconfig.json
    │     ├─ tailwind.config.ts
    │     └─ Dockerfile
    └─ docker-bake.hcl
       └─ Add orchestrator-status-api build
       └─ Add fluxibri-web build

------------------------------------------------------------------------

# # Success Criteria ✅

# ## Phase 1 (LocalAI Update)

-   [ ] LocalAI v3.1.0 running
-   [ ] All endpoints responding
-   [ ] HTTP backend adapter still working
-   [ ] No breaking changes detected

# ## Phase 2 (Status API)

-   [ ] Status API at port 9002
-   [ ] `/api/cascade/status` returns correct data
-   [ ] `/api/workers/health` shows all backends
-   [ ] `/api/metrics` provides performance data

# ## Phase 3 (Web UI)

-   [ ] Web UI at port 3000 accessible
-   [ ] Chat interface working
-   [ ] Dashboard showing cascade status
-   [ ] Performance metrics live-updating
-   [ ] Beautiful, responsive design

# ## Overall

-   [ ] All three layers working together
-   [ ] LocalAI unchanged (still at port 8080)
-   [ ] Zero maintenance burden (no fork)
-   [ ] Docker build chain clean

------------------------------------------------------------------------

# # Commands to Know

``` bash
# Start full stack with everything
./scripts/quickstart.sh
./fluxibri up --quick

# Check status
docker compose ps | grep -E "(localai|orchestrator|api|web|status)"

# View logs
docker compose logs localai -f
docker compose logs orchestrator-status-api -f
docker compose logs fluxibri-web -f

# Test endpoints
curl http://localhost:8080/v1/models       # LocalAI
curl http://localhost:8100/v1/chat         # API Server
curl http://localhost:9000/api/cascade     # Status API
curl http://localhost:3000                 # Web UI
```

------------------------------------------------------------------------

# # Next Action

**Choose ONE to start immediately:**

1.  **Update LocalAI** (safest, quick win) → Run Phase 1 steps above
2.  **Start Status API** (next logical step) → Scaffold
    `cmd/orchestrator-status-api/`
3.  **Bootstrap Web UI** (most interesting) → Run `create-next-app`
    command

**Recommendation**: Do them in order (1 → 2 → 3), but Phase 1 is
low-risk enough to start TODAY.

------------------------------------------------------------------------

# # Resources

-   LocalAI Docs: https://localai.io
-   LocalAI Releases: https://github.com/mudler/LocalAI/releases
-   Next.js 14 Docs: https://nextjs.org/docs
-   Shadcn/ui: https://ui.shadcn.com
-   Gin Framework: https://gin-gonic.com

------------------------------------------------------------------------

**Status**: Ready to execute. All documentation and strategy in place.
Awaiting user direction on which phase to start.
