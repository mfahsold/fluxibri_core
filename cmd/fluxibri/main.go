// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

//lint:file-ignore U1000 Experimental helpers and WIP commands not yet wired

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	urlpkg "net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"text/tabwriter"
	"time"

	"github.com/google/uuid"
	"github.com/joho/godotenv"
	"github.com/mfahsold/fluxibri_core/pkg/buildtags"
	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/grpcutil"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/modelpull"
	"github.com/mfahsold/fluxibri_core/pkg/modelupdate"
	"github.com/mfahsold/fluxibri_core/pkg/portutil"
	"github.com/mfahsold/fluxibri_core/pkg/redisutil"
	wr "github.com/mfahsold/fluxibri_core/pkg/webresearch"
	wrsearx "github.com/mfahsold/fluxibri_core/pkg/webresearch/searxng"
	"github.com/mfahsold/fluxibri_core/pkg/workspace"
	"github.com/redis/go-redis/v9"
	"github.com/spf13/cobra"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/keepalive"
	"google.golang.org/grpc/metadata"

	"github.com/spf13/viper"

	honeybadgerpb "github.com/mfahsold/fluxibri_core/proto/fluxibri/honeybadger"
	"golang.org/x/term"

	"github.com/mfahsold/fluxibri_core/pkg/model"
	"github.com/mfahsold/fluxibri_core/pkg/voice"
	pb "github.com/mfahsold/fluxibri_core/proto/fluxibri/orchestrator"
	voicepb "github.com/mfahsold/fluxibri_core/proto/fluxibri/voice"
	gnet "github.com/shirou/gopsutil/v3/net"
	"github.com/shirou/gopsutil/v3/process"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"

	// optional runtime flight recorder (Go 1.25)
	"github.com/mfahsold/fluxibri_core/pkg/flightrecorder"

	// cobra docs generation
	"github.com/spf13/cobra/doc"
)

var execCommand = exec.Command
var lookPath = exec.LookPath
var getEuid = os.Geteuid

const modulePath = "github.com/mfahsold/fluxibri_core"

const binaryMetaExt = ".meta.json"

const defaultAskSessionID = ""

const fluxSystemPrompt = "You are Fluxibri, the in-house assistant for Fluxibri employees. Base answers strictly on the provided context; if the context does not contain the information, respond that it is unavailable. Use a concise, professional tone and include inline citations like [doc-id] referencing the documents you rely on.\n\n[CONTEXT]\n{context}\n\n[QUESTION]\n{prompt}"

var binaryEnvKeys = []string{
	"CGO_CFLAGS",
	"CGO_CXXFLAGS",
	"CGO_LDFLAGS",
	"CGO_LDFLAGS_ALLOW",
	"PKG_CONFIG_PATH",
	"GOAMD64",
	"GOARCH",
	"GOOS",
	"CGO_ENABLED",
	"CC",
	"CXX",
}

var ansiRegexp = regexp.MustCompile(`\x1b\[[0-9;]*[A-Za-z]`)

type composePSRow struct {
	Service string `json:"Service"`
	Ports   string `json:"Ports"`
}

var (
	composePSMu            sync.Mutex
	composePSRows          []composePSRow
	composePSValid         bool
	composeMissingHintOnce sync.Once
)

type statusEvent struct {
	Timestamp string
	Event     string
	Fields    map[string]any
}

type statusHUD struct {
	jobID             string
	interactive       bool
	writer            io.Writer
	workers           map[string]*workerProgress
	lastLen           int
	active            bool
	contextReady      bool
	contextDocCount   int
	retrievedDocCount int
	contextTokens     int
	contextChars      int
	warpMode          string
	warpDetail        string
	warpRefinement    int
	warpJoules        float64
}

type workerProgress struct {
	name    string
	queue   string
	tokens  int
	rate    float64
	elapsed time.Duration
	state   string
}

// rtFunc adapts a function to a http.RoundTripper.
type rtFunc func(*http.Request) (*http.Response, error)

func (f rtFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func decodeStatusPayload(line string) (*statusEvent, error) {
	payload := strings.TrimSpace(line)
	if payload == "" {
		return nil, fmt.Errorf("empty payload")
	}
	var raw map[string]any
	if err := json.Unmarshal([]byte(payload), &raw); err != nil || len(raw) == 0 {
		return nil, fmt.Errorf("decode status: %w", err)
	}
	ev := &statusEvent{
		Timestamp: fmt.Sprint(raw["ts"]),
		Event:     strings.ToUpper(fmt.Sprint(raw["event"])),
		Fields:    make(map[string]any, len(raw)),
	}
	for k, v := range raw {
		if k == "event" || k == "job_id" || k == "ts" {
			continue
		}
		ev.Fields[k] = v
	}
	if ev.Event == "" {
		ev.Event = "UNKNOWN"
	}
	return ev, nil
}

func newStatusHUD(jobID string, interactive bool, w io.Writer) *statusHUD {
	if w == nil {
		w = io.Discard
	}
	return &statusHUD{
		jobID:       jobID,
		interactive: interactive,
		writer:      w,
		workers:     make(map[string]*workerProgress),
		active:      true,
	}
}

func (h *statusHUD) ensureWorker(name string) *workerProgress {
	key := strings.TrimSpace(name)
	if key == "" {
		key = "worker"
	}
	if w, ok := h.workers[key]; ok {
		return w
	}
	w := &workerProgress{name: key, state: "CLAIMED"}
	h.workers[key] = w
	return w
}

func (h *statusHUD) handleEvent(ev *statusEvent) bool {
	if h == nil || !h.active {
		return false
	}
	switch ev.Event {
	case "CLAIMED":
		worker := stringField(ev.Fields["worker"])
		if worker == "" {
			return false
		}
		wp := h.ensureWorker(worker)
		wp.queue = stringField(ev.Fields["queue"])
		wp.state = "CLAIMED"
		h.printLine()
		return true
	case "PROGRESS":
		worker := stringField(ev.Fields["worker"])
		if worker == "" {
			return false
		}
		wp := h.ensureWorker(worker)
		wp.state = "PROGRESS"
		if tokens, ok := intField(ev.Fields["tokens"]); ok {
			wp.tokens = tokens
		}
		if rate, ok := floatField(ev.Fields["rate_tps"]); ok {
			wp.rate = rate
		}
		if elapsed, ok := durationField(ev.Fields["elapsed_ms"]); ok {
			wp.elapsed = elapsed
		}
		if q := stringField(ev.Fields["queue"]); q != "" {
			wp.queue = q
		}
		h.printLine()
		return true
	case "ESCALATED":
		// One-shot informational line with reason/target; no worker assigned yet
		reason := stringField(ev.Fields["reason"])
		target := stringField(ev.Fields["target_node"])
		if reason == "" {
			reason = "unspecified"
		}
		msg := "escalation: reason=" + reason
		if target != "" {
			msg += " target=" + target
		}
		fmt.Fprintln(h.writer, msg)
		return true
	case "CONTEXT":
		if count, ok := intField(ev.Fields["doc_count"]); ok {
			h.contextDocCount = count
		}
		if ret, ok := intField(ev.Fields["retrieved_docs"]); ok {
			h.retrievedDocCount = ret
		}
		if chars, ok := intField(ev.Fields["context_chars"]); ok {
			h.contextChars = chars
		}
		if tokens, ok := intField(ev.Fields["context_tokens"]); ok {
			h.contextTokens = tokens
		}
		h.warpMode = stringField(ev.Fields["warp_mode"])
		h.warpDetail = stringField(ev.Fields["warp_detail"])
		if refine, ok := intField(ev.Fields["warp_refinement"]); ok {
			h.warpRefinement = refine
		}
		if joules, ok := floatField(ev.Fields["warp_joules"]); ok {
			h.warpJoules = joules
		}
		h.contextReady = true
		h.printLine()
		return true
	case "FAILED", "COMPLETED":
		worker := stringField(ev.Fields["worker"])
		if worker != "" {
			wp := h.ensureWorker(worker)
			wp.state = ev.Event
			if tokens, ok := intField(ev.Fields["tokens"]); ok {
				if tokens > 0 {
					wp.tokens = tokens
				}
			}
			if dur, ok := durationField(ev.Fields["duration_ms"]); ok {
				wp.elapsed = dur
			}
		}
		h.printLine()
		h.finish()
		return false
	default:
		return false
	}
}

func (h *statusHUD) printLine() {
	if h == nil {
		return
	}
	line := h.render()
	if !h.interactive {
		fmt.Fprintln(h.writer, line)
		return
	}
	plain := len(stripANSI(line))
	fmt.Fprintf(h.writer, "\r%s", line)
	if pad := h.lastLen - plain; pad > 0 {
		fmt.Fprintf(h.writer, "%s", strings.Repeat(" ", pad))
	}
	h.lastLen = plain
}

func (h *statusHUD) finish() {
	if h == nil || !h.interactive {
		return
	}
	h.active = false
	fmt.Fprint(h.writer, "\n")
}

func (h *statusHUD) contextSummary() string {
	if h == nil || !h.contextReady {
		return ""
	}
	builder := strings.Builder{}
	builder.WriteString("context:")
	builder.WriteString(strconv.Itoa(h.contextDocCount))
	builder.WriteString(" docs")
	var extras []string
	if h.retrievedDocCount > 0 && h.retrievedDocCount != h.contextDocCount {
		extras = append(extras, fmt.Sprintf("retrieved=%d", h.retrievedDocCount))
	}
	if mem := h.contextDocCount - h.retrievedDocCount; mem > 0 {
		extras = append(extras, fmt.Sprintf("memory=%d", mem))
	}
	if len(extras) > 0 {
		builder.WriteString(" (")
		builder.WriteString(strings.Join(extras, ", "))
		builder.WriteString(")")
	}
	if h.contextTokens > 0 {
		builder.WriteString(fmt.Sprintf(" ≈%d tok", h.contextTokens))
	}
	if h.warpMode != "" {
		builder.WriteString(" warp=")
		builder.WriteString(h.warpMode)
	}
	if h.warpJoules > 0 {
		builder.WriteString(fmt.Sprintf(" %.2fj", h.warpJoules))
	}
	if h.warpRefinement > 0 {
		builder.WriteString(fmt.Sprintf(" refine=%d", h.warpRefinement))
	}
	if h.warpDetail != "" {
		builder.WriteString(" (")
		builder.WriteString(h.warpDetail)
		builder.WriteString(")")
	}
	return builder.String()
}

func (h *statusHUD) render() string {
	summary := h.contextSummary()
	if len(h.workers) == 0 {
		if summary != "" {
			return fmt.Sprintf("[%s] %s", h.jobID, summary)
		}
		return fmt.Sprintf("[%s] waiting for workers", h.jobID)
	}
	totalTokens := 0
	maxElapsed := time.Duration(0)
	segments := make([]string, 0, len(h.workers))
	names := make([]string, 0, len(h.workers))
	for name := range h.workers {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		wp := h.workers[name]
		totalTokens += wp.tokens
		if wp.elapsed > maxElapsed {
			maxElapsed = wp.elapsed
		}
		seg := wp.name
		if wp.tokens > 0 {
			seg += fmt.Sprintf("=%d tok", wp.tokens)
		} else if wp.state == "CLAIMED" {
			seg += " (warming)"
		}
		if wp.rate > 0 {
			seg += fmt.Sprintf("@%.1f tps", wp.rate)
		}
		if wp.queue != "" {
			seg += fmt.Sprintf(" [%s]", wp.queue)
		}
		if wp.state == "FAILED" {
			seg += " ✗"
		}
		segments = append(segments, seg)
	}
	runtime := formatElapsed(maxElapsed)
	rate := 0.0
	if maxElapsed > 0 && totalTokens > 0 {
		rate = float64(totalTokens) / maxElapsed.Seconds()
	}
	parts := make([]string, 0, 1+len(h.workers))
	if summary != "" {
		parts = append(parts, summary)
	}
	parts = append(parts, fmt.Sprintf("tokens:%d", totalTokens))
	if maxElapsed > 0 {
		parts = append(parts, "elapsed:"+runtime)
	}
	if rate > 0 {
		parts = append(parts, fmt.Sprintf("rate:%.1f tps", rate))
	}
	parts = append(parts, "workers:"+strings.Join(segments, "; "))
	return strings.Join(parts, " | ")
}

func stringField(v any) string {
	if v == nil {
		return ""
	}
	switch val := v.(type) {
	case string:
		return strings.TrimSpace(val)
	case fmt.Stringer:
		return strings.TrimSpace(val.String())
	default:
		return strings.TrimSpace(fmt.Sprint(val))
	}
}

func intField(v any) (int, bool) {
	switch val := v.(type) {
	case int:
		return val, true
	case int32:
		return int(val), true
	case int64:
		return int(val), true
	case float32:
		return int(val), true
	case float64:
		return int(val), true
	case json.Number:
		if i, err := val.Int64(); err == nil {
			return int(i), true
		}
	case string:
		if val == "" {
			return 0, false
		}
		if i, err := strconv.ParseFloat(val, 64); err == nil {
			return int(i), true
		}
	}
	return 0, false
}

func floatField(v any) (float64, bool) {
	switch val := v.(type) {
	case float32:
		return float64(val), true
	case float64:
		return val, true
	case json.Number:
		if f, err := val.Float64(); err == nil {
			return f, true
		}
	case string:
		if val == "" {
			return 0, false
		}
		if f, err := strconv.ParseFloat(val, 64); err == nil {
			return f, true
		}
	case int:
		return float64(val), true
	case int32:
		return float64(val), true
	case int64:
		return float64(val), true
	}
	return 0, false
}

func durationField(v any) (time.Duration, bool) {
	if ms, ok := intField(v); ok {
		return time.Duration(ms) * time.Millisecond, true
	}
	return 0, false
}

func formatElapsed(d time.Duration) string {
	if d <= 0 {
		return "00:00.0"
	}
	minutes := int(d.Minutes())
	seconds := d.Seconds() - float64(minutes*60)
	return fmt.Sprintf("%02d:%04.1f", minutes, seconds)
}

func stripANSI(s string) string {
	return ansiRegexp.ReplaceAllString(s, "")
}

func formatStatusEvent(ev *statusEvent) string {
	if ev == nil {
		return ""
	}
	ts := ev.Timestamp
	if ts == "" {
		ts = time.Now().UTC().Format(time.RFC3339Nano)
	}
	extras := make([]string, 0, len(ev.Fields))
	ordered := func(keys ...string) {
		for _, key := range keys {
			if val, ok := ev.Fields[key]; ok {
				extras = append(extras, fmt.Sprintf("%s=%v", key, val))
				delete(ev.Fields, key)
			}
		}
	}
	ordered("queue", "worker", "tokens", "delta_tokens", "elapsed_ms", "rate_tps", "error")
	if len(ev.Fields) > 0 {
		keys := make([]string, 0, len(ev.Fields))
		for k := range ev.Fields {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, key := range keys {
			extras = append(extras, fmt.Sprintf("%s=%v", key, ev.Fields[key]))
		}
	}
	detail := ""
	if len(extras) > 0 {
		detail = " " + strings.Join(extras, " ")
	}
	return fmt.Sprintf("[%s] %-11s%s", ts, ev.Event, detail)
}

func formatStatusHash(hash map[string]string) string {
	if len(hash) == 0 {
		return ""
	}
	ev := &statusEvent{
		Timestamp: hash["updated_ts"],
		Event:     strings.ToUpper(hash["state"]),
		Fields:    make(map[string]any, len(hash)),
	}
	for k, v := range hash {
		if k == "state" || k == "updated_ts" {
			continue
		}
		ev.Fields[k] = v
	}
	if ev.Event == "" {
		ev.Event = strings.ToUpper(hash["last_event"])
		if ev.Event == "" {
			ev.Event = "UNKNOWN"
		}
	}
	return formatStatusEvent(ev)
}

func hashToEvent(hash map[string]string) *statusEvent {
	if len(hash) == 0 {
		return nil
	}
	ev := &statusEvent{
		Timestamp: hash["updated_ts"],
		Event:     strings.ToUpper(hash["state"]),
		Fields:    make(map[string]any, len(hash)),
	}
	if ev.Event == "" {
		ev.Event = strings.ToUpper(hash["last_event"])
	}
	if ev.Event == "" {
		ev.Event = "UNKNOWN"
	}
	for k, v := range hash {
		if k == "state" || k == "updated_ts" || k == "last_event" {
			continue
		}
		ev.Fields[k] = v
	}
	return ev
}

func startStatusPrinter(jobID string, quiet bool) (func(), error) {
	if quiet || strings.TrimSpace(jobID) == "" {
		return func() {}, nil
	}
	if err := config.LoadAll(); err != nil {
		return nil, err
	}
	rdb := redis.NewClient(&redis.Options{
		Addr:        config.RedisAddr(),
		Password:    os.Getenv("REDIS_PASSWORD"),
		PoolSize:    config.RedisPoolSize(),
		PoolTimeout: config.RedisPoolTimeout(),
	})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	interactive := term.IsTerminal(int(os.Stderr.Fd())) && !quiet
	var hud *statusHUD
	if interactive {
		hud = newStatusHUD(jobID, true, os.Stderr)
	}
	go func() {
		defer close(done)
		defer rdb.Close()
		fmt.Fprintf(os.Stderr, "Watching status:%s\n", jobID)
		hashCtx, hashCancel := context.WithTimeout(ctx, config.RedisPubSubTimeout())
		hash, err := rdb.HGetAll(hashCtx, "job_status:"+jobID).Result()
		hashCancel()
		if err == nil && len(hash) > 0 {
			if hud != nil {
				if ev := hashToEvent(hash); ev != nil {
					hud.handleEvent(ev)
				}
			} else if line := formatStatusHash(hash); line != "" {
				fmt.Fprintln(os.Stderr, line)
			}
		}
		sub := rdb.Subscribe(ctx, "status:"+jobID)
		defer sub.Close()
		if _, err := sub.Receive(ctx); err != nil {
			if ctx.Err() == nil {
				fmt.Fprintf(os.Stderr, "status subscribe error: %v\n", err)
			}
			return
		}
		ch := sub.Channel()
		for {
			select {
			case <-ctx.Done():
				return
			case msg, ok := <-ch:
				if !ok {
					return
				}
				ev, err := decodeStatusPayload(msg.Payload)
				if err != nil {
					line := strings.TrimSpace(msg.Payload)
					if line != "" {
						fmt.Fprintln(os.Stderr, line)
					}
					continue
				}
				if hud != nil && hud.handleEvent(ev) {
					if ev.Event == "COMPLETED" || ev.Event == "FAILED" {
						return
					}
					continue
				}
				fmt.Fprintln(os.Stderr, formatStatusEvent(ev))
				if ev.Event == "COMPLETED" || ev.Event == "FAILED" {
					return
				}
			}
		}
	}()
	return func() {
		cancel()
		<-done
	}, nil
}

type chatLogEntry struct {
	Timestamp string       `json:"ts"`
	Role      string       `json:"role"`
	Content   string       `json:"content"`
	Docs      []chatLogDoc `json:"docs,omitempty"`
}

type chatLogDoc struct {
	ID       string `json:"id,omitempty"`
	Metadata string `json:"metadata,omitempty"`
	Content  string `json:"content,omitempty"`
}

func appendChatLog(session, question, answer string, docs []*pb.Document) error {
	path, err := chatLogPath(session)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	stamp := time.Now().UTC().Format(time.RFC3339Nano)
	entries := []chatLogEntry{
		{Timestamp: stamp, Role: "user", Content: question},
		{Timestamp: stamp, Role: "assistant", Content: answer, Docs: mapDocs(docs)},
	}
	enc := json.NewEncoder(f)
	for _, entry := range entries {
		if err := enc.Encode(entry); err != nil {
			return err
		}
	}
	return nil
}

func printChatHistory(w io.Writer, session string) error {
	path, err := chatLogPath(session)
	if err != nil {
		return err
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		var entry chatLogEntry
		if err := json.Unmarshal(scanner.Bytes(), &entry); err != nil {
			return err
		}
		fmt.Fprintf(w, "%s [%s] %s\n", entry.Timestamp, entry.Role, entry.Content)
	}
	return scanner.Err()
}

func chatLogPath(session string) (string, error) {
	base, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	file := sanitizeSession(session)
	if file == "" {
		return "", fmt.Errorf("invalid session identifier")
	}
	return filepath.Join(base, ".fluxibri", "chat", file+".jsonl"), nil
}

func sanitizeSession(s string) string {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return ""
	}
	replacer := strings.NewReplacer("/", "_", "\\", "_", "..", "_", "\n", "_", "\r", "_")
	return replacer.Replace(trimmed)
}

func mapDocs(docs []*pb.Document) []chatLogDoc {
	if len(docs) == 0 {
		return nil
	}
	out := make([]chatLogDoc, 0, len(docs))
	for _, d := range docs {
		if d == nil {
			continue
		}
		out = append(out, chatLogDoc{
			ID:       strings.TrimSpace(d.GetDocId()),
			Metadata: strings.TrimSpace(d.GetMetadata()),
			Content:  strings.TrimSpace(d.GetContent()),
		})
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func composePSListing() ([]composePSRow, error) {
	composePSMu.Lock()
	if composePSValid {
		rows := composePSRows
		composePSMu.Unlock()
		return rows, nil
	}
	composePSMu.Unlock()

	base := filepath.Join("deploy", "compose", "docker-compose.yml")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "docker", "compose", "-f", base, "ps", "--format", "json")
	out, err := cmd.Output()
	if err != nil || len(out) == 0 {
		return nil, err
	}
	var rows []composePSRow
	if err := json.Unmarshal(out, &rows); err != nil {
		return nil, err
	}
	cache := append([]composePSRow(nil), rows...)
	composePSMu.Lock()
	composePSRows = cache
	composePSValid = true
	composePSMu.Unlock()
	return rows, nil
}

func invalidateComposePSCache() {
	composePSMu.Lock()
	composePSValid = false
	composePSRows = nil
	composePSMu.Unlock()
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

func resolvePath(p string) string {
	if strings.TrimSpace(p) == "" {
		return ""
	}
	expanded := os.ExpandEnv(p)
	if filepath.IsAbs(expanded) {
		return expanded
	}
	if abs, err := filepath.Abs(expanded); err == nil {
		return abs
	}
	return expanded
}

func grpcDialOptions(addr string) ([]grpc.DialOption, error) {
	defaultKP := keepalive.ClientParameters{Time: config.GRPCKeepaliveTime(), Timeout: config.GRPCKeepaliveTimeout(), PermitWithoutStream: true}
	return grpcDialOptionsWithKeepalive(addr, defaultKP)
}

func grpcDialOptionsWithKeepalive(addr string, kp keepalive.ClientParameters) ([]grpc.DialOption, error) {
	creds, err := grpcutil.ClientTransportCredentials(addr)
	if err != nil {
		return nil, err
	}
	if kp.Time <= 0 {
		kp.Time = config.GRPCKeepaliveTime()
	}
	if kp.Timeout <= 0 {
		kp.Timeout = config.GRPCKeepaliveTimeout()
	}
	kp.PermitWithoutStream = true
	opts := []grpc.DialOption{
		grpc.WithTransportCredentials(creds),
		grpc.WithKeepaliveParams(kp),
	}
	if logging.GRPCEnabled() {
		opts = append(opts,
			grpc.WithUnaryInterceptor(logging.UnaryClientInterceptor),
			grpc.WithStreamInterceptor(logging.StreamClientInterceptor),
		)
	}
	return opts, nil
}

func dialOrchestrator(addr string) (*grpc.ClientConn, error) {
	if addr == "" {
		host := firstNonEmpty(os.Getenv("ORCHESTRATOR_HOST"), "localhost")
		port := firstNonEmpty(os.Getenv("ORCHESTRATOR_GRPC_PORT"), "9000")
		addr = net.JoinHostPort(host, port)
	}
	opts, err := grpcDialOptions(addr)
	if err != nil {
		return nil, err
	}
	return grpc.NewClient(addr, opts...)
}

// resolveOrchestratorAddr returns the best-effort address to reach the orchestrator.
// Preference order:
// 1) ORCHESTRATOR_ADDR (explicit override)
// 2) Dev Up state file (logs/devup_state.json) dynamic port
// 3) viper ORCHESTRATOR_HOST + ORCHESTRATOR_GRPC_PORT, falling back to localhost:9000
func resolveOrchestratorAddr() string {
	if addr := strings.TrimSpace(os.Getenv("ORCHESTRATOR_ADDR")); addr != "" {
		return addr
	}
	if addr := orchestratorAddrFromDevUpState(); addr != "" {
		return addr
	}
	host := viper.GetString("ORCHESTRATOR_HOST")
	if host == "" {
		host = "localhost"
	}
	return fmt.Sprintf("%s:%d", host, config.OrchestratorPortInt())
}

func orchestratorAddrFromDevUpState() string {
	// best-effort read; ignore errors
	path := statePath()
	b, err := os.ReadFile(path)
	if err != nil || len(b) == 0 {
		return ""
	}
	var st struct {
		Ports map[string]int `json:"ports"`
	}
	if err := json.Unmarshal(b, &st); err != nil {
		return ""
	}
	if st.Ports != nil {
		if p := st.Ports["orchestrator"]; p > 0 {
			return fmt.Sprintf("localhost:%d", p)
		}
	}
	return ""
}

type proc struct {
	cmd     *exec.Cmd
	name    string
	pidFile string
	done    chan error
}

func pidDir() string {
	dir := filepath.Join("logs", "pids")
	_ = os.MkdirAll(dir, 0o755)
	return dir
}

func pidFilePath(name string) string {
	if name == "" {
		return ""
	}
	filename := strings.ReplaceAll(name, string(os.PathSeparator), "_")
	return filepath.Join(pidDir(), fmt.Sprintf("%s.pid", filename))
}

func writePIDFile(name string, pid int) (string, error) {
	if name == "" || pid <= 0 {
		return "", fmt.Errorf("invalid pid file request")
	}
	path := pidFilePath(name)
	if err := os.WriteFile(path, []byte(strconv.Itoa(pid)), 0o644); err != nil {
		return "", err
	}
	return path, nil
}

func removePIDFile(path string) {
	if path == "" {
		return
	}
	_ = os.Remove(path)
}

func startProcess(cmd *exec.Cmd) (*proc, error) {
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if cmd.Stdin == nil {
		cmd.Stdin = os.Stdin
	}
	if len(cmd.Env) == 0 {
		cmd.Env = os.Environ()
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start %s: %w", cmd.Path, err)
	}
	p := &proc{cmd: cmd, name: filepath.Base(cmd.Path), done: make(chan error, 1)}
	go func() {
		err := cmd.Wait()
		removePIDFile(p.pidFile)
		p.done <- err
	}()
	return p, nil
}

// startProcessLogged starts cmd and tees stdout/stderr to on-disk service logs
// under logs/serv_<name>_YYYYMMDD-HHMMSS.log while printing to console.
func startProcessLogged(name string, cmd *exec.Cmd) (*proc, error) {
	_ = os.MkdirAll("logs", 0o755)
	ts := time.Now().Format("20060102-150405")
	path := filepath.Join("logs", fmt.Sprintf("serv_%s_%s.log", name, ts))
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if cmd.Stdin == nil {
		cmd.Stdin = os.Stdin
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "⚠️  could not open op log %s: %v\n", path, err)
	}
	if f != nil {
		cmd.Stdout = io.MultiWriter(os.Stdout, f)
		cmd.Stderr = io.MultiWriter(os.Stderr, f)
	} else {
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
	}
	if err := cmd.Start(); err != nil {
		if f != nil {
			_ = f.Close()
		}
		return nil, fmt.Errorf("start %s: %w", cmd.Path, err)
	}
	p := &proc{cmd: cmd, name: name, done: make(chan error, 1)}
	if pidFile, err := writePIDFile(name, cmd.Process.Pid); err != nil {
		logging.Logger.Sugar().Warnf("failed to write pid file for %s: %v", name, err)
	} else {
		p.pidFile = pidFile
	}
	go func() {
		err := cmd.Wait()
		if f != nil {
			_ = f.Close()
		}
		removePIDFile(p.pidFile)
		p.done <- err
	}()
	return p, nil
}

// resolveRetrieverAddrInteractive tries to find a reachable retriever address.
// It prefers RETRIEVER_ADDR when set. Otherwise it attempts to detect a host
// port published by docker compose for the retriever service. If the service
// is running without a published port and we're in an interactive TTY, it can
// offer to expose the port via a compose override and restart the service.
func resolveRetrieverAddrInteractive() string {
	if v := os.Getenv("RETRIEVER_ADDR"); v != "" {
		return v
	}
	// Try to detect a published host port from docker compose ps --format json
	if port, found := detectRetrieverPortFromCompose(); found && port > 0 {
		return fmt.Sprintf("localhost:%d", port)
	}
	// If compose has retriever but no port, optionally expose interactively
	if has, _ := composeHasService("retriever"); has && isTTY() {
		fmt.Fprintf(os.Stderr, "retriever not exposed on host. Expose port 9001 now? [Y/n] ")
		if askYes("") { // reuse askYes on same line
			if err := composeExposeRetriever("9001"); err == nil {
				return "localhost:9001"
			}
		}
	}
	// Fallback to default localhost:RETRIEVER_PORT
	return fmt.Sprintf("localhost:%d", config.RetrieverPortInt())
}

func isTTY() bool {
	return term.IsTerminal(int(os.Stdin.Fd()))
}

// detectRetrieverPortFromCompose returns the published host port for
// retriever->9001 if available.
func detectComposePort(service string, internalPort int) (int, bool) {
	rows, err := composePSListing()
	if err != nil {
		return 0, false
	}
	needle := fmt.Sprintf("->%d/", internalPort)
	for _, r := range rows {
		if strings.TrimSpace(r.Service) != service || r.Ports == "" {
			continue
		}
		parts := strings.Split(r.Ports, ",")
		for _, p := range parts {
			p = strings.TrimSpace(p)
			if i := strings.Index(p, needle); i > 0 {
				seg := p[:i]
				if j := strings.LastIndex(seg, ":"); j != -1 {
					hp := strings.TrimSpace(seg[j+1:])
					if v, e := strconv.Atoi(hp); e == nil {
						return v, true
					}
				}
			}
		}
	}
	return 0, false
}

func detectRetrieverPortFromCompose() (int, bool) {
	return detectComposePort("retriever", 9001)
}

// detectOrchestratorPortFromCompose returns the published host port for
// orchestrator->9000 if available.
func detectOrchestratorPortFromCompose() (int, bool) {
	return detectComposePort("orchestrator", 9000)
}

func composeMissingHint() {
	composeMissingHintOnce.Do(func() {
		fmt.Fprintln(os.Stderr, "docker compose is not available. Install Docker Compose or run ./scripts/quickstart.sh to manage the stack.")
	})
}

func isComposeUnavailable(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, exec.ErrNotFound) {
		return true
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		msg := strings.ToLower(string(exitErr.Stderr))
		if strings.Contains(msg, "'compose' is not a docker command") || strings.Contains(msg, "unknown command \"compose\"") {
			return true
		}
	}
	return false
}

// composeHasService checks if a compose service exists (regardless of ports).
func composeHasService(name string) (bool, error) {
	rows, err := composePSListing()
	if err != nil {
		if isComposeUnavailable(err) {
			composeMissingHint()
			return false, nil
		}
		return false, err
	}
	for _, r := range rows {
		if strings.TrimSpace(r.Service) == name {
			return true, nil
		}
	}
	return false, nil
}

// composeExposeRetriever writes an override file to publish retriever:9001 to host
// and applies it with docker compose up -d retriever.
func composeExposeRetriever(hostPort string) error {
	base := filepath.Join("deploy", "compose", "docker-compose.yml")
	override := filepath.Join("deploy", "compose", "docker-compose.override.yml")
	content := fmt.Sprintf("services:\n  retriever:\n    ports:\n      - \"%s:9001\"\n", hostPort)
	if err := os.WriteFile(override, []byte(content), 0o644); err != nil {
		return err
	}
	var stderr bytes.Buffer
	c := exec.Command("docker", "compose", "-f", base, "-f", override, "up", "-d", "retriever")
	c.Stdout = os.Stdout
	c.Stderr = io.MultiWriter(os.Stderr, &stderr)
	err := c.Run()
	invalidateComposePSCache()
	if err != nil {
		// Remove the override so the next attempt does not inherit partial state.
		_ = os.Remove(override)
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return fmt.Errorf("docker compose expose retriever: %w: %s", err, msg)
		}
		return fmt.Errorf("docker compose expose retriever: %w", err)
	}
	return nil
}

