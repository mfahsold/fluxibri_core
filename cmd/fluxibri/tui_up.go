// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/mfahsold/fluxibri_core/cmd/fluxibri/commands"
	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/spf13/viper"
	"golang.org/x/term"
)

// upAction enumerates high-level actions selectable from the TUI.
type upAction int

const (
	actionNone upAction = iota
	actionStartStack
	actionRunUnitTests
	actionMonitor
	actionLogs
	actionDoctor
	actionWarpIngest
	actionMultiNode
	actionConfigure
	actionExit
)

// menu item
type upItem struct {
	title     string
	desc      string
	section   string
	shortcuts []string
	act       upAction
}

func (i upItem) Title() string {
	if i.section == "" {
		return i.title
	}
	return fmt.Sprintf("[%s] %s", i.section, i.title)
}

func (i upItem) Description() string {
	if sc := i.primaryShortcut(); sc != "" {
		return fmt.Sprintf("%s — %s", strings.ToUpper(sc), i.desc)
	}
	return i.desc
}

func (i upItem) FilterValue() string { return i.title + " " + i.desc + " " + i.section }

func (i upItem) primaryShortcut() string {
	if len(i.shortcuts) == 0 {
		return ""
	}
	return i.shortcuts[0]
}

type upModel struct {
	list     list.Model
	choice   upAction
	quitting bool
}

func newUpModel() upModel {
	items := []list.Item{
		// Start
		upItem{"Quick Up", "Doctor -> Check/Install -> Start stack -> Self-check", "Start", []string{"1", "s"}, actionStartStack},
		upItem{"Run Unit Tests", "Execute make test-unit (pure profile)", "Start", []string{"2", "t"}, actionRunUnitTests},
		// Monitor / Logs / Doctor
		upItem{"Monitor", "Live service health (Redis, Retriever, Orchestrator)", "Ops", []string{"3", "m"}, actionMonitor},
		upItem{"Logs", "View aggregated service logs with filters", "Ops", []string{"4", "l"}, actionLogs},
		upItem{"Doctor", "Interactive system checks & auto-fixes", "Ops", []string{"5", "d"}, actionDoctor},
		upItem{"Warp Ingest", "Incremental Warp rebuild for new context docs", "Ops", []string{"6", "w"}, actionWarpIngest},
		upItem{"Multinode Ops", "Controller/worker tooling (install, nodes, bootstrap)", "Ops", []string{"7", "n"}, actionMultiNode},
		// Settings
		upItem{"Settings", "Edit and validate configuration (.env/.env.local)", "Settings", []string{"8", "c"}, actionConfigure},
		// Exit
		upItem{"Exit", "Leave the hummingbird’s nest", "Exit", []string{"0", "x"}, actionExit},
	}
	// default width/height; Bubble Tea adjusts on first render
	delegate := list.NewDefaultDelegate()
	delegate.ShortHelpFunc = func() []key.Binding {
		return []key.Binding{
			key.NewBinding(key.WithKeys("↑", "↓"), key.WithHelp("↑/↓", "navigate")),
			key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "select")),
			key.NewBinding(key.WithKeys("/"), key.WithHelp("/", "filter")),
			key.NewBinding(key.WithKeys("q"), key.WithHelp("q", "back")),
		}
	}
	l := list.New(items, delegate, 0, 0)
	l.Title = "Fluxibri — Main Menu"
	l.SetShowStatusBar(true)
	l.SetStatusBarItemName("entry", "entries")
	l.SetFilteringEnabled(true)
	l.SetShowFilter(true)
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
		if cmd := m.handleShortcut(msg.String()); cmd != nil {
			return m, cmd
		}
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
	statusLine := getStackStatusSummary()
	banner := experimentalFeatureBanner()
	if statusLine != "" {
		banner += statusLine + "\n"
	}
	body := banner + m.list.View()
	return renderScreen(m.list.Title, body, defaultLegend("menu")...)
}

