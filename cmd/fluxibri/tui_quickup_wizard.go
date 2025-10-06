// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

//lint:file-ignore U1000 QuickUp wizard scaffolding; not yet integrated

import (
	"fmt"
	"net"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"golang.org/x/text/cases"
	"golang.org/x/text/language"

	cfgpkg "github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/warpstore/energy"
)

type qwizStep int

const (
	qwizRole qwizStep = iota
	qwizEnergy
	qwizController
	qwizPlatforms
	qwizConfirm
)

var (
	optionStyle        = lipgloss.NewStyle()
	optionActiveStyle  = lipgloss.NewStyle().Bold(true)
	optionPointerStyle = hintStyle.Bold(true)
	optionTitleCaser   = cases.Title(language.English)
)

type qwizModel struct {
	step       qwizStep
	role       string
	energy     string
	controller string
	platforms  string
	err        string
	roleIdx    int
	energyIdx  int
	roleOpts   []string
	energyOpts []string
}

func newQwizModel(defRole, defCtl, defPlats string) qwizModel {
	roleOpts := []string{"single", "controller", "workers"}
	energyOpts := []string{"eco", "balanced", "performance"}

	roleIdx := indexOf(strings.ToLower(defRole), roleOpts)
	currentMode := energy.Current().String()
	energyIdx := indexOf(strings.ToLower(currentMode), energyOpts)
	if energyIdx < 0 {
		energyIdx = indexOf("eco", energyOpts)
	}

	model := qwizModel{
		step:       qwizRole,
		role:       strings.ToLower(defRole),
		energy:     energyOpts[energyIdx],
		controller: defCtl,
		platforms:  defPlats,
		roleIdx:    roleIdx,
		energyIdx:  energyIdx,
		roleOpts:   roleOpts,
		energyOpts: energyOpts,
	}
	if model.role == "" {
		model.role = roleOpts[model.roleIdx]
	}
	return model
}

func (m qwizModel) Init() tea.Cmd { return nil }

