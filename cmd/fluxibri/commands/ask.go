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
	"regexp"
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
				return fmt.Errorf("config load failed: %w", err)
			}
			EnsureAskDefaults()
			addr := ResolveOrchestratorAddr()
			fmt.Fprintf(os.Stderr, "[ask] Connecting to orchestrator at %s...\n", addr)

			conn, err := DialOrchestrator(addr)
			if err != nil {
				return fmt.Errorf("failed to connect to orchestrator at %s: %w", addr, err)
			}
			defer func() {
				_ = conn.Close()
			}()
			fmt.Fprintf(os.Stderr, "[ask] ✓ Connected to orchestrator\n")

			ctx := context.Background()
			if askTimeout > 0 {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, time.Duration(askTimeout)*time.Second)
				defer cancel()
				fmt.Fprintf(os.Stderr, "[ask] Timeout set to %ds\n", askTimeout)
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
				fmt.Fprintf(os.Stderr, "[ask] Starting HUD (client ID: %s)\n", clientID[:8])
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
			} else {
				fmt.Fprintf(os.Stderr, "[ask] HUD disabled (non-interactive mode)\n")
			}

			var streamCancel context.CancelFunc
			var streamOutcomeCh <-chan streamOutcome
			if hudMeta != nil {
				fmt.Fprintf(os.Stderr, "[ask] Starting token stream listener\n")
				streamCtx, cancel := context.WithCancel(context.Background())
				streamCancel = cancel
				streamOutcomeCh = startTokenStream(streamCtx, hudMeta)
				defer func() {
					if streamCancel != nil {
						streamCancel()
					}
				}()
			}

			fmt.Fprintf(os.Stderr, "[ask] Sending query to orchestrator...\n")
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
				fmt.Fprintf(os.Stderr, "[ask] Client ID attached to request\n")
			}

			fmt.Fprintf(os.Stderr, "[ask] Waiting for response...\n")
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
			fmt.Fprintf(os.Stderr, "[ask] ✓ Received response from orchestrator\n")

			var streamedText string
			if streamOutcomeCh != nil {
				fmt.Fprintf(os.Stderr, "[ask] Waiting for token stream to complete...\n")

				// Give stream a grace period to receive final tokens after gRPC response
				// The gRPC response arrives immediately but Redis pub/sub may have buffered tokens
				graceTimeout := time.NewTimer(3 * time.Second)
				defer graceTimeout.Stop()

				select {
				case outcome := <-streamOutcomeCh:
					graceTimeout.Stop()
					if outcome.err != nil && !errors.Is(outcome.err, context.Canceled) {
						fmt.Fprintf(os.Stderr, "\n[ask] stream error: %v\n", outcome.err)
					}
					streamedText = outcome.text
					fmt.Fprintf(os.Stderr, "[ask] ✓ Token stream complete (%d chars streamed)\n", len(streamedText))
				case <-graceTimeout.C:
					// Grace period expired - cancel stream and use whatever we have
					fmt.Fprintf(os.Stderr, "[ask] ⏱️  Stream grace period elapsed, completing...\n")
					if streamCancel != nil {
						streamCancel()
					}
					// Wait briefly for cancellation to propagate
					select {
					case outcome := <-streamOutcomeCh:
						streamedText = outcome.text
						fmt.Fprintf(os.Stderr, "[ask] ✓ Token stream complete (%d chars streamed)\n", len(streamedText))
					case <-time.After(500 * time.Millisecond):
						fmt.Fprintf(os.Stderr, "[ask] ⚠️ Stream did not complete after cancellation\n")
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
				// Process citations in the answer text
				answer = processInlineCitations(answer, docIDMap)
				// Also process citations in streamed text if available
				if streamedText != "" {
					streamedText = processInlineCitations(streamedText, docIDMap)
				}
			}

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

			// Display source citations (always show when available)
			if len(resp.GetRetrievedDocs()) > 0 {
				citations := extractCitationsFromDocs(resp.GetRetrievedDocs())
				if len(citations) > 0 {
					displayCitations(citations)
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
		fmt.Fprintf(os.Stderr, "[HUD] Config load error: %v\n", err)
		close(metaCh)
		return func() {}, metaCh
	}

	redisAddr := config.RedisAddr()
	fmt.Fprintf(os.Stderr, "[HUD] Connecting to Redis at %s\n", redisAddr)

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
	fmt.Fprintf(os.Stderr, "[HUD] ✓ Connected to Redis\n")
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer rdb.Close()
		defer close(metaCh)

		announceChannel := "status-announce:" + clientID
		fmt.Fprintf(os.Stderr, "[HUD] Subscribing to %s\n", announceChannel)

		annSub := rdb.Subscribe(ctx, announceChannel)
		defer annSub.Close()

		if _, err := annSub.Receive(ctx); err != nil {
			fmt.Fprintf(os.Stderr, "[HUD] HUD subscription failed: %v\n", err)
			return
		}
		fmt.Fprintf(os.Stderr, "[HUD] ✓ Subscribed to status announcements\n")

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
					fmt.Fprintln(os.Stderr, notice)
					printed = true
				}

				if hud == nil {
					statusChannel := "status:" + jobID
					fmt.Fprintf(os.Stderr, "[HUD] Subscribing to %s\n", statusChannel)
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
					fmt.Fprintf(os.Stderr, "[HUD] Token echo disabled; dedicated stream will render tokens\n")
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
			fmt.Fprintf(os.Stderr, "[STREAM] Config load error: %v\n", err)
			out <- streamOutcome{err: err}
			return
		}

		redisAddr := config.RedisAddr()
		fmt.Fprintf(os.Stderr, "[STREAM] Connecting to Redis at %s\n", redisAddr)

		rdb := redis.NewClient(&redis.Options{
			Addr:        redisAddr,
			Password:    config.RedisPassword(),
			PoolSize:    config.RedisPoolSize(),
			PoolTimeout: config.RedisPoolTimeout(),
		})
		defer rdb.Close()

		var builder strings.Builder
		var currentSub *redis.PubSub
		var currentCh <-chan *redis.Message
		var currentStream string
		var tokenCount int

		fmt.Fprintf(os.Stderr, "[STREAM] Waiting for job metadata...\n")

		for {
			select {
			case <-ctx.Done():
				if currentSub != nil {
					_ = currentSub.Close()
				}
				if ctx.Err() != context.Canceled {
					fmt.Fprintf(os.Stderr, "[STREAM] Context done: %v\n", ctx.Err())
					out <- streamOutcome{text: builder.String(), err: ctx.Err()}
				} else {
					out <- streamOutcome{text: builder.String(), err: context.Canceled}
				}
				return
			case meta, ok := <-metaCh:
				if !ok {
					metaCh = nil
					if currentSub == nil {
						fmt.Fprintf(os.Stderr, "[STREAM] Metadata channel closed, no active stream\n")
						out <- streamOutcome{text: builder.String()}
						return
					}
					// HUD signaled no more tier escalations, but we have an active stream
					// Return immediately with what we have - the grace period in ask.go will handle stragglers
					fmt.Fprintf(os.Stderr, "[STREAM] Metadata channel closed, returning accumulated tokens (%d chars)\n", builder.Len())
					out <- streamOutcome{text: builder.String()}
					return
				}
				nextStream := strings.TrimSpace(meta.AttemptJobID)
				if nextStream == "" {
					nextStream = strings.TrimSpace(meta.JobID)
				}
				if nextStream == "" || nextStream == currentStream {
					continue
				}
				if currentSub != nil {
					fmt.Fprintf(os.Stderr, "[STREAM] Closing previous stream: %s\n", currentStream)
					_ = currentSub.Close()
					currentCh = nil
					currentSub = nil
				}

				streamChannel := "stream:" + nextStream
				fmt.Fprintf(os.Stderr, "[STREAM] Subscribing to %s\n", streamChannel)

				sub := rdb.Subscribe(ctx, streamChannel)
				if _, err := sub.Receive(ctx); err != nil {
					fmt.Fprintf(os.Stderr, "[STREAM] Subscription failed: %v\n", err)
					out <- streamOutcome{text: builder.String(), err: err}
					_ = sub.Close()
					return
				}
				fmt.Fprintf(os.Stderr, "[STREAM] ✓ Subscribed, waiting for tokens...\n")
				currentSub = sub
				currentCh = sub.Channel()
				currentStream = nextStream
				tokenCount = 0
				if builder.Len() > 0 {
					fmt.Println()
				}
			case msg, ok := <-currentCh:
				if !ok {
					// Stream closed (likely due to escalation or completion)
					// Flush accumulated tokens before switching streams
					if builder.Len() > 0 {
						fmt.Fprintf(os.Stderr, "[STREAM] Stream closed, flushing %d chars\n", builder.Len())
					}
					if currentSub != nil {
						_ = currentSub.Close()
					}
					currentSub = nil
					currentCh = nil
					// If no more metadata expected, return accumulated text
					if metaCh == nil {
						out <- streamOutcome{text: builder.String()}
						return
					}
					// Otherwise continue waiting for next tier's stream
					continue
				}
				payload := msg.Payload
				if payload == "" {
					continue
				}
				tokenCount++
				builder.WriteString(payload)
				fmt.Print(payload)

				// Log first token and periodic updates
				if tokenCount == 1 {
					fmt.Fprintf(os.Stderr, "[STREAM] ✓ First token received\n")
				} else if tokenCount%50 == 0 {
					fmt.Fprintf(os.Stderr, "[STREAM] Received %d tokens (%d chars)\n", tokenCount, builder.Len())
				}
			}
		}
	}()
	return out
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
