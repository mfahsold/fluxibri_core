// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"github.com/mfahsold/fluxibri_core/cmd/fluxibri/commands"
	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/warpstore"
	pb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"
)

type dashboard struct {
	app          *tview.Application
	chatView     *tview.TextView
	contextTable *tview.Table
	contextInfo  *tview.TextView
	metricsTable *tview.Table
	input        *tview.InputField
	statusBar    *tview.TextView

	chatMu      sync.Mutex
	chatHistory []string

	docsMu   sync.Mutex
	lastDocs []*pb.Document

	metricsMu   sync.Mutex
	lastLatency time.Duration
	lastTokens  int
	lastSession string
	warpStats   *warpstore.Stats
	gpuInfo     gpuInfo
	lastUpdated time.Time

	devMu  sync.Mutex
	devCmd *exec.Cmd
	cancel context.CancelFunc
	logsWG sync.WaitGroup
}

type gpuInfo struct {
	Vendor string
	Model  string
	Type   string
	Driver string
}

func runFluxDashboard() error {
	if err := config.LoadAll(); err != nil {
		return err
	}
	config.EnsureWarpEnv()

	dash := newDashboard()
	if err := dash.refreshSystemInfo(); err != nil {
		dash.appendChat(fmt.Sprintf("[red]system setup: %v", err))
	}
	return dash.app.Run()
}

func newDashboard() *dashboard {
	chat := tview.NewTextView().
		SetDynamicColors(true).
		SetRegions(true).
		SetChangedFunc(func() {
		})
	chat.SetBorder(true).SetTitle("Chat")

	contextTable := tview.NewTable().SetBorders(false)
	contextTable.SetBorder(true).SetTitle("Context")
	contextInfo := tview.NewTextView().SetDynamicColors(true).SetWrap(true)
	contextInfo.SetBorder(true).SetTitle("Context Detail")

	metrics := tview.NewTable().SetFixed(0, 1).SetBorders(false)
	metrics.SetBorder(true).SetTitle("System Metrics")

	input := tview.NewInputField().SetLabel(" Ask > ")
	status := tview.NewTextView().SetDynamicColors(true).
		SetText("[yellow]Ctrl+S start stack  Ctrl+X stop stack  Ctrl+R refresh metrics  Ctrl+C exit")
	status.SetBorder(false)

	app := tview.NewApplication()

	d := &dashboard{
		app:          app,
		chatView:     chat,
		contextTable: contextTable,
		contextInfo:  contextInfo,
		metricsTable: metrics,
		input:        input,
		statusBar:    status,
	}

	d.setupLayout()
	return d
}

func (d *dashboard) setupLayout() {
	contextPane := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(d.contextTable, 0, 2, false).
		AddItem(d.contextInfo, 0, 1, false)

	mainFlex := tview.NewFlex().SetDirection(tview.FlexColumn).
		AddItem(d.chatView, 0, 3, false).
		AddItem(contextPane, 0, 2, false)

	bottomFlex := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(d.metricsTable, 9, 0, false).
		AddItem(d.input, 1, 0, true).
		AddItem(d.statusBar, 1, 0, false)

	root := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(mainFlex, 0, 1, true).
		AddItem(bottomFlex, 0, 0, false)

	d.input.SetDoneFunc(func(key tcell.Key) {
		if key == tcell.KeyEnter {
			d.submitPrompt()
		}
	})

	d.contextTable.SetSelectable(true, false).
		SetSelectedFunc(func(row, column int) {
			d.showContextDetail(row - 1)
		})

	d.app.SetInputCapture(d.handleKey)
	d.app.SetRoot(root, true)
}

func (d *dashboard) handleKey(event *tcell.EventKey) *tcell.EventKey {
	switch event.Key() {
	case tcell.KeyCtrlC:
		d.stopDevUpProcess()
		d.app.Stop()
		return nil
	case tcell.KeyCtrlR:
		go func() {
			if err := d.refreshSystemInfo(); err != nil {
				d.appendChat(fmt.Sprintf("[red]refresh failed: %v", err))
			}
		}()
		return nil
	case tcell.KeyCtrlS:
		go d.startDevUpProcess()
		return nil
	case tcell.KeyCtrlX:
		go d.stopDevUpProcess()
		return nil
	}
	return event
}

func (d *dashboard) submitPrompt() {
	question := strings.TrimSpace(d.input.GetText())
	if question == "" {
		return
	}
	d.input.SetText("")
	d.appendChat(fmt.Sprintf("[yellow]You:[-] %s", question))
	go d.askAndRender(question)
}

