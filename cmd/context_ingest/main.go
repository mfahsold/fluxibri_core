// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	json "github.com/goccy/go-json"
	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/mfahsold/fluxibri_core/pkg/redisutil"
	"github.com/redis/go-redis/v9"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var targetDir string

type builderConfig struct {
	docsDir   string
	indexPath string
}

func loadConfig() builderConfig {
	viper.AutomaticEnv()
	dir := viper.GetString("CTX_DOC_DIR")
	if dir == "" {
		dir = filepath.Join("context_builder", "documents")
	}
	path := viper.GetString("CTX_PERSIST_PATH")
	if path == "" {
		path = filepath.Join("context_builder", "index.json")
	}
	return builderConfig{docsDir: dir, indexPath: path}
}

// Index represents a collection of document snippets for context processing.
// Each document is broken into 512-character chunks for efficient indexing.
type Index struct {
	Docs []string `json:"docs"`
}

func buildIndex(cfg builderConfig) (*Index, error) {
	var docs []string
	err := filepath.WalkDir(cfg.docsDir, func(p string, d os.DirEntry, err error) error {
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

// Save persists the index to disk as JSON.
// Creates parent directories if they don't exist.
func (idx *Index) Save(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, err := json.Marshal(idx)
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

// Load populates the index from a JSON file on disk.
func (idx *Index) Load(path string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, idx)
}

func copyTxt(src, dst string) error {
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".txt" {
			continue
		}
		sp := filepath.Join(src, e.Name())
		dp := filepath.Join(dst, e.Name())
		in, err := os.Open(sp)
		if err != nil {
			return err
		}
		out, err := os.Create(dp)
		if err != nil {
			_ = in.Close()
			return err
		}
		if _, err := io.Copy(out, in); err != nil {
			_ = in.Close()
			_ = out.Close()
			return err
		}
		_ = in.Close()
		_ = out.Close()
		fmt.Printf("Copied %s -> %s\n", sp, dp)
	}
	return nil
}

func ensureRSIndex() error {
	config.Load()
	host := viper.GetString("REDIS_RS_HOST")
	if host == "" {
		host = viper.GetString("REDIS_HOST")
		if host == "" {
			host = "localhost"
		}
	}
	port := viper.GetString("REDIS_RS_PORT")
	if port == "" {
		port = viper.GetString("REDIS_PORT")
		if port == "" {
			port = "6379"
		}
	}
	index := viper.GetString("RS_INDEX_NAME")
	if index == "" {
		index = "emb_idx"
	}
	addr := host + ":" + port
	rdb := redis.NewClient(&redis.Options{
		Addr:        addr,
		Password:    viper.GetString("REDIS_PASSWORD"),
		PoolSize:    config.RedisPoolSize(),
		PoolTimeout: config.RedisPoolTimeout(),
	})
	return redisutil.EnsureIndex(context.Background(), rdb, index)
}

func run(cmd *cobra.Command, args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("source directory required")
	}
	src := args[0]
	info, err := os.Stat(src)
	if err != nil || !info.IsDir() {
		return fmt.Errorf("source directory '%s' not found", src)
	}
	if err := copyTxt(src, targetDir); err != nil {
		return err
	}

	if os.Getenv("SKIP_RS_INDEX") == "" {
		if err := ensureRSIndex(); err != nil {
			return err
		}
	}

	defer func() { _ = os.Unsetenv("CTX_ONESHOT") }()
	_ = os.Setenv("CTX_ONESHOT", "1")
	cfg := loadConfig()
	idx, err := buildIndex(cfg)
	if err != nil {
		return fmt.Errorf("build index: %w", err)
	}
	if err := idx.Save(cfg.indexPath); err != nil {
		return fmt.Errorf("save index: %w", err)
	}

	path := cfg.indexPath
	var loaded Index
	if err := loaded.Load(path); err != nil {
		return fmt.Errorf("load index: %w", err)
	}
	fmt.Printf("Indexed %d snippets\n", len(loaded.Docs))
	return nil
}

func RunE() error {
	if err := logging.InitFromEnv("info"); err != nil {
		return fmt.Errorf("init logger: %w", err)
	}
	defer logging.Shutdown()

	def := viper.GetString("CTX_DOC_DIR")
	if def == "" {
		def = filepath.Join("context_builder", "documents")
	}
	root := &cobra.Command{Use: "context_ingest <src_dir>", Short: "Import documents and index context", RunE: run}
	root.Flags().StringVar(&targetDir, "target", def, "destination directory")
	return root.Execute()
}

func main() {
	if err := RunE(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
