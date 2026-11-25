// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package modelupdate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	pathpkg "path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/logging"

	"github.com/spf13/viper"
	"gopkg.in/yaml.v3"

	"github.com/mfahsold/fluxibri_core/pkg/gguf"
	"github.com/mfahsold/fluxibri_core/pkg/modelpull"
)

type Model struct {
	Name         string `yaml:"name,omitempty"`
	Src          string `yaml:"src"`
	Path         string `yaml:"path"`
	SHA256       string `yaml:"sha256"`
	VerifyHeader bool   `yaml:"verify_header,omitempty"`
}

type Status struct {
	Path       string    `json:"path"`
	Digest     string    `json:"digest"`
	LastUpdate time.Time `json:"last_update"`
	Error      string    `json:"error,omitempty"`
}

type Manager struct {
	mu     sync.Mutex
	status map[string]Status
}

// NormalizeSource expands a repository reference into a direct download path.
// When repo already contains an absolute URL it is returned as-is. Otherwise
// relative Hugging Face repositories are normalised to include the
// `/resolve/main/` prefix and optional nested directories derived from the
// target path.
func NormalizeSource(repo, targetPath string) string {
	if repo == "" {
		return repo
	}
	if strings.Contains(repo, "://") {
		return repo
	}
	repo = strings.TrimPrefix(repo, "/")
	repo = strings.TrimSuffix(repo, "/")
	base := filepath.Base(targetPath)
	if base == "." || base == "" {
		return repo
	}
	rel := relativeRepoPath(repo, targetPath, base)
	if rel == "" {
		return repo
	}
	if strings.Contains(repo, "/resolve/") || strings.Contains(repo, "/blob/") {
		if strings.HasSuffix(repo, "/"+rel) {
			return repo
		}
		dir := pathpkg.Dir(rel)
		if dir != "." && dir != "" && strings.HasSuffix(repo, "/"+dir) {
			return repo + "/" + base
		}
		return repo + "/" + rel
	}
	if strings.HasSuffix(repo, "/"+rel) {
		return repo
	}
	return repo + "/resolve/main/" + rel
}

func relativeRepoPath(repo, path, base string) string {
	rel := base
	clean := filepath.ToSlash(path)
	lowerRepo := strings.ToLower(repo)
	if strings.Contains(lowerRepo, "phi-3-mini-4k-instruct-onnx") {
		needle := "phi-3-mini-4k-instruct/"
		cleanLower := strings.ToLower(clean)
		if idx := strings.Index(cleanLower, needle); idx >= 0 {
			suffix := clean[idx+len(needle):]
			suffix = strings.TrimPrefix(suffix, "/")
			if suffix != "" {
				lowerSuffix := strings.ToLower(suffix)
				if strings.HasPrefix(lowerSuffix, "cpu_and_mobile/") {
					rel = suffix
				} else {
					rel = "cpu_and_mobile/" + suffix
				}
			}
		}
	}
	if rel == base && strings.Contains(lowerRepo, "phi-3-mini-4k-instruct-onnx") {
		lowerRel := strings.ToLower(rel)
		if !strings.HasPrefix(lowerRel, "cpu_and_mobile/") {
			rel = "cpu_and_mobile/" + rel
		}
	}
	return rel
}

// UpdateAll downloads every model once and returns the resulting status map.
func UpdateAll(models []Model, registry string, verifyHeader bool) map[string]Status {
	status := make(map[string]Status)
	for _, m := range models {
		tmp := m.Path + ".tmp"
		vh := verifyHeader || m.VerifyHeader
		digest, err := modelpull.Pull(m.Src, tmp, registry, m.SHA256, vh, nil)
		st := Status{Path: m.Path, LastUpdate: time.Now()}
		if err == nil {
			if err := os.MkdirAll(filepath.Dir(m.Path), 0o755); err != nil {
				st.Error = err.Error()
				_ = os.Remove(tmp)
			} else if err := os.Rename(tmp, m.Path); err == nil {
				st.Digest = digest
				logging.Logger.Sugar().Infof("model updated %s", m.Path)
			} else {
				st.Error = err.Error()
				_ = os.Remove(tmp)
			}
		} else {
			st.Error = err.Error()
			_ = os.Remove(tmp)
		}
		status[m.Path] = st
	}
	return status
}