func (d *dashboard) askAndRender(question string) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	start := time.Now()
	resp, err := performSimpleAsk(ctx, question, d.lastSession, 0)
	latency := time.Since(start)
	if err != nil {
		d.appendChat(fmt.Sprintf("[red]ask error:[-] %v", err))
		return
	}
	answer := strings.TrimSpace(resp.GetAnswerText())
	if answer == "" {
		answer = "(no answer returned)"
	}
	d.appendChat(fmt.Sprintf("[green]Fluxibri:[-] %s", answer))

	d.docsMu.Lock()
	d.lastDocs = resp.GetRetrievedDocs()
	d.docsMu.Unlock()

	d.metricsMu.Lock()
	d.lastLatency = latency
	d.lastTokens = len(strings.Fields(answer))
	d.lastSession = strings.TrimSpace(resp.GetSessionId())
	d.metricsMu.Unlock()

	d.app.QueueUpdateDraw(func() {
		d.populateContextTable()
		d.refreshMetricsTable()
	})
}

func performSimpleAsk(ctx context.Context, question, session string, topK int) (*pb.QueryResponse, error) {
	if question == "" {
		return nil, errors.New("question must not be empty")
	}
	addr := commands.ResolveOrchestratorAddr()
	conn, err := commands.DialOrchestrator(addr)
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	client := pb.NewOrchestratorClient(conn)
	req := &pb.QueryRequest{QueryText: question}
	if session != "" {
		req.SessionId = session
	}
	if topK > 0 {
		req.TopK = int32(topK)
	}
	return client.Ask(ctx, req)
}

func (d *dashboard) populateContextTable() {
	d.contextTable.Clear()
	d.contextTable.SetCell(0, 0, tview.NewTableCell("#").SetExpansion(0).SetAttributes(tcell.AttrBold))
	d.contextTable.SetCell(0, 1, tview.NewTableCell("Doc ID").SetExpansion(1).SetAttributes(tcell.AttrBold))
	d.contextTable.SetCell(0, 2, tview.NewTableCell("Title").SetExpansion(2).SetAttributes(tcell.AttrBold))
	d.contextTable.SetCell(0, 3, tview.NewTableCell("Score").SetExpansion(1).SetAttributes(tcell.AttrBold))

	d.docsMu.Lock()
	defer d.docsMu.Unlock()
	for i, doc := range d.lastDocs {
		meta := parseDocMetadata(doc.GetMetadata())
		d.contextTable.SetCell(i+1, 0, tview.NewTableCell(fmt.Sprintf("%d", i+1)))
		d.contextTable.SetCell(i+1, 1, tview.NewTableCell(doc.GetDocId()).SetExpansion(1))
		d.contextTable.SetCell(i+1, 2, tview.NewTableCell(meta.Title).SetExpansion(2))
		scoreText := ""
		if meta.Score != 0 {
			scoreText = fmt.Sprintf("%.3f", meta.Score)
		}
		d.contextTable.SetCell(i+1, 3, tview.NewTableCell(scoreText).SetExpansion(1))
	}
	if len(d.lastDocs) > 0 {
		d.showContextDetail(0)
	} else {
		d.contextInfo.SetText("(no context)")
	}
}

func (d *dashboard) showContextDetail(index int) {
	d.docsMu.Lock()
	defer d.docsMu.Unlock()
	if index < 0 || index >= len(d.lastDocs) {
		d.contextInfo.SetText("(no context)")
		return
	}
	doc := d.lastDocs[index]
	meta := parseDocMetadata(doc.GetMetadata())
	var b strings.Builder
	b.WriteString(fmt.Sprintf("[white::b]Document %d[-::-]\n", index+1))
	b.WriteString(fmt.Sprintf("ID: %s\n", doc.GetDocId()))
	if meta.Title != "" {
		b.WriteString(fmt.Sprintf("Title: %s\n", meta.Title))
	}
	if meta.Provider != "" {
		b.WriteString(fmt.Sprintf("Provider: %s\n", meta.Provider))
	}
	if meta.URL != "" {
		b.WriteString(fmt.Sprintf("URL: %s\n", meta.URL))
	}
	if meta.Score != 0 {
		b.WriteString(fmt.Sprintf("Score: %.3f\n", meta.Score))
	}
	if meta.Published != "" {
		b.WriteString(fmt.Sprintf("Published: %s\n", meta.Published))
	}
	b.WriteString("\n")
	b.WriteString(strings.TrimSpace(doc.GetContent()))
	d.contextInfo.SetText(b.String())
}

type docMetadata struct {
	Title     string  `json:"title"`
	URL       string  `json:"url"`
	Provider  string  `json:"provider"`
	Score     float64 `json:"score"`
	Published string  `json:"published_at"`
}

func parseDocMetadata(raw string) docMetadata {
	var meta docMetadata
	if raw == "" {
		return meta
	}
	if err := json.Unmarshal([]byte(raw), &meta); err != nil {
		return meta
	}
	return meta
}

