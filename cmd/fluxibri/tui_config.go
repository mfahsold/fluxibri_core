// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/joho/godotenv"
	cfgpkg "github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/spf13/viper"
)

type cfgField struct {
	key         string
	label       string
	placeholder string
	ti          textinput.Model
	choices     []string
	choiceIdx   int
}

type cfgToggle struct {
	key   string
	label string
	val   bool
}

type cfgModel struct {
	fields  []cfgField
	toggles []cfgToggle
	idx     int
	section int // 0=fields,1=toggles,2=submit
	saving  bool
	msg     string
	valid   bool
	confirm bool // after save: prompt to return
}

func newCfgModel() cfgModel {
	mk := func(key, label, placeholder string) cfgField {
		ti := textinput.New()
		ti.Placeholder = placeholder
		ti.CharLimit = 256
		ti.Prompt = "> "
		if v := viper.GetString(key); v != "" {
			ti.SetValue(v)
		}
		if key == "REDIS_PASSWORD" {
			ti.EchoMode = textinput.EchoPassword
			ti.EchoCharacter = '•'
		}
		return cfgField{key: key, label: label, placeholder: placeholder, ti: ti}
	}
	fields := []cfgField{
		mk("FLUXIBRI_ROLE", "Role", "single"),
		mk("FLUXIBRI_CONTROLLER", "Controller host (workers)", "100.64.0.10"),
		mk("MODEL_CACHE", "Model cache directory", "$HOME/fluxibri-models"),
		mk("FLUXIBRI_BACKEND", "LLM backend", "llama.cpp"),
		mk("LLAMA_SERVER_HOST_PORT", "LLaMA server host port", "8081"),
		mk("VOICE_SIGNAL_ADDR", "Voice signaling addr (WebRTC)", ":59053"),
		mk("API_PORT", "API server port", "8100"),
		mk("ORCHESTRATOR_GRPC_PORT", "Orchestrator gRPC port", "9000"),
		mk("RETRIEVER_HOST_PORT", "Retriever host port (if exposed)", "9001"),
		mk("REDIS_PASSWORD", "Redis password (optional)", ""),
		mk("CTX_STORE", "Retrieval store", "redissearch"),
		// Latent Reasoning (Model Runner) — optional
		mk("WORKER_MICRO_LATENT_MODEL", "Latent model (ONNX) path", "models/latent/perceiver/model.onnx"),
		mk("LATENT_DECODE_MODEL_PATH", "Latent decode model path (optional)", ""),
		mk("LATENT_MODEL_PROVIDER", "Latent model provider", "cpu"),
		mk("LATENT_MODEL_THREADS", "Latent runtime threads", "0"),
		mk("LATENT_MODEL_LATENT_SIZE", "Latent array size", "32"),
		mk("LATENT_MODEL_VECTOR_DIM", "Latent vector dimension", "256"),
	}
	// Add dropdown selections for some fields
	for i := range fields {
		switch fields[i].key {
		case "FLUXIBRI_ROLE":
			fields[i].choices = []string{"single", "controller", "workers"}
		case "CTX_STORE":
			fields[i].choices = []string{"redissearch", "memvid"}
		case "FLUXIBRI_BACKEND":
			fields[i].choices = []string{"llama.cpp", "llama-server", "onnx", "vllm"}
		case "LATENT_MODEL_PROVIDER":
			fields[i].choices = []string{"cpu", "cuda", "tensorrt"}
		}
		if len(fields[i].choices) > 0 {
			cur := strings.ToLower(strings.TrimSpace(fields[i].ti.Value()))
			for ci, c := range fields[i].choices {
				if c == cur {
					fields[i].choiceIdx = ci
					break
				}
			}
			fields[i].ti.SetValue(fields[i].choices[fields[i].choiceIdx])
		}
	}
	toggles := []cfgToggle{
		{key: "EXPOSE_RETRIEVER", label: "Expose retriever to host", val: viper.GetString("EXPOSE_RETRIEVER") == "1"},
		{key: "FLUXIBRI_NONINTERACTIVE", label: "Non-interactive Up (skip prompts)", val: viper.GetString("FLUXIBRI_NONINTERACTIVE") == "1"},
		{key: "VOICE_WEBRTC_ENABLED", label: "Enable WebRTC voice ingest (voice_service)", val: viper.GetString("VOICE_WEBRTC_ENABLED") == "1"},
	}
	if len(fields) > 0 {
		fields[0].ti.Focus()
	}
	return cfgModel{fields: fields, toggles: toggles}
}

