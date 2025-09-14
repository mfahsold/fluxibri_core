package main

import (
    "fmt"
    "os"
    "strings"

    "github.com/charmbracelet/bubbles/list"
    tea "github.com/charmbracelet/bubbletea"
    "golang.org/x/term"
)

// upAction enumerates high-level actions selectable from the TUI.
type upAction int

const (
	actionNone upAction = iota
	actionQuickUp
	actionDevStack
	actionAPIServer
	actionSelfCheck
	actionDoctor
	actionConfigure
	actionExit
)

// menu item
type upItem struct {
	title, desc string
	act         upAction
}

func (i upItem) Title() string       { return i.title }
func (i upItem) Description() string { return i.desc }
func (i upItem) FilterValue() string { return i.title }

type upModel struct {
	list     list.Model
	choice   upAction
	quitting bool
}

func newUpModel() upModel {
	items := []list.Item{
		upItem{"Quick Up", "Install prereqs, ensure models, build & start", actionQuickUp},
		upItem{"Dev Stack", "Start Redis, Retriever, Orchestrator, Workers (local dev)", actionDevStack},
		upItem{"API Server", "Run the OpenAI-compatible bridge server", actionAPIServer},
		upItem{"Self-Check", "Verify Redis, Retriever and Orchestrator health", actionSelfCheck},
		upItem{"Doctor", "Diagnostics & auto-fix (Bubble Tea)", actionDoctor},
		upItem{"Configure", "Edit ports, roles and flags (.env)", actionConfigure},
		upItem{"Exit", "Leave the hummingbird’s nest", actionExit},
	}
	// default width/height; Bubble Tea adjusts on first render
	l := list.New(items, list.NewDefaultDelegate(), 0, 0)
	l.Title = "Fluxibri — pick your flight path"
	l.SetShowStatusBar(false)
	l.SetFilteringEnabled(false)
	l.SetShowHelp(true)
	l.SetShowPagination(false)
	return upModel{list: l}
}

func (m upModel) Init() tea.Cmd { return nil }

func (m upModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.list.SetSize(msg.Width, msg.Height-2)
		return m, nil
	case tea.KeyMsg:
		switch msg.String() {
		case "q", "esc", "ctrl+c":
			m.choice = actionExit
			m.quitting = true
			return m, tea.Quit
		case "enter":
			if it, ok := m.list.SelectedItem().(upItem); ok {
				m.choice = it.act
				m.quitting = true
				return m, tea.Quit
			}
		}
	}
	var cmd tea.Cmd
	m.list, cmd = m.list.Update(msg)
	return m, cmd
}

func (m upModel) View() string {
	if m.quitting {
		return ""
	}
	return renderScreen(m.list.Title, m.list.View(), defaultLegend("menu")...)
}

// runUpTUI shows the Bubble Tea picker and returns the selected action.
func runUpTUI() (upAction, error) {
    // If not a TTY, skip UI
    if !term.IsTerminal(int(os.Stdout.Fd())) || os.Getenv("FLUXIBRI_NONINTERACTIVE") == "1" {
        return actionNone, nil
    }
    // Optional Bubble Tea debug log
    if os.Getenv("DEBUG") != "" || os.Getenv("FLUXIBRI_TUI_DEBUG") != "" {
        _ = os.MkdirAll("logs", 0o755)
        if f, err := tea.LogToFile("logs/fluxi_tui_debug.log", "debug"); err == nil {
            defer f.Close()
        }
    }
    // Allow disabling alt screen in debug sessions; auto-disable in VS Code terminals
    opts := []tea.ProgramOption{}
    if os.Getenv("FLUXIBRI_TUI_NO_ALTSCREEN") == "1" || strings.ToLower(os.Getenv("TERM_PROGRAM")) == "vscode" {
        // no alt screen for easier stdout inspection and to avoid blank output in VS Code terminal
    } else {
        opts = append(opts, tea.WithAltScreen())
    }
    // Enable mouse support unless disabled or in VS Code terminal
    if os.Getenv("FLUXIBRI_TUI_MOUSE") != "0" && strings.ToLower(os.Getenv("TERM_PROGRAM")) != "vscode" {
        opts = append(opts, tea.WithMouseCellMotion())
    }
    p := tea.NewProgram(newUpModel(), opts...)
    res, err := p.Run()
    if err != nil {
        return actionNone, err
    }
    if m, ok := res.(upModel); ok {
        return m.choice, nil
    }
    return actionNone, fmt.Errorf("unexpected TUI result")
}