func (d *dashboard) refreshSystemInfo() error {
	if err := d.refreshWarpStats(); err != nil {
		d.appendChat(fmt.Sprintf("[red]warp inspect failed:[-] %v", err))
	}
	if err := d.refreshGPUInfo(); err != nil {
		d.appendChat(fmt.Sprintf("[red]gpu detect failed:[-] %v", err))
	}
	d.app.QueueUpdateDraw(d.refreshMetricsTable)
	return nil
}

func (d *dashboard) refreshWarpStats() error {
	meta := config.WarpMetadataPath()
	if strings.TrimSpace(meta) == "" {
		d.metricsMu.Lock()
		d.warpStats = nil
		d.metricsMu.Unlock()
		return nil
	}
	if _, err := os.Stat(meta); err != nil {
		d.metricsMu.Lock()
		d.warpStats = nil
		d.metricsMu.Unlock()
		return err
	}
	stats, err := warpstore.Inspect(meta)
	if err != nil {
		return err
	}
	d.metricsMu.Lock()
	d.warpStats = stats
	d.metricsMu.Unlock()
	return nil
}

func (d *dashboard) refreshGPUInfo() error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	info, err := detectGPUViaScript(ctx)
	if err != nil {
		return err
	}
	d.metricsMu.Lock()
	d.gpuInfo = info
	d.metricsMu.Unlock()
	return nil
}

func detectGPUViaScript(ctx context.Context) (gpuInfo, error) {
	script := filepath.Join("scripts", "detect_gpu.sh")
	if _, err := os.Stat(script); err != nil {
		return gpuInfo{}, fmt.Errorf("detect script missing: %w", err)
	}
	cmd := exec.CommandContext(ctx, script, "json")
	cmd.Env = os.Environ()
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = new(bytes.Buffer)
	if err := cmd.Run(); err != nil {
		return gpuInfo{}, err
	}
	var parsed map[string]string
	if err := json.Unmarshal(out.Bytes(), &parsed); err != nil {
		return gpuInfo{}, err
	}
	return gpuInfo{
		Vendor: parsedValue(parsed, "GPU_VENDOR"),
		Model:  parsedValue(parsed, "GPU_MODEL"),
		Type:   parsedValue(parsed, "GPU_TYPE"),
		Driver: parsedValue(parsed, "GPU_DRIVER"),
	}, nil
}

func parsedValue(m map[string]string, key string) string {
	if v, ok := m[key]; ok {
		return v
	}
	if v, ok := m[strings.ToLower(key)]; ok {
		return v
	}
	return ""
}

func (d *dashboard) refreshMetricsTable() {
	d.metricsMu.Lock()
	defer d.metricsMu.Unlock()

	d.metricsTable.Clear()
	set := func(row int, label, value string) {
		d.metricsTable.SetCell(row, 0, tview.NewTableCell(label).SetAttributes(tcell.AttrBold))
		d.metricsTable.SetCell(row, 1, tview.NewTableCell(value))
	}

	warpValue := "(not built)"
	if d.warpStats != nil {
		video, segments, index := warpstore.DerivedPaths(d.warpStats.MetaPath)
		mode := fallbackString(d.warpStats.YIndexMode, "linear")
		extras := []string{fmt.Sprintf("Docs: %d", d.warpStats.DocumentCount), fmt.Sprintf("Mode: %s", mode)}
		if d.warpStats.YIndexMaxErr > 0 {
			extras = append(extras, fmt.Sprintf("ε=%d", d.warpStats.YIndexMaxErr))
		}
		if d.warpStats.YIndexWindow > 0 {
			extras = append(extras, fmt.Sprintf("window=%d", d.warpStats.YIndexWindow))
		}
		warpValue = strings.Join(extras, "  ")
		d.metricsTable.SetCell(1, 0, tview.NewTableCell("Warp artefacts").SetAttributes(tcell.AttrBold))
		d.metricsTable.SetCell(1, 1, tview.NewTableCell(strings.Join(filterNonEmpty([]string{
			fmt.Sprintf("meta=%s", shortenPath(d.warpStats.MetaPath)),
			fmt.Sprintf("video=%s", shortenPath(video)),
			fmt.Sprintf("segments=%s", shortenPath(segments)),
			fmt.Sprintf("index=%s", shortenPath(index)),
		}), "  ")))
	} else {
		// leave row 1 blank but ensure layout stable
		d.metricsTable.SetCell(1, 0, tview.NewTableCell("Warp artefacts").SetAttributes(tcell.AttrBold))
		d.metricsTable.SetCell(1, 1, tview.NewTableCell("(not available)"))
	}
	set(0, "Warp store", warpValue)

	gpu := "(unknown)"
	if d.gpuInfo.Vendor != "" {
		parts := []string{strings.Title(d.gpuInfo.Vendor)}
		if d.gpuInfo.Model != "" && d.gpuInfo.Model != "unknown" {
			parts = append(parts, d.gpuInfo.Model)
		}
		if d.gpuInfo.Driver != "" && d.gpuInfo.Driver != "cpu" {
			parts = append(parts, fmt.Sprintf("driver=%s", d.gpuInfo.Driver))
		}
		if d.gpuInfo.Type != "" && d.gpuInfo.Type != "unknown" {
			parts = append(parts, fmt.Sprintf("type=%s", d.gpuInfo.Type))
		}
		gpu = strings.Join(parts, " ")
	}
	set(2, "GPU", gpu)

	latency := "--"
	if d.lastLatency > 0 {
		latency = fmt.Sprintf("%0.0f ms", d.lastLatency.Seconds()*1000)
	}
	set(3, "Last latency", latency)
	set(4, "Last answer tokens", fmt.Sprintf("%d", d.lastTokens))
	set(5, "Active session", fallbackString(d.lastSession, "(new each ask)"))
	set(6, "Last refresh", time.Now().Format(time.RFC3339))
}

