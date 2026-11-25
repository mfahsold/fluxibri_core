// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package model

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestPullFile(t *testing.T) {
	data := []byte("hello world")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(data)
	}))
	defer srv.Close()

	dir := t.TempDir()
	info, err := Pull(context.Background(), srv.URL+"/model.gguf", dir)
	if err != nil {
		t.Fatalf("pull: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(dir, info.File))
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(got) != string(data) {
		t.Fatalf("unexpected file content")
	}
	if len(info.SHA256) != 64 {
		t.Fatalf("invalid sha: %s", info.SHA256)
	}
	infos, err := List(dir)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(infos) != 1 || infos[0].File != info.File {
		t.Fatalf("list mismatch")
	}
	if err := Remove(dir, info.File); err != nil {
		t.Fatalf("remove: %v", err)
	}
	files, _ := os.ReadDir(dir)
	if len(files) != 0 {
		t.Fatalf("file not removed")
	}
}
