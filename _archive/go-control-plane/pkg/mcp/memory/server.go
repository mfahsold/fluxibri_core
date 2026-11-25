package memory

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	_ "github.com/mattn/go-sqlite3"
	"github.com/mfahsold/fluxibri_core/pkg/config"
)

type MemoryServer struct {
	dbPath       string
	embeddingURL string
	db           *sql.DB
}

func NewMemoryServer() *MemoryServer {
	return &MemoryServer{
		dbPath:       config.GetStringWithFallback("MEMORY_DB_PATH", "/data/fluxibri-eternal-memory.db"),
		embeddingURL: config.GetStringWithFallback("EMBEDDING_URL", "http://llama-box-api-eco.llama-box-system.svc.cluster.local:8080/v1/embeddings"),
	}
}

func (s *MemoryServer) Initialize() error {
	var err error
	s.db, err = sql.Open("sqlite3", s.dbPath)
	if err != nil {
		return fmt.Errorf("failed to open db: %w", err)
	}

	// SOTA 2026: Performance pragmas
	if _, err := s.db.Exec("PRAGMA journal_mode=WAL"); err != nil {
		return err
	}
	if _, err := s.db.Exec("PRAGMA busy_timeout=5000"); err != nil {
		return err
	}

	query := `
	CREATE TABLE IF NOT EXISTS memories (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		repo_id TEXT,
		category TEXT,
		key TEXT,
		content TEXT NOT NULL,
		metadata TEXT,
		embedding BLOB,
		timestamp DATETIME DEFAULT CURRENT_TIMESTAMP
	)
	`
	if _, err := s.db.Exec(query); err != nil {
		return fmt.Errorf("failed to create table: %w", err)
	}

	return nil
}

func (s *MemoryServer) ServeStdio() error {
	if err := s.Initialize(); err != nil {
		return err
	}
	defer s.db.Close()

	mcpServer := server.NewMCPServer("fluxibri_memory", "1.1.4")
	mcpServer.AddTool(s.rememberTool(), s.HandleRemember)
	mcpServer.AddTool(s.recallTool(), s.HandleRecall)
	mcpServer.AddTool(s.searchSemanticTool(), s.HandleSearchSemantic)

	return server.ServeStdio(mcpServer)
}

func (s *MemoryServer) ServeSSE(port string) error {
	if err := s.Initialize(); err != nil {
		return err
	}
	defer s.db.Close()

	mcpServer := server.NewMCPServer("fluxibri_memory", "1.1.4")
	mcpServer.AddTool(s.rememberTool(), s.HandleRemember)
	mcpServer.AddTool(s.recallTool(), s.HandleRecall)
	mcpServer.AddTool(s.searchSemanticTool(), s.HandleSearchSemantic)

	// SOTA 2026: Official SSE implementation for cluster routing
	// Uses http://localhost:<port> as base, mounting /sse and /messages automatically
	sseServer := server.NewSSEServer(mcpServer, server.WithBaseURL("http://localhost:"+port))

	fmt.Printf("SSE Server listening on :%s\n", port)
	return sseServer.Start(":" + port)
}

// -- Tools --

func (s *MemoryServer) rememberTool() mcp.Tool {
	return mcp.NewTool(
		"remember",
		mcp.WithDescription("Store information in eternal memory with semantic indexing."),
		mcp.WithString("content", mcp.Description("Content to store"), mcp.Required()),
		mcp.WithString("repo_id", mcp.Description("Repository or project ID (default: 'default')")),
		mcp.WithString("category", mcp.Description("Category tag (default: 'general')")),
		mcp.WithString("key", mcp.Description("Optional unique key")),
		mcp.WithString("metadata", mcp.Description("Optional metadata JSON string")),
	)
}

func (s *MemoryServer) recallTool() mcp.Tool {
	return mcp.NewTool(
		"recall",
		mcp.WithDescription("Keyword search in eternal memory."),
		mcp.WithString("query", mcp.Description("Search query"), mcp.Required()),
		mcp.WithString("repo_id", mcp.Description("Repository ID (default: 'default')")),
		mcp.WithString("category", mcp.Description("Optional category filter")),
		mcp.WithNumber("limit", mcp.Description("Max results (default: 5)")),
	)
}

func (s *MemoryServer) searchSemanticTool() mcp.Tool {
	return mcp.NewTool(
		"search_semantic",
		mcp.WithDescription("Semantic search in eternal memory."),
		mcp.WithString("query", mcp.Description("Search query"), mcp.Required()),
		mcp.WithString("repo_id", mcp.Description("Repository ID (default: 'default')")),
		mcp.WithNumber("limit", mcp.Description("Max results (default: 3)")),
	)
}

// -- Handlers --

func (s *MemoryServer) HandleRemember(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args, ok := request.Params.Arguments.(map[string]interface{})
	if !ok {
		return mcp.NewToolResultError("Invalid arguments format"), nil
	}

	content, ok := args["content"].(string)
	if !ok || content == "" {
		return mcp.NewToolResultError("Content is required"), nil
	}

	repoID, ok := args["repo_id"].(string)
	if !ok {
		repoID = "default"
	}

	category, ok := args["category"].(string)
	if !ok {
		category = "general"
	}

	key, _ := args["key"].(string)
	metadataStr, _ := args["metadata"].(string)

	emb, err := s.getEmbedding(content)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Warning: failed to get embedding: %v\n", err)
	}

	var embBlob []byte
	if emb != nil {
		embBlob = float32ToByte(emb)
	}

	_, err = s.db.Exec(
		"INSERT INTO memories (repo_id, category, key, content, metadata, embedding) VALUES (?, ?, ?, ?, ?, ?)",
		repoID, category, key, content, metadataStr, embBlob,
	)
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("DB Error: %v", err)), nil
	}

	preview := content
	if len(preview) > 50 {
		preview = preview[:50] + "..."
	}
	return mcp.NewToolResultText(fmt.Sprintf("Successfully remembered for %s: %s", repoID, preview)), nil
}

