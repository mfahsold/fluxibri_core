// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

//lint:file-ignore U1000 Some ops helpers are staged for future flows

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	ptypkg "github.com/creack/pty"
	"github.com/spf13/viper"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/workspace"
)

type logMsg string

// Emitted after a watchdog delay to trigger PTY→pipes fallback when needed
type noOutputTimeout struct{}

// procDone indicates the log stream reached EOF/EIO; it does not reflect the
// child process exit status.
type procDone struct{ err error }

// procExit carries the child process exit error/status from Cmd.Wait().
type procExit struct {
	cmd *exec.Cmd
	err error
}

type opModel struct {
	title          string
	cmd            *exec.Cmd
	outR           *bufio.Reader
	ptyF           *os.File
	vp             viewport.Model
	spin           spinner.Model
	running        bool
	err            error
	content        string
	lines          []string
	logBuilder     strings.Builder
	lineCount      int
	maxLines       int
	mouseOn        bool
	inputOn        bool
	logFile        *os.File
	logPath        string
	lastLog        time.Time
	fellBack       bool
	noOutputWarned bool
	// aggregated rendering
	pending     bool
	lastFlush   time.Time
	renderEvery time.Duration
}

var logReadBufPool = sync.Pool{
	New: func() any {
		buf := make([]byte, 16*1024)
		return &buf
	},
}

var pipeCopyBufPool = sync.Pool{
	New: func() any {
		buf := make([]byte, 16*1024)
		return &buf
	},
}

func newOpModel(title string, cmd *exec.Cmd, reader *bufio.Reader, ptyFile *os.File) *opModel {
	vp := viewport.New(100, 20)
	// Faster wheel scrolling for logs
	vp.MouseWheelDelta = 5
	// Enable horizontal scrolling with arrow keys/shift+wheel
	vp.SetHorizontalStep(4)
	sp := spinner.New()
	sp.Spinner = spinner.MiniDot
	// tee log to file by default
	now := time.Now()
	lf, logPath, err := workspace.OpenOperationLog("op", title, now)
	if err != nil && logPath != "" {
		fmt.Fprintf(os.Stderr, "⚠️  could not open op log %s: %v\n", logPath, err)
	}
	m := &opModel{title: title, cmd: cmd, outR: reader, ptyF: ptyFile, vp: vp, spin: sp, running: true, mouseOn: true, maxLines: 5000, logFile: lf, logPath: logPath, lines: make([]string, 0, 512)}
	// Batch viewport renders to reduce SetContent churn on fast streams
	m.renderEvery = time.Duration(envInt("FLUXIBRI_TUI_RENDER_MS", 120)) * time.Millisecond
	if lf != nil {
		fmt.Fprintf(lf, "%s — %s\n", title, now.Format("20060102-150405"))
		fmt.Fprintf(lf, "Version: %s\n\n", versionString())
		workspace.WriteJSONEvent(lf, map[string]any{
			"type":    "op_start",
			"title":   title,
			"ts":      now.Format(time.RFC3339Nano),
			"version": versionString(),
		})
	}
	return m
}

// runCommandTUI executes the provided command inside the standard log viewport UI.
// extraEnv allows callers to inject/override environment variables for the child process.
func runCommandTUI(title string, command []string, extraEnv map[string]string) error {
	if len(command) == 0 {
		return fmt.Errorf("missing command for %s", title)
	}
	exe := command[0]
	args := command[1:]
	c := exec.Command(exe, args...)
	if len(extraEnv) > 0 {
		env := append([]string{}, os.Environ()...)
		for k, v := range extraEnv {
			env = append(env, fmt.Sprintf("%s=%s", k, v))
		}
		c.Env = env
	}
	var (
		reader  *bufio.Reader
		ptyFile *os.File
	)
	if pf, err := ptypkg.Start(c); err == nil && pf != nil {
		ptyFile = pf
		reader = bufio.NewReader(pf)
	} else {
		if pf != nil {
			_ = pf.Close()
		}
		stdout, err1 := c.StdoutPipe()
		if err1 != nil {
			return err1
		}
		stderr, err2 := c.StderrPipe()
		if err2 != nil {
			return err2
		}
		if err := c.Start(); err != nil {
			return err
		}
		reader = mergeReaders(stdout, stderr)
	}
	if reader == nil {
		return fmt.Errorf("no log reader available for %s", title)
	}
	m := newOpModel(title, c, reader, ptyFile)
	opts := []tea.ProgramOption{}
	if strings.ToLower(config.GetEnvDirect("TERM_PROGRAM")) != "vscode" {
		opts = append(opts, tea.WithAltScreen(), tea.WithMouseCellMotion())
	}
	_, err := tea.NewProgram(m, opts...).Run()
	return err
}