func killWithNetstat(port int) error {
	conns, err := gnet.Connections("tcp")
	if err != nil {
		return err
	}
	killed := false
	seen := make(map[int32]struct{})
	for _, c := range conns {
		if int(c.Laddr.Port) != port {
			continue
		}
		if c.Pid <= 0 {
			continue
		}
		if _, ok := seen[c.Pid]; ok {
			continue
		}
		seen[c.Pid] = struct{}{}
		p, err := process.NewProcess(c.Pid)
		if err != nil {
			continue
		}
		if runtime.GOOS == "windows" {
			err = p.Kill()
		} else {
			err = p.Terminate()
		}
		if err != nil {
			return err
		}
		killed = true
	}
	if !killed {
		return fmt.Errorf("no process found on port %d", port)
	}
	if err := ensureModelCache(); err != nil {
		return err
	}
	return nil
}

func freePort(port int) error {
	if portutil.IsFree(port) {
		return nil
	}
	if err := killWithNetstat(port); err == nil {
		for i := 0; i < 20; i++ {
			if portutil.IsFree(port) {
				return nil
			}
			time.Sleep(100 * time.Millisecond)
		}
		return errors.New("port still busy after kill attempt")
	}
	if _, err := exec.LookPath("fuser"); err == nil {
		c := execCommand("sudo", "fuser", "-k", fmt.Sprintf("%d/tcp", port))
		c.Stdout = os.Stdout
		c.Stderr = os.Stderr
		if err := c.Run(); err != nil {
			return err
		}
	} else if lp, err := exec.LookPath("lsof"); err == nil {
		cmd := fmt.Sprintf("%s -t -i:%d | xargs -r sudo kill -9", lp, port)
		c := execCommand("bash", "-c", cmd)
		c.Stdout = os.Stdout
		c.Stderr = os.Stderr
		if err := c.Run(); err != nil {
			return err
		}
	} else {
		return errors.New("neither gopsutil, fuser nor lsof found")
	}
	for i := 0; i < 20; i++ {
		if portutil.IsFree(port) {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return errors.New("port still busy after kill attempt")
}

func envBool(key string, def bool) bool {
	if v := os.Getenv(key); v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			return b
		}
	}
	// Do not emit progress logs from a generic env reader.
	return def
}

func getIntEnv(key string, def int) int {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func getFloatEnv(key string, def float64) float64 {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			return f
		}
	}
	return def
}

// logBootBar prints a simple green boot progress bar to the console logs.
// Cosmetic aid to visualize dev-up progress.
func logBootBar(step string, idx, total int) {
	if total <= 0 {
		total = 1
	}
	if idx < 0 {
		idx = 0
	}
	if idx > total {
		idx = total
	}
	filled := idx * 20 / total
	if filled < 0 {
		filled = 0
	}
	if filled > 20 {
		filled = 20
	}
	bar := strings.Repeat("#", filled) + strings.Repeat("-", 20-filled)
	logging.Logger.Sugar().Infof("[dev-up] \x1b[32m[%s]\x1b[0m %s (%d/%d)", bar, step, idx, total)
}

func ensureModelCache() error {
	dir := config.ModelCacheDir()
	return os.MkdirAll(dir, 0o755)
}

func buildRedisArgs(bin, conf string, port int) ([]string, error) {
	args := []string{bin}
	if conf != "" {
		if _, err := os.Stat(conf); err != nil {
			return nil, fmt.Errorf("redis config '%s' not found", conf)
		}
		args = append(args, conf)
	}
	args = append(args, "--port", strconv.Itoa(port))
	// Only set --dir when no external config is provided. When using a
	// config file, the 'dir' there should be authoritative (we rewrite it
	// via ensureLocalRedisConf for bare‑metal runs).
	if conf == "" {
		dataDir := filepath.Join(".", "redis_data")
		args = append(args, "--dir", dataDir)
	}

	_ = bin // modules now baked into redis-stack image
	return args, nil
}

// ensureLocalRedisConf rewrites the provided Redis config so that the 'dir'
// points to the specified dataDir. This avoids using '/data' from the Docker
// config when running bare-metal. Returns the path to the rewritten config.
func ensureLocalRedisConf(conf, dataDir string) (string, error) {
	b, err := os.ReadFile(conf)
	if err != nil {
		return "", err
	}
	lines := strings.Split(string(b), "\n")
	out := make([]string, 0, len(lines))
	replaced := false
	for _, ln := range lines {
		t := strings.TrimSpace(ln)
		if strings.HasPrefix(t, "dir ") {
			out = append(out, "dir "+dataDir)
			replaced = true
			continue
		}
		out = append(out, ln)
	}
	if !replaced {
		out = append(out, "dir "+dataDir)
	}
	if err := os.MkdirAll("redis_data", 0o755); err != nil {
		return "", err
	}
	outPath := filepath.Join("redis_data", "redis_local.conf")
	if err := os.WriteFile(outPath, []byte(strings.Join(out, "\n")), 0o644); err != nil {
		return "", err
	}
	return outPath, nil
}

func buildDockerRedisArgs(port int) []string {
	name := config.RedisContainerName()
	args := []string{"docker", "run", "--name", name, "-d"}
	if runtime.GOARCH == "arm64" {
		args = append(args, "--platform", "linux/arm64")
	}
	args = append(args,
		"-p", fmt.Sprintf("%d:6379", port),
		"-v", "./deploy/configs/redis.conf:/redis.conf:ro",
		"-v", "redis_data:/data",
		"-e", "REDIS_PASSWORD",
		"--health-cmd=redis-cli ping",
		"--health-interval=10s",
		"--health-retries=10",
		"--health-start-period=30s",
		"redis/redis-stack-server:latest",
		"sh", "-c",
		"grep -v '^bind 127\\.0\\.0\\.1' /redis.conf | grep -v '^bind ::1' > /tmp/redis.conf && echo 'bind 0.0.0.0' >> /tmp/redis.conf && if [ -n \"$REDIS_PASSWORD\" ]; then echo \"requirepass $REDIS_PASSWORD\" >> /tmp/redis.conf; fi; redis-stack-server /tmp/redis.conf",
	)
	return args
}

func startRedisContainer(port int) (*proc, error) {
	name := config.RedisContainerName()
	_ = exec.Command("docker", "rm", "-f", name).Run()
	args := buildDockerRedisArgs(port)
	return startProcess(execCommand(args[0], args[1:]...))
}

func processAlive(cmd *exec.Cmd) bool {
	if cmd == nil || cmd.Process == nil {
		return false
	}
	return cmd.Process.Signal(syscall.Signal(0)) == nil
}

func shutdownGraceDuration() time.Duration {
	if v := strings.TrimSpace(os.Getenv("FLUXIBRI_SHUTDOWN_GRACE")); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			if d > 0 {
				return d
			}
		} else if secs, err := strconv.Atoi(v); err == nil && secs > 0 {
			return time.Duration(secs) * time.Second
		}
	}
	return 10 * time.Second
}

func shutdownForceDuration() time.Duration {
	if v := strings.TrimSpace(os.Getenv("FLUXIBRI_SHUTDOWN_FORCE")); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			if d > 0 {
				return d
			}
		} else if secs, err := strconv.Atoi(v); err == nil && secs > 0 {
			return time.Duration(secs) * time.Second
		}
	}
	return 5 * time.Second
}

func stopProcess(p *proc) {
	stopProcessWithTimeout(p, shutdownGraceDuration(), shutdownForceDuration())
}

func stopProcessWithTimeout(p *proc, termWait, killWait time.Duration) {
	if p == nil || !processAlive(p.cmd) {
		return
	}
	_ = p.cmd.Process.Signal(syscall.SIGTERM)
	select {
	case <-p.done:
		return
	case <-time.After(termWait):
	}

	// Last attempt before SIGKILL – let the process handle one more SIGTERM.
	_ = p.cmd.Process.Signal(syscall.SIGTERM)
	select {
	case <-p.done:
		return
	case <-time.After(killWait):
	}

	_ = p.cmd.Process.Signal(syscall.SIGKILL)
	<-p.done
}

func startGoProcess(subCmd string, extraEnv map[string]string, debug bool, args ...string) (*proc, error) {
	goBin := "go"
	runArgs := []string{"run"}
	// Align go run tags with our build tag selection so warp_core (and others)
	// are enabled in fallback mode as well.
	tags := buildtags.Collect()
	if len(tags) > 0 {
		runArgs = append(runArgs, "-tags="+strings.Join(tags, ","))
	}
	runArgs = append(runArgs, subCmd)
	runArgs = append(runArgs, args...)
	cmd := execCommand(goBin, runArgs...)
	env := os.Environ()
	for k, v := range extraEnv {
		env = append(env, fmt.Sprintf("%s=%s", k, v))
	}
	cmd.Env = env
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if debug {
		fmt.Println("DBG PATH:", os.Getenv("PATH"))
		if lp, err := exec.LookPath(goBin); err != nil {
			fmt.Println("DBG LookPath go:", lp, err)
		} else {
			fmt.Println("DBG LookPath go:", lp)
		}
		fmt.Printf("DBG Cmd.Args: %q\n", cmd.Args)
	}
	return startProcess(cmd)
}

// buildOrRunBinary builds a sub-command into build/<name> and runs it. This
// avoids first-run compile stalls for long-lived services (retriever,
// orchestrator, worker). Falls back to `go run` when build fails to keep
// behavior compatible.
func buildOrRunBinary(subCmd string, extraEnv map[string]string, debug bool, args ...string) (*proc, error) {
	tags := buildtags.Collect()
	base := filepath.Base(subCmd)
	outDir := filepath.Join("build")
	_ = os.MkdirAll(outDir, 0o755)
	out := filepath.Join(outDir, base)
	binaryExists := false
	if fi, err := os.Stat(out); err == nil && !fi.IsDir() {
		binaryExists = true
	}

	// If on-the-fly builds are disabled, reuse existing binaries or return an error when missing.
	skipBuild := os.Getenv("NO_ON_THE_FLY_BUILD") == "1" || os.Getenv("DEVUP_SKIP_BUILD") == "1"
	if skipBuild {
		if binaryExists {
			if debug {
				fmt.Printf("DBG reuse existing binary (skip flag) %s\n", out)
			}
			return startPrebuiltBinary(base, out, extraEnv, args...)
		}
		return nil, fmt.Errorf("on-the-fly builds disabled; binary %s not found in %s. Run quickstart build or unset DEVUP_SKIP_BUILD to rebuild", subCmd, outDir)
	}

	forceRebuild := os.Getenv("DEVUP_FORCE_BUILD") == "1"
	if binaryExists && !forceRebuild {
		fresh, err := binaryFreshEnough(out, subCmd, tags, debug)
		if err != nil && debug {
			fmt.Printf("DBG binary freshness check failed for %s: %v\n", subCmd, err)
		}
		if err == nil && fresh {
			if debug {
				fmt.Printf("DBG reuse existing binary %s\n", out)
			}
			return startPrebuiltBinary(base, out, extraEnv, args...)
		}
	}

	// Build binary
	buildArgs := []string{"build", "-o", out}
	if len(tags) > 0 {
		buildArgs = append(buildArgs, "-tags="+strings.Join(tags, ","))
	}
	buildArgs = append(buildArgs, subCmd)
	bcmd := execCommand("go", buildArgs...)
	bcmd.Env = os.Environ()
	if debug {
		// Surface build output to help diagnose CGO/linker issues
		bcmd.Stdout = os.Stdout
		bcmd.Stderr = os.Stderr
		fmt.Println("DBG build:", strings.Join(bcmd.Args, " "))
	}
	if err := bcmd.Run(); err != nil {
		// Fallback to go run on build error
		if debug {
			fmt.Println("DBG build failed, falling back to go run:", err)
		}
		return startGoProcess(subCmd, extraEnv, debug, args...)
	}
	if debug {
		fmt.Printf("DBG built binary %s\n", out)
	}
	if err := saveBinaryMetadata(out, tags); err != nil && debug {
		fmt.Printf("DBG failed writing build metadata for %s: %v\n", out, err)
	}
	return startPrebuiltBinary(base, out, extraEnv, args...)
}

func startPrebuiltBinary(name, path string, extraEnv map[string]string, args ...string) (*proc, error) {
	cmd := execCommand(path, args...)
	env := os.Environ()
	for k, v := range extraEnv {
		env = append(env, fmt.Sprintf("%s=%s", k, v))
	}
	cmd.Env = env
	return startProcessLogged(name, cmd)
}

var errBinaryMetaMissing = errors.New("binary metadata missing")

type binaryMetadata struct {
	Tags      []string          `json:"tags"`
	Env       map[string]string `json:"env"`
	GoVersion string            `json:"go_version"`
}

type goListPackage struct {
	ImportPath      string
	Dir             string
	GoFiles         []string
	CgoFiles        []string
	CFiles          []string
	CXXFiles        []string
	MFiles          []string
	HFiles          []string
	FFiles          []string
	SFiles          []string
	SwigFiles       []string
	SwigCXXFiles    []string
	TestGoFiles     []string
	XTestGoFiles    []string
	EmbedFiles      []string
	XTestEmbedFiles []string
	OtherFiles      []string
	SysoFiles       []string
	Module          *struct{ Path string }
	Standard        bool
	DepOnly         bool
}

func binaryFreshEnough(outPath, pkg string, tags []string, debug bool) (bool, error) {
	binInfo, err := os.Stat(outPath)
	if err != nil {
		if debug {
			fmt.Printf("DBG binary %s missing: %v\n", outPath, err)
		}
		return false, nil
	}
	meta, err := loadBinaryMetadata(outPath)
	if err != nil {
		if errors.Is(err, errBinaryMetaMissing) {
			if debug {
				fmt.Printf("DBG binary metadata missing for %s\n", outPath)
			}
			return false, nil
		}
		return false, err
	}
	curTags := append([]string(nil), tags...)
	sort.Strings(curTags)
	if len(curTags) != len(meta.Tags) {
		if debug {
			fmt.Printf("DBG tag mismatch for %s (have %v want %v)\n", outPath, meta.Tags, curTags)
		}
		return false, nil
	}
	for i := range curTags {
		if curTags[i] != meta.Tags[i] {
			if debug {
				fmt.Printf("DBG tag mismatch for %s (have %v want %v)\n", outPath, meta.Tags, curTags)
			}
			return false, nil
		}
	}
	curEnv := captureBinaryEnv()
	for _, key := range binaryEnvKeys {
		if meta.Env[key] != curEnv[key] {
			if debug {
				fmt.Printf("DBG env mismatch %s=%q vs meta=%q\n", key, curEnv[key], meta.Env[key])
			}
			return false, nil
		}
	}
	if meta.GoVersion != runtime.Version() {
		if debug {
			fmt.Printf("DBG go version mismatch (%s vs %s)\n", meta.GoVersion, runtime.Version())
		}
		return false, nil
	}
	latest, err := latestSourceModTime(pkg, tags)
	if err != nil {
		return false, err
	}
	if extra := extraDependencyModTime(tags); extra.After(latest) {
		latest = extra
	}
	binMod := binInfo.ModTime()
	if binMod.Before(latest) {
		if debug {
			fmt.Printf("DBG binary %s older than sources (%s < %s)\n", outPath, binMod.Format(time.RFC3339Nano), latest.Format(time.RFC3339Nano))
		}
		return false, nil
	}
	return true, nil
}

func captureBinaryEnv() map[string]string {
	out := make(map[string]string, len(binaryEnvKeys))
	for _, key := range binaryEnvKeys {
		out[key] = os.Getenv(key)
	}
	return out
}

func saveBinaryMetadata(binaryPath string, tags []string) error {
	metaPath := binaryPath + binaryMetaExt
	meta := binaryMetadata{
		Tags:      append([]string(nil), tags...),
		Env:       captureBinaryEnv(),
		GoVersion: runtime.Version(),
	}
	sort.Strings(meta.Tags)
	data, err := json.Marshal(meta)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(metaPath), filepath.Base(metaPath)+".")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return os.Rename(tmp.Name(), metaPath)
}

func loadBinaryMetadata(binaryPath string) (*binaryMetadata, error) {
	metaPath := binaryPath + binaryMetaExt
	data, err := os.ReadFile(metaPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, errBinaryMetaMissing
		}
		return nil, err
	}
	var meta binaryMetadata
	if err := json.Unmarshal(data, &meta); err != nil {
		return nil, err
	}
	if meta.Env == nil {
		meta.Env = make(map[string]string)
	}
	for _, key := range binaryEnvKeys {
		if _, ok := meta.Env[key]; !ok {
			meta.Env[key] = ""
		}
	}
	sort.Strings(meta.Tags)
	return &meta, nil
}

func latestSourceModTime(pkg string, tags []string) (time.Time, error) {
	var latest time.Time
	seen := make(map[string]struct{})
	collect := func(includeDeps bool) error {
		args := []string{"list", "-json"}
		if includeDeps {
			args = append(args, "-deps")
		}
		if len(tags) > 0 {
			args = append(args, "-tags="+strings.Join(tags, ","))
		}
		args = append(args, pkg)
		cmd := execCommand("go", args...)
		cmd.Env = os.Environ()
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			return err
		}
		if err := cmd.Start(); err != nil {
			return err
		}
		dec := json.NewDecoder(stdout)
		for {
			var p goListPackage
			if err := dec.Decode(&p); err != nil {
				if errors.Is(err, io.EOF) {
					break
				}
				cmd.Wait()
				return err
			}
			if !shouldInspectPackage(&p) {
				continue
			}
			for _, path := range packageFileList(&p) {
				if _, ok := seen[path]; ok {
					continue
				}
				seen[path] = struct{}{}
				if fi, err := os.Stat(path); err == nil {
					if fi.ModTime().After(latest) {
						latest = fi.ModTime()
					}
				}
			}
		}
		return cmd.Wait()
	}
	if err := collect(false); err != nil {
		return time.Time{}, err
	}
	if err := collect(true); err != nil {
		return time.Time{}, err
	}
	return latest, nil
}

func shouldInspectPackage(p *goListPackage) bool {
	if p.Standard {
		return false
	}
	if p.Module == nil || p.Module.Path == "" {
		return strings.HasPrefix(p.ImportPath, modulePath) || strings.HasPrefix(p.ImportPath, "command-line-arguments")
	}
	if p.Module.Path == modulePath {
		return true
	}
	return strings.HasPrefix(p.Module.Path, modulePath+"/")
}

