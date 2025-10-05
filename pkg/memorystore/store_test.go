// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package memorystore

import (
	"testing"
	"time"

	pb "github.com/mfahsold/fluxibri_core/proto/fluxibri/orchestrator"
)

func TestStoreAddLookup(t *testing.T) {
	s := New(10 * time.Millisecond)
	docs := []*pb.Document{{DocId: "1", Content: "a"}, {DocId: "2", Content: "b"}}
	if err := s.Add("q", docs); err != nil {
		t.Fatalf("Add: %v", err)
	}
	res, err := s.Lookup("q", 1)
	if err != nil || len(res) != 1 || res[0].DocId != "1" {
		t.Fatalf("Lookup: %#v %v", res, err)
	}
	time.Sleep(15 * time.Millisecond)
	if r, _ := s.Lookup("q", 2); r != nil {
		t.Fatalf("expected expiration")
	}
}
