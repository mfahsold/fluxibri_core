// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
)

// logHub streams service logs in the background and keeps a ring buffer.
type logHub struct {
	mu       sync.RWMutex
	lines    []string
	maxLines int
	subs     map[int]chan string
	nextID   int
	running  bool
	cmd      *exec.Cmd
	logFile  *os.File
	logPath  string
}

var (
	hubMu        sync.Mutex
	globalLogHub *logHub
)

func getLogHub() *logHub {
	hubMu.Lock()
	defer hubMu.Unlock()
	if globalLogHub != nil {
		return globalLogHub
	}
	_ = os.MkdirAll("logs", 0o755)
	ts := time.Now().Format("20060102-150405")
	lp := filepath.Join("logs", fmt.Sprintf("stream_logs_%s.log", ts))
	lf, _ := os.OpenFile(lp, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	globalLogHub = &logHub{lines: make([]string, 0, 2000), maxLines: 5000, subs: map[int]chan string{}, logFile: lf, logPath: lp}
	return globalLogHub
}

func (h *logHub) append(line string) {
	h.mu.Lock()
	h.lines = append(h.lines, line)
	if len(h.lines) > h.maxLines {
		drop := len(h.lines) - h.maxLines
		h.lines = append([]string{}, h.lines[drop:]...)
	}
	for _, ch := range h.subs {
		select {
		case ch <- line:
		default:
		}
	}
	if h.logFile != nil {
		_, _ = h.logFile.WriteString(line + "\n")
	}
	h.mu.Unlock()
}

func (h *logHub) snapshot() []string {
	h.mu.RLock()
	defer h.mu.RUnlock()
	out := make([]string, len(h.lines))
	copy(out, h.lines)
	return out
}

func (h *logHub) subscribe() (int, chan string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	id := h.nextID
	h.nextID++
	ch := make(chan string, 256)
	h.subs[id] = ch
	return id, ch
}

func (h *logHub) unsubscribe(id int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if ch, ok := h.subs[id]; ok {
		delete(h.subs, id)
		close(ch)
	}
}

func (h *logHub) start() error {
	h.mu.Lock()
	if h.running {
		h.mu.Unlock()
		return nil
	}
	h.running = true
	h.mu.Unlock()

	// Prefer docker compose logs; fallback to journalctl; otherwise no-op.
	var cmd *exec.Cmd
	if _, err := exec.LookPath("docker"); err == nil {
		cmd = exec.Command("docker", "compose", "-f", "deploy/compose/docker-compose.yml", "logs", "-f", "orchestrator", "worker_small", "retriever")
	} else if _, err := exec.LookPath("journalctl"); err == nil {
		cmd = exec.Command("journalctl", "-f", "-u", "orchestrator.service", "-u", "worker_small.service", "-u", "retriever.service")
	} else {
		h.append("No log source available (docker/journalctl missing).")
		return errors.New("no log source")
	}
	h.cmd = cmd
	stdout, err1 := cmd.StdoutPipe()
	if err1 != nil {
		return err1
	}
	stderr, err2 := cmd.StderrPipe()
	if err2 != nil {
		return err2
	}
	if err := cmd.Start(); err != nil {
		return err
	}

	// Prime header
	h.append(fmt.Sprintf("[loghub] started at %s (file: %s)", time.Now().Format(time.RFC3339), h.logPath))

	go func() {
		defer func() { h.mu.Lock(); h.running = false; h.mu.Unlock() }()
		br := bufio.NewReader(mergeReaders(stdout, stderr))
		for {
			s, err := br.ReadString('\n')
			if len(s) > 0 {
				h.append(strings.TrimRight(s, "\r\n"))
			}
			if err != nil {
				if !errors.Is(err, os.ErrClosed) {
					h.append("[loghub] stream ended: " + err.Error())
				}
				return
			}
		}
	}()
	return nil
}

// Logs Viewer — shows the hub buffer; exiting does not stop the hub.
type logsModel struct {
	vp      viewport.Model
	subID   int
	subCh   chan string
	hub     *logHub
	mouseOn bool
	filter  string // "all"|"orchestrator"|"retriever"|"worker"
}

func newLogsModel(h *logHub, filter string) *logsModel {
	vp := viewport.New(100, 20)
	vp.MouseWheelDelta = 5
	vp.SetHorizontalStep(4)
	m := &logsModel{vp: vp, hub: h, mouseOn: true, filter: normalizeFilter(filter)}
	// Seed content from snapshot
	snap := h.snapshot()
	m.vp.SetContent(strings.Join(snap, "\n"))
	return m
}

func (m *logsModel) Init() tea.Cmd {
	id, ch := m.hub.subscribe()
	m.subID, m.subCh = id, ch
	return nil
}

func (m *logsModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.vp.Width, m.vp.Height = msg.Width, msg.Height-2
		return m, nil
	case tea.KeyMsg:
		switch msg.String() {
		case "q", "esc", "ctrl+c":
			m.hub.unsubscribe(m.subID)
			return m, tea.Quit
		case "b", "end":
			m.vp.GotoBottom()
			return m, nil
		case "o":
			m.filter = "orchestrator"
			return m, nil
		case "r":
			m.filter = "retriever"
			return m, nil
		case "w":
			m.filter = "worker"
			return m, nil
		case "a", "1":
			m.filter = "all"
			return m, nil
		}
		// scroll
		var vcmd tea.Cmd
		m.vp, vcmd = m.vp.Update(msg)
		return m, vcmd
	default:
		// non-blocking drain of sub channel
		drained := false
		for {
			select {
			case line, ok := <-m.subCh:
				if !ok {
					return m, tea.Quit
				}
				// Filter by service when requested (relies on compose/journalctl prefixes)
				if !matchesFilter(m.filter, line) {
					break
				}
				wasBottom := m.vp.AtBottom()
				cur := m.vp.View()
				if cur == "" {
					m.vp.SetContent(line)
				} else {
					m.vp.SetContent(cur + "\n" + line)
				}
				if wasBottom {
					m.vp.GotoBottom()
				}
				drained = true
			default:
				if drained {
					return m, nil
				}
				return m, tea.Tick(120*time.Millisecond, func(time.Time) tea.Msg { return nil })
			}
		}
	}
}

