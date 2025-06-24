package main

import (
	"encoding/json"
	"flag"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/valyala/fasthttp"

	"github.com/mfahsold/llm_local/pkg/docs"
)

func main() {
	envPort := os.Getenv("DOC_PORT")
	port := flag.String("port", "8090", "listen port")
	index := flag.String("index", "docs_index.json", "path to docs_index.json")
	order := flag.String("nav-order", "docs/nav_order.yml", "navigation order YAML")
	searchPath := flag.String("search", "search_index.json", "path to search_index.json")
	tpl := flag.String("template", "docs/internal_docs.html", "HTML template")
	flag.Parse()

	if envPort != "" {
		*port = envPort
	}

	nav, docsMap, first, err := docs.LoadContent(*index, *order)
	if err != nil {
		log.Fatalf("load docs: %v", err)
	}
	searchEntries, err := docs.LoadSearch(*searchPath)
	if err != nil {
		log.Fatalf("load search index: %v", err)
	}
	html, err := os.ReadFile(*tpl)
	if err != nil {
		log.Fatalf("read template: %v", err)
	}
	base := strings.Replace(string(html), "{{nav}}", nav, 1)

	handler := func(ctx *fasthttp.RequestCtx) {
		path := strings.TrimPrefix(string(ctx.Path()), "/")
		if path == "search" {
			q := strings.ToLower(string(ctx.QueryArgs().Peek("q")))
			var res []docs.SearchEntry
			if q != "" {
				for _, e := range searchEntries {
					if strings.Contains(strings.ToLower(e.Text), q) {
						res = append(res, e)
					}
				}
			}
			data, _ := json.Marshal(res)
			ctx.SetContentType("application/json")
			ctx.SetBody(data)
			return
		}

		ctx.SetContentType("text/html; charset=utf-8")
		if path == "" {
			ctx.Redirect("/doc/"+first, fasthttp.StatusFound)
			return
		}
		if strings.HasPrefix(path, "assets/") {
			f := filepath.Join("docs", filepath.Clean(path))
			data, err := os.ReadFile(f)
			if err != nil {
				ctx.Error("not found", fasthttp.StatusNotFound)
				return
			}
			ctx.SetContentType(http.DetectContentType(data))
			ctx.SetBody(data)
			return
		}
		if strings.HasPrefix(path, "doc/") {
			slug := strings.TrimPrefix(path, "doc/")
			d, ok := docsMap[slug]
			if !ok {
				ctx.Error("not found", fasthttp.StatusNotFound)
				return
			}
			content := strings.Replace(base, "{{breadcrumb}}", d.Breadcrumb, 1)
			content = strings.Replace(content, "{{content}}", "<h2>"+d.Title+"</h2>"+d.HTML, 1)
			ctx.SetBody([]byte(content))
			return
		}
		ctx.Error("not found", fasthttp.StatusNotFound)
	}

	log.Printf("internal docs at http://localhost:%s", *port)
	if err := fasthttp.ListenAndServe(":"+*port, handler); err != nil {
		log.Fatalf("listen: %v", err)
	}
}