func packageFileList(p *goListPackage) []string {
	files := make([]string, 0, len(p.GoFiles)+len(p.CgoFiles)+len(p.CFiles)+len(p.CXXFiles)+len(p.MFiles)+len(p.HFiles)+len(p.FFiles)+len(p.SFiles)+len(p.SwigFiles)+len(p.SwigCXXFiles)+len(p.TestGoFiles)+len(p.XTestGoFiles)+len(p.OtherFiles)+len(p.EmbedFiles)+len(p.XTestEmbedFiles)+len(p.SysoFiles))
	appendFiles := func(list []string) {
		for _, f := range list {
			if f == "" || p.Dir == "" {
				continue
			}
			files = append(files, filepath.Join(p.Dir, f))
		}
	}
	appendFiles(p.GoFiles)
	appendFiles(p.CgoFiles)
	appendFiles(p.CFiles)
	appendFiles(p.CXXFiles)
	appendFiles(p.MFiles)
	appendFiles(p.HFiles)
	appendFiles(p.FFiles)
	appendFiles(p.SFiles)
	appendFiles(p.SwigFiles)
	appendFiles(p.SwigCXXFiles)
	appendFiles(p.TestGoFiles)
	appendFiles(p.XTestGoFiles)
	appendFiles(p.OtherFiles)
	appendFiles(p.EmbedFiles)
	appendFiles(p.XTestEmbedFiles)
	appendFiles(p.SysoFiles)
	return files
}

func extraDependencyModTime(tags []string) time.Time {
	var latest time.Time
	for _, path := range extraDependencyPaths(tags) {
		fi, err := os.Stat(path)
		if err != nil {
			continue
		}
		if fi.ModTime().After(latest) {
			latest = fi.ModTime()
		}
	}
	return latest
}

func extraDependencyPaths(tags []string) []string {
	var paths []string
	if containsTag(tags, "llama") {
		paths = append(paths, llamaStaticLibs()...)
		paths = append(paths, filepath.Join("local_env", "llama_env.sh"))
	}
	if containsTag(tags, "onnx") {
		paths = append(paths, filepath.Join("local_env", "onnx_env.sh"))
	}
	return paths
}

func containsTag(tags []string, target string) bool {
	for _, tag := range tags {
		if tag == target {
			return true
		}
	}
	return false
}

func llamaStaticLibs() []string {
	arch := runtime.GOARCH
	switch arch {
	case "x86_64":
		arch = "amd64"
	case "aarch64":
		arch = "arm64"
	}
	base := filepath.Join("third_party", "llama.cpp", "build", arch)
	return []string{
		filepath.Join(base, "libllama.a"),
		filepath.Join(base, "libggml.a"),
		filepath.Join(base, "libggml-base.a"),
		filepath.Join(base, "libggml-cpu.a"),
	}
}

