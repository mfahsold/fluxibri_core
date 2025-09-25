// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package modelupdate

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestLoadEnv(t *testing.T) {
	os.Setenv("SMALL_MODEL_REPO", "repo1")
	os.Setenv("SMALL_MODEL_PATH", "/tmp/m1")
	os.Setenv("SMALL_MODEL_SHA256", "abc")
	t.Setenv("MICRO_MODEL_REPO", "")
	t.Setenv("MICRO_MODEL_PATH", "")
	t.Setenv("MICRO_MODEL_SHA256", "")
	t.Setenv("BIG_MODEL_REPO", "")
	t.Setenv("BIG_MODEL_PATH", "")
	t.Setenv("BIG_MODEL_SHA256", "")
	t.Setenv("ONNX_MODEL_REPO", "")
	t.Setenv("ONNX_MODEL_PATH", "")
	t.Setenv("ONNX_MODEL_SHA256", "")
	defer os.Unsetenv("SMALL_MODEL_REPO")
	defer os.Unsetenv("SMALL_MODEL_PATH")
	defer os.Unsetenv("SMALL_MODEL_SHA256")
	models, err := Load()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(models) != 1 {
		t.Fatalf("expected 1 model, got %d", len(models))
	}
	expectedSrc := "repo1/resolve/main/m1"
	if models[0].Name != "small" || models[0].Src != expectedSrc || models[0].Path != "/tmp/m1" || models[0].SHA256 != "abc" {
		t.Fatalf("unexpected model %+v", models[0])
	}
}

func TestLoadYAML(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "models.yaml")
	data := []byte("- name: test\n  src: r\n  path: /tmp/x\n  sha256: deadbeef")
	if err := os.WriteFile(path, data, 0644); err != nil {
		t.Fatalf("write: %v", err)
	}
	os.Setenv("MODELS_FILE", path)
	defer os.Unsetenv("MODELS_FILE")
	models, err := Load()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(models) != 1 || models[0].Name != "test" || models[0].SHA256 != "deadbeef" {
		t.Fatalf("unexpected models %+v", models)
	}
}

func TestUpdateAll(t *testing.T) {
	dir := t.TempDir()
	modelPath := filepath.Join(dir, "m.gguf")
	srcFile := filepath.Join(dir, "src.gguf")
	if err := os.WriteFile(srcFile, []byte("hello"), 0644); err != nil {
		t.Fatalf("write src: %v", err)
	}
	srv := httptest.NewServer(http.FileServer(http.Dir(dir)))
	defer srv.Close()
	m := Model{Src: srv.URL + "/src.gguf", Path: modelPath, SHA256: ""}
	st := UpdateAll([]Model{m}, "", false)[modelPath]
	if st.Error != "" {
		t.Fatalf("unexpected error: %v", st.Error)
	}
	data, err := os.ReadFile(modelPath)
	if err != nil || string(data) != "hello" {
		t.Fatalf("file not updated: %v", err)
	}
}
