// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package commands

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/mfahsold/fluxibri_core/pkg/config"
	pb "github.com/mfahsold/fluxibri_core/proto/fluxibri/orchestrator"
	"github.com/redis/go-redis/v9"
	"github.com/spf13/cobra"
	"golang.org/x/term"
	"google.golang.org/grpc/metadata"
)

// NewAskCommand creates the ask command
func NewAskCommand() *cobra.Command {
	var askTranslate bool
	var askTimeout int
	var askSession string
	var askTopK int
	var askShowDocs bool
	var askShowHistory bool
	var askDisableHUD bool
	var askRaw bool

	askCmd := &cobra.Command{
		Use:   "ask",
		Short: "Ask the orchestrator a question",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := config.LoadAll(); err != nil {
				return err
			}
			EnsureAskDefaults()
			addr := ResolveOrchestratorAddr()
			conn, err := DialOrchestrator(addr)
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
				if err := PrintChatHistory(os.Stdout, sessionID); err != nil && !errors.Is(err, os.ErrNotExist) {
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
				if err := AppendChatLog(sessionUsed, question, answer, resp.GetRetrievedDocs()); err != nil && !quiet {
					fmt.Fprintf(os.Stderr, "chat log: %v\n", err)
				}
			}
			return nil
		}}

	askCmd.Flags().BoolVar(&askTranslate, "translate", false, "translate prompt to English as fallback")
	defaultTimeout := 600 // 10 minutes - allow full cascade completion
	if envTimeout := os.Getenv("ASK_TIMEOUT"); envTimeout != "" {
		if val, err := strconv.Atoi(envTimeout); err == nil && val > 0 {
			defaultTimeout = val
		}
	}
	askCmd.Flags().IntVar(&askTimeout, "timeout", defaultTimeout, "timeout in seconds (default from ASK_TIMEOUT env or 600s)")
	askCmd.Flags().StringVar(&askSession, "session", defaultAskSessionID, "reuse a session for follow-up questions (leave empty for stateless mode)")
	askCmd.Flags().IntVar(&askTopK, "top-k", 0, "override number of retrieved documents when using --session")
	askCmd.Flags().BoolVar(&askShowDocs, "docs", false, "print retrieved context snippets to stderr")
	askCmd.Flags().BoolVar(&askShowHistory, "history", false, "print stored conversation history for the session before sending the question")
	askCmd.Flags().BoolVar(&askDisableHUD, "no-progress", false, "disable live job progress HUD")
	askCmd.Flags().BoolVar(&askRaw, "raw", false, "bypass orchestration and call the default LLM service directly")

	return askCmd
}

// Shared types and functions from main.go
type hudAnnounce struct {
	JobID        string
	Node         string
	Queue        string
	AttemptJobID string
}

type streamOutcome struct {
	text string
	err  error
}

const defaultAskSessionID = ""

// statusEvent represents a decoded job status event from Redis pubsub.
type statusEvent struct {
	Timestamp string
	Event     string
	Fields    map[string]any
}

// statusHUD renders a live heads-up display of job progress and worker activity.
type statusHUD struct {
	jobID               string
	interactive         bool
	writer              io.Writer
	workers             map[string]*workerProgress
	lastLen             int
	active              bool
	contextReady        bool
	contextDocCount     int
	retrievedDocCount   int
	contextTokens       int
	contextChars        int
	warpMode            string
	warpDetail          string
	warpRefinement      int
	warpJoules          float64
	warpFallbackUsed    bool
	warpFallbackChain   string
	warpFallbackReasons string

	// Cascade tracking (NEW)
	cascadeComplexity  string
	cascadeCurrentTier string
	cascadeAttempts    int
	cascadeConfidence  float64
	cascadeEscalated   bool
}

// workerProgress tracks the state and metrics of a single worker processing a job.
type workerProgress struct {
	name    string
	queue   string
	tokens  int
	rate    float64
	elapsed time.Duration
	state   string
}

// decodeStatusPayload parses a JSON status event from a Redis message payload.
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

// newStatusHUD creates a new status HUD for the given job ID.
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

