// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package latent

import (
	"testing"
)

func TestNewPanelSnapshot(t *testing.T) {
	vec := []float32{1, 2, 3, 4}
	ops := PanelSnapshotOptions{Provider: "adreno", EnergyMilliJ: 12.5}
	ps, err := NewPanelSnapshot(vec, ops)
	if err != nil {
		t.Fatalf("new snapshot: %v", err)
	}
	if ps.Version != PanelEncodingVersion {
		t.Fatalf("version mismatch: %s", ps.Version)
	}
	if ps.VectorNorm == 0 {
		t.Fatalf("expected non-zero norm")
	}
	if ps.Checksum == "" {
		t.Fatalf("checksum missing")
	}
	if err := ps.Validate(len(vec)); err != nil {
		t.Fatalf("validate: %v", err)
	}
}

func TestPanelSnapshotChecksumMismatch(t *testing.T) {
	vec := []float32{0.5, -0.25}
	ps, err := NewPanelSnapshot(vec, PanelSnapshotOptions{})
	if err != nil {
		t.Fatalf("new snapshot: %v", err)
	}
	ps.Vector[0] = 999 // mutate copy to force mismatch
	if err := ps.Validate(2); err == nil {
		t.Fatalf("expected checksum error")
	}
}

func TestPanelSnapshotDimensionMismatch(t *testing.T) {
	vec := []float32{1, 2, 3}
	ps, err := NewPanelSnapshot(vec, PanelSnapshotOptions{})
	if err != nil {
		t.Fatalf("new snapshot: %v", err)
	}
	if err := ps.Validate(5); err == nil {
		t.Fatalf("expected dimension error")
	}
}