func (m *upModel) handleShortcut(keyStr string) tea.Cmd {
	keyStr = strings.TrimSpace(keyStr)
	if keyStr == "" {
		return nil
	}
	// numeric shortcuts 0-9
	if len(keyStr) == 1 && keyStr[0] >= '0' && keyStr[0] <= '9' {
		idx := int(keyStr[0] - '1')
		if keyStr[0] == '0' {
			idx = len(m.list.Items()) - 1
		}
		if idx >= 0 && idx < len(m.list.Items()) {
			return m.selectIndex(idx)
		}
	}
	// first-letter shortcuts
	for idx, it := range m.list.Items() {
		item, ok := it.(upItem)
		if !ok {
			continue
		}
		for _, sc := range item.shortcuts {
			if strings.EqualFold(sc, keyStr) {
				return m.selectIndex(idx)
			}
		}
		if len(item.shortcuts) == 0 && strings.HasPrefix(strings.ToLower(item.title), strings.ToLower(keyStr)) {
			return m.selectIndex(idx)
		}
	}
	if strings.EqualFold(keyStr, "/") {
		m.list.SetFilteringEnabled(true)
		return nil
	}
	return nil
}

func (m *upModel) selectIndex(idx int) tea.Cmd {
	m.list.Select(idx)
	if it, ok := m.list.SelectedItem().(upItem); ok {
		m.choice = it.act
		m.quitting = true
		return tea.Quit
	}
	return nil
}

// getStackStatusSummary returns a brief one-line summary of service status
func getStackStatusSummary() string {
	rows, err := commands.ComposePSListing()
	if err != nil || len(rows) == 0 {
		return hintStyle.Render("Stack: Not running (use Quick Up to start)")
	}
	running := 0
	for _, r := range rows {
		if strings.Contains(strings.ToLower(r.Service), "running") || r.Ports != "" {
			running++
		}
	}
	if running == 0 {
		return hintStyle.Render(fmt.Sprintf("Stack: %d services present, none running", len(rows)))
	}
	return doneStyle.Render(fmt.Sprintf("✓ Stack: %d/%d services active", running, len(rows)))
}

func experimentalFeatureBanner() string {
	disabled := []string{}
	if !config.LatentReasonerEnabled() {
		disabled = append(disabled, "Latent Reasoner off — set LATENT_REASONER_ENABLED=1 (docs/technical/concepts/Latent_Space_Computing.md)")
	}
	if !isAuctionEnabled() {
		disabled = append(disabled, "Honey Badger energy auctions off — set SCHEDULER_STRATEGY=auction (docs/Product_Requirements_Document.md)")
	}
	if !isEnergyTelemetryEnabled() {
		disabled = append(disabled, "NVML telemetry off — set MEMVID_ENERGY_MONITOR=1 and MEMVID_ENERGY_SOURCE=nvml (docs/technical/concepts/Warp_Core_Energy_Integration.md)")
	}
	if len(disabled) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("Experimental features gated:\n")
	for _, line := range disabled {
		b.WriteString(" • ")
		b.WriteString(line)
		b.WriteString("\n")
	}
	return hintStyle.Render(b.String()) + "\n"
}

func isAuctionEnabled() bool {
	return strings.ToLower(strings.TrimSpace(viper.GetString("SCHEDULER_STRATEGY"))) == "auction"
}

func isEnergyTelemetryEnabled() bool {
	return isEnvEnabled(viper.GetString("MEMVID_ENERGY_MONITOR"))
}

func isEnvEnabled(val string) bool {
	switch strings.ToLower(strings.TrimSpace(val)) {
	case "1", "true", "yes", "on", "auto":
		return true
	default:
		return false
	}
}

// runUpTUI shows the Bubble Tea picker and returns the selected action.
func runUpTUI() (upAction, error) {
	// If not a TTY, show clear error message instead of silent exit
	if !term.IsTerminal(int(os.Stdout.Fd())) || viper.GetString("FLUXIBRI_NONINTERACTIVE") == "1" {
		return actionNone, fmt.Errorf("interactive TUI requires a terminal (TTY). Use --quick or --non-interactive for headless mode")
	}
	// Optional Bubble Tea debug log
	if viper.GetString("DEBUG") != "" || viper.GetString("FLUXIBRI_TUI_DEBUG") != "" {
		_ = os.MkdirAll("logs", 0o755)
		if f, err := tea.LogToFile("logs/fluxi_tui_debug.log", "debug"); err == nil {
			defer f.Close()
		}
	}
	// Use alt screen and mouse by default; avoid both in VS Code terminal
	opts := []tea.ProgramOption{}
	if strings.ToLower(viper.GetString("TERM_PROGRAM")) != "vscode" {
		opts = append(opts, tea.WithAltScreen(), tea.WithMouseCellMotion())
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
