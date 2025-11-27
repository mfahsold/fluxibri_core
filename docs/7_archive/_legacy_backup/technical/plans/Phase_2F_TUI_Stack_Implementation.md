# Phase 2F: TUI Stack Management Implementation Plan

This document outlines the detailed implementation plan for Phase 2F,
which builds on the documentation and validation work completed in Phase
2E.

# # Overview

**Goal:** Implement fully integrated stack management directly in the
Fluxibri TUI, enabling users to start, stop, monitor, and debug services
without leaving the interface.

**Context:** Phase 2A-2E completed: - ✅ GPU auto-detection and setup
scripts - ✅ Docker Compose consolidation with profiles - ✅ Makefile
and config organization - ✅ CONTRIBUTING.md enhancement - ✅
Development testing infrastructure - ✅ Prerequisite validation script
(26 checks, 0 warnings) - ✅ Comprehensive TUI stack management
documentation

**Duration:** 2-3 weeks (40-60 engineer hours)

**Priority:** HIGH - Critical for MLP (Minimal Loveable Product)
usability

# # Success Criteria

1.  **Functional**
    - [ ] Users can start/stop/restart stack from TUI menu
    - [ ] Health dashboard shows real-time service status
    - [ ] Log viewer displays multi-service logs with filtering
    - [ ] Config editor validates `.env` changes
2.  **Performance**
    - [ ] Stack start completes in \<30s (Docker Compose mode)
    - [ ] Health dashboard refreshes every 2s without blocking
    - [ ] Log viewer handles 10k+ lines without lag
3.  **Quality**
    - [ ] All TUI components pass `go vet` and `staticcheck`
    - [ ] Integration tests cover start/stop/health workflows
    - [ ] Documentation includes troubleshooting guide

# # Architecture

# ## Component Hierarchy

    cmd/fluxibri/
    ├── main.go                      # Route actions to handlers
    ├── tui_up.go                    # Main menu (UPDATED)
    ├── tui_stack_control.go         # Stack control wizard (NEW)
    ├── tui_health.go                # Health dashboard (NEW)
    ├── tui_logs.go                  # Log viewer (NEW)
    └── tui_config.go                # Config editor (EXISTS, update)

    pkg/stack/
    ├── controller.go                # Core stack controller (NEW)
    ├── compose.go                   # Docker Compose backend (NEW)
    ├── baremetal.go                 # Bare-metal backend (NEW)
    ├── status.go                    # Status aggregation (NEW)
    └── controller_test.go           # Unit tests (NEW)

# ## Data Flow

``` mermaid
graph TD
    User[👤 User] -->|Select action| Menu[TUI Main Menu]
    Menu -->|Start Stack| Wizard[Stack Control Wizard]
    Menu -->|Monitor| Health[Health Dashboard]
    Menu -->|Logs| Logs[Log Viewer]

    Wizard -->|Configure| Controller[pkg/stack.Controller]
    Controller -->|Mode: Compose| Compose[Docker Compose Backend]
    Controller -->|Mode: BareMetal| BareMetal[Process Manager]

    Compose -->|docker compose up -d| Docker[Docker Engine]
    BareMetal -->|exec| Processes[Go Processes]

    Health -->|Query| StatusAgg[Status Aggregator]
    StatusAgg -->|docker ps| Docker
    StatusAgg -->|gRPC health| Services[gRPC Services]
    StatusAgg -->|/proc/stat| System[System Metrics]

    Logs -->|docker compose logs| Docker
    Logs -->|tail -f| LogFiles[logs/*.log]
```

# # Implementation Plan

# ## Week 1: Core Infrastructure (20 hours)

# ### Task 1.1: `pkg/stack.Controller` Interface (6 hours)

**File:** `pkg/stack/controller.go`

``` go
package stack

import (
    "context"
    "time"
)

// StackMode defines the deployment mode
type StackMode int

const (
    ModeCompose StackMode = iota
    ModeBareMetal
    ModeKubernetes // Future
)

// Controller manages stack lifecycle
type Controller struct {
    mode    StackMode
    compose *ComposeBackend
    bare    *BareMetalBackend
}

// StartOptions configures stack startup
type StartOptions struct {
    Mode     StackMode
    Profiles []string // For Docker Compose
    Env      map[string]string
    Wait     bool
}

// ServiceStatus represents a single service
type ServiceStatus struct {
    Name    string
    Status  string // Running, Stopped, Starting, Error
    Uptime  time.Duration
    Port    int
    Health  string // Healthy, Unhealthy, Unknown
    Error   string
}

// StackStatus aggregates all services
type StackStatus struct {
    Services []ServiceStatus
    Mode     StackMode
    Healthy  int
    Total    int
}

// Methods
func New(mode StackMode) (*Controller, error)
func (c *Controller) Start(ctx context.Context, opts StartOptions) error
func (c *Controller) Stop(ctx context.Context) error
func (c *Controller) Restart(ctx context.Context, opts StartOptions) error
func (c *Controller) Status(ctx context.Context) (*StackStatus, error)
func (c *Controller) Logs(ctx context.Context, service string, follow bool) (chan string, error)
```

