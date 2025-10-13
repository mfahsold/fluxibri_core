// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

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

// ensureWorker returns the worker progress tracker for the given name, creating it if needed.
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

	case "LATENT_COT_START":
		queryPreview := stringField(ev.Fields["query_preview"])
		mode := stringField(ev.Fields["mode"])
		if mode == "" {
			mode = "auto"
		}
		fmt.Fprintf(h.writer, "🧠 Latent reasoning started [mode: %s]: %s\n", mode, queryPreview)
		return true

	case "LATENT_COT_COMPLETE":
		confidence, _ := floatField(ev.Fields["confidence"])
		hasAnswer, _ := boolField(ev.Fields["has_answer"])
		answerLen, _ := intField(ev.Fields["answer_length"])
		answerMsg := "no answer"
		if hasAnswer {
			answerMsg = fmt.Sprintf("answer: %d chars", answerLen)
		}
		fmt.Fprintf(h.writer, "✅ Latent reasoning complete (confidence: %.1f%%, %s)\n",
			confidence*100, answerMsg)
		return true

	case "LATENT_COT_FAILED":
		errMsg := stringField(ev.Fields["error"])
		fmt.Fprintf(h.writer, "❌ Latent reasoning failed: %s\n", errMsg)
		return true

	case "LATENT_VECTOR_LOADED":
		layerStart, _ := intField(ev.Fields["layer_start"])
		layerEnd, _ := intField(ev.Fields["layer_end"])
		gain, _ := floatField(ev.Fields["gain"])
		vectorSize, _ := intField(ev.Fields["vector_size"])
		reason := stringField(ev.Fields["reason"])
		conf, _ := floatField(ev.Fields["confidence"])
		if reason == "" {
			reason = "steering"
		}
		fmt.Fprintf(h.writer, "🎯 Steering vector loaded (layers %d-%d, gain: %.2f, size: %d, confidence: %.1f%%) [%s]\n",
			layerStart, layerEnd, gain, vectorSize, conf*100, reason)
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

// printLine renders the current HUD state to the writer.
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

// finish marks the HUD as complete and moves to a new line if interactive.
func (h *statusHUD) finish() {
	if h == nil || !h.interactive {
		return
	}
	h.active = false
	fmt.Fprint(h.writer, "\n")
}

// contextSummary returns a formatted summary of the retrieval context.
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

// render generates the complete HUD display string.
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

// stringField extracts a string value from a status event field.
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

// intField extracts an integer value from a status event field.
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

// floatField extracts a floating-point value from a status event field.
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

// boolField extracts a boolean value from a status event field.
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

// durationField extracts a duration (in milliseconds) from a status event field.
func durationField(v any) (time.Duration, bool) {
	if ms, ok := intField(v); ok {
		return time.Duration(ms) * time.Millisecond, true
	}
	return 0, false
}

// formatElapsed formats a duration as MM:SS.s for display.
func formatElapsed(d time.Duration) string {
	if d <= 0 {
		return "00:00.0"
	}
	minutes := int(d.Minutes())
	seconds := d.Seconds() - float64(minutes*60)
	return fmt.Sprintf("%02d:%04.1f", minutes, seconds)
}

// stripANSI removes ANSI escape sequences from a string.
func stripANSI(s string) string {
	return ansiRegexp.ReplaceAllString(s, "")
}

// formatStatusEvent formats a status event as a human-readable string.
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

// formatStatusHash formats a Redis hash as a status event string.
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

// hashToEvent converts a Redis hash to a statusEvent.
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

// startStatusPrinter subscribes to job status events and displays them in real-time.
// Returns a cleanup function that should be called to stop the printer.
func startStatusPrinter(jobID string, quiet bool) (func(), error) {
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