func (d *dashboard) appendChat(msg string) {
	d.chatMu.Lock()
	defer d.chatMu.Unlock()
	d.chatHistory = append(d.chatHistory, msg)
	const maxEntries = 400
	if len(d.chatHistory) > maxEntries {
		d.chatHistory = d.chatHistory[len(d.chatHistory)-maxEntries:]
	}
	joined := strings.Join(d.chatHistory, "\n")
	d.app.QueueUpdateDraw(func() {
		d.chatView.SetText(joined)
		d.chatView.ScrollToEnd()
	})
}

func (d *dashboard) startDevUpProcess() {
	d.devMu.Lock()
	if d.devCmd != nil {
		d.devMu.Unlock()
		d.appendChat("[blue]dev-up already running")
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, os.Args[0], "dev-up")
	cmd.Env = append(os.Environ(), "FLUXIBRI_NONINTERACTIVE=1")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		d.devMu.Unlock()
		d.appendChat(fmt.Sprintf("[red]dev-up stdout pipe: %v", err))
		cancel()
		return
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		d.devMu.Unlock()
		d.appendChat(fmt.Sprintf("[red]dev-up stderr pipe: %v", err))
		cancel()
		return
	}
	if err := cmd.Start(); err != nil {
		d.devMu.Unlock()
		d.appendChat(fmt.Sprintf("[red]dev-up start failed: %v", err))
		cancel()
		return
	}
	d.devCmd = cmd
	d.cancel = cancel
	d.logsWG.Add(2)
	go d.streamLogs(stdout, "dev-up")
	go d.streamLogs(stderr, "dev-up")
	d.devMu.Unlock()
	d.appendChat("[blue]dev-up started (Ctrl+X to stop)")
	go func() {
		err := cmd.Wait()
		d.logsWG.Wait()
		d.devMu.Lock()
		d.devCmd = nil
		if d.cancel != nil {
			d.cancel()
			d.cancel = nil
		}
		d.devMu.Unlock()
		if err != nil {
			d.appendChat(fmt.Sprintf("[red]dev-up exited: %v", err))
		} else {
			d.appendChat("[yellow]dev-up stopped")
		}
	}()
}

func (d *dashboard) stopDevUpProcess() {
	d.devMu.Lock()
	cmd := d.devCmd
	cancel := d.cancel
	d.devMu.Unlock()
	if cmd == nil {
		d.appendChat("[yellow]dev-up not running")
		return
	}
	if cancel != nil {
		cancel()
	}
	_ = cmd.Process.Signal(os.Interrupt)
	go func() {
		d.logsWG.Wait()
		_ = cmd.Process.Kill()
	}()
}

func (d *dashboard) streamLogs(r io.Reader, label string) {
	defer d.logsWG.Done()
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		d.appendChat(fmt.Sprintf("[grey][%s][-] %s", label, line))
	}
	if err := scanner.Err(); err != nil {
		d.appendChat(fmt.Sprintf("[red]%s log error: %v", label, err))
	}
}

func fallbackString(value, def string) string {
	if strings.TrimSpace(value) == "" {
		return def
	}
	return value
}

func filterNonEmpty(items []string) []string {
	result := make([]string, 0, len(items))
	for _, item := range items {
		if strings.TrimSpace(item) != "" {
			result = append(result, item)
		}
	}
	return result
}

func shortenPath(p string) string {
	if strings.TrimSpace(p) == "" {
		return ""
	}
	if strings.HasPrefix(p, config.DocsRoot()) {
		rel, err := filepath.Rel(config.DocsRoot(), p)
		if err == nil {
			return rel
		}
	}
	if len(p) > 48 {
		return "…" + p[len(p)-45:]
	}
	return p
}

func init() {
	tview.Styles.PrimitiveBackgroundColor = tcell.ColorDefault
}
