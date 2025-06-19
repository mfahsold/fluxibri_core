package main

import (
	"flag"
	"fmt"
	json "github.com/goccy/go-json"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/russross/blackfriday/v2"
	"github.com/valyala/fasthttp"
)

// entry mirrors docs_index.json
type entry struct {
	Path  string `json:"path"`
	Title string `json:"title"`
}

func slug(p string) string {
	s := strings.ToLower(strings.TrimSuffix(filepath.ToSlash(p), filepath.Ext(p)))
	s = strings.ReplaceAll(s, "/", "-")
	s = strings.ReplaceAll(s, " ", "-")
	s = strings.ReplaceAll(s, "_", "-")
	return s
}

func loadContent(indexPath string) (nav string, body string, err error) {
	data, err := os.ReadFile(indexPath)
	if err != nil {
		return "", "", err
	}
	var list []entry
	if err := json.Unmarshal(data, &list); err != nil {
		return "", "", err
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Path < list[j].Path })
	var navB, bodyB strings.Builder
	prev := ""
	for _, e := range list {
		if filepath.Ext(e.Path) != ".md" {
			continue
		}
		md, err := os.ReadFile(e.Path)
		if err != nil {
			// Skip missing files so the hummingbird keeps flying.
			continue
		}
		rel := strings.TrimPrefix(filepath.ToSlash(e.Path), "docs/")
		folder := strings.SplitN(rel, "/", 2)[0]
		if folder == rel {
			folder = "docs"
		}
		if folder != prev {
			navB.WriteString(fmt.Sprintf("<li class=\"folder\" style=\"flex-basis:100%%;font-weight:bold\">%s</li>", folder))
			prev = folder
		}
		id := slug(e.Path)
		navB.WriteString(fmt.Sprintf("<li class=\"doc-link\"><a href=\"#%s\">%s</a></li>", id, e.Title))
		bodyB.WriteString(fmt.Sprintf("<article id=\"%s\">", id))
		bodyB.WriteString("<h2>" + e.Title + "</h2>")
		bodyB.Write(blackfriday.Run(md))
		bodyB.WriteString("</article>")
	}
	return navB.String(), bodyB.String(), nil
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

	nav, content, err := loadContent(*index)
	if err != nil {
		log.Fatalf("load docs: %v", err)
	}
	html, err := os.ReadFile(*tpl)
	if err != nil {
		log.Fatalf("read template: %v", err)
	}
	page := strings.Replace(string(html), "{{nav}}", nav, 1)
	page = strings.Replace(page, "{{content}}", content, 1)

	handler := func(ctx *fasthttp.RequestCtx) {
		ctx.SetContentType("text/html; charset=utf-8")
		ctx.SetBody([]byte(page))
	}

	log.Printf("internal docs at http://localhost:%s", *port)
	if err := fasthttp.ListenAndServe(":"+*port, handler); err != nil {
		log.Fatalf("listen: %v", err)
	}
}