// periodic flush tick message to batch render updates
type opsFlushTick struct{}

func scheduleOpsFlush(d time.Duration) tea.Cmd {
	if d <= 0 {
		d = 120 * time.Millisecond
	}
	return tea.Tick(d, func(time.Time) tea.Msg { return opsFlushTick{} })
}

func (m *opModel) Init() tea.Cmd {
	cmds := []tea.Cmd{m.spin.Tick, readNext(m.outR), waitForExit(m.cmd), scheduleOpsFlush(m.renderEvery)}
	if m.ptyF != nil {
		cmds = append(cmds, noOutputAfter(3*time.Second))
	}
	return tea.Batch(cmds...)
}

func (m *opModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		if msg.String() == "q" || msg.String() == "ctrl+c" || msg.String() == "esc" {
			if m.cmd != nil && m.running {
				_ = m.cmd.Process.Kill()
			}
			return m, tea.Quit
		}
		// Scroll by default; toggle input mode with 'i' to pass keys to child PTY
		var vcmd tea.Cmd
		var handled bool
		m.vp, m.mouseOn, m.inputOn, vcmd, handled = handleTUIKey(m.vp, m.ptyF, m.mouseOn, m.inputOn, msg)
		if handled {
			return m, vcmd
		}
		return m, nil
	case tea.MouseMsg:
		// Forward mouse wheel/motion events to the viewport
		var vcmd tea.Cmd
		m.vp, vcmd = m.vp.Update(msg)
		return m, vcmd
	case tea.WindowSizeMsg:
		// Reserve dynamic space: header(1) + newline after viewport(1) +
		// renderScreen gap before legend(1) + legend(1) + trailing newline(1) + safety(2)
		// Total = 10; larger cushion handles occasional legend wrapping and
		// avoids footer duplication across terminals.
		applyViewportResize(&m.vp, m.ptyF, msg, 10)
		return m, nil
	case logMsg:
		wasBottom := m.vp.AtBottom()
		line := string(msg)
		m.appendLogLine(line)
		if m.logFile != nil {
			_, _ = m.logFile.WriteString(line + "\n")
		}
		m.lastLog = time.Now()
		m.noOutputWarned = false
		if wasBottom {
			m.vp.GotoBottom()
		}
		// mark pending; opsFlushTick will push SetContent at cadence
		m.pending = true
		return m, readNext(m.outR)
	case opsFlushTick:
		// Only push content when something changed since last tick
		if m.pending {
			wasBottom := m.vp.AtBottom()
			m.content = m.logBuilder.String()
			m.vp.SetContent(m.content)
			if wasBottom {
				m.vp.GotoBottom()
			}
			m.pending = false
			m.lastFlush = time.Now()
		}
		return m, scheduleOpsFlush(m.renderEvery)
	case procDone:
		// Log stream ended. Keep running state until we get procExit with
		// the actual child status, then update header appropriately.
		m.running = false
		if m.ptyF != nil {
			_ = m.ptyF.Close()
			m.ptyF = nil
		}
		return m, nil
	case noOutputTimeout:
		if !m.running {
			return m, nil
		}
		idle := m.lastLog.IsZero() || time.Since(m.lastLog) > 3*time.Second
		// Fallback to pipes if PTY produced no logs for a few seconds.
		if idle && m.ptyF != nil && !m.fellBack {
			// Inform the user in the viewport
			m.appendLogLine("!! No logs received via PTY — falling back to pipes …")
			m.pending = true
			// Kill current child and close PTY
			if m.cmd != nil && processAlive(m.cmd) {
				_ = m.cmd.Process.Kill()
			}
			_ = m.ptyF.Close()
			m.ptyF = nil
			m.fellBack = true
			// Re‑spawn the same command with pipes
			exe := m.cmd.Path
			args := []string{}
			if len(m.cmd.Args) > 1 {
				args = append(args, m.cmd.Args[1:]...)
			}
			prev := m.cmd
			c := exec.Command(exe, args...)
			if prev != nil {
				if len(prev.Env) > 0 {
					c.Env = append([]string(nil), prev.Env...)
				}
				if prev.Dir != "" {
					c.Dir = prev.Dir
				}
				if prev.SysProcAttr != nil {
					attrCopy := *prev.SysProcAttr
					c.SysProcAttr = &attrCopy
				}
			}
			reportFallbackErr := func(stage string, err error) (tea.Model, tea.Cmd) {
				if err == nil {
					return m, nil
				}
				msg := fmt.Sprintf("!! Pipe fallback failed (%s): %v", stage, err)
				m.appendLogLine(msg)
				m.pending = true
				if m.logFile != nil {
					fmt.Fprintln(m.logFile, msg)
					workspace.WriteJSONEvent(m.logFile, map[string]any{
						"type":  "pipe_fallback_error",
						"stage": stage,
						"error": err.Error(),
						"ts":    time.Now().Format(time.RFC3339Nano),
					})
				}
				m.err = fmt.Errorf("pipe fallback (%s): %w", stage, err)
				m.running = false
				return m, nil
			}
			stdout, err1 := c.StdoutPipe()
			if err1 != nil {
				return reportFallbackErr("stdout pipe", err1)
			}
			stderr, err2 := c.StderrPipe()
			if err2 != nil {
				return reportFallbackErr("stderr pipe", err2)
			}
			if err := c.Start(); err != nil {
				return reportFallbackErr("start", err)
			}
			m.cmd = c
			m.outR = mergeReaders(stdout, stderr)
			m.noOutputWarned = false
			// Continue streaming and waiting for exit
			return m, tea.Batch(readNext(m.outR), waitForExit(m.cmd), noOutputAfter(3*time.Second))
		}
		if idle && (m.fellBack || m.ptyF == nil) && !m.noOutputWarned {
			warn := "!! No logs from pipe fallback in 3s — job still running. Press q to abort if stalled."
			m.appendLogLine(warn)
			m.pending = true
			if m.logFile != nil {
				fmt.Fprintln(m.logFile, warn)
				workspace.WriteJSONEvent(m.logFile, map[string]any{
					"type":  "pipe_silence_warning",
					"error": "no_output",
					"ts":    time.Now().Format(time.RFC3339Nano),
				})
			}
			m.noOutputWarned = true
		}
		if m.running {
			return m, noOutputAfter(3 * time.Second)
		}
		return m, nil
	case procExit:
		if msg.cmd != nil && msg.cmd != m.cmd {
			// Stale exit from a superseded child; ignore so the new run keeps streaming.
			return m, nil
		}
		m.err = msg.err
		if m.logFile != nil {
			workspace.WriteJSONEvent(m.logFile, map[string]any{
				"type":  "op_exit",
				"title": m.title,
				"ok":    m.err == nil,
				"error": errorString(m.err),
				"ts":    time.Now().Format(time.RFC3339Nano),
			})
			_ = m.logFile.Close()
		}
		return m, nil
	}
	var cmd tea.Cmd
	m.spin, cmd = m.spin.Update(msg)
	return m, cmd
}

