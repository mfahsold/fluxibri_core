package main

import (
    "fmt"
    "net"
    "os"
    "strings"

    tea "github.com/charmbracelet/bubbletea"
)

type qwizStep int

const (
    qwizRole qwizStep = iota
    qwizController
    qwizPlatforms
    qwizConfirm
)

type qwizModel struct {
    step       qwizStep
    role       string
    controller string
    platforms  string
    err        string
}

func newQwizModel(defRole, defCtl, defPlats string) qwizModel {
    return qwizModel{step: qwizRole, role: defRole, controller: defCtl, platforms: defPlats}
}

func (m qwizModel) Init() tea.Cmd { return nil }

func (m qwizModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
    switch v := msg.(type) {
    case tea.KeyMsg:
        switch v.Type {
        case tea.KeyRunes:
            r := string(v.Runes)
            switch m.step {
            case qwizRole:
                // quick role selection by hotkeys
                switch strings.ToLower(r) {
                case "s":
                    m.role = "single"
                    m.step = qwizPlatforms
                case "c":
                    m.role = "controller"
                    m.step = qwizPlatforms
                case "w":
                    m.role = "workers"
                    m.step = qwizController
                }
                return m, nil
            case qwizController:
                if r != "\n" {
                    m.controller += r
                }
                return m, nil
            case qwizPlatforms:
                if r != "\n" {
                    m.platforms += r
                }
                return m, nil
            }
        case tea.KeyBackspace:
            switch m.step {
            case qwizController:
                if len(m.controller) > 0 { m.controller = m.controller[:len(m.controller)-1] }
            case qwizPlatforms:
                if len(m.platforms) > 0 { m.platforms = m.platforms[:len(m.platforms)-1] }
            }
            return m, nil
        case tea.KeyEnter:
            switch m.step {
            case qwizRole:
                if m.role == "" { m.err = "Pick role: [S]ingle, [C]ontroller, [W]orkers"; return m, nil }
                if m.role == "workers" { m.step = qwizController } else { m.step = qwizPlatforms }
            case qwizController:
                if strings.TrimSpace(m.controller) == "" { m.err = "Enter controller host:port"; return m, nil }
                // basic validation of host:port
                if _, _, err := net.SplitHostPort(strings.TrimSpace(m.controller)); err != nil {
                    m.err = "Controller must be host:port"
                    return m, nil
                }
                m.step = qwizPlatforms
            case qwizPlatforms:
                m.step = qwizConfirm
            case qwizConfirm:
                return m, tea.Quit
            }
            return m, nil
        case tea.KeyEsc, tea.KeyCtrlC:
            return m, tea.Quit
        }
    }
    return m, nil
}

func (m qwizModel) View() string {
    var b strings.Builder
    fmt.Fprintf(&b, "Fluxibri Quick Up — Role Wizard\n\n")
    switch m.step {
    case qwizRole:
        fmt.Fprintf(&b, "Pick node role: [S]ingle | [C]ontroller | [W]orkers\n")
        if m.role != "" { fmt.Fprintf(&b, "Selected: %s\n", m.role) }
    case qwizController:
        fmt.Fprintf(&b, "Workers mode: enter controller address (host:port) then Enter\n> %s", m.controller)
    case qwizPlatforms:
        fmt.Fprintf(&b, "Optional build platforms (comma separated, Enter to continue)\n> %s", m.platforms)
    case qwizConfirm:
        fmt.Fprintf(&b, "Summary:\n  role: %s\n  controller: %s\n  platforms: %s\n\nPress Enter to start, Esc to cancel.\n", m.role, m.controller, m.platforms)
    }
    if m.err != "" { fmt.Fprintf(&b, "\n%s\n", m.err) }
    return b.String()
}

func runQuickUpWizard(defRole, defCtl, defPlats string) (string, string, string, error) {
    // If not a TTY, just pass through defaults
    if os.Getenv("FLUXIBRI_NONINTERACTIVE") == "1" {
        return defRole, defCtl, defPlats, nil
    }
    m := newQwizModel(defRole, defCtl, defPlats)
    p := tea.NewProgram(m)
    res, err := p.Run()
    if err != nil { return defRole, defCtl, defPlats, err }
    if out, ok := res.(qwizModel); ok {
        // If user escaped, keep defaults
        if out.step != qwizConfirm {
            return defRole, defCtl, defPlats, nil
        }
        return out.role, out.controller, out.platforms, nil
    }
    return defRole, defCtl, defPlats, nil
}