func waitForPort(addr string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		conn, err := net.DialTimeout("tcp", addr, time.Second)
		if err == nil {
			conn.Close()
			return nil
		}
		if time.Now().After(deadline) {
			return err
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func waitForRedis(cmd *exec.Cmd, host string, port int, timeout time.Duration) error {
	rdb := redis.NewClient(&redis.Options{
		Addr:        fmt.Sprintf("%s:%d", host, port),
		Password:    os.Getenv("REDIS_PASSWORD"),
		PoolSize:    config.RedisPoolSize(),
		PoolTimeout: config.RedisPoolTimeout(),
	})
	defer rdb.Close()
	deadline := time.Now().Add(timeout)
	for {
		if cmd != nil && !processAlive(cmd) {
			return errors.New("redis-server terminated unexpectedly")
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		err := rdb.Ping(ctx).Err()
		cancel()
		if err == nil {
			logging.Logger.Sugar().Info("[dev-up] Redis ready")
			_ = os.MkdirAll("redis_data", 0o755)
			return nil
		}
		if time.Now().After(deadline) {
			if cmd != nil && processAlive(cmd) {
				_ = cmd.Process.Kill()
			}
			return fmt.Errorf("redis not reachable on %s:%d", host, port)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func runDevUp(debug bool, prestartedStub *proc, prestartedPort int) {
	testMode := config.DevUpTest()
	if st, err := readDevUpState(); err == nil {
		entries := activeStateEntries(st)
		autoClean := os.Getenv("FLUXIBRI_AUTO_CLEAN") == "1" || !isTTY()
		if len(entries) > 0 {
			fmt.Println("⚠️  Found a previous Dev Up run:")
			for _, entry := range entries {
				fmt.Println("   " + entry)
			}
			proceed := autoClean
			if autoClean {
				fmt.Println("Attempting to stop the previous run automatically …")
			} else {
				proceed = askYes("Stop the previous run now? [Y/n] ")
			}
			if proceed {
				if err := stopDevUpState(st, os.Stdout); err != nil {
					fmt.Printf("⚠️  cleanup failed: %v\n", err)
					fmt.Printf("State kept at %s\n", statePath())
					os.Exit(1)
				}
				removeDevUpState()
				fmt.Println("Previous Dev Up run stopped. Continuing …")
			} else {
				fmt.Println("Aborting. Run 'fluxibri dev-down' to stop the existing stack.")
				os.Exit(1)
			}
		} else {
			removeDevUpState()
		}
	}
	// Load env and export CGO flags early so child builds can link llama
	if err := config.LoadAll(); err != nil {
		logging.Logger.Sugar().Warnf("load env: %v", err)
	}
	if strings.TrimSpace(os.Getenv("WARP_PATH")) == "" {
		if path := config.WarpMetadataPath(); path != "" {
			_ = os.Setenv("WARP_PATH", path)
		}
	}
	if err := config.WriteLocalEnv(); err != nil {
		logging.Logger.Sugar().Warnf("write llama env: %v", err)
	}
	// Ensure PKG_CONFIG_PATH contains the local llama.pc path
	arch := runtime.GOARCH
	switch arch {
	case "x86_64":
		arch = "amd64"
	case "aarch64":
		arch = "arm64"
	}
	pcDir := filepath.Join("third_party", "llama.cpp", "build", arch, "install", "lib", "pkgconfig")
	if fi, err := os.Stat(pcDir); err == nil && fi.IsDir() {
		if absPC, err := filepath.Abs(pcDir); err == nil {
			cur := os.Getenv("PKG_CONFIG_PATH")
			if cur == "" {
				_ = os.Setenv("PKG_CONFIG_PATH", absPC)
			} else if !strings.Contains(cur, absPC) {
				_ = os.Setenv("PKG_CONFIG_PATH", absPC+":"+cur)
			}
		}
	}
	config.ApplyCGOEnv()
	// Default to energy‑saving mode unless explicitly set
	if os.Getenv("ENERGY_MODE") == "" {
		_ = os.Setenv("ENERGY_MODE", "eco")
	}
	if testMode == "init" {
		return
	}
	// simple step recorder
	type step struct {
		name string
		dur  time.Duration
	}
	steps := make([]step, 0, 6)
	prev := time.Now()

	// set the Prometheus port
	promPort := config.PrometheusPortInt()
	if !portutil.IsFree(promPort) {
		promPort = portutil.FindFree()
	}
	viper.Set("PROM_PORT", promPort)
	os.Setenv("PROM_PORT", strconv.Itoa(promPort))
	logging.Logger.Sugar().Infof("[dev-up] Prometheus exporter on port %d", promPort)
	logBootBar("metrics configured", 1, 6)
	steps = append(steps, step{"metrics configured", time.Since(prev)})
	prev = time.Now()
	orchProm := portutil.FindFree()
	retrProm := portutil.FindFree()
	workerProm := portutil.FindFree()
	logging.Logger.Sugar().Infof("[dev-up] orchestrator metrics on port %d", orchProm)
	logging.Logger.Sugar().Infof("[dev-up] retriever metrics on port %d", retrProm)
	logging.Logger.Sugar().Infof("[dev-up] worker metrics on port %d", workerProm)

	orchPort := config.OrchestratorPortInt()
	if !portutil.IsFree(orchPort) {
		orchPort = portutil.FindFree()
	}
	viper.Set("ORCHESTRATOR_GRPC_PORT", orchPort)
	os.Setenv("ORCHESTRATOR_GRPC_PORT", strconv.Itoa(orchPort))
	logging.Logger.Sugar().Infof("[dev-up] orchestrator gRPC on port %d", orchPort)

	retrPort := config.RetrieverPortInt()
	if !portutil.IsFree(retrPort) {
		retrPort = portutil.FindFree()
	}
	viper.Set("RETRIEVER_PORT", retrPort)
	os.Setenv("RETRIEVER_PORT", strconv.Itoa(retrPort))
	os.Setenv("RETRIEVER_ADDR", fmt.Sprintf("localhost:%d", retrPort))
	logging.Logger.Sugar().Infof("[dev-up] retriever on port %d", retrPort)
	logBootBar("service ports assigned", 2, 6)
	steps = append(steps, step{"service ports assigned", time.Since(prev)})
	prev = time.Now()

	// Ensure that Go is available
	goBin, err := exec.LookPath(config.GoBinary())
	if err != nil {
		logging.Logger.Sugar().Fatalf("[dev-up] %s not found in PATH; install Go or adjust your PATH", config.GoBinary())
	}
	logging.Logger.Sugar().Infof("[dev-up] using go binary at %s", goBin)

	var redisProc *proc
	redisWasContainer := false
	redisContainerName := config.RedisContainerName()
	skipRedis := config.RedisSkipStart()
	host := config.RedisHost()
	rport := config.RedisPort()
	useFreePort := config.RedisAutoPort()
	forceFree := config.RedisForceFree()
	if !skipRedis && !portutil.IsFree(rport) {
		if useFreePort {
			old := rport
			rport = portutil.FindFree()
			viper.Set("REDIS_PORT", rport)
			os.Setenv("REDIS_PORT", strconv.Itoa(rport))
			persistLocalEnv(map[string]string{"REDIS_PORT": strconv.Itoa(rport)})
			logging.Logger.Sugar().Infof("[dev-up] redis port %d busy, using %d", old, rport)
		} else if forceFree {
			logging.Logger.Sugar().Infof("[dev-up] freeing busy redis port %d", rport)
			if err := freePort(rport); err != nil {
				logging.Logger.Sugar().Errorf("[dev-up] unable to free redis port %d: %v", rport, err)
				skipRedis = true
			}
		} else {
			logging.Logger.Sugar().Infof("[dev-up] port %d already in use; assuming external Redis", rport)
			skipRedis = true
		}
	}
	if skipRedis {
		logging.Logger.Sugar().Infof("[dev-up] skipping redis-server startup; waiting for %s:%d", host, rport)
		if err := waitForRedis(nil, host, rport, 60*time.Second); err != nil {
			logging.Logger.Sugar().Fatalf("[dev-up] Redis not reachable after extended timeout: %v", err)
		}
		steps = append(steps, step{"redis ready", time.Since(prev)})
		prev = time.Now()
	} else {
		redisBin := config.RedisServerBin()
		useDocker := redisBin == ""
		if !useDocker {
			if _, err := os.Stat(redisBin); err != nil {
				useDocker = true
			}
		}
		if useDocker {
			// Ensure Redis image is present before running container
			logging.Logger.Sugar().Info("[dev-up] pulling redis image redis/redis-stack-server:latest")
			pullCmd := execCommand("docker", "pull", "redis/redis-stack-server:latest")
			pullCmd.Stdout = os.Stdout
			pullCmd.Stderr = os.Stderr
			if err := pullCmd.Run(); err != nil {
				logging.Logger.Sugar().Fatalf("[dev-up] unable to pull redis image: %v", err)
			}
			logging.Logger.Sugar().Infof("[dev-up] starting %s container", redisContainerName)
			if err := os.MkdirAll("redis_data", 0o755); err != nil {
				logging.Logger.Sugar().Fatalf("unable to create redis_data: %v", err)
			}
			redisProc, err = startRedisContainer(rport)
			if err != nil {
				logging.Logger.Sugar().Fatal(err)
			}
			redisWasContainer = true
			// Wait for Redis, ignoring docker run process exit (extended timeout)
			if err := waitForRedis(nil, host, rport, 60*time.Second); err != nil {
				logging.Logger.Sugar().Fatalf("[dev-up] Redis not reachable after timeout: %v", err)
			}
			steps = append(steps, step{"redis ready", time.Since(prev)})
			prev = time.Now()
		} else {
			conf := config.RedisConf()
			if conf != "" {
				// Rewrite config 'dir' to the local data directory to avoid '/data'
				// from container-oriented configs.
				dataDir, _ := filepath.Abs(filepath.Join(".", "redis_data"))
				if rc, err := ensureLocalRedisConf(conf, dataDir); err == nil {
					logging.Logger.Sugar().Infof("[dev-up] using redis config %s (sanitized for %s)", rc, dataDir)
					conf = rc
				} else {
					logging.Logger.Sugar().Infof("[dev-up] using redis config %s", conf)
				}
			}
			redisArgs, err := buildRedisArgs(redisBin, conf, rport)
			if err != nil {
				logging.Logger.Sugar().Fatal(err)
			}
			if err := os.MkdirAll("redis_data", 0o755); err != nil {
				logging.Logger.Sugar().Fatalf("unable to create redis_data: %v", err)
			}
			redisProc, err = startProcess(execCommand(redisArgs[0], redisArgs[1:]...))
			if err != nil {
				logging.Logger.Sugar().Fatal(err)
			}
			// Wait for Redis server startup (extended timeout)
			if err := waitForRedis(redisProc.cmd, host, rport, 60*time.Second); err != nil {
				logging.Logger.Sugar().Fatalf("[dev-up] Redis not reachable after timeout: %v", err)
			}
			steps = append(steps, step{"redis ready", time.Since(prev)})
			prev = time.Now()
		}
	}
	// Set REDIS_URL for workers and other services. Include password when present
	// so downstream processes inherit the correct credentials even without
	// re-reading .env.
	redisURL := &urlpkg.URL{Scheme: "redis", Host: fmt.Sprintf("%s:%d", host, rport)}
	if pw := strings.TrimSpace(os.Getenv("REDIS_PASSWORD")); pw != "" {
		redisURL.User = urlpkg.UserPassword("", pw)
	}
	redisURLStr := redisURL.String()
	viper.Set("REDIS_URL", redisURLStr)
	if err := os.Setenv("REDIS_URL", redisURLStr); err != nil {
		logging.Logger.Sugar().Warnf("Failed to set REDIS_URL env var: %v", err)
	}
	if strings.TrimSpace(os.Getenv("NODE_REGISTRY_BACKEND")) == "" {
		viper.Set("NODE_REGISTRY_BACKEND", "redis")
		if err := os.Setenv("NODE_REGISTRY_BACKEND", "redis"); err != nil {
			logging.Logger.Sugar().Warnf("Failed to set NODE_REGISTRY_BACKEND env var: %v", err)
		}
	}
	if testMode == "ports" {
		logging.Logger.Sugar().Info("[dev-up] test mode 'ports' detected; skipping service startup")
		return
	}
	// CTX_STORE currently supports "memvid" or "redissearch".
	// Planned hybrid and parallel modes will also depend on RediSearch.
	store := config.CTXStore()
	if store == "redissearch" {
		rdb := redis.NewClient(&redis.Options{
			Addr:        fmt.Sprintf("%s:%d", host, rport),
			Password:    os.Getenv("REDIS_PASSWORD"),
			PoolSize:    config.RedisPoolSize(),
			PoolTimeout: config.RedisPoolTimeout(),
		})
		if err := redisutil.EnsureIndex(context.Background(), rdb, "emb_idx"); err != nil {
			logging.Logger.Sugar().Errorf("[dev-up] ensure RediSearch index: %v", err)
		}
	} else {
		logging.Logger.Sugar().Infof("[dev-up] skip RediSearch check for CTX_STORE=%s", store)
	}

	// Ensure required models from .env exist before starting services
	ensureModel := func(envKey string) bool {
		p := strings.TrimSpace(os.ExpandEnv(viper.GetString(envKey)))
		if p == "" {
			return true
		}
		if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
			return true
		}
		logging.Logger.Sugar().Infof("[dev-up] %s missing: %s", envKey, p)
		return false
	}
	haveSmall := ensureModel("SMALL_MODEL_PATH")
	haveMicro := ensureModel("MICRO_MODEL_PATH")
	haveBig := ensureModel("BIG_MODEL_PATH")
	needModels := !haveSmall || !haveMicro || !haveBig
	if needModels {
		logging.Logger.Sugar().Info("[dev-up] fetching models defined in .env …")
		c := execCommand(os.Args[0], "model", "env", "--download")
		c.Stdout = os.Stdout
		c.Stderr = os.Stderr
		c.Stdin = os.Stdin
		if err := c.Run(); err != nil {
			logging.Logger.Sugar().Warnf("[dev-up] model fetch failed: %v", err)
		} else {
			// Reload env so paths from model env are visible
			_ = config.LoadAll()
		}
	}

	// helper to start Go processes with debug enabled
	startSvc := func(subCmd string, extraEnv map[string]string, args ...string) (*proc, error) {
		return buildOrRunBinary(subCmd, extraEnv, debug, args...)
	}

	phiStubProc := prestartedStub
	phiStubPort := prestartedPort
	if phiStubProc == nil {
		var err error
		phiStubProc, phiStubPort, err = maybeStartPhiMiniStub(debug)
		if err != nil {
			logging.Logger.Sugar().Warnf("[dev-up] phi-mini stub start failed: %v", err)
		}
	}

	llamaLib := filepath.Join("third_party", "llama.cpp", "build", runtime.GOARCH, "libllama.a")
	if _, err := os.Stat(llamaLib); err != nil {
		logging.Logger.Sugar().Fatalf("[dev-up] %s missing; run scripts/setup_llama_cpp.sh --force", llamaLib)
	}

	retrProc, err := startSvc("./cmd/retriever", map[string]string{"PROM_PORT": strconv.Itoa(retrProm)})
	if err != nil {
		logging.Logger.Sugar().Fatal(err)
	}
	if err := waitForPort(fmt.Sprintf("localhost:%d", retrPort), 90*time.Second); err != nil {
		stopProcess(retrProc)
		logging.Logger.Sugar().Fatal(err)
	}
	steps = append(steps, step{"retriever ready", time.Since(prev)})
	prev = time.Now()
	// TLS wiring for orchestrator (reads env and forwards flags when present)
	orchEnv := map[string]string{"PROM_PORT": strconv.Itoa(orchProm)}
	orchArgs := []string{}
	if cert := strings.TrimSpace(os.Getenv("GRPC_CERT_FILE")); cert != "" {
		if key := strings.TrimSpace(os.Getenv("GRPC_KEY_FILE")); key != "" {
			orchArgs = append(orchArgs, "--tls-cert", cert, "--tls-key", key)
		}
	}
	// Optional client CA enables mTLS for incoming clients
	if ca := strings.TrimSpace(os.Getenv("GRPC_CLIENT_CA")); ca != "" {
		// Only enable mTLS when an explicit client CA is provided. Do not
		// overload GRPC_CA_FILE here — that variable is reserved for clients
		// to verify the server.
		orchArgs = append(orchArgs, "--client-ca", ca)
	}
	orchProc, err := startSvc("./cmd/orchestrator", orchEnv, orchArgs...)
	if err != nil {
		stopProcess(retrProc)
		logging.Logger.Sugar().Fatal(err)
	}
	if err := waitForPort(fmt.Sprintf("localhost:%d", orchPort), 90*time.Second); err != nil {
		stopProcess(orchProc)
		stopProcess(retrProc)
		logging.Logger.Sugar().Fatal(err)
	}
	steps = append(steps, step{"orchestrator ready", time.Since(prev)})
	prev = time.Now()
	// Worker TLS: prefer secure defaults when certs are configured; fall back to --insecure when requested
	workerArgs := []string{}
	if os.Getenv("WORKER_INSECURE") == "1" {
		workerArgs = append(workerArgs, "--insecure")
	} else {
		// CA for server verification
		if ca := strings.TrimSpace(os.Getenv("GRPC_CA_FILE")); ca != "" {
			workerArgs = append(workerArgs, "--ca-cert", ca)
		} else if ca := strings.TrimSpace(os.Getenv("CA_CERT")); ca != "" { // legacy var
			workerArgs = append(workerArgs, "--ca-cert", ca)
		}
		// Client cert enables mTLS when provided
		wCert := strings.TrimSpace(os.Getenv("TLS_CERT"))
		wKey := strings.TrimSpace(os.Getenv("TLS_KEY"))
		if wCert == "" && wKey == "" {
			// fallback to GRPC_* for client cert if user reuses same pair
			wCert = strings.TrimSpace(os.Getenv("GRPC_CERT_FILE"))
			wKey = strings.TrimSpace(os.Getenv("GRPC_KEY_FILE"))
		}
		if wCert != "" && wKey != "" {
			workerArgs = append(workerArgs, "--tls-cert", wCert, "--tls-key", wKey)
		}
	}
	workerProc, err := startSvc("./cmd/worker_small", map[string]string{"PROM_PORT": strconv.Itoa(workerProm)}, workerArgs...)
	if err != nil {
		stopProcess(orchProc)
		stopProcess(retrProc)
		logging.Logger.Sugar().Fatal(err)
	}

	// Persist runtime state for later graceful shutdown
	// Optionally start the standalone API bridge
	var apiProc *proc
	apiPortStr := strings.TrimSpace(os.Getenv("API_PORT"))
	if apiPortStr == "" {
		apiPortStr = "8100"
	}
	apiPort, _ := strconv.Atoi(apiPortStr)
	if p, err := startSvc("./cmd/api_server", nil); err != nil {
		logging.Logger.Sugar().Warnf("[dev-up] api_server start failed: %v", err)
	} else {
		apiProc = p
		if err := waitForPort(fmt.Sprintf("localhost:%s", apiPortStr), 10*time.Second); err != nil {
			logging.Logger.Sugar().Warnf("[dev-up] api_server not reachable on %s: %v", apiPortStr, err)
		} else {
			logging.Logger.Sugar().Infof("[dev-up] api_server on port %d", apiPort)
		}
	}

	// Optionally start voice_service for gRPC/WebRTC when enabled or configured
	var voiceProc *proc
	voiceEnabled := strings.EqualFold(strings.TrimSpace(os.Getenv("VOICE_WEBRTC_ENABLED")), "1") || strings.EqualFold(strings.TrimSpace(os.Getenv("VOICE_WEBRTC_ENABLED")), "true") || os.Getenv("VOICE_SERVICE_ADDR") != "" || os.Getenv("VOICE_SIGNAL_ADDR") != ""
	voicePort := 59052
	if v := strings.TrimSpace(os.Getenv("VOICE_SERVICE_ADDR")); v != "" {
		if hp := strings.TrimSpace(v); strings.Contains(hp, ":") {
			if pstr := hp[strings.LastIndex(hp, ":")+1:]; pstr != "" {
				if vp, err := strconv.Atoi(pstr); err == nil {
					voicePort = vp
				}
			}
		}
	} else if v := strings.TrimSpace(os.Getenv("VOICE_SERVICE_PORT")); v != "" {
		if vp, err := strconv.Atoi(v); err == nil {
			voicePort = vp
		}
	}
	if voiceEnabled {
		if p, err := startSvc("./cmd/voice_service", nil); err != nil {
			logging.Logger.Sugar().Warnf("[dev-up] voice_service start failed: %v", err)
		} else {
			voiceProc = p
			if err := waitForPort(fmt.Sprintf("localhost:%d", voicePort), 60*time.Second); err != nil {
				logging.Logger.Sugar().Warnf("[dev-up] voice_service not reachable on %d: %v", voicePort, err)
			} else {
				logging.Logger.Sugar().Infof("[dev-up] voice_service on port %d", voicePort)
			}
		}
	}

	// Optional: start local web research endpoint (Go-based) to avoid rate limits
	if envBool("WEB_RESEARCH_LOCAL", true) {
		searchPort := getIntEnv("SEARCH_ENDPOINT_PORT", 8077)
		if !portutil.IsFree(searchPort) {
			searchPort = portutil.FindFree()
		}
		os.Setenv("SEARCH_ENDPOINT_PORT", strconv.Itoa(searchPort))
		if sp, err := startSvc("./cmd/search_endpoint", nil); err != nil {
			logging.Logger.Sugar().Warnf("[dev-up] search_endpoint start failed: %v", err)
		} else {
			_ = sp
			if err := waitForPort(fmt.Sprintf("localhost:%d", searchPort), 10*time.Second); err != nil {
				logging.Logger.Sugar().Warnf("[dev-up] search_endpoint not reachable on %d: %v", searchPort, err)
			} else {
				logging.Logger.Sugar().Infof("[dev-up] search_endpoint on port %d", searchPort)
				// Export local endpoint so the startup test prefers it
				os.Setenv("SEARXNG_ENDPOINT", fmt.Sprintf("http://127.0.0.1:%d/search", searchPort))
			}
		}
	}

	st := devUpState{
		StartedAt:  time.Now(),
		EnergyMode: os.Getenv("ENERGY_MODE"),
		PIDs: map[string]int{
			"retriever":    retrProc.cmd.Process.Pid,
			"orchestrator": orchProc.cmd.Process.Pid,
			"worker_small": workerProc.cmd.Process.Pid,
			"api_server": func() int {
				if apiProc != nil {
					return apiProc.cmd.Process.Pid
				}
				return 0
			}(),
			"voice_service": func() int {
				if voiceProc != nil {
					return voiceProc.cmd.Process.Pid
				}
				return 0
			}(),
			"phi_stub": func() int {
				if phiStubProc != nil {
					return phiStubProc.cmd.Process.Pid
				}
				return 0
			}(),
		},
		Ports: map[string]int{
			"prometheus":        promPort,
			"orchestrator":      orchPort,
			"retriever":         retrPort,
			"retriever_prom":    retrProm,
			"orchestrator_prom": orchProm,
			"worker_prom":       workerProm,
			"redis":             rport,
			"api":               apiPort,
			"voice":             voicePort,
			"phi_stub":          phiStubPort,
		},
	}
	st.RedisContainerName = redisContainerName
	st.RedisContainerStarted = redisWasContainer
	writeDevUpState(st)
	steps = append(steps, step{"worker started", time.Since(prev)})

	procs := []*proc{orchProc, retrProc, workerProc}
	if apiProc != nil {
		procs = append(procs, apiProc)
	}
	if voiceProc != nil {
		procs = append(procs, voiceProc)
	}
	if phiStubProc != nil {
		procs = append(procs, phiStubProc)
	}
	if redisProc != nil {
		procs = append([]*proc{redisProc}, procs...)
	}
	// Summary output
	total := time.Duration(0)
	fmt.Println("\nDev Up summary:")
	for i, s := range steps {
		total += s.dur
		fmt.Printf("  [%d/%d] %s — %0.1fs\n", i+1, len(steps), s.name, s.dur.Seconds())
	}
	fmt.Printf("  total — %0.1fs\n\n", total.Seconds())
	logging.Logger.Info("[dev-up] running. Press Ctrl‑C to stop.")
	// Run a self-check once to show green status after boot
	if err := runSelfCheck(); err != nil {
		logging.Logger.Sugar().Warnf("[dev-up] self-check failed: %v", err)
	} else {
		logging.Logger.Sugar().Info("[dev-up] self-check OK: Redis, Retriever, Orchestrator reachable")
	}

	// Test web research capability with a sample query
	if err := testWebResearchCapability(); err != nil {
		logging.Logger.Sugar().Warnf("[dev-up] web research test failed: %v", err)
	} else {
		logging.Logger.Sugar().Info("[dev-up] web research capability verified")
	}
	sig := make(chan os.Signal, 1)
	// Catch both Ctrl-C and SIGTERM so all child processes shut down
	// cleanly even when fluxibri is terminated via `kill` or system
	// shutdown.
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	if testMode != "" {
		for _, p := range procs {
			stopProcess(p)
		}
		return
	}
	<-sig
	cleanupFailed := false
	for _, p := range procs {
		stopProcess(p)
		if p != nil && p.cmd != nil && pidAlive(p.cmd.Process.Pid) {
			cleanupFailed = true
		}
	}
	if redisWasContainer {
		fmt.Printf("Stopping redis container '%s' … ", redisContainerName)
		if err := removeDockerContainer(redisContainerName); err != nil {
			fmt.Printf("failed (%v)\n", err)
			cleanupFailed = true
		} else {
			fmt.Println("removed")
		}
	}
	if cleanupFailed {
		fmt.Printf("State kept at %s for manual cleanup.\n", statePath())
		return
	}
	if remaining := activeStateEntries(st); len(remaining) > 0 {
		fmt.Println("⚠️  Some services still detected after shutdown:")
		for _, entry := range remaining {
			fmt.Println("   " + entry)
		}
		fmt.Printf("State kept at %s for manual cleanup.\n", statePath())
		return
	}
	removeDevUpState()
}

// runSelfCheck verifies Redis, Retriever health and Orchestrator ping.
func runSelfCheck() error {
	start := time.Now()
	var redOK, retrOK, orchOK bool
	fmt.Println("▶ Self-Check: Step 1/3 — Redis PING")
	rdb := redis.NewClient(&redis.Options{Addr: config.RedisAddr(), Password: os.Getenv("REDIS_PASSWORD"), PoolSize: config.RedisPoolSize(), PoolTimeout: config.RedisPoolTimeout()})
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := rdb.Ping(ctx).Err(); err != nil {
		return fmt.Errorf("✖ redis ping: %w", err)
	}
	redOK = true
	fmt.Println("✔ Redis reachable")
	// Optional RediSearch module detection (explicit for bare-metal)
	if os.Getenv("REDIS_SERVER_BIN") != "" {
		if _, err := rdb.Do(context.Background(), "FT._LIST").Result(); err != nil {
			if strings.Contains(strings.ToLower(err.Error()), "unknown") || strings.Contains(strings.ToLower(err.Error()), "module") {
				fmt.Println("⚠️  RediSearch module not loaded — vector/FT operations may fail. Use redis-stack-server or load the module.")
			}
		}
	}

	fmt.Println("▶ Self-Check: Step 2/3 — Retriever health")
	retrAddr := resolveRetrieverAddrInteractive()
	fmt.Println("• Using retriever address:", retrAddr)
	rc, err := grpc.NewClient(retrAddr, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithKeepaliveParams(keepalive.ClientParameters{Time: config.GRPCKeepaliveTime(), Timeout: config.GRPCKeepaliveTimeout()}))
	if err != nil {
		return fmt.Errorf("✖ retriever dial: %w", err)
	}
	defer func() {
		_ = rc.Close()
	}()
	h := healthpb.NewHealthClient(rc)
	hc, cancelH := context.WithTimeout(context.Background(), 5*time.Second)
	resp, err := h.Check(hc, &healthpb.HealthCheckRequest{})
	cancelH()
	if err != nil || resp.GetStatus() != healthpb.HealthCheckResponse_SERVING {
		return fmt.Errorf("✖ retriever health at %s: %v (status=%v). Try: EXPOSE_RETRIEVER=1 fluxibri up -v or set RETRIEVER_ADDR",
			retrAddr, err, resp.GetStatus())
	}
	retrOK = true
	fmt.Println("✔ Retriever healthy")

	fmt.Println("▶ Self-Check: Step 3/3 — Orchestrator ping")
	orchAddr := os.Getenv("ORCHESTRATOR_ADDR")
	if orchAddr == "" {
		if port, found := detectOrchestratorPortFromCompose(); found && port > 0 {
			orchAddr = fmt.Sprintf("localhost:%d", port)
		} else {
			host := viper.GetString("ORCHESTRATOR_HOST")
			if host == "" {
				host = "localhost"
			}
			orchAddr = fmt.Sprintf("%s:%d", host, config.OrchestratorPortInt())
		}
	}
	fmt.Println("• Using orchestrator address:", orchAddr)
	oc, err := dialOrchestrator(orchAddr)
	if err != nil {
		return fmt.Errorf("✖ orchestrator dial: %w", err)
	}
	defer func() {
		_ = oc.Close()
	}()
	cl := pb.NewLLMServiceClient(oc)
	pc, cancelP := context.WithTimeout(context.Background(), 5*time.Second)
	_, err = cl.Ping(pc, &pb.PingRequest{})
	cancelP()
	if err != nil {
		return fmt.Errorf("✖ orchestrator ping at %s: %v. If the stack isn't running, start it with 'fluxibri devstack' or Quick Up. Otherwise set ORCHESTRATOR_ADDR to host:port", orchAddr, err)
	}
	orchOK = true
	fmt.Println("✔ Orchestrator reachable")

	// Summary footer
	elapsed := time.Since(start)
	fmt.Println("\nSummary:")
	fmt.Printf("  Redis @ %s: %s\n", config.RedisAddr(), ternary(redOK, "OK", "FAIL"))
	fmt.Printf("  Retriever @ %s: %s\n", retrAddr, ternary(retrOK, "OK", "FAIL"))
	fmt.Printf("  Orchestrator @ %s: %s\n", orchAddr, ternary(orchOK, "OK", "FAIL"))
	fmt.Printf("  Time-to-first-log: ~%d ms\n", elapsed.Milliseconds())
	fmt.Println("Self‑check complete.")
	return nil
}

func ternary(ok bool, a, b string) string {
	if ok {
		return a
	}
	return b
}

func applyEnergyMode(mode string) {
	if mode == "" {
		mode = "eco"
	}
	_ = os.Setenv("ENERGY_MODE", mode)
	persistLocalEnv(map[string]string{"ENERGY_MODE": mode})
}

func persistLocalEnv(updates map[string]string) {
	if len(updates) == 0 {
		return
	}
	vars, err := godotenv.Read(".env.local")
	if err != nil {
		if os.IsNotExist(err) {
			vars = make(map[string]string, len(updates))
		} else {
			logging.Logger.Sugar().Warnf("env persist read failed: %v", err)
			return
		}
	}
	changed := false
	for k, v := range updates {
		if strings.TrimSpace(v) == "" {
			continue
		}
		if current, ok := vars[k]; ok && current == v {
			continue
		}
		vars[k] = v
		changed = true
	}
	if !changed {
		return
	}
	if err := godotenv.Write(vars, ".env.local"); err != nil {
		logging.Logger.Sugar().Warnf("env persist write failed: %v", err)
	}
}

func ensureAskDefaults() {
	updates := map[string]string{}
	if strings.TrimSpace(os.Getenv("SYSTEM_PROMPT")) == "" {
		os.Setenv("SYSTEM_PROMPT", fluxSystemPrompt)
		viper.Set("SYSTEM_PROMPT", fluxSystemPrompt)
		updates["SYSTEM_PROMPT"] = fluxSystemPrompt
	}
	if strings.TrimSpace(os.Getenv("PROMPT_PREPROCESSOR")) == "" && strings.TrimSpace(os.Getenv("PROMPT_PREPROCESSOR_ENABLED")) == "" {
		os.Setenv("PROMPT_PREPROCESSOR", "1")
		viper.Set("PROMPT_PREPROCESSOR", "1")
		updates["PROMPT_PREPROCESSOR"] = "1"
	}
	if len(updates) > 0 {
		persistLocalEnv(updates)
	}
}

// runQuickUp performs the legacy 'up' steps headlessly:
// strict check -> auto-install if needed -> start stack with pre-built images (docker).
func runQuickUp(upVerbose bool, role, controller string, platforms string) error {
	platforms = normalizeStackPlatforms(platforms)
	if err := runCheck(true, upVerbose); err != nil {
		if ierr := runInstall(true, upVerbose); ierr != nil {
			return fmt.Errorf("install failed: %w (check: %v)", ierr, err)
		}
		if err2 := runCheck(true, upVerbose); err2 != nil {
			return err2
		}
	}
	// Doctor: bootstrap builder, submodules, registry (best-effort fixes)
	if upVerbose {
		fmt.Println("[up] Step 1: Running doctor with auto-fix …")
	}
	_ = runDoctor(true, upVerbose)
	if upVerbose {
		fmt.Println("[up] Step 2: Prerequisites OK (tools, env)")
	}
	if os.Getenv("FLUXIBRI_NONINTERACTIVE") == "" {
		if !askYes("Start Docker stack now? [Y/n] ") {
			return nil
		}
	}
	if err := ensureStackImages(upVerbose, role, controller, platforms); err != nil {
		return err
	}
	if upVerbose {
		fmt.Printf("[up] Step 3: Starting stack with existing images (role=%s) …\n", role)
	}
	// Model ensure + compose is performed inside runInstallStack.
	if err := runInstallStack("docker", false, false, true, false, upVerbose, role, controller, platforms); err != nil {
		return err
	}
	if upVerbose {
		fmt.Println("[up] Step 4: Basic smoke tests (RAG seed + API)")
	}
	// Run post-start smoke tests handled inside runInstallStack as well.
	return nil
}

// runAPIServer starts the OpenAI-compatible bridge and waits for termination.
func runAPIServer() error {
	p, err := startGoProcess("./cmd/api_server", nil, false)
	if err != nil {
		return err
	}
	port := os.Getenv("API_PORT")
	if port == "" {
		port = "8100"
	}
	if err := waitForPort("localhost:"+port, 10*time.Second); err != nil {
		stopProcess(p)
		return err
	}
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	<-sig
	stopProcess(p)
	return nil
}

func askYes(prompt string) bool {
	fmt.Fprint(os.Stderr, prompt)
	r := bufio.NewReader(os.Stdin)
	ans, _ := r.ReadString('\n')
	ans = strings.ToLower(strings.TrimSpace(ans))
	return ans == "y" || ans == "yes"
}

// startAskHUD subscribes to status-announce:<clientID>, extracts the job_id,
// then subscribes to status:<job_id> and renders a compact HUD until ctx is
// canceled or the job completes. Returns a stop function that waits for exit.
type hudAnnounce struct {
	JobID string
	Node  string
	Queue string
}

type streamOutcome struct {
	text string
	err  error
}

func startAskHUD(ctx context.Context, clientID string) (func(), <-chan hudAnnounce) {
	metaCh := make(chan hudAnnounce, 1)
	if strings.TrimSpace(clientID) == "" {
		close(metaCh)
		return func() {}, metaCh
	}
	if err := config.LoadAll(); err != nil {
		close(metaCh)
		return func() {}, metaCh
	}
	rdb := redis.NewClient(&redis.Options{
		Addr:        config.RedisAddr(),
		Password:    os.Getenv("REDIS_PASSWORD"),
		PoolSize:    config.RedisPoolSize(),
		PoolTimeout: config.RedisPoolTimeout(),
	})
	pingCtx, cancelPing := context.WithTimeout(ctx, 750*time.Millisecond)
	if err := rdb.Ping(pingCtx).Err(); err != nil {
		cancelPing()
		fmt.Fprintf(os.Stderr, "[ask] HUD disabled — Redis %s unreachable (%v). Ensure REDIS_PORT in .env.local matches your running stack.\n", config.RedisAddr(), err)
		_ = rdb.Close()
		close(metaCh)
		return func() {}, metaCh
	}
	cancelPing()
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer rdb.Close()
		defer close(metaCh)
		annCh := rdb.Subscribe(ctx, "status-announce:"+clientID)
		// wait for subscription
		if _, err := annCh.Receive(ctx); err != nil {
			fmt.Fprintf(os.Stderr, "[ask] HUD subscription failed: %v\n", err)
			return
		}
		var jobID string
		var targetNode, targetQueue string
		for msg := range annCh.Channel() {
			payload := strings.TrimSpace(msg.Payload)
			if payload == "" {
				continue
			}
			var m map[string]any
			if json.Unmarshal([]byte(payload), &m) != nil {
				continue
			}
			if id, ok := m["job_id"].(string); ok && strings.TrimSpace(id) != "" {
				jobID = strings.TrimSpace(id)
			}
			if node, ok := m["node"].(string); ok {
				targetNode = strings.TrimSpace(node)
			}
			if q, ok := m["queue"].(string); ok {
				targetQueue = strings.TrimSpace(q)
			}
			if jobID != "" {
				break
			}
		}
		if jobID == "" || ctx.Err() != nil {
			return
		}
		select {
		case metaCh <- hudAnnounce{JobID: jobID, Node: targetNode, Queue: targetQueue}:
		default:
			return
		}
		notice := "[ask] job:" + jobID
		if targetNode != "" {
			notice += " node:" + targetNode
		}
		if targetQueue != "" {
			notice += " queue:" + targetQueue
		}
		fmt.Fprintln(os.Stderr, notice)
		hud := newStatusHUD(jobID, term.IsTerminal(int(os.Stdout.Fd())), os.Stderr)
		sub := rdb.Subscribe(ctx, "status:"+jobID)
		if _, err := sub.Receive(ctx); err != nil {
			fmt.Fprintf(os.Stderr, "[ask] HUD stream subscription failed: %v\n", err)
			_ = sub.Close()
			return
		}
		ch := sub.Channel()
		for {
			select {
			case <-ctx.Done():
				_ = sub.Close()
				return
			case msg, ok := <-ch:
				if !ok {
					_ = sub.Close()
					return
				}
				ev, err := decodeStatusPayload(strings.TrimSpace(msg.Payload))
				if err != nil {
					continue
				}
				if !hud.handleEvent(ev) {
					_ = sub.Close()
					return
				}
			}
		}
	}()
	return func() { <-done }, metaCh
}

func startTokenStream(ctx context.Context, metaCh <-chan hudAnnounce) <-chan streamOutcome {
	out := make(chan streamOutcome, 1)
	if metaCh == nil {
		close(out)
		return out
	}
	go func() {
		defer close(out)
		meta, ok := <-metaCh
		if !ok || strings.TrimSpace(meta.JobID) == "" {
			return
		}
		if err := config.LoadAll(); err != nil {
			out <- streamOutcome{err: err}
			return
		}
		rdb := redis.NewClient(&redis.Options{
			Addr:        config.RedisAddr(),
			Password:    os.Getenv("REDIS_PASSWORD"),
			PoolSize:    config.RedisPoolSize(),
			PoolTimeout: config.RedisPoolTimeout(),
		})
		defer rdb.Close()

		sub := rdb.Subscribe(ctx, "stream:"+meta.JobID)
		if _, err := sub.Receive(ctx); err != nil {
			out <- streamOutcome{err: err}
			_ = sub.Close()
			return
		}
		ch := sub.Channel()
		var builder strings.Builder
		for {
			select {
			case <-ctx.Done():
				_ = sub.Close()
				if ctx.Err() != context.Canceled {
					out <- streamOutcome{text: builder.String(), err: ctx.Err()}
				} else {
					out <- streamOutcome{text: builder.String(), err: context.Canceled}
				}
				return
			case msg, ok := <-ch:
				if !ok {
					out <- streamOutcome{text: builder.String()}
					return
				}
				payload := msg.Payload
				if payload == "" {
					continue
				}
				builder.WriteString(payload)
				fmt.Print(payload)
			}
		}
	}()
	return out
}

func fileExists(p string) bool {
	if p == "" {
		return false
	}
	if _, err := os.Stat(p); err == nil {
		return true
	}
	return false
}

func ensureStackImages(upVerbose bool, role, controller, platforms string) error {
	platforms = normalizeStackPlatforms(platforms)
	githash := strings.TrimSpace(string(mustCmdOutput(exec.Command("git", "rev-parse", "--short", "HEAD"))))
	if githash == "" {
		githash = "latest"
	}
	currentTag := strings.TrimSpace(os.Getenv("TAG"))
	tag := githash
	if currentTag != "" && currentTag != githash {
		tag = currentTag
	} else {
		_ = os.Setenv("TAG", githash)
	}
	registry := activeRegistry()
	missing := missingStackImages(registry, tag)
	if len(missing) == 0 {
		return nil
	}
	if upVerbose {
		fmt.Printf("[up] Missing Docker images for tag %s (%s). Building stack images first …\n", tag, strings.Join(missing, ", "))
	} else {
		fmt.Fprintf(os.Stderr, "Building missing stack images for tag %s (%s) …\n", tag, strings.Join(missing, ", "))
	}
	if err := runInstallStack("docker", true, false, false, false, upVerbose, role, controller, platforms); err != nil {
		return err
	}
	return nil
}

func mustCmdOutput(cmd *exec.Cmd) []byte {
	out, err := cmd.Output()
	if err != nil {
		return []byte{}
	}
	return out
}

func activeRegistry() string {
	reg := strings.TrimSpace(os.Getenv("REGISTRY"))
	reg = strings.TrimSuffix(reg, "/")
	if reg != "" {
		return reg
	}
	host := strings.TrimSpace(os.Getenv("REGISTRY_HOST"))
	if host == "" {
		host = "localhost"
	}
	port := strings.TrimSpace(os.Getenv("REGISTRY_PORT"))
	if port == "" {
		port = "5000"
	}
	return net.JoinHostPort(host, port)
}

func stackImagePresent(image string) bool {
	// Use 'docker inspect' instead of 'manifest inspect' for local registry images
	cmd := exec.Command("docker", "inspect", image)
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	err := cmd.Run()
	if err != nil {
		fmt.Fprintf(os.Stderr, "  ✗ Image not found: %s\n", image)
		return false
	}
	fmt.Fprintf(os.Stderr, "  ✓ Image present: %s\n", image)
	return true
}

func missingStackImages(registry, tag string) []string {
	images := []string{
		"fluxibri-base",
		"fluxibri-orchestrator",
		"fluxibri-worker_small",
		"fluxibri-worker_micro",
		"fluxibri-worker_big",
		"fluxibri-context_builder",
		"fluxibri-energy_manager",
		"fluxibri-api_server",
		"fluxibri-retriever",
		"fluxibri-latentreasoner",
	}
	fmt.Fprintf(os.Stderr, "Checking stack images for tag %s in registry %s:\n", tag, registry)
	missing := []string{}
	for _, name := range images {
		image := fmt.Sprintf("%s/%s:%s", registry, name, tag)
		if !stackImagePresent(image) {
			missing = append(missing, name)
		}
	}
	return missing
}

func downloadGoModules() error {
	goBin, err := exec.LookPath(config.GoBinary())
	if err != nil {
		return fmt.Errorf("%s not found in PATH: %w", config.GoBinary(), err)
	}
	cmd := execCommand(goBin, "mod", "download")
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func runDevStack(debug, dry, autoDownload, buildImages, rebuildBinding bool) error {
	config.ApplyCGOEnv()
	if os.Getenv("RUN_SMOKE_TESTS") == "1" {
		env := os.Environ()
		filtered := make([]string, 0, len(env))
		for _, e := range env {
			if strings.HasPrefix(e, "RUN_SMOKE_TESTS=") {
				continue
			}
			filtered = append(filtered, e)
		}
		c := execCommand("bash", "scripts/run_smoke_tests.sh")
		c.Stdout = os.Stdout
		c.Stderr = os.Stderr
		c.Env = filtered
		return c.Run()
	}
	if err := config.WriteLocalEnv(); err != nil {
		return err
	}

	strict := !dry
	if err := runCheck(strict, false); err != nil {
		return err
	}

	for _, host := range []string{"https://gcr.io", "https://registry-1.docker.io"} {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		req, _ := http.NewRequestWithContext(ctx, http.MethodHead, host, nil)
		if _, err := http.DefaultClient.Do(req); err != nil {
			cancel()
			return fmt.Errorf("network unreachable (%s): %v", host, err)
		}
		cancel()
	}

	needEnv := func(key string) bool { return viper.GetString(key) == "" }
	envMissing := needEnv("SMALL_MODEL_PATH") || needEnv("MICRO_MODEL_PATH") || needEnv("BIG_MODEL_PATH")
	if config.FluxibriBackend() == "onnx" {
		envMissing = envMissing || needEnv("ONNX_MODEL_PATH")
	}
	if envMissing {
		c := execCommand(os.Args[0], "model", "env")
		c.Stdout = os.Stdout
		c.Stderr = os.Stderr
		c.Stdin = os.Stdin
		if err := c.Run(); err != nil {
			return err
		}
		if err := config.LoadAll(); err != nil {
			return err
		}
	}

	if rebuildBinding {
		cmd := execCommand("bash", "scripts/setup_llama_cpp.sh", "--arch", runtime.GOARCH, "--verbose")
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			return err
		}
	}

	if buildImages {
		if _, err := exec.LookPath("docker"); err != nil {
			return fmt.Errorf("docker not found")
		}
		if err := execCommand("docker", "info").Run(); err != nil {
			return fmt.Errorf("docker daemon not running")
		}
		args := []string{"scripts/build_everything.sh"}
		if debug {
			args = append(args, "-v")
		}
		cmd := execCommand("bash", args...)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		env := os.Environ()
		if rebuildBinding {
			env = append(env, "REBUILD_BINDING=1")
		}
		cmd.Env = env
		if err := cmd.Run(); err != nil {
			return err
		}
	}

	// Web UI removed; TUI-only

	if config.ModelCacheServer() {
		mc := execCommand("bash", "scripts/mount_model_cache.sh")
		mc.Stdout = os.Stdout
		mc.Stderr = os.Stderr
		_ = mc.Run()
	}

	needDownload := false
	check := func(repoVar, pathVar string) {
		if viper.GetString(repoVar) != "" && !fileExists(viper.GetString(pathVar)) {
			needDownload = true
		}
	}
	check("SMALL_MODEL_REPO", "SMALL_MODEL_PATH")
	check("MICRO_MODEL_REPO", "MICRO_MODEL_PATH")
	check("BIG_MODEL_REPO", "BIG_MODEL_PATH")
	if config.FluxibriBackend() == "onnx" {
		check("ONNX_MODEL_REPO", "ONNX_MODEL_PATH")
	}

	if needDownload {
		if autoDownload || askYes("Download models now? [y/N] ") {
			c := execCommand(os.Args[0], "model", "setup", "--download")
			c.Stdout = os.Stdout
			c.Stderr = os.Stderr
			c.Stdin = os.Stdin
			if err := c.Run(); err != nil {
				return err
			}
		}
	}

	if dry {
		fmt.Println("dry run complete")
		return nil
	}

	vcmd := execCommand("go", "run", "./cmd/verify_models", "--check-architecture")
	vcmd.Stdout = os.Stdout
	vcmd.Stderr = os.Stderr
	if err := vcmd.Run(); err != nil {
		return err
	}
	logBootBar("models verified", 4, 6)

	if err := downloadGoModules(); err != nil {
		return err
	}

	docDir := config.CTXDocDir()
	needDocs := true
	if entries, err := os.ReadDir(docDir); err == nil {
		for _, e := range entries {
			if !e.IsDir() && strings.HasSuffix(e.Name(), ".txt") {
				needDocs = false
				break
			}
		}
	}
	if needDocs {
		_ = os.MkdirAll(docDir, 0o755)
		os.WriteFile(filepath.Join(docDir, "Intro_Fluxibri.txt"), []byte("Fluxibri flutters with local power."), 0o644)
		os.WriteFile(filepath.Join(docDir, "Usage_Tips.txt"), []byte("Keep your hummingbird's wings warm."), 0o644)
		os.WriteFile(filepath.Join(docDir, "Energy_Manifest.txt"), []byte("Fluxibri thrives on efficient energy."), 0o644)
	}
	if strings.TrimSpace(os.Getenv("WARP_PATH")) == "" {
		if path := config.WarpMetadataPath(); path != "" {
			_ = os.Setenv("WARP_PATH", path)
		}
	}

	// Prefer gRPC embedding server; when absent, fall back to HTTP stub
	embedProc, _, err := maybeStartEmbedServer(false)
	if err != nil {
		logging.Logger.Sugar().Warnf("[quick-up] embed server start failed: %v", err)
	}
	phiStubProc, phiStubPort, err := maybeStartPhiMiniStub(false)
	if err != nil {
		logging.Logger.Sugar().Warnf("[quick-up] phi-mini stub start failed: %v", err)
	}
	stubAdopted := false
	defer func() {
		if !stubAdopted && phiStubProc != nil {
			stopProcess(phiStubProc)
		}
		if !stubAdopted && embedProc != nil {
			stopProcess(embedProc)
		}
	}()

	asyncEnv := []string{"CTX_ONESHOT=1", "CTX_INCREMENTAL=1"}
	if strings.EqualFold(config.CTXStore(), "warp") {
		asyncEnv = append(asyncEnv, "CTX_BUILD_WARP=1")
	}
	logPath, err := startContextBuilderAsync(asyncEnv)
	switch {
	case err == nil:
		fmt.Fprintf(os.Stdout, "[quick-up] Context ingest running in background (logs: %s)\n", logPath)
	case errors.Is(err, errContextIngestRunning):
		fmt.Fprintln(os.Stdout, "[quick-up] Context ingest already running; skipping new run")
	default:
		fmt.Fprintf(os.Stderr, "[quick-up] Context ingest start failed: %v\n", err)
	}
	logBootBar("context ingest queued", 5, 6)

	stubAdopted = true
	runDevUp(debug, phiStubProc, phiStubPort)
	return nil
}

func runInstall(autoYes, verbose bool) (err error) {
	start := time.Now()
	logger, logErr := workspace.NewOperationLoggerWithTime("cli", "install", start)
	if logErr != nil {
		fmt.Fprintf(os.Stderr, "⚠️  install log disabled: %v\n", logErr)
	}
	logger.WriteHeader("fluxibri install", versionString())
	logger.LogJSON(map[string]any{
		"type":     "cli_install_start",
		"ts":       logger.StartedAt().Format(time.RFC3339Nano),
		"auto_yes": autoYes,
		"verbose":  verbose,
		"version":  versionString(),
	})
	if path := logger.Path(); path != "" {
		logger.Errorf("Log file: %s\n", path)
	}
	defer func() {
		logger.LogJSON(map[string]any{
			"type":  "cli_install_exit",
			"ts":    time.Now().Format(time.RFC3339Nano),
			"ok":    err == nil,
			"error": errorString(err),
		})
		_ = logger.Close()
	}()

	// keep sudo credentials alive so later steps run without extra prompts
	if getEuid() != 0 {
		if _, err := lookPath("sudo"); err == nil {
			cmd := execCommand("sudo", "-v")
			cmd.Stdout = logger.Stdout()
			cmd.Stderr = logger.Stderr()
			_ = cmd.Run()
		}
	}

	if runtime.GOOS == "darwin" {
		if _, err := exec.LookPath("brew"); err != nil {
			return fmt.Errorf("homebrew not found; install it from https://brew.sh first")
		}
		pkgs := []string{"git", "git-lfs", "go", "cmake", "pkg-config", "redis", "curl", "pre-commit", "ffmpeg", "qrencode", "zbar"}
		brewArgs := []string{}
		if verbose {
			brewArgs = append(brewArgs, "-v")
		}
		if autoYes || askYes("Install required packages using brew? [y/N] ") {
			c := execCommand("brew", append([]string{"update"}, brewArgs...)...)
			c.Stdout = logger.Stdout()
			c.Stderr = logger.Stderr()
			if err := c.Run(); err != nil {
				return fmt.Errorf("brew update failed: %w", err)
			}
			c = execCommand("brew", append([]string{"install"}, append(brewArgs, pkgs...)...)...)
			c.Stdout = logger.Stdout()
			c.Stderr = logger.Stderr()
			if err := c.Run(); err != nil {
				return fmt.Errorf("brew install failed: %w", err)
			}
		} else {
			return errors.New("installation aborted")
		}
	} else {
		aptBin := "apt-get"
		if _, err := exec.LookPath(aptBin); err != nil {
			return fmt.Errorf("apt-get not found: %w", err)
		}
		sudoPath := "sudo"
		if getEuid() != 0 {
			if _, err := lookPath("sudo"); err != nil {
				return fmt.Errorf("sudo not found – run as root or install sudo")
			}
		}
		aptCmd := func(args ...string) *exec.Cmd {
			if getEuid() != 0 {
				return execCommand(sudoPath, append([]string{aptBin}, args...)...)
			}
			return execCommand(aptBin, args...)
		}
		pkgs := []string{"docker.io"}
		buildxPkg := "docker-buildx-plugin"
		if err := exec.Command("apt-cache", "show", buildxPkg).Run(); err != nil {
			if err := exec.Command("apt-cache", "show", "docker-buildx").Run(); err == nil {
				buildxPkg = "docker-buildx"
			} else {
				buildxPkg = ""
			}
		}
		if buildxPkg != "" {
			pkgs = append(pkgs, buildxPkg)
		}
		pkgs = append(pkgs,
			"build-essential", "cmake", "libcurl4-openssl-dev", "pkg-config", "golang-go", "git", "git-lfs", "curl", "gh", "gnupg", "redis-stack-server", "netcat-openbsd", "file", "gcc-aarch64-linux-gnu", "python3-pip", "pre-commit", "ffmpeg", "binutils",
			// WebRTC ingest (pion+gopus) runtime/build deps
			"libopus0", "libopus-dev",
			// Memvid / Warp-Core prerequisites
			"libqrencode-dev", "libzbar-dev",
		)
		if err := exec.Command("apt-cache", "show", "docker-compose-plugin").Run(); err == nil {
			pkgs = append(pkgs, "docker-compose-plugin")
		} else if err := exec.Command("apt-cache", "show", "docker-compose-v2").Run(); err == nil {
			pkgs = append(pkgs, "docker-compose-v2")
		}
		updateArgs := []string{"update"}
		installArgs := []string{"install", "-y"}
		if verbose {
			updateArgs = append(updateArgs, "-o", "Debug::pkgProblemResolver=yes")
			installArgs = append(installArgs, "-o", "Debug::pkgProblemResolver=yes")
		}
		var c *exec.Cmd
		if autoYes || askYes("Install required packages using apt? [y/N] ") {

			if err := exec.Command("apt-cache", "show", "redis-stack-server").Run(); err != nil {
				codename := ""
				if out, err := exec.Command("lsb_release", "-cs").Output(); err == nil {
					codename = strings.TrimSpace(string(out))
				}
				if codename == "" {
					codename = "jammy"
				}
				supported := map[string]struct{}{
					"bookworm": {},
					"bullseye": {},
					"buster":   {},
					"focal":    {},
					"jammy":    {},
					"noble":    {},
				}
				if _, ok := supported[codename]; !ok {
					logger.Printf("⚠️  Redis packages not published for '%s'; using 'jammy' repository\n", codename)
					codename = "jammy"
				} else if codename == "noble" {
					logger.Println("⚠️  Redis packages for 'noble' not yet available; using 'jammy' repository")
					codename = "jammy"
				}
				logger.Printf("▶ Adding packages.redis.io repository for Redis (%s)\n", codename)
				keyring := "/usr/share/keyrings/redis-archive-keyring.gpg"
				if _, err := os.Stat(keyring); os.IsNotExist(err) {
					c = exec.Command("bash", "-c", fmt.Sprintf("curl -fsSL https://packages.redis.io/gpg | sudo gpg --dearmor -o %s", keyring))
					c.Stdout = logger.Stdout()
					c.Stderr = logger.Stderr()
					if err := c.Run(); err != nil {
						return err
					}
				}
				listFile := "/etc/apt/sources.list.d/redis.list"
				if _, err := os.Stat(listFile); os.IsNotExist(err) {
					echoLine := fmt.Sprintf("deb [signed-by=%s] https://packages.redis.io/deb %s main", keyring, codename)
					c = exec.Command("sudo", "tee", listFile)
					c.Stdin = strings.NewReader(echoLine)
					c.Stdout = logger.Stdout()
					c.Stderr = logger.Stderr()
					if err := c.Run(); err != nil {
						return err
					}
				}
				c = aptCmd("update", "-y")
				c.Stdout = logger.Stdout()
				c.Stderr = logger.Stderr()
				if err := c.Run(); err != nil {
					return fmt.Errorf("apt update failed: %w", err)
				}
			}
			c = aptCmd(updateArgs...)
			c.Stdout = logger.Stdout()
			c.Stderr = logger.Stderr()
			if err := c.Run(); err != nil {
				return fmt.Errorf("apt update failed: %w", err)
			}
			check := execCommand("apt-cache", "show", "redis-stack-server")
			if err := check.Run(); err != nil {
				logger.Println("⚠️  redis-stack-server package not available from apt repository")
				if err := exec.Command("apt-cache", "show", "redis-server").Run(); err != nil {
					return fmt.Errorf("redis-stack-server package missing and redis-server fallback unavailable: %w", err)
				}
				logger.Println("ℹ️  Falling back to redis-server")
				for i, pkg := range pkgs {
					if pkg == "redis-stack-server" {
						pkgs[i] = "redis-server"
					}
				}
				if err := exec.Command("dpkg", "-s", "redis-server").Run(); err == nil {
					logger.Println("ℹ️  redis-server already installed")
				}
			}
			args := append(installArgs, pkgs...)
			c = aptCmd(args...)
			c.Stdout = logger.Stdout()
			c.Stderr = logger.Stderr()
			c.Env = append(os.Environ(), "DEBIAN_FRONTEND=noninteractive")
			if err := c.Run(); err != nil {
				return fmt.Errorf("apt install failed: %w", err)
			}
			if _, err := lookPath("docker"); err == nil {
				user := os.Getenv("SUDO_USER")
				if user == "" {
					user = os.Getenv("USER")
				}
				groupOut, err := exec.Command("id", "-nG", user).Output()
				if err == nil && !strings.Contains(string(groupOut), "docker") {
					logger.Printf("▶ Adding %s to docker group\n", user)
					_ = exec.Command("sudo", "usermod", "-aG", "docker", user).Run()
					logger.Println("ℹ️  Please log out and back in for group changes to take effect")
					infoCmd := exec.Command("docker", "info")
					if out, err := infoCmd.CombinedOutput(); err != nil && bytes.Contains(out, []byte("permission denied")) {
						logger.Println("ℹ️  Docker still denies access. Run `newgrp docker` or re-login.")
						if _, err := exec.LookPath("newgrp"); err == nil {
							_ = exec.Command("newgrp", "docker", "-c", "docker info >/dev/null").Run()
						}
					}
				}
				if runtime.GOOS == "linux" {
					if _, err := lookPath("systemctl"); err == nil {
						if err := exec.Command("sudo", "systemctl", "is-active", "--quiet", "docker").Run(); err != nil {
							logger.Println("▶ Starting Docker")
							_ = exec.Command("sudo", "systemctl", "start", "docker").Run()
						}
					} else {
						logger.Println("⚠️  systemctl not found; ensure Docker is running")
					}
				} else {
					logger.Printf("ℹ️  Please start Docker manually - systemctl not available on %s\n", runtime.GOOS)
				}
			}
		} else {
			return errors.New("installation aborted")
		}
	}
	reqGo := requiredGoVersion()
	goBin, err := lookPath("go")
	needInstall := true
	if err == nil {
		out, err := execCommand(goBin, "version").Output()
		if err == nil {
			fields := strings.Fields(string(out))
			if len(fields) >= 3 {
				v := strings.TrimPrefix(fields[2], "go")
				if versionCmp(v, reqGo) >= 0 {
					needInstall = false
				}
			}
		}
	}
	if needInstall {
		tar := os.Getenv("GO_TAR")
		if tar == "" {
			tar = fmt.Sprintf("go%s.%s-%s.tar.gz", reqGo, runtime.GOOS, runtime.GOARCH)
		}
		sc := execCommand("bash", "scripts/install_go_local.sh", tar)
		sc.Stdout = logger.Stdout()
		sc.Stderr = logger.Stderr()
		if err := sc.Run(); err != nil {
			return err
		}
	}
	return nil
}

func RunE() error {
	cmd := ""
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	skipEnv := map[string]bool{
		"env-info":   true,
		"completion": true,
		"logs":       true,
	}

	if cmd != "" && !skipEnv[cmd] {
		if err := config.LoadAll(); err != nil {
			return err
		}
		config.ApplyCGOEnv()
	}

	level := os.Getenv("LOG_LEVEL")
	if level == "" {
		level = "info"
	}
	file := os.Getenv("LOG_FILE")
	if file == "" {
		file = "logs/fluxi.log"
	}
	if file != "" {
		if dir := filepath.Dir(file); dir != "." && dir != "" {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return fmt.Errorf("create log directory %s: %w", dir, err)
			}
		}
	}
	format := os.Getenv("LOG_FORMAT")
	if format == "" {
		format = "console"
	}
	if err := logging.InitWithFileFormat(level, file, format); err != nil {
		return fmt.Errorf("init logger: %w", err)
	}
	defer logging.Logger.Sync()

	// Enable runtime flight recorder when requested (Go 1.25+ build tag)
	flightrecorder.Start()
	// Cobra CLI-Setup
	var rootCmd = &cobra.Command{Use: "fluxibri", Short: "Fluxibri CLI utilities"}
	rootCmd.CompletionOptions.DisableDefaultCmd = true
	var quiet bool
	rootCmd.PersistentFlags().BoolVarP(&quiet, "quiet", "q", false, "suppress progress output")
	// Global --version flag for UX parity with other CLIs
	var versionFlag bool
	rootCmd.PersistentFlags().BoolVarP(&versionFlag, "version", "V", false, "print CLI version and exit")
	rootCmd.RunE = func(cmd *cobra.Command, args []string) error {
		if versionFlag {
			sha := "dev"
			if out, err := exec.Command("git", "rev-parse", "--short", "HEAD").Output(); err == nil {
				if s := strings.TrimSpace(string(out)); s != "" {
					sha = s
				}
			}
			fmt.Printf("fluxibri %s\n", sha)
			return nil
		}
		return cmd.Help()
	}

	completionCmd := &cobra.Command{Use: "completion", Short: "Generate shell completion scripts"}
	completionCmd.AddCommand(&cobra.Command{
		Use:   "bash",
		Short: "Generate bash completion",
		RunE: func(cmd *cobra.Command, args []string) error {
			return rootCmd.GenBashCompletion(os.Stdout)
		},
	})
	completionCmd.AddCommand(&cobra.Command{
		Use:   "zsh",
		Short: "Generate zsh completion",
		RunE: func(cmd *cobra.Command, args []string) error {
			return rootCmd.GenZshCompletion(os.Stdout)
		},
	})
	completionCmd.AddCommand(&cobra.Command{
		Use:   "fish",
		Short: "Generate fish completion",
		RunE: func(cmd *cobra.Command, args []string) error {
			return rootCmd.GenFishCompletion(os.Stdout, true)
		},
	})
	completionCmd.AddCommand(&cobra.Command{
		Use:   "powershell",
		Short: "Generate PowerShell completion",
		RunE: func(cmd *cobra.Command, args []string) error {
			return rootCmd.GenPowerShellCompletionWithDesc(os.Stdout)
		},
	})

	// env inspector: shows context/warp flags and effective defaults
	envShowCmd := &cobra.Command{Use: "show", Short: "Show context/warp env and effective defaults",
		RunE: func(cmd *cobra.Command, args []string) error {
			// Effective addresses and paths
			docDir := config.CTXDocDir()
			persist := config.CTXPersistPath()
			warpMeta := config.WarpMetadataPath()
			fmt.Println("Context")
			fmt.Printf("  CTX_STORE = %s\n", os.Getenv("CTX_STORE"))
			fmt.Printf("  CTX_DOC_DIR = %s\n", docDir)
			fmt.Printf("  CTX_PERSIST_PATH = %s\n", persist)
			fmt.Printf("  WARP_PATH = %s\n", warpMeta)
			fmt.Println()

			// Warp flags
			refine := envBool("WARP_REFINE", false) || envBool("WARP_REFINE_ENABLED", false)
			useTree := envBool("WARP_USE_TREE", !refine) || envBool("WARP_TREE_ENABLED", !refine) || envBool("WARP_USE_SUMMARIES", !refine)
			inflate := getIntEnv("WARP_REFINE_INFLATE", 3)
			margin := getFloatEnv("WARP_REFINE_MARGIN", 0.12)
			threshold := getFloatEnv("WARP_REFINE_THRESHOLD", 0)
			adaptTau := envBool("WARP_ADAPT_TAU", false)
			energyMode := strings.ToLower(strings.TrimSpace(os.Getenv("ENERGY_MODE")))
			if threshold == 0 && adaptTau {
				switch energyMode {
				case "performance":
					threshold = 0.08
				case "eco":
					threshold = 0.18
				default:
					threshold = 0.12
				}
			}
			fmt.Println("Warp")
			fmt.Printf("  refine_enabled = %v\n", refine)
			fmt.Printf("  use_tree = %v\n", useTree)
			fmt.Printf("  refine_inflate = %d\n", inflate)
			fmt.Printf("  refine_margin = %.3f\n", margin)
			fmt.Printf("  refine_threshold_tau = %.3f\n", threshold)
			fmt.Printf("  energy_mode = %s\n", energyMode)
			fmt.Println()

			// Fallback and cache
			fallback := envBool("WARP_FALLBACK_REDIS", false)
			maxLatency := getIntEnv("WARP_MAX_LATENCY_MS", 0)
			minResults := getIntEnv("WARP_MIN_RESULTS", 0)
			topK := getIntEnv("FLUXIBRI_RETRIEVER_TOPK", 5)
			cacheRedis := envBool("CTX_CACHE_REDIS", false)
			cacheTTL := strings.TrimSpace(os.Getenv("CTX_CACHE_TTL"))
			cacheWarm := envBool("CTX_CACHE_WARM", false)
			fmt.Println("Retriever & Cache")
			fmt.Printf("  default_top_k = %d\n", topK)
			fmt.Printf("  warp_fallback_redis = %v (max_latency_ms=%d, min_results=%d)\n", fallback, maxLatency, minResults)
			fmt.Printf("  ctx_cache_redis = %v (ttl=%s warm=%v)\n", cacheRedis, cacheTTL, cacheWarm)
			return nil
		}}
	// will be attached to the existing env helpers group below
	rootCmd.AddCommand(completionCmd)

	// docgen: generate CLI docs as Markdown
	docgenCmd := &cobra.Command{Use: "docgen", Short: "Generate reference docs (CLI)"}
	cliDocCmd := &cobra.Command{
		Use:   "cli",
		Short: "Generate CLI reference (Markdown)",
		RunE: func(cmd *cobra.Command, args []string) error {
			out, _ := cmd.Flags().GetString("out")
			if out == "" {
				out = "docs/technical/reference/generated/cli"
			}
			if err := os.MkdirAll(out, 0o755); err != nil {
				return err
			}
			// filename/directory defaults
			linkHandler := func(name string) string { return name }
			if err := doc.GenMarkdownTreeCustom(rootCmd, out, func(s string) string { return s }, linkHandler); err != nil {
				return err
			}
			fmt.Fprintf(os.Stderr, "CLI docs written to %s\n", out)
			return nil
		},
	}
	cliDocCmd.Flags().String("out", "", "output directory for Markdown files")
	docgenCmd.AddCommand(cliDocCmd)
	rootCmd.AddCommand(docgenCmd)
	rootCmd.AddCommand(newToolsCmd())

	// Flight recorder utilities (Go 1.25+). Gated by ENABLE_FLIGHT_RECORDER.
	flightCmd := &cobra.Command{Use: "flight", Short: "Runtime flight recorder tools (Go 1.25+)"}
	flightDump := &cobra.Command{Use: "dump", Short: "Write flight recorder trace to file",
		RunE: func(cmd *cobra.Command, args []string) error {
			out, _ := cmd.Flags().GetString("out")
			if out == "" || out == "-" {
				flightrecorder.Dump(os.Stdout)
				return nil
			}
			f, err := os.Create(out)
			if err != nil {
				return err
			}
			defer f.Close()
			flightrecorder.Dump(f)
			fmt.Fprintln(os.Stderr, "wrote:", out)
			return nil
		},
	}
	flightDump.Flags().String("out", "trace.out", "output file (use '-' for stdout)")
	flightCmd.AddCommand(flightDump)
	rootCmd.AddCommand(flightCmd)
	debugEnv := os.Getenv("FLUXIBRI_DEBUG") != ""
	var debug bool
	var devUpBackend string
	var devUpCmd = &cobra.Command{
		Use:   "dev-up",
		Short: "Start Redis and worker processes",
		Run: func(cmd *cobra.Command, args []string) {
			if devUpBackend != "" {
				os.Setenv("FLUXIBRI_BACKEND", devUpBackend)
			}
			runDevUp(debug, nil, 0)
		},
	}
	devUpCmd.Flags().BoolVar(&debug, "debug", debugEnv, "enable debug output")
	devUpCmd.Flags().StringVar(&devUpBackend, "backend", "", "override backend for workers (e.g., bitnet, llama)")
	rootCmd.AddCommand(devUpCmd)

	// dev-down: gracefully stop previous Dev Up run using recorded state
	var devDownCmd = &cobra.Command{Use: "dev-down", Aliases: []string{"down"}, Short: "Gracefully stop Dev Up processes and cleanup",
		RunE: func(cmd *cobra.Command, args []string) error {
			st, err := readDevUpState()
			if err != nil {
				fmt.Println("No previous Dev Up state found (nothing to stop)")
				return nil
			}
			entries := activeStateEntries(st)
			if len(entries) == 0 {
				removeDevUpState()
				fmt.Println("No active services found. Cleared stale Dev Up state.")
				return nil
			}
			fmt.Println("Stopping Fluxibri services…")
			if err := stopDevUpState(st, os.Stdout); err != nil {
				fmt.Printf("⚠️  Cleanup incomplete: %v\n", err)
				fmt.Printf("State kept at %s for manual cleanup.\n", statePath())
				return err
			}
			removeDevUpState()
			fmt.Println("Done. Previous Dev Up state cleared.")
			return nil
		},
	}
	rootCmd.AddCommand(devDownCmd)

	var devstackDebug bool

	// TLS Doctor — inspects env, files and effective arguments; optional runtime check
	tlsCmd := &cobra.Command{Use: "tls", Short: "TLS helpers"}
	var tlsJSON bool
	var tlsCheck bool
	var tlsAddr string
	var tlsServerName string
	var tlsDoctorCmd = &cobra.Command{Use: "doctor", Short: "Inspect TLS configuration and connectivity",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := config.LoadAll(); err != nil {
				return err
			}
			// Gather orchestrator settings
			ocert := strings.TrimSpace(os.Getenv("GRPC_CERT_FILE"))
			okey := strings.TrimSpace(os.Getenv("GRPC_KEY_FILE"))
			oclientCA := strings.TrimSpace(os.Getenv("GRPC_CLIENT_CA"))
			// Worker expected settings
			winsecure := strings.TrimSpace(os.Getenv("WORKER_INSECURE")) == "1"
			wca := strings.TrimSpace(os.Getenv("GRPC_CA_FILE"))
			if wca == "" {
				wca = strings.TrimSpace(os.Getenv("CA_CERT"))
			}
			wcert := strings.TrimSpace(os.Getenv("TLS_CERT"))
			wkey := strings.TrimSpace(os.Getenv("TLS_KEY"))
			if wcert == "" && wkey == "" {
				// fall back to GRPC_* pair when users reuse same cert for client auth
				wcert = ocert
				wkey = okey
			}

			abs := func(p string) string {
				if p == "" {
					return ""
				}
				if a, err := filepath.Abs(os.ExpandEnv(p)); err == nil {
					return a
				}
				return os.ExpandEnv(p)
			}
			type fcheck struct {
				Path   string `json:"path"`
				Exists bool   `json:"exists"`
			}
			checkFile := func(p string) fcheck {
				if p == "" {
					return fcheck{Path: "", Exists: false}
				}
				pp := abs(p)
				_, err := os.Stat(pp)
				return fcheck{Path: pp, Exists: err == nil}
			}

			// Effective args as runDevUp would generate
			orchArgs := []string{}
			if ocert != "" && okey != "" {
				orchArgs = append(orchArgs, "--tls-cert", abs(ocert), "--tls-key", abs(okey))
				if oclientCA != "" {
					orchArgs = append(orchArgs, "--client-ca", abs(oclientCA))
				}
			}
			workerArgs := []string{}
			if winsecure {
				workerArgs = append(workerArgs, "--insecure")
			} else {
				if wca != "" {
					workerArgs = append(workerArgs, "--ca-cert", abs(wca))
				}
				if wcert != "" && wkey != "" {
					workerArgs = append(workerArgs, "--tls-cert", abs(wcert), "--tls-key", abs(wkey))
				}
			}

			orchMode := "disabled"
			if ocert != "" && okey != "" {
				if oclientCA != "" {
					orchMode = "mtls"
				} else {
					orchMode = "tls"
				}
			}
			wMode := "insecure"
			if !winsecure {
				if wca != "" || (wcert != "" && wkey != "") {
					wMode = "tls"
				} else {
					wMode = "plaintext"
				}
			}

			report := map[string]any{
				"orchestrator": map[string]any{
					"mode":      orchMode,
					"cert":      checkFile(ocert),
					"key":       checkFile(okey),
					"client_ca": checkFile(oclientCA),
					"args":      orchArgs,
				},
				"worker": map[string]any{
					"mode":     wMode,
					"insecure": winsecure,
					"ca":       checkFile(wca),
					"cert":     checkFile(wcert),
					"key":      checkFile(wkey),
					"args":     workerArgs,
				},
			}

			var mismatches []string
			if orchMode == "disabled" && (wMode == "tls") {
				mismatches = append(mismatches, "Worker expects TLS, orchestrator disabled")
			}
			if orchMode != "disabled" && wMode == "plaintext" && !winsecure {
				mismatches = append(mismatches, "Orchestrator TLS enabled, worker not configured with CA/cert")
			}
			if len(mismatches) > 0 {
				report["mismatch"] = mismatches
			}

			// Runtime probe (optional)
			if tlsCheck {
				addr := tlsAddr
				if addr == "" {
					host := strings.TrimSpace(os.Getenv("ORCHESTRATOR_HOST"))
					if host == "" {
						host = "localhost"
					}
					addr = net.JoinHostPort(host, config.OrchestratorPort())
				}
				probe := map[string]any{"addr": addr}
				// Include dev-up state (PIDs/ports)
				if st, err := readDevUpState(); err == nil {
					pids := map[string]any{}
					for _, name := range []string{"orchestrator", "retriever", "worker_small"} {
						pid := st.PIDs[name]
						if pid > 0 {
							pids[name] = map[string]any{"pid": pid, "alive": pidAlive(pid)}
						}
					}
					probe["devup_state"] = map[string]any{"pids": pids, "ports": st.Ports}
				}

				// TCP listener check
				if c, err := net.DialTimeout("tcp", addr, 800*time.Millisecond); err != nil {
					probe["listener"] = false
					probe["tcp_error"] = err.Error()
					report["probe"] = probe
					if tlsJSON {
						enc := json.NewEncoder(os.Stdout)
						enc.SetIndent("", "  ")
						return enc.Encode(report)
					}
					fmt.Println("Orchestrator:", report["orchestrator"])
					fmt.Println("Worker:", report["worker"])
					fmt.Println("Probe:", report["probe"])
					return nil
				} else {
					_ = c.Close()
					probe["listener"] = true
				}

				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				defer cancel()
				var dialErr error
				var conn *grpc.ClientConn
				modeDetected := ""
				if orchMode == "disabled" {
					conn, dialErr = grpc.DialContext(ctx, addr, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithBlock())
					if dialErr == nil {
						modeDetected = "plaintext"
					}
				} else {
					// prefer CA when available, else allow insecure verify for diagnostics
					var creds credentials.TransportCredentials
					if wca != "" { // use worker CA as trust store for probe
						c, err := credentials.NewClientTLSFromFile(abs(wca), tlsServerName)
						if err != nil {
							dialErr = err
						}
						creds = c
					} else {
						creds = credentials.NewTLS(&tls.Config{InsecureSkipVerify: true, ServerName: tlsServerName})
					}
					if dialErr == nil {
						conn, dialErr = grpc.DialContext(ctx, addr, grpc.WithTransportCredentials(creds), grpc.WithBlock(), grpc.WithKeepaliveParams(keepalive.ClientParameters{Time: config.GRPCKeepaliveTime(), Timeout: config.GRPCKeepaliveTimeout()}))
						if dialErr == nil {
							modeDetected = "tls"
						}
					}
					// If TLS failed quickly, try plaintext to detect wrong-mode server
					if dialErr != nil && !errors.Is(dialErr, context.DeadlineExceeded) {
						if c2, err2 := grpc.DialContext(ctx, addr, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithBlock()); err2 == nil {
							_ = c2.Close()
							probe["server_mode"] = "plaintext"
						}
					}
				}
				if dialErr != nil {
					probe["dial_ok"] = false
					probe["error"] = dialErr.Error()
					if modeDetected != "" {
						probe["server_mode"] = modeDetected
					}
					report["probe"] = probe
				} else {
					defer conn.Close()
					client := pb.NewLLMServiceClient(conn)
					_, perr := client.Ping(ctx, &pb.PingRequest{})
					probe["dial_ok"] = true
					probe["rpc_ok"] = perr == nil
					if perr != nil {
						probe["error"] = perr.Error()
					}
					if modeDetected != "" {
						probe["server_mode"] = modeDetected
					}
					report["probe"] = probe
				}
			}

			if tlsJSON {
				enc := json.NewEncoder(os.Stdout)
				enc.SetIndent("", "  ")
				return enc.Encode(report)
			}
			// Human readable
			fmt.Println("Orchestrator:", report["orchestrator"])
			fmt.Println("Worker:", report["worker"])
			if v, ok := report["mismatch"]; ok {
				fmt.Println("Mismatch:", v)
			}
			if v, ok := report["probe"]; ok {
				fmt.Println("Probe:", v)
			}
			return nil
		},
	}
	tlsDoctorCmd.Flags().BoolVar(&tlsJSON, "json", false, "print JSON")
	tlsDoctorCmd.Flags().BoolVar(&tlsCheck, "check", false, "run live connectivity probe")
	tlsDoctorCmd.Flags().StringVar(&tlsAddr, "addr", "", "override orchestrator addr (host:port)")
	tlsDoctorCmd.Flags().StringVar(&tlsServerName, "servername", "localhost", "TLS server name (SNI)")
	tlsCmd.AddCommand(tlsDoctorCmd)
	rootCmd.AddCommand(tlsCmd)
	var devstackBackend string
	var dryRun bool
	var autoDownload bool
	var buildImages bool

	var rebuildBinding bool
	var devStackCmd = &cobra.Command{
		Use:   "devstack",
		Short: "Run prerequisite checks and start the dev stack",
		RunE: func(cmd *cobra.Command, args []string) error {
			if devstackBackend != "" {
				os.Setenv("FLUXIBRI_BACKEND", devstackBackend)
			}
			return runDevStack(devstackDebug, dryRun, autoDownload, buildImages, rebuildBinding)
		},
	}
	devStackCmd.Flags().BoolVar(&devstackDebug, "debug", debugEnv, "enable debug output")
	devStackCmd.Flags().BoolVar(&dryRun, "dry-run", false, "verify without starting")
	devStackCmd.Flags().BoolVar(&autoDownload, "auto-download", false, "download missing models without prompting")
	devStackCmd.Flags().BoolVar(&buildImages, "build-images", false, "build container images before startup")
	devStackCmd.Flags().BoolVar(&buildImages, "build", false, "build container images before startup")
	devStackCmd.Flags().BoolVar(&rebuildBinding, "rebuild-binding", false, "force rebuild of libllama.a")
	devStackCmd.Flags().StringVar(&devstackBackend, "backend", "", "override backend for workers (e.g., bitnet, llama)")
	rootCmd.AddCommand(devStackCmd)

	var autoYes bool
	var verbose bool
	var installCmd = &cobra.Command{
		Use:   "install",
		Short: "Install required packages",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runInstall(autoYes, verbose)
		},
	}
	installCmd.Flags().BoolVar(&autoYes, "yes", false, "install without prompting")
	installCmd.Flags().BoolVarP(&verbose, "verbose", "v", false, "verbose output")
	rootCmd.AddCommand(installCmd)

	// install stack (consolidated build+run for docker or k3s)
	installCmd.AddCommand(newInstallStackCmd())

	var checkStrict bool
	var checkVerbose bool
	var checkCmd = &cobra.Command{
		Use:   "check",
		Short: "Verify required tools and settings",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runCheck(checkStrict, checkVerbose)
		},
	}
	checkCmd.Flags().BoolVar(&checkStrict, "strict", false, "fail when prerequisites are missing")
	checkCmd.Flags().BoolVarP(&checkVerbose, "verbose", "v", false, "verbose output")
	rootCmd.AddCommand(checkCmd)

	// doctor: diagnostics and optional auto-fix
	rootCmd.AddCommand(doctorCmd())

	// build wraps scripts/build_everything.sh for a Go-native entrypoint
	buildCmd := buildCmd()
	rootCmd.AddCommand(buildCmd)

	rootCmd.AddCommand(builderCmd())

	var envInfoCmd = &cobra.Command{
		Use:   "env-info",
		Short: "Print environment details",
		Run:   runEnvInfo,
	}
	rootCmd.AddCommand(envInfoCmd)

	// version command prints short git SHA and build info
	var versionCmd = &cobra.Command{Use: "version", Short: "Print CLI version",
		RunE: func(cmd *cobra.Command, args []string) error {
			sha := "dev"
			if out, err := exec.Command("git", "rev-parse", "--short", "HEAD").Output(); err == nil {
				if s := strings.TrimSpace(string(out)); s != "" {
					sha = s
				}
			}
			fmt.Printf("fluxibri %s\n", sha)
			return nil
		}}
	rootCmd.AddCommand(versionCmd)

	// bootstrap-worker replicates scripts/bootstrap_worker_node.sh
	rootCmd.AddCommand(bootstrapWorkerCmd())

	var logsCmd = &cobra.Command{
		Use:   "logs",
		Short: "Stream orchestrator, worker and retriever logs in TUI",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runLogsViewerTUI()
		},
	}
	rootCmd.AddCommand(logsCmd)

	var monitorCmd = &cobra.Command{
		Use:   "monitor",
		Short: "Monitor service health and status",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runMonitorTUI()
		},
	}
	rootCmd.AddCommand(monitorCmd)

	var nodesAddr string
	var nodesJSON bool
	var nodesActiveWindow time.Duration
	var nodesSkipHardware bool
	nodesCmd := &cobra.Command{Use: "nodes", Short: "Inspect orchestrator node registry"}
	nodesCmd.PersistentFlags().StringVar(&nodesAddr, "addr", "", "orchestrator gRPC address (defaults to env configuration)")
	nodesListCmd := &cobra.Command{Use: "list", Short: "List registered nodes", RunE: func(cmd *cobra.Command, args []string) error {
		addr := nodesAddr
		conn, err := dialOrchestrator(addr)
		if err != nil {
			return err
		}
		defer func() { _ = conn.Close() }()
		client := pb.NewNodeRegistryClient(conn)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		var resp *pb.ListNodesReply
		if nodesActiveWindow > 0 {
			secs := int64(nodesActiveWindow.Seconds())
			if secs <= 0 {
				secs = 1
			}
			req := &pb.ActiveSinceRequest{Seconds: secs}
			r, err := client.ActiveSince(ctx, req)
			if err != nil {
				return err
			}
			resp = r
		} else {
			r, err := client.ListNodes(ctx, &pb.ListNodesRequest{})
			if err != nil {
				return err
			}
			resp = r
		}
		nodes := resp.GetNodes()
		sort.Slice(nodes, func(i, j int) bool {
			return strings.ToLower(nodes[i].GetName()) < strings.ToLower(nodes[j].GetName())
		})
		var hardware map[string]*pb.HardwareInfo
		if !nodesSkipHardware {
			hctx, hcancel := context.WithTimeout(context.Background(), 3*time.Second)
			hr, err := client.ListHardwareInfo(hctx, &pb.ListHardwareInfoRequest{})
			hcancel()
			if err != nil {
				if !quiet {
					fmt.Fprintf(os.Stderr, "hardware metadata unavailable: %v\n", err)
				}
			} else {
				hardware = hr.GetInfo()
			}
		}
		if nodesJSON {
			out := make([]map[string]any, 0, len(nodes))
			for _, n := range nodes {
				entry := map[string]any{
					"name":       n.GetName(),
					"tier":       n.GetTier(),
					"ip":         n.GetIp(),
					"mac":        n.GetMac(),
					"models":     n.GetModels(),
					"backends":   n.GetBackends(),
					"warm_cache": n.GetWarmCache(),
				}
				if hw := hardware[n.GetName()]; hw != nil {
					entry["hardware"] = map[string]any{
						"cores":     hw.GetCores(),
						"memory_gb": hw.GetMemoryGb(),
						"has_gpu":   hw.GetHasGpu(),
					}
				}
				out = append(out, entry)
			}
			enc := json.NewEncoder(os.Stdout)
			if !quiet {
				enc.SetIndent("", "  ")
			}
			return enc.Encode(out)
		}
		if len(nodes) == 0 {
			if !quiet {
				fmt.Println("No nodes registered.")
			}
			return nil
		}
		tw := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
		fmt.Fprintln(tw, "NAME\tTIER\tIP\tMODELS\tBACKENDS\tWARM\tCORES\tMEM(GB)\tGPU")
		for _, n := range nodes {
			warm := "no"
			if n.GetWarmCache() {
				warm = "yes"
			}
			cores := "-"
			mem := "-"
			gpu := "-"
			if hw := hardware[n.GetName()]; hw != nil {
				if hw.GetCores() > 0 {
					cores = fmt.Sprintf("%d", hw.GetCores())
				}
				if hw.GetMemoryGb() > 0 {
					mem = fmt.Sprintf("%d", hw.GetMemoryGb())
				}
				if hw.GetHasGpu() {
					gpu = "yes"
				} else {
					gpu = "no"
				}
			}
			models := strings.Join(n.GetModels(), ",")
			if models == "" {
				models = "-"
			}
			backends := strings.Join(n.GetBackends(), ",")
			if backends == "" {
				backends = "-"
			}
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
				n.GetName(), n.GetTier(), firstNonEmpty(n.GetIp(), "-"), models, backends, warm, cores, mem, gpu)
		}
		tw.Flush()
		return nil
	}}
	nodesListCmd.Flags().BoolVar(&nodesJSON, "json", false, "print nodes as JSON")
	nodesListCmd.Flags().DurationVar(&nodesActiveWindow, "active", 0, "only include nodes seen within the provided window (e.g. 2m)")
	nodesListCmd.Flags().BoolVar(&nodesSkipHardware, "no-hardware", false, "skip hardware metadata lookup")
	nodesCmd.AddCommand(nodesListCmd)
	rootCmd.AddCommand(nodesCmd)

	var cleanupCmd = &cobra.Command{
		Use:   "cleanup",
		Short: "Clean up Docker resources",
		RunE:  runCleanup,
	}
	cleanupCmd.Flags().BoolVarP(&cleanForce, "force", "f", false, "skip confirmation prompts")
	cleanupCmd.Flags().BoolVar(&cleanPruneVol, "prune-volumes", false, "remove unused volumes")
	cleanupCmd.Flags().StringSliceVar(&cleanProfiles, "profile", nil, "docker compose profile to clean")
	cleanupCmd.Flags().BoolVar(&cleanPruneBuild, "prune-builder", false, "remove BuildKit cache")
	cleanupCmd.Flags().BoolVar(&cleanSkipPrune, "skip-prune", false, "skip docker system prune")
	cleanupCmd.Flags().BoolVar(&cleanResetDaemon, "reset-daemon", false, "wipe Docker data dir and restart")
	cleanupCmd.Flags().BoolVarP(&cleanVerbose, "verbose", "v", false, "print docker commands")
	rootCmd.AddCommand(cleanupCmd)

	// voice helpers
	var voiceStatusJSON bool
	var voiceStatusWatch bool
	var voiceStatusRefresh time.Duration
	var voiceLanguage string
	var voicePrompt string
	var voiceSampleRate int
	var voiceChannels int
	var voiceTimeout int
	voiceCmd := &cobra.Command{Use: "voice", Short: "Voice transcription helpers"}
	voiceStatusCmd := &cobra.Command{Use: "status", Short: "Inspect voice pipeline readiness",
		RunE: func(cmd *cobra.Command, args []string) error {
			if voiceStatusWatch {
				if voiceStatusRefresh <= 0 {
					voiceStatusRefresh = 5 * time.Second
				}
				return runVoiceStatusTUI(voiceStatusRefresh)
			}
			status := voice.StatusFromEnv()
			if voiceStatusJSON {
				enc := json.NewEncoder(os.Stdout)
				enc.SetIndent("", "  ")
				return enc.Encode(status)
			}
			printVoiceStatus(os.Stdout, status)
			return nil
		},
	}
	voiceStatusCmd.Flags().BoolVar(&voiceStatusJSON, "json", false, "print status as JSON")
	voiceStatusCmd.Flags().BoolVar(&voiceStatusWatch, "watch", false, "watch status in a live TUI")
	voiceStatusCmd.Flags().DurationVar(&voiceStatusRefresh, "refresh", 5*time.Second, "refresh interval when watching")
	voiceTranscribeCmd := &cobra.Command{Use: "transcribe <audio-path>", Short: "Send an audio file for transcription (tries VoiceService, falls back to orchestrator)", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			// First try the dedicated VoiceService (blob-based).
			if err := func() error {
				addr := os.Getenv("VOICE_SERVICE_ADDR")
				if addr == "" {
					host := os.Getenv("VOICE_SERVICE_HOST")
					if host == "" {
						host = "localhost"
					}
					port := os.Getenv("VOICE_SERVICE_PORT")
					if port == "" {
						port = "59052"
					}
					addr = net.JoinHostPort(host, port)
				}
				ctx := context.Background()
				if voiceTimeout > 0 {
					var cancel context.CancelFunc
					ctx, cancel = context.WithTimeout(ctx, time.Duration(voiceTimeout)*time.Second)
					defer cancel()
				}
				conn, err := grpc.DialContext(ctx, addr, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithKeepaliveParams(keepalive.ClientParameters{Time: config.GRPCKeepaliveTime(), Timeout: config.GRPCKeepaliveTimeout()}))
				if err != nil {
					return err
				}
				defer func() { _ = conn.Close() }()
				vclient := voicepb.NewVoiceServiceClient(conn)
				// Lightweight health probe to avoid long dial time when service is absent.
				hctx, cancel := context.WithTimeout(ctx, 800*time.Millisecond)
				_, herr := vclient.Health(hctx, &voicepb.HealthRequest{})
				cancel()
				if herr != nil {
					return herr
				}
				data, err := os.ReadFile(args[0])
				if err != nil {
					return err
				}
				// Assume WAV/LINEAR16 when file ends with .wav; otherwise still pass as LINEAR16.
				req := &voicepb.TranscribeAudioRequest{
					Audio: &voicepb.AudioBlob{
						Data:         data,
						Encoding:     voicepb.AudioEncoding_AUDIO_ENCODING_LINEAR16,
						SampleRateHz: int32(voiceSampleRate),
						Channels:     int32(voiceChannels),
					},
					HintLanguage: voiceLanguage,
				}
				resp, err := vclient.TranscribeAudio(ctx, req)
				if err != nil {
					return err
				}
				fmt.Println(strings.TrimSpace(resp.GetTranscript()))
				return nil
			}(); err == nil {
				return nil
			}
			addr := fmt.Sprintf("%s:%d", viper.GetString("ORCHESTRATOR_HOST"), config.OrchestratorPortInt())
			if viper.GetString("ORCHESTRATOR_HOST") == "" {
				addr = fmt.Sprintf("localhost:%d", config.OrchestratorPortInt())
			}
			conn, err := dialOrchestrator(addr)
			if err != nil {
				return err
			}
			defer func() { _ = conn.Close() }()
			client := pb.NewLLMServiceClient(conn)
			ctx := context.Background()
			if voiceTimeout > 0 {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, time.Duration(voiceTimeout)*time.Second)
				defer cancel()
			}
			req := &pb.TranscribeRequest{
				AudioPath:  args[0],
				Language:   voiceLanguage,
				Prompt:     voicePrompt,
				SampleRate: int32(voiceSampleRate),
				Channels:   int32(voiceChannels),
			}
			resp, err := client.Transcribe(ctx, req)
			if err != nil {
				return err
			}
			fmt.Println(strings.TrimSpace(resp.GetTranscript()))
			if segs := resp.GetSegments(); len(segs) > 0 {
				for _, seg := range segs {
					fmt.Printf("[%05.2f-%05.2f] %s\n", seg.GetStart(), seg.GetEnd(), seg.GetText())
				}
			}
			return nil
		},
	}
	voiceTranscribeCmd.Flags().StringVar(&voiceLanguage, "lang", "", "language hint (e.g. en)")
	voiceTranscribeCmd.Flags().StringVar(&voicePrompt, "prompt", "", "optional initial prompt to steer transcription")
	voiceTranscribeCmd.Flags().IntVar(&voiceSampleRate, "sample-rate", 0, "override sample rate (Hz)")
	voiceTranscribeCmd.Flags().IntVar(&voiceChannels, "channels", 0, "override channel count")
	voiceTranscribeCmd.Flags().IntVar(&voiceTimeout, "timeout", 90, "timeout in seconds")
	voiceCmd.AddCommand(voiceStatusCmd, voiceTranscribeCmd)
	rootCmd.AddCommand(voiceCmd)

	// ask command
	var askTranslate bool
	var askTimeout int
	var askSession string
	var askTopK int
	var askShowDocs bool
	var askShowHistory bool
	var askDisableHUD bool
	var askRaw bool
	askCmd := &cobra.Command{Use: "ask", Short: "Ask the orchestrator a question", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := config.LoadAll(); err != nil {
				return err
			}
			ensureAskDefaults()
			addr := resolveOrchestratorAddr()
			conn, err := dialOrchestrator(addr)
			if err != nil {
				return err
			}
			defer func() {
				_ = conn.Close()
			}()

			ctx := context.Background()
			if askTimeout > 0 {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, time.Duration(askTimeout)*time.Second)
				defer cancel()
			}

			question := strings.TrimSpace(args[0])
			if question == "" {
				return fmt.Errorf("question must not be empty")
			}

			sessionID := strings.TrimSpace(askSession)
			if askRaw {
				client := pb.NewLLMServiceClient(conn)
				resp, err := client.Generate(ctx, &pb.GenerateRequest{Prompt: question, Translate: askTranslate, Role: "user"})
				if err != nil {
					return err
				}
				fmt.Println(strings.TrimSpace(resp.GetOutputText()))
				return nil
			}

			orchClient := pb.NewOrchestratorClient(conn)
			var hudCtx context.Context
			var hudCancel context.CancelFunc
			var hudStop func()
			var hudMeta <-chan hudAnnounce
			clientID := ""
			if !askDisableHUD && term.IsTerminal(int(os.Stdout.Fd())) {
				clientID = uuid.NewString()
				hudCtx, hudCancel = context.WithCancel(context.Background())
				hudStop, hudMeta = startAskHUD(hudCtx, clientID)
				defer func() {
					if hudStop != nil {
						hudStop()
					}
					if hudCancel != nil {
						hudCancel()
					}
				}()
			}

			var streamCancel context.CancelFunc
			var streamOutcomeCh <-chan streamOutcome
			if hudMeta != nil {
				streamCtx, cancel := context.WithCancel(context.Background())
				streamCancel = cancel
				streamOutcomeCh = startTokenStream(streamCtx, hudMeta)
				defer func() {
					if streamCancel != nil {
						streamCancel()
					}
				}()
			}

			req := &pb.QueryRequest{QueryText: question}
			if sessionID != "" {
				req.SessionId = sessionID
			}
			if askTopK > 0 {
				req.TopK = int32(askTopK)
			}
			if askShowHistory && sessionID != "" {
				if err := printChatHistory(os.Stdout, sessionID); err != nil && !errors.Is(err, os.ErrNotExist) {
					return err
				}
			}
			if clientID != "" {
				md := metadata.New(map[string]string{"x-client-id": clientID})
				ctx = metadata.NewOutgoingContext(ctx, md)
			}

			resp, err := orchClient.Ask(ctx, req)
			if hudCancel != nil {
				hudCancel()
				hudCancel = nil
			}
			if streamCancel != nil {
				streamCancel()
				streamCancel = nil
			}
			if err != nil {
				return err
			}

			var streamedText string
			if streamOutcomeCh != nil {
				outcome := <-streamOutcomeCh
				if outcome.err != nil && !errors.Is(outcome.err, context.Canceled) {
					fmt.Fprintf(os.Stderr, "\n[ask] stream error: %v\n", outcome.err)
				}
				streamedText = outcome.text
			}

			answer := strings.TrimSpace(resp.GetAnswerText())
			if streamedText == "" {
				fmt.Println(answer)
			} else {
				trimmedStream := strings.TrimSpace(streamedText)
				trimmedAnswer := strings.TrimSpace(answer)
				if strings.HasPrefix(trimmedAnswer, trimmedStream) {
					remainder := strings.TrimPrefix(answer, streamedText)
					if strings.TrimSpace(remainder) != "" {
						if !strings.HasSuffix(streamedText, "\n") {
							fmt.Println()
						}
						fmt.Print(remainder)
						if !strings.HasSuffix(remainder, "\n") {
							fmt.Println()
						}
					} else if !strings.HasSuffix(streamedText, "\n") {
						fmt.Println()
					}
				} else {
					if !strings.HasSuffix(streamedText, "\n") {
						fmt.Println()
					}
					fmt.Println(answer)
				}
			}
			if askShowDocs {
				for idx, doc := range resp.GetRetrievedDocs() {
					fmt.Fprintf(os.Stderr, "[%d] %s\n", idx+1, strings.TrimSpace(doc.GetContent()))
				}
			}
			sessionUsed := sessionID
			if respSession := strings.TrimSpace(resp.GetSessionId()); respSession != "" {
				sessionUsed = respSession
				if sessionID != respSession && !quiet {
					fmt.Fprintf(os.Stderr, "session: %s\n", respSession)
				}
			}
			if sessionUsed != "" {
				if err := appendChatLog(sessionUsed, question, answer, resp.GetRetrievedDocs()); err != nil && !quiet {
					fmt.Fprintf(os.Stderr, "chat log: %v\n", err)
				}
			}
			return nil
		}}
	askCmd.Flags().BoolVar(&askTranslate, "translate", false, "translate prompt to English as fallback")
	askCmd.Flags().IntVar(&askTimeout, "timeout", 180, "timeout in seconds")
	askCmd.Flags().StringVar(&askSession, "session", defaultAskSessionID, "reuse a session for follow-up questions (leave empty for stateless mode)")
	askCmd.Flags().IntVar(&askTopK, "top-k", 0, "override number of retrieved documents when using --session")
	askCmd.Flags().BoolVar(&askShowDocs, "docs", false, "print retrieved context snippets to stderr")
	askCmd.Flags().BoolVar(&askShowHistory, "history", false, "print stored conversation history for the session before sending the question")
	askCmd.Flags().BoolVar(&askDisableHUD, "no-progress", false, "disable live job progress HUD")
	askCmd.Flags().BoolVar(&askRaw, "raw", false, "bypass orchestration and call the default LLM service directly")
	rootCmd.AddCommand(askCmd)

	// cline-bridge command
	var clineSession string
	var clineShowHistory bool = true
	var clineShowDocs bool = true
	clineCmd := &cobra.Command{Use: "cline", Short: "Integrations helpers", SilenceUsage: true}
	clineBridgeCmd := &cobra.Command{Use: "bridge", Short: "Read prompt from stdin/args and answer via orchestrator", Args: cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			prompt := strings.Join(args, " ")
			if strings.TrimSpace(prompt) == "" {
				if !term.IsTerminal(int(os.Stdin.Fd())) {
					bytes, err := io.ReadAll(os.Stdin)
					if err != nil {
						return err
					}
					prompt = string(bytes)
				}
			}
			prompt = strings.TrimSpace(prompt)
			if prompt == "" {
				return fmt.Errorf("no prompt provided; pass as argument or via stdin")
			}

			addr := resolveOrchestratorAddr()
			conn, err := dialOrchestrator(addr)
			if err != nil {
				return err
			}
			defer func() {
				_ = conn.Close()
			}()

			ctx := context.Background()
			orchClient := pb.NewOrchestratorClient(conn)
			req := &pb.QueryRequest{QueryText: prompt}
			sessionID := strings.TrimSpace(clineSession)
			if sessionID == "" {
				sessionID = "cline-default"
			}
			req.SessionId = sessionID
			if clineShowHistory {
				if err := printChatHistory(os.Stderr, sessionID); err != nil && !errors.Is(err, os.ErrNotExist) {
					return err
				}
			}
			resp, err := orchClient.Ask(ctx, req)
			if err != nil {
				return err
			}
			answer := strings.TrimSpace(resp.GetAnswerText())
			fmt.Fprintln(os.Stdout, answer)
			if clineShowDocs {
				for idx, doc := range resp.GetRetrievedDocs() {
					fmt.Fprintf(os.Stderr, "[%d] %s\n", idx+1, strings.TrimSpace(doc.GetContent()))
				}
			}
			if sessionID != "" {
				if err := appendChatLog(sessionID, prompt, answer, resp.GetRetrievedDocs()); err != nil && !quiet {
					fmt.Fprintf(os.Stderr, "chat log: %v\n", err)
				}
			}
			return nil
		}}
	clineBridgeCmd.Flags().StringVar(&clineSession, "session", "cline-default", "session identifier shared with Cline")
	clineBridgeCmd.Flags().BoolVar(&clineShowHistory, "history", true, "print stored JSONL history to stderr before answering")
	clineBridgeCmd.Flags().BoolVar(&clineShowDocs, "docs", true, "stream retrieved snippets to stderr")
	clineCmd.AddCommand(clineBridgeCmd)
	rootCmd.AddCommand(clineCmd)

	// self-check command
	selfCheckCmd := &cobra.Command{Use: "self-check", Short: "Verify Redis, Retriever and Orchestrator health",
		RunE: func(cmd *cobra.Command, args []string) error { return runSelfCheck() }}
	rootCmd.AddCommand(selfCheckCmd)

	// energy set-mode command
	var energyMode string
	energyCmd := &cobra.Command{Use: "energy", Short: "Energy policy helpers"}
	setModeCmd := &cobra.Command{Use: "mode", Short: "Set orchestrator energy mode (eco|balanced|performance)",
		RunE: func(cmd *cobra.Command, args []string) error {
			if energyMode == "" {
				return fmt.Errorf("--mode required (eco|balanced|performance)")
			}
			addr := fmt.Sprintf("%s:%d", viper.GetString("ORCHESTRATOR_HOST"), config.OrchestratorPortInt())
			if viper.GetString("ORCHESTRATOR_HOST") == "" {
				addr = fmt.Sprintf("localhost:%d", config.OrchestratorPortInt())
			}
			conn, err := dialOrchestrator(addr)
			if err != nil {
				return err
			}
			defer func() {
				_ = conn.Close()
			}()
			client := pb.NewLLMServiceClient(conn)
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			_, err = client.SetEnergyMode(ctx, &pb.SetEnergyModeRequest{Mode: energyMode})
			if err != nil {
				return err
			}
			fmt.Println("Energy mode set to:", energyMode)
			return nil
		}}
	setModeCmd.Flags().StringVar(&energyMode, "mode", "", "eco|balanced|performance")
	energyCmd.AddCommand(setModeCmd)

	// energy budget command: set global power budget via Honey Badger negotiator
	var energyBudget float64
	setBudgetCmd := &cobra.Command{Use: "budget", Short: "Set global power budget (watts-like units)",
		RunE: func(cmd *cobra.Command, args []string) error {
			if energyBudget <= 0 {
				return fmt.Errorf("--set must be > 0 (current: %v)", energyBudget)
			}
			addr := fmt.Sprintf("%s:%d", viper.GetString("ORCHESTRATOR_HOST"), config.OrchestratorPortInt())
			if viper.GetString("ORCHESTRATOR_HOST") == "" {
				addr = fmt.Sprintf("localhost:%d", config.OrchestratorPortInt())
			}
			conn, err := dialOrchestrator(addr)
			if err != nil {
				return err
			}
			defer func() {
				_ = conn.Close()
			}()
			hc := honeybadgerpb.NewHoneyNegotiatorClient(conn)
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			_, err = hc.UpdateBudget(ctx, &honeybadgerpb.UpdateBudgetRequest{Budget: energyBudget})
			if err != nil {
				return err
			}
			fmt.Println("Power budget set to:", energyBudget)
			return nil
		}}
	setBudgetCmd.Flags().Float64Var(&energyBudget, "set", 0, "budget value > 0 (e.g., watts-like units)")
	energyCmd.AddCommand(setBudgetCmd)
	rootCmd.AddCommand(energyCmd)

	// Wake-on-LAN helper
	var wolMAC, wolIP string
	wolCmd := &cobra.Command{Use: "wol", Short: "Wake a worker via orchestrator (magic packet)",
		RunE: func(cmd *cobra.Command, args []string) error {
			if wolMAC == "" || wolIP == "" {
				return fmt.Errorf("--mac and --ip required")
			}
			addr := fmt.Sprintf("%s:%d", viper.GetString("ORCHESTRATOR_HOST"), config.OrchestratorPortInt())
			if viper.GetString("ORCHESTRATOR_HOST") == "" {
				addr = fmt.Sprintf("localhost:%d", config.OrchestratorPortInt())
			}
			conn, err := dialOrchestrator(addr)
			if err != nil {
				return err
			}
			defer func() {
				_ = conn.Close()
			}()
			client := pb.NewLLMServiceClient(conn)
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			resp, err := client.WakeWorker(ctx, &pb.WakeWorkerRequest{Mac: wolMAC, Ip: wolIP})
			if err != nil {
				return err
			}
			if resp.GetAwake() {
				fmt.Println("Wake-on-LAN sent successfully")
			} else {
				fmt.Println("Wake-on-LAN may have failed")
			}
			return nil
		}}
	wolCmd.Flags().StringVar(&wolMAC, "mac", "", "worker MAC address")
	wolCmd.Flags().StringVar(&wolIP, "ip", "", "worker IP address")
	rootCmd.AddCommand(wolCmd)

	var stream bool
	var translateQuery bool = envBool("AUTO_TRANSLATE", true)
	var timeout time.Duration
	var promptCmd = &cobra.Command{
		Use:   "prompt <text>",
		Short: "Send a prompt to the orchestrator",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			prompt := args[0]
			addr := os.Getenv("ORCHESTRATOR_ADDR")
			if addr == "" {
				host := os.Getenv("ORCHESTRATOR_HOST")
				if host == "" {
					host = "localhost"
				}
				port := os.Getenv("ORCHESTRATOR_GRPC_PORT")
				if port == "" {
					port = "9000"
				}
				addr = host + ":" + port
			}
			keep := keepalive.ClientParameters{Time: 5 * time.Minute, Timeout: 20 * time.Second, PermitWithoutStream: true}
			opts, err := grpcDialOptionsWithKeepalive(addr, keep)
			if err != nil {
				return err
			}
			conn, err := grpc.NewClient(addr, opts...)
			if err != nil {
				return err
			}
			defer func() {
				_ = conn.Close()
			}()
			client := pb.NewLLMServiceClient(conn)
			ctx, cancel := context.WithTimeout(context.Background(), timeout)
			defer cancel()
			req := &pb.GenerateRequest{Prompt: prompt, Translate: translateQuery, Role: "user"}
			s, err := client.GenerateStream(ctx, req)
			if err != nil {
				return err
			}
			headers, err := s.Header()
			var stopStatus func()
			stopStatus = func() {}
			if err == nil {
				if vals := headers.Get("flux-job-id"); len(vals) > 0 {
					jobID := vals[0]
					if jobID != "" && !quiet {
						fmt.Fprintf(os.Stderr, "Job ID: %s\n", jobID)
					}
					if cancelWatch, werr := startStatusPrinter(jobID, quiet || askDisableHUD); werr != nil {
						if !quiet {
							fmt.Fprintf(os.Stderr, "status watcher disabled: %v\n", werr)
						}
					} else {
						stopStatus = cancelWatch
					}
				}
			} else if !quiet {
				fmt.Fprintf(os.Stderr, "could not read job metadata: %v\n", err)
			}
			var builder strings.Builder
			for {
				res, err := s.Recv()
				if errors.Is(err, io.EOF) {
					break
				}
				if err != nil {
					stopStatus()
					return err
				}
				chunk := res.GetOutputText()
				if stream {
					if chunk != "" {
						fmt.Print(chunk)
					}
				} else {
					builder.WriteString(chunk)
				}
				if res.GetEos() {
					break
				}
			}
			stopStatus()
			if stream {
				fmt.Println()
			} else {
				fmt.Println(builder.String())
			}
			return nil
		},
	}
	promptCmd.Flags().BoolVar(&stream, "stream", false, "stream tokens as they arrive")
	promptCmd.Flags().BoolVar(&translateQuery, "translate", translateQuery, "translate query before retrieval")
	promptCmd.Flags().DurationVar(&timeout, "timeout", config.ClientTimeout(), "request timeout")
	rootCmd.AddCommand(promptCmd)

	// status: subscribe to Redis status:<job_id> pub/sub and print compact updates
	var statusCmd = &cobra.Command{
		Use:   "status <job_id>",
		Short: "Watch job status via Redis Pub/Sub",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			jobID := strings.TrimSpace(args[0])
			if jobID == "" {
				return fmt.Errorf("job_id required")
			}
			if err := config.LoadAll(); err != nil {
				return err
			}
			rdb := redis.NewClient(&redis.Options{
				Addr:        config.RedisAddr(),
				Password:    os.Getenv("REDIS_PASSWORD"),
				PoolSize:    config.RedisPoolSize(),
				PoolTimeout: config.RedisPoolTimeout(),
			})
			defer rdb.Close()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			initCtx, initCancel := context.WithTimeout(ctx, config.RedisPubSubTimeout())
			if hash, err := rdb.HGetAll(initCtx, "job_status:"+jobID).Result(); err == nil && len(hash) > 0 {
				if line := formatStatusHash(hash); line != "" {
					fmt.Println(line)
				}
			}
			initCancel()
			sub := rdb.Subscribe(ctx, "status:"+jobID)
			defer sub.Close()
			// Confirm subscription before reading the channel
			if _, err := sub.Receive(ctx); err != nil {
				return err
			}
			fmt.Fprintf(os.Stderr, "Subscribed to status:%s\n", jobID)
			ch := sub.Channel()
			for msg := range ch {
				line := strings.TrimSpace(msg.Payload)
				ev, err := decodeStatusPayload(line)
				if err != nil {
					if line != "" {
						fmt.Println(line)
					}
					continue
				}
				fmt.Println(formatStatusEvent(ev))
			}
			return nil
		},
	}
	rootCmd.AddCommand(statusCmd)

	var registry string
	var checkHeader bool
	var pullCmd = &cobra.Command{
		Use:    "pull <source> [dest]",
		Short:  "Download a GGUF model via HTTP (experimental)",
		Hidden: true,
		Args:   cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			src := args[0]
			dest := filepath.Base(src)
			if len(args) > 1 {
				dest = args[1]
			}
			want, _ := cmd.Flags().GetString("sha256")
			var progressFn func(int64, int64)
			if !quiet {
				progressFn = func(n, total int64) {
					if total > 0 {
						pct := int(float64(n) * 100 / float64(total))
						_, _ = fmt.Fprintf(os.Stdout, "\r%3d%%", pct)
						if n >= total {
							fmt.Println()
						}
					}
				}
			}
			digest, err := modelpull.Pull(src, dest, registry, want, checkHeader, progressFn)
			if err != nil {
				return err
			}
			fmt.Println("saved to", dest)
			fmt.Println("sha256", digest)
			return nil
		},
	}
	pullCmd.Flags().String("sha256", "", "expected SHA256 of the file")
	pullCmd.Flags().StringVar(&registry, "registry", os.Getenv("MODEL_REGISTRY"), "model registry base URL")
	pullCmd.Flags().BoolVar(&checkHeader, "verify-header", false, "validate GGUF header")
	rootCmd.AddCommand(pullCmd)

	modelCmd := &cobra.Command{Use: "model", Short: "Manage GGUF models"}
	modelDir := config.ModelCacheDir()
	modelPull := &cobra.Command{
		Use:   "pull [id]",
		Short: "Download model from HuggingFace or URL",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			info, err := model.Pull(cmd.Context(), args[0], modelDir)
			if err != nil {
				return err
			}
			fmt.Printf("%s %s\n", info.File, info.SHA256)
			return nil
		},
	}
	modelList := &cobra.Command{
		Use:   "list",
		Short: "List downloaded models",
		RunE: func(cmd *cobra.Command, args []string) error {
			infos, err := model.List(modelDir)
			if err != nil {
				return err
			}
			for _, i := range infos {
				fmt.Printf("%s %s\n", i.File, i.SHA256)
			}
			return nil
		},
	}
	modelRemove := &cobra.Command{
		Use:   "remove [file]",
		Short: "Remove model file",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return model.Remove(modelDir, args[0])
		},
	}

	// model ensure: ensure env-configured models exist locally (download if needed)
	var ensureVerify bool
	modelEnsure := &cobra.Command{
		Use:   "ensure",
		Short: "Ensure models from .env or MODELS_FILE exist locally",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := config.LoadAll(); err != nil {
				return err
			}
			mods, err := modelupdate.Load()
			if err != nil {
				return err
			}
			if len(mods) == 0 {
				return fmt.Errorf("no models configured; set SMALL_MODEL_REPO/BIG_MODEL_REPO or MODELS_FILE")
			}
			sts := modelupdate.EnsureAll(mods, viper.GetString("MODEL_REGISTRY"), ensureVerify || viper.GetBool("VERIFY_MODEL_HEADER"))
			failed := []string{}
			for p, st := range sts {
				if st.Error != "" {
					failed = append(failed, fmt.Sprintf("%s: %s", p, st.Error))
				}
			}
			if len(failed) > 0 {
				return fmt.Errorf("model ensure failed:\n%s", strings.Join(failed, "\n"))
			}
			return nil
		},
	}
	modelEnsure.Flags().BoolVar(&ensureVerify, "verify-header", false, "validate GGUF headers of existing/downloaded models")
	var envDownload bool
	modelEnv := &cobra.Command{
		Use:   "env",
		Short: "Manage models defined in .env (use --download to fetch)",
		RunE: func(cmd *cobra.Command, args []string) error {
			extraArgs := []string{}
			if envDownload {
				extraArgs = append(extraArgs, "--download")
			}
			p, err := startGoProcess("./cmd/download_models_env", nil, debug, extraArgs...)
			if err != nil {
				return err
			}
			return <-p.done
		},
	}
	modelEnv.Flags().BoolVar(&envDownload, "download", false, "download configured weights")
	var setupDownload bool
	modelSetup := &cobra.Command{
		Use:   "setup",
		Short: "Run interactive setup and optionally fetch weights",
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := startGoProcess("./cmd/model_setup", nil, debug)
			if err != nil {
				return err
			}
			if err := <-p.done; err != nil {
				return err
			}
			if !setupDownload {
				return nil
			}
			p, err = startGoProcess("./cmd/download_models_env", nil, debug)
			if err != nil {
				return err
			}
			return <-p.done
		},
	}
	modelSetup.Flags().BoolVar(&setupDownload, "download", false, "download models after setup")
	modelCmd.AddCommand(modelPull, modelList, modelRemove, modelEnv, modelSetup, modelEnsure)
	rootCmd.AddCommand(modelCmd)

	// env helpers
	envCmd := &cobra.Command{Use: "env", Short: "Environment helpers"}
	envCmd.AddCommand(envShowCmd)
	envExampleCmd := &cobra.Command{Use: "example", Short: "Write/update .env.local.example",
		RunE: func(cmd *cobra.Command, args []string) error {
			content := `# Local overrides for Fluxibri (.env.local)
# This file overlays .env when present. Copy to .env.local and edit.

# Roles & topology
FLUXIBRI_ROLE=single              # single|controller|workers
FLUXIBRI_CONTROLLER=              # controller host (workers only), e.g., 100.64.0.10

# Ports
LLAMA_SERVER_HOST_PORT=8081       # host port for llama_server (mapped to container 8080)
API_PORT=8100
ORCHESTRATOR_GRPC_PORT=9000
RETRIEVER_HOST_PORT=9001          # used when EXPOSE_RETRIEVER=1

# Retriever backend
CTX_STORE=warp                    # warp|memvid|redissearch

# Model cache
MODEL_CACHE="$HOME/fluxibri-models"

# Redis auth (optional)
REDIS_PASSWORD=

# Expose retriever to host (compose override)
EXPOSE_RETRIEVER=0                # 1 to expose retriever on host

# Up behavior
FLUXIBRI_NONINTERACTIVE=0         # 1 to skip prompts in 'up'
`
			return os.WriteFile(".env.local.example", []byte(content), 0o644)
		}}
	envCmd.AddCommand(envExampleCmd)
	var envExportAll bool
	var envExportRedact bool
	envExportCmd := &cobra.Command{Use: "export", Short: "Print merged environment as shell exports",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := config.LoadAll(); err != nil {
				return err
			}
			keys, fallbacks, err := envExportSnapshot()
			if err != nil {
				return err
			}
			lines := formatEnvExports(keys, fallbacks, envExportAll, envExportRedact)
			for _, line := range lines {
				fmt.Println(line)
			}
			return nil
		},
	}
	envExportCmd.Flags().BoolVar(&envExportAll, "all", false, "include empty values (by default they are omitted)")
	envExportCmd.Flags().BoolVar(&envExportRedact, "redact", false, "redact secrets like tokens/passwords in values")
	envCmd.AddCommand(envExportCmd)
	var outJSON bool
	var fixDryRun bool
	envFixCmd := &cobra.Command{Use: "fix", Short: "Normalize and persist env to .env.local",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := config.LoadAll(); err != nil {
				return err
			}
			keys := []string{"FLUXIBRI_ROLE", "FLUXIBRI_CONTROLLER", "CTX_STORE", "MODEL_CACHE", "LLAMA_SERVER_HOST_PORT", "API_PORT", "ORCHESTRATOR_GRPC_PORT", "RETRIEVER_HOST_PORT", "REGISTRY_PORT", "REDIS_PORT", "EXPOSE_RETRIEVER", "FLUXIBRI_NONINTERACTIVE"}
			vars := map[string]string{}
			for _, k := range keys {
				vars[k] = os.Getenv(k)
			}
			// Keep a copy for diff
			orig := map[string]string{}
			for k, v := range vars {
				orig[k] = v
			}
			if err := config.ValidateVars(vars); err != nil {
				if outJSON {
					b, _ := json.Marshal(map[string]any{"ok": false, "error": err.Error()})
					fmt.Println(string(b))
					return nil
				}
				return err
			}
			changes := map[string][2]string{}
			for k, v := range vars {
				if v != orig[k] {
					changes[k] = [2]string{orig[k], v}
				}
			}
			if outJSON {
				res := map[string]any{"ok": true, "changes": changes}
				fmt.Println(string(mustJSON(res)))
				if fixDryRun {
					return nil
				}
			} else {
				if len(changes) == 0 {
					fmt.Println("No changes needed.")
					return nil
				}
				fmt.Println("Planned changes:")
				for k, ch := range changes {
					fmt.Printf("  %s: %q -> %q\n", k, ch[0], ch[1])
				}
				if fixDryRun {
					fmt.Println("Dry-run: no changes written.")
					return nil
				}
			}
			// write to .env.local
			varsLocal, err := godotenv.Read(".env.local")
			if err != nil {
				if !os.IsNotExist(err) {
					return err
				}
				varsLocal = map[string]string{}
			}
			for k, ch := range changes {
				varsLocal[k] = ch[1]
			}
			if err := godotenv.Write(varsLocal, ".env.local"); err != nil {
				return err
			}
			if !outJSON {
				fmt.Println("Wrote changes to .env.local")
			}
			return nil
		}}
	envFixCmd.Flags().BoolVar(&fixDryRun, "dry-run", false, "only print changes, do not write")
	envFixCmd.Flags().BoolVar(&outJSON, "json", false, "output JSON result")
	envCmd.AddCommand(envFixCmd)
	envValidateCmd := &cobra.Command{Use: "validate", Short: "Validate merged .env/.env.local",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := config.LoadAll(); err != nil {
				return err
			}
			// collect a snapshot of known keys
			keys := []string{"FLUXIBRI_ROLE", "FLUXIBRI_CONTROLLER", "CTX_STORE", "MODEL_CACHE", "LLAMA_SERVER_HOST_PORT", "API_PORT", "ORCHESTRATOR_GRPC_PORT", "RETRIEVER_HOST_PORT", "REGISTRY_PORT", "REDIS_PORT", "EXPOSE_RETRIEVER", "FLUXIBRI_NONINTERACTIVE"}
			vars := map[string]string{}
			for _, k := range keys {
				vars[k] = os.Getenv(k)
			}
			// Keep a copy for diff
			orig := map[string]string{}
			for k, v := range vars {
				orig[k] = v
			}
			if err := config.ValidateVars(vars); err != nil {
				if outJSON {
					b, _ := json.Marshal(map[string]any{"ok": false, "error": err.Error()})
					fmt.Println(string(b))
					return nil
				}
				return err
			}
			if outJSON {
				changes := map[string][2]string{}
				for k, v := range vars {
					if v != orig[k] {
						changes[k] = [2]string{orig[k], v}
					}
				}
				b, _ := json.Marshal(map[string]any{"ok": true, "normalized": vars, "changes": changes})
				fmt.Println(string(b))
			} else {
				fmt.Println("Environment OK")
			}
			return nil
		}}
	envValidateCmd.Flags().BoolVar(&outJSON, "json", false, "output JSON result")
	envCmd.AddCommand(envValidateCmd)
	rootCmd.AddCommand(envCmd)

	// up command: TUI picker by default; optional preflight/quick modes streamline startup
	var upVerbose bool
	var upNonInteractive bool
	var upQuick bool
	var upPreflight bool
	var upPreflightOnly bool
	var upBuild bool
	var upRole string
	var upController string
	var upPlatforms string
	upCmd := &cobra.Command{Use: "up", Short: "Launch the Fluxibri TUI for managing the dev stack",
		RunE: func(cmd *cobra.Command, args []string) error {
			roleState := strings.TrimSpace(upRole)
			controllerState := strings.TrimSpace(upController)
			platformsState := strings.TrimSpace(upPlatforms)
			if upPreflightOnly {
				upPreflight = true
			}
			// Build images first if requested
			if upBuild {
				if upVerbose {
					fmt.Println("[up] Building stack images...")
				}
				if err := ensureStackImages(upVerbose, roleState, controllerState, platformsState); err != nil {
					return fmt.Errorf("build failed: %w", err)
				}
			}
			if upPreflight {
				if err := runTUIPreflight(); err != nil {
					return err
				}
				if upPreflightOnly {
					return nil
				}
			}
			if upQuick {
				_, _, _, err := runQuickUpAction(true, upVerbose, roleState, controllerState, platformsState)
				return err
			}
			if upNonInteractive {
				_, _, _, err := runQuickUpAction(true, upVerbose, roleState, controllerState, platformsState)
				return err
			}
			for {
				choice, err := runUpTUI()
				if err != nil {
					return err
				}
				switch choice {
				case actionStartStack:
					nRole, nCtl, nPlats, qErr := runQuickUpAction(false, upVerbose, roleState, controllerState, platformsState)
					if qErr != nil {
						return qErr
					}
					roleState, controllerState, platformsState = nRole, nCtl, nPlats
					continue
				case actionMonitor:
					if err := runMonitorTUI(); err != nil {
						return err
					}
					continue
				case actionLogs:
					if err := runLogsViewerTUI(); err != nil {
						return err
					}
					continue
				case actionDoctor:
					if err := runDoctorInteractiveTUI(); err != nil {
						return err
					}
					continue
				case actionWarpIngest:
					if err := runWarpIngestTUI(); err != nil {
						return err
					}
					continue
				case actionMultiNode:
					if err := runMultiNodeOpsTUI(); err != nil {
						return err
					}
					continue
				case actionConfigure:
					if err := runConfigTUI(); err != nil {
						return err
					}
					continue
				case actionExit, actionNone:
					return nil
				}
			}
		},
	}
	upCmd.Flags().BoolVarP(&upVerbose, "verbose", "v", false, "verbose output")
	upCmd.Flags().BoolVar(&upNonInteractive, "non-interactive", false, "disable TUI and run headless")
	upCmd.Flags().BoolVar(&upQuick, "quick", false, "run Quick Up directly without showing the menu")
	upCmd.Flags().BoolVar(&upPreflight, "preflight", false, "run TUI preflight before launching the menu")
	upCmd.Flags().BoolVar(&upPreflightOnly, "preflight-only", false, "run TUI preflight and exit")
	upCmd.Flags().BoolVar(&upBuild, "build", false, "build Docker images before starting the stack")
	upCmd.Flags().StringVar(&upRole, "role", "", "node role: single|controller|workers")
	upCmd.Flags().StringVar(&upController, "controller", "", "controller host or Tailscale IP (workers role)")
	upCmd.Flags().StringVar(&upPlatforms, "platform", "", "build platforms, comma-separated (host platform is always included)")
	rootCmd.AddCommand(upCmd)

	// API bridge commands
	apiCmd := &cobra.Command{Use: "api", Short: "Interact with OpenAI bridge"}
	apiServerCmd := &cobra.Command{
		Use:   "server",
		Short: "Run the OpenAI-compatible API server",
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := startGoProcess("./cmd/api_server", nil, debug)
			if err != nil {
				return err
			}
			port := os.Getenv("API_PORT")
			if port == "" {
				port = "8100"
			}
			if err := waitForPort("localhost:"+port, 10*time.Second); err != nil {
				stopProcess(p)
				return err
			}
			sig := make(chan os.Signal, 1)
			signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
			<-sig
			stopProcess(p)
			return nil
		},
	}

	var chatStream bool
	apiChatCmd := &cobra.Command{
		Use:   "chat <text>",
		Short: "Send a chat prompt via the API server",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			port := os.Getenv("API_PORT")
			if port == "" {
				port = "8100"
			}
			url := "http://localhost:" + port + "/v1/chat/completions"
			body := map[string]any{"messages": []map[string]string{{"role": "user", "content": args[0]}}, "stream": chatStream}
			data, _ := json.Marshal(body)
			req, err := http.NewRequest("POST", url, bytes.NewReader(data))
			if err != nil {
				return err
			}
			req.Header.Set("Content-Type", "application/json")
			client := &http.Client{}
			resp, err := client.Do(req)
			if err != nil {
				return err
			}
			defer resp.Body.Close()
			if chatStream {
				// surface HTTP errors in stream mode instead of failing silently
				if resp.StatusCode != http.StatusOK {
					b, _ := io.ReadAll(resp.Body)
					if len(b) == 0 {
						return fmt.Errorf("stream request failed: %s", resp.Status)
					}
					return fmt.Errorf("stream request failed: %s: %s", resp.Status, strings.TrimSpace(string(b)))
				}
				scanner := bufio.NewScanner(resp.Body)
				// increase max token size to handle larger SSE payloads safely
				buf := make([]byte, 0, 64*1024)
				scanner.Buffer(buf, 2*1024*1024)
				for scanner.Scan() {
					line := strings.TrimPrefix(scanner.Text(), "data: ")
					if line == "[DONE]" {
						fmt.Println()
						break
					}
					if line == "" {
						continue
					}
					var m struct {
						Choices []struct {
							Delta struct {
								Content string `json:"content"`
							} `json:"delta"`
						} `json:"choices"`
					}
					if err := json.Unmarshal([]byte(line), &m); err == nil && len(m.Choices) > 0 {
						fmt.Print(m.Choices[0].Delta.Content)
					}
				}
				return scanner.Err()
			}
			var m struct {
				Choices []struct {
					Message struct {
						Content string `json:"content"`
					} `json:"message"`
				} `json:"choices"`
			}
			if err := json.NewDecoder(resp.Body).Decode(&m); err != nil {
				return err
			}
			if len(m.Choices) > 0 {
				fmt.Println(m.Choices[0].Message.Content)
			}
			return nil
		},
	}
	apiChatCmd.Flags().BoolVar(&chatStream, "stream", false, "stream tokens as they arrive")
	apiCmd.AddCommand(apiServerCmd, apiChatCmd)
	rootCmd.AddCommand(apiCmd)

	if err := rootCmd.Execute(); err != nil {
		return err
	}
	return nil
}

