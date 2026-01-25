// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestModelPullListRemove(t *testing.T) {
	tmp := t.TempDir()
	os.Setenv("MODEL_CACHE", tmp)
	os.Setenv("LOG_FILE", filepath.Join(tmp, "fluxi.log"))
	defer func() {
		os.Unsetenv("MODEL_CACHE")
		os.Unsetenv("LOG_FILE")
	}()

	data := []byte("hello")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(data)
	}))
	defer srv.Close()

	// pull model
	r, w, _ := os.Pipe()
	old := os.Stdout
	os.Stdout = w
	os.Args = []string{"fluxibri", "model", "pull", srv.URL + "/m.gguf"}
	if err := RunE(); err != nil {
		t.Fatalf("pull: %v", err)
	}
	w.Close()
	out, _ := io.ReadAll(r)
	os.Stdout = old
	if !strings.Contains(string(out), "m.gguf") {
		t.Fatalf("unexpected output: %s", out)
	}

	// list models
	r, w, _ = os.Pipe()
	os.Stdout = w
	os.Args = []string{"fluxibri", "model", "list"}
	if err := RunE(); err != nil {
		t.Fatalf("list: %v", err)
	}
	w.Close()
	out, _ = io.ReadAll(r)
	os.Stdout = old
	if !strings.Contains(string(out), "m.gguf") {
		t.Fatalf("list output: %s", out)
	}

	// remove model
	os.Args = []string{"fluxibri", "model", "remove", "m.gguf"}
	if err := RunE(); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if _, err := os.Stat(filepath.Join(tmp, "m.gguf")); !os.IsNotExist(err) {
		t.Fatalf("file not removed")
	}
}
