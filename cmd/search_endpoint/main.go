package main

import (
    "encoding/json"
    "fmt"
    "log"
    "net/http"
    "net/url"
    "os"
    "strings"
    "time"

    "github.com/PuerkitoBio/goquery"
)

type searxResult struct {
    Title        string  `json:"title"`
    URL          string  `json:"url"`
    Content      string  `json:"content"`
    Engine       string  `json:"engine"`
    PublishedDate string `json:"publishedDate"`
    Score        float64 `json:"score"`
}

type searxResponse struct {
    Query           string        `json:"query"`
    Results         []searxResult `json:"results"`
    Suggestions     []string      `json:"suggestions"`
    Answers        []string       `json:"answers"`
    Infoboxes      []interface{}  `json:"infoboxes"`
    NumberOfResults int           `json:"number_of_results"`
}

func ddgLiteSearch(q string, limit int) ([]searxResult, error) {
    u := "https://lite.duckduckgo.com/lite/?q=" + url.QueryEscape(q)
    client := &http.Client{Timeout: 6 * time.Second}
    req, _ := http.NewRequest(http.MethodGet, u, nil)
    req.Header.Set("User-Agent", "FluxibriWebResearch/1.0 (+https://fluxibri.ai)")
    resp, err := client.Do(req)
    if err != nil {
        return nil, err
    }
    defer resp.Body.Close()
    if resp.StatusCode != http.StatusOK {
        return nil, fmt.Errorf("ddg lite status %d", resp.StatusCode)
    }
    doc, err := goquery.NewDocumentFromReader(resp.Body)
    if err != nil {
        return nil, err
    }
    results := make([]searxResult, 0, limit)
    // The lite page uses table rows with links inside; pick first few anchors containing result titles
    doc.Find("a").EachWithBreak(func(i int, s *goquery.Selection) bool {
        if len(results) >= limit {
            return false
        }
        title := strings.TrimSpace(s.Text())
        href, ok := s.Attr("href")
        if title == "" || !ok { return true }
        if strings.HasPrefix(href, "/lite/?q=") { return true }
        if strings.HasPrefix(href, "javascript:") { return true }
        // resolve /l/?kh=-1&uddg=<encoded>
        if strings.HasPrefix(href, "/l/?") {
            if u2, err := url.Parse(href); err == nil {
                if uddg := u2.Query().Get("uddg"); uddg != "" {
                    if dec, err := url.QueryUnescape(uddg); err == nil {
                        href = dec
                    }
                }
            }
        }
        // ensure absolute URL
        if !strings.HasPrefix(href, "http://") && !strings.HasPrefix(href, "https://") {
            return true
        }
        results = append(results, searxResult{
            Title:   title,
            URL:     href,
            Content: "",
            Engine:  "duckduckgo-lite",
            Score:   float64(100 - len(results)),
        })
        return true
    })
    return results, nil
}

func handleSearch(w http.ResponseWriter, r *http.Request) {
    q := strings.TrimSpace(r.URL.Query().Get("q"))
    if q == "" {
        http.Error(w, "missing q", http.StatusBadRequest)
        return
    }
    limit := 3
    results, err := ddgLiteSearch(q, limit)
    if err != nil {
        http.Error(w, err.Error(), http.StatusBadGateway)
        return
    }
    resp := searxResponse{Query: q, Results: results, NumberOfResults: len(results)}
    w.Header().Set("Content-Type", "application/json")
    _ = json.NewEncoder(w).Encode(resp)
}

func main() {
    addr := ":8077"
    if v := strings.TrimSpace(os.Getenv("SEARCH_ENDPOINT_PORT")); v != "" {
        addr = ":" + v
    }
    mux := http.NewServeMux()
    mux.HandleFunc("/search", handleSearch)
    srv := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
    log.Printf("fluxsearch listening on %s", addr)
    if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
        log.Fatalf("listen: %v", err)
    }
}

