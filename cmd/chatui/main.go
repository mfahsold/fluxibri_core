package main

import (
    "bufio"
    "bytes"
    "encoding/json"
    "fmt"
    "io"
    "net/http"
    "os"
    "strings"

    tea "github.com/charmbracelet/bubbletea"
    "github.com/charmbracelet/bubbles/textarea"
    "github.com/charmbracelet/bubbles/viewport"
    "github.com/charmbracelet/lipgloss"
)

// Simple Bubble Tea chat that talks to Fluxibri's OpenAI-compatible API endpoint
// at /v1/chat/completions with stream=true.

type chatModel struct {
    vp        viewport.Model
    input     textarea.Model
    sending   bool
    status    string
    apiURL    string
    width     int
    height    int
    scanner   *bufio.Scanner
    resp      *http.Response
    content   string
}

func newModel() chatModel {
    in := textarea.New()
    in.Placeholder = "Type a message and press Enter to send"
    in.Focus()
    in.CharLimit = 0
    in.Prompt = "> "
    in.SetHeight(3)

    vp := viewport.New(0, 0)
    vp.KeyMap.PageUp.SetEnabled(false)
    vp.KeyMap.PageDown.SetEnabled(false)

    api := os.Getenv("OPENAI_API_BASE")
    if api == "" {
        api = "http://127.0.0.1:8100/v1"
    }
    m := chatModel{vp: vp, input: in, apiURL: strings.TrimRight(api, "/")}
    m.append(heading("Fluxibri Chat TUI\n\n"))
    return m
}

func (m chatModel) Init() tea.Cmd { return textarea.Blink }

type streamChunk struct{ text string }
type streamDone struct{}
type streamErr struct{ err error }
type streamStart struct{ scanner *bufio.Scanner; resp *http.Response }

func (m chatModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
    switch msg := msg.(type) {
    case tea.WindowSizeMsg:
        m.width, m.height = msg.Width, msg.Height
        m.vp.Width = m.width
        m.vp.Height = m.height - 5
        m.input.SetWidth(m.width)
        return m, nil
    case tea.KeyMsg:
        if m.sending { // ignore keys while streaming
            return m, nil
        }
        switch msg.String() {
        case "ctrl+c", "esc":
            return m, tea.Quit
        case "enter":
            txt := strings.TrimSpace(m.input.Value())
            if txt == "" { return m, nil }
            m.append(formatUser(txt))
            m.input.Reset()
            m.sending = true
            return m, m.beginStreamCmd(txt)
        }
    case streamChunk:
        m.appendNoNewline(msg.text)
        return m, m.nextChunkCmd()
    case streamDone:
        m.append("\n")
        m.sending = false
        // close body if present
        if m.resp != nil && m.resp.Body != nil { _ = m.resp.Body.Close() }
        m.scanner, m.resp = nil, nil
        return m, nil
    case streamErr:
        m.append(formatError(msg.err.Error()))
        m.sending = false
        if m.resp != nil && m.resp.Body != nil { _ = m.resp.Body.Close() }
        m.scanner, m.resp = nil, nil
        return m, nil
    case streamStart:
        // store scanner + response, then read first chunk
        m.scanner = msg.scanner
        m.resp = msg.resp
        return m, nil
    }

    var cmd tea.Cmd
    m.input, cmd = m.input.Update(msg)
    return m, cmd
}

func (m chatModel) View() string {
    gap := lipgloss.NewStyle().Margin(1, 0).Render
    return m.vp.View() + "\n" + gap("") + m.input.View()
}

func (m *chatModel) append(s string) {
    m.content += s
    m.vp.SetContent(m.content)
    m.vp.GotoBottom()
}

func (m *chatModel) appendNoNewline(s string) {
    m.content += s
    m.vp.SetContent(m.content)
    m.vp.GotoBottom()
}

func (m chatModel) beginStreamCmd(user string) tea.Cmd {
    return func() tea.Msg {
        url := m.apiURL + "/chat/completions"
        body := map[string]any{
            "messages": []map[string]string{{"role": "user", "content": user}},
            "stream":   true,
        }
        data, _ := json.Marshal(body)
        req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(data))
        if err != nil { return streamErr{err} }
        req.Header.Set("Content-Type", "application/json")
        // Optional: some clients require a key; server ignores it
        if k := os.Getenv("OPENAI_API_KEY"); k != "" {
            req.Header.Set("Authorization", "Bearer "+k)
        }
        client := &http.Client{ Timeout: 0 }
        resp, err := client.Do(req)
        if err != nil { return streamErr{err} }
        if resp.StatusCode != http.StatusOK {
            b, _ := ioReadAllLimit(resp.Body, 4096)
            _ = resp.Body.Close()
            return streamErr{fmt.Errorf("http %d: %s", resp.StatusCode, string(b))}
        }
        scanner := bufio.NewScanner(resp.Body)
        scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
        return streamStart{scanner: scanner, resp: resp}
    }
}

func (m chatModel) nextChunkCmd() tea.Cmd {
    sc := m.scanner
    if sc == nil { return func() tea.Msg { return streamDone{} } }
    return func() tea.Msg {
        if sc.Scan() {
            line := strings.TrimPrefix(sc.Text(), "data: ")
            if line == "[DONE]" { return streamDone{} }
            if strings.TrimSpace(line) == "" { return m.nextChunkCmd()() }
            var st struct{ Choices []struct{ Delta struct{ Content string `json:"content"` } `json:"delta"` } `json:"choices"` }
            if err := json.Unmarshal([]byte(line), &st); err == nil {
                if len(st.Choices) > 0 {
                    if c := st.Choices[0].Delta.Content; c != "" { return streamChunk{ text: c } }
                }
            }
            return m.nextChunkCmd()()
        }
        if err := sc.Err(); err != nil { return streamErr{err} }
        return streamDone{}
    }
}

// Small helpers
func heading(s string) string { return lipgloss.NewStyle().Bold(true).Render(s) }
func formatUser(s string) string { return lipgloss.NewStyle().Foreground(lipgloss.Color("213")).Render("You: ") + s + "\n" }
func formatError(s string) string { return lipgloss.NewStyle().Foreground(lipgloss.Color("9")).Render("Error: ") + s + "\n" }

// ioReadAllLimit is a tiny helper to avoid pulling in io.NopCloser/ReadAll changes across Go versions in workspace mode.
func ioReadAllLimit(r io.Reader, n int64) ([]byte, error) {
    if n <= 0 { n = 4096 }
    lr := &io.LimitedReader{R: r, N: n}
    return io.ReadAll(lr)
}

func main() {
    // Allow debugging of the TUI if requested
    if os.Getenv("FLUXIBRI_TUI_DEBUG") == "1" || os.Getenv("DEBUG") != "" {
        _ = os.MkdirAll("logs", 0o755)
        if f, err := tea.LogToFile("logs/chatui_debug.log", "debug"); err == nil { defer f.Close() }
    }
    m := newModel()
    opts := []tea.ProgramOption{}
    if os.Getenv("FLUXIBRI_TUI_NO_ALTSCREEN") != "1" {
        opts = append(opts, tea.WithAltScreen())
    }
    if _, err := tea.NewProgram(m, opts...).Run(); err != nil {
        fmt.Fprintln(os.Stderr, "chatui error:", err)
        os.Exit(1)
    }
}
