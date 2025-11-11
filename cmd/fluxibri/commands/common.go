// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package commands

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/joho/godotenv"
	pb "github.com/mfahsold/fluxibri_core/internal/gen/proto/go/fluxibri/orchestrator"
	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/grpcutil"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/spf13/viper"
	"google.golang.org/grpc"
	"google.golang.org/grpc/keepalive"
)

var quiet bool

// SetQuiet toggles noisy output for commands sharing the ask helpers.
func SetQuiet(v bool) { quiet = v }

const fluxSystemPrompt = "You are Fluxibri, the in-house assistant for Fluxibri employees. Base answers strictly on the provided context; if the context does not contain the information, respond that it is unavailable. Use a concise, professional tone and include inline citations like [doc-id] referencing the documents you rely on.\n\n[CONTEXT]\n{context}\n\n[QUESTION]\n{prompt}"

// EnsureAskDefaults wires default prompt/hook values and persists them to .env.local when missing.
func EnsureAskDefaults() {
	updates := map[string]string{}
	if strings.TrimSpace(viper.GetString("SYSTEM_PROMPT")) == "" {
		os.Setenv("SYSTEM_PROMPT", fluxSystemPrompt)
		viper.Set("SYSTEM_PROMPT", fluxSystemPrompt)
		updates["SYSTEM_PROMPT"] = fluxSystemPrompt
	}
	if strings.TrimSpace(viper.GetString("PROMPT_PREPROCESSOR")) == "" && strings.TrimSpace(viper.GetString("PROMPT_PREPROCESSOR_ENABLED")) == "" {
		os.Setenv("PROMPT_PREPROCESSOR", "1")
		viper.Set("PROMPT_PREPROCESSOR", "1")
		updates["PROMPT_PREPROCESSOR"] = "1"
	}
	persistLocalEnv(updates)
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

// AppendChatLog stores ask/answer history to JSONL chat logs under ~/.fluxibri/chat.
func AppendChatLog(session, question, answer string, docs []*pb.Document) error {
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

// PrintChatHistory writes the stored JSONL chat history to the provided writer.
func PrintChatHistory(w io.Writer, session string) error {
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

// GetSessionTurnCount returns the number of user/assistant turn pairs in the session.
// Returns 0 if the session file doesn't exist or is empty.
func GetSessionTurnCount(session string) int {
	path, err := chatLogPath(session)
	if err != nil {
		return 0
	}
	f, err := os.Open(path)
	if err != nil {
		return 0 // File doesn't exist or can't be opened
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	userCount := 0
	for scanner.Scan() {
		var entry chatLogEntry
		if err := json.Unmarshal(scanner.Bytes(), &entry); err != nil {
			continue
		}
		if entry.Role == "user" {
			userCount++
		}
	}
	return userCount // Number of turn pairs = number of user messages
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

// ResolveOrchestratorAddr determines the best endpoint for the orchestrator service.
// Resolution order:
// 1. ORCHESTRATOR_ADDR env var (explicit override)
// 2. dev-up state file (ephemeral dev ports)
// 3. Docker Compose port detection (when stack is running)
// 4. ORCHESTRATOR_HOST:ORCHESTRATOR_GRPC_PORT (defaults to localhost:9000)
func ResolveOrchestratorAddr() string {
	// 1. Explicit override via ORCHESTRATOR_ADDR
	if addr := strings.TrimSpace(viper.GetString("ORCHESTRATOR_ADDR")); addr != "" {
		return addr
	}
	// 2. Dev-up state file (ephemeral ports)
	if addr := OrchestratorAddrFromDevUpState(); addr != "" {
		return addr
	}
	// 3. Detect from running Compose stack
	if addr := OrchestratorAddrFromCompose(); addr != "" {
		return addr
	}
	// 4. Fallback to configured host:port
	host := viper.GetString("ORCHESTRATOR_HOST")
	if host == "" {
		host = "localhost"
	}
	return fmt.Sprintf("%s:%d", host, config.OrchestratorPortInt())
}

// OrchestratorAddrFromDevUpState inspects the dev-up state file for a dynamic port override.
func OrchestratorAddrFromDevUpState() string {
	path := DevUpStatePath()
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

// OrchestratorAddrFromCompose detects the orchestrator endpoint from a running Docker Compose stack.
// Returns "orchestrator:9000" if the orchestrator service is running (preferring internal Docker network),
// or "localhost:PORT" if the orchestrator service is exposed on a published port.
func OrchestratorAddrFromCompose() string {
	// First check if orchestrator service is running in Docker network
	if isOrchestratorInDockerNetwork() {
		return "orchestrator:9000"
	}

	// Fallback: check if orchestrator port is published to host
	if port := detectComposeOrchestratorPort(); port > 0 {
		return fmt.Sprintf("localhost:%d", port)
	}
	return ""
}

// ComposeServiceRunning returns true if the given compose service appears running.
func ComposeServiceRunning(service string) bool {
	// Delegate to the error-returning variant and suppress errors here.
	ok, _ := ComposeServiceRunningWithError(service)
	return ok
}

// ComposeServiceRunningWithError returns whether the service appears running,
// and the error from docker compose (if any) for callers that want to surface hints.
func ComposeServiceRunningWithError(service string) (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "docker", "compose", "-f", "deploy/compose/docker-compose.yml", "ps", "--format", "json", service)
	output, err := cmd.Output()
	if err != nil {
		return false, err
	}
	scanner := bufio.NewScanner(strings.NewReader(string(output)))
	for scanner.Scan() {
		var entry struct {
			Name   string `json:"Name"`
			State  string `json:"State"`
			Status string `json:"Status"`
		}
		if err := json.Unmarshal(scanner.Bytes(), &entry); err != nil {
			continue
		}
		if strings.Contains(entry.Name, service) && (entry.State == "running" || strings.Contains(entry.Status, "Up")) {
			return true, nil
		}
	}
	return false, nil
}

// isOrchestratorInDockerNetwork checks if the orchestrator service is running in Docker
func isOrchestratorInDockerNetwork() bool { return ComposeServiceRunning("orchestrator") }

// detectComposeOrchestratorPort inspects docker compose ps for the orchestrator->9000 published port.
// DetectComposePort returns host published port for a service's container port.
func DetectComposePort(service string, internalPort int) int {
	cmd := exec.Command("docker", "compose", "-f", "deploy/compose/docker-compose.yml", "ps", "--format", "json", service)
	output, err := cmd.Output()
	if err != nil {
		return 0
	}
	scanner := bufio.NewScanner(strings.NewReader(string(output)))
	for scanner.Scan() {
		var entry struct {
			Publishers []struct {
				PublishedPort int `json:"PublishedPort"`
				TargetPort    int `json:"TargetPort"`
			} `json:"Publishers"`
		}
		if err := json.Unmarshal(scanner.Bytes(), &entry); err != nil {
			continue
		}
		for _, pub := range entry.Publishers {
			if pub.TargetPort == internalPort && pub.PublishedPort > 0 {
				return pub.PublishedPort
			}
		}
	}
	return 0
}

func detectComposeOrchestratorPort() int { return DetectComposePort("orchestrator", 9000) }

// ComposePSRow is a simplified view of docker compose ps output used by the TUI.
type ComposePSRow struct {
	Service string
	Ports   string
}

// ComposePSListing returns a normalized listing of compose services with minimal fields.
// It parses `docker compose ps --format json` line-oriented JSON.
func ComposePSListing() ([]ComposePSRow, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "docker", "compose", "-f", "deploy/compose/docker-compose.yml", "ps", "--format", "json")
	out, err := cmd.Output()
	if err != nil || len(out) == 0 {
		return nil, err
	}
	rows := make([]ComposePSRow, 0, 8)
	scanner := bufio.NewScanner(strings.NewReader(string(out)))
	for scanner.Scan() {
		var entry struct {
			Name    string `json:"Name"`
			Service string `json:"Service"`
			Ports   string `json:"Ports"`
			Status  string `json:"Status"`
		}
		if err := json.Unmarshal(scanner.Bytes(), &entry); err != nil {
			continue
		}
		svc := strings.TrimSpace(entry.Service)
		if svc == "" {
			svc = strings.TrimSpace(entry.Name)
		}
		rows = append(rows, ComposePSRow{Service: svc, Ports: strings.TrimSpace(entry.Ports)})
	}
	return rows, nil
}

// DevUpStatePath returns the path to the dev-up state file, ensuring the logs directory exists.
func DevUpStatePath() string {
	_ = os.MkdirAll("logs", 0o755)
	return filepath.Join("logs", "devup_state.json")
}

// DialOrchestrator dials the orchestrator gRPC service with the configured credentials.
func DialOrchestrator(addr string) (*grpc.ClientConn, error) {
	if addr == "" {
		host := config.GetStringWithFallback("ORCHESTRATOR_HOST", "localhost")
		port := config.GetStringWithFallback("ORCHESTRATOR_GRPC_PORT", "9000")
		addr = net.JoinHostPort(host, port)
	}
	opts, err := grpcDialOptions(addr)
	if err != nil {
		return nil, err
	}
	return grpc.NewClient(addr, opts...)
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
	opts := grpcutil.DefaultDialOptions(creds, grpc.WithKeepaliveParams(kp))
	if logging.GRPCEnabled() {
		opts = append(opts,
			grpc.WithUnaryInterceptor(logging.UnaryClientInterceptor),
			grpc.WithStreamInterceptor(logging.StreamClientInterceptor),
		)
	}
	return opts, nil
}

// GRPCDialOptions exposes the default gRPC dial options used by Fluxibri commands.
func GRPCDialOptions(addr string) ([]grpc.DialOption, error) {
	return grpcDialOptions(addr)
}

// GRPCDialOptionsWithKeepalive returns dial options with a custom keepalive policy.
func GRPCDialOptionsWithKeepalive(addr string, kp keepalive.ClientParameters) ([]grpc.DialOption, error) {
	return grpcDialOptionsWithKeepalive(addr, kp)
}

// WithHUDQuietScope temporarily toggles quiet output; useful for tests.
func WithHUDQuietScope(q bool, fn func()) {
	prev := quiet
	quiet = q
	fn()
	quiet = prev
}
