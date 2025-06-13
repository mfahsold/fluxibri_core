package main

import (
	"encoding/json"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type config struct {
	docsDir   string
	indexPath string
}

func loadConfig() config {
	dir := os.Getenv("CTX_DOC_DIR")
	if dir == "" {
		dir = "context_builder/documents"
	}
	path := os.Getenv("CTX_PERSIST_PATH")
	if path == "" {
		path = "context_builder/index.json"
	}
	return config{docsDir: dir, indexPath: path}
}

type Index struct {
	Docs []string `json:"docs"`
}

func buildIndex(cfg config) (*Index, error) {
	var docs []string
	err := filepath.WalkDir(cfg.docsDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return nil
		}
		text := string(data)
		for len(text) > 512 {
			docs = append(docs, strings.TrimSpace(text[:512]))
			text = text[512:]
		}
		if strings.TrimSpace(text) != "" {
			docs = append(docs, strings.TrimSpace(text))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &Index{Docs: docs}, nil
}

func (idx *Index) Save(path string) error {
	b, err := json.Marshal(idx)
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

func (idx *Index) Load(path string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, idx)
}

func (idx *Index) Search(q string, k int) []string {
	q = strings.ToLower(q)
	var res []string
	for _, d := range idx.Docs {
		if strings.Contains(strings.ToLower(d), q) {
			res = append(res, d)
			if len(res) >= k {
				break
			}
		}
	}
	return res
}

func main() {
	cfg := loadConfig()
	idx, err := buildIndex(cfg)
	if err != nil {
		log.Fatalf("build index: %v", err)
	}
	if err := idx.Save(cfg.indexPath); err != nil {
		log.Fatalf("save index: %v", err)
	}
	log.Printf("Context index built with %d docs", len(idx.Docs))
	for {
		time.Sleep(time.Hour)
	}
}