func (m cfgModel) Init() tea.Cmd { return textinput.Blink }

func (m cfgModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "esc":
			return m, tea.Quit
		case "y":
			if m.confirm {
				return m, tea.Quit
			}
		case "n":
			if m.confirm {
				m.confirm = false
				m.msg = ""
				return m, nil
			}
		case "tab":
			return m.moveNext()
		case "shift+tab":
			return m.movePrev()
		case "down":
			return m.moveNext()
		case "up":
			return m.movePrev()
		case "left", "right":
			if m.section == 0 && m.idx < len(m.fields) {
				f := &m.fields[m.idx]
				n := len(f.choices)
				if n > 0 {
					if msg.String() == "right" {
						f.choiceIdx = (f.choiceIdx + 1) % n
					} else {
						f.choiceIdx = (f.choiceIdx - 1 + n) % n
					}
					f.ti.SetValue(f.choices[f.choiceIdx])
					m.valid = m.allValid()
					return m, nil
				}
			}
		case " ":
			if m.section == 1 && m.idx < len(m.toggles) {
				m.toggles[m.idx].val = !m.toggles[m.idx].val
				return m, nil
			}
		case "enter":
			if m.section == 2 {
				// Save
				if !m.allValid() {
					m.msg = "Fix invalid fields before saving"
					return m, nil
				}
				m.saving = true
				if err := applyCfg(m); err != nil {
					m.msg = "Error: " + err.Error()
					m.saving = false
				} else {
					m.saving = false
					m.msg = "Saved.\nRun `bash scripts/quickstart.sh --build-only` to rebuild before continuing.\nReturn to menu? (y/n)"
					m.confirm = true
				}
				return m, nil
			}
			return m.moveNext()
		}
	}
	if m.section == 0 && m.idx < len(m.fields) {
		var cmd tea.Cmd
		m.fields[m.idx].ti, cmd = m.fields[m.idx].ti.Update(msg)
		m.valid = m.allValid()
		return m, cmd
	}
	m.valid = m.allValid()
	return m, nil
}

func (m cfgModel) moveNext() (tea.Model, tea.Cmd) {
	switch m.section {
	case 0:
		m.fields[m.idx].ti.Blur()
		m.idx++
		if m.idx >= len(m.fields) {
			m.section = 1
			m.idx = 0
		} else {
			m.fields[m.idx].ti.Focus()
		}
	case 1:
		m.idx++
		if m.idx >= len(m.toggles) {
			m.section = 2
			m.idx = 0
		}
	case 2:
		// stay
	}
	return m, nil
}

func (m cfgModel) movePrev() (tea.Model, tea.Cmd) {
	switch m.section {
	case 0:
		if m.idx > 0 {
			m.fields[m.idx].ti.Blur()
			m.idx--
			m.fields[m.idx].ti.Focus()
		}
	case 1:
		if m.idx == 0 {
			m.section = 0
			m.idx = len(m.fields) - 1
			m.fields[m.idx].ti.Focus()
		} else {
			m.idx--
		}
	case 2:
		m.section = 1
		if len(m.toggles) > 0 {
			m.idx = len(m.toggles) - 1
		} else {
			m.section = 0
			m.idx = len(m.fields) - 1
			m.fields[m.idx].ti.Focus()
		}
	}
	return m, nil
}