func (m *opModel) View() string {
	header := m.title
	if m.running {
		header = m.spin.View() + " " + header
	} else if m.err != nil {
		header = "✖ " + header + " — " + m.err.Error()
	} else {
		header = "✔ " + header
	}
	var b strings.Builder
	fmt.Fprintln(&b, header)
	// Viewport (optionally with a visible scrollbar on the right)
	fmt.Fprintln(&b, renderViewportAuto(m.vp))
	if m.logPath != "" {
		fmt.Fprintln(&b, hintStyle.Render("Log file: ")+m.logPath)
	}
	// Helpful next steps when a command fails
	if m.err != nil {
		lt := strings.ToLower(m.title)
		if strings.Contains(lt, "self-check") {
			fmt.Fprintln(&b, hintStyle.Render("Next: start the stack (fluxibri devstack or Quick Up), or set ORCHESTRATOR_ADDR=host:port then rerun self-check."))
		} else if strings.Contains(lt, "doctor") {
			fmt.Fprintln(&b, hintStyle.Render("Tip: ensure Docker is running. Re-run with -v or check 'docker info' for details."))
		} else if strings.Contains(lt, "dev stack") {
			fmt.Fprintln(&b, hintStyle.Render("Tip: toggle input with 'i' when prompted. Ensure libllama.a exists (scripts/setup_llama_cpp.sh), Go toolchain is OK, and run 'fluxibri check --strict -v' for details."))
		}
	}
	// Compute numeric scroll indicator, but render it in the footer legend so it stays pinned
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
	// Show current input passthrough state and a numeric scroll indicator
	if m.inputOn {
		legend = append(legend, "Input", "ON (i)")
	} else {
		legend = append(legend, "Input", "off (i)")
	}
	legend = append(legend, "q/Esc", "quit")
	legend = append(legend, "Scroll", fmt.Sprintf("%3d%% (%d lines)", pct, total))
	legend = legendWithVersion(legend...)
	return renderScreen("", b.String(), legend...)
}

