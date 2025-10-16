// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

//lint:file-ignore U1000 QuickUp TUI stubs are in progress

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	ptypkg "github.com/creack/pty"
	"github.com/redis/go-redis/v9"
	"github.com/spf13/viper"

	"github.com/mfahsold/fluxibri_core/cmd/fluxibri/commands"
	"github.com/mfahsold/fluxibri_core/pkg/config"
)

type stepStatus int

const (
	stepPending stepStatus = iota
	stepRunning
	stepDone
	stepError
)

type quickUpStep struct {
	title     string
	status    stepStatus
	err       error
	startTime time.Time
	endTime   time.Time
}

type quickUpModel struct {
	steps    []quickUpStep
	idx      int
	role     string
	ctl      string
	plats    string
	spin     spinner.Model
	quitting bool
	// streaming logs for step 3
	vp     viewport.Model
	logOn  bool
	child  *exec.Cmd
	reader *bufio.Reader
	ptyF   *os.File
	// parsed progress counters when structured logs are available
	progCur   int
	progTot   int
	lastStep  string
	stepMap   map[string][2]int
	stepOrder []string
	// compose/runtime status (networks, volumes, containers)
	svcState map[string]string
	svcOrder []string
	// phase tracker for step 1 (check/install/recheck)
	checkPhase int // 0=check, 1=install, 2=recheck
	// buildx id -> target name (e.g., "#7" -> "api_server")
	idMap   map[string]string
	content string
	mouseOn bool
	inputOn bool
	// simplified input handling: no PTY key passthrough
	confirmQuit bool
	// window size cache for dynamic viewport resize
	winW int
	winH int
	// last time we received a log line
	lastLog time.Time
	// I/O strategy
	preferPTY bool
	// if we already attempted PTY and fell back
	fellBack bool
	// persistent log
	logFile *os.File
	logPath string
	// ring buffer controls for viewport content
	qLineCount int
	qMaxLines  int
	// aggregated rendering
	pending     string
	lastFlush   time.Time
	renderEvery time.Duration
	// rate-limited progress parsing
	parseEvery time.Duration
	// avoid double-starts of steps
	starting bool
	// live job progress HUD
	hudLine    string
	hudWatcher *jobHUDWatcher
}

// keep method symbol referenced so static analyzers don't flag it as unused
var _ = (*quickUpModel).startStack

type stepDoneMsg struct {
	idx int
	err error
}
type childExitMsg struct{ err error }
type childStartedMsg struct {
	cmd    *exec.Cmd
	reader *bufio.Reader
	ptyF   *os.File
}

type hudReadyMsg struct {
	line    string
	watcher *jobHUDWatcher
	err     error
}

type hudUpdateMsg struct{ line string }

type hudDoneMsg struct {
	line string
	err  error
}

type jobHUDWatcher struct {
	jobID  string
	hud    *commands.StatusHUD
	rdb    *redis.Client
	sub    *redis.PubSub
	ctx    context.Context
	cancel context.CancelFunc
}

func newQuickUpModel(role, controller, platforms string) quickUpModel {
	s := spinner.New()
	s.Spinner = spinner.MiniDot
	steps := []quickUpStep{
		{title: "Doctor (auto-fix)", status: stepRunning},
		{title: "Check & Install", status: stepPending},
		{title: "Start Stack", status: stepPending},
		{title: "Self-Check", status: stepPending},
	}
	vp := viewport.New(80, 20)
	vp.MouseWheelDelta = 5
	vp.SetHorizontalStep(4)
	// Start at bottom so new logs are visible immediately
	vp.GotoBottom()
	// Prefer PTY by default; fallback to pipes automatically on no output
	preferPTY := true
	// Prepare persistent log file
	_ = os.MkdirAll("logs", 0o755)
	ts := time.Now().Format("20060102-150405")
	logPath := filepath.Join("logs", "quickup_"+ts+".log")
	lf, _ := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	m := quickUpModel{steps: steps, idx: 0, role: role, ctl: controller, plats: platforms, spin: s, vp: vp, stepMap: map[string][2]int{}, svcState: map[string]string{}, idMap: map[string]string{}, mouseOn: true, preferPTY: preferPTY, logFile: lf, logPath: logPath}
	// cap in-memory viewport lines to avoid unbounded growth under heavy logs
	m.qMaxLines = envInt("FLUXIBRI_TUI_MAX_LINES", 5000)
	// aggregated flush cadence and parsing cadence
	m.renderEvery = time.Duration(envInt("FLUXIBRI_TUI_RENDER_MS", 120)) * time.Millisecond
	m.parseEvery = time.Duration(envInt("FLUXIBRI_TUI_PARSE_MS", 250)) * time.Millisecond
	// Header in log file
	if lf != nil {
		fmt.Fprintf(lf, "Fluxibri Quick Up — %s\n", ts)
		fmt.Fprintf(lf, "Version: %s\n", versionString())
		fmt.Fprintf(lf, "Env: role=%s controller=%s platforms=%s\n\n", role, controller, platforms)
	}
	return m
}

// periodic flush tick message to batch render updates
type flushTick struct{}

func scheduleFlush(d time.Duration) tea.Cmd {
	if d <= 0 {
		d = 120 * time.Millisecond
	}
	return tea.Tick(d, func(time.Time) tea.Msg { return flushTick{} })
}

func (m quickUpModel) Init() tea.Cmd {
	return tea.Batch(m.spin.Tick, scheduleFlush(m.renderEvery), m.startDoctor())
}

