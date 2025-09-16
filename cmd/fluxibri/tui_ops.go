package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"

	"time"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	ptypkg "github.com/creack/pty"
	"syscall"
)

type logMsg string

// Emitted after a watchdog delay to trigger PTY→pipes fallback when needed
type noOutputTimeout struct{}

// procDone indicates the log stream reached EOF/EIO; it does not reflect the
// child process exit status.
type procDone struct{ err error }

// procExit carries the child process exit error/status from Cmd.Wait().
type procExit struct{ err error }

type opModel struct {
	title     string
	cmd       *exec.Cmd
	outR      *bufio.Reader
	ptyF      *os.File
	vp        viewport.Model
	spin      spinner.Model
	running   bool
	err       error
	content   string
	lineCount int
	maxLines  int
	mouseOn   bool
	inputOn   bool
    logFile   *os.File
    logPath   string
    lastLog   time.Time
    fellBack  bool
}

func newOpModel(title string, cmd *exec.Cmd, ptyFile *os.File) opModel {
	vp := viewport.New(100, 20)
	// Faster wheel scrolling for logs
	vp.MouseWheelDelta = 5
	// Enable horizontal scrolling with arrow keys/shift+wheel
	vp.SetHorizontalStep(4)
	sp := spinner.New()
	sp.Spinner = spinner.MiniDot
	// tee log to file by default
	_ = os.MkdirAll("logs", 0o755)
	ts := time.Now().Format("20060102-150405")
	slug := sanitizeFilename(title)
	logPath := fmt.Sprintf("logs/op_%s_%s.log", slug, ts)
	lf, _ := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	m := opModel{title: title, cmd: cmd, outR: bufio.NewReader(ptyFile), ptyF: ptyFile, vp: vp, spin: sp, running: true, mouseOn: true, maxLines: 5000, logFile: lf, logPath: logPath}
	if lf != nil {
		fmt.Fprintf(lf, "%s — %s\n", title, ts)
		fmt.Fprintf(lf, "Version: %s\n\n", versionString())
		writeJSONLEvent(lf, map[string]any{"type": "op_start", "title": title, "ts": time.Now().Format(time.RFC3339Nano), "version": versionString()})
	}
	return m
}

func (m opModel) Init() tea.Cmd {
    cmds := []tea.Cmd{m.spin.Tick, readNext(m.outR), waitForExit(m.cmd)}
    if m.ptyF != nil {
        cmds = append(cmds, noOutputAfter(3*time.Second))
    }
    return tea.Batch(cmds...)
}

func (m opModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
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
        m.content += line + "\n"
        m.vp.SetContent(m.content)
        if m.logFile != nil {
            _, _ = m.logFile.WriteString(line + "\n")
        }
        m.lastLog = time.Now()
        m.lineCount++
		if m.lineCount > m.maxLines {
			m.content, m.lineCount = dropFirstNLines(m.content, 200)
			m.vp.SetContent(m.content)
		}
		if wasBottom {
			m.vp.GotoBottom()
		}
		return m, readNext(m.outR)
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
        // Fallback to pipes if PTY produced no logs for a few seconds.
        if m.ptyF != nil && !m.fellBack && (m.lastLog.IsZero() || time.Since(m.lastLog) > 3*time.Second) {
            // Inform the user in the viewport
            m.content += "!! No logs received via PTY — falling back to pipes …\n"
            m.vp.SetContent(m.content)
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
            c := exec.Command(exe, args...)
            if len(m.cmd.Env) > 0 {
                c.Env = m.cmd.Env
            }
            stdout, err1 := c.StdoutPipe()
            if err1 != nil {
                return m, nil
            }
            stderr, err2 := c.StderrPipe()
            if err2 != nil {
                return m, nil
            }
            if err := c.Start(); err != nil {
                return m, nil
            }
            m.cmd = c
            m.outR = mergeReaders(stdout, stderr)
            // Continue streaming and waiting for exit
            return m, tea.Batch(readNext(m.outR), waitForExit(m.cmd))
        }
        return m, nil
	case procExit:
		m.err = msg.err
		if m.logFile != nil {
			writeJSONLEvent(m.logFile, map[string]any{"type": "op_exit", "title": m.title, "ok": m.err == nil, "error": errorString(m.err), "ts": time.Now().Format(time.RFC3339Nano)})
			_ = m.logFile.Close()
		}
		return m, nil
	}
	var cmd tea.Cmd
	m.spin, cmd = m.spin.Update(msg)
	return m, cmd
}

