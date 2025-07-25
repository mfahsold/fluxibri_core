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