func (m quickUpModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "Q", "ctrl+q", "ctrl+\\":
			// hard abort: kill child immediately and quit
			if m.child != nil {
				_ = m.child.Process.Kill()
			}
			m.stopHUD()
			m.quitting = true
			m.confirmQuit = false
			return m, tea.Quit
		case "q", "esc", "ctrl+c":
			if m.child != nil {
				_ = m.child.Process.Kill()
			}
			m.stopHUD()
			m.quitting = true
			return m, tea.Quit
		}
		// If a PTY is attached (e.g., during Install), allow input passthrough via 'i'
		if m.ptyF != nil {
			var vcmd tea.Cmd
			var handled bool
			m.vp, m.mouseOn, m.inputOn, vcmd, handled = handleTUIKey(m.vp, m.ptyF, m.mouseOn, m.inputOn, msg)
			if handled {
				return m, vcmd
			}
		}
		// Otherwise, just handle viewport scroll + optional mouse toggle
		var vcmd tea.Cmd
		m.vp, m.mouseOn, vcmd = handleSimpleScrollKeys(m.vp, m.mouseOn, msg)
		return m, vcmd
	case tea.MouseMsg:
		// Forward mouse wheel/motion to viewport (can be disabled if needed)
		var vcmd tea.Cmd
		m.vp, vcmd = m.vp.Update(msg)
		return m, vcmd
	case hudReadyMsg:
		if msg.err != nil {
			m.appendLine(fmt.Sprintf("status HUD error: %v", msg.err))
			return m, scheduleFlush(m.renderEvery)
		}
		m.hudWatcher = msg.watcher
		m.hudLine = strings.TrimSpace(msg.line)
		return m, tea.Batch(scheduleFlush(m.renderEvery), waitHUDEvent(m.hudWatcher))
	case hudUpdateMsg:
		m.hudLine = strings.TrimSpace(msg.line)
		cmd := scheduleFlush(m.renderEvery)
		if m.hudWatcher != nil {
			return m, tea.Batch(cmd, waitHUDEvent(m.hudWatcher))
		}
		return m, cmd
	case hudDoneMsg:
		if msg.line != "" {
			m.hudLine = strings.TrimSpace(msg.line)
		}
		if msg.err != nil {
			m.appendLine(fmt.Sprintf("status HUD stopped: %v", msg.err))
		}
		m.stopHUD()
		return m, scheduleFlush(m.renderEvery)
	case tea.WindowSizeMsg:
		m.winW, m.winH = msg.Width, msg.Height
		applyViewportResize(&m.vp, m.ptyF, msg, m.reservedLines())
	case stepDoneMsg:
		if msg.err != nil {
			m.steps[msg.idx].status = stepError
			m.steps[msg.idx].err = msg.err
			m.steps[msg.idx].endTime = time.Now()
			return m, nil
		}
		m.steps[msg.idx].status = stepDone
		m.steps[msg.idx].endTime = time.Now()
		// advance (legacy path; normally we stream all steps now)
		if m.idx+1 < len(m.steps) {
			m.idx++
			m.steps[m.idx].status = stepRunning
			m.steps[m.idx].startTime = time.Now()
			switch m.idx {
			case 0:
				m.appendLine(">> Starting: Doctor (auto-fix)")
				return m, tea.Batch(m.spin.Tick, m.startDoctor())
			case 1:
				m.appendLine(">> Starting: Check & Install")
				return m, tea.Batch(m.spin.Tick, m.startCheck())
			case 2:
				m.appendLine(">> Starting: Start Stack (compose only; run scripts/checks/tui_preflight.sh to rebuild images)")
				return m, tea.Batch(m.spin.Tick, m.startStackWith(false))
			case 3:
				m.appendLine(">> Starting: Self-Check")
				return m, tea.Batch(m.spin.Tick, m.startSelfCheck())
			}
			return m, tea.Batch(m.spin.Tick)
		}
		// all done
		m.quitting = true
		return m, tea.Quit
	case childExitMsg:
		m.stopHUD()
		// Child process for the current step finished; decide next action
		// When error occurs, append a clearer explanation to the log
		if msg.err != nil {
			m.appendLine(fmt.Sprintf("\n!! Step failed: %v", msg.err))
			m.appendLine(fmt.Sprintf("!! Check the log for details: %s", m.logPath))
		}
		switch m.idx {
		case 0:
			// Doctor done
			m.steps[0].endTime = time.Now()
			if msg.err != nil {
				m.steps[0].status = stepError
				m.steps[0].err = msg.err
			} else {
				m.steps[0].status = stepDone
			}
			// Advance to Check step
			m.idx = 1
			m.steps[1].status = stepRunning
			m.steps[1].startTime = time.Now()
			m.appendLine(">> Starting: Check & Install")
			return m, tea.Batch(m.spin.Tick, m.startCheck())
		case 1:
			// Check/Install phase machine
			switch m.checkPhase {
			case 0: // check
				if msg.err != nil {
					// Run install then re-check
					m.checkPhase = 1
					m.appendLine(">> Starting: Install dependencies")
					return m, m.startCheck()
				}
				m.steps[1].status = stepDone
				m.steps[1].endTime = time.Now()
				m.idx = 2
				m.steps[2].status = stepRunning
				m.steps[2].startTime = time.Now()
				m.appendLine(">> Starting: Start Stack (compose only; run scripts/checks/tui_preflight.sh to rebuild images)")
				return m, tea.Batch(m.spin.Tick, m.startStackWith(false))
			case 1: // install
				// After install always re-check
				m.checkPhase = 2
				m.appendLine(">> Starting: Re-check")
				return m, m.startCheck()
			case 2: // re-check
				if msg.err != nil {
					m.steps[1].status = stepError
					m.steps[1].err = msg.err
					m.steps[1].endTime = time.Now()
					return m, nil
				}
				m.steps[1].status = stepDone
				m.steps[1].endTime = time.Now()
				m.idx = 2
				m.steps[2].status = stepRunning
				m.steps[2].startTime = time.Now()
				m.appendLine(">> Starting: Start Stack")
				return m, tea.Batch(m.spin.Tick, m.startStackWith(false))
			}
		case 2:
			// Stack start finished
			m.steps[2].endTime = time.Now()
			if msg.err != nil {
				m.steps[2].status = stepError
				m.steps[2].err = msg.err
			} else {
				m.steps[2].status = stepDone
			}
			// Move to self-check step
			m.idx = 3
			m.steps[3].startTime = time.Now()
			m.steps[3].status = stepRunning
			m.appendLine(">> Starting: Self-Check (waiting for services to be ready...)")
			// Wait for Redis to be fully ready before running self-check
			return m, tea.Batch(m.spin.Tick, m.waitForRedisAndSelfCheck())
		case 3:
			// Self-Check finished
			m.steps[3].endTime = time.Now()
			if msg.err != nil {
				m.steps[3].status = stepError
				m.steps[3].err = msg.err
			} else {
				m.steps[3].status = stepDone
			}
			m.quitting = false // stay open
		}
		return m, nil
	case childStartedMsg:
		// Attach child handles received from Cmd and start spinner + readers
		if m.child != nil && m.child.Process != nil && m.child.ProcessState == nil {
			_ = m.child.Process.Kill()
		}
		m.child = msg.cmd
		m.reader = msg.reader
		m.ptyF = msg.ptyF
		m.logOn = true
		m.starting = false
		// Initialize startTime for first step if not already set
		if m.idx >= 0 && m.idx < len(m.steps) && m.steps[m.idx].startTime.IsZero() {
			m.steps[m.idx].startTime = time.Now()
		}
		if m.ptyF != nil {
			m.appendLine("(attached via PTY)")
		} else {
			m.appendLine("(attached via pipes)")
		}
		// schedule a no-output watchdog when using PTY during the stack step
		var cmds []tea.Cmd
		cmds = append(cmds, m.spin.Tick, readNext(msg.reader), m.waitChild(msg.cmd))
		// In some terminals (e.g., VS Code), PTY output may not flow. If we
		// started a PTY-backed child, arm a watchdog to fall back to pipes.
		if m.ptyF != nil {
			// Doctor (0), Start stack (2), Self-Check (3)
			switch m.idx {
			case 0, 2, 3:
				cmds = append(cmds, noOutputAfter(3*time.Second))
			}
		}
		// step started — begin streaming and waiting for exit
		return m, tea.Batch(cmds...)
	case logMsg:
		// append streaming logs; actual viewport render happens on flushTick
		if m.logOn {
			s := string(msg)
			if s != "" {
				m.lastLog = time.Now()
				m.pending += s + "\n"
				if m.logFile != nil {
					_, _ = m.logFile.WriteString(s + "\n")
				}
			}
			// parse coarse build progress, e.g.: "(150/150)"
			if i := strings.Index(s, "("); i != -1 {
				if j := strings.Index(s[i:], ")"); j > 0 {
					pair := s[i+1 : i+j]
					parts := strings.Split(pair, "/")
					if len(parts) == 2 {
						if cur, err1 := strconv.Atoi(strings.TrimSpace(parts[0])); err1 == nil {
							if tot, err2 := strconv.Atoi(strings.TrimSpace(parts[1])); err2 == nil && tot > 0 {
								m.progCur, m.progTot = cur, tot
							}
						}
					}
				}
			}
			// capture current step line starting with "=> " (some buildx outputs)
			ts := strings.TrimSpace(s)
			if strings.HasPrefix(ts, "=> ") {
				m.lastStep = strings.TrimSpace(strings.TrimPrefix(ts, "=> "))
			}

			// Parse CMake progress: [ 45%] Building CXX object ...
			if strings.Contains(ts, "%]") {
				if i := strings.Index(ts, "["); i != -1 {
					if j := strings.Index(ts[i:], "%]"); j > 0 {
						pctStr := strings.TrimSpace(ts[i+1 : i+j])
						if pct, err := strconv.Atoi(pctStr); err == nil && pct >= 0 && pct <= 100 {
							// Extract target description
							rest := ts[i+j+2:]
							rest = strings.TrimSpace(rest)
							if len(rest) > 60 {
								rest = rest[:60] + "..."
							}
							m.lastStep = fmt.Sprintf("CMake [%d%%] %s", pct, rest)
							m.progCur = pct
							m.progTot = 100
						}
					}
				}
			}

			// Parse Go build verbose output: # github.com/mfahsold/fluxibri_core/pkg/...
			if strings.HasPrefix(ts, "# github.com/mfahsold/fluxibri_core/") {
				pkg := strings.TrimPrefix(ts, "# github.com/mfahsold/fluxibri_core/")
				pkg = strings.TrimPrefix(pkg, "pkg/")
				pkg = strings.TrimPrefix(pkg, "cmd/")
				if len(pkg) > 50 {
					pkg = pkg[:50] + "..."
				}
				m.lastStep = fmt.Sprintf("Compiling: %s", pkg)
			}

			// Parse step announcements from build scripts: "▶ Configuring CMake ...", "▶ Building llama.cpp ..."
			if strings.HasPrefix(ts, "▶ ") {
				stepDesc := strings.TrimPrefix(ts, "▶ ")
				stepDesc = strings.TrimSuffix(stepDesc, " ...")
				stepDesc = strings.TrimSuffix(stepDesc, "...")
				m.lastStep = stepDesc
			}

			// buildx plain lines often start with "#<id> [target x/y] ..." or "#<id> CACHED/DONE"
			if strings.HasPrefix(ts, "#") {
				fields := strings.Fields(ts)
				if len(fields) > 0 {
					id := fields[0] // e.g., #7
					// map id -> target name when bracket present
					if lb := strings.Index(ts, "["); lb != -1 {
						if rb := strings.Index(ts[lb:], "]"); rb > 0 {
							bc := strings.TrimSpace(ts[lb+1 : lb+rb])
							toks := strings.Fields(bc)
							var name string
							var cur, tot int
							// target name is first token; there might be platform tokens; take first plain token
							if len(toks) > 0 {
								name = toks[0]
							}
							for _, tk := range toks {
								if strings.Contains(tk, "/") {
									parts := strings.SplitN(tk, "/", 2)
									c, e1 := strconv.Atoi(strings.TrimSpace(parts[0]))
									t, e2 := strconv.Atoi(strings.TrimSpace(parts[1]))
									if e1 == nil && e2 == nil && t > 0 {
										cur, tot = c, t
									}
								}
							}
							if name != "" {
								m.idMap[id] = name
								if tot > 0 {
									if _, ok := m.stepMap[name]; !ok {
										m.stepOrder = append(m.stepOrder, name)
									}
									m.stepMap[name] = [2]int{cur, tot}
									m.lastStep = fmt.Sprintf("%s %d/%d", name, cur, tot)
								}
							}
						}
					} else if len(fields) >= 2 && (fields[1] == "CACHED" || fields[1] == "DONE") {
						if name, ok := m.idMap[id]; ok {
							if pr, ok2 := m.stepMap[name]; ok2 {
								m.stepMap[name] = [2]int{pr[1], pr[1]}
							}
						}
					}
				}
			}
			// parse per-target step progress inside brackets: e.g. "[api_server build 7/8]" or "[#12 [api_server 7/8] ...]"
			if lb := strings.Index(ts, "["); lb != -1 {
				if rb := strings.Index(ts[lb:], "]"); rb > 0 {
					bc := strings.TrimSpace(ts[lb+1 : lb+rb])
					toks := strings.Fields(bc)
					// find token like 7/8
					var name string
					var stage string
					var cur, tot int
					for _, tk := range toks {
						if strings.Contains(tk, "/") {
							parts := strings.SplitN(tk, "/", 2)
							c, e1 := strconv.Atoi(strings.TrimSpace(parts[0]))
							t, e2 := strconv.Atoi(strings.TrimSpace(parts[1]))
							if e1 == nil && e2 == nil && t > 0 {
								cur, tot = c, t
							}
						}
					}
					name = ""
					if len(toks) > 0 {
						name = toks[0]
					}
					if tot > 0 && name != "" {
						if len(toks) > 1 {
							stage = toks[1]
						}
						if _, ok := m.stepMap[name]; !ok {
							m.stepOrder = append(m.stepOrder, name)
						}
						m.stepMap[name] = [2]int{cur, tot}
						if stage != "" {
							m.lastStep = fmt.Sprintf("%s %s %d/%d", name, stage, cur, tot)
						} else {
							m.lastStep = fmt.Sprintf("%s %d/%d", name, cur, tot)
						}
					} else if name != "" {
						// No explicit x/y yet (e.g., "[internal] booting buildkit"). Still surface it as current step
						m.lastStep = bc
					}
				}
			}
			// docker compose plain progress: lines often look like
			// "✔ Container api_server  Started" or "Network fluxibri_default  Created"
			if strings.Contains(ts, " Container ") || strings.HasPrefix(ts, "Container ") ||
				strings.Contains(ts, " Network ") || strings.HasPrefix(ts, "Network ") ||
				strings.Contains(ts, " Volume ") || strings.HasPrefix(ts, "Volume ") {
				toks := strings.Fields(ts)
				for i := 0; i < len(toks); i++ {
					if toks[i] == "Container" || toks[i] == "Network" || toks[i] == "Volume" {
						if i+1 < len(toks) {
							name := toks[i+1]
							status := toks[len(toks)-1]
							if _, ok := m.svcState[name]; !ok {
								m.svcOrder = append(m.svcOrder, name)
							}
							m.svcState[name] = status
						}
						break
					}
				}
			}
			// Kick off status HUD when job ids are announced
			if m.hudWatcher == nil {
				if jobID := extractJobID(s); jobID != "" {
					return m, tea.Batch(readNext(m.reader), m.startHUDWatcher(jobID))
				}
			}
			// Recalculate viewport height when summary lines may change
			if m.winW > 0 && m.winH > 0 {
				applyViewportResize(&m.vp, m.ptyF, tea.WindowSizeMsg{Width: m.winW, Height: m.winH}, m.reservedLines())
			}
			// schedule next read
			return m, readNext(m.reader)
		}
	case flushTick:
		// periodic render flush to keep UI responsive under heavy log streams
		if m.pending != "" {
			m.content += m.pending
			m.qLineCount += countLines(m.pending)
			m.pending = ""
			if m.qMaxLines > 0 && m.qLineCount > m.qMaxLines {
				m.content, m.qLineCount = dropFirstNLines(m.content, 200)
			}
			m.vp.SetContent(m.content)
			// Always auto-scroll to bottom so user sees latest logs
			// Users can scroll up manually if needed; viewport will stop auto-scrolling when manually scrolled
			m.vp.GotoBottom()
		}
		m.lastFlush = time.Now()
		return m, scheduleFlush(m.renderEvery)
	case noOutputTimeout:
		// If a step uses a PTY but no logs arrive, fall back to pipes.
		if m.ptyF != nil && (m.lastLog.IsZero() || time.Since(m.lastLog) > 3*time.Second) && !m.fellBack {
			m.appendLine("!! No logs received via PTY — falling back to pipes …")
			if m.child != nil && m.child.Process != nil {
				_ = m.child.Process.Kill()
			}
			if m.ptyF != nil {
				_ = m.ptyF.Close()
				m.ptyF = nil
			}
			m.fellBack = true
			switch m.idx {
			case 0:
				return m, tea.Batch(m.startDoctorWith(false))
			case 2:
				return m, tea.Batch(m.startStackWith(false))
			case 3:
				return m, tea.Batch(m.startSelfCheckWith(false))
			}
		}
	case procDone:
		// Log stream ended (EOF/EIO/closed). Do not update step status here;
		// childExitMsg (from Cmd.Wait) is authoritative for success/failure.
		m.logOn = false
		if m.ptyF != nil {
			_ = m.ptyF.Close()
			m.ptyF = nil
		}
	}
	// kick off first step using streaming sub-processes so logs persist
	if m.idx < len(m.steps) && m.steps[m.idx].status == stepPending {
		m.steps[m.idx].status = stepRunning
		if m.idx == 0 {
			m.appendLine(">> Starting: Doctor (auto-fix)")
			// Force pipes for Doctor to maximize compatibility
			return m, tea.Batch(m.spin.Tick, m.startDoctorWith(false))
		}
		if m.idx == 1 {
			m.appendLine(">> Starting: Check & Install")
			return m, tea.Batch(m.spin.Tick, m.startCheck())
		}
		if m.idx == 2 {
			m.appendLine(">> Starting: Start Stack (compose only; run scripts/checks/tui_preflight.sh to rebuild images)")
			return m, tea.Batch(m.spin.Tick, m.startStackWith(false))
		}
	}
	var cmd tea.Cmd
	m.spin, cmd = m.spin.Update(msg)
	return m, cmd
}

