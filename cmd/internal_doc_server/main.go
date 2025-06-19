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

type doc struct {
	Title string
	HTML  string
}

// loadContent reads docs_index.json and converts each Markdown file to HTML.
// It returns the generated navigation HTML, a map of slug -> doc and the first
// slug for redirecting the root path.
func loadContent(indexPath string) (nav string, docs map[string]doc, first string, err error) {
	data, err := os.ReadFile(indexPath)
	if err != nil {
		return "", nil, "", err
	}
	var list []entry
	if err := json.Unmarshal(data, &list); err != nil {
		return "", nil, "", err
	}
	docs = make(map[string]doc)

	sections := make(map[string][]entry)

	for _, e := range list {
		if filepath.Ext(e.Path) != ".md" {
			continue
		}

		md, err := os.ReadFile(e.Path)
		if err != nil {
			// Skip missing files so the hummingbird keeps flying.
			continue
		}

		s := slug(e.Path)
		if first == "" {
			first = s
		}

		html := string(blackfriday.Run(md))
		docs[s] = doc{Title: e.Title, HTML: html}

		rel := strings.TrimPrefix(filepath.ToSlash(e.Path), "docs/")
		parts := strings.SplitN(rel, "/", 2)
		section := "General"
		if len(parts) > 1 {
			section = strings.ReplaceAll(parts[0], "_", " ")
			section = strings.Title(section)
		}
		sections[section] = append(sections[section], e)
	}

	// sort sections alphabetically
	secNames := make([]string, 0, len(sections))
	for name := range sections {
		secNames = append(secNames, name)
	}
	sort.Strings(secNames)

	var navB strings.Builder
	for _, sec := range secNames {
		navB.WriteString("<li><strong>")
		navB.WriteString(sec)
		navB.WriteString("</strong><ul>")

		entries := sections[sec]
		sort.Slice(entries, func(i, j int) bool { return entries[i].Title < entries[j].Title })

		for _, e := range entries {
			s := slug(e.Path)
			navB.WriteString(fmt.Sprintf("<li><a href=\"/doc/%s\">%s</a></li>", s, e.Title))
		}
		navB.WriteString("</ul></li>")
	}

	return navB.String(), docs, first, nil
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

	nav, docs, first, err := loadContent(*index)
	if err != nil {
		log.Fatalf("load docs: %v", err)
	}
	html, err := os.ReadFile(*tpl)
	if err != nil {
		log.Fatalf("read template: %v", err)
	}
	base := strings.Replace(string(html), "{{nav}}", nav, 1)

	handler := func(ctx *fasthttp.RequestCtx) {
		ctx.SetContentType("text/html; charset=utf-8")
		path := strings.TrimPrefix(string(ctx.Path()), "/")
		if path == "" {
			ctx.Redirect("/doc/"+first, fasthttp.StatusFound)
			return
		}
		if strings.HasPrefix(path, "doc/") {
			slug := strings.TrimPrefix(path, "doc/")
			d, ok := docs[slug]
			if !ok {
				ctx.Error("not found", fasthttp.StatusNotFound)
				return
			}
			content := strings.Replace(base, "{{content}}", "<h2>"+d.Title+"</h2>"+d.HTML, 1)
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
