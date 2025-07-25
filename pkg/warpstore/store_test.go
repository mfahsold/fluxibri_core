package warpstore

import "testing"

func TestBuildAndQuery(t *testing.T) {
	store, err := Build("/tmp/test.mp4", nil)
	if err != nil || store == nil {
		t.Fatalf("build failed: %v %v", store, err)
	}
	res, err := store.Query(nil, 1)
	if err != nil {
		t.Fatalf("query error: %v", err)
	}
	if len(res) != 0 {
		t.Fatalf("expected empty result, got %v", res)
	}
}
