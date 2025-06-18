package main

import (
	"encoding/json"
	"flag"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/russross/blackfriday/v2"
	"github.com/valyala/fasthttp"
)

// entry mirrors docs_index.json
type entry struct {
	Path  string `json:"path"`
	Title string `json:"title"`
}

func loadContent(indexPath string) (string, error) {
	data, err := os.ReadFile(indexPath)
	if err != nil {
		return "", err
	}
	var list []entry
	if err := json.Unmarshal(data, &list); err != nil {
		return "", err
	}
	var b strings.Builder
	for _, e := range list {
		if filepath.Ext(e.Path) != ".md" {
			continue
		}
		md, err := os.ReadFile(e.Path)
		if err != nil {
			// Skip missing files so the hummingbird keeps flying.
			continue
		}
		b.WriteString("<article>")
		b.WriteString("<h2>" + e.Title + "</h2>")
		b.Write(blackfriday.Run(md))
		b.WriteString("</article>")
	}
	return b.String(), nil
}

func main() {
	envPort := os.Getenv("DOC_PORT")
	port := flag.String("port", "8090", "listen port")
	index := flag.String("index", "docs_index.json", "path to docs_index.json")
	tpl := flag.String("template", "docs/internal_docs.html", "HTML template")
	flag.Parse()

	if envPort != "" {
		*port = envPort
	}

	content, err := loadContent(*index)
	if err != nil {
		log.Fatalf("load docs: %v", err)
	}
	html, err := os.ReadFile(*tpl)
	if err != nil {
		log.Fatalf("read template: %v", err)
	}
	page := strings.Replace(string(html), "{{content}}", content, 1)

	handler := func(ctx *fasthttp.RequestCtx) {
		ctx.SetContentType("text/html; charset=utf-8")
		ctx.SetBody([]byte(page))
	}

	log.Printf("internal docs at http://localhost:%s", *port)
	if err := fasthttp.ListenAndServe(":"+*port, handler); err != nil {
		log.Fatalf("listen: %v", err)
	}
}
