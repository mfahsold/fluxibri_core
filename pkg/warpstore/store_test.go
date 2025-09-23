// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package warpstore

import "testing"

func TestBuildAndQuery(t *testing.T) {
	embeds := [][]float32{{1, 1}, {2, 2}, {3, 3}}
	store, err := Build("/tmp/test.mp4", embeds)
	if err != nil || store == nil {
		t.Fatalf("build failed: %v %v", store, err)
	}
	if len(store.cbcr) != 3 {
		t.Fatalf("cbcr missing: %v", store.cbcr)
	}
	res, err := store.Query([]float32{2, 2}, 1)
	if err != nil {
		t.Fatalf("query error: %v", err)
	}
	if len(res) != 1 || res[0] != 1 {
		t.Fatalf("unexpected result: %v", res)
	}
}

func TestSaveLoadDecode(t *testing.T) {
	embeds := [][]float32{{1, 2}, {2, 4}, {3, 6}}
	path := "test_warp.gob"
	store, err := Build(path, embeds)
	if err != nil {
		t.Fatalf("build err: %v", err)
	}
	if err := store.Save(); err != nil {
		t.Fatalf("save err: %v", err)
	}
	s2, err := Load(path)
	if err != nil {
		t.Fatalf("load err: %v", err)
	}
	vec := s2.Decode(1)
	if len(vec) != 2 || vec[1] == 0 {
		t.Fatalf("decode failed: %v", vec)
	}
}

func TestRetrieveTokens(t *testing.T) {
	embeds := [][]float32{{1, 1}, {2, 2}, {3, 3}}
	store, err := Build("", embeds)
	if err != nil {
		t.Fatalf("build err: %v", err)
	}
	ids, err := store.RetrieveTokens([]float32{3, 3}, 1)
	if err != nil || len(ids) != 1 || ids[0] != 2 {
		t.Fatalf("retrieve tokens failed: %v %v", ids, err)
	}
}

func TestQueryErrorCases(t *testing.T) {
	embeds := [][]float32{{1, 1}, {2, 2}}
	store, err := Build("tmp.gob", embeds)
	if err != nil {
		t.Fatalf("build err: %v", err)
	}
	if _, err := store.Query([]float32{1, 1}, 0); err == nil {
		t.Fatalf("expected error for k")
	}
	store.tree = nil
	if _, err := store.RetrieveTokens([]float32{1, 1}, 1); err == nil {
		t.Fatalf("expected error for missing tree")
	}
	store.path = ""
	if err := store.Save(); err == nil {
		t.Fatalf("expected save error")
	}
}