func (m quickUpModel) View() string {
	if m.quitting {
		// Final summary
		var b strings.Builder
		ok := true
		for _, st := range m.steps {
			if st.status == stepError {
				ok = false
				break
			}
		}
		if ok {
			b.WriteString(doneStyle.Render("✔ Up complete. API and services running."))
		} else {
			b.WriteString(errorStyle.Render("✖ Up encountered errors. Check logs."))
		}

		// Calculate and display timing summary
		var total time.Duration
		for _, st := range m.steps {
			if !st.startTime.IsZero() && !st.endTime.IsZero() {
				total += st.endTime.Sub(st.startTime)
			}
		}
		if total > 0 {
			b.WriteString("\n\n")
			b.WriteString(headerStyle.Render("📊 Phase Timings:"))
			b.WriteString("\n")
			for _, st := range m.steps {
				if !st.startTime.IsZero() && !st.endTime.IsZero() {
					dur := st.endTime.Sub(st.startTime).Round(time.Second)
					icon := "✔"
					style := doneStyle
					if st.status == stepError {
						icon = "✖"
						style = errorStyle
					}
					b.WriteString(fmt.Sprintf("   %s %s: %s\n", style.Render(icon), st.title, dur))
				}
			}
			b.WriteString(fmt.Sprintf("   %s Total: %s\n", headerStyle.Render("⏱"), total.Round(time.Second)))
		}

		b.WriteString("\nPress q to exit.\n")
		return b.String()
	}
	var b strings.Builder
	hdr := "Fluxibri Quick Up"
	b.WriteString(headerStyle.Render(hdr))
	b.WriteString("\n")
	if strings.TrimSpace(m.hudLine) != "" {
		b.WriteString(hudStyle.Render("Progress ") + hintStyle.Render(m.hudLine))
		b.WriteString("\n")
	}
	// Current step header
	if m.idx >= 0 && m.idx < len(m.steps) {
		b.WriteString(stepTitleStyle.Render("Current Step: ") + m.steps[m.idx].title)
		b.WriteString("\n")
	}
	// Live log viewport at the top (safe auto path)
	b.WriteString(renderViewportAuto(m.vp))
	b.WriteString("\n")
	// Show log path for discoverability
	if m.logPath != "" {
		b.WriteString(hintStyle.Render("Log file: ") + m.logPath)
		b.WriteString("\n")
	}
	// Heartbeat: show time of last received log line
	if !m.lastLog.IsZero() {
		b.WriteString(hintStyle.Render("Last log at: ") + m.lastLog.Format("15:04:05"))
		b.WriteString("\n")
	}
	// Stack summary under the log
	if m.progTot > 0 {
		b.WriteString(runningStyle.Render(fmt.Sprintf("Start progress: %d/%d", m.progCur, m.progTot)))
		b.WriteString("\n")
	}
	if m.lastStep != "" {
		b.WriteString(hintStyle.Render("Current: " + m.lastStep))
		b.WriteString("\n")
	}
	active := 0
	for i, name := range m.stepOrder {
		if i >= 6 {
			break
		}
		if pr, ok := m.stepMap[name]; ok && pr[1] > 0 {
			bar := miniBar(pr[0], pr[1], 20)
			b.WriteString(fmt.Sprintf("%-16s %s %d/%d\n", name+":", bar, pr[0], pr[1]))
			if pr[0] < pr[1] {
				active++
			}
		}
	}
	if active > 0 {
		b.WriteString(hintStyle.Render(fmt.Sprintf("Active tasks: %d", active)) + "\n")
	}
	shown := 0
	for i := len(m.svcOrder) - 1; i >= 0 && shown < 4; i-- {
		name := m.svcOrder[i]
		st := m.svcState[name]
		b.WriteString(fmt.Sprintf("%-16s %s\n", name+":", st))
		shown++
	}
	// If the stack step is running but we haven't received output yet, hint that we're waiting
	if m.idx == 2 && m.steps[2].status == stepRunning {
		if m.lastLog.IsZero() || time.Since(m.lastLog) > 3*time.Second {
			b.WriteString(hintStyle.Render("Waiting for stack logs … (ensure Docker is running and images are built via preflight)"))
			if strings.ToLower(viper.GetString("TERM_PROGRAM")) == "vscode" && m.ptyF != nil {
				b.WriteString(" ")
				b.WriteString(hintStyle.Render("(VS Code terminal detected; will fall back to pipes)"))
			}
			b.WriteString("\n")
		}
	}
	b.WriteString("\n")
	// Step list at the bottom
	for i, st := range m.steps {
		line := st.title
		var timing string
		// Add timing information if step has started
		if !st.startTime.IsZero() {
			if st.status == stepDone || st.status == stepError {
				// Show duration for completed steps
				duration := st.endTime.Sub(st.startTime).Round(time.Second)
				timing = fmt.Sprintf(" (%s)", duration)
			} else if st.status == stepRunning {
				// Show elapsed time for running step
				elapsed := time.Since(st.startTime).Round(time.Second)
				timing = fmt.Sprintf(" (%s elapsed)", elapsed)
			}
		}
		switch st.status {
		case stepPending:
			line = faintStyle.Render("• ") + line
		case stepRunning:
			line = runningStyle.Render(m.spin.View()+" ") + line + hintStyle.Render(timing)
		case stepDone:
			line = doneStyle.Render("✔ ") + line + hintStyle.Render(timing)
		case stepError:
			line = errorStyle.Render("✖ ") + line + hintStyle.Render(timing)
			if st.err != nil {
				line += " — " + st.err.Error()
			}
		}
		if i == m.idx && st.status == stepRunning {
			line = stepTitleStyle.Render(line)
		}
		b.WriteString(line)
		b.WriteString("\n")
	}
	// Next steps guidance on errors - show error details and remediation
	if m.steps[0].status == stepError || m.steps[1].status == stepError || m.steps[2].status == stepError || m.steps[3].status == stepError {
		b.WriteString("\n")
		b.WriteString(errorStyle.Render("⚠ Error Details:"))
		b.WriteString("\n")
		// Show actual error messages inline for immediate visibility
		for i, st := range m.steps {
			if st.status == stepError && st.err != nil {
				b.WriteString(errorStyle.Render(fmt.Sprintf("  Step %d (%s): %v", i+1, st.title, st.err)))
				b.WriteString("\n")
			}
		}
		b.WriteString("\n")
		b.WriteString(hintStyle.Render("Next steps:"))
		b.WriteString("\n")
		if m.steps[0].status == stepError {
			b.WriteString("  - Run 'fluxibri doctor -v' to see detailed diagnostics. Ensure Docker is running.\n")
		}
		if m.steps[1].status == stepError {
			b.WriteString("  - Run 'fluxibri check --strict -v'. If it reports missing tools, run 'fluxibri install -v' then retry.\n")
		}
		if m.steps[2].status == stepError {
			b.WriteString("  - Run 'scripts/checks/tui_preflight.sh --skip-build --skip-check' to rebuild images, then inspect 'docker compose ps'/'docker compose logs'.\n")
			b.WriteString("  - Alternatively, check the full log output above (scroll up) or in the log file shown above.\n")
		}
		if m.steps[3].status == stepError {
			b.WriteString("  - Ensure the stack is running with 'docker compose ps'. Check 'docker compose logs' for service errors.\n")
		}
		b.WriteString(hintStyle.Render(fmt.Sprintf("  Full log: %s", m.logPath)))
		b.WriteString("\n")
	}
	// no confirm prompt; q/Esc aborts immediately
	// Pin scroll indicator in the legend for consistency + version info
	total := m.vp.TotalLineCount()
	if total < 1 {
		total = 1
	}
	maxOff := total - m.vp.VisibleLineCount()
	if maxOff < 1 {
		maxOff = 1
	}
	pct := int(float64(m.vp.YOffset) * 100 / float64(maxOff))
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	legend := []string{"↑/↓", "scroll", "PgUp/PgDn", "page", "Home/End", "edge", "Mouse", "wheel"}
	if m.ptyF != nil {
		if m.inputOn {
			legend = append(legend, "Input", "ON (i)")
		} else {
			legend = append(legend, "Input", "off (i)")
		}
	}
	// Abort semantics: show clear next step for quit
	legend = append(legend, "q/Esc", "quit", "Q", "force quit")
	legend = append(legend, "Scroll", fmt.Sprintf("%3d%% (%d lines)", pct, total))
	legend = legendWithVersion(legend...)
	return renderScreen("", b.String(), legend...)
}

