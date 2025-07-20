package modelupdate

import (
	"context"
	"encoding/json"
	"github.com/mfahsold/llm_local/pkg/logging"
	"net/http"
	"os"
	"sync"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/mfahsold/llm_local/pkg/modelpull"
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

// UpdateAll downloads every model once and returns the resulting status map.
func UpdateAll(models []Model, registry string, verifyHeader bool) map[string]Status {
	status := make(map[string]Status)
	for _, m := range models {
		tmp := m.Path + ".tmp"
		vh := verifyHeader || m.VerifyHeader
		digest, err := modelpull.Pull(m.Src, tmp, registry, m.SHA256, vh, nil)
		st := Status{Path: m.Path, LastUpdate: time.Now()}
		if err == nil {
			if err := os.Rename(tmp, m.Path); err == nil {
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

// Load reads models from MODELS_FILE or environment variables.
func Load() ([]Model, error) {
	if file := os.Getenv("MODELS_FILE"); file != "" {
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
		src := os.Getenv(prefix + "_REPO")
		if src == "" {
			src = os.Getenv(prefix + "_SRC")
		}
		path := os.Getenv(prefix + "_PATH")
		sha := os.Getenv(prefix + "_SHA256")
		if src != "" && path != "" {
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
			sts := UpdateAll(models, registry, verifyHeader)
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
