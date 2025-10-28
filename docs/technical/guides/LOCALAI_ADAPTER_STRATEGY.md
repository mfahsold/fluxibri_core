# # Overview

**Goal**: Create a Fluxibri-native Web UI that elegantly wraps/extends
LocalAI's WebUI while maintaining 100% compatibility with LocalAI
upstream updates.

**Current State**: - LocalAI v3.0.0 running at `http://localhost:8080` -
Standard LocalAI WebUI available (no Fluxibri features) - HTTP backend
adapter working (Phase 1 & 2 complete)

**Target State**: - Fluxibri Web UI at `http://localhost:3000` (separate
from LocalAI) - LocalAI remains unmodified at `http://localhost:8080` -
Fluxibri UI communicates with: - Orchestrator gRPC (9000) for
cascade/routing info - API Server (8100) for chat completions - LocalAI
(8080) only through standard API calls

# # Architecture: The Three-Layer Model

    ┌─────────────────────────────────────────────────────────────┐
    │  LAYER 1: Fluxibri Web UI (Next.js/React)                  │
    │  Port 3000 - Fluxibri-native features                      │
    │  ├─ Dashboard: Cascade visualization                        │
    │  ├─ Backend selector (LocalAI/Ollama/etc)                  │
    │  ├─ Performance metrics (latency, tokens/sec)              │
    │  ├─ Chat interface with advanced features                  │
    │  └─ Settings & monitoring                                   │
    └─────────────────────────────────────────────────────────────┘
                                ↓
    ┌─────────────────────────────────────────────────────────────┐
    │  LAYER 2: Fluxibri Backend APIs                             │
    │  ├─ Orchestrator gRPC (9000) - Cascade logic                │
    │  ├─ API Server (8100) - Chat completions + streaming       │
    │  └─ Status APIs - Worker health, metrics                    │
    └─────────────────────────────────────────────────────────────┘
                                ↓
    ┌─────────────────────────────────────────────────────────────┐
    │  LAYER 3: Local Models (Unmodified)                         │
    │  ├─ LocalAI (8080) - Standard OpenAI-compatible API        │
    │  ├─ Ollama (11434) - Standard API                          │
    │  └─ Other backends (future)                                 │
    └─────────────────────────────────────────────────────────────┘

# # Why NOT Fork LocalAI?

# ## ❌ Problems with Forking:

