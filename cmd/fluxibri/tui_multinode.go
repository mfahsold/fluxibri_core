// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/mfahsold/fluxibri_core/pkg/config"
)

type multiAction int

const (
	multiActionNone multiAction = iota
	multiActionListNodes
	multiActionInstallController
	multiActionInstallWorkers
	multiActionBootstrapWorker
	multiActionBack
)

type multiItem struct {
	title     string
	desc      string
	section   string
	shortcuts []string
	act       multiAction
}

func (i multiItem) Title() string {
	if i.section == "" {
		return i.title
	}
	return fmt.Sprintf("[%s] %s", i.section, i.title)
}

func (i multiItem) Description() string {
	if sc := i.primaryShortcut(); sc != "" {
		return fmt.Sprintf("%s — %s", strings.ToUpper(sc), i.desc)
	}
	return i.desc
}

func (i multiItem) FilterValue() string { return i.title + " " + i.desc + " " + i.section }

func (i multiItem) primaryShortcut() string {
	if len(i.shortcuts) == 0 {
		return ""
	}
	return i.shortcuts[0]
}

type multiModel struct {
	list     list.Model
	choice   multiAction
	quitting bool
}

func newMultiModel() multiModel {
	items := []list.Item{
		multiItem{"List Nodes", "Query orchestrator registry via gRPC", "Registry", []string{"1", "l"}, multiActionListNodes},
		multiItem{"Install Stack (controller)", "Build/start services as controller node", "Install", []string{"2", "c"}, multiActionInstallController},
		multiItem{"Install Stack (workers)", "Build/start services as worker node", "Install", []string{"3", "w"}, multiActionInstallWorkers},
		multiItem{"Bootstrap Worker Node", "Prepare a worker host (packages, repo clone)", "Setup", []string{"4", "b"}, multiActionBootstrapWorker},
		multiItem{"Back", "Return to main menu", "Exit", []string{"0", "x"}, multiActionBack},
	}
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
	l.Title = "Fluxibri — Multinode"
	l.SetShowStatusBar(true)
	l.SetStatusBarItemName("entry", "entries")
	l.SetFilteringEnabled(true)
	l.SetShowFilter(true)
	l.SetShowHelp(true)
	l.SetShowPagination(false)
	return multiModel{list: l}
}

func (m multiModel) Init() tea.Cmd { return nil }

func (m multiModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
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
			m.choice = multiActionBack
			m.quitting = true
			return m, tea.Quit
		case "enter":
			if it, ok := m.list.SelectedItem().(multiItem); ok {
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

func (m multiModel) View() string {
	if m.quitting {
		return ""
	}
	return renderScreen(m.list.Title, m.list.View(), defaultLegend("menu")...)
}

func (m *multiModel) handleShortcut(keyStr string) tea.Cmd {
	keyStr = strings.TrimSpace(keyStr)
	if keyStr == "" {
		return nil
	}
	if len(keyStr) == 1 && keyStr[0] >= '0' && keyStr[0] <= '9' {
		idx := int(keyStr[0] - '1')
		if keyStr[0] == '0' {
			idx = len(m.list.Items()) - 1
		}
		if idx >= 0 && idx < len(m.list.Items()) {
			return m.selectIndex(idx)
		}
	}
	for idx, it := range m.list.Items() {
		item, ok := it.(multiItem)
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

func (m *multiModel) selectIndex(idx int) tea.Cmd {
	m.list.Select(idx)
	if it, ok := m.list.SelectedItem().(multiItem); ok {
		m.choice = it.act
		m.quitting = true
		return tea.Quit
	}
	return nil
}

func runMultiNodeMenuTUI() (multiAction, error) {
	opts := []tea.ProgramOption{}
	if strings.ToLower(config.GetEnvDirect("TERM_PROGRAM")) != "vscode" {
		opts = append(opts, tea.WithAltScreen(), tea.WithMouseCellMotion())
	}
	p := tea.NewProgram(newMultiModel(), opts...)
	res, err := p.Run()
	if err != nil {
		return multiActionNone, err
	}
	if m, ok := res.(multiModel); ok {
		return m.choice, nil
	}
	return multiActionNone, fmt.Errorf("unexpected multinode TUI result")
}

func runMultiNodeOpsTUI() error {
	for {
		choice, err := runMultiNodeMenuTUI()
		if err != nil {
			return err
		}
		switch choice {
		case multiActionBack, multiActionNone:
			return nil
		case multiActionListNodes:
			if err := runNodesListTUI(); err != nil {
				return err
			}
		case multiActionInstallController:
			if err := runInstallStackTUI("controller"); err != nil {
				return err
			}
		case multiActionInstallWorkers:
			if err := runInstallStackTUI("workers"); err != nil {
				return err
			}
		case multiActionBootstrapWorker:
			if err := runBootstrapWorkerTUI(); err != nil {
				return err
			}
		}
	}
}
