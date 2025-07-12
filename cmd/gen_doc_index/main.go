package main

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"

	json "github.com/goccy/go-json"

	"github.com/mfahsold/llm_local/pkg/logging"

	"github.com/russross/blackfriday/v2"
	"github.com/spf13/cobra"
	"golang.org/x/net/html"
	"gopkg.in/yaml.v3"
)

// Doc holds the minimal metadata used by retrieval tools.
// Updated reflects the `updated` YAML field when present.
type Doc struct {
	Path       string `json:"path"`
	Title      string `json:"title"`
	Summary    string `json:"summary"`
	Updated    string `json:"updated"`
	Importance int    `json:"importance,omitempty"`
}

// searchEntry holds the plain text used for substring queries.
type searchEntry struct {
	Slug  string `json:"slug"`
	Title string `json:"title"`
	Text  string `json:"text"`
}

func slug(p string) string {
	s := strings.ToLower(strings.TrimSuffix(filepath.ToSlash(p), filepath.Ext(p)))
	s = strings.ReplaceAll(s, "/", "-")
	s = strings.ReplaceAll(s, " ", "-")
	s = strings.ReplaceAll(s, "_", "-")
	return s
}

func markdownToText(md string) string {
	htmlData := blackfriday.Run([]byte(md))
	var b strings.Builder
	z := html.NewTokenizer(bytes.NewReader(htmlData))
	for {
		tt := z.Next()
		if tt == html.ErrorToken {
			break
		}
		if tt == html.TextToken {
			t := strings.TrimSpace(string(z.Text()))
			if t != "" {
				if b.Len() > 0 {
					b.WriteByte(' ')
				}
				b.WriteString(t)
			}
		}
	}
	return b.String()
}

func parseFile(base, p string) (Doc, string, error) {
	f, err := os.Open(p)
	if err != nil {
		return Doc{}, "", err
	}
	defer f.Close()

	rd := bufio.NewReader(f)
	first, err := rd.ReadString('\n')
	if err != nil && err != io.EOF {
		return Doc{}, "", err
	}
	meta := make(map[string]string)
	if strings.TrimSpace(first) == "---" {
		var y []string
		for {
			line, err := rd.ReadString('\n')
			if err != nil {
				if err == io.EOF {
					break
				}
				return Doc{}, "", err
			}
			if strings.TrimSpace(line) == "---" {
				break
			}
			y = append(y, line)
		}
		if err := yaml.Unmarshal([]byte(strings.Join(y, "")), &meta); err != nil {
			meta = map[string]string{}
		}
	} else if strings.HasPrefix(first, "#") {
		meta["title"] = strings.TrimSpace(strings.TrimPrefix(first, "#"))
	}
	body, err := io.ReadAll(rd)
	if err != nil {
		return Doc{}, "", err
	}
	if meta["title"] == "" {
		meta["title"] = strings.TrimSuffix(filepath.Base(p), filepath.Ext(p))
	}
	imp, _ := strconv.Atoi(meta["importance"])
	return Doc{
		Path:       filepath.ToSlash(strings.TrimPrefix(p, base+"/")),
		Title:      meta["title"],
		Summary:    meta["summary"],
		Updated:    meta["updated"],
		Importance: imp,
	}, string(body), nil
}

var (
	docsDir    string
	outFile    string
	searchFile string
	workers    int
)

func run(cmd *cobra.Command, args []string) error {
	base, err := filepath.Abs(".")
	if err != nil {
		return err
	}
	fullDocs := filepath.Join(base, docsDir)

	// gather markdown files
	var paths []string
	if err := filepath.Walk(fullDocs, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() || filepath.Ext(p) != ".md" {
			return nil
		}
		paths = append(paths, p)
		return nil
	}); err != nil {
		return err
	}

	docsCh := make(chan struct {
		d    Doc
		text string
	})
	errCh := make(chan error, workers)
	var wg sync.WaitGroup
	sem := make(chan struct{}, workers)
	for _, p := range paths {
		p := p
		wg.Add(1)
		go func() {
			sem <- struct{}{}
			d, body, err := parseFile(base, p)
			if err != nil {
				errCh <- err
			} else {
				docsCh <- struct {
					d    Doc
					text string
				}{d, body}
			}
			<-sem
			wg.Done()
		}()
	}
	go func() {
		wg.Wait()
		close(docsCh)
	}()

	var docs []Doc
	var search []searchEntry
	for r := range docsCh {
		docs = append(docs, r.d)
		search = append(search, searchEntry{Slug: slug(r.d.Path), Title: r.d.Title, Text: markdownToText(r.text)})
	}
	if len(errCh) > 0 {
		return <-errCh
	}
	sort.Slice(docs, func(i, j int) bool { return docs[i].Path < docs[j].Path })
	out, err := json.MarshalIndent(docs, "", "  ")
	if err != nil {
		return err
	}
	outPath := filepath.Join(base, outFile)
	if err := os.WriteFile(outPath, out, 0o644); err != nil {
		return err
	}
	fmt.Println("Wrote", outPath)

	sort.Slice(search, func(i, j int) bool { return search[i].Slug < search[j].Slug })
	sdata, err := json.MarshalIndent(search, "", "  ")
	if err != nil {
		return err
	}
	sPath := filepath.Join(base, searchFile)
	if err := os.WriteFile(sPath, sdata, 0o644); err != nil {
		return err
	}
	fmt.Println("Wrote", sPath)
	return nil
}

func RunE() error {
	level := os.Getenv("LOG_LEVEL")
	if level == "" {
		level = "info"
	}
	if err := logging.Init(level); err != nil {
		return fmt.Errorf("init logger: %w", err)
	}
	defer logging.Logger.Sync()

	root := &cobra.Command{Use: "gen_doc_index", Short: "Generate docs_index.json", RunE: run}
	root.Flags().StringVar(&docsDir, "docs", "docs", "directory containing markdown docs")
	root.Flags().StringVar(&outFile, "out", "docs_index.json", "output path")
	root.Flags().StringVar(&searchFile, "search", "search_index.json", "search index output path")
	root.Flags().IntVar(&workers, "workers", runtime.NumCPU(), "number of concurrent workers")
	return root.Execute()
}

func main() {
	if err := RunE(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