func envExportSnapshot() ([]string, map[string]string, error) {
	keys := make(map[string]struct{})
	fallbacks := make(map[string]string)
	for _, k := range binaryEnvKeys {
		keys[k] = struct{}{}
	}
	for _, path := range []string{".env", ".env.local", ".env.dev"} {
		envMap, err := godotenv.Read(path)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return nil, nil, err
		}
		for k, v := range envMap {
			keys[k] = struct{}{}
			fallbacks[k] = v
		}
	}
	ordered := make([]string, 0, len(keys))
	for k := range keys {
		ordered = append(ordered, k)
	}
	sort.Strings(ordered)
	return ordered, fallbacks, nil
}

func formatEnvExports(keys []string, fallbacks map[string]string, includeEmpty, redact bool) []string {
	lines := make([]string, 0, len(keys))
	for _, k := range keys {
		if v, ok := os.LookupEnv(k); ok {
			if !includeEmpty && strings.TrimSpace(v) == "" {
				continue
			}
			lines = append(lines, fmt.Sprintf("export %s=%s", k, shellQuote(maybeRedact(k, v, redact))))
			continue
		}
		if v, ok := fallbacks[k]; ok {
			// Skip placeholder comment-like values from .env files
			if strings.TrimSpace(v) == "" || strings.HasPrefix(strings.TrimSpace(v), "#") {
				continue
			}
			if !includeEmpty && strings.TrimSpace(v) == "" {
				continue
			}
			lines = append(lines, fmt.Sprintf("export %s=%s", k, shellQuote(maybeRedact(k, v, redact))))
		}
	}
	return lines
}