**Tests:** - Unit tests for each method

# ## Chat Integration Concept (Week 2, +6 hours)

**Objective:** Embed an orchestrator-backed chat surface inside the TUI
without diverging from the CLI `fluxibri ask` workflow.

**Scope:**

-   `cmd/fluxibri/tui_chat.go` *(new)* -- Bubble Tea program with three
    panes (history, streaming output, context sources) and prompt editor
    with `Ctrl+Enter` submit / `Esc` focus switching.
-   `pkg/chatui/session.go` *(new)* -- session cache shared with the CLI
    (`fluxibri ask --session`), handles persistence in
    `~/.fluxibri/chat_sessions.json`, trims context when tokens exceed
    limits.
-   `pkg/chatui/stream.go` *(new)* -- wraps `pb.NewOrchestratorClient`
    streaming, reuses HUD batching rules to avoid redraw thrash,
    surfaces energy hints.
-   Menu wiring: add "Chat" entry to the TUI main menu (`tui_up.go`)
    that launches the chat model and returns to menu on exit.

**Interaction Flow:**

1.  User selects **Chat** in the TUI.
2.  Chat view loads or creates a session via `pkg/chatui/session` (IDs
    match CLI sessions).
3.  Submitting a prompt triggers `Session.Ask`, which uses
    `config.LoadAll()` + `grpcutil.ClientTransportCredentials` to honor
    TLS/env (Refs AGENTS.md).
4.  Tokens stream into the center pane while sources populate a
    right-hand list. Web links expose `Ctrl+L` to copy the URL for
    browser follow-up.
5.  Session state (history, sources, energy metrics) persists on exit so
    CLI and TUI stay in sync.

**Risks & Mitigations:**

-   *Backpressure on redraws*: throttle updates using the existing HUD
    batching constants (flush every N chars/ms).
-   *TLS/env drift*: direct users to `fluxibri env export` so terminals
    inherit the same configuration (Refs AGENTS.md).
-   *Session conflicts*: always write through the shared session store,
    locking by session ID to prevent concurrent writes.
-   Mock backends for isolated testing
-   Error handling scenarios

**Exit Criteria:** - \[ \] Interface compiles cleanly - \[ \] Unit tests
pass (`go test ./pkg/stack`) - \[ \] Documentation comments complete

# ### Task 1.2: Docker Compose Backend (8 hours)

**File:** `pkg/stack/compose.go`

``` go
package stack

import (
    "bufio"
    "context"
    "fmt"
    "os/exec"
    "strings"
    "time"
)

// ComposeBackend implements Docker Compose operations
type ComposeBackend struct {
    composefile string
    projectName string
}

func NewComposeBackend(composefile, projectName string) *ComposeBackend

func (b *ComposeBackend) Start(ctx context.Context, profiles []string, env map[string]string) error {
    args := []string{"compose", "-f", b.composefile}
    for _, profile := range profiles {
        args = append(args, "--profile", profile)
    }
    args = append(args, "up", "-d")

    cmd := exec.CommandContext(ctx, "docker", args...)
    // Set environment variables
    // Run and capture output
}

func (b *ComposeBackend) Stop(ctx context.Context) error {
    cmd := exec.CommandContext(ctx, "docker", "compose", "-f", b.composefile, "down")
    return cmd.Run()
}

func (b *ComposeBackend) Status(ctx context.Context) ([]ServiceStatus, error) {
    // Parse docker compose ps output
    cmd := exec.CommandContext(ctx, "docker", "compose", "-f", b.composefile, "ps", "--format", "json")
    // Parse JSON output into ServiceStatus structs
}

func (b *ComposeBackend) Logs(ctx context.Context, service string, follow bool) (chan string, error) {
    args := []string{"compose", "-f", b.composefile, "logs"}
    if follow {
        args = append(args, "-f")
    }
    if service != "" {
        args = append(args, service)
    }

    cmd := exec.CommandContext(ctx, "docker", args...)
    stdout, _ := cmd.StdoutPipe()
    cmd.Start()

    logChan := make(chan string, 100)
    go func() {
        scanner := bufio.NewScanner(stdout)
        for scanner.Scan() {
            logChan <- scanner.Text()
        }
        close(logChan)
    }()

    return logChan, nil
}
```