// reservedLines computes how many terminal rows are used outside the log viewport.
// It accounts for the header, summary blocks, step list, optional confirm prompt,
// and the footer legend (2 rows: blank + legend).
func (m *quickUpModel) reservedLines() int {
	lines := 0
	// Header
	lines += 1
	if strings.TrimSpace(m.hudLine) != "" {
		lines += 1
	}
	// Below the viewport:
	// 1 blank row after viewport
	lines += 1
	if m.progTot > 0 {
		lines += 1
	}
	if m.lastStep != "" {
		lines += 1
	}
	// Up to 6 per-target mini bars
	countBars := 0
	for i := 0; i < len(m.stepOrder) && countBars < 6; i++ {
		name := m.stepOrder[i]
		if pr, ok := m.stepMap[name]; ok && pr[1] > 0 {
			lines += 1
			countBars++
		}
	}
	// Optional Active tasks line
	// We can't cheaply recompute 'active' here; approximate by presence of any bar not done
	// Count as 1 when at least one bar exists
	if countBars > 0 {
		lines += 1
	}
	// Up to 4 recent service state lines
	if n := len(m.svcOrder); n > 0 {
		if n > 4 {
			n = 4
		}
		lines += n
	}
	// Blank spacer
	lines += 1
	// Step list
	lines += len(m.steps)
	// Confirm quit prompt (blank + one line)
	if m.confirmQuit {
		lines += 2
	}
	// Footer legend: blank + one legend row + trailing newline from renderScreen
	// Add 1 extra line to tolerate occasional wrapping in narrow terminals
	lines += 4
	// Safety margin to prevent accidental overflow in very narrow terminals
	if lines < 6 {
		lines = 6
	}
	return lines
}

