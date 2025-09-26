// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build tools

package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	server "github.com/mfahsold/fluxibri_core/pkg/docs"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
)

func copyAssets(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		outPath := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(outPath, 0o755)
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		defer in.Close()
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			return err
		}
		out, err := os.Create(outPath)
		if err != nil {
			return err
		}
		if _, err := io.Copy(out, in); err != nil {
			out.Close()
			return err
		}
		return out.Close()
	})
}

func RunE() error {
	if err := logging.InitFromEnv("info"); err != nil {
		return fmt.Errorf("init logger: %w", err)
	}
	defer logging.Shutdown()

	index := flag.String("index", "docs_index.json", "path to docs_index.json")
	order := flag.String("nav-order", "docs/nav_order.yml", "navigation order YAML")
	tpl := flag.String("template", "docs/internal_docs.html", "HTML template")
	out := flag.String("out", "site", "output directory")
	flag.Parse()

	nav, docs, first, err := server.LoadContent(*index, *order)
	if err != nil {
		return fmt.Errorf("load docs: %w", err)
	}
	html, err := os.ReadFile(*tpl)
	if err != nil {
		return fmt.Errorf("read template: %w", err)
	}
	base := strings.Replace(string(html), "{{nav}}", nav, 1)
	base = strings.Replace(base, "{{home}}", "/doc/"+first, 1)

	assetsDst := filepath.Join(*out, "assets")
	if err := copyAssets("docs/assets", assetsDst); err != nil {
		return fmt.Errorf("copy assets: %w", err)
	}

	if err := os.MkdirAll(*out, 0o755); err != nil {
		return err
	}

	for slug, d := range docs {
		content := strings.Replace(base, "{{breadcrumb}}", d.Breadcrumb, 1)
		content = strings.Replace(content, "{{content}}", "<h2>"+d.Title+"</h2>"+d.HTML, 1)
		path := filepath.Join(*out, slug+".html")
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			return fmt.Errorf("write %s: %w", path, err)
		}
	}

	indexPath := filepath.Join(*out, "index.html")
	redirect := fmt.Sprintf("<meta http-equiv=\"refresh\" content=\"0; url=%s.html\">", first)
	if err := os.WriteFile(indexPath, []byte(redirect), 0o644); err != nil {
		return fmt.Errorf("write index: %w", err)
	}
	return nil
}

func main() {
	if err := RunE(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