**Key Features:** - Profile selection support - Environment variable
injection - JSON parsing for status - Streaming log output

**Tests:** - Integration test with actual docker compose (requires
Docker) - Mock exec.Command for unit tests - Timeout handling

**Exit Criteria:** - \[ \] Can start/stop stack with profiles - \[ \]
Status parsing works correctly - \[ \] Logs stream in real-time - \[ \]
Integration tests pass

# ### Task 1.3: Bare-Metal Backend (6 hours)

**File:** `pkg/stack/baremetal.go`

``` go
package stack

import (
    "context"
    "fmt"
    "os"
    "os/exec"
    "sync"
    "syscall"
)

// BareMetalBackend manages processes directly
type BareMetalBackend struct {
    processes map[string]*os.Process
    mu        sync.RWMutex
    logDir    string
}

func NewBareMetalBackend(logDir string) *BareMetalBackend

func (b *BareMetalBackend) Start(ctx context.Context, env map[string]string) error {
    // Start each service as a Go process
    services := []struct {
        Name string
        Bin  string
        Args []string
    }{
        {"redis", "redis-server", []string{}},
        {"orchestrator", "./build/orchestrator", []string{}},
        {"retriever", "./build/retriever", []string{}},
        {"worker_small", "./build/worker_small", []string{}},
        {"api_server", "./build/api_server", []string{}},
    }

    for _, svc := range services {
        cmd := exec.CommandContext(ctx, svc.Bin, svc.Args...)
        cmd.Env = append(os.Environ(), envToSlice(env)...)

        // Redirect logs
        logFile, _ := os.Create(fmt.Sprintf("%s/%s.log", b.logDir, svc.Name))
        cmd.Stdout = logFile
        cmd.Stderr = logFile

        if err := cmd.Start(); err != nil {
            return fmt.Errorf("failed to start %s: %w", svc.Name, err)
        }

        b.mu.Lock()
        b.processes[svc.Name] = cmd.Process
        b.mu.Unlock()
    }

    return nil
}

func (b *BareMetalBackend) Stop(ctx context.Context) error {
    b.mu.Lock()
    defer b.mu.Unlock()

    for name, proc := range b.processes {
        if err := proc.Signal(syscall.SIGTERM); err != nil {
            return fmt.Errorf("failed to stop %s: %w", name, err)
        }
    }

    // Wait for graceful shutdown (timeout 10s)
    return nil
}

func (b *BareMetalBackend) Status(ctx context.Context) ([]ServiceStatus, error) {
    // Check process existence via /proc or gRPC health checks
}

func (b *BareMetalBackend) Logs(ctx context.Context, service string, follow bool) (chan string, error) {
    // tail -f logs/service.log
}
```

**Key Features:** - Process lifecycle management - Log file
redirection - Graceful shutdown (SIGTERM) - Health check via gRPC

**Tests:** - Mock process execution - Signal handling - Log file
creation

**Exit Criteria:** - \[ \] Can start/stop services as processes - \[ \]
Log files created correctly - \[ \] Graceful shutdown works - \[ \] Unit
tests pass

# ## Week 2: TUI Components (24 hours)

# ### Task 2.1: Update `tui_up.go` Menu (3 hours)

**Changes:** 1. Add new action constants 2. Update menu items with stack
control options 3. Wire actions to handlers in `main.go`

``` go
const (
    actionNone upAction = iota
    actionStartStack
    actionStopStack
    actionRestartStack
    actionMonitorStack
    actionViewLogs
    actionConfigure
    actionExit
)

func newUpModel() upModel {
    items := []list.Item{
        upItem{"Start AI Stack", "...", "Stack", []string{"1", "s"}, actionStartStack},
        upItem{"Stop AI Stack", "...", "Stack", []string{"2", "d"}, actionStopStack},
        upItem{"Restart Stack", "...", "Stack", []string{"3", "r"}, actionRestartStack},
        upItem{"Monitor Stack", "...", "Monitor", []string{"4", "m"}, actionMonitorStack},
        upItem{"View Logs", "...", "Monitor", []string{"5", "l"}, actionViewLogs},
        upItem{"Settings", "...", "Settings", []string{"6", "c"}, actionConfigure},
        upItem{"Exit", "...", "Exit", []string{"0", "x"}, actionExit},
    }
    // ...
}
```

**Tests:** - Navigation works with numeric shortcuts - Filter
functionality - Keyboard shortcuts

**Exit Criteria:** - \[ \] Menu displays new options - \[ \] Shortcuts
work correctly - \[ \] Returns to main menu after action

# ### Task 2.2: Stack Control Wizard (8 hours)

