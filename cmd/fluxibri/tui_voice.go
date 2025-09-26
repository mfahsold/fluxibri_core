// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/mfahsold/fluxibri_core/pkg/voice"
)

type voiceStatusMsg struct{ status voice.Status }
type voiceStatusTick struct{}

type voiceStatusModel struct {
	spin     spinner.Model
	status   voice.Status
	lasteval time.Time
	refresh  time.Duration
	quitting bool
}

func newVoiceStatusModel(refresh time.Duration) voiceStatusModel {
	sp := spinner.New()
	sp.Spinner = spinner.MiniDot
	if refresh <= 0 {
		refresh = 5 * time.Second
	}
	return voiceStatusModel{spin: sp, refresh: refresh}
}

func fetchVoiceStatus() tea.Cmd {
	return func() tea.Msg {
		return voiceStatusMsg{status: voice.StatusFromEnv()}
	}
}

func (m voiceStatusModel) Init() tea.Cmd {
	return tea.Batch(m.spin.Tick, fetchVoiceStatus())
}

func (m voiceStatusModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "q", "esc", "ctrl+c":
			m.quitting = true
			return m, tea.Quit
		case "r", "R":
			return m, fetchVoiceStatus()
		}
	case voiceStatusMsg:
		m.status = msg.status
		m.lasteval = time.Now()
		return m, tea.Tick(m.refresh, func(time.Time) tea.Msg { return voiceStatusTick{} })
	case voiceStatusTick:
		return m, fetchVoiceStatus()
	}
	var cmd tea.Cmd
	m.spin, cmd = m.spin.Update(msg)
	return m, cmd
}

func (m voiceStatusModel) View() string {
	if m.quitting {
		return ""
	}
	header := headerStyle.Render(m.spin.View()+" Voice Status") + "\n"
	var body strings.Builder
	if m.status.Ready {
		body.WriteString(doneStyle.Render("✔ Voice pipeline ready"))
	} else {
		body.WriteString(errorStyle.Render("✖ Voice pipeline not ready"))
	}
	body.WriteString("\n")
	body.WriteString(fmt.Sprintf("Binary: %s\n", fallback(m.status.BinaryExec, m.status.BinaryPath, "<unset>")))
	if m.status.BinaryVersion != "" {
		body.WriteString(fmt.Sprintf("Version: %s\n", m.status.BinaryVersion))
	}
	if m.status.ModelName != "" {
		body.WriteString(fmt.Sprintf("Model: %s\n", m.status.ModelName))
	}
	if m.status.Backend != "" {
		body.WriteString(fmt.Sprintf("Backend: %s\n", m.status.Backend))
	}
	if m.status.Corrector != "" {
		body.WriteString(fmt.Sprintf("Corrector: %s\n", m.status.Corrector))
	}
	if m.status.WakeSource != "" {
		if m.status.WakeKind != "" {
			body.WriteString(fmt.Sprintf("Wake: %s (%s)\n", m.status.WakeSource, m.status.WakeKind))
		} else {
			body.WriteString(fmt.Sprintf("Wake: %s\n", m.status.WakeSource))
		}
		if m.status.WakeLastUnix > 0 {
			body.WriteString(fmt.Sprintf("Last wake: %s\n", time.Unix(m.status.WakeLastUnix, 0).Format("15:04:05")))
		}
	} else {
		body.WriteString("Wake: disabled\n")
	}
	body.WriteString(fmt.Sprintf("Sample rate: %d Hz\n", m.status.SampleRate))
	body.WriteString(fmt.Sprintf("Channels: %d\n", m.status.Channels))
	if m.status.Threads > 0 {
		body.WriteString(fmt.Sprintf("Threads: %d\n", m.status.Threads))
	}
	body.WriteString(fmt.Sprintf("FFmpeg: %s\n", fallback(m.status.FFmpegPath, "", "missing")))
	if issues := m.status.Issues(); len(issues) > 0 {
		body.WriteString("\n")
		body.WriteString(errorStyle.Render("Issues:"))
		body.WriteString("\n - " + strings.Join(issues, "\n - "))
		body.WriteString("\n")
	}
	if !m.lasteval.IsZero() {
		body.WriteString("\n")
		body.WriteString(hintStyle.Render("Last refresh: ") + m.lasteval.Format("15:04:05"))
		body.WriteString("\n")
	}
	legend := legendWithVersion("r", "refresh", "q/Esc", "close")
	return renderScreen("", header+body.String(), legend...)
}

func fallback(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func runVoiceStatusTUI(refresh time.Duration) error {
	m := newVoiceStatusModel(refresh)
	opts := []tea.ProgramOption{}
	if strings.ToLower(os.Getenv("TERM_PROGRAM")) != "vscode" {
		opts = append(opts, tea.WithAltScreen(), tea.WithMouseCellMotion())
	}
	_, err := tea.NewProgram(m, opts...).Run()
	return err
}
