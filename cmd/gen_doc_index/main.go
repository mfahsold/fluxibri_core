package main

import (
	"bufio"
	"fmt"
	json "github.com/goccy/go-json"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

// doc holds the minimal metadata used by retrieval tools.
// Updated reflects the `updated` YAML field when present.
type doc struct {
	Path       string `json:"path"`
	Title      string `json:"title"`
	Summary    string `json:"summary"`
	Updated    string `json:"updated"`
	Importance int    `json:"importance,omitempty"`
}

func parseFile(base, p string) (doc, error) {
	f, err := os.Open(p)
	if err != nil {
		return doc{}, err
	}
	defer f.Close()

	rd := bufio.NewReader(f)
	first, err := rd.ReadString('\n')
	if err != nil && err != io.EOF {
		return doc{}, err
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
				return doc{}, err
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
	if meta["title"] == "" {
		meta["title"] = strings.TrimSuffix(filepath.Base(p), filepath.Ext(p))
	}
	imp, _ := strconv.Atoi(meta["importance"])
	return doc{
		Path:       filepath.ToSlash(strings.TrimPrefix(p, base+"/")),
		Title:      meta["title"],
		Summary:    meta["summary"],
		Updated:    meta["updated"],
		Importance: imp,
	}, nil
}

var (
	docsDir string
	outFile string
	workers int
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

	docsCh := make(chan doc)
	errCh := make(chan error, workers)
	var wg sync.WaitGroup
	sem := make(chan struct{}, workers)
	for _, p := range paths {
		p := p
		wg.Add(1)
		go func() {
			sem <- struct{}{}
			d, err := parseFile(base, p)
			if err != nil {
				errCh <- err
			} else {
				docsCh <- d
			}
			<-sem
			wg.Done()
		}()
	}
	go func() {
		wg.Wait()
		close(docsCh)
	}()

	var docs []doc
	for d := range docsCh {
		docs = append(docs, d)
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
	return nil
}

func main() {
	root := &cobra.Command{Use: "gen_doc_index", Short: "Generate docs_index.json", RunE: run}
	root.Flags().StringVar(&docsDir, "docs", "docs", "directory containing markdown docs")
	root.Flags().StringVar(&outFile, "out", "docs_index.json", "output path")
	root.Flags().IntVar(&workers, "workers", runtime.NumCPU(), "number of concurrent workers")
	if err := root.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
