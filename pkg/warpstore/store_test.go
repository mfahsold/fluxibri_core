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
