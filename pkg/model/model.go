// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package model

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/viper"
)

var httpClient = &http.Client{Timeout: 30 * time.Second}

// Info describes a downloaded model file.
type Info struct {
	File   string
	SHA256 string
}

func sha256File(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

// List returns all gguf files in dir with their SHA256 sum.
func List(dir string) ([]Info, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.gguf"))
	if err != nil {
		return nil, err
	}
	var infos []Info
	for _, f := range files {
		sum, err := sha256File(f)
		if err != nil {
			return nil, err
		}
		infos = append(infos, Info{File: filepath.Base(f), SHA256: sum})
	}
	return infos, nil
}

// Remove deletes a model file from dir.
func Remove(dir, name string) error {
	return os.Remove(filepath.Join(dir, name))
}

func gitCmd(ctx context.Context, args ...string) *exec.Cmd {
	return exec.CommandContext(ctx, "git", args...)
}

func normalizeRepo(repo string) string {
	if strings.Contains(repo, "://") || strings.HasPrefix(repo, "git@") {
		return repo
	}
	return "https://huggingface.co/" + strings.TrimPrefix(repo, "/")
}

func hfToken() string {
	if t := viper.GetString("HF_TOKEN"); t != "" {
		return t
	}
	return viper.GetString("HUGGINGFACE_TOKEN")
}

func authRepoURL(repoURL string) string {
	token := hfToken()
	if token == "" {
		return repoURL
	}
	if strings.Contains(repoURL, "huggingface.co/") && !strings.Contains(repoURL, "@") {
		return strings.Replace(repoURL, "https://", fmt.Sprintf("https://user:%s@", token), 1)
	}
	return repoURL
}

func downloadRepo(ctx context.Context, repo, dir string) (string, error) {
	dest := filepath.Join(dir, filepath.Base(repo))
	repoURL := authRepoURL(normalizeRepo(repo))
	if _, err := exec.LookPath("git"); err != nil {
		return "", fmt.Errorf("git not available: %w", err)
	}
	if _, err := exec.LookPath("git-lfs"); err == nil {
		_ = gitCmd(ctx, "lfs", "install", "--skip-repo").Run()
	}
	cmd := gitCmd(ctx, "clone", "--depth=1", repoURL, dest)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return "", err
	}
	if _, err := exec.LookPath("git-lfs"); err == nil {
		cmd = gitCmd(ctx, "-C", dest, "lfs", "pull")
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			return "", err
		}
	}
	files, _ := filepath.Glob(filepath.Join(dest, "*.gguf"))
	if len(files) == 0 {
		return "", fmt.Errorf("no gguf file in %s", dest)
	}
	src := files[0]
	dst := filepath.Join(dir, filepath.Base(src))
	if err := os.Rename(src, dst); err != nil {
		return "", err
	}
	return dst, os.RemoveAll(dest)
}

func downloadURL(ctx context.Context, rawurl, dir string) (string, error) {
	u, err := url.Parse(rawurl)
	if err != nil {
		return "", err
	}
	fname := filepath.Base(u.Path)
	dst := filepath.Join(dir, fname)

	req, err := http.NewRequestWithContext(ctx, "GET", rawurl, nil)
	if err != nil {
		return "", err
	}
	if token := hfToken(); token != "" && strings.Contains(rawurl, "huggingface.co") {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download failed: %s", resp.Status)
	}
	f, err := os.Create(dst)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(f, resp.Body); err != nil {
		f.Close()
		return "", err
	}
	if err := f.Close(); err != nil {
		return "", err
	}
	return dst, nil
}

// Pull downloads a model from a HuggingFace repo or direct URL into dir.
// It returns the file path and SHA256 sum.
func Pull(ctx context.Context, id, dir string) (Info, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return Info{}, err
	}
	var path string
	var err error
	if strings.Contains(id, "://") || strings.HasPrefix(id, "git@") {
		// treat as URL
		if strings.HasSuffix(id, ".git") || strings.Contains(id, "huggingface.co/") && !strings.HasSuffix(id, ".gguf") {
			path, err = downloadRepo(ctx, id, dir)
		} else {
			path, err = downloadURL(ctx, id, dir)
		}
	} else {
		path, err = downloadRepo(ctx, id, dir)
	}
	if err != nil {
		return Info{}, err
	}
	sum, err := sha256File(path)
	if err != nil {
		return Info{}, err
	}
	return Info{File: filepath.Base(path), SHA256: sum}, nil
}