func (s *MemoryServer) HandleRecall(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args, ok := request.Params.Arguments.(map[string]interface{})
	if !ok {
		return mcp.NewToolResultError("Invalid arguments format"), nil
	}

	query, ok := args["query"].(string)
	if !ok || query == "" {
		return mcp.NewToolResultError("Query is required"), nil
	}

	repoID, ok := args["repo_id"].(string)
	if !ok {
		repoID = "default"
	}

	category, _ := args["category"].(string)

	limit, ok := args["limit"].(float64)
	if !ok || limit == 0 {
		limit = 5
	}

	sqlQuery := "SELECT timestamp, category, content FROM memories WHERE (content LIKE ? OR key LIKE ?) AND repo_id = ?"
	sqlArgs := []interface{}{"%" + query + "%", "%" + query + "%", repoID}

	if category != "" {
		sqlQuery += " AND category = ?"
		sqlArgs = append(sqlArgs, category)
	}
	sqlQuery += " ORDER BY timestamp DESC LIMIT ?"
	sqlArgs = append(sqlArgs, int(limit))

	rows, err := s.db.Query(sqlQuery, sqlArgs...)
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("DB Error: %v", err)), nil
	}
	defer rows.Close()

	var results []string
	for rows.Next() {
		var ts, cat, content string
		if err := rows.Scan(&ts, &cat, &content); err != nil {
			continue
		}
		results = append(results, fmt.Sprintf("[%s] (%s): %s", ts, cat, content))
	}

	if len(results) == 0 {
		return mcp.NewToolResultText("No matches."), nil
	}
	return mcp.NewToolResultText(strings.Join(results, "\n---\n")), nil
}

func (s *MemoryServer) HandleSearchSemantic(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args, ok := request.Params.Arguments.(map[string]interface{})
	if !ok {
		return mcp.NewToolResultError("Invalid arguments format"), nil
	}

	query, ok := args["query"].(string)
	if !ok || query == "" {
		return mcp.NewToolResultError("Query is required"), nil
	}

	repoID, ok := args["repo_id"].(string)
	if !ok {
		repoID = "default"
	}

	limit, ok := args["limit"].(float64)
	if !ok || limit == 0 {
		limit = 3
	}

	queryEmb, err := s.getEmbedding(query)
	if err != nil || queryEmb == nil {
		fmt.Fprintf(os.Stderr, "Fallback to recall due to embedding failure: %v\n", err)
		return s.HandleRecall(ctx, request)
	}

	rows, err := s.db.Query("SELECT timestamp, category, content, embedding FROM memories WHERE repo_id = ? AND embedding IS NOT NULL", repoID)
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("DB Error: %v", err)), nil
	}
	defer rows.Close()

	type result struct {
		score   float64
		content string
	}
	var scoredResults []result

	for rows.Next() {
		var ts, cat, content string
		var blob []byte
		if err := rows.Scan(&ts, &cat, &content, &blob); err != nil {
			continue
		}

		vec := byteToFloat32(blob)
		if len(vec) != len(queryEmb) {
			continue
		}

		sim := cosineSimilarity(queryEmb, vec)
		scoredResults = append(scoredResults, result{score: sim, content: content})
	}

	sort.Slice(scoredResults, func(i, j int) bool {
		return scoredResults[i].score > scoredResults[j].score
	})

	var output []string
	count := 0
	for _, r := range scoredResults {
		if count >= int(limit) {
			break
		}
		output = append(output, fmt.Sprintf("[Score: %.2f] %s", r.score, r.content))
		count++
	}

	if len(output) == 0 {
		return mcp.NewToolResultText("No semantic matches."), nil
	}
	return mcp.NewToolResultText(strings.Join(output, "\n---\n")), nil
}

// -- Helpers --

func (s *MemoryServer) getEmbedding(text string) ([]float32, error) {
	payload := map[string]interface{}{
		"input": text,
		"model": "embedding",
	}
	body, _ := json.Marshal(payload)

	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Post(s.embeddingURL, "application/json", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("status %d", resp.StatusCode)
	}

	var result struct {
		Data []struct {
			Embedding []float32 `json:"embedding"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}

	if len(result.Data) > 0 {
		return result.Data[0].Embedding, nil
	}
	return nil, fmt.Errorf("no embedding data")
}

func cosineSimilarity(a, b []float32) float64 {
	var dot, magA, magB float64
	for i := 0; i < len(a); i++ {
		dot += float64(a[i] * b[i])
		magA += float64(a[i] * a[i])
		magB += float64(b[i] * b[i])
	}
	if magA == 0 || magB == 0 {
		return 0
	}
	return dot / (math.Sqrt(magA) * math.Sqrt(magB))
}

func float32ToByte(floats []float32) []byte {
	buf := new(bytes.Buffer)
	for _, f := range floats {
		binary.Write(buf, binary.LittleEndian, f)
	}
	return buf.Bytes()
}

func byteToFloat32(b []byte) []float32 {
	count := len(b) / 4
	floats := make([]float32, count)
	r := bytes.NewReader(b)
	for i := 0; i < count; i++ {
		binary.Read(r, binary.LittleEndian, &floats[i])
	}
	return floats
}