func (m cfgModel) View() string {
	var b strings.Builder
	b.WriteString(headerStyle.Render("Configure Fluxibri (.env overlay)"))
	b.WriteString("\n\n")
	for i, f := range m.fields {
		cursor := "  "
		if m.section == 0 && m.idx == i {
			cursor = "> "
		}
		arrow := ""
		if len(f.choices) > 0 {
			arrow = " [←/→]"
		}
		line := fmt.Sprintf("%s%s%s = %s", cursor, f.label, arrow, f.ti.View())
		if hint, invalid := m.hintFor(f.key, f.ti.Value()); hint != "" {
			if invalid {
				line += "  " + errorStyle.Render(hint)
			} else {
				// warnings in yellow (reuse runningStyle)
				line += "  " + runningStyle.Render(hint)
			}
		}
		b.WriteString(line + "\n")
	}
	b.WriteString("\n")
	for i, t := range m.toggles {
		cursor := "  "
		if m.section == 1 && m.idx == i {
			cursor = "> "
		}
		mark := "[ ]"
		if t.val {
			mark = "[x]"
		}
		b.WriteString(fmt.Sprintf("%s%s %s\n", cursor, mark, t.label))
	}
	b.WriteString("\n")
	b.WriteString(runningStyle.Render("Hint: After saving configuration changes, run `bash scripts/quickstart.sh --build-only` to rebuild and load the updates."))
	b.WriteString("\n\n")
	cursor := "  "
	if m.section == 2 {
		cursor = "> "
	}
	if m.saving {
		b.WriteString(runningStyle.Render("Saving…") + "\n")
	}
	if m.msg != "" {
		b.WriteString(m.msg + "\n")
	}
	save := "Save & Apply (Enter)"
	if !m.valid {
		save = faintStyle.Render("Save disabled — fix invalid fields")
	}
	b.WriteString(cursor + save + "  |  Esc to exit\n")
	// Legend + optional confirm prompt
	legend := []string{"Tab", "next", "Shift+Tab", "prev", "←/→", "change", "Space", "toggle", "Enter", "save", "q/Esc", "back"}
	if m.confirm {
		legend = []string{"y", "back to menu", "n", "stay", "q/Esc", "back"}
	}
	b.WriteString("\n")
	b.WriteString(keysLegend(legend...))
	b.WriteString("\n")
	// Aggregate errors
	if !m.valid {
		errs := m.collectErrors()
		if len(errs) > 0 {
			b.WriteString("\n")
			b.WriteString(errorStyle.Render("Errors:"))
			b.WriteString("\n")
			for _, e := range errs {
				b.WriteString("  - " + e + "\n")
			}
		}
	}
	return b.String()
}

func runConfigTUI() error {
	// Load .env + defaults so fields get sensible initial values
	_ = cfgpkg.LoadAll()
	p := tea.NewProgram(newCfgModel())
	_, err := p.Run()
	return err
}

func applyCfg(m cfgModel) error {
	// Apply to current process
	set := map[string]string{}
	for _, f := range m.fields {
		val := strings.TrimSpace(f.ti.Value())
		if val != "" {
			os.Setenv(f.key, val)
			set[f.key] = val
		}
	}
	for _, t := range m.toggles {
		if t.val {
			os.Setenv(t.key, "1")
			set[t.key] = "1"
		} else {
			os.Unsetenv(t.key)
			set[t.key] = ""
		}
	}
	// Validate combined vars (existing env + new set)
	snapshot := map[string]string{}
	for _, f := range m.fields {
		snapshot[f.key] = viper.GetString(f.key)
	}
	for _, t := range m.toggles {
		if t.val {
			snapshot[t.key] = "1"
		} else {
			snapshot[t.key] = "0"
		}
	}
	if err := cfgpkg.ValidateVars(snapshot); err != nil {
		return err
	}
	// Merge into .env.local (non-destructive for other local keys)
	vars, err := godotenv.Read(".env.local")
	if err != nil {
		if !os.IsNotExist(err) {
			return err
		}
		vars = map[string]string{}
	}
	for k, v := range set {
		if v == "" {
			// keep explicit empty to clear passwords, etc.
			vars[k] = ""
		} else {
			vars[k] = v
		}
	}
	return godotenv.Write(vars, ".env.local")
}

// allValid checks all field constraints
func (m *cfgModel) allValid() bool {
	for _, f := range m.fields {
		if _, invalid := m.hintFor(f.key, f.ti.Value()); invalid {
			return false
		}
	}
	return true
}