func shellQuote(value string) string {
	if value == "" {
		return "''"
	}
	return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'"
}

func maybeRedact(key, value string, redact bool) string {
	if !redact {
		return value
	}
	// Redact common secret-like keys but keep file paths (CERT_FILE/KEY_FILE) visible
	upper := strings.ToUpper(key)
	if strings.Contains(upper, "TOKEN") || strings.Contains(upper, "PASSWORD") || (strings.Contains(upper, "KEY") && !strings.Contains(upper, "_KEY_FILE")) || strings.Contains(upper, "SECRET") {
		if value == "" {
			return value
		}
		return "********"
	}
	return value
}

func main() {
	if err := RunE(); err != nil {
		logging.Logger.Sugar().Fatal(err)
	}
}
func mustJSON(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}

// devUpState persists PIDs/ports so 'dev-down' can stop a previous run.
type devUpState struct {
	StartedAt             time.Time      `json:"started_at"`
	EnergyMode            string         `json:"energy_mode"`
	PIDs                  map[string]int `json:"pids"`
	Ports                 map[string]int `json:"ports"`
	RedisContainerStarted bool           `json:"redis_container_started"`
	RedisContainerName    string         `json:"redis_container_name"`
}

func statePath() string {
	_ = os.MkdirAll("logs", 0o755)
	return filepath.Join("logs", "devup_state.json")
}

