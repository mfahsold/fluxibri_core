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
			
			// Display token metrics (if available)
			if !quiet && resp.GetTotalTokens() > 0 {
				fmt.Fprintf(os.Stderr, "\n📊 Performance:\n")
				fmt.Fprintf(os.Stderr, "   Tokens: %d\n", resp.GetTotalTokens())
				if resp.GetTokensPerSecond() > 0 {
					fmt.Fprintf(os.Stderr, "   Speed: %.2f tokens/sec\n", resp.GetTokensPerSecond())
				}
				if resp.GetGenerationTimeMs() > 0 {
					fmt.Fprintf(os.Stderr, "   Time: %dms\n", resp.GetGenerationTimeMs())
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
					hud = NewStatusHUD(jobID, interactive, os.Stderr)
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