// readNext schedules a read from the child process output. It reads available
// data without blocking indefinitely for a newline.
func readNext(r *bufio.Reader) tea.Cmd {
	return func() tea.Msg {
		// Blocking read loop running in a Bubble Tea command goroutine.
		// It only returns when data or an error is available to keep the UI responsive.
		bufPtr := logReadBufPool.Get().(*[]byte)
		buf := *bufPtr
		defer func() {
			*bufPtr = buf
			logReadBufPool.Put(bufPtr)
		}()
		for {
			n, err := r.Read(buf)
			if n > 0 {
				return logMsg(string(buf[:n]))
			}
			if err != nil {
				// Treat normal stream-termination and PTY closure errors as done.
				if errors.Is(err, io.EOF) || errors.Is(err, os.ErrClosed) || errors.Is(err, syscall.EIO) {
					return procDone{err: nil}
				}
				// Be defensive: some platforms return strings like "file already closed".
				es := strings.ToLower(err.Error())
				if strings.Contains(es, "file already closed") || strings.Contains(es, "input/output error") || strings.Contains(es, "bad file descriptor") {
					return procDone{err: nil}
				}
				// Unexpected error: log once, then mark done to avoid noisy loops.
				return procDone{err: fmt.Errorf("read error: %w", err)}
			}
			// n==0 && err==nil — rare, try again
			// loop continues
		}
	}
}

// waitForExit waits for the child command to exit and returns procExit with
// its error (nil on success). This allows the UI to render a red header when
// the command fails instead of showing a misleading green check mark.
func waitForExit(c *exec.Cmd) tea.Cmd {
	return func() tea.Msg {
		if c == nil {
			return procExit{cmd: c, err: fmt.Errorf("child not started")}
		}
		err := c.Wait()
		return procExit{cmd: c, err: err}
	}
}

// noOutputAfter schedules a watchdog message after d. The receiver decides
// whether to act (e.g., fallback from PTY to pipes in Quick Up build step).
func noOutputAfter(d time.Duration) tea.Cmd {
	return tea.Tick(d, func(time.Time) tea.Msg { return noOutputTimeout{} })
}

func (m *opModel) appendLogLine(line string) {
	if m.lines == nil {
		m.lines = make([]string, 0, 512)
	}
	m.lines = append(m.lines, line)
	if len(m.lines) > m.maxLines {
		drop := 200
		if drop >= len(m.lines) {
			drop = len(m.lines) / 2
			if drop < 1 {
				drop = 1
			}
		}
		copy(m.lines, m.lines[drop:])
		m.lines = m.lines[:len(m.lines)-drop]
		m.lineCount = len(m.lines)
		m.rebuildLogBuilder()
	} else {
		m.logBuilder.WriteString(line)
		m.logBuilder.WriteByte('\n')
		m.lineCount = len(m.lines)
	}
	m.content = m.logBuilder.String()
	m.vp.SetContent(m.content)
}

func (m *opModel) rebuildLogBuilder() {
	m.logBuilder.Reset()
	for _, ln := range m.lines {
		m.logBuilder.WriteString(ln)
		m.logBuilder.WriteByte('\n')
	}
}

// runSelfCheckTUI streams the self-check output.
func runSelfCheckTUI() error {
	return runCommandTUI("Self-Check (Redis, Retriever, Orchestrator)", []string{os.Args[0], "self-check"}, nil)
}