// handleEvent processes a status event and updates the HUD display.
// Returns true if the HUD should continue, false if the job is complete.
func (h *statusHUD) handleEvent(ev *statusEvent) bool {
	if h == nil || !h.active {
		return false
	}
	switch ev.Event {
	case "CASCADE_START":
		h.cascadeComplexity = stringField(ev.Fields["complexity"])
		h.cascadeCurrentTier = stringField(ev.Fields["initial_tier"])
		threshold, _ := floatField(ev.Fields["confidence_threshold"])
		timeoutSec, _ := intField(ev.Fields["timeout_sec"])
		fmt.Fprintf(h.writer, "🎯 Complexity: %s → tier: %s (threshold: %.2f, timeout: %ds)\n",
			h.cascadeComplexity, h.cascadeCurrentTier, threshold, timeoutSec)
		return true

	case "CASCADE_ATTEMPT":
		h.cascadeCurrentTier = stringField(ev.Fields["tier"])
		h.cascadeAttempts, _ = intField(ev.Fields["attempt"])
		timeoutSec, _ := intField(ev.Fields["timeout_sec"])
		hasPartial, _ := boolField(ev.Fields["has_partial_context"])
		partialMsg := ""
		if hasPartial {
			partialMsg = " [continuing from partial]"
		}
		fmt.Fprintf(h.writer, "🔄 Tier %s (attempt %d, %ds timeout)%s\n",
			h.cascadeCurrentTier, h.cascadeAttempts, timeoutSec, partialMsg)
		return true

	case "CASCADE_CONFIDENCE":
		tier := stringField(ev.Fields["tier"])
		h.cascadeConfidence, _ = floatField(ev.Fields["confidence"])
		threshold, _ := floatField(ev.Fields["threshold"])
		decision := stringField(ev.Fields["decision"])
		icon := "✓"
		if decision == "escalate" {
			icon = "↗"
		}
		fmt.Fprintf(h.writer, "%s Confidence: %.2f (threshold: %.2f) → %s [tier: %s]\n",
			icon, h.cascadeConfidence, threshold, decision, tier)
		return true

	case "CASCADE_ESCALATE":
		fromTier := stringField(ev.Fields["from_tier"])
		toTier := stringField(ev.Fields["to_tier"])
		reason := stringField(ev.Fields["reason"])
		h.cascadeEscalated = true
		fmt.Fprintf(h.writer, "↗️ Escalate %s → %s: %s\n", fromTier, toTier, reason)
		return true

	case "CASCADE_COMPLETE":
		finalTier := stringField(ev.Fields["final_tier"])
		attempts, _ := intField(ev.Fields["attempts"])
		latencyMs, _ := intField(ev.Fields["total_latency_ms"])
		finalConf, _ := floatField(ev.Fields["final_confidence"])
		escalated, _ := boolField(ev.Fields["escalated"])
		escalateMsg := ""
		if escalated {
			escalateMsg = " [escalated]"
		}
		fmt.Fprintf(h.writer, "✓ Final tier: %s (%d attempts, %dms total, confidence: %.2f)%s\n",
			finalTier, attempts, latencyMs, finalConf, escalateMsg)
		return true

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
		if used, ok := boolField(ev.Fields["warp_fallback_used"]); ok {
			h.warpFallbackUsed = used
		} else {
			h.warpFallbackUsed = false
		}
		h.warpFallbackChain = stringField(ev.Fields["warp_fallback_chain"])
		h.warpFallbackReasons = stringField(ev.Fields["warp_fallback_reasons"])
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

// Helper functions for status HUD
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
	if h.warpFallbackUsed {
		builder.WriteString(" fallback=")
		if h.warpFallbackChain != "" {
			builder.WriteString(h.warpFallbackChain)
		} else {
			builder.WriteString("active")
		}
		if h.warpFallbackReasons != "" {
			builder.WriteString(" {")
			builder.WriteString(h.warpFallbackReasons)
			builder.WriteString("}")
		}
	}
	return builder.String()
}

// Helper functions for field extraction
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

func boolField(v any) (bool, bool) {
	switch val := v.(type) {
	case bool:
		return val, true
	case string:
		if val == "" {
			return false, false
		}
		switch strings.ToLower(strings.TrimSpace(val)) {
		case "true", "1", "yes", "y", "on":
			return true, true
		case "false", "0", "no", "n", "off":
			return false, true
		default:
			return false, false
		}
	case json.Number:
		if i, err := val.Int64(); err == nil {
			return i != 0, true
		}
	case int:
		return val != 0, true
	case int32:
		return val != 0, true
	case int64:
		return val != 0, true
	}
	return false, false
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
	ansiRegexp := regexp.MustCompile(`\x1b\[[0-9;]*[A-Za-z]`)
	return ansiRegexp.ReplaceAllString(s, "")
}

func startAskHUD(ctx context.Context, clientID string) (func(), <-chan hudAnnounce) {
	metaCh := make(chan hudAnnounce, 4)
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
		Password:    config.RedisPassword(),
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

		annSub := rdb.Subscribe(ctx, "status-announce:"+clientID)
		defer annSub.Close()

		if _, err := annSub.Receive(ctx); err != nil {
			fmt.Fprintf(os.Stderr, "[ask] HUD subscription failed: %v\n", err)
			return
		}

		annCh := annSub.Channel()
		var (
			jobID       string
			targetNode  string
			targetQueue string
			hud         *statusHUD
			statusSub   *redis.PubSub
			statusCh    <-chan *redis.Message
			printed     bool
		)

		interactive := term.IsTerminal(int(os.Stdout.Fd()))

		for {
			select {
			case <-ctx.Done():
				if statusSub != nil {
					_ = statusSub.Close()
				}
				return
			case msg, ok := <-annCh:
				if !ok {
					annCh = nil
					if statusSub == nil {
						return
					}
					continue
				}
				payload := strings.TrimSpace(msg.Payload)
				if payload == "" {
					continue
				}
				var m map[string]any
				if json.Unmarshal([]byte(payload), &m) != nil {
					continue
				}
				if node, ok := m["node"].(string); ok {
					targetNode = strings.TrimSpace(node)
				}
				if q, ok := m["queue"].(string); ok {
					targetQueue = strings.TrimSpace(q)
				}
				attemptID := ""
				if a, ok := m["attempt_job_id"].(string); ok {
					attemptID = strings.TrimSpace(a)
				}
				if id, ok := m["job_id"].(string); ok && strings.TrimSpace(id) != "" {
					jobID = strings.TrimSpace(id)
				}
				if jobID == "" {
					continue
				}

				if !printed {
					notice := "[ask] job:" + jobID
					if targetNode != "" {
						notice += " node:" + targetNode
					}
					if targetQueue != "" {
						notice += " queue:" + targetQueue
					}
					fmt.Fprintln(os.Stderr, notice)
					printed = true
				}

				if hud == nil {
					statusSub = rdb.Subscribe(ctx, "status:"+jobID)
					if _, err := statusSub.Receive(ctx); err != nil {
						fmt.Fprintf(os.Stderr, "[ask] HUD stream subscription failed: %v\n", err)
						_ = statusSub.Close()
						statusSub = nil
						return
					}
					statusCh = statusSub.Channel()
					hud = newStatusHUD(jobID, interactive, os.Stderr)
				}

				ann := hudAnnounce{JobID: jobID, Node: targetNode, Queue: targetQueue, AttemptJobID: attemptID}
				select {
				case metaCh <- ann:
				default:
				}

			case msg, ok := <-statusCh:
				if !ok {
					if statusSub != nil {
						_ = statusSub.Close()
					}
					statusSub = nil
					statusCh = nil
					if annCh == nil {
						return
					}
					continue
				}
				ev, err := decodeStatusPayload(strings.TrimSpace(msg.Payload))
				if err != nil {
					continue
				}
				if !hud.handleEvent(ev) {
					if statusSub != nil {
						_ = statusSub.Close()
					}
					statusSub = nil
					statusCh = nil
					if annCh == nil {
						return
					}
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
		if err := config.LoadAll(); err != nil {
			out <- streamOutcome{err: err}
			return
		}
		rdb := redis.NewClient(&redis.Options{
			Addr:        config.RedisAddr(),
			Password:    config.RedisPassword(),
			PoolSize:    config.RedisPoolSize(),
			PoolTimeout: config.RedisPoolTimeout(),
		})
		defer rdb.Close()

		var builder strings.Builder
		var currentSub *redis.PubSub
		var currentCh <-chan *redis.Message
		var currentStream string

		for {
			select {
			case <-ctx.Done():
				if currentSub != nil {
					_ = currentSub.Close()
				}
				if ctx.Err() != context.Canceled {
					out <- streamOutcome{text: builder.String(), err: ctx.Err()}
				} else {
					out <- streamOutcome{text: builder.String(), err: context.Canceled}
				}
				return
			case meta, ok := <-metaCh:
				if !ok {
					metaCh = nil
					if currentSub == nil {
						out <- streamOutcome{text: builder.String()}
						return
					}
					continue
				}
				nextStream := strings.TrimSpace(meta.AttemptJobID)
				if nextStream == "" {
					nextStream = strings.TrimSpace(meta.JobID)
				}
				if nextStream == "" || nextStream == currentStream {
					continue
				}
				if currentSub != nil {
					_ = currentSub.Close()
					currentCh = nil
					currentSub = nil
				}
				sub := rdb.Subscribe(ctx, "stream:"+nextStream)
				if _, err := sub.Receive(ctx); err != nil {
					out <- streamOutcome{text: builder.String(), err: err}
					_ = sub.Close()
					return
				}
				currentSub = sub
				currentCh = sub.Channel()
				currentStream = nextStream
				if builder.Len() > 0 {
					fmt.Println()
				}
			case msg, ok := <-currentCh:
				if !ok {
					if currentSub != nil {
						_ = currentSub.Close()
					}
					currentSub = nil
					currentCh = nil
					if metaCh == nil {
						out <- streamOutcome{text: builder.String()}
						return
					}
					continue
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