func (m opModel) View() string {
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
	// Viewport with a visible scrollbar on the right
	fmt.Fprintln(&b, renderViewportWithScrollbar(m.vp))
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
        buf := make([]byte, 4096)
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
			return procExit{err: fmt.Errorf("child not started")}
		}
		err := c.Wait()
		return procExit{err: err}
	}
}

// noOutputAfter schedules a watchdog message after d. The receiver decides
// whether to act (e.g., fallback from PTY to pipes in Quick Up build step).
func noOutputAfter(d time.Duration) tea.Cmd {
	return tea.Tick(d, func(time.Time) tea.Msg { return noOutputTimeout{} })
}

// runDoctorTUI spawns a child fluxibri process and streams its output.
func runDoctorTUI() error {
    exe := os.Args[0]
    c := exec.Command(exe, "doctor", "--fix", "-v")
    // Start with a PTY to allow interactive flows (e.g., sudo prompts)
    ptyFile, _ := ptypkg.Start(c)
    m := newOpModel("Doctor (auto-fix)", c, ptyFile)
    opts := []tea.ProgramOption{}
    if strings.ToLower(os.Getenv("TERM_PROGRAM")) != "vscode" {
        opts = append(opts, tea.WithAltScreen(), tea.WithMouseCellMotion())
    }
    _, err := tea.NewProgram(m, opts...).Run()
    return err
}

// runSelfCheckTUI streams the self-check output.
func runSelfCheckTUI() error {
    exe := os.Args[0]
    c := exec.Command(exe, "self-check")
    ptyFile, _ := ptypkg.Start(c)
    m := newOpModel("Self-Check (Redis, Retriever, Orchestrator)", c, ptyFile)
    opts := []tea.ProgramOption{}
    if strings.ToLower(os.Getenv("TERM_PROGRAM")) != "vscode" {
        opts = append(opts, tea.WithAltScreen(), tea.WithMouseCellMotion())
    }
    _, err := tea.NewProgram(m, opts...).Run()
    return err
}

// runDevStackTUI runs the devstack with streaming logs; press q to stop.
func runDevStackTUI() error {
    exe := os.Args[0]
    c := exec.Command(exe, "devstack")
    ptyFile, _ := ptypkg.Start(c)
    m := newOpModel("Dev Stack (press q to stop)", c, ptyFile)
    opts := []tea.ProgramOption{}
    if strings.ToLower(os.Getenv("TERM_PROGRAM")) != "vscode" {
        opts = append(opts, tea.WithAltScreen(), tea.WithMouseCellMotion())
    }
    _, err := tea.NewProgram(m, opts...).Run()
    return err
}

// runDevUpTUI starts the bare‑metal dev‑up (no Docker compose) and streams logs.
func runDevUpTUI() error {
    exe := os.Args[0]
    c := exec.Command(exe, "dev-up")
    ptyFile, _ := ptypkg.Start(c)
    m := newOpModel("Dev Up (bare metal) — press q to stop", c, ptyFile)
    opts := []tea.ProgramOption{}
    if strings.ToLower(os.Getenv("TERM_PROGRAM")) != "vscode" {
        opts = append(opts, tea.WithAltScreen(), tea.WithMouseCellMotion())
    }
    _, err := tea.NewProgram(m, opts...).Run()
    return err
}

// runLogsTUI streams logs via the built-in 'fluxibri logs' command.
func runLogsTUI() error {
    exe := os.Args[0]
    c := exec.Command(exe, "logs")
    ptyFile, _ := ptypkg.Start(c)
    m := newOpModel("Logs (press q to stop)", c, ptyFile)
    opts := []tea.ProgramOption{}
    if strings.ToLower(os.Getenv("TERM_PROGRAM")) != "vscode" {
        opts = append(opts, tea.WithAltScreen(), tea.WithMouseCellMotion())
    }
    _, err := tea.NewProgram(m, opts...).Run()
    return err
}

// mergeReaders copies all readers concurrently into a single pipe-backed reader.
func mergeReaders(rs ...io.Reader) *bufio.Reader {
	pr, pw := io.Pipe()
	var wg sync.WaitGroup
	for _, r := range rs {
		wg.Add(1)
		go func(r io.Reader) {
			defer wg.Done()
			_, _ = io.Copy(pw, r)
		}(r)
	}
	go func() {
		wg.Wait()
		_ = pw.Close()
	}()
	return bufio.NewReader(pr)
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