**File:** `cmd/fluxibri/tui_stack_control.go`

``` go
package main

import (
    "context"
    "fmt"
    "time"

    "github.com/charmbracelet/bubbles/progress"
    "github.com/charmbracelet/bubbles/spinner"
    tea "github.com/charmbracelet/bubbletea"

    "fluxibri/pkg/stack"
)

type stackControlModel struct {
    controller *stack.Controller
    action     string // "start", "stop", "restart"
    mode       stack.StackMode
    profiles   []string
    progress   progress.Model
    spinner    spinner.Model
    status     string
    err        error
    done       bool
}

type stackProgressMsg struct {
    service string
    status  string
}

func newStackControlModel(action string) stackControlModel {
    return stackControlModel{
        action:   action,
        mode:     stack.ModeCompose,
        profiles: []string{"controller", "monitoring"},
        progress: progress.New(),
        spinner:  spinner.New(),
    }
}

func (m stackControlModel) Init() tea.Cmd {
    return tea.Batch(
        m.spinner.Tick,
        m.performAction,
    )
}

func (m stackControlModel) performAction() tea.Msg {
    ctx := context.Background()
    controller, err := stack.New(m.mode)
    if err != nil {
        return stackProgressMsg{status: fmt.Sprintf("Error: %v", err)}
    }

    switch m.action {
    case "start":
        opts := stack.StartOptions{
            Mode:     m.mode,
            Profiles: m.profiles,
            Wait:     true,
        }
        if err := controller.Start(ctx, opts); err != nil {
            return stackProgressMsg{status: fmt.Sprintf("Failed: %v", err)}
        }
        return stackProgressMsg{status: "✅ Stack started successfully"}

    case "stop":
        if err := controller.Stop(ctx); err != nil {
            return stackProgressMsg{status: fmt.Sprintf("Failed: %v", err)}
        }
        return stackProgressMsg{status: "✅ Stack stopped successfully"}

    case "restart":
        // Stop then start
    }

    return nil
}

func (m stackControlModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
    switch msg := msg.(type) {
    case stackProgressMsg:
        m.status = msg.status
        if strings.Contains(msg.status, "✅") {
            m.done = true
            return m, tea.Quit
        }
        return m, nil

    case tea.KeyMsg:
        if m.done && msg.String() == "enter" {
            return m, tea.Quit
        }
    }

    var cmd tea.Cmd
    m.spinner, cmd = m.spinner.Update(msg)
    return m, cmd
}

func (m stackControlModel) View() string {
    if m.done {
        return fmt.Sprintf("\n%s\n\nPress Enter to return to menu.\n", m.status)
    }

    return fmt.Sprintf(
        "\n%s %s...\n\n%s\n",
        m.spinner.View(),
        m.action,
        m.status,
    )
}

func runStackControl(action string) error {
    p := tea.NewProgram(newStackControlModel(action))
    _, err := p.Run()
    return err
}
```

**Features:** - Progress spinner during execution - Status updates for
each service - Error handling with user-friendly messages - Return to
main menu on completion

**Tests:** - Mock stack controller - Error scenarios - Keyboard
navigation

**Exit Criteria:** - \[ \] Start/stop/restart work correctly - \[ \]
Progress indication clear - \[ \] Errors displayed properly - \[ \]
Returns to menu gracefully

# ### Task 2.3: Health Dashboard (8 hours)

**File:** `cmd/fluxibri/tui_health.go`

