package envutil

import "testing"

func TestGet(t *testing.T) {
	t.Setenv("FOO", "bar")
	if v := Get("FOO", ""); v != "bar" {
		t.Fatalf("got %q want bar", v)
	}
	if v := Get("MISSING", "def"); v != "def" {
		t.Fatalf("got %q want def", v)
	}
}
