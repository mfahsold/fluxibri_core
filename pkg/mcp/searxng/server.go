package searxng

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"

	// "os"
	// "strconv"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/mfahsold/fluxibri_core/pkg/config"
)

type SearXNGServer struct {
	host          string
	maxResults    int
	snippetLength int
}

func NewSearXNGServer() *SearXNGServer {
	return &SearXNGServer{
		host:          config.GetStringWithFallback("SEARXNG_HOST", "http://searxng.search.svc.cluster.local:8888"),
		maxResults:    config.GetIntWithFallback("SEARXNG_MAX_RESULTS", 5),
		snippetLength: config.GetIntWithFallback("SEARXNG_SNIPPET_LENGTH", 500),
	}
}

func (s *SearXNGServer) ServeStdio() error {
	mcpServer := server.NewMCPServer(
		"mcp-searxng",
		"1.0.0",
	)

	mcpServer.AddTool(s.searchTool(), s.HandleSearch)

	return server.ServeStdio(mcpServer)
}

func (s *SearXNGServer) searchTool() mcp.Tool {
	return mcp.NewTool(
		"web_search",
		mcp.WithDescription("Search the web using SearXNG (privacy-preserving)"),
		mcp.WithString("query", mcp.Description("Search query"), mcp.Required()),
		mcp.WithString("lang", mcp.Description("Language code (default: 'en')")),
		mcp.WithNumber("safesearch", mcp.Description("Safe search level 0-2 (default: 0)")),
	)
}

func (s *SearXNGServer) HandleSearch(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args, ok := request.Params.Arguments.(map[string]interface{})
	if !ok {
		return mcp.NewToolResultError("Invalid arguments format"), nil
	}

	query, ok := args["query"].(string)
	if !ok || query == "" {
		return mcp.NewToolResultError("Query is required"), nil
	}

	lang, ok := args["lang"].(string)
	if !ok || lang == "" {
		lang = "en"
	}

	safesearch, ok := args["safesearch"].(float64)
	if !ok {
		safesearch = 0
	}

	searchURL := fmt.Sprintf("%s/search", strings.TrimRight(s.host, "/"))
	params := url.Values{}
	params.Add("q", query)
	params.Add("format", "json")
	params.Add("lang", lang)
	params.Add("safesearch", fmt.Sprintf("%d", int(safesearch)))

	resp, err := http.Get(searchURL + "?" + params.Encode())
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("Failed to query SearXNG: %v", err)), nil
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return mcp.NewToolResultError(fmt.Sprintf("SearXNG returned status %d", resp.StatusCode)), nil
	}

	var result map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return mcp.NewToolResultError("Failed to decode response"), nil
	}

	results, ok := result["results"].([]interface{})
	if !ok {
		return mcp.NewToolResultText("No results found."), nil
	}

	var output strings.Builder
	output.WriteString(fmt.Sprintf("# Search Results for '%s'\n\n", query))

	count := 0
	for _, r := range results {
		if count >= s.maxResults {
			break
		}
		item, ok := r.(map[string]interface{})
		if !ok {
			continue
		}

		title, _ := item["title"].(string)
		urlStr, _ := item["url"].(string)
		content, _ := item["content"].(string)

		if len(content) > s.snippetLength {
			content = content[:s.snippetLength] + "..."
		}

		output.WriteString(fmt.Sprintf("%d. **[%s](%s)**\n   %s\n\n", count+1, title, urlStr, content))
		count++
	}

	return mcp.NewToolResultText(output.String()), nil
}
