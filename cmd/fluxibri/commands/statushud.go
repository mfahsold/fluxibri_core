// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package commands

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/redis/go-redis/v9"
	"golang.org/x/term"
)

// ansiRegexp matches ANSI escape sequences for stripping from terminal output.
var ansiRegexp = regexp.MustCompile(`\x1b\[[0-9;]*[A-Za-z]`)

// statusEvent represents a decoded job status event from Redis pubsub.
type statusEvent struct {
	Timestamp string
	Event     string
	Fields    map[string]any
}

// StatusHUD Renders a live heads-up display of job progress and worker activity.
type StatusHUD struct {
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
	echoTokens          bool

	// Cascade tracking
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

// DecodeStatusPayload parses a JSON status event from a Redis message payload.
func DecodeStatusPayload(line string) (*statusEvent, error) {
	payload := strings.TrimSpace(line)
	if payload == "" {
		return nil, fmt.Errorf("empty payload")
	}
	var raw map[string]any
	if err := json.Unmarshal([]byte(payload), &raw); err != nil || len(raw) == 0 {
		return nil, fmt.Errorf("decode status: %w", err)
	}
	ev := &statusEvent{
		Timestamp: fmt.Sprint(raw["timestamp"]), // Changed from "ts" to match orchestrator
		Event:     strings.ToUpper(fmt.Sprint(raw["event"])),
		Fields:    make(map[string]any),
	}

	// Extract the nested "payload" object into ev.Fields
	if nestedPayload, ok := raw["payload"].(map[string]any); ok {
		for k, v := range nestedPayload {
			ev.Fields[k] = v
		}
	} else {
		// Fallback: put all root-level fields into ev.Fields (for backward compatibility)
		for k, v := range raw {
			if k == "event" || k == "job_id" || k == "timestamp" || k == "ts" {
				continue
			}
			ev.Fields[k] = v
		}
	}

	if ev.Event == "" {
		ev.Event = "UNKNOWN"
	}
	return ev, nil
}

// NewStatusHUD creates a new status HUD for the given job ID.
func NewStatusHUD(jobID string, interactive bool, w io.Writer) *StatusHUD {
	if w == nil {
		w = io.Discard
	}
	return &StatusHUD{
		jobID:       jobID,
		interactive: interactive,
		writer:      w,
		workers:     make(map[string]*workerProgress),
		active:      true,
		echoTokens:  true,
	}
}

// SetTokenEcho toggles whether the HUD should print token payloads directly.
func (h *StatusHUD) SetTokenEcho(enabled bool) {
	h.echoTokens = enabled
}

// HandleEvent processes a status event and updates the HUD display.
// Returns true if the HUD should continue, false if the job is complete.
func (h *StatusHUD) HandleEvent(ev *statusEvent) bool {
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

		// Display verbose rejection explanation if available
		verboseReason := stringField(ev.Fields["verbose_reason"])
		rejectionFactors := stringField(ev.Fields["rejection_factors"])

		h.cascadeEscalated = true

		if verboseReason != "" {
			// Multi-line verbose output
			fmt.Fprintf(h.writer, "\n⚠️  ANSWER REJECTED ⚠️\n")
			fmt.Fprintf(h.writer, "%s\n", verboseReason)
		} else if rejectionFactors != "" {
			// Single-line with factors
			fmt.Fprintf(h.writer, "↗️ Escalate %s → %s: %s (%s)\n", fromTier, toTier, reason, rejectionFactors)
		} else {
			// Minimal fallback
			fmt.Fprintf(h.writer, "↗️ Escalate %s → %s: %s\n", fromTier, toTier, reason)
		}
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

	case "TOKEN_GENERATED":
		// Display streaming tokens as they arrive
		tier := stringField(ev.Fields["tier"])
		token := stringField(ev.Fields["token"])
		count, _ := intField(ev.Fields["count"])

		// Print token immediately (real-time streaming) when enabled
		if h.echoTokens && token != "" {
			fmt.Fprint(h.writer, token)
		}

		// Optional: Show tier prefix on first token
		if count == 1 && tier != "" {
			logging := fmt.Sprintf(" [%s]", tier)
			fmt.Fprint(os.Stderr, logging)
		}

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
			if tokens, ok := intField(ev.Fields["tokens"]); ok && tokens > 0 {
				wp.tokens = tokens
			}
			if dur, ok := durationField(ev.Fields["duration_ms"]); ok {
				wp.elapsed = dur
			}
		}
		h.printLine()
		h.Finish()
		return false
	default:
		return false
	}
}

