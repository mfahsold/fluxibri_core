# Phase 1 MVP - Implementation Roadmap

# # 📊 Overall Status

**Completed:** 1/6 Fixes (Fix #4: Energy → Scheduler) **In Progress:**
1/6 Fixes (Fix #1: Metadata Always-Present) **Not Started:** 4/6 Fixes
**Total Estimated Time:** 6-7 hours **Current Velocity:** \~1 fix/hour

------------------------------------------------------------------------

# # ✅ Fix #1: Metadata Always-Present (30 min)

**Status:** 50% Complete (Proto done, wiring remaining) **Effort:** 30
minutes **Owner:** API + Orchestrator layer

# ## **What's Done**

``` protobuf
// Already in grpc_api.proto
message fluxibri_metadata {
  int32 energy_used_mw_s = 7;
  string tier_selected = 8;
  bool energy_constrained = 9;
}
```

# ## **What's Remaining**

**1. Orchestrator Response Wrapper** (10 min)

``` go
// pkg/orchestrator/server.go
type ResponseWithMetadata struct {
  Response string              `json:"response"`
  Metadata *FluxibriMetadata   `json:"fluxibri_metadata"`
}

type FluxibriMetadata struct {
  WorkerID           string `json:"worker_id"`
  Tier               string `json:"tier_selected"`
  EnergyUsedMwS      int32  `json:"energy_used_mw_s"`
  EnergyConstrained  bool   `json:"energy_constrained"`
  SteeringApplied    bool   `json:"steering_applied"`
  SteeringAdjusted   bool   `json:"steering_adjusted"`
  ResponseTimeMs     int32  `json:"response_time_ms"`
  ModelName          string `json:"model_name"`
}

func (s *Server) executeQuery(ctx context.Context, query string, docCount int) (*ResponseWithMetadata, error) {
  start := time.Now()

  // Execute query
  response, workerID := s.routeAndExecute(ctx, query, docCount)

  // Build metadata (ALWAYS)
  meta := &FluxibriMetadata{
    WorkerID:          workerID,
    Tier:              extractTierFromContext(ctx),
    EnergyUsedMwS:     estimateEnergyUsed(ctx),
    EnergyConstrained: wasEnergyConstrained(ctx),
    SteeringApplied:   wasSteering Applied(ctx),
    ResponseTimeMs:    int32(time.Since(start).Milliseconds()),
    ModelName:         s.modelName,
  }

  return &ResponseWithMetadata{
    Response: response,
    Metadata: meta,
  }, nil
}
```

**2. API Server Response Conversion** (10 min)

``` go
// cmd/api_server/main.go
func (srv *APIServer) Ask(req *pb.QueryRequest) (*pb.QueryResponse, error) {
  // Execute query with metadata wrapper
  result, err := srv.orch.executeQuery(ctx, req.Query, req.DocCount)
  if err != nil {
    return nil, err
  }

  // Convert to proto response (ALWAYS include metadata)
  return &pb.QueryResponse{
    Response: result.Response,
    Metadata: convertMetadataToProto(result.Metadata),  // NEW
  }, nil
}

func convertMetadataToProto(meta *FluxibriMetadata) *pb.FluxibriMetadata {
  return &pb.FluxibriMetadata{
    WorkerId:          meta.WorkerID,
    TierSelected:      meta.Tier,
    EnergyUsedMwS:     meta.EnergyUsedMwS,
    EnergyConstrained: meta.EnergyConstrained,
    SteeringApplied:   meta.SteeringApplied,
    ResponseTimeMs:    meta.ResponseTimeMs,
    ModelName:         meta.ModelName,
  }
}
```

**3. Test Coverage** (10 min)

``` go
// pkg/orchestrator/server_test.go
func TestMetadataAlwaysPresent(t *testing.T) {
  testCases := []struct {
    name     string
    query    string
    docCount int
  }{
    {"simple query", "hello", 0},
    {"complex query", "explain quantum computing", 10},
    {"empty query", "", 0},
  }

  for _, tc := range testCases {
    t.Run(tc.name, func(t *testing.T) {
      resp, err := srv.executeQuery(ctx, tc.query, tc.docCount)

      assert.NoError(t, err)
      assert.NotNil(t, resp.Metadata)
      assert.NotEmpty(t, resp.Metadata.WorkerID)
      assert.NotEmpty(t, resp.Metadata.Tier)
      assert.Greater(t, resp.Metadata.ResponseTimeMs, int32(0))
    })
  }
}
```

**Checklist:** - \[ \] Add FluxibriMetadata struct - \[ \] Update
executeQuery() to build metadata - \[ \] Convert metadata to proto in
API server - \[ \] Add test coverage - \[ \] Validate backward
compatibility

------------------------------------------------------------------------

# # ✅ Fix #2: Structured Errors (1 hour)

**Status:** Not Started **Effort:** 1 hour **Owner:** Orchestrator + API
layer

# ## **1. Error Enum** (15 min)

``` go
// pkg/orchestrator/errors.go
package orchestrator

const (
  // Energy-related errors
  ErrCodeEnergyInsufficient = "energy_insufficient"

  // Steering-related errors
  ErrCodeSteeringVectorNotFound = "steering_vector_not_found"
  ErrCodeSteeringApplicationFailed = "steering_application_failed"
  ErrCodeLayerRangeInvalid = "layer_range_invalid"

  // Worker-related errors
  ErrCodeWorkerUnavailable = "worker_unavailable"
  ErrCodeWorkerMetadataInvalid = "worker_metadata_invalid"
  ErrCodeWorkerTierNotFound = "worker_tier_not_found"

  // Query-related errors
  ErrCodeQueryTimeout = "query_timeout"
  ErrCodeQueryInvalid = "query_invalid"
  ErrCodeDocCountExceeded = "doc_count_exceeded"
)

type ErrorDetails struct {
  Code       string                 `json:"code"`
  Message    string                 `json:"message"`
  HTTPStatus int                    `json:"status"`
  Timestamp  string                 `json:"timestamp"`
  TraceID    string                 `json:"trace_id,omitempty"`
  Details    map[string]interface{} `json:"details,omitempty"`
}
```

**2. Error Builders** (15 min)

``` go
// pkg/orchestrator/errors.go
func NewEnergyInsufficientError(energyPercent int32, required int32) error {
  return &ErrorDetails{
    Code:       ErrCodeEnergyInsufficient,
    Message:    fmt.Sprintf("Insufficient energy: %d%% available, %d%% required", energyPercent, required),
    HTTPStatus: 429,  // Too Many Requests / Service Unavailable
    Timestamp:  time.Now().UTC().Format(time.RFC3339),
    Details: map[string]interface{}{
      "available": energyPercent,
      "required":  required,
      "action":    "retry when energy > 30%",
    },
  }
}

func NewWorkerUnavailableError(tier string) error {
  return &ErrorDetails{
    Code:       ErrCodeWorkerUnavailable,
    Message:    fmt.Sprintf("No workers available for tier '%s'", tier),
    HTTPStatus: 503,  // Service Unavailable
    Timestamp:  time.Now().UTC().Format(time.RFC3339),
    Details: map[string]interface{}{
      "requested_tier": tier,
      "action":        "retry in 5 seconds",
    },
  }
}

func NewSteeringApplicationFailedError(reason string) error {
  return &ErrorDetails{
    Code:       ErrCodeSteeringApplicationFailed,
    Message:    fmt.Sprintf("Steering vector application failed: %s", reason),
    HTTPStatus: 500,  // Internal Server Error
    Timestamp:  time.Now().UTC().Format(time.RFC3339),
    Details: map[string]interface{}{
      "reason":      reason,
      "action":      "retry with simplified query",
      "fallback":    "response generated without steering",
    },
  }
}
```

**3. Graceful Degradation** (15 min)

``` go
// pkg/orchestrator/server.go
func (s *Server) Query(ctx context.Context, query string, docCount int,
                       energySignals *pb.EnergySignals) (*pb.QueryResponse, error) {

  // Check energy threshold (return error if below minimum)
  if energySignals.EnergyPercent < 10 {
    err := NewEnergyInsufficientError(energySignals.EnergyPercent, 10)
    return nil, err
  }

  // Attempt to find suitable workers
  worker, err := s.findWorker(ctx, tier)
  if err != nil {
    // Graceful degradation: try fallback tier
    fallbackTier := downgradeTier(tier)
    worker, fallbackErr := s.findWorker(ctx, fallbackTier)

    if fallbackErr != nil {
      // No workers available
      return nil, NewWorkerUnavailableError(tier)
    }

    // Log fallback
    logger.Infow("[WORKER_FALLBACK]",
      "original_tier", tier,
      "fallback_tier", fallbackTier)
  }

  // Continue with query
  response := s.executeOnWorker(ctx, query, worker)
  return response, nil
}
```

**4. HTTP Response Formatting** (15 min)

``` go
// cmd/api_server/main.go
func (srv *APIServer) Ask(req *pb.QueryRequest) (*pb.QueryResponse, error) {
  resp, err := srv.orch.Query(ctx, req.Query, req.DocCount, req.EnergySignals)

  if err != nil {
    // Convert to RFC 7807 Problem Details
    errDetails := err.(*orchestrator.ErrorDetails)

    // Log error with trace ID
    traceID := uuid.New().String()
    errDetails.TraceID = traceID
    logger.Warnw("[QUERY_ERROR]",
      "error_code", errDetails.Code,
      "trace_id", traceID,
      "http_status", errDetails.HTTPStatus)

    // Return structured error response
    // (HTTP handler sets status code to errDetails.HTTPStatus)
    return nil, fmt.Errorf("error_%s: %s", errDetails.Code, errDetails.Message)
  }

  return resp, nil
}

// HTTP Error Handler
func (srv *APIServer) handleError(w http.ResponseWriter, err error) {
  if errDetails, ok := err.(*orchestrator.ErrorDetails); ok {
    w.Header().Set("Content-Type", "application/problem+json")
    w.WriteHeader(errDetails.HTTPStatus)
    json.NewEncoder(w).Encode(errDetails)
  } else {
    // Generic 500 error
    w.WriteHeader(http.StatusInternalServerError)
    json.NewEncoder(w).Encode(map[string]interface{}{
      "code":    "internal_error",
      "message": "An unexpected error occurred",
    })
  }
}
```

**5. Test Coverage** (Not counted in time)

``` go
// pkg/orchestrator/errors_test.go
func TestErrorBuilders(t *testing.T) {
  tests := []struct {
    name           string
    err            error
    expectedCode   string
    expectedStatus int
  }{
    {
      name:           "Energy insufficient",
      err:            NewEnergyInsufficientError(5, 30),
      expectedCode:   "energy_insufficient",
      expectedStatus: 429,
    },
    {
      name:           "Worker unavailable",
      err:            NewWorkerUnavailableError("big"),
      expectedCode:   "worker_unavailable",
      expectedStatus: 503,
    },
  }

  for _, tt := range tests {
    t.Run(tt.name, func(t *testing.T) {
      errDetails := tt.err.(*orchestrator.ErrorDetails)
      assert.Equal(t, tt.expectedCode, errDetails.Code)
      assert.Equal(t, tt.expectedStatus, errDetails.HTTPStatus)
    })
  }
}
```

**Checklist:** - \[ \] Create error enum - \[ \] Implement error
builders - \[ \] Add graceful degradation logic - \[ \] Format HTTP
responses (RFC 7807) - \[ \] Add test coverage - \[ \] Update error
handling in API server

------------------------------------------------------------------------

# # ✅ Fix #3: Admin Dashboard MVP (2 hours)

**Status:** Not Started **Effort:** 2 hours **Owner:** New HTTP server +
API layer

# ## **1. HTTP Server Setup** (20 min)

``` go
// cmd/admin_server/main.go (NEW)
package main

import (
  "net/http"
  "github.com/fluxibri_core/pkg/discovery"
  "github.com/fluxibri_core/pkg/orchestrator"
)

type AdminServer struct {
  discovery *discovery.RedisRegistry
  orch      *orchestrator.Server
  logger    *zap.Logger
}

func NewAdminServer(disc *discovery.RedisRegistry, orch *orchestrator.Server) *AdminServer {
  return &AdminServer{
    discovery: disc,
    orch:      orch,
    logger:    logger.New(),
  }
}

func (as *AdminServer) Start(listenAddr string) error {
  router := http.NewServeMux()

  // Worker list endpoint
  router.HandleFunc("/admin/workers", as.handleWorkersList)

  // Energy status endpoint
  router.HandleFunc("/admin/energy-status", as.handleEnergyStatus)

  // Health check
  router.HandleFunc("/admin/health", as.handleHealth)

  as.logger.Infow("Admin server starting", "addr", listenAddr)
  return http.ListenAndServe(listenAddr, router)
}

func (as *AdminServer) handleWorkersList(w http.ResponseWriter, r *http.Request) {
  // Implementation below
}

func (as *AdminServer) handleEnergyStatus(w http.ResponseWriter, r *http.Request) {
  // Implementation below
}

func (as *AdminServer) handleHealth(w http.ResponseWriter, r *http.Request) {
  w.Header().Set("Content-Type", "application/json")
  w.WriteHeader(http.StatusOK)
  json.NewEncoder(w).Encode(map[string]string{"status": "healthy"})
}
```

# ## **2. Workers Endpoint** (30 min)

``` go
// cmd/admin_server/main.go
type WorkerInfo struct {
  ID              string            `json:"id"`
  Tier            string            `json:"tier"`
  Address         string            `json:"address"`
  Port            int               `json:"port"`
  Metadata        map[string]string `json:"metadata"`
  IsHealthy       bool              `json:"is_healthy"`
  LastHeartbeat   string            `json:"last_heartbeat"`
  RequestsTotal   int64             `json:"requests_total"`
  RequestsFailed  int64             `json:"requests_failed"`
  AvgResponseMs   float32           `json:"avg_response_ms"`
}

func (as *AdminServer) handleWorkersList(w http.ResponseWriter, r *http.Request) {
  // Query Redis for worker registry
  workers, err := as.discovery.GetAllServices(r.Context(), "worker")
  if err != nil {
    http.Error(w, "Failed to fetch workers", http.StatusInternalServerError)
    return
  }

  // Transform to response format
  workerInfos := make([]WorkerInfo, len(workers))
  for i, worker := range workers {
    // Get health status
    isHealthy := as.isWorkerHealthy(r.Context(), worker.ID)

    // Get metrics from Prometheus
    metrics := as.getWorkerMetrics(worker.ID)

    workerInfos[i] = WorkerInfo{
      ID:             worker.ID,
      Tier:           worker.Metadata["tier"],
      Address:        worker.Addr,
      Port:           worker.Port,
      Metadata:       worker.Metadata,
      IsHealthy:      isHealthy,
      LastHeartbeat:  worker.UpdatedAt,
      RequestsTotal:  metrics.Total,
      RequestsFailed: metrics.Failed,
      AvgResponseMs:  metrics.AvgResponseMs,
    }
  }

  // Return JSON response
  w.Header().Set("Content-Type", "application/json")
  json.NewEncoder(w).Encode(workerInfos)
}

func (as *AdminServer) isWorkerHealthy(ctx context.Context, workerID string) bool {
  // Ping worker's /health endpoint
  client := http.Client{Timeout: 2 * time.Second}
  resp, err := client.Get(fmt.Sprintf("http://%s:PORT/health", workerID))
  if err != nil {
    return false
  }
  defer resp.Body.Close()
  return resp.StatusCode == http.StatusOK
}

func (as *AdminServer) getWorkerMetrics(workerID string) WorkerMetrics {
  // Query Prometheus for worker metrics
  // (Implementation depends on Prometheus client)
  return WorkerMetrics{
    Total:        100,
    Failed:       2,
    AvgResponseMs: 250.5,
  }
}

type WorkerMetrics struct {
  Total        int64
  Failed       int64
  AvgResponseMs float32
}
```

# ## **3. Energy Status Endpoint** (30 min)

``` go
// cmd/admin_server/main.go
type EnergyStatus struct {
  GlobalEnergyPercent float32  `json:"global_energy_percent"`
  PowerMode           string   `json:"power_mode"`
  EnergyBudgetMwS     int32    `json:"energy_budget_mw_s"`
  EnergyUsedMwS       int32    `json:"energy_used_mw_s"`
  EstimatedTimeMs     int32    `json:"estimated_time_ms"`
  WorkersInEcoMode    int      `json:"workers_in_eco_mode"`
  WorkersFullPower    int      `json:"workers_full_power"`
  TopConsumers        []string `json:"top_consumers"`
}

func (as *AdminServer) handleEnergyStatus(w http.ResponseWriter, r *http.Request) {
  // Aggregate energy metrics
  status := EnergyStatus{
    GlobalEnergyPercent: as.getGlobalEnergyPercent(),
    PowerMode:           as.getGlobalPowerMode(),
    EnergyBudgetMwS:     as.getEnergyBudget(),
    EnergyUsedMwS:       as.getEnergyUsed(),
    EstimatedTimeMs:     as.estimateRemainTime(),
  }

  // Count workers by mode
  workers, _ := as.discovery.GetAllServices(r.Context(), "worker")
  for _, w := range workers {
    if w.Metadata["power_mode"] == "eco" {
      status.WorkersInEcoMode++
    } else {
      status.WorkersFullPower++
    }
  }

  // Get top consumers
  status.TopConsumers = as.getTopEnergyConsumers(5)

  w.Header().Set("Content-Type", "application/json")
  json.NewEncoder(w).Encode(status)
}

func (as *AdminServer) getGlobalEnergyPercent() float32 {
  // Query from orchestrator or Prometheus
  val := viper.GetFloat32("ENERGY_PERCENT")
  return val
}

func (as *AdminServer) getGlobalPowerMode() string {
  return viper.GetString("POWER_MODE")
}

func (as *AdminServer) getEnergyBudget() int32 {
  return int32(viper.GetInt("ENERGY_BUDGET_MW_S"))
}

func (as *AdminServer) getEnergyUsed() int32 {
  // Sum from Prometheus metric: orchestrator_energy_used_mw_s
  return int32(0)  // Placeholder
}

func (as *AdminServer) estimateRemainTime() int32 {
  used := as.getEnergyUsed()
  budget := as.getEnergyBudget()

  if used == 0 {
    return 0
  }

  timeMs := (budget - used) / (used / 1000)
  return timeMs
}

func (as *AdminServer) getTopEnergyConsumers(limit int) []string {
  // Query Prometheus for top workers by energy consumption
  return []string{}  // Placeholder
}
```

# ## **4. Main Setup** (20 min)

``` go
// cmd/orchestrator/main.go (UPDATE)
func main() {
  // ... existing setup

  // Start main orchestrator server
  go orchServer.Start(":9000")

  // NEW: Start admin server
  adminServer := admin.NewAdminServer(discoveryReg, orchServer)
  go adminServer.Start(":9001")

  // ... rest of main
}
```

# ## **5. Configuration** (10 min)

``` bash
# .env additions
ADMIN_SERVER_ENABLED=1
ADMIN_SERVER_PORT=9001
ADMIN_SERVER_TLS=0  # No TLS for MVP
```

**Checklist:** - \[ \] Create admin_server/main.go - \[ \] Implement
/admin/workers endpoint - \[ \] Implement /admin/energy-status
endpoint - \[ \] Add health check endpoint - \[ \] Integrate with main
orchestrator startup - \[ \] Add configuration options - \[ \] Create
integration tests

------------------------------------------------------------------------

# # ✅ Fix #5: Worker Discovery Fallback (1 hour)

**Status:** Not Started **Effort:** 1 hour **Owner:** Discovery +
Metadata layer

# ## **1. Enhanced ServiceNode** (15 min)

``` go
// pkg/discovery/registry.go (UPDATE)
type ServiceNode struct {
  ID          string            `json:"id"`
  Service     string            `json:"service"`
  Addr        string            `json:"addr"`
  Port        int               `json:"port"`
  Metadata    map[string]string `json:"metadata"`
  UpdatedAt   string            `json:"updated_at"`
  // NEW: Capability fields (extracted from metadata for performance)
  Tier        string            `json:"-"`
  MaxLayers   int               `json:"-"`
  SteeringCap bool              `json:"-"`
  EnergyType  string            `json:"-"`  // cpu, gpu, hybrid
}

func (sn *ServiceNode) ExtractCapabilities() {
  sn.Tier = sn.Metadata["tier"]
  sn.MaxLayers, _ = strconv.Atoi(sn.Metadata["max_layers"])
  sn.SteeringCap = sn.Metadata["steering_capable"] == "true"
  sn.EnergyType = sn.Metadata["compute_type"]
}
```

# ## **2. Filter Methods** (20 min)

``` go
// pkg/discovery/registry.go (NEW)
func (r *RedisRegistry) FilterByMetadata(ctx context.Context,
                                        filters map[string]string) ([]*ServiceNode, error) {
  // Get all services
  services, err := r.GetAllServices(ctx, "worker")
  if err != nil {
    return nil, err
  }

  // Apply filters
  var matched []*ServiceNode
  for _, svc := range services {
    svc.ExtractCapabilities()

    if r.matchesFilters(svc, filters) {
      matched = append(matched, svc)
    }
  }

  return matched, nil
}

func (r *RedisRegistry) matchesFilters(svc *ServiceNode, filters map[string]string) bool {
  for key, value := range filters {
    switch key {
    case "tier":
      if svc.Tier != value {
        return false
      }
    case "steering_capable":
      if (svc.SteeringCap && value != "true") || (!svc.SteeringCap && value == "true") {
        return false
      }
    case "min_layers":
      minLayers, _ := strconv.Atoi(value)
      if svc.MaxLayers < minLayers {
        return false
      }
    case "compute_type":
      if svc.EnergyType != value {
        return false
      }
    }
  }
  return true
}

// Helper: Filter by single criteria
func (r *RedisRegistry) FilterByTier(ctx context.Context, tier string) ([]*ServiceNode, error) {
  return r.FilterByMetadata(ctx, map[string]string{"tier": tier})
}

func (r *RedisRegistry) FilterByCapability(ctx context.Context, cap string) ([]*ServiceNode, error) {
  return r.FilterByMetadata(ctx, map[string]string{"steering_capable": "true"})
}

func (r *RedisRegistry) FilterByMinLayers(ctx context.Context, minLayers int) ([]*ServiceNode, error) {
  return r.FilterByMetadata(ctx, map[string]string{"min_layers": strconv.Itoa(minLayers)})
}
```

# ## **3. Fallback Selection** (15 min)

``` go
// pkg/orchestrator/scheduler.go (UPDATE or NEW)
func (s *Scheduler) SelectWorker(ctx context.Context, tier string,
                                 steering bool) (*discovery.ServiceNode, error) {

  // Primary: Try to find worker with requested tier
  workers, err := s.discovery.FilterByTier(ctx, tier)
  if err == nil && len(workers) > 0 {
    return workers[0], nil
  }

  logger.Infow("[WORKER_SELECTION_FALLBACK]",
    "requested_tier", tier,
    "reason", "no_workers_available")

  // Fallback 1: Try downgrades tier
  fallbackTier := downgradeTier(tier)
  if fallbackTier != tier {
    workers, _ := s.discovery.FilterByTier(ctx, fallbackTier)
    if len(workers) > 0 {
      logger.Infow("[WORKER_FALLBACK_TIER]",
        "from", tier,
        "to", fallbackTier)
      return workers[0], nil
    }
  }

  // Fallback 2: Accept any available worker
  workers, _ := s.discovery.GetAllServices(ctx, "worker")
  if len(workers) > 0 {
    logger.Warnw("[WORKER_FALLBACK_ANY]",
      "requested_tier", tier,
      "selected", workers[0].ID)
    return workers[0], nil
  }

  // No workers available
  return nil, fmt.Errorf("no workers available (tried tiers: %s, %s, any)",
    tier, fallbackTier)
}

func downgradeTier(tier string) string {
  switch tier {
  case "big":
    return "small"
  case "small":
    return "micro"
  default:
    return tier
  }
}
```

# ## **4. Worker Registration** (10 min)

``` go
// pkg/simpleworker/simpleworker.go (UPDATE)
func (w *SimpleWorker) Register(ctx context.Context, registry *discovery.RedisRegistry) error {
  instance := discovery.Instance{
    Service: "worker",
    ID:      w.ID,
    Addr:    w.Addr,
    Port:    w.Port,
    Metadata: map[string]string{
      "tier":               w.Tier,
      "max_layers":         strconv.Itoa(w.MaxLayers),
      "steering_capable":   fmt.Sprintf("%v", w.SteeringCapable),
      "compute_type":       w.ComputeType,  // cpu, gpu, hybrid
      "energy_profile":     w.EnergyProfile,
      "version":            w.Version,
    },
  }

  return registry.Register(ctx, instance)
}
```

**Checklist:** - \[ \] Add capability extraction to ServiceNode - \[ \]
Implement FilterByMetadata() - \[ \] Add helper filter methods - \[ \]
Implement fallback selection logic - \[ \] Update worker registration -
\[ \] Add test coverage for fallback scenarios

------------------------------------------------------------------------

# # ✅ Fix #6: Config Hierarchy Docs (30 min)

**Status:** Not Started **Effort:** 30 minutes **Owner:** Documentation

# ## **1. New Env Variables Reference** (15 min)

Create: `docs/technical/guides/Config_Energy_Signals.md`

``` markdown
# Energy Signals Configuration

# # Overview

Energy signals allow clients to communicate device energy state to Fluxibri.
The system uses these signals to adjust tier selection, backend choices, and parallelism.

# # HTTP Headers

# ## X-Energy-Percent
- **Type:** float (0.0-100.0)
- **Default:** 100.0 (unlimited power assumed)
- **Example:** `X-Energy-Percent: 25`
- **Usage:** Device battery percentage or power budget

# ## X-Power-Mode
- **Type:** string
- **Values:** `eco`, `balanced`, `performance`
- **Default:** `balanced`
- **Example:** `X-Power-Mode: eco`
- **Usage:** Device power mode preference

# ## X-Energy-Budget
- **Type:** integer (mW·s)
- **Default:** 10000
- **Example:** `X-Energy-Budget: 5000`
- **Usage:** Maximum energy allowed for this query

# # Environment Variables

# ## ENERGY_PERCENT
- **Type:** float (0-100)
- **Default:** 100
- **Scope:** Server-wide
- **Usage:** Global energy constraint if headers not provided

# ## POWER_MODE
- **Type:** string (eco|balanced|performance)
- **Default:** balanced
- **Scope:** Server-wide
- **Usage:** Default power mode for queries

# ## ENERGY_BUDGET_MW_S
- **Type:** integer
- **Default:** 10000
- **Scope:** Server-wide
- **Usage:** Default energy budget per query

# # Proto Fields

```protobuf
message EnergySignals {
  float energy_percent = 1;
  string power_mode = 2;
  int32 energy_budget_mw_s = 3;
}

message QueryRequest {
  string query = 1;
  int32 doc_count = 2;
  EnergySignals energy_signals = 3;
}

message fluxibri_metadata {
  int32 energy_used_mw_s = 7;
  string tier_selected = 8;
  bool energy_constrained = 9;
}
```

# # Examples

# ## Low Battery Query

``` bash
curl -X POST http://localhost:8100/ask \
  -H "X-Energy-Percent: 15" \
  -H "X-Power-Mode: eco" \
  -H "X-Energy-Budget: 2000" \
  -d '{"query":"hello"}'
```

Response:

``` json
{
  "response": "Hello! How can I help?",
  "fluxibri_metadata": {
    "tier_selected": "micro",
    "energy_used_mw_s": 1500,
    "energy_constrained": true
  }
}
```

# ## High Power Query

``` bash
curl -X POST http://localhost:8100/ask \
  -H "X-Energy-Percent: 95" \
  -H "X-Power-Mode: performance" \
  -H "X-Energy-Budget: 20000" \
  -d '{"query":"explain quantum computing in detail"}'
```

Response:

``` json
{
  "response": "Quantum computing uses quantum mechanical phenomena...",
  "fluxibri_metadata": {
    "tier_selected": "big",
    "energy_used_mw_s": 18000,
    "energy_constrained": false
  }
}
```

# # Behavior Matrix

  Energy %   Power Mode    Expected Tier   Backend              Parallel Workers
  ---------- ------------- --------------- -------------------- ------------------
  \<10%      any           micro           CPU                  1
  10-30%     eco           small           CPU                  1-2
  30-70%     balanced      small           CPU                  2-3
  70%+       balanced      big             GPU (if available)   3-5
  70%+       performance   big             GPU                  5

# # Phase 2 Roadmap

-   [ ] Data-driven heuristics (collect metrics from Phase 1)
-   [ ] User-configurable priority mode (ENERGY_PRIORITY_MODE)
-   [ ] Real-time energy budget adjustments
-   [ ] Per-query energy accounting

# # Migration Guide

For existing clients: 1. No changes required (backward compatible) 2.
Optionally add energy headers for optimization 3. Inspect
metadata.energy_constrained to understand tier decisions


# ## **2. Update .env.example** (10 min)

    ```bash
# .env.example additions

# ============================================
# ENERGY SIGNALS (Phase 1)
# ============================================
# Device energy state (can be overridden by HTTP headers)
    ENERGY_PERCENT=100
    POWER_MODE=balanced
    ENERGY_BUDGET_MW_S=10000

# Admin dashboard port
    ADMIN_SERVER_ENABLED=1
    ADMIN_SERVER_PORT=9001

# ============================================
# PHASE 2 (NOT YET IMPLEMENTED)
# ============================================
# ENERGY_PRIORITY_MODE=balanced  # balanced|energy_first|performance_first
# LATENT_STEERING_GAIN_ADAPTIVE=0  # Enable dynamic gain adjustment

# ## **3. Update docs/CONFIGURATION.md** (5 min)

Add section:

``` markdown
# # Energy Signals (Phase 1)

Fluxibri Phase 1 supports HTTP headers for energy constraints:

- `X-Energy-Percent`: Device battery (0-100%)
- `X-Power-Mode`: Power mode (eco|balanced|performance)
- `X-Energy-Budget`: Energy budget in mW·s

See [Config_Energy_Signals.md](guides/Config_Energy_Signals.md) for details.
```

**Checklist:** - \[ \] Create Config_Energy_Signals.md - \[ \] Add
examples to doc - \[ \] Update .env.example - \[ \] Update main
CONFIGURATION.md - \[ \] Link from README.md (if appropriate) - \[ \]
Add proto reference section

------------------------------------------------------------------------

# # 🎯 Summary Table

  Fix                    Status    Effort        Est. Completion    Owner
  ---------------------- --------- ------------- ------------------ -----------------------
# 1: Metadata           50%       30 min        Today              API + Orchestrator
# 2: Errors             0%        1 hr          Today              Orchestrator
# 3: Admin              0%        2 hrs         Today + 1 hour     Admin Server
# 4: Energy→Scheduler   80%       30 min        Today              Testing + Integration
# 5: Discovery          0%        1 hr          Today + 1 hour     Discovery
# 6: Config Docs        0%        30 min        Today              Documentation
  **TOTAL**              **22%**   **6.5 hrs**   **Tomorrow EOD**   **Full Team**

------------------------------------------------------------------------

# # 🚀 Recommended Sequence

1.  **Fix #1** (30 min) - Foundation for all responses
2.  **Fix #2** (1 hr) - Error handling + graceful degradation
3.  **Fix #4** (30 min) - Finalize energy wiring + integration test
4.  **Fix #5** (1 hr) - Worker discovery fallback (parallel can start)
5.  **Fix #3** (2 hrs) - Admin dashboard HTTP server (parallel)
6.  **Fix #6** (30 min) - Documentation + examples

**Estimated Daily Timeline:** - Morning (3 hrs): Fixes #1, #2, #4 -
Afternoon (3 hrs): Fixes #3, #5, #6 - Testing & Validation (1 hr): Full
integration test

------------------------------------------------------------------------

# # 📚 References

-   `IMPLEMENTATION_ENERGY_SIGNALS_COMPLETE.md` - What just landed
-   `DECISIONS_2025-10-26.md` - Strategic decisions
-   `QUICK_FIXES_V2.0_CLEAN.md` - High-level roadmap
-   `.clinerules/go-code-quality-implementation-rules.md` - Code
    standards
