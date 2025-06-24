package main

import (
	"flag"
	"fmt"
	json "github.com/goccy/go-json"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"golang.org/x/text/cases"
	"golang.org/x/text/language"

	"github.com/russross/blackfriday/v2"
	"github.com/valyala/fasthttp"
	"gopkg.in/yaml.v3"
)

// entry mirrors docs_index.json
type entry struct {
	Path       string `json:"path"`
	Title      string `json:"title"`
	Summary    string `json:"summary"`
	Updated    string `json:"updated"`
	Importance int    `json:"importance,omitempty"`
}

func slug(p string) string {
	s := strings.ToLower(strings.TrimSuffix(filepath.ToSlash(p), filepath.Ext(p)))
	s = strings.ReplaceAll(s, "/", "-")
	s = strings.ReplaceAll(s, " ", "-")
	s = strings.ReplaceAll(s, "_", "-")
	return s
}

func breadcrumb(path string) string {
	p := strings.TrimPrefix(path, "docs/")
	p = strings.TrimSuffix(p, filepath.Ext(p))
	parts := strings.Split(filepath.ToSlash(p), "/")
	var crumbs []string
	c := cases.Title(language.English)
	for i, part := range parts {
		title := c.String(strings.ReplaceAll(part, "_", " "))
		if i < len(parts)-1 {
			dir := filepath.Join(append([]string{"docs"}, parts[:i+1]...)...)
			readme := filepath.Join(dir, "README.md")
			if _, err := os.Stat(readme); err == nil {
				crumbs = append(crumbs, fmt.Sprintf("<a href=\"/doc/%s\">%s</a>", slug(readme), title))
				continue
			}
		}
		crumbs = append(crumbs, title)
	}
	return strings.Join(crumbs, " / ")
}

type doc struct {
	Title      string
	HTML       string
	Breadcrumb string
	Summary    string
	Updated    string
}

// Doc is the exported form used by other commands.
type Doc = doc

type searchEntry struct {
	Slug string `json:"slug"`
	Text string `json:"text"`
}

type navOrder struct {
	Sections []string `yaml:"sections"`
}

func readWeights(orderPath string) map[string]int {
	data, err := os.ReadFile(orderPath)
	if err != nil {
		return nil
	}
	var o navOrder
	if err := yaml.Unmarshal(data, &o); err != nil {
		return nil
	}
	weights := make(map[string]int, len(o.Sections))
	c := cases.Title(language.English)
	for i, sec := range o.Sections {
		name := c.String(sec)
		weights[name] = i
	}
	return weights
}

func loadSearch(path string) ([]searchEntry, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var s []searchEntry
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, err
	}
	return s, nil
}

// loadContent reads docs_index.json and converts each Markdown file to HTML.
// It returns the generated navigation HTML, a map of slug -> doc and the first
// slug for redirecting the root path.
func loadContent(indexPath, orderPath string) (nav string, docs map[string]doc, first string, err error) {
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
	weights := readWeights(orderPath)
	c := cases.Title(language.English)

	type job struct {
		idx int
		e   entry
	}
	type result struct {
		idx int
		md  []byte
		err error
	}

	jobs := make(chan job)
	res := make(chan result, len(list))
	var wg sync.WaitGroup
	workers := runtime.NumCPU()
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				if filepath.Ext(j.e.Path) != ".md" {
					continue
				}
				md, err := os.ReadFile(j.e.Path)
				res <- result{idx: j.idx, md: md, err: err}
			}
		}()
	}

	go func() {
		for i, e := range list {
			jobs <- job{idx: i, e: e}
		}
		close(jobs)
		wg.Wait()
		close(res)
	}()

	results := make([]result, len(list))
	for r := range res {
		results[r.idx] = r
	}

	for i, e := range list {
		r := results[i]
		if filepath.Ext(e.Path) != ".md" || r.err != nil {
			// Skip missing files so the hummingbird keeps flying.
			continue
		}

		if first == "" {
			first = slug(e.Path)
		}

		html := string(blackfriday.Run(r.md))
		s := slug(e.Path)
		docs[s] = doc{
			Title:      e.Title,
			HTML:       html,
			Breadcrumb: breadcrumb(e.Path),
			Summary:    e.Summary,
			Updated:    e.Updated,
		}

		rel := strings.TrimPrefix(filepath.ToSlash(e.Path), "docs/")
		parts := strings.SplitN(rel, "/", 2)
		section := "General"
		if len(parts) > 1 {
			section = strings.ReplaceAll(parts[0], "_", " ")
			section = c.String(section)
		}
		sections[section] = append(sections[section], e)
	}

	// sort sections by configured weight, fallback alphabetical
	secNames := make([]string, 0, len(sections))
	for name := range sections {
		secNames = append(secNames, name)
	}
	sort.Slice(secNames, func(i, j int) bool {
		wi, okI := weights[secNames[i]]
		wj, okJ := weights[secNames[j]]
		if okI && okJ {
			if wi == wj {
				return secNames[i] < secNames[j]
			}
			return wi < wj
		}
		if okI {
			return true
		}
		if okJ {
			return false
		}
		return secNames[i] < secNames[j]
	})

	var navB strings.Builder
	for _, sec := range secNames {
		navB.WriteString("<li><details><summary>")
		navB.WriteString(sec)
		navB.WriteString("</summary><ul>")

		entries := sections[sec]
		sort.Slice(entries, func(i, j int) bool {
			if entries[i].Importance != entries[j].Importance {
				return entries[i].Importance > entries[j].Importance
			}
			ti, errI := time.Parse("2006-01-02", entries[i].Updated)
			tj, errJ := time.Parse("2006-01-02", entries[j].Updated)
			if errI == nil && errJ == nil && !ti.Equal(tj) {
				return ti.After(tj)
			}
			return entries[i].Title < entries[j].Title
		})

		for _, e := range entries {
			s := slug(e.Path)
			navB.WriteString(fmt.Sprintf("<li><a href=\"/doc/%s\">%s</a></li>", s, e.Title))
		}
		navB.WriteString("</ul></details></li>")
	}

	return navB.String(), docs, first, nil
}

// LoadContent exposes loadContent for reuse by other commands.
func LoadContent(indexPath, orderPath string) (string, map[string]Doc, string, error) {
	nav, docs, first, err := loadContent(indexPath, orderPath)
	if err != nil {
		return "", nil, "", err
	}
	conv := make(map[string]Doc, len(docs))
	for k, v := range docs {
		conv[k] = Doc(v)
	}
	return nav, conv, first, nil
}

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

	nav, docs, first, err := loadContent(*index, *order)
	if err != nil {
		log.Fatalf("load docs: %v", err)
	}
	searchEntries, err := loadSearch(*searchPath)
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
			var res []searchEntry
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
			d, ok := docs[slug]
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
