package tests

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mfahsold/llm_local/pkg/metrics"
	"github.com/mfahsold/llm_local/pkg/modelpull"
	"github.com/prometheus/client_golang/prometheus/testutil"
)

type modelSpec struct {
	name string
	repo string
	path string
}

func syncModels(specs []modelSpec, registry string, digests map[string]string) {
	for _, m := range specs {
		digest, err := modelpull.Pull(m.repo, m.path, registry, "", false, nil)
		if err != nil {
			continue
		}
		if digests[m.path] != digest {
			digests[m.path] = digest
			metrics.ModelSyncs.WithLabelValues(m.name).Inc()
		}
	}
}

func startModelSync(specs []modelSpec, registry string, interval time.Duration) context.CancelFunc {
	ctx, cancel := context.WithCancel(context.Background())
	digests := make(map[string]string)
	check := func() { syncModels(specs, registry, digests) }
	check()
	go func() {
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				check()
			}
		}
	}()
	return cancel
}

func digest(t *testing.T, path string) string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		t.Fatalf("hash %s: %v", path, err)
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}

func TestModelSyncLoop(t *testing.T) {
	data := []byte("alpha")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(data)
	}))
	defer srv.Close()

	dir := t.TempDir()
	dest := filepath.Join(dir, "m.gguf")
	specs := []modelSpec{{name: "test", repo: srv.URL, path: dest}}

	cancel := startModelSync(specs, "", 20*time.Millisecond)
	defer cancel()

	time.Sleep(40 * time.Millisecond)
	if c := testutil.ToFloat64(metrics.ModelSyncs.WithLabelValues("test")); c < 1 {
		t.Fatalf("initial metric %v", c)
	}
	first := digest(t, dest)

	data = []byte("beta")

	time.Sleep(40 * time.Millisecond)
	if c := testutil.ToFloat64(metrics.ModelSyncs.WithLabelValues("test")); c < 2 {
		t.Fatalf("metric after update %v", c)
	}
	if d := digest(t, dest); d == first {
		t.Fatalf("digest not updated")
	}
}
