// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package commands

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	llmpb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/llm"
	pb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"
	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/redis/go-redis/v9"
	"github.com/spf13/cobra"
	"golang.org/x/term"
	"google.golang.org/grpc/metadata"
)

// getLastSessionFile returns the path to the last_session file in ~/.config/fluxibri/
func getLastSessionFile() (string, error) {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("get home directory: %w", err)
	}
	configDir := filepath.Join(homeDir, ".config", "fluxibri")
	if err := os.MkdirAll(configDir, 0755); err != nil {
		return "", fmt.Errorf("create config directory: %w", err)
	}
	return filepath.Join(configDir, "last_session"), nil
}

// loadLastSession reads the last used session ID from disk
func loadLastSession() (string, error) {
	sessionFile, err := getLastSessionFile()
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(sessionFile)
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil // No previous session
		}
		return "", fmt.Errorf("read last session: %w", err)
	}
	return strings.TrimSpace(string(data)), nil
}

// saveLastSession writes the current session ID to disk
func saveLastSession(sessionID string) error {
	sessionFile, err := getLastSessionFile()
	if err != nil {
		return err
	}
	return os.WriteFile(sessionFile, []byte(sessionID), 0644)
}

// generateAutoSessionID creates a new auto-session ID with format "auto-{short-uuid}"
func generateAutoSessionID() string {
	shortUUID := uuid.NewString()[:8] // Use first 8 chars of UUID
	return fmt.Sprintf("auto-%s", shortUUID)
}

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
	var askNoSession bool   // NEW: Opt-out of auto-session mode
	var askNewSession bool  // NEW: Force new session (ignore last_session)
	var askVerbose bool     // NEW: Show debug output
	var askInteractive bool // NEW: Interactive conversation mode
	var askMaxTokens int    // NEW: Override MaxTokens (explicit token limit)
	var askMode string      // NEW: Mode selection (auto/fast/comprehensive/expert)

	askCmd := &cobra.Command{
		Use:   "ask",
		Short: "Ask the orchestrator a question",
		Long: `Ask the orchestrator a question with conversational context.

By default, queries automatically use session memory for follow-up questions.
Use --no-session for stateless queries or --session <name> for named conversations.

Examples:
  # Simple query (auto-session created)
  fluxibri ask "what is quantum physics?"
  
  # Follow-up question (reuses auto-session)
  fluxibri ask "can you give an example?"
  
  # Named session for parallel conversations
  fluxibri ask "explain relativity" --session physics
  fluxibri ask "what is calculus?" --session math
  
  # Stateless query (no context)
  fluxibri ask "what is 2+2?" --no-session
  
  # Interactive conversation mode
  fluxibri ask --interactive --session chat`,
		Args: cobra.MaximumNArgs(1), // Changed: 0 args for --interactive mode
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := config.LoadAll(); err != nil {
				return fmt.Errorf("config load failed: %w", err)
			}
			EnsureAskDefaults()

			// Handle interactive mode (no question argument required)
			if askInteractive {
				return fmt.Errorf("interactive mode not yet implemented (coming soon)")
			}

			// For non-interactive mode, require question argument
			if len(args) == 0 {
				return fmt.Errorf("question required (or use --interactive for continuous chat)")
			}

			addr := ResolveOrchestratorAddr()
			if askVerbose {
				fmt.Fprintf(os.Stderr, "[ask] Connecting to orchestrator at %s...\n", addr)
			}

			conn, err := DialOrchestrator(addr)
			if err != nil {
				return fmt.Errorf("failed to connect to orchestrator at %s: %w", addr, err)
			}
			defer func() {
				_ = conn.Close()
			}()
			if askVerbose {
				fmt.Fprintf(os.Stderr, "[ask] ✓ Connected to orchestrator\n")
			}

			ctx := context.Background()
			if askTimeout > 0 {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, time.Duration(askTimeout)*time.Second)
				defer cancel()
				if askVerbose {
					fmt.Fprintf(os.Stderr, "[ask] Timeout set to %ds\n", askTimeout)
				}
			}

			question := strings.TrimSpace(args[0])
			if question == "" {
				return fmt.Errorf("question must not be empty")
			}

			// SESSION MANAGEMENT (NEW): Auto-session mode as default
			sessionID := strings.TrimSpace(askSession)
			usingAutoSession := false

			if askNoSession {
				// User explicitly opted out of sessions
				sessionID = ""
			} else if sessionID != "" {
				// User provided explicit session name - use it
				// (no changes needed)
			} else if askNewSession {
				// User wants to start fresh - generate new auto-session
				sessionID = generateAutoSessionID()
				usingAutoSession = true
				if err := saveLastSession(sessionID); err != nil && askVerbose {
					fmt.Fprintf(os.Stderr, "[ask] Warning: could not save session: %v\n", err)
				}
			} else {
				// DEFAULT: Load last session or create new one
				lastSession, err := loadLastSession()
				if err != nil && askVerbose {
					fmt.Fprintf(os.Stderr, "[ask] Warning: could not load last session: %v\n", err)
				}

				if lastSession != "" {
					sessionID = lastSession
					usingAutoSession = strings.HasPrefix(sessionID, "auto-")
				} else {
					// First time user - create auto-session
					sessionID = generateAutoSessionID()
					usingAutoSession = true
					if err := saveLastSession(sessionID); err != nil && askVerbose {
						fmt.Fprintf(os.Stderr, "[ask] Warning: could not save session: %v\n", err)
					}
				}
			}

			if askRaw {
				client := llmpb.NewLLMServiceClient(conn)
				stream, err := client.Generate(ctx, &llmpb.LLMRequest{Prompt: question})
				if err != nil {
					return err
				}
				// Read streaming response
				var fullResponse strings.Builder
				for {
					resp, err := stream.Recv()
					if err != nil {
						if err.Error() == "EOF" {
							break
						}
						return err
					}
					fullResponse.WriteString(resp.GetContent())
				}
				fmt.Println(strings.TrimSpace(fullResponse.String()))
				return nil
			}

			orchClient := pb.NewOrchestratorClient(conn)
			var hudCtx context.Context
			var hudCancel context.CancelFunc
			var hudStop func()
			var hudMeta <-chan hudAnnounce
			clientID := ""
			interactiveOutput := term.IsTerminal(int(os.Stdout.Fd()))
			if !askDisableHUD && interactiveOutput {
				clientID = uuid.NewString()
				if askVerbose {
					fmt.Fprintf(os.Stderr, "[ask] Starting HUD (client ID: %s)\n", clientID[:8])
				} else {
					fmt.Fprintln(os.Stderr, "⌛ Tracking job progress…")
				}
				hudCtx, hudCancel = context.WithCancel(context.Background())
				hudStop, hudMeta = startAskHUD(hudCtx, clientID, askVerbose)
				defer func() {
					if hudStop != nil {
						hudStop()
					}
					if hudCancel != nil {
						hudCancel()
					}
				}()
			} else if askVerbose {
				fmt.Fprintf(os.Stderr, "[ask] HUD disabled (non-interactive output or --no-progress)\n")
			}

			var streamCancel context.CancelFunc
			var streamOutcomeCh <-chan streamOutcome
			if hudMeta != nil {
				if askVerbose {
					fmt.Fprintf(os.Stderr, "[ask] Starting token stream listener\n")
				}
				streamCtx, cancel := context.WithCancel(context.Background())
				streamCancel = cancel
				streamOutcomeCh = startTokenStream(streamCtx, hudMeta, askVerbose)
				defer func() {
					if streamCancel != nil {
						streamCancel()
					}
				}()
			}

			if askVerbose {
				fmt.Fprintf(os.Stderr, "[ask] Sending query to orchestrator...\n")
			}
			req := &pb.QueryRequest{QueryText: question}
			if sessionID != "" {
				req.SessionId = sessionID
			}
			if askTopK > 0 {
				req.TopK = int32(askTopK)
			}
			if askMaxTokens > 0 {
				req.MaxTokens = int32(askMaxTokens)
			}
			if askMode != "" && askMode != "auto" {
				req.Mode = askMode
			}
			if askShowHistory && sessionID != "" {
				if err := PrintChatHistory(os.Stdout, sessionID); err != nil && !errors.Is(err, os.ErrNotExist) {
					return err
				}
			}
			if clientID != "" {
				md := metadata.New(map[string]string{"x-client-id": clientID})
				ctx = metadata.NewOutgoingContext(ctx, md)
				if askVerbose {
					fmt.Fprintf(os.Stderr, "[ask] Client ID attached to request\n")
				}
			}

			if askVerbose {
				fmt.Fprintf(os.Stderr, "[ask] Waiting for response...\n")
			}
			resp, err := orchClient.Ask(ctx, req)

			// CRITICAL: Do NOT cancel stream immediately!
			// The gRPC response comes back BEFORE all tokens are streamed from Redis.
			// We must wait for the stream to complete naturally or timeout.

			if hudCancel != nil {
				hudCancel()
				hudCancel = nil
			}
			// Note: streamCancel will be called AFTER we finish reading tokens below

			if err != nil {
				if streamCancel != nil {
					streamCancel()
					streamCancel = nil
				}
				return fmt.Errorf("orchestrator ask failed: %w", err)
			}
			if askVerbose {
				fmt.Fprintf(os.Stderr, "[ask] ✓ Received response from orchestrator\n")
			}

			var streamedText string
			if streamOutcomeCh != nil {
				if askVerbose {
					fmt.Fprintf(os.Stderr, "[ask] Waiting for token stream to complete...\n")
				}

				// Give stream a grace period to receive final tokens after gRPC response
				// The gRPC response arrives immediately but Redis pub/sub may have buffered tokens
				graceTimeout := time.NewTimer(3 * time.Second)
				defer graceTimeout.Stop()

				select {
				case outcome := <-streamOutcomeCh:
					graceTimeout.Stop()
					if outcome.err != nil && !errors.Is(outcome.err, context.Canceled) {
						if askVerbose {
							fmt.Fprintf(os.Stderr, "\n[ask] stream error: %v\n", outcome.err)
						}
					}
					streamedText = outcome.text
					if askVerbose {
						fmt.Fprintf(os.Stderr, "[ask] ✓ Token stream complete (%d chars streamed)\n", len(streamedText))
					}
				case <-graceTimeout.C:
					// Grace period expired - cancel stream and use whatever we have
					if askVerbose {
						fmt.Fprintf(os.Stderr, "[ask] ⏱️  Stream grace period elapsed, completing...\n")
					}
					if streamCancel != nil {
						streamCancel()
					}
					// Wait briefly for cancellation to propagate
					select {
					case outcome := <-streamOutcomeCh:
						streamedText = outcome.text
						if askVerbose {
							fmt.Fprintf(os.Stderr, "[ask] ✓ Token stream complete (%d chars streamed)\n", len(streamedText))
						}
					case <-time.After(500 * time.Millisecond):
						if askVerbose {
							fmt.Fprintf(os.Stderr, "[ask] ⚠️ Stream did not complete after cancellation\n")
						}
					}
				}
			} // NOW it's safe to cancel stream context
			if streamCancel != nil {
				streamCancel()
				streamCancel = nil
			}

			answer := strings.TrimSpace(resp.GetAnswerText())

			// Process inline citations BEFORE displaying answer
			citations := extractCitationsFromDocs(resp.GetRetrievedDocs())
			var docIDMap map[string]int
			if len(citations) > 0 {
				docIDMap = buildDocIDToCitationMap(resp.GetRetrievedDocs(), citations)
				answer = processInlineCitations(answer, docIDMap)
			}

			// DRY/KISS: The orchestrator's gRPC response is the SINGLE source of truth.
			// The live token stream (via Redis pub/sub) is purely for UX during generation.
			//
			// Why we can't use streamed text:
			// - Multi-tier cascade streams ALL attempts (micro + small + big)
			// - Orchestrator only returns the FINAL accepted answer
			// - Stream may be incomplete/interrupted/buffered differently
			// - Stream accumulates across tiers (319 chars) but answer is final tier only (155 chars)
			//
			// Pattern: Always print the full answer from orchestrator, stream is just live preview.
			if streamedText != "" && !strings.HasSuffix(streamedText, "\n") {
				// If we streamed tokens, ensure there's a newline before final output
				fmt.Println()
			}
			fmt.Println(answer)

			if askShowDocs {
				for idx, doc := range resp.GetRetrievedDocs() {
					fmt.Fprintf(os.Stderr, "[%d] %s\n", idx+1, strings.TrimSpace(doc.GetContent()))
				}
			}

			sessionUsed := sessionID
			if respSession := strings.TrimSpace(resp.GetSessionId()); respSession != "" {
				sessionUsed = respSession
			}

			// Save session ID for next query (unless --no-session)
			if !askNoSession && sessionUsed != "" {
				if err := saveLastSession(sessionUsed); err != nil && askVerbose {
					fmt.Fprintf(os.Stderr, "[ask] Warning: could not save session: %v\n", err)
				}
			}

			// Display session info (LOVEABLE UX) - Clean minimal output
			if !askNoSession && sessionUsed != "" {
				turnCount := GetSessionTurnCount(sessionUsed)
				turnText := "turn"
				if turnCount != 1 {
					turnText = "turns"
				}

				// Minimal session footer
				sessionInfo := fmt.Sprintf("💬 Session: %s (%d %s)", sessionUsed, turnCount, turnText)

				// Add hints for auto-sessions (first-time users)
				if usingAutoSession && turnCount == 1 {
					fmt.Fprintf(os.Stderr, "\n%s\n", sessionInfo)
					fmt.Fprintf(os.Stderr, "   💡 Tip: Follow-up questions automatically use this session\n")
					fmt.Fprintf(os.Stderr, "   • Continue: ./fluxibri ask \"follow-up question\"\n")
					fmt.Fprintf(os.Stderr, "   • History: ./fluxibri ask --history\n")
					fmt.Fprintf(os.Stderr, "   • Help: ./fluxibri ask --help\n")
				} else {
					// Regular session footer (concise)
					fmt.Fprintf(os.Stderr, "\n%s\n", sessionInfo)
				}
			}

			// Display token metrics (ONLY in verbose mode)
			if askVerbose && resp.GetTotalTokens() > 0 {
				fmt.Fprintf(os.Stderr, "\n📊 Performance:\n")
				fmt.Fprintf(os.Stderr, "   Tokens: %d\n", resp.GetTotalTokens())
				if resp.GetTokensPerSecond() > 0 {
					fmt.Fprintf(os.Stderr, "   Speed: %.2f tokens/sec\n", resp.GetTokensPerSecond())
				}
				if resp.GetGenerationTimeMs() > 0 {
					fmt.Fprintf(os.Stderr, "   Time: %dms\n", resp.GetGenerationTimeMs())
				}
			}

			// Display source citations (always show when available)
			if len(resp.GetRetrievedDocs()) > 0 {
				citations := extractCitationsFromDocs(resp.GetRetrievedDocs())
				if len(citations) > 0 {
					displayCitations(citations)
				}
			}

			if sessionUsed != "" {
				if err := AppendChatLog(sessionUsed, question, answer, resp.GetRetrievedDocs()); err != nil && askVerbose {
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
	askCmd.Flags().StringVar(&askSession, "session", defaultAskSessionID, "use named session for parallel conversations (default: auto-session)")
	askCmd.Flags().IntVar(&askTopK, "top-k", 0, "override number of retrieved documents when using --session")
	askCmd.Flags().BoolVar(&askShowDocs, "docs", false, "print retrieved context snippets to stderr")
	askCmd.Flags().BoolVar(&askShowHistory, "history", false, "print stored conversation history for the session before sending the question")
	askCmd.Flags().BoolVar(&askDisableHUD, "no-progress", false, "disable live job progress HUD")
	askCmd.Flags().BoolVar(&askRaw, "raw", false, "bypass orchestration and call the default LLM service directly")

	// NEW FLAGS for session-first UX
	askCmd.Flags().BoolVar(&askNoSession, "no-session", false, "opt-out of session mode (stateless query)")
	askCmd.Flags().BoolVar(&askNewSession, "new-session", false, "force new session (ignore last_session)")
	askCmd.Flags().BoolVar(&askVerbose, "verbose", false, "show debug output (connection, timing, metrics)")
	askCmd.Flags().BoolVarP(&askInteractive, "interactive", "i", false, "interactive conversation mode (coming soon)")

	// NEW FLAGS for intelligent UX and token control
	askCmd.Flags().IntVar(&askMaxTokens, "max-tokens", 0, "explicit MaxTokens override (0=auto, 50-4096 range)")
	askCmd.Flags().StringVar(&askMode, "mode", "auto", "response mode: auto (smart default) | fast (50-150 tokens) | comprehensive (512-1024) | expert (2048+)")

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

func startAskHUD(ctx context.Context, clientID string, verbose bool) (func(), <-chan hudAnnounce) {
	metaCh := make(chan hudAnnounce, 4)
	if strings.TrimSpace(clientID) == "" {
		close(metaCh)
		return func() {}, metaCh
	}
	debugf := func(format string, args ...any) {
		if verbose {
			fmt.Fprintf(os.Stderr, format, args...)
		}
	}
	if err := config.LoadAll(); err != nil {
		fmt.Fprintf(os.Stderr, "[HUD] Config load error: %v\n", err)
		close(metaCh)
		return func() {}, metaCh
	}

	redisAddr := config.RedisAddr()
	debugf("[HUD] Connecting to Redis at %s\n", redisAddr)

	rdb := redis.NewClient(&redis.Options{
		Addr:        redisAddr,
		Password:    config.RedisPassword(),
		PoolSize:    config.RedisPoolSize(),
		PoolTimeout: config.RedisPoolTimeout(),
	})
	pingCtx, cancelPing := context.WithTimeout(ctx, 750*time.Millisecond)
	if err := rdb.Ping(pingCtx).Err(); err != nil {
		cancelPing()
		fmt.Fprintf(os.Stderr, "[HUD] HUD disabled — Redis %s unreachable (%v). Ensure REDIS_PORT in .env.local matches your running stack.\n", redisAddr, err)
		_ = rdb.Close()
		close(metaCh)
		return func() {}, metaCh
	}
	cancelPing()
	debugf("[HUD] ✓ Connected to Redis\n")
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer rdb.Close()
		defer close(metaCh)

		announceChannel := "status-announce:" + clientID
		debugf("[HUD] Subscribing to %s\n", announceChannel)

		annSub := rdb.Subscribe(ctx, announceChannel)
		defer annSub.Close()

		if _, err := annSub.Receive(ctx); err != nil {
			fmt.Fprintf(os.Stderr, "[HUD] HUD subscription failed: %v\n", err)
			return
		}
		debugf("[HUD] ✓ Subscribed to status announcements\n")

		annCh := annSub.Channel()
		var (
			jobID       string
			targetNode  string
			targetQueue string
			hud         *StatusHUD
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
					notice := "[HUD] ✓ Job assigned: " + jobID
					if targetNode != "" {
						notice += " node:" + targetNode
					}
					if targetQueue != "" {
						notice += " queue:" + targetQueue
					}
					if verbose {
						fmt.Fprintln(os.Stderr, notice)
					} else {
						nodeLabel := strings.TrimSpace(targetNode)
						tierLabel := humanizeTier(targetQueue)
						if nodeLabel != "" {
							fmt.Fprintf(os.Stderr, "🚀 %s tier on %s\n", tierLabel, nodeLabel)
						} else {
							fmt.Fprintf(os.Stderr, "🚀 %s tier engaged\n", tierLabel)
						}
					}
					printed = true
				}

				if hud == nil {
					statusChannel := "status:" + jobID
					debugf("[HUD] Subscribing to %s\n", statusChannel)
					statusSub = rdb.Subscribe(ctx, statusChannel)
					if _, err := statusSub.Receive(ctx); err != nil {
						fmt.Fprintf(os.Stderr, "[ask] HUD stream subscription failed: %v\n", err)
						_ = statusSub.Close()
						statusSub = nil
						return
					}
					statusCh = statusSub.Channel()
					hud = NewStatusHUD(jobID, interactive, os.Stderr)
					hud.SetTokenEcho(false)
					debugf("[HUD] Token echo disabled; dedicated stream will render tokens\n")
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
				ev, err := DecodeStatusPayload(strings.TrimSpace(msg.Payload))
				if err != nil {
					continue
				}
				if !hud.HandleEvent(ev) {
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

func startTokenStream(ctx context.Context, metaCh <-chan hudAnnounce, verbose bool) <-chan streamOutcome {
	out := make(chan streamOutcome, 1)
	if metaCh == nil {
		close(out)
		return out
	}
	go func() {
		defer close(out)
		if err := config.LoadAll(); err != nil {
			fmt.Fprintf(os.Stderr, "[STREAM] Config load error: %v\n", err)
			out <- streamOutcome{err: err}
			return
		}

		redisAddr := config.RedisAddr()
		debugf := func(format string, args ...any) {
			if verbose {
				fmt.Fprintf(os.Stderr, format, args...)
			}
		}
		debugf("[STREAM] Connecting to Redis at %s\n", redisAddr)

		rdb := redis.NewClient(&redis.Options{
			Addr:        redisAddr,
			Password:    config.RedisPassword(),
			PoolSize:    config.RedisPoolSize(),
			PoolTimeout: config.RedisPoolTimeout(),
		})
		defer rdb.Close()

		var globalBuffer strings.Builder
		var activeStreams []*redis.PubSub
		var streamIDs []string
		var tokenCount int
		var currentTier string

		if verbose {
			fmt.Fprintf(os.Stderr, "[STREAM] Waiting for job metadata...\n")
		} else {
			fmt.Fprintln(os.Stderr, "⌛ Waiting for worker assignment…")
		}

		metaDone := false
		for {
			cases := []reflect.SelectCase{
				{Dir: reflect.SelectRecv, Chan: reflect.ValueOf(ctx.Done())},
			}
			if !metaDone && metaCh != nil {
				cases = append(cases, reflect.SelectCase{Dir: reflect.SelectRecv, Chan: reflect.ValueOf(metaCh)})
			}
			for _, sub := range activeStreams {
				cases = append(cases, reflect.SelectCase{Dir: reflect.SelectRecv, Chan: reflect.ValueOf(sub.Channel())})
			}

			chosen, recv, recvOK := reflect.Select(cases)

			switch chosen {
			case 0:
				for _, sub := range activeStreams {
					_ = sub.Close()
				}
				if ctx.Err() != context.Canceled {
					fmt.Fprintf(os.Stderr, "[STREAM] Context done: %v\n", ctx.Err())
					out <- streamOutcome{text: globalBuffer.String(), err: ctx.Err()}
				} else {
					out <- streamOutcome{text: globalBuffer.String(), err: context.Canceled}
				}
				return

			case 1:
				if !recvOK {
					metaDone = true
					if len(activeStreams) == 0 {
						debugf("[STREAM] Metadata closed, no active streams\n")
						out <- streamOutcome{text: globalBuffer.String()}
						return
					}
					debugf("[STREAM] Metadata closed, draining %d active streams (%d chars accumulated)\n", len(activeStreams), globalBuffer.Len())
					continue
				}

				meta := recv.Interface().(hudAnnounce)
				nextStream := strings.TrimSpace(meta.AttemptJobID)
				if nextStream == "" {
					nextStream = strings.TrimSpace(meta.JobID)
				}
				if nextStream == "" {
					continue
				}

				alreadySubscribed := false
				for _, id := range streamIDs {
					if id == nextStream {
						alreadySubscribed = true
						break
					}
				}
				if alreadySubscribed {
					continue
				}

				if globalBuffer.Len() > 0 {
					if verbose {
						fmt.Fprintf(os.Stderr, "\n[STREAM] ━━━ Tier Escalation: %s → %s ━━━\n", currentTier, meta.Queue)
					} else {
						fmt.Fprintf(os.Stderr, "\n↗️  Escalating to %s tier\n", humanizeTier(meta.Queue))
					}
					fmt.Println()
				}
				currentTier = meta.Queue

				streamChannel := "stream:" + nextStream
				debugf("[STREAM] Subscribing to %s (tier %s)\n", streamChannel, currentTier)

				sub := rdb.Subscribe(ctx, streamChannel)
				if _, err := sub.Receive(ctx); err != nil {
					fmt.Fprintf(os.Stderr, "[STREAM] Subscription failed: %v\n", err)
					_ = sub.Close()
					continue
				}
				debugf("[STREAM] ✓ Subscribed to tier %s, waiting for tokens...\n", currentTier)

				activeStreams = append(activeStreams, sub)
				streamIDs = append(streamIDs, nextStream)

			default:
				if !recvOK {
					streamIdx := chosen - 2
					if streamIdx >= 0 && streamIdx < len(activeStreams) {
						debugf("[STREAM] Stream %s closed\n", streamIDs[streamIdx])
						_ = activeStreams[streamIdx].Close()
						activeStreams = append(activeStreams[:streamIdx], activeStreams[streamIdx+1:]...)
						streamIDs = append(streamIDs[:streamIdx], streamIDs[streamIdx+1:]...)
					}
					if len(activeStreams) == 0 && metaDone {
						debugf("[STREAM] All streams closed, returning %d chars\n", globalBuffer.Len())
						out <- streamOutcome{text: globalBuffer.String()}
						return
					}
					continue
				}

				msg := recv.Interface().(*redis.Message)
				payload := msg.Payload
				if payload == "" {
					continue
				}

				tokenCount++
				globalBuffer.WriteString(payload)
				fmt.Print(payload)

				if tokenCount == 1 {
					if verbose {
						fmt.Fprintf(os.Stderr, "[STREAM] ✓ First token received (tier %s)\n", currentTier)
					} else if currentTier != "" {
						fmt.Fprintf(os.Stderr, "\n🧠 %s worker responding…\n", humanizeTier(currentTier))
					}
				} else if tokenCount%100 == 0 {
					debugf("[STREAM] Received %d tokens (%d chars) across %d tiers\n", tokenCount, globalBuffer.Len(), len(activeStreams))
				}
			}
		}
	}()
	return out
}

func humanizeTier(queue string) string {
	tier := strings.TrimSpace(queue)
	if tier == "" {
		return "Worker"
	}
	if idx := strings.LastIndex(tier, "."); idx >= 0 && idx < len(tier)-1 {
		tier = tier[idx+1:]
	}
	tier = strings.TrimSpace(tier)
	if tier == "" {
		return "Worker"
	}
	lower := strings.ToLower(tier)
	switch lower {
	case "micro", "pico", "small", "big", "voice", "embed", "latentreasoner":
		return strings.ToUpper(lower[:1]) + lower[1:]
	}
	return strings.ToUpper(lower[:1]) + lower[1:]
}

// Citation represents a formatted source citation
type Citation struct {
	URL           string
	Title         string
	Provider      string
	Type          string // "web" or "local"
	Score         float64
	PublishedDate string // Publication date (e.g., "2024-03-15")
	Author        string // Author name(s)
}

// extractCitationsFromDocs parses document metadata to extract citation information
func extractCitationsFromDocs(docs []*pb.Document) []Citation {
	if len(docs) == 0 {
		return nil
	}

	var citations []Citation
	seen := make(map[string]bool) // Deduplicate by URL

	for _, doc := range docs {
		metadata := doc.GetMetadata()
		if metadata == "" {
			continue
		}

		// Parse JSON metadata
		var meta map[string]any
		if err := json.Unmarshal([]byte(metadata), &meta); err != nil {
			continue
		}

		citation := Citation{Type: "local"} // Default type
		hasData := false

		// Extract URL
		if url, ok := meta["url"].(string); ok && url != "" {
			if seen[url] {
				continue // Skip duplicates
			}
			citation.URL = url
			seen[url] = true
			hasData = true
		} else if url, ok := meta["citation_url"].(string); ok && url != "" {
			if seen[url] {
				continue
			}
			citation.URL = url
			seen[url] = true
			hasData = true
		}

		// Extract title
		if title, ok := meta["title"].(string); ok && title != "" {
			citation.Title = title
			hasData = true
		} else if title, ok := meta["citation_title"].(string); ok && title != "" {
			citation.Title = title
			hasData = true
		}

		// Extract provider
		if provider, ok := meta["provider"].(string); ok && provider != "" {
			citation.Provider = provider
			citation.Type = "web" // If provider exists, it's from web research
			hasData = true
		}

		// Extract score
		if score, ok := meta["score"].(float64); ok {
			citation.Score = score
		}

		// Extract publication date
		if publishedDate, ok := meta["publishedDate"].(string); ok && publishedDate != "" {
			citation.PublishedDate = publishedDate
		} else if pubDate, ok := meta["published_date"].(string); ok && pubDate != "" {
			citation.PublishedDate = pubDate
		} else if date, ok := meta["date"].(string); ok && date != "" {
			citation.PublishedDate = date
		}

		// Extract author
		if author, ok := meta["author"].(string); ok && author != "" {
			citation.Author = author
		} else if authors, ok := meta["authors"].(string); ok && authors != "" {
			citation.Author = authors
		}

		// Only add if we found meaningful data
		if hasData {
			citations = append(citations, citation)
		}
	}

	return citations
}

// displayCitations prints formatted citations to stderr
func displayCitations(citations []Citation) {
	if len(citations) == 0 {
		return
	}

	fmt.Fprintf(os.Stderr, "\n📚 Sources:\n")

	// Separate web and local sources
	var webSources, localSources []Citation
	for _, cit := range citations {
		if cit.Type == "web" {
			webSources = append(webSources, cit)
		} else {
			localSources = append(localSources, cit)
		}
	}

	// Display web research sources first
	if len(webSources) > 0 {
		fmt.Fprintf(os.Stderr, "\n🌐 Web Research:\n")
		for i, cit := range webSources {
			fmt.Fprintf(os.Stderr, "   [%d] ", i+1)
			if cit.Title != "" {
				fmt.Fprintf(os.Stderr, "%s\n", cit.Title)
			} else {
				fmt.Fprintf(os.Stderr, "Web Source\n")
			}

			// Display author if available
			if cit.Author != "" {
				fmt.Fprintf(os.Stderr, "       ✍️  %s", cit.Author)
				if cit.PublishedDate != "" {
					fmt.Fprintf(os.Stderr, " • %s", cit.PublishedDate)
				}
				fmt.Fprintf(os.Stderr, "\n")
			} else if cit.PublishedDate != "" {
				fmt.Fprintf(os.Stderr, "       📅 %s\n", cit.PublishedDate)
			}

			if cit.URL != "" {
				fmt.Fprintf(os.Stderr, "       🔗 %s\n", cit.URL)
			}
			if cit.Provider != "" {
				fmt.Fprintf(os.Stderr, "       📡 Provider: %s", cit.Provider)
				if cit.Score > 0 {
					fmt.Fprintf(os.Stderr, " (score: %.2f)", cit.Score)
				}
				fmt.Fprintf(os.Stderr, "\n")
			}
		}
	}

	// Display local context sources
	if len(localSources) > 0 {
		fmt.Fprintf(os.Stderr, "\n📖 Local Context:\n")
		for i, cit := range localSources {
			fmt.Fprintf(os.Stderr, "   [%d] ", i+1)
			if cit.Title != "" {
				fmt.Fprintf(os.Stderr, "%s\n", cit.Title)
			} else {
				fmt.Fprintf(os.Stderr, "Local Document\n")
			}
			if cit.URL != "" {
				fmt.Fprintf(os.Stderr, "       📄 %s\n", cit.URL)
			}
		}
	}

	fmt.Fprintf(os.Stderr, "\n")
}

// buildDocIDToCitationMap creates a mapping from document IDs to citation numbers
func buildDocIDToCitationMap(docs []*pb.Document, citations []Citation) map[string]int {
	docIDMap := make(map[string]int)

	// Create a map from URL to citation index (for web sources) and doc_id to index (for local sources)
	urlToCitationIdx := make(map[string]int)
	docIDToCitationIdx := make(map[string]int)

	for i, cit := range citations {
		citationNum := i + 1 // 1-indexed for display
		if cit.URL != "" {
			urlToCitationIdx[cit.URL] = citationNum
		}
	}

	// Now map each document's doc_id to its citation number
	for _, doc := range docs {
		docID := doc.GetDocId()
		if docID == "" {
			continue
		}

		// Try to find this doc in citations by matching URL in metadata
		metadata := doc.GetMetadata()
		if metadata != "" {
			var meta map[string]any
			if err := json.Unmarshal([]byte(metadata), &meta); err == nil {
				// Check for URL match
				if url, ok := meta["url"].(string); ok && url != "" {
					if citNum, found := urlToCitationIdx[url]; found {
						docIDMap[docID] = citNum
						continue
					}
				} else if url, ok := meta["citation_url"].(string); ok && url != "" {
					if citNum, found := urlToCitationIdx[url]; found {
						docIDMap[docID] = citNum
						continue
					}
				}
			}
		}

		// If no URL match, use sequential numbering for local docs
		if _, exists := docIDToCitationIdx[docID]; !exists {
			// Find the citation index for this doc (may be a local source without URL)
			for i, cit := range citations {
				if cit.Type == "local" {
					// For local sources without URL match, use doc_id directly if available in title/metadata
					docIDToCitationIdx[docID] = i + 1
					break
				}
			}
		}
		if citNum, found := docIDToCitationIdx[docID]; found {
			docIDMap[docID] = citNum
		}
	}

	return docIDMap
}

// processInlineCitations replaces [doc-id] markers with [N] citation numbers
func processInlineCitations(text string, docIDMap map[string]int) string {
	// Match patterns like [doc-id], [abc123], [document-name], etc.
	// The LLM is instructed to use [doc-id] format
	re := regexp.MustCompile(`\[([a-zA-Z0-9_\-\.]+)\]`)

	result := re.ReplaceAllStringFunc(text, func(match string) string {
		// Extract doc-id from [doc-id]
		docID := match[1 : len(match)-1] // Remove [ and ]

		// Check if this is a known document ID
		if citNum, found := docIDMap[docID]; found {
			return fmt.Sprintf("[%d]", citNum)
		}

		// If not found, leave as-is (might be intentional bracketed text)
		return match
	})

	return result
}