// appendLine appends a line to the log viewport immediately (UI hinting).
func (m *quickUpModel) appendLine(s string) {
	if s == "" {
		return
	}
	if !strings.HasSuffix(s, "\n") {
		s += "\n"
	}
	m.content += s
	m.vp.SetContent(m.content)
	if m.logFile != nil {
		_, _ = m.logFile.WriteString(strings.TrimSuffix(s, "\n") + "\n")
	}
}

func (w *jobHUDWatcher) close() {
	if w == nil {
		return
	}
	if w.cancel != nil {
		w.cancel()
	}
	if w.sub != nil {
		_ = w.sub.Close()
	}
	if w.rdb != nil {
		_ = w.rdb.Close()
	}
}

func (m *quickUpModel) stopHUD() {
	if m.hudWatcher != nil {
		m.hudWatcher.close()
		m.hudWatcher = nil
	}
}

func (m quickUpModel) startHUDWatcher(jobID string) tea.Cmd {
	id := strings.TrimSpace(jobID)
	if id == "" {
		return nil
	}
	return func() tea.Msg {
		if err := config.LoadAll(); err != nil {
			return hudReadyMsg{err: err}
		}
		opts, err := config.RedisOptions()
		if err != nil || opts == nil {
			if err == nil {
				err = fmt.Errorf("redis not configured")
			}
			return hudReadyMsg{err: err}
		}
		rdb := redis.NewClient(opts)
		ctx, cancel := context.WithCancel(context.Background())
		watcher := &jobHUDWatcher{
			jobID:  id,
			hud:    commands.NewStatusHUD(id, false, nil),
			rdb:    rdb,
			ctx:    ctx,
			cancel: cancel,
		}
		if hash, err := rdb.HGetAll(ctx, "job_status:"+id).Result(); err == nil && len(hash) > 0 {
			if ev := commands.HashToEvent(hash); ev != nil {
				watcher.hud.HandleEvent(ev)
			}
		}
		sub := rdb.Subscribe(ctx, "status:"+id)
		if _, err := sub.ReceiveTimeout(ctx, 5*time.Second); err != nil {
			watcher.close()
			return hudReadyMsg{err: err}
		}
		watcher.sub = sub
		line := strings.TrimSpace(watcher.hud.Render())
		if line == "" {
			line = fmt.Sprintf("job %s awaiting status", id)
		}
		return hudReadyMsg{line: line, watcher: watcher}
	}
}