// ensureWorker returns the worker progress tracker for the given name, creating it if needed.
func (h *StatusHUD) ensureWorker(name string) *workerProgress {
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

func (h *StatusHUD) printLine() {
	if h == nil {
		return
	}
	line := h.Render()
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

func (h *StatusHUD) Finish() {
	if h == nil || !h.interactive {
		return
	}
	h.active = false
	fmt.Fprint(h.writer, "\n")
}

func (h *StatusHUD) Render() string {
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
			seg += fmt.Sprintf(" @ %.1f tok/s", wp.rate)
		}
		if wp.queue != "" {
			seg += fmt.Sprintf(" [%s]", wp.queue)
		}
		if wp.elapsed > 0 {
			seg += " " + formatElapsed(wp.elapsed)
		}
		if wp.state == "FAILED" {
			seg += " ✖"
		} else if wp.state == "COMPLETED" {
			seg += " ✓"
		}
		segments = append(segments, seg)
	}
	detail := ""
	if summary != "" {
		detail = " | " + summary
	}
	return fmt.Sprintf("[%s] %s%s", h.jobID, strings.Join(segments, " · "), detail)
}

func (h *StatusHUD) contextSummary() string {
	if !h.contextReady {
		return ""
	}
	summary := fmt.Sprintf("ctx=%d/%d docs (%d tok/%d chars)",
		h.retrievedDocCount, h.contextDocCount, h.contextTokens, h.contextChars)
	if h.warpMode != "" {
		summary += fmt.Sprintf(" warp=%s", h.warpMode)
		if h.warpDetail != "" {
			summary += fmt.Sprintf(" {%s}", h.warpDetail)
		}
		if h.warpRefinement > 0 {
			summary += fmt.Sprintf(" refine=%d", h.warpRefinement)
		}
		if h.warpJoules > 0 {
			summary += fmt.Sprintf(" energy=%.2fj", h.warpJoules)
		}
		if h.warpFallbackUsed {
			summary += " fallback="
			if h.warpFallbackChain != "" {
				summary += h.warpFallbackChain
			} else {
				summary += "yes"
			}
			if h.warpFallbackReasons != "" {
				summary += fmt.Sprintf(" {%s}", h.warpFallbackReasons)
			}
		}
	}
	return summary
}

func stringField(v any) string {
	switch val := v.(type) {
	case string:
		return strings.TrimSpace(val)
	case fmt.Stringer:
		return strings.TrimSpace(val.String())
	case json.Number:
		return val.String()
	case int:
		return strconv.Itoa(val)
	case int32:
		return strconv.Itoa(int(val))
	case int64:
		return strconv.FormatInt(val, 10)
	case float32:
		return strconv.FormatFloat(float64(val), 'f', -1, 32)
	case float64:
		return strconv.FormatFloat(val, 'f', -1, 64)
	case bool:
		if val {
			return "true"
		}
		return "false"
	}
	return ""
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
	return ansiRegexp.ReplaceAllString(s, "")
}

func formatStatusEvent(ev *statusEvent) string {
	ts := strings.TrimSpace(ev.Timestamp)
	if ts == "" {
		ts = time.Now().UTC().Format(time.RFC3339)
	}
	extras := make([]string, 0, len(ev.Fields))
	if worker := stringField(ev.Fields["worker"]); worker != "" {
		extras = append(extras, "worker="+worker)
	}
	if queue := stringField(ev.Fields["queue"]); queue != "" {
		extras = append(extras, "queue="+queue)
	}
	if tokens, ok := intField(ev.Fields["tokens"]); ok && tokens > 0 {
		extras = append(extras, fmt.Sprintf("tokens=%d", tokens))
	}
	if dur, ok := durationField(ev.Fields["duration_ms"]); ok && dur > 0 {
		extras = append(extras, "duration="+formatElapsed(dur))
	}
	if rate, ok := floatField(ev.Fields["rate_tps"]); ok && rate > 0 {
		extras = append(extras, fmt.Sprintf("rate=%.1f tok/s", rate))
	}
	if reason := stringField(ev.Fields["reason"]); reason != "" {
		extras = append(extras, "reason="+reason)
	}
	if len(extras) == 0 {
		keys := make([]string, 0, len(ev.Fields))
		for key := range ev.Fields {
			keys = append(keys, key)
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

func HashToEvent(hash map[string]string) *statusEvent {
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

// StartStatusPrinter subscribes to job status events and displays them in real-time.
// Returns a cleanup function that should be called to stop the printer.
func StartStatusPrinter(jobID string, quiet bool) (func(), error) {
	if quiet || strings.TrimSpace(jobID) == "" {
		return func() {}, nil
	}
	if err := config.LoadAll(); err != nil {
		return nil, err
	}
	rdb := redis.NewClient(&redis.Options{
		Addr:        config.RedisAddr(),
		Password:    config.RedisPassword(),
		PoolSize:    config.RedisPoolSize(),
		PoolTimeout: config.RedisPoolTimeout(),
	})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	interactive := term.IsTerminal(int(os.Stderr.Fd())) && !quiet
	var hud *StatusHUD
	if interactive {
		hud = NewStatusHUD(jobID, true, os.Stderr)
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
				if ev := HashToEvent(hash); ev != nil {
					hud.HandleEvent(ev)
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
				ev, err := DecodeStatusPayload(msg.Payload)
				if err != nil {
					line := strings.TrimSpace(msg.Payload)
					if line != "" {
						fmt.Fprintln(os.Stderr, line)
					}
					continue
				}
				if hud != nil && hud.HandleEvent(ev) {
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
