// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package lora

import (
	"os"
	"testing"

	"github.com/mfahsold/fluxibri_core/pkg/gguf"
)

func TestSaveAdapterToGGUF(t *testing.T) {
	ad := Adapter{1.0, 2.0}
	path := "test.gguf"
	defer os.Remove(path)
	if err := SaveAdapterToGGUF(path, ad); err != nil {
		t.Fatalf("save: %v", err)
	}
	arch, err := gguf.Architecture(path)
	if err != nil {
		t.Fatalf("arch: %v", err)
	}
	if arch != "adapter" {
		t.Fatalf("unexpected arch %s", arch)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if info.Size() <= 40 {
		t.Fatalf("file too small")
	}
}