``` go
package main

import (
    "context"
    "fmt"
    "strings"
    "time"

    tea "github.com/charmbracelet/bubbletea"
    "github.com/charmbracelet/lipgloss"

    "fluxibri/pkg/stack"
)

type healthModel struct {
    controller *stack.Controller
    status     *stack.StackStatus
    sysStats   *SystemStats
    lastUpdate time.Time
    err        error
}

type SystemStats struct {
    CPUPercent  float64
    MemUsed     uint64
    MemTotal    uint64
    DiskUsed    uint64
    DiskTotal   uint64
    GPUUtil     float64
    GPUMemUsed  uint64
    GPUMemTotal uint64
    GPUTemp     int
}

type healthTickMsg time.Time

func newHealthModel() healthModel {
    return healthModel{}
}

func (m healthModel) Init() tea.Cmd {
    return tea.Batch(
        m.fetchStatus,
        m.tickCmd(),
    )
}

func (m healthModel) tickCmd() tea.Cmd {
    return tea.Tick(2*time.Second, func(t time.Time) tea.Msg {
        return healthTickMsg(t)
    })
}

func (m healthModel) fetchStatus() tea.Msg {
    ctx := context.Background()

    controller, _ := stack.New(stack.ModeCompose)
    status, err := controller.Status(ctx)
    if err != nil {
        return err
    }

    sysStats := collectSystemStats()

    return struct {
        status   *stack.StackStatus
        sysStats *SystemStats
    }{status, sysStats}
}

func (m healthModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
    switch msg := msg.(type) {
    case healthTickMsg:
        return m, tea.Batch(
            m.fetchStatus,
            m.tickCmd(),
        )

    case struct {
        status   *stack.StackStatus
        sysStats *SystemStats
    }:
        m.status = msg.status
        m.sysStats = msg.sysStats
        m.lastUpdate = time.Now()
        return m, nil

    case tea.KeyMsg:
        switch msg.String() {
        case "q", "esc":
            return m, tea.Quit
        case "r":
            return m, m.fetchStatus
        }
    }

    return m, nil
}

func (m healthModel) View() string {
    if m.status == nil {
        return "Loading health status...\n"
    }

    var b strings.Builder

    // Header
    b.WriteString(titleStyle.Render("Health Dashboard"))
    b.WriteString(fmt.Sprintf("\n\nAuto-refresh: 2s   Last update: %s   [R]efresh [Q]uit\n\n",
        m.lastUpdate.Format("15:04:05")))

    // Services
    b.WriteString(subtitleStyle.Render("Services") + "\n")
    b.WriteString(strings.Repeat("━", 60) + "\n")

    for _, svc := range m.status.Services {
        statusColor := greenStyle
        if svc.Status != "Running" {
            statusColor = redStyle
        }

        b.WriteString(fmt.Sprintf("%-30s %s %8s\n",
            svc.Name+":"+fmt.Sprint(svc.Port),
            statusColor.Render("●  "+svc.Status),
            svc.Uptime.Round(time.Minute).String(),
        ))
    }

    // System Resources
    b.WriteString("\n" + subtitleStyle.Render("System Resources") + "\n")
    b.WriteString(strings.Repeat("━", 60) + "\n")

    cpuBar := renderProgressBar(m.sysStats.CPUPercent, 100, 40)
    memBar := renderProgressBar(float64(m.sysStats.MemUsed), float64(m.sysStats.MemTotal), 40)
    diskBar := renderProgressBar(float64(m.sysStats.DiskUsed), float64(m.sysStats.DiskTotal), 40)

    b.WriteString(fmt.Sprintf("CPU:  %s %.0f%%\n", cpuBar, m.sysStats.CPUPercent))
    b.WriteString(fmt.Sprintf("RAM:  %s %.0f%% %s / %s\n", memBar,
        float64(m.sysStats.MemUsed)/float64(m.sysStats.MemTotal)*100,
        formatBytes(m.sysStats.MemUsed), formatBytes(m.sysStats.MemTotal)))
    b.WriteString(fmt.Sprintf("Disk: %s %.0f%% %s / %s\n", diskBar,
        float64(m.sysStats.DiskUsed)/float64(m.sysStats.DiskTotal)*100,
        formatBytes(m.sysStats.DiskUsed), formatBytes(m.sysStats.DiskTotal)))

    // GPU (if available)
    if m.sysStats.GPUUtil > 0 {
        b.WriteString("\n" + subtitleStyle.Render("GPU") + "\n")
        b.WriteString(strings.Repeat("━", 60) + "\n")
        gpuBar := renderProgressBar(m.sysStats.GPUUtil, 100, 40)
        gpuMemBar := renderProgressBar(float64(m.sysStats.GPUMemUsed), float64(m.sysStats.GPUMemTotal), 40)
        b.WriteString(fmt.Sprintf("Utilization: %s %.0f%%\n", gpuBar, m.sysStats.GPUUtil))
        b.WriteString(fmt.Sprintf("Memory:      %s %.0f%% %s / %s\n", gpuMemBar,
            float64(m.sysStats.GPUMemUsed)/float64(m.sysStats.GPUMemTotal)*100,
            formatBytes(m.sysStats.GPUMemUsed), formatBytes(m.sysStats.GPUMemTotal)))
        b.WriteString(fmt.Sprintf("Temperature: %d°C\n", m.sysStats.GPUTemp))
    }

    return b.String()
}

func collectSystemStats() *SystemStats {
    // Read /proc/stat for CPU
    // Read /proc/meminfo for memory
    // Run df for disk
    // Run nvidia-smi/rocm-smi/adreno for GPU
    return &SystemStats{}
}

func renderProgressBar(current, total float64, width int) string {
    percent := current / total
    filled := int(percent * float64(width))
    empty := width - filled
    return "[" + strings.Repeat("█", filled) + strings.Repeat("░", empty) + "]"
}

func formatBytes(bytes uint64) string {
    const unit = 1024
    if bytes < unit {
        return fmt.Sprintf("%d B", bytes)
    }
    div, exp := uint64(unit), 0
    for n := bytes / unit; n >= unit; n /= unit {
        div *= unit
        exp++
    }
    return fmt.Sprintf("%.1f %cB", float64(bytes)/float64(div), "KMGTPE"[exp])
}

func runHealthDashboard() error {
    p := tea.NewProgram(newHealthModel())
    _, err := p.Run()
    return err
}
```

