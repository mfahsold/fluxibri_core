package main

import (
    "fmt"
    "net"
    "os"
    "os/exec"
    "path/filepath"
    "runtime"
    "strings"

    tea "github.com/charmbracelet/bubbletea"
    builderpkg "github.com/mfahsold/llm_local/pkg/builder"
)

type dstep struct {
    title string
    desc  string
    check func() (bool, string)
    fix   func() error
    done  bool
    err   string
}

type dmodel struct {
    steps []dstep
    idx   int
    log   string
    ask   bool
}

func (m dmodel) Init() tea.Cmd { return nil }

func (m dmodel) View() string {
    var b strings.Builder
    fmt.Fprintf(&b, "Doctor — Guided Fixes (q to quit)\n\n")
    for i, s := range m.steps {
        mark := "•"
        if s.done && s.err == "" { mark = "✔" }
        if s.err != "" { mark = "✖" }
        cur := " "
        if i == m.idx { cur = ">" }
        fmt.Fprintf(&b, "%s %s %s — %s\n", cur, mark, s.title, s.desc)
        if s.err != "" {
            fmt.Fprintf(&b, "    error: %s\n", s.err)
        }
    }
    fmt.Fprintf(&b, "\n")
    if m.ask {
        fmt.Fprintf(&b, "Apply fix? (y/n)\n\n")
    }
    if m.log != "" {
        fmt.Fprintf(&b, "%s\n", m.log)
    }
    return b.String()
}

func (m dmodel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
    switch v := msg.(type) {
    case tea.KeyMsg:
        switch v.String() {
        case "q", "esc", "ctrl+c":
            return m, tea.Quit
        case "y":
            if m.ask {
                // run fix
                s := &m.steps[m.idx]
                if s.fix != nil {
                    if err := s.fix(); err != nil {
                        s.err = err.Error()
                    }
                }
                m.ask = false
                return m, func() tea.Msg { return tea.KeyMsg{} }
            }
        case "n":
            if m.ask {
                m.ask = false
                return m, func() tea.Msg { return tea.KeyMsg{} }
            }
        case "enter":
            // advance when at end
            if m.idx >= len(m.steps) {
                return m, tea.Quit
            }
        }
        // fallthrough to progression
    }
    // progression loop
    for m.idx < len(m.steps) {
        s := &m.steps[m.idx]
        ok, note := s.check()
        if ok {
            s.done, s.err = true, ""
            m.log = note
            m.idx++
            continue
        }
        // not ok — prompt
        m.log = note
        m.ask = true
        return m, nil
    }
    // finished
    return m, nil
}

// helpers for steps
func checkEnv() (bool, string) {
    if _, err := os.Stat(".env"); err == nil {
        return true, ".env present"
    }
    return false, ".env missing"
}
func fixEnv() error {
    b, err := os.ReadFile(".env.example")
    if err != nil {
        return fmt.Errorf(".env.example not found")
    }
    return os.WriteFile(".env", b, 0o644)
}

func checkSubmodule() (bool, string) {
    if _, err := os.Stat("third_party/llama.cpp"); err == nil {
        return true, "llama.cpp submodule present"
    }
    return false, "llama.cpp submodule missing"
}
func fixSubmodule() error {
    cmd := exec.Command("git", "submodule", "update", "--init", "third_party/llama.cpp")
    cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
    return cmd.Run()
}

func checkLlamaLib() (bool, string) {
    arch := runtime.GOARCH
    lib := filepath.Join("third_party", "llama.cpp", "build", arch, "libllama.a")
    if _, err := os.Stat(lib); err == nil {
        return true, "libllama.a present"
    }
    return false, "libllama.a missing"
}
func fixLlamaLib() error {
    arch := runtime.GOARCH
    cmd := exec.Command("bash", "scripts/setup_llama_cpp.sh", "--arch", arch)
    cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
    return cmd.Run()
}

func checkDocker() (bool, string) {
    if _, err := exec.LookPath("docker"); err != nil {
        return false, "docker not installed"
    }
    if err := exec.Command("docker", "info").Run(); err == nil {
        return true, "docker running"
    }
    if runtime.GOOS == "linux" {
        if _, err := exec.LookPath("systemctl"); err == nil {
            return false, "docker stopped (systemctl available)"
        }
    }
    return false, "docker not running"
}
func fixDocker() error {
    if runtime.GOOS == "linux" {
        if _, err := exec.LookPath("systemctl"); err == nil {
            return exec.Command("sudo", "-n", "systemctl", "start", "docker").Run()
        }
    }
    return fmt.Errorf("no auto-fix available (start Docker manually)")
}

func checkBuilder() (bool, string) {
    if err := exec.Command("docker", "buildx", "inspect", "llmbuilder", "--bootstrap").Run(); err == nil {
        return true, "buildx builder ready"
    }
    return false, "buildx builder missing"
}
func fixBuilder() error {
    return builderpkg.Setup(builderpkg.SetupOptions{Builder: "llmbuilder", NodesFile: filepath.Join("infra", "nodes.yaml"), Verbose: true})
}

func checkRegistry() (bool, string) {
    host := os.Getenv("REGISTRY_HOST")
    if host == "" { host = "127.0.0.1" }
    port := os.Getenv("REGISTRY_PORT")
    if port == "" { port = "5000" }
    ln, err := net.Listen("tcp", net.JoinHostPort(host, port))
    if err != nil {
        return true, "registry port busy (assuming running)"
    }
    _ = ln.Close()
    return false, "registry not running (port free)"
}
func fixRegistry() error {
    if _, err := exec.LookPath("docker"); err != nil {
        return fmt.Errorf("docker not installed")
    }
    cmd := exec.Command("docker", "compose", "-f", "docker-compose.registry.yml", "up", "-d")
    cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
    return cmd.Run()
}

func runDoctorInteractiveTUI() error {
    steps := []dstep{
        {title: "Ensure .env", desc: "Create from .env.example if missing", check: checkEnv, fix: fixEnv},
        {title: "Ensure llama.cpp submodule", desc: "git submodule init", check: checkSubmodule, fix: fixSubmodule},
        {title: "Ensure libllama.a", desc: "build llama library", check: checkLlamaLib, fix: fixLlamaLib},
        {title: "Ensure Docker running", desc: "start Docker service if needed", check: checkDocker, fix: fixDocker},
        {title: "Ensure Buildx builder", desc: "create/repair llmbuilder", check: checkBuilder, fix: fixBuilder},
        {title: "Ensure local registry (optional)", desc: "start registry if port free", check: checkRegistry, fix: fixRegistry},
    }
    m := dmodel{steps: steps}
    p := tea.NewProgram(m)
    _, err := p.Run()
    return err
}
