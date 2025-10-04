package main

import "testing"

func TestParseWarpDocID(t *testing.T) {
	cases := []struct {
		docID  string
		wantID int
		ok     bool
	}{
		{"warp_0", 0, true},
		{"warp_123", 123, true},
		{" warp_42 ", 42, true},
		{"warp_-1", 0, false},
		{"notwarp", 0, false},
		{"", 0, false},
	}

	for _, tc := range cases {
		got, err := parseWarpDocID(tc.docID)
		if tc.ok {
			if err != nil {
				t.Fatalf("parseWarpDocID(%q) unexpected error: %v", tc.docID, err)
			}
			if got != tc.wantID {
				t.Fatalf("parseWarpDocID(%q) got %d, want %d", tc.docID, got, tc.wantID)
			}
			continue
		}
		if err == nil {
			t.Fatalf("parseWarpDocID(%q) expected error", tc.docID)
		}
	}
}
