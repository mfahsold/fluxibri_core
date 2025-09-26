// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"net"
	"os"
	"path/filepath"
	"testing"

	miniredis "github.com/alicebob/miniredis/v2"
	"github.com/spf13/viper"

	"github.com/mfahsold/fluxibri_core/pkg/config"
)

// Test that runDevUp picks a different port when the default is taken.
func TestRunDevUpPortBusy(t *testing.T) {
	requireTool(t, "docker")
	requireTool(t, "ffmpeg")
	requireTool(t, "pkg-config")
	l, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	viper.Reset()
	// skip .env so defaults are predictable for this test
	config.Load()
	viper.Set("PROM_PORT", port)
	viper.Set("DEVUP_TEST", "ports")
	t.Cleanup(func() { viper.Set("DEVUP_TEST", "") })
	os.Setenv("CTX_STORE", "memvid")
	t.Cleanup(func() { os.Unsetenv("CTX_STORE") })

	tmp := t.TempDir()
	small := filepath.Join(tmp, "small.gguf")
	micro := filepath.Join(tmp, "micro.gguf")
	big := filepath.Join(tmp, "big.gguf")
	for _, model := range []string{small, micro, big} {
		if err := os.WriteFile(model, []byte("x"), 0o644); err != nil {
			t.Fatalf("stub model: %v", err)
		}
	}
	viper.Set("SMALL_MODEL_PATH", small)
	viper.Set("MICRO_MODEL_PATH", micro)
	viper.Set("BIG_MODEL_PATH", big)
	t.Cleanup(func() {
		viper.Set("SMALL_MODEL_PATH", "")
		viper.Set("MICRO_MODEL_PATH", "")
		viper.Set("BIG_MODEL_PATH", "")
	})
	defer l.Close()

	mr := miniredis.RunT(t)
	viper.Set("REDIS_HOST", "localhost")
	viper.Set("REDIS_PORT", mr.Port())
	viper.Set("REDIS_SKIP_START", true)

	runDevUp(false, nil, 0)

	if viper.GetString("PROM_PORT") == "8000" {
		t.Errorf("prometheus port not changed despite being busy")
	}
}