func waitHUDEvent(w *jobHUDWatcher) tea.Cmd {
	if w == nil {
		return nil
	}
	return func() tea.Msg {
		msg, err := w.sub.ReceiveMessage(w.ctx)
		if err != nil {
			w.close()
			return hudDoneMsg{err: err}
		}
		var done bool
		if ev, derr := commands.DecodeStatusPayload(msg.Payload); derr == nil && ev != nil {
			w.hud.HandleEvent(ev)
			if ev.Event == "COMPLETED" || ev.Event == "FAILED" {
				done = true
			}
		}
		line := strings.TrimSpace(w.hud.Render())
		if done {
			w.hud.Finish()
			w.close()
			return hudDoneMsg{line: line}
		}
		return hudUpdateMsg{line: line}
	}
}

func extractJobID(line string) string {
	idx := strings.Index(line, "Job ID:")
	if idx == -1 {
		return ""
	}
	return strings.TrimSpace(line[idx+len("Job ID:"):])
}

// runQuickUpTUI runs the Quick Up flow inside a Bubble Tea UI.
func runQuickUpTUI(role, controller, platforms string) error {
	if viper.GetString("DEBUG") != "" {
		_ = os.MkdirAll("logs", 0o755)
		if f, err := tea.LogToFile("logs/quickup_tui_debug.log", "debug"); err == nil {
			defer f.Close()
		}
	}
	opts := []tea.ProgramOption{}
	// Use alt screen and mouse by default; avoid both in VS Code terminal
	if strings.ToLower(viper.GetString("TERM_PROGRAM")) != "vscode" {
		opts = append(opts, tea.WithAltScreen(), tea.WithMouseCellMotion())
	}
	m := newQuickUpModel(role, controller, platforms)
	p := tea.NewProgram(m, opts...)
	// Protect against runaway UI by setting a generous deadline for the whole flow
	// (steps have their own timeouts internally).
	done := make(chan error, 1)
	go func() { _, err := p.Run(); done <- err }()
	select {
	case err := <-done:
		return err
	case <-time.After(2 * time.Hour):
		return fmt.Errorf("quick up timeout")
	}
}