func writeDevUpState(st devUpState) {
	f, err := os.Create(statePath())
	if err != nil {
		return
	}
	defer func() {
		_ = f.Close()
	}()
	enc := json.NewEncoder(f)
	_ = enc.Encode(st)
}

func readDevUpState() (devUpState, error) {
	var st devUpState
	b, err := os.ReadFile(statePath())
	if err != nil {
		return st, err
	}
	err = json.Unmarshal(b, &st)
	return st, err
}

func removeDevUpState() { _ = os.Remove(statePath()) }

func pidAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	p, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	// Signal 0: on Unix checks existence
	return p.Signal(syscall.Signal(0)) == nil
}

func killPIDGracefully(name string, pid int, timeout time.Duration) error {
	if pid <= 0 {
		return nil
	}
	p, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	_ = p.Signal(syscall.SIGTERM)
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if !pidAlive(pid) {
			removePIDFile(pidFilePath(name))
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	_ = p.Kill()
	if !pidAlive(pid) {
		removePIDFile(pidFilePath(name))
		return nil
	}
	return fmt.Errorf("%s (pid=%d) did not exit", name, pid)
}

func pidFileEntries() map[string]int {
	entries := make(map[string]int)
	dirEntries, err := os.ReadDir(pidDir())
	if err != nil {
		return entries
	}
	for _, entry := range dirEntries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasSuffix(name, ".pid") {
			continue
		}
		path := filepath.Join(pidDir(), name)
		b, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
		if err != nil || pid <= 0 {
			continue
		}
		service := strings.TrimSuffix(name, ".pid")
		entries[service] = pid
	}
	return entries
}