func (m *logsModel) View() string {
	title := "Service Logs (streaming — q to return)"
	legend := legendWithVersion(
		"↑/↓", "scroll", "PgUp/PgDn", "page",
		"b", "bottom",
		"o/r/w/a", "filter",
		"q/Esc", "back",
		"Log file", m.hub.logPath,
	)
	return renderScreen(title, m.vp.View(), legend...)
}

func runLogsViewerTUI(filter string) error {
	h := getLogHub()
	_ = h.start()
	p := tea.NewProgram(newLogsModel(h, filter))
	_, err := p.Run()
	return err
}

func runLogsFollower(ctx context.Context, filter string) error {
	h := getLogHub()
	if err := h.start(); err != nil {
		return err
	}
	filter = normalizeFilter(filter)
	id, ch := h.subscribe()
	defer h.unsubscribe(id)

	lines := h.snapshot()
	for _, line := range lines {
		if matchesFilter(filter, line) {
			fmt.Fprintln(os.Stdout, line)
		}
	}

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case line, ok := <-ch:
			if !ok {
				return nil
			}
			if matchesFilter(filter, line) {
				fmt.Fprintln(os.Stdout, line)
			}
		}
	}
}

func matchesFilter(filter, line string) bool {
	filter = normalizeFilter(filter)
	if filter == "all" {
		return true
	}
	low := strings.ToLower(line)
	return strings.Contains(low, filter)
}

func normalizeFilter(filter string) string {
	switch strings.ToLower(strings.TrimSpace(filter)) {
	case "orchestrator":
		return "orchestrator"
	case "retriever":
		return "retriever"
	case "worker":
		return "worker"
	default:
		return "all"
	}
}