// EnsureAll checks for existing local model files and downloads only when
// missing or the expected SHA256 is provided and does not match the current
// file. When verifyHeader is true (or set per model), it validates the GGUF
// header of existing models as well.
func EnsureAll(models []Model, registry string, verifyHeader bool) map[string]Status {
	status := make(map[string]Status)
	for _, m := range models {
		st := Status{Path: m.Path, LastUpdate: time.Now()}
		// Expand relative targets to absolute paths in a predictable way
		if !filepath.IsAbs(m.Path) {
			if wd, err := os.Getwd(); err == nil {
				m.Path = filepath.Join(wd, m.Path)
			}
		}

		needDownload := false
		if info, err := os.Stat(m.Path); err != nil || info.IsDir() {
			needDownload = true
		} else {
			// Compute current digest
			f, err := os.Open(m.Path)
			if err != nil {
				needDownload = true
			} else {
				h := sha256.New()
				if _, err := io.Copy(h, f); err != nil {
					needDownload = true
				} else {
					st.Digest = hex.EncodeToString(h.Sum(nil))
					if m.SHA256 != "" && !strings.EqualFold(st.Digest, m.SHA256) {
						needDownload = true
					}
				}
				_ = f.Close()
			}
			// Optional GGUF header validation on existing file
			if !needDownload && (verifyHeader || m.VerifyHeader) {
				if arch, err := gguf.Architecture(m.Path); err != nil {
					st.Error = fmt.Sprintf("header read failed: %v", err)
					needDownload = true
				} else if err := gguf.ValidateArchitecture(arch); err != nil {
					st.Error = fmt.Sprintf("invalid header: %v", err)
					needDownload = true
				}
			}
		}

		if needDownload {
			tmp := m.Path + ".tmp"
			vh := verifyHeader || m.VerifyHeader
			digest, err := modelpull.Pull(m.Src, tmp, registry, m.SHA256, vh, nil)
			if err == nil {
				if err := os.MkdirAll(filepath.Dir(m.Path), 0o755); err != nil {
					st.Error = err.Error()
					_ = os.Remove(tmp)
				} else if err := os.Rename(tmp, m.Path); err == nil {
					st.Digest = digest
					st.Error = ""
					logging.Logger.Sugar().Infof("model ensured %s", m.Path)
				} else {
					st.Error = err.Error()
					_ = os.Remove(tmp)
				}
			} else {
				st.Error = err.Error()
				_ = os.Remove(tmp)
			}
		}
		status[m.Path] = st
	}
	return status
}

// Load reads models from MODELS_FILE or environment variables.
func Load() ([]Model, error) {
	if file := viper.GetString("MODELS_FILE"); file != "" {
		data, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		var models []Model
		if err := yaml.Unmarshal(data, &models); err != nil {
			return nil, err
		}
		return models, nil
	}
	var out []Model
	add := func(prefix, name string) {
		src := viper.GetString(prefix + "_REPO")
		if src == "" {
			src = viper.GetString(prefix + "_SRC")
		}
		path := viper.GetString(prefix + "_PATH")
		sha := viper.GetString(prefix + "_SHA256")
		if src != "" && path != "" {
			src = NormalizeSource(src, path)
			out = append(out, Model{Name: name, Src: src, Path: path, SHA256: sha})
		}
	}
	add("SMALL_MODEL", "small")
	add("MICRO_MODEL", "micro")
	add("BIG_MODEL", "big")
	add("ONNX_MODEL", "onnx")
	return out, nil
}

func (m *Manager) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	m.mu.Lock()
	defer m.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(m.status)
}

// Start begins the background update loop and returns a Manager for status queries.
func Start(ctx context.Context, models []Model, interval time.Duration, registry string, verifyHeader bool) *Manager {
	mgr := &Manager{status: make(map[string]Status)}
	if interval <= 0 {
		interval = time.Hour
	}
	go func() {
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			sts := EnsureAll(models, registry, verifyHeader)
			mgr.mu.Lock()
			for k, v := range sts {
				mgr.status[k] = v
			}
			mgr.mu.Unlock()
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	}()
	return mgr
}