func mergePIDFiles(st devUpState) devUpState {
	if st.PIDs == nil {
		st.PIDs = make(map[string]int)
	}
	for name, pid := range pidFileEntries() {
		if pid <= 0 {
			continue
		}
		if existing, ok := st.PIDs[name]; ok && pidAlive(existing) {
			continue
		}
		st.PIDs[name] = pid
	}
	return st
}

func dockerContainerStatus(name string) (string, error) {
	if name == "" {
		return "", fmt.Errorf("container name empty")
	}
	if _, err := exec.LookPath("docker"); err != nil {
		return "", err
	}
	out, err := exec.Command("docker", "inspect", "-f", "{{.State.Status}}", name).Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func removeDockerContainer(name string) error {
	if name == "" {
		return nil
	}
	if _, err := exec.LookPath("docker"); err != nil {
		return err
	}
	cmd := exec.Command("docker", "rm", "-f", name)
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	return cmd.Run()
}

func activeStateEntries(st devUpState) []string {
	st = mergePIDFiles(st)
	order := []string{"api_server", "voice_service", "worker_small", "worker_micro", "worker_big", "orchestrator", "retriever", "phi_stub"}
	seen := map[string]struct{}{}
	entries := make([]string, 0, len(order)+1)
	for _, name := range order {
		pid := st.PIDs[name]
		if pidAlive(pid) {
			entries = append(entries, fmt.Sprintf("%s (pid=%d)", name, pid))
			seen[name] = struct{}{}
		}
	}
	for name, pid := range st.PIDs {
		if _, ok := seen[name]; ok {
			continue
		}
		if pidAlive(pid) {
			entries = append(entries, fmt.Sprintf("%s (pid=%d)", name, pid))
		}
	}
	if st.RedisContainerStarted && st.RedisContainerName != "" {
		if status, err := dockerContainerStatus(st.RedisContainerName); err == nil && status != "" {
			entries = append(entries, fmt.Sprintf("redis container '%s' (%s)", st.RedisContainerName, status))
		}
	}
	return entries
}

func stopDevUpState(st devUpState, out io.Writer) error {
	if out == nil {
		out = io.Discard
	}
	st = mergePIDFiles(st)
	var errs []string
	order := []string{"api_server", "voice_service", "worker_small", "worker_micro", "worker_big", "orchestrator", "retriever", "phi_stub"}
	for _, name := range order {
		pid := st.PIDs[name]
		if pid <= 0 || !pidAlive(pid) {
			continue
		}
		fmt.Fprintf(out, " - %s (pid=%d) … ", name, pid)
		if err := killPIDGracefully(name, pid, 2*time.Second); err != nil {
			fmt.Fprintf(out, "failed (%v)\n", err)
			errs = append(errs, fmt.Sprintf("%s: %v", name, err))
		} else {
			fmt.Fprintln(out, "stopped")
		}
	}
	if st.RedisContainerStarted && st.RedisContainerName != "" {
		if status, err := dockerContainerStatus(st.RedisContainerName); err == nil && status != "" {
			fmt.Fprintf(out, " - redis container '%s' … ", st.RedisContainerName)
			if err := removeDockerContainer(st.RedisContainerName); err != nil {
				fmt.Fprintf(out, "failed (%v)\n", err)
				errs = append(errs, fmt.Sprintf("redis container: %v", err))
			} else {
				fmt.Fprintln(out, "removed")
			}
		}
	}
	if len(errs) > 0 {
		return errors.New(strings.Join(errs, "; "))
	}
	return nil
}

func printVoiceStatus(w io.Writer, status voice.Status) {
	_, _ = fmt.Fprintf(w, "Ready: %t\n", status.Ready)
	if status.BinaryExec != "" {
		_, _ = fmt.Fprintf(w, "Binary: %s\n", status.BinaryExec)
	} else if status.BinaryPath != "" {
		_, _ = fmt.Fprintf(w, "Binary: %s\n", status.BinaryPath)
	}
	if status.BinaryVersion != "" {
		_, _ = fmt.Fprintf(w, "Binary version: %s\n", status.BinaryVersion)
	}
	if status.BinaryError != "" {
		_, _ = fmt.Fprintf(w, "Binary issue: %s\n", status.BinaryError)
	}
	if status.ModelPath != "" {
		_, _ = fmt.Fprintf(w, "Model: %s\n", status.ModelPath)
	}
	if status.ModelName != "" {
		_, _ = fmt.Fprintf(w, "Model name: %s\n", status.ModelName)
	}
	if status.ModelSize > 0 {
		_, _ = fmt.Fprintf(w, "Model size: %d bytes\n", status.ModelSize)
	}
	if status.ModelError != "" {
		_, _ = fmt.Fprintf(w, "Model issue: %s\n", status.ModelError)
	}
	if status.FFmpegPath != "" {
		_, _ = fmt.Fprintf(w, "FFmpeg: %s\n", status.FFmpegPath)
	}
	if status.FFmpegError != "" {
		_, _ = fmt.Fprintf(w, "FFmpeg issue: %s\n", status.FFmpegError)
	}
	if status.Threads > 0 {
		_, _ = fmt.Fprintf(w, "Threads: %d\n", status.Threads)
	}
	if status.Backend != "" {
		_, _ = fmt.Fprintf(w, "Transcriber backend: %s\n", status.Backend)
	}
	if status.Corrector != "" {
		_, _ = fmt.Fprintf(w, "Transcript corrector: %s\n", status.Corrector)
	}
	_, _ = fmt.Fprintf(w, "Sample rate: %d Hz\n", status.SampleRate)
	_, _ = fmt.Fprintf(w, "Channels: %d\n", status.Channels)
	if len(status.ExtraArgs) > 0 {
		_, _ = fmt.Fprintf(w, "Extra args: %s\n", strings.Join(status.ExtraArgs, " "))
	}
	if status.TempDir != "" {
		_, _ = fmt.Fprintf(w, "Temp dir: %s\n", status.TempDir)
	}
	if status.WakeSource != "" {
		if status.WakeKind != "" {
			_, _ = fmt.Fprintf(w, "Wake source: %s (%s)\n", status.WakeSource, status.WakeKind)
		} else {
			_, _ = fmt.Fprintf(w, "Wake source: %s\n", status.WakeSource)
		}
		if status.WakeLastUnix > 0 {
			_, _ = fmt.Fprintf(w, "Last wake: %s\n", time.Unix(status.WakeLastUnix, 0).Format(time.RFC3339))
		}
	} else {
		_, _ = fmt.Fprintf(w, "Wake source: disabled\n")
	}
	if issues := status.Issues(); len(issues) > 0 {
		_, _ = fmt.Fprintf(w, "Warnings: %s\n", strings.Join(issues, "; "))
	}
}

// testWebResearchCapability performs a test web search during startup to verify
// that the web research module is working properly and can connect to search providers.
func testWebResearchCapability() error {
	fmt.Println("🔍 Testing Web Research: Current search for Fluxibri News")

	// Resolve endpoint via config (env-backed), fallback to SEARXNG_ENDPOINT
	wro := config.WebResearchOptions()
	endpoint := strings.TrimSpace(wro.SearxEndpoint)
	if endpoint == "" {
		if env := strings.TrimSpace(os.Getenv("SEARXNG_ENDPOINT")); env != "" {
			endpoint = env
		}
	}
	if endpoint == "" {
		return fmt.Errorf("web research skipped: no SEARXNG endpoint configured")
	}
	if _, err := urlpkg.ParseRequestURI(endpoint); err != nil {
		return fmt.Errorf("invalid SEARXNG endpoint: %v", err)
	}

	// Build SearxNG provider (HTTP only, internal comms stay gRPC)
	// Use a redirect policy that rejects host changes or HTTPS→HTTP downgrades
	var ua = "FluxibriWebResearch/1.0 (+https://fluxibri.ai)"
	baseRT := http.DefaultTransport
	httpClient := &http.Client{
		Timeout: 8 * time.Second,
		Transport: rtFunc(func(req *http.Request) (*http.Response, error) {
			if req.Header.Get("User-Agent") == "" {
				req.Header.Set("User-Agent", ua)
			}
			return baseRT.RoundTrip(req)
		}),
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) == 0 {
				return nil
			}
			last := via[len(via)-1]
			// Prevent scheme downgrade
			if last.URL.Scheme == "https" && req.URL.Scheme != "https" {
				return http.ErrUseLastResponse
			}
			// Prevent redirects to a different host
			if !strings.EqualFold(req.URL.Host, last.URL.Host) {
				return http.ErrUseLastResponse
			}
			if len(via) >= 5 {
				return fmt.Errorf("too many redirects")
			}
			return nil
		},
	}
	prov := &wrsearx.Client{Endpoint: endpoint, APIKey: strings.TrimSpace(wro.SearxAPIKey), HTTP: httpClient}

	// We'll use short per-attempt timeouts below; no global ctx needed here
	// Build a list of candidates: configured endpoint, env fallbacks, then defaults
	uniq := func(list []string) []string {
		seen := make(map[string]struct{}, len(list))
		out := make([]string, 0, len(list))
		for _, s := range list {
			s = strings.TrimSpace(s)
			if s == "" {
				continue
			}
			if _, ok := seen[strings.ToLower(s)]; ok {
				continue
			}
			seen[strings.ToLower(s)] = struct{}{}
			out = append(out, s)
		}
		return out
	}
	candidates := []string{}
	if endpoint != "" {
		candidates = append(candidates, endpoint)
	}
	if envFB := strings.TrimSpace(os.Getenv("SEARXNG_FALLBACKS")); envFB != "" {
		for _, part := range strings.Split(envFB, ",") {
			candidates = append(candidates, part)
		}
	}
	// conservative defaults to keep demo resilient
	candidates = append(candidates,
		"https://searx.be/search",
		"https://searx.tiekoetter.com/search",
	)
	// Discovery from searx.space is enabled by default. Disable with SEARXNG_DISCOVER=0
	discoverEnv := strings.TrimSpace(os.Getenv("SEARXNG_DISCOVER"))
	discoverEnabled := true
	if discoverEnv != "" && (discoverEnv == "0" || strings.EqualFold(discoverEnv, "false")) {
		discoverEnabled = false
	}
	if discoverEnabled {
		if disco, err := discoverSearxSpace(6, 1500*time.Millisecond); err == nil && len(disco) > 0 {
			candidates = append(candidates, disco...)
		}
	}
	candidates = uniq(candidates)

	var results []wr.SearchResult
	var lastErr error
	for _, ep := range candidates {
		if _, perr := urlpkg.ParseRequestURI(ep); perr != nil {
			continue
		}
		prov.Endpoint = ep
		// keep attempts fast: 4s per try
		ctxTry, cancelTry := context.WithTimeout(context.Background(), 4*time.Second)
		// Always print the attempts in Dev Up to keep startup transparent
		fmt.Printf("[web-research] trying %s...\n", ep)
		results, lastErr = prov.Search(ctxTry, "Fluxibri AI news", wr.SearchOpts{
			Lang: "en", Country: "US", Freshness: "past_week", Count: 3, Vertical: "news",
		})
		cancelTry()
		if lastErr == nil {
			fmt.Printf("[web-research] success on %s\n", ep)
			endpoint = ep
			break
		}
		fmt.Printf("[web-research] failed on %s: %v\n", ep, lastErr)
		// on 429, try next quickly
		if strings.Contains(strings.ToLower(lastErr.Error()), "429") {
			continue
		}
	}
	if lastErr != nil {
		// Rate limits or timeouts are non-fatal for the startup demo
		low := strings.ToLower(lastErr.Error())
		if strings.Contains(low, "429") || strings.Contains(low, "deadline exceeded") || strings.Contains(low, "timeout") {
			fmt.Println("⚠ Web research demo skipped (rate-limited or timeout). Set SEARXNG_ENDPOINT or SEARXNG_FALLBACKS to a self-hosted instance.")
			return nil
		}
		return fmt.Errorf("web research provider error: %w", lastErr)
	}

	fmt.Printf("✅ Web Research Test: %s\n", endpoint)
	if len(results) == 0 {
		fmt.Println("📰 No recent results found.")
		return nil
	}

	// Print compact summary (no Warp/ranking/fetch involved)
	fmt.Println("📰 Top results:")
	n := 3
	if len(results) < n {
		n = len(results)
	}
	for i := 0; i < n; i++ {
		r := results[i]
		dom := func(u string) string {
			p, err := urlpkg.Parse(u)
			if err != nil || p.Host == "" {
				return u
			}
			return p.Host
		}(r.URL)
		var metaParts []string
		if r.Source != "" {
			metaParts = append(metaParts, r.Source)
		}
		if r.PublishedAt != nil {
			metaParts = append(metaParts, r.PublishedAt.Format("2006-01-02"))
		}
		meta := ""
		if len(metaParts) > 0 {
			meta = " [" + strings.Join(metaParts, " ") + "]"
		}
		title := strings.TrimSpace(r.Title)
		if title == "" {
			title = r.URL
		}
		fmt.Printf("• %s — %s%s\n", title, dom, meta)
	}
	return nil
}

// discoverSearxSpace fetches a small list of public SearxNG instances from searx.space
// and returns candidate search endpoints (base + "/search"). It filters for HTTPS
// and valid URLs. The function is best-effort and returns an empty list on error.
func discoverSearxSpace(limit int, timeout time.Duration) ([]string, error) {
	type instanceEntry struct {
		HTTP struct {
			StatusCode int `json:"status_code"`
		} `json:"http"`
		HTML struct {
			StatusCode int `json:"status_code"`
		} `json:"html"`
	}
	type disco struct {
		Instances map[string]instanceEntry `json:"instances"`
	}
	client := &http.Client{Timeout: timeout}
	req, err := http.NewRequest(http.MethodGet, "https://searx.space/data/instances.json", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("searx.space status %d", resp.StatusCode)
	}
	var d disco
	if err := json.NewDecoder(resp.Body).Decode(&d); err != nil {
		return nil, err
	}
	out := make([]string, 0, limit)
	for base, meta := range d.Instances {
		if len(out) >= limit {
			break
		}
		if !strings.HasPrefix(base, "https://") {
			continue
		}
		// quick sanity: prefer instances with HTTP 200 at least for the base
		if meta.HTTP.StatusCode != 200 && meta.HTML.StatusCode != 200 {
			continue
		}
		// Build search endpoint
		ep := base
		if !strings.HasSuffix(ep, "/") {
			ep += "/"
		}
		if !strings.HasSuffix(ep, "/search") {
			ep = strings.TrimSuffix(ep, "/") + "/search"
		}
		if _, err := urlpkg.ParseRequestURI(ep); err != nil {
			continue
		}
		out = append(out, ep)
	}
	return out, nil
}