func (m qwizModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch v := msg.(type) {
	case tea.KeyMsg:
		switch v.Type {
		case tea.KeyRunes:
			r := strings.ToLower(string(v.Runes))
			switch m.step {
			case qwizRole:
				if idx := keyToIndex(r, m.roleOpts); idx >= 0 {
					m.roleIdx = idx
					m.role = m.roleOpts[idx]
				}
			case qwizEnergy:
				if idx := keyToIndex(r, m.energyOpts); idx >= 0 {
					m.energyIdx = idx
					m.energy = m.energyOpts[idx]
				}
			case qwizController:
				if r != "\n" {
					m.controller += string(v.Runes)
				}
			case qwizPlatforms:
				if r != "\n" {
					m.platforms += string(v.Runes)
				}
			}
			return m, nil
		case tea.KeyUp, tea.KeyLeft, tea.KeyCtrlP:
			switch m.step {
			case qwizRole:
				m.roleIdx = clampIndex(m.roleIdx-1, len(m.roleOpts))
				m.role = m.roleOpts[m.roleIdx]
			case qwizEnergy:
				m.energyIdx = clampIndex(m.energyIdx-1, len(m.energyOpts))
				m.energy = m.energyOpts[m.energyIdx]
			}
			return m, nil
		case tea.KeyDown, tea.KeyRight, tea.KeyCtrlN:
			switch m.step {
			case qwizRole:
				m.roleIdx = clampIndex(m.roleIdx+1, len(m.roleOpts))
				m.role = m.roleOpts[m.roleIdx]
			case qwizEnergy:
				m.energyIdx = clampIndex(m.energyIdx+1, len(m.energyOpts))
				m.energy = m.energyOpts[m.energyIdx]
			}
			return m, nil
		case tea.KeyBackspace:
			switch m.step {
			case qwizController:
				if len(m.controller) > 0 {
					m.controller = m.controller[:len(m.controller)-1]
				}
			case qwizPlatforms:
				if len(m.platforms) > 0 {
					m.platforms = m.platforms[:len(m.platforms)-1]
				}
			}
			return m, nil
		case tea.KeyEnter:
			switch m.step {
			case qwizRole:
				if m.role == "" {
					m.err = "Select a role with ↑/↓ or S/C/W"
					return m, nil
				}
				m.step = qwizEnergy
				m.err = ""
			case qwizEnergy:
				if m.role == "workers" {
					m.step = qwizController
				} else {
					m.step = qwizPlatforms
				}
				m.err = ""
			case qwizController:
				trimmed := strings.TrimSpace(m.controller)
				if trimmed == "" {
					m.err = "Enter controller host:port"
					return m, nil
				}
				if _, _, err := net.SplitHostPort(trimmed); err != nil {
					m.err = "Controller must be host:port"
					return m, nil
				}
				m.controller = trimmed
				m.step = qwizPlatforms
				m.err = ""
			case qwizPlatforms:
				m.platforms = strings.TrimSpace(m.platforms)
				m.step = qwizConfirm
				m.err = ""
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
	var body strings.Builder
	fmt.Fprintf(&body, "Fluxibri Quick Up — Role Wizard\n\n")

	switch m.step {
	case qwizRole:
		fmt.Fprintf(&body, "%s\n", renderOptions(m.roleOpts, m.roleIdx, map[string]string{
			"single":     "Single node",
			"controller": "Controller",
			"workers":    "Workers",
		}))
	case qwizEnergy:
		fmt.Fprintf(&body, "%s\n", renderOptions(m.energyOpts, m.energyIdx, map[string]string{
			"eco":         "Eco",
			"balanced":    "Balanced",
			"performance": "Performance",
		}))
	case qwizController:
		fmt.Fprintf(&body, "Workers mode: enter controller address (host:port) then press Enter\n> %s", m.controller)
	case qwizPlatforms:
		fmt.Fprintf(&body, "Optional build platforms (comma separated)\n> %s", m.platforms)
	case qwizConfirm:
		fmt.Fprintf(&body, "Summary:\n  role: %s\n  energy: %s\n  controller: %s\n  platforms: %s\n\nPress Enter to launch, Esc to cancel.\n",
			m.role, m.energy, m.controller, m.platforms)
	}

	if m.err != "" {
		fmt.Fprintf(&body, "\n%s\n", errorStyle.Render(m.err))
	}

	legend := []string{"↑/↓", "choose", "Enter", "confirm", "Esc", "cancel"}
	if m.step == qwizController || m.step == qwizPlatforms {
		legend = append([]string{"Type", "input"}, legend...)
	}

	return renderScreen("", body.String(), legend...)
}

func runQuickUpWizard(defRole, defCtl, defPlats string) (string, string, string, string, error) {
	if cfgpkg.GetBoolWithFallback("FLUXIBRI_NONINTERACTIVE", false) {
		defEnergy := energy.Current().String()
		return defRole, defCtl, defPlats, defEnergy, nil
	}
	m := newQwizModel(defRole, defCtl, defPlats)
	p := tea.NewProgram(m)
	res, err := p.Run()
	if err != nil {
		return defRole, defCtl, defPlats, m.energy, err
	}
	if out, ok := res.(qwizModel); ok {
		plats := normalizeStackPlatforms(out.platforms)
		if out.step != qwizConfirm {
			return defRole, defCtl, plats, m.energy, nil
		}
		return out.role, out.controller, plats, out.energy, nil
	}
	return defRole, defCtl, defPlats, m.energy, nil
}

func renderOptions(opts []string, active int, labels map[string]string) string {
	var b strings.Builder
	for i, opt := range opts {
		label := optionTitleCaser.String(opt)
		if pretty, ok := labels[opt]; ok {
			label = pretty
		}
		pointer := "  "
		style := optionStyle
		if i == active {
			pointer = optionPointerStyle.Render("➜ ")
			style = optionActiveStyle
		}
		fmt.Fprintf(&b, "%s%s\n", pointer, style.Render(label))
	}
	return b.String()
}

func keyToIndex(key string, opts []string) int {
	if key == "" {
		return -1
	}
	switch key {
	case "s":
		return indexOf("single", opts)
	case "c":
		return indexOf("controller", opts)
	case "w":
		return indexOf("workers", opts)
	case "e":
		return indexOf("eco", opts)
	case "b":
		return indexOf("balanced", opts)
	case "p", "t":
		return indexOf("performance", opts)
	}
	return -1
}

func indexOf(target string, opts []string) int {
	if target == "" {
		return 0
	}
	for i, opt := range opts {
		if strings.EqualFold(opt, target) {
			return i
		}
	}
	return 0
}

func clampIndex(idx, length int) int {
	if length == 0 {
		return 0
	}
	if idx < 0 {
		return length - 1
	}
	if idx >= length {
		return 0
	}
	return idx
}

func defaultString(val, fallback string) string {
	val = strings.TrimSpace(val)
	if val == "" {
		return fallback
	}
	return strings.ToLower(val)
}