**Key Features:** - Auto-refresh every 2 seconds - Service status with
uptime - System resource bars (CPU/RAM/Disk) - GPU metrics (if
available) - Color-coded status indicators

**Data Sources:** - Docker Compose: `docker compose ps --format json` -
System: `/proc/stat`, `/proc/meminfo`, `df` - GPU: `nvidia-smi`,
`rocm-smi`, `adreno-gpu-top`

**Tests:** - Mock system stats collection - GPU detection fallback -
Formatting functions

**Exit Criteria:** - \[ \] Dashboard displays correctly - \[ \]
Auto-refresh works - \[ \] GPU metrics show when available - \[ \]
Manual refresh (R key) works - \[ \] Quit (Q key) returns to menu

# ### Task 2.4: Log Viewer (5 hours)

**File:** `cmd/fluxibri/tui_logs.go`

``` go
package main

import (
    "context"
    "strings"

    "github.com/charmbracelet/bubbles/textinput"
    "github.com/charmbracelet/bubbles/viewport"
    tea "github.com/charmbracelet/bubbletea"

    "fluxibri/pkg/stack"
)

type logsModel struct {
    controller  *stack.Controller
    service     string
    services    []string
    serviceIdx  int
    viewport    viewport.Model
    filter      textinput.Model
    logChan     chan string
    lines       []string
    autoScroll  bool
    levelFilter string // ALL, DEBUG, INFO, WARN, ERROR
}

type logLineMsg string

func newLogsModel() logsModel {
    ti := textinput.New()
    ti.Placeholder = "Filter logs..."
    ti.CharLimit = 50

    vp := viewport.New(80, 20)

    return logsModel{
        services:    []string{"all", "orchestrator", "retriever", "worker_small", "api_server", "redis"},
        service:     "all",
        viewport:    vp,
        filter:      ti,
        autoScroll:  true,
        levelFilter: "ALL",
    }
}

func (m logsModel) Init() tea.Cmd {
    return tea.Batch(
        textinput.Blink,
        m.tailLogs,
    )
}

func (m logsModel) tailLogs() tea.Msg {
    ctx := context.Background()
    controller, _ := stack.New(stack.ModeCompose)
    logChan, err := controller.Logs(ctx, m.service, true)
    if err != nil {
        return err
    }

    m.logChan = logChan

    return tea.Batch(
        func() tea.Msg {
            line := <-logChan
            return logLineMsg(line)
        },
    )
}

func (m logsModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
    switch msg := msg.(type) {
    case logLineMsg:
        line := string(msg)

        // Apply level filter
        if m.levelFilter != "ALL" {
            if !strings.Contains(line, m.levelFilter) {
                return m, m.waitForNextLog
            }
        }

        // Apply text filter
        if m.filter.Value() != "" {
            if !strings.Contains(strings.ToLower(line), strings.ToLower(m.filter.Value())) {
                return m, m.waitForNextLog
            }
        }

        m.lines = append(m.lines, line)
        if len(m.lines) > 10000 {
            m.lines = m.lines[1000:] // Keep last 9000
        }

        m.viewport.SetContent(strings.Join(m.lines, "\n"))

        if m.autoScroll {
            m.viewport.GotoBottom()
        }

        return m, m.waitForNextLog

    case tea.KeyMsg:
        switch msg.String() {
        case "q", "esc":
            if m.logChan != nil {
                close(m.logChan)
            }
            return m, tea.Quit

        case "s":
            m.autoScroll = !m.autoScroll
            return m, nil

        case "/":
            m.filter.Focus()
            return m, textinput.Blink

        case "enter":
            if m.filter.Focused() {
                m.filter.Blur()
            }
            return m, nil

        case "tab":
            m.serviceIdx = (m.serviceIdx + 1) % len(m.services)
            m.service = m.services[m.serviceIdx]
            m.lines = nil
            return m, m.tailLogs

        case "l":
            // Cycle level filter
            levels := []string{"ALL", "DEBUG", "INFO", "WARN", "ERROR"}
            for i, lvl := range levels {
                if lvl == m.levelFilter {
                    m.levelFilter = levels[(i+1)%len(levels)]
                    break
                }
            }
            return m, nil
        }
    }

    var cmd tea.Cmd
    if m.filter.Focused() {
        m.filter, cmd = m.filter.Update(msg)
        return m, cmd
    }

    m.viewport, cmd = m.viewport.Update(msg)
    return m, cmd
}

func (m logsModel) waitForNextLog() tea.Msg {
    if m.logChan == nil {
        return nil
    }
    line := <-m.logChan
    return logLineMsg(line)
}

func (m logsModel) View() string {
    var b strings.Builder

    // Header
    b.WriteString(titleStyle.Render("Service Logs") + "\n\n")
    b.WriteString(fmt.Sprintf("Service: [%s]   Filter: %s\n",
        m.service, m.filter.View()))
    b.WriteString(fmt.Sprintf("Auto-scroll: %v   Level: [%s]   [Clear] [Export]\n\n",
        m.autoScroll, m.levelFilter))

    // Viewport
    b.WriteString(m.viewport.View())

    // Footer
    b.WriteString("\n\n")
    b.WriteString("↑/↓: scroll   /: search   S: toggle auto-scroll   L: filter level   Tab: change service   Q: back\n")

    return b.String()
}

func runLogViewer() error {
    p := tea.NewProgram(newLogsModel())
    _, err := p.Run()
    return err
}
```