func (m *cfgModel) hintFor(key, val string) (string, bool) {
	v := strings.TrimSpace(val)
	switch key {
	case "FLUXIBRI_ROLE":
		if v == "" {
			return "Role is required (single|controller|workers)", true
		}
		vv := strings.ToLower(v)
		if vv != "single" && vv != "controller" && vv != "workers" {
			return "Invalid role. Allowed: single, controller, workers.", true
		}
		// controller host required when role=workers
		if vv == "workers" {
			ch := strings.TrimSpace(m.getValue("FLUXIBRI_CONTROLLER"))
			if ch == "" {
				return "Controller host required for workers (set FLUXIBRI_CONTROLLER)", true
			}
		}
	case "CTX_STORE":
		if v == "" {
			return "Retrieval store is required (redissearch|memvid)", true
		}
		vv := strings.ToLower(v)
		if vv != "redissearch" && vv != "memvid" {
			return "Invalid store. Allowed: redissearch, memvid.", true
		}
	case "LLAMA_SERVER_HOST_PORT", "API_PORT", "ORCHESTRATOR_GRPC_PORT", "RETRIEVER_HOST_PORT":
		// Allow empty values to mean: keep current/default from .env
		if v == "" {
			return "Using default if left empty", false
		}
		if p, err := strconv.Atoi(v); err != nil || p < 1 || p > 65535 {
			return fmt.Sprintf("Port must be 1..65535, got %q", v), true
		}
		// Check if host port appears busy; suggest alternatives (scan small range)
		if m.portBusy(v) {
			suggs := m.suggestPorts(key, v)
			if len(suggs) > 0 {
				list := make([]string, len(suggs))
				for i, sp := range suggs {
					list[i] = strconv.Itoa(sp)
				}
				return fmt.Sprintf("Port %s is in use on host. Try free port(s): %s.", v, strings.Join(list, ", ")), true
			}
			return fmt.Sprintf("Port %s is in use on host.", v), true
		}
	case "MODEL_CACHE":
		if v == "" {
			return "Tip: set a directory for local models (will be created if missing)", false
		}
		if st, err := os.Stat(os.ExpandEnv(v)); err == nil && !st.IsDir() {
			return "Path exists but is not a directory", true
		}
		// If missing, that's OK (installer will create). Warn only.
		if _, err := os.Stat(os.ExpandEnv(v)); os.IsNotExist(err) {
			return "Directory will be created by installer if missing", false
		}
	case "WORKER_MICRO_LATENT_MODEL":
		if v == "" {
			return "Optional: path to ONNX latent model (Perceiver IO)", false
		}
		// Warn if file missing; not a hard error (user may download after saving)
		if _, err := os.Stat(os.ExpandEnv(v)); os.IsNotExist(err) {
			return "File not found yet — run scripts/download_latent_models.sh or adjust path", false
		}
	case "LATENT_DECODE_MODEL_PATH":
		if v == "" {
			return "Leave empty to use refine model only (no separate decode)", false
		}
		if _, err := os.Stat(os.ExpandEnv(v)); os.IsNotExist(err) {
			return "Decode model not found — check path or leave empty", false
		}
	case "LATENT_MODEL_PROVIDER":
		if v == "" {
			return "Provider: cpu|cuda|tensorrt", false
		}
		vv := strings.ToLower(v)
		if vv != "cpu" && vv != "cuda" && vv != "tensorrt" {
			return "Invalid provider. Allowed: cpu, cuda, tensorrt.", true
		}
	case "LATENT_MODEL_THREADS":
		if v == "" || v == "0" {
			return "0 uses provider default threads", false
		}
		if n, err := strconv.Atoi(v); err != nil || n < 0 || n > 4096 {
			return "Threads must be an integer between 0 and 4096", true
		}
	case "LATENT_MODEL_LATENT_SIZE":
		if v == "" {
			return "Default 32 if empty", false
		}
		if n, err := strconv.Atoi(v); err != nil || n <= 0 || n > 2048 {
			return "Latent size must be a positive integer (<= 2048)", true
		}
	case "LATENT_MODEL_VECTOR_DIM":
		if v == "" {
			return "Default 256 if empty", false
		}
		if n, err := strconv.Atoi(v); err != nil || n <= 0 || n > 4096 {
			return "Vector dim must be a positive integer (<= 4096)", true
		}
	}
	return "", false
}

func (m *cfgModel) collectErrors() []string {
	out := []string{}
	for _, f := range m.fields {
		if hint, invalid := m.hintFor(f.key, f.ti.Value()); invalid {
			out = append(out, fmt.Sprintf("%s: %s", f.label, hint))
		}
	}
	return out
}

func (m *cfgModel) getValue(key string) string {
	for _, f := range m.fields {
		if f.key == key {
			return f.ti.Value()
		}
	}
	return viper.GetString(key)
}

func (m *cfgModel) portBusy(port string) bool {
	ln, err := net.Listen("tcp", ":"+port)
	if err != nil {
		return true
	}
	_ = ln.Close()
	return false
}

func (m *cfgModel) suggestPorts(key, cur string) []int {
	base := 8081
	if key == "RETRIEVER_HOST_PORT" || strings.Contains(strings.ToLower(key), "retriever") {
		base = 9001
	}
	// try a small window above base
	start := base + 1
	// if current is numeric, start from current+1
	if iv, err := strconv.Atoi(cur); err == nil {
		start = iv + 1
	}
	out := []int{}
	for p := start; p < start+20 && len(out) < 3; p++ {
		if !m.portBusy(strconv.Itoa(p)) {
			out = append(out, p)
		}
	}
	return out
}
