package main

import (
    "encoding/json"
    "fmt"
    "log"
    "net/http"
    "os"
    "sync"
    "time"

    builderpkg "github.com/mfahsold/llm_local/pkg/builder"
    "github.com/mfahsold/llm_local/pkg/metrics"
)

type buildJob struct {
    ID       string   `json:"id"`
    Targets  []string `json:"targets,omitempty"` // reserved for future per-target scheduling
    Builder  string   `json:"builder,omitempty"`
    Platform string   `json:"platform,omitempty"`
    Registry bool     `json:"registry"`
    Verbose  bool     `json:"verbose"`
    State    string   `json:"state"` // queued|running|succeeded|failed
    Error    string   `json:"error,omitempty"`
    Started  int64    `json:"started,omitempty"`
    Ended    int64    `json:"ended,omitempty"`
}

type server struct {
    mu   sync.RWMutex
    seq  int64
    jobs map[string]*buildJob
}

func newServer() *server { return &server{jobs: make(map[string]*buildJob)} }

func (s *server) nextID() string {
    s.seq++
    return fmt.Sprintf("job-%d", s.seq)
}

func (s *server) submit(w http.ResponseWriter, r *http.Request) {
    if r.Method != http.MethodPost {
        http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
        return
    }
    var req struct{
        Builder string `json:"builder"`
        Platform string `json:"platform"`
        Registry *bool `json:"registry"`
        Verbose  *bool `json:"verbose"`
    }
    if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
        http.Error(w, err.Error(), http.StatusBadRequest)
        return
    }
    if req.Builder == "" { req.Builder = "llmbuilder" }
    if req.Platform == "" { req.Platform = "linux/amd64" }
    reg := true
    if req.Registry != nil { reg = *req.Registry }
    verb := false
    if req.Verbose != nil { verb = *req.Verbose }

    job := &buildJob{ID: s.nextID(), Builder: req.Builder, Platform: req.Platform, Registry: reg, Verbose: verb, State: "queued"}
    s.mu.Lock(); s.jobs[job.ID] = job; s.mu.Unlock()

    go s.run(job)
    w.Header().Set("Content-Type", "application/json")
    _ = json.NewEncoder(w).Encode(job)
}

func (s *server) status(w http.ResponseWriter, r *http.Request) {
    id := r.URL.Query().Get("id")
    if id == "" { http.Error(w, "id required", http.StatusBadRequest); return }
    s.mu.RLock(); job := s.jobs[id]; s.mu.RUnlock()
    if job == nil { http.NotFound(w, r); return }
    w.Header().Set("Content-Type", "application/json")
    _ = json.NewEncoder(w).Encode(job)
}

func (s *server) run(job *buildJob) {
    s.mu.Lock(); job.State = "running"; job.Started = time.Now().Unix(); s.mu.Unlock()
    err := builderpkg.Build(job.Builder, job.Platform, job.Registry, job.Verbose)
    s.mu.Lock(); defer s.mu.Unlock()
    job.Ended = time.Now().Unix()
    if err != nil {
        job.State = "failed"; job.Error = err.Error()
        return
    }
    job.State = "succeeded"
}

func main() {
    // Metrics exporter
    promAddr := ":0"
    if p := os.Getenv("PROM_PORT"); p != "" { promAddr = ":"+p }
    if _, err := metrics.Start(promAddr, nil); err != nil {
        log.Printf("metrics start: %v", err)
    }

    s := newServer()
    mux := http.NewServeMux()
    mux.HandleFunc("/v1/jobs", s.submit)
    mux.HandleFunc("/v1/status", s.status)
    addr := ":8088"
    if v := os.Getenv("BUILD_COORDINATOR_ADDR"); v != "" { addr = v }
    log.Printf("build coordinator listening on %s", addr)
    log.Fatal(http.ListenAndServe(addr, mux))
}