**Key Features:** - Service selector (Tab to cycle) - Real-time tail
with auto-scroll - Text filter (/ to activate) - Level filter (L to
cycle: ALL/DEBUG/INFO/WARN/ERROR) - Scrollable viewport - 10k line
buffer with cleanup

**Tests:** - Filter logic - Auto-scroll behavior - Service switching -
Buffer management

**Exit Criteria:** - \[ \] Logs stream in real-time - \[ \] Filters work
correctly - \[ \] Service switching instant - \[ \] Buffer doesn't OOM -
\[ \] Keyboard shortcuts intuitive

# ## Week 3: Integration & Testing (16 hours)

# ### Task 3.1: Wire Actions in `main.go` (4 hours)

**File:** `cmd/fluxibri/main.go`

``` go
// In upCmd.RunE function
switch choice {
case actionStartStack:
    if err := runStackControl("start"); err != nil {
        return err
    }
    continue

case actionStopStack:
    if err := runStackControl("stop"); err != nil {
        return err
    }
    continue

case actionRestartStack:
    if err := runStackControl("restart"); err != nil {
        return err
    }
    continue

case actionMonitorStack:
    if err := runHealthDashboard(); err != nil {
        return err
    }
    continue

case actionViewLogs:
    if err := runLogViewer(); err != nil {
        return err
    }
    continue
}
```

**Tests:** - End-to-end TUI flow - Return to menu after action - Error
propagation

**Exit Criteria:** - \[ \] All actions callable from menu - \[ \] Menu
returns after completion - \[ \] Errors displayed to user

# ### Task 3.2: Integration Tests (8 hours)

**File:** `cmd/fluxibri/tui_stack_integration_test.go`

``` go
package main

import (
    "context"
    "testing"
    "time"

    "fluxibri/pkg/stack"
)

func TestStackControllerIntegration(t *testing.T) {
    if testing.Short() {
        t.Skip("skipping integration test")
    }

    // Requires Docker
    controller, err := stack.New(stack.ModeCompose)
    if err != nil {
        t.Fatalf("failed to create controller: %v", err)
    }

    ctx := context.Background()

    // Test start
    opts := stack.StartOptions{
        Mode:     stack.ModeCompose,
        Profiles: []string{"controller"},
        Wait:     true,
    }

    if err := controller.Start(ctx, opts); err != nil {
        t.Fatalf("failed to start stack: %v", err)
    }

    // Wait for services
    time.Sleep(10 * time.Second)

    // Test status
    status, err := controller.Status(ctx)
    if err != nil {
        t.Fatalf("failed to get status: %v", err)
    }

    if len(status.Services) == 0 {
        t.Fatal("no services running")
    }

    // Test logs
    logChan, err := controller.Logs(ctx, "orchestrator", false)
    if err != nil {
        t.Fatalf("failed to get logs: %v", err)
    }

    select {
    case line := <-logChan:
        if line == "" {
            t.Fatal("empty log line")
        }
    case <-time.After(5 * time.Second):
        t.Fatal("timeout waiting for logs")
    }

    // Test stop
    if err := controller.Stop(ctx); err != nil {
        t.Fatalf("failed to stop stack: %v", err)
    }
}

func TestHealthDashboardRender(t *testing.T) {
    // Mock health data
    // Test rendering
}

func TestLogViewerFiltering(t *testing.T) {
    // Mock log lines
    // Test filters
}
```