1.  Maintenance burden (merge conflicts with upstream)
2.  No automatic updates (security patches lag)
3.  Duplicated effort (we don't maintain a UI framework)
4.  Confusion (users don't know which version to use)
5.  Lost LocalAI features (new UI improvements)

# ## ✅ Benefits of Adapter Pattern:

1.  **Zero fork maintenance** - LocalAI updates automatically work
2.  **Clean separation** - Fluxibri features in separate layer
3.  **Easy updates** - Just bump LocalAI image version
4.  **User choice** - Users can use LocalAI UI OR Fluxibri UI
5.  **Focused development** - We build features, not UI infrastructure

# # Implementation Strategy

# ## Phase 1: Scaffold Next.js Fluxibri Web UI

**Technology Stack**: - **Frontend**: Next.js 14 (App Router) +
TypeScript + Tailwind CSS - **State Management**: TanStack Query (for
API polling) + Zustand - **gRPC Integration**: `@grpc-web/grpc-web` or
REST wrapper - **Real-time**: WebSocket for streaming responses -
**Deployment**: Docker container in docker-compose.yml

**Project Structure**:

    fluxibri-web/
    ├── app/
    │   ├── layout.tsx              # Root layout
    │   ├── page.tsx                # Home / Chat
    │   ├── dashboard/              # Cascade visualization
    │   ├── settings/               # Configuration
    │   └── api/                    # API routes (Optional gRPC wrapper)
    ├── components/
    │   ├── Chat/                   # Chat interface
    │   ├── Dashboard/              # Metrics & status
    │   ├── BackendSelector/        # Tier/backend choice
    │   └── shared/                 # Common components
    ├── lib/
    │   ├── api.ts                  # API client (calls orchestrator:9000, api_server:8100)
    │   ├── grpc.ts                 # gRPC client setup
    │   └── types.ts                # TypeScript types
    ├── public/                     # Static assets
    ├── Dockerfile                  # Production image
    ├── next.config.ts              # Next.js config
    └── package.json

# ## Phase 2: API Integration Layer

**Orchestrator gRPC → Web UI Translation**:

Since gRPC doesn't work directly in browsers (needs gRPC-Web), options:

**Option A: REST Wrapper (Recommended)** - Create small REST API service
that wraps Orchestrator gRPC - Located in new `cmd/api_wrapper/`
service - Returns JSON for: - Current cascade status - Active workers -
Performance metrics - Worker health

**Option B: gRPC-Web** - Use `grpcweb-client` in Next.js - More complex,
but native gRPC - Lower latency

**Recommended: Option A** (simpler, more maintainable)

# ## Phase 3: Key Features

# ### 1. **Cascade Visualization Dashboard**

    Active Query: "What is machine learning?"

    ┌─────────────────────────────────────────────────┐
    │ Tier Selection: big → small (fallback) → micro │
    ├─────────────────────────────────────────────────┤
    │ ✅ http-localai-big (tier: big)                 │
    │    Model: gpt-3.5-turbo                         │
    │    Status: Healthy (last heartbeat: 2s ago)     │
    │    Latency: 1.2s | Tokens/sec: 45 | TTFT: 850ms│
    │                                                  │
    │ ⏭️  Fallback: http-ollama-small (not used)     │
    │    Model: qwen2.5:0.5b                          │
    │    Status: Healthy (standby)                    │
    └─────────────────────────────────────────────────┘

# ### 2. **Performance Metrics**

-   Real-time latency monitoring
-   Tokens per second
-   Time-to-first-token (TTFT)
-   Backend utilization
-   Failure rate & retry count

# ### 3. **Backend Selector**

-   Manual tier selection override
-   Backend selection logic
-   Energy mode: Eco / Power / Performance / Turbo
-   Advanced: confidence threshold, web research toggle

# ### 4. **Chat Interface**

-   Standard chat + advanced options
-   Stream responses (SSE from API server)
-   Show which backend processed query
-   Cascade fallback visualization
-   Web research results (if enabled)

# ## Phase 4: Docker Integration

**New Service in docker-compose.yml**:

``` yaml
fluxibri-web:
  image: localhost:5000/fluxibri-web:${TAG}
  ports:
    - "3000:3000"
  environment:
    NEXT_PUBLIC_API_URL: "http://localhost:8100"
    NEXT_PUBLIC_ORCHESTRATOR_URL: "http://localhost:9000"  # REST wrapper
    NEXT_PUBLIC_GRPC_WEB_URL: "http://localhost:8101"      # gRPC-Web wrapper (optional)
  depends_on:
    - api_server
    - orchestrator
```

**Dockerfile**:

``` dockerfile
# Build stage
FROM node:20-alpine AS builder
WORKDIR /app
COPY package*.json ./
RUN npm ci
COPY . .
RUN npm run build

# Runtime stage
FROM node:20-alpine
WORKDIR /app
COPY --from=builder /app/.next ./.next
COPY --from=builder /app/public ./public
COPY --from=builder /app/node_modules ./node_modules
COPY --from=builder /app/package.json ./
EXPOSE 3000
CMD ["npm", "run", "start"]
```

# # Implementation Roadmap

# ## Week 1: Foundation

-   [ ] Create `fluxibri-web/` project (Next.js scaffold)
-   [ ] Set up TypeScript + Tailwind CSS
-   [ ] Create API client library (talks to orchestrator + api_server)
-   [ ] Basic chat interface

# ## Week 2: Integration

-   [ ] Orchestrator REST wrapper (or gRPC-Web)
-   [ ] Dashboard component with cascade visualization
-   [ ] Real-time status updates
-   [ ] Backend/tier selector UI

# ## Week 3: Advanced Features

-   [ ] Performance metrics display
-   [ ] Energy mode selector
-   [ ] Web research integration
-   [ ] Settings panel

# ## Week 4: Deployment & Polish

-   [ ] Docker image build & push
-   [ ] docker-compose.yml integration
-   [ ] Performance optimization
-   [ ] Documentation & user guide

# # Key Design Principles

# ## 1. **Upstream Compatibility**

-   LocalAI remains COMPLETELY untouched
-   All Fluxibri features in separate UI (port 3000)
-   Users can choose: LocalAI UI (8080) OR Fluxibri UI (3000)

# ## 2. **Clean API Boundaries**

-   Fluxibri Web only calls:
    - API Server (8100) for completions
    - Orchestrator REST wrapper for metrics
    - Never directly modifies LocalAI config/models
-   This makes it easy to point at any OpenAI-compatible backend

# ## 3. **Minimal Dependencies**

-   No heavy frameworks (avoid Django, FastAPI for now)
-   Next.js is lightweight and familiar to most teams
-   Can easily swap UI framework later if needed

# ## 4. **Real-time Streaming**

-   Chat responses stream (SSE from API server)
-   Metrics update every 2-5 seconds
-   Cascade changes reflected immediately

# # LocalAI Version Management

``` bash
# Current version in docker-compose.yml
image: localai/localai:v3.0.0

# To update to latest when available:
# 1. Update .env or docker-compose.yml
# 2. Run: docker compose pull && docker compose up -d
# 3. Test: curl http://localhost:8080/v1/models
# 4. Fluxibri Web automatically works (no code changes)
```

**Why this works**: Fluxibri Web talks through standardized
OpenAI-compatible API (`/v1/chat/completions`), which LocalAI guarantees
compatibility with.

# # File Changes Required

# ## New Files to Create:

    fluxibri-web/                          (new Next.js project)
    ├── app/, components/, lib/, public/
    ├── Dockerfile
    ├── package.json
    └── next.config.ts

    docs/how-to/web-ui/                    (new documentation)
    ├── QUICK_START.md
    ├── ARCHITECTURE.md
    └── CUSTOMIZATION.md

    cmd/orchestrator-rest-wrapper/         (optional, if gRPC-Web not used)
    ├── main.go
    ├── routes.go
    └── models.go

# ## Modified Files:

    deploy/compose/docker-compose.yml      (add fluxibri-web service)
    .github/copilot-instructions.md        (update with web UI guidance)
    CHANGELOG.md                           (document web UI phase)

# # Quick Start: Development

``` bash
# 1. Scaffold project
cd fluxibri-web
npm install next@latest react react-dom

# 2. Run dev server
npm run dev

# 3. Open http://localhost:3000
# Should see chat interface connecting to orchestrator:9000 & api_server:8100
```

# # Success Criteria

-   ✅ Web UI at port 3000 with chat interface
-   ✅ Cascade visualization shows active backend
-   ✅ Performance metrics displayed in real-time
-   ✅ Backend/tier selector works
-   ✅ LocalAI at port 8080 unchanged (can still use standard UI)
-   ✅ Queries route correctly through orchestrator
-   ✅ Energy mode selector changes behavior
-   ✅ Zero fork maintenance needed (upstream updates work)

# # References

-   LocalAI GitHub: https://github.com/mudler/LocalAI
-   LocalAI WebUI: https://github.com/mudler/LocalAI-WebUI (for
    reference, not forking)
-   Next.js Docs: https://nextjs.org/docs
-   gRPC-Web: https://github.com/grpc/grpc-web
-   OpenAI API Spec: https://platform.openai.com/docs/api-reference