// runDevUpTUI starts the bare‑metal dev‑up (no Docker compose) and streams logs.
func runDevUpTUI() error {
	// Keep a manual escape hatch for plain logging when needed.
	if viper.GetString("FLUXIBRI_TUI_PLAIN") == "1" {
		fmt.Println("Dev Up (plain mode) — press Ctrl+C to stop")
		exe := os.Args[0]
		c := exec.Command(exe, "dev-up")
		c.Env = append(os.Environ(), "FLUXIBRI_AUTO_CLEAN=1")
		p, err := startProcessLogged("dev_up_plain", c)
		if err != nil {
			return err
		}
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
		<-sig
		stopProcess(p)
		return nil
	}
	return runFluxDashboard()
}

// mergeReaders copies all readers concurrently into a single pipe-backed reader.
func mergeReaders(rs ...io.Reader) *bufio.Reader {
	switch len(rs) {
	case 0:
		return bufio.NewReader(strings.NewReader(""))
	case 1:
		return bufio.NewReader(rs[0])
	}
	pr, pw := io.Pipe()
	var wg sync.WaitGroup
	for _, r := range rs {
		if r == nil {
			continue
		}
		wg.Add(1)
		go func(r io.Reader) {
			defer wg.Done()
			bufPtr := pipeCopyBufPool.Get().(*[]byte)
			buf := *bufPtr
			_, _ = io.CopyBuffer(pw, r, buf)
			*bufPtr = buf
			pipeCopyBufPool.Put(bufPtr)
		}(r)
	}
	go func() {
		wg.Wait()
		_ = pw.Close()
	}()
	return bufio.NewReader(pr)
}

func runNodesListTUI() error {
	return runCommandTUI("Nodes Registry (controller)", []string{os.Args[0], "nodes", "list"}, nil)
}

func runInstallStackTUI(role string) error {
	role = strings.ToLower(strings.TrimSpace(role))
	title := fmt.Sprintf("Install Stack (%s)", role)
	args := []string{os.Args[0], "install", "stack", "--role", role}
	if role == "workers" {
		if ctrl := strings.TrimSpace(viper.GetString("FLUXIBRI_CONTROLLER")); ctrl != "" {
			args = append(args, "--controller", ctrl)
		}
	}
	return runCommandTUI(title, args, nil)
}

func runBootstrapWorkerTUI() error {
	return runCommandTUI("Bootstrap Worker Node", []string{os.Args[0], "bootstrap-worker"}, nil)
}

func runUnitTestsTUI() error {
	env := map[string]string{
		"QUICKSTART_TEST_MODE": "changed",
	}
	// Honour explicit TEST_PROFILE overrides; default to pure when unset.
	if os.Getenv("TEST_PROFILE") == "" {
		env["TEST_PROFILE"] = "pure"
	}
	return runCommandTUI("Quick Tests (changed-only)", []string{"make", "test-quick"}, env)
}

func runWarpIngestTUI() error {
	env := map[string]string{"WARP_INGEST_REBUILD": "1"}
	args := []string{"go", "run", "./cmd/warp_ingest", "--rebuild-warp"}
	return runCommandTUI("Warp Ingest (incremental)", args, env)
}

// writeKeyToPTY maps Bubble Tea key messages to bytes for the child PTY.
// Minimal, but handles common keys for prompts (Enter/Backspace/Tab) and arrows.
func writeKeyToPTY(w io.Writer, k tea.KeyMsg) error {
	// Prefer explicit runes
	if len(k.Runes) > 0 {
		_, err := w.Write([]byte(string(k.Runes)))
		return err
	}
	switch k.Type {
	case tea.KeyEnter:
		_, err := w.Write([]byte("\n"))
		return err
	case tea.KeyBackspace:
		_, err := w.Write([]byte{0x7f}) // DEL
		return err
	case tea.KeyTab:
		_, err := w.Write([]byte("\t"))
		return err
	case tea.KeyUp:
		_, err := w.Write([]byte("\x1b[A"))
		return err
	case tea.KeyDown:
		_, err := w.Write([]byte("\x1b[B"))
		return err
	case tea.KeyRight:
		_, err := w.Write([]byte("\x1b[C"))
		return err
	case tea.KeyLeft:
		_, err := w.Write([]byte("\x1b[D"))
		return err
	default:
		// best-effort: try string form if it's a single printable character
		s := k.String()
		if len(s) == 1 && s[0] >= 0x20 && s[0] != 0x7f {
			_, err := w.Write([]byte(s))
			return err
		}
	}
	return nil
}