**Coverage Targets:** - Stack controller: \>80% - TUI components:
\>70% - Integration flows: smoke tests only

**Exit Criteria:** - \[ \] Integration tests pass (with Docker) - \[ \]
Unit tests pass (without Docker) - \[ \] Coverage reports generated - \[
\] CI pipeline green

# ### Task 3.3: Documentation Updates (4 hours)

**Files to update:** 1. `README.md` - Add TUI stack management section
2. `docs/technical/guides/TUI_Stack_Management.md` - Update with actual
implementation 3. `docs/technical/guides/CommonCommands.md` - Add new
CLI commands 4. `CHANGELOG.md` - Document Phase 2F changes

**Exit Criteria:** - \[ \] All docs updated - \[ \] Screenshots/GIFs
added - \[ \] Troubleshooting section complete - \[ \] CHANGELOG.md
entry added

# # Milestones

# ## Milestone 1: Core Infrastructure Complete (Week 1)

-   [ ] `pkg/stack.Controller` implemented
-   [ ] Docker Compose backend working
-   [ ] Bare-metal backend stubbed
-   [ ] Unit tests passing

# ## Milestone 2: TUI Components Complete (Week 2)

-   [ ] Main menu updated
-   [ ] Stack control wizard functional
-   [ ] Health dashboard displaying
-   [ ] Log viewer streaming

# ## Milestone 3: Production Ready (Week 3)

-   [ ] Integration tests passing
-   [ ] Documentation complete
-   [ ] Error handling robust
-   [ ] User feedback incorporated

# # Risk Mitigation

# ## Risk: Docker not available in dev environment

**Mitigation:** Bare-metal backend provides fallback; integration tests
skipped when Docker missing

# ## Risk: Performance issues with health dashboard refresh

**Mitigation:** Implement debouncing and caching; make refresh interval
configurable

# ## Risk: Log viewer memory usage with large log files

**Mitigation:** Implement circular buffer with max 10k lines; add
pagination for historical logs

# ## Risk: TUI blocks on slow operations

**Mitigation:** All I/O operations async with timeouts; spinner
indicates progress

# # Success Metrics

# ## Performance

-   Stack start time: \<30s (Compose mode)
-   Health dashboard latency: \<100ms per refresh
-   Log viewer: handle 1k lines/sec without lag

# ## Quality

-   Code coverage: \>75% overall
-   Zero critical bugs in user testing
-   All PRs pass CI checks

# ## Usability

-   User can complete full workflow (start→monitor→logs→stop) in \<2
    minutes
-   Keyboard navigation intuitive (no need for documentation)
-   Error messages actionable

# # Dependencies

# ## External

-   Docker Engine + Compose v2
-   Bubble Tea v0.24+
-   System commands: `nvidia-smi`, `rocm-smi` (optional)

# ## Internal

-   GPU detection scripts (Phase 2A)
-   Docker Compose stack (Phase 2B)
-   Prerequisite validation (Phase 2E)

# # Follow-Up Work (Phase 2G+)

# ## Planned Enhancements

1.  **Remote monitoring:** Monitor stacks on other machines via
    SSH/Tailscale
2.  **Kubernetes support:** Add K8s backend to `pkg/stack`
3.  **Performance profiling:** Integrate pprof UI into health dashboard
4.  **Log aggregation:** Loki integration for multi-node deployments
5.  **CI/CD integration:** Trigger builds from TUI
6.  **Mobile TUI:** Optimize for phone screens via tmux/screen

# ## Future Ideas

-   Interactive debugging: attach to containers, set breakpoints
-   AI-assisted configuration: suggest optimal settings
-   Cost tracking: estimate AWS/energy costs in health dashboard
-   Distributed tracing: Jaeger integration
-   Anomaly detection: ML-based service health alerts

# # References

-   [TUI Stack Management Documentation](TUI_Stack_Management.md)
-   [Docker Compose Migration Guide](Docker_Compose_Migration.md)
-   [Bubble Tea
    Documentation](https://github.com/charmbracelet/bubbletea)
-   [AGENTS.md](../../AGENTS.md) - Development guidelines

# # Changelog

  Date         Author     Changes
  ------------ ---------- --------------------------------------
  2025-10-01   AI Agent   Initial Phase 2F implementation plan

------------------------------------------------------------------------

**Status:** 📋 Planning Complete - Ready for implementation

**Next Steps:** 1. Review plan with team 2. Set up task tracking (GitHub
Issues/Projects) 3. Begin Week 1: Core Infrastructure 4. Daily standup
to track progress 5. Demo at end of Week 2

**Questions/Feedback:** File issue with label `phase-2f` or mention
`@mfahsold` in PR comments.