// startDoctor runs 'fluxibri doctor --fix -v' and streams output.
func (m *quickUpModel) startDoctor() tea.Cmd { return m.startDoctorWith(m.preferPTY) }

func (m *quickUpModel) startDoctorWith(usePTY bool) tea.Cmd {
	return func() tea.Msg {
		c := exec.Command(os.Args[0], "doctor", "--fix", "-v")
		c.Env = append(os.Environ(), "NO_COLOR=1")
		// Prefer pipes in environments where PTY output can be swallowed
		if usePTY {
			if ptyFile, err := ptypkg.Start(c); err == nil && ptyFile != nil {
				r := bufio.NewReader(ptyFile)
				return childStartedMsg{cmd: c, reader: r, ptyF: ptyFile}
			}
			// fall through to pipes on PTY failure
		}
		stdout, err1 := c.StdoutPipe()
		if err1 != nil {
			return childExitMsg{err: fmt.Errorf("doctor stdout: %w", err1)}
		}
		stderr, err2 := c.StderrPipe()
		if err2 != nil {
			return childExitMsg{err: fmt.Errorf("doctor stderr: %w", err2)}
		}
		if err := c.Start(); err != nil {
			return childExitMsg{err: fmt.Errorf("doctor start: %w", err)}
		}
		r := mergeReaders(stdout, stderr)
		return childStartedMsg{cmd: c, reader: r, ptyF: nil}
	}
}

// startCheck runs check/install/re-check phases depending on m.checkPhase
func (m *quickUpModel) startCheck() tea.Cmd {
	return func() tea.Msg {
		var c *exec.Cmd
		switch m.checkPhase {
		case 0: // strict check
			c = exec.Command(os.Args[0], "check", "--strict", "-v")
		case 1: // install (needs PTY to allow sudo/password prompts)
			c = exec.Command(os.Args[0], "install", "--yes", "-v")
		case 2: // re-check
			c = exec.Command(os.Args[0], "check", "--strict", "-v")
		}
		c.Env = append(os.Environ(), "NO_COLOR=1")
		// For install phase, attach a PTY to support interactive prompts; checks use pipes
		if m.checkPhase == 1 {
			ptyFile, err := ptypkg.Start(c)
			if err != nil || ptyFile == nil {
				return childExitMsg{err: fmt.Errorf("install start: %w", err)}
			}
			r := bufio.NewReader(ptyFile)
			return childStartedMsg{cmd: c, reader: r, ptyF: ptyFile}
		}
		stdout, err1 := c.StdoutPipe()
		if err1 != nil {
			return childExitMsg{err: fmt.Errorf("%s stdout: %w", c.Args[1], err1)}
		}
		stderr, err2 := c.StderrPipe()
		if err2 != nil {
			return childExitMsg{err: fmt.Errorf("%s stderr: %w", c.Args[1], err2)}
		}
		if err := c.Start(); err != nil {
			return childExitMsg{err: fmt.Errorf("%s start: %w", c.Args[1], err)}
		}
		r := mergeReaders(stdout, stderr)
		return childStartedMsg{cmd: c, reader: r, ptyF: nil}
	}
}

