package main

import (
    "context"
    "fmt"
    "os"
    "strings"
    "time"

    "github.com/charmbracelet/bubbles/spinner"
    tea "github.com/charmbracelet/bubbletea"
    "github.com/mfahsold/llm_local/pkg/config"
    pb "github.com/mfahsold/llm_local/proto/fluxibri/orchestrator"
    "github.com/redis/go-redis/v9"
    "github.com/spf13/viper"
    "google.golang.org/grpc"
    "google.golang.org/grpc/credentials/insecure"
    "google.golang.org/grpc/keepalive"
    healthpb "google.golang.org/grpc/health/grpc_health_v1"
)

type monitorModel struct {
    spin      spinner.Model
    quitting  bool
    last      time.Time
    interval  time.Duration

    // results
    redisOK   bool
    redisErr  string
    retrOK    bool
    retrAddr  string
    retrErr   string
    orchOK    bool
    orchAddr  string
    orchErr   string
}

type tickMsg struct{}

func newMonitorModel() monitorModel {
    sp := spinner.New()
    sp.Spinner = spinner.MiniDot
    return monitorModel{spin: sp, interval: 3 * time.Second}
}

func (m monitorModel) Init() tea.Cmd { return tea.Batch(m.spin.Tick, tea.Tick(10*time.Millisecond, func(time.Time) tea.Msg { return tickMsg{} })) }

func (m monitorModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
    switch msg := msg.(type) {
    case tea.KeyMsg:
        switch msg.String() {
        case "q", "esc", "ctrl+c", "Q", "ctrl+q", "ctrl+\\":
            m.quitting = true
            return m, tea.Quit
        }
        return m, nil
    case tickMsg:
        // perform check
        m.checkOnce()
        m.last = time.Now()
        return m, tea.Tick(m.interval, func(time.Time) tea.Msg { return tickMsg{} })
    }
    var cmd tea.Cmd
    m.spin, cmd = m.spin.Update(msg)
    return m, cmd
}

func (m monitorModel) View() string {
    if m.quitting {
        return ""
    }
    // header
    h := headerStyle.Render(m.spin.View() + " Fluxibri Monitor") + "\n"
    // body
    var body string
    // Redis
    if m.redisOK {
        body += fmt.Sprintf("%s Redis: OK\n", doneStyle.Render("✔"))
    } else {
        if m.redisErr != "" {
            body += fmt.Sprintf("%s Redis: %s\n", errorStyle.Render("✖"), m.redisErr)
        } else {
            body += fmt.Sprintf("%s Redis: …\n", runningStyle.Render("…"))
        }
    }
    // Retriever
    if m.retrOK {
        body += fmt.Sprintf("%s Retriever (%s): SERVING\n", doneStyle.Render("✔"), m.retrAddr)
    } else {
        if m.retrErr != "" {
            body += fmt.Sprintf("%s Retriever (%s): %s\n", errorStyle.Render("✖"), m.retrAddr, m.retrErr)
        } else {
            body += fmt.Sprintf("%s Retriever (%s): …\n", runningStyle.Render("…"), m.retrAddr)
        }
    }
    // Orchestrator
    if m.orchOK {
        body += fmt.Sprintf("%s Orchestrator (%s): PING OK\n", doneStyle.Render("✔"), m.orchAddr)
    } else {
        if m.orchErr != "" {
            body += fmt.Sprintf("%s Orchestrator (%s): %s\n", errorStyle.Render("✖"), m.orchAddr, m.orchErr)
        } else {
            body += fmt.Sprintf("%s Orchestrator (%s): …\n", runningStyle.Render("…"), m.orchAddr)
        }
    }
    if !m.last.IsZero() {
        body += hintStyle.Render("Last update: ") + m.last.Format("15:04:05") + "\n"
    }
    legend := legendWithVersion("q/Esc", "close")
    return renderScreen("", h+body, legend...)
}

func (m *monitorModel) checkOnce() {
    // Redis PING
    ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
    defer cancel()
    rdb := redis.NewClient(&redis.Options{Addr: config.RedisAddr(), Password: os.Getenv("REDIS_PASSWORD"), PoolSize: 5, PoolTimeout: config.RedisPoolTimeout()})
    if err := rdb.Ping(ctx).Err(); err != nil {
        m.redisOK = false
        m.redisErr = err.Error()
    } else {
        m.redisOK = true
        m.redisErr = ""
    }
    _ = rdb.Close()

    // Retriever health
    m.retrAddr = resolveRetrieverAddrInteractive()
    func() {
        conn, err := grpc.Dial(m.retrAddr, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithKeepaliveParams(keepalive.ClientParameters{Time: 3 * time.Second, Timeout: 1 * time.Second}))
        if err != nil {
            m.retrOK = false
            m.retrErr = err.Error()
            return
        }
        defer conn.Close()
        hc := healthpb.NewHealthClient(conn)
        cctx, ccancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
        defer ccancel()
        resp, err := hc.Check(cctx, &healthpb.HealthCheckRequest{})
        if err != nil {
            m.retrOK = false
            m.retrErr = err.Error()
            return
        }
        m.retrOK = resp.GetStatus() == healthpb.HealthCheckResponse_SERVING
        if !m.retrOK {
            m.retrErr = fmt.Sprintf("status=%v", resp.GetStatus())
        } else {
            m.retrErr = ""
        }
    }()

    // Orchestrator ping
    orch := os.Getenv("ORCHESTRATOR_ADDR")
    if orch == "" {
        host := viper.GetString("ORCHESTRATOR_HOST")
        if host == "" { host = "localhost" }
        orch = fmt.Sprintf("%s:%d", host, config.OrchestratorPortInt())
    }
    m.orchAddr = orch
    func() {
        conn, err := grpc.Dial(orch, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithKeepaliveParams(keepalive.ClientParameters{Time: 3 * time.Second, Timeout: 1 * time.Second}))
        if err != nil {
            m.orchOK = false
            m.orchErr = err.Error()
            return
        }
        defer conn.Close()
        cl := pb.NewLLMServiceClient(conn)
        cctx, ccancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
        defer ccancel()
        _, err = cl.Ping(cctx, &pb.PingRequest{})
        if err != nil {
            m.orchOK = false
            m.orchErr = err.Error()
            return
        }
        m.orchOK = true
        m.orchErr = ""
    }()
}

func runMonitorTUI() error {
    m := newMonitorModel()
    opts := []tea.ProgramOption{}
    if strings.ToLower(os.Getenv("TERM_PROGRAM")) != "vscode" {
        opts = append(opts, tea.WithAltScreen(), tea.WithMouseCellMotion())
    }
    _, err := tea.NewProgram(m, opts...).Run()
    return err
}
