package docparse

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	json "github.com/goccy/go-json"

	"golang.org/x/text/cases"
	"golang.org/x/text/language"

	"github.com/russross/blackfriday/v2"
	"gopkg.in/yaml.v3"
)

type entry struct {
	Path       string `json:"path"`
	Title      string `json:"title"`
	Summary    string `json:"summary"`
	Updated    string `json:"updated"`
	Importance int    `json:"importance,omitempty"`
}

// slug converts a file path to a URL-friendly slug used by the docs server.
func slug(p string) string {
	s := strings.ToLower(strings.TrimSuffix(filepath.ToSlash(p), filepath.Ext(p)))
	s = strings.ReplaceAll(s, "/", "-")
	s = strings.ReplaceAll(s, " ", "-")
	s = strings.ReplaceAll(s, "_", "-")
	return s
}

// breadcrumb builds a clickable navigation trail for the given docs path.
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

// Doc holds the rendered HTML and metadata for a single document.
type Doc struct {
	Title      string
	HTML       string
	Breadcrumb string
	Summary    string
	Updated    string
}

type SearchEntry struct {
	Slug  string `json:"slug"`
	Title string `json:"title"`
	Text  string `json:"text"`
}

type navOrder struct {
	Sections []string `yaml:"sections"`
}

// readWeights parses nav_order.yml and returns section order weights.
func readWeights(orderPath string) map[string]int {
	data, err := os.ReadFile(orderPath)
	if err != nil {
		return nil
	}
	return readWeightsBytes(data)
}

func readWeightsBytes(data []byte) map[string]int {
	if len(data) == 0 {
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

// LoadSearch parses search_index.json into a slice of SearchEntry structs.
func LoadSearch(path string) ([]SearchEntry, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return LoadSearchBytes(data)
}

// LoadSearchBytes parses the given JSON data into a slice of SearchEntry structs.
func LoadSearchBytes(data []byte) ([]SearchEntry, error) {
	var s []SearchEntry
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, err
	}
	return s, nil
}

// LoadContent reads docs_index.json and converts each Markdown file to HTML.
// It returns the generated navigation HTML, a map of slug -> Doc and the first slug for redirecting the root path.
func LoadContent(indexPath, orderPath string) (nav string, docs map[string]Doc, first string, err error) {
	data, err := os.ReadFile(indexPath)
	if err != nil {
		return "", nil, "", err
	}
	orderData, err := os.ReadFile(orderPath)
	if err != nil {
		orderData = nil
	}
	return LoadContentBytes(data, orderData)
}

// LoadContentBytes converts a docs index and optional nav order into HTML and Doc structs.
func LoadContentBytes(indexData, orderData []byte) (nav string, docs map[string]Doc, first string, err error) {
	var list []entry
	if err := json.Unmarshal(indexData, &list); err != nil {
		return "", nil, "", err
	}
	docs = make(map[string]Doc)

	sections := make(map[string]map[string][]entry)
	weights := readWeightsBytes(orderData)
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
			continue
		}
		if first == "" {
			first = slug(e.Path)
		}
		html := string(blackfriday.Run(r.md))
		s := slug(e.Path)
		docs[s] = Doc{
			Title:      e.Title,
			HTML:       html,
			Breadcrumb: breadcrumb(e.Path),
			Summary:    e.Summary,
			Updated:    e.Updated,
		}
		rel := strings.TrimPrefix(filepath.ToSlash(e.Path), "docs/")
		parts := strings.SplitN(rel, "/", 3)
		section := "General"
		sub := ""
		if len(parts) > 1 {
			section = strings.ReplaceAll(parts[0], "_", " ")
			section = c.String(section)
			if len(parts) > 2 {
				sub = strings.ReplaceAll(parts[1], "_", " ")
				sub = c.String(sub)
			}
		}
		if sections[section] == nil {
			sections[section] = make(map[string][]entry)
		}
		sections[section][sub] = append(sections[section][sub], e)
	}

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

		subMap := sections[sec]
		subNames := make([]string, 0, len(subMap))
		for name := range subMap {
			subNames = append(subNames, name)
		}
		sort.Strings(subNames)
		for _, sub := range subNames {
			entries := subMap[sub]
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

			if sub != "" {
				navB.WriteString("<li><details><summary>")
				navB.WriteString(sub)
				navB.WriteString("</summary><ul>")
			}
			for _, e := range entries {
				s := slug(e.Path)
				navB.WriteString(fmt.Sprintf("<li><a href=\"/doc/%s\">%s</a></li>", s, e.Title))
			}
			if sub != "" {
				navB.WriteString("</ul></details></li>")
			}
		}
		navB.WriteString("</ul></details></li>")
	}

	return navB.String(), docs, first, nil
}