// startStack runs the installer in compose-only mode so the stack starts using
// previously built images.
func (m *quickUpModel) startStack() tea.Cmd {
	return m.startStackWith(m.preferPTY)
}

// startStackWith allows choosing PTY or pipes explicitly
func (m *quickUpModel) startStackWith(usePTY bool) tea.Cmd {
	return func() tea.Msg {
		args := []string{"install", "stack", "--mode", "docker", "--build=false", "--push=false", "--compose", "-v"}
		if m.role != "" {
			args = append(args, "--role", m.role)
		}
		if m.ctl != "" {
			args = append(args, "--controller", m.ctl)
		}
		if m.plats != "" {
			args = append(args, "--platform", m.plats)
		}
		c := exec.Command(os.Args[0], args...)
		c.Env = append(os.Environ(),
			"COMPOSE_PROGRESS=plain",
			"DOCKER_BUILDKIT=1",
			"FLUXIBRI_SKIP_COMPOSE_BUILD=1",
			"NO_COLOR=1",
		)
		// Attach PTY when requested
		if usePTY {
			if ptyFile, err := ptypkg.Start(c); err == nil && ptyFile != nil {
				r := bufio.NewReader(ptyFile)
				return childStartedMsg{cmd: c, reader: r, ptyF: ptyFile}
			}
			// fall through to pipes on failure
		}
		stdout, err1 := c.StdoutPipe()
		if err1 != nil {
			return childExitMsg{err: fmt.Errorf("stack stdout: %w", err1)}
		}
		stderr, err2 := c.StderrPipe()
		if err2 != nil {
			return childExitMsg{err: fmt.Errorf("stack stderr: %w", err2)}
		}
		if err := c.Start(); err != nil {
			return childExitMsg{err: fmt.Errorf("stack start: %w", err)}
		}
		r := mergeReaders(stdout, stderr)
		return childStartedMsg{cmd: c, reader: r, ptyF: nil}
	}
}

// startSelfCheck runs 'fluxibri self-check' to verify Redis, Retriever and Orchestrator.
func (m *quickUpModel) startSelfCheck() tea.Cmd { return m.startSelfCheckWith(m.preferPTY) }

func (m *quickUpModel) startSelfCheckWith(usePTY bool) tea.Cmd {
	return func() tea.Msg {
		c := exec.Command(os.Args[0], "self-check")
		c.Env = append(os.Environ(), "NO_COLOR=1")
		if usePTY {
			if ptyFile, err := ptypkg.Start(c); err == nil && ptyFile != nil {
				r := bufio.NewReader(ptyFile)
				return childStartedMsg{cmd: c, reader: r, ptyF: ptyFile}
			}
		}
		stdout, err1 := c.StdoutPipe()
		if err1 != nil {
			return childExitMsg{err: fmt.Errorf("self-check stdout: %w", err1)}
		}
		stderr, err2 := c.StderrPipe()
		if err2 != nil {
			return childExitMsg{err: fmt.Errorf("self-check stderr: %w", err2)}
		}
		if err := c.Start(); err != nil {
			return childExitMsg{err: fmt.Errorf("self-check start: %w", err)}
		}
		r := mergeReaders(stdout, stderr)
		return childStartedMsg{cmd: c, reader: r, ptyF: nil}
	}
}

// waitForRedisAndSelfCheck waits for Redis to be ready before running self-check
func (m *quickUpModel) waitForRedisAndSelfCheck() tea.Cmd {
	return func() tea.Msg {
		// Wait for Redis to be ready (max 30 seconds)
		redisAddr := "localhost:6379"
		if addr := viper.GetString("REDIS_ADDR"); addr != "" {
			redisAddr = addr
		}
		deadline := time.Now().Add(30 * time.Second)
		for time.Now().Before(deadline) {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			client := redis.NewClient(&redis.Options{
				Addr: redisAddr,
			})
			if err := client.Ping(ctx).Err(); err == nil {
				client.Close()
				cancel()
				// Redis is ready, wait a bit more for orchestrator and retriever
				time.Sleep(3 * time.Second)
				// Now run self-check
				return m.startSelfCheckWith(m.preferPTY)()
			}
			client.Close()
			cancel()
			time.Sleep(500 * time.Millisecond)
		}
		// Timeout waiting for Redis, but still try self-check
		return m.startSelfCheckWith(m.preferPTY)()
	}
}

func (m *quickUpModel) waitChild(c *exec.Cmd) tea.Cmd {
	return func() tea.Msg {
		if c == nil || c.Process == nil {
			return childExitMsg{err: fmt.Errorf("child not running (spawn failed); re-run this step outside TUI for details")}
		}
		err := c.Wait()
		m.logOn = false
		if m.ptyF != nil {
			_ = m.ptyF.Close()
			m.ptyF = nil
		}
		return childExitMsg{err: err}
	}
}

func miniBar(cur, tot, width int) string {
	if tot <= 0 {
		tot = 1
	}
	if width <= 0 {
		width = 10
	}
	filled := cur * width / tot
	if filled < 0 {
		filled = 0
	}
	if filled > width {
		filled = width
	}
	return strings.Repeat("#", filled) + strings.Repeat("-", width-filled)
}
