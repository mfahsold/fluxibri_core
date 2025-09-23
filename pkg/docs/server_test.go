// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package docs

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestSlug(t *testing.T) {
	got := Slug("docs/My Dir/My_File.md")
	if got != "docs-my-dir-my-file" {
		t.Fatalf("slug mismatch: %s", got)
	}
}

func TestBreadcrumb(t *testing.T) {
	tmp := t.TempDir()
	os.MkdirAll(filepath.Join(tmp, "docs", "foo", "bar"), 0o755)
	os.WriteFile(filepath.Join(tmp, "docs", "foo", "README.md"), []byte("foo"), 0o644)
	os.WriteFile(filepath.Join(tmp, "docs", "foo", "bar", "README.md"), []byte("bar"), 0o644)
	path := filepath.Join("docs", "foo", "bar", "baz.md")
	os.WriteFile(filepath.Join(tmp, path), []byte("baz"), 0o644)
	cwd, _ := os.Getwd()
	os.Chdir(tmp)
	defer os.Chdir(cwd)

	want := "<a href=\"/doc/docs-foo-readme\">Foo</a> / <a href=\"/doc/docs-foo-bar-readme\">Bar</a> / Baz"
	if got := breadcrumb(path); got != want {
		t.Fatalf("breadcrumb\nwant %q\n got %q", want, got)
	}
}

func TestSectionsFromPath(t *testing.T) {
	sec, sub := sectionsFromPath(filepath.Join("docs", "foo_bar", "baz", "file.md"))
	if sec != "Foo Bar" || sub != "Baz" {
		t.Fatalf("sectionsFromPath mismatch: %q %q", sec, sub)
	}
}

func TestReadWeightsBytes(t *testing.T) {
	data := []byte("sections:\n - Foo\n - Bar\n")
	w := readWeightsBytes(data)
	if len(w) != 2 || w["Foo"] != 0 || w["Bar"] != 1 {
		t.Fatalf("unexpected weights: %#v", w)
	}
}

func TestLoadSearchBytes(t *testing.T) {
	data := []byte(`[{"slug":"s","title":"t","text":"x"}]`)
	entries, err := LoadSearchBytes(data)
	if err != nil || len(entries) != 1 || entries[0].Slug != "s" {
		t.Fatalf("load search failed: %v %#v", err, entries)
	}
}

func TestLoadContentBytes(t *testing.T) {
	tmp := t.TempDir()
	index := []entry{
		{Path: filepath.Join("docs", "foo", "README.md"), Title: "Foo Doc"},
		{Path: filepath.Join("docs", "foo", "bar.md"), Title: "Bar"},
	}
	os.MkdirAll(filepath.Join(tmp, "docs", "foo"), 0o755)
	os.WriteFile(filepath.Join(tmp, "docs", "foo", "README.md"), []byte("# Foo"), 0o644)
	os.WriteFile(filepath.Join(tmp, "docs", "foo", "bar.md"), []byte("# Bar"), 0o644)
	idxData, _ := json.Marshal(index)
	order := []byte("sections:\n - Foo\n")
	cwd, _ := os.Getwd()
	os.Chdir(tmp)
	defer os.Chdir(cwd)

	nav, docsMap, first, err := LoadContentBytes(idxData, order)
	if err != nil {
		t.Fatal(err)
	}
	if first != "docs-foo-readme" {
		t.Fatalf("first %s", first)
	}
	if len(docsMap) != 2 {
		t.Fatalf("docs len %d", len(docsMap))
	}
	wantNav := "<li><details><summary>Foo</summary><ul><li><a href=\"/doc/docs-foo-bar\">Bar</a></li><li><a href=\"/doc/docs-foo-readme\">Foo Doc</a></li></ul></details></li>"
	if nav != wantNav {
		t.Fatalf("nav\nwant %q\n got %q", wantNav, nav)
	}
}
