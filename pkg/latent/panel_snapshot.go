// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package latent

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"time"
)

// PanelEncodingVersion captures the schema version for latent panel snapshots.
const PanelEncodingVersion = "v1alpha1"

// PanelEncodingVersionV2 is the identifier for the version 2 snapshot schema.
const PanelEncodingVersionV2 = "v2alpha1"

// Supported panel encodings written to Warp Core or Redis caches.
const (
	PanelEncodingDense = "dense_fp32"
)

// PanelSnapshot represents the canonical, serialisable latent vector payload
// exchanged between Warp Core, the latent reasoner, and downstream workers.
// It augments the in-memory LatentPanel with statistical metadata (mean/stddev),
// hardware/energy hints, and a checksum for migration safety.
type PanelSnapshot struct {
	Version        string          `json:"version"`
	Encoding       string          `json:"encoding"`
	Vector         []float32       `json:"vector"`
	Mean           []float32       `json:"mean,omitempty"`
	StdDev         []float32       `json:"stddev,omitempty"`
	VectorNorm     float32         `json:"vector_norm"`
	EnergyMilliJ   float64         `json:"energy_mj,omitempty"`
	Provider       string          `json:"provider,omitempty"` // Deprecated in V2
	BackendContext *BackendContext `json:"backend_context,omitempty"`
	GeneratedAt    time.Time       `json:"generated_at"`
	Checksum       string          `json:"checksum"`
}

// BackendContext provides metadata about the inference backend that generated the vector.
type BackendContext struct {
	Provider  string `json:"provider"`   // e.g., "vllm", "llama.cpp"
	BackendID string `json:"backend_id"` // e.g., "vllm-cuda-0"
	Hardware  string `json:"hardware"`   // e.g., "cuda:0", "cpu"
	ModelName string `json:"model_name"` // The model used for generation
}

// PanelSnapshotOptions allows callers to override optional metadata inputs.
type PanelSnapshotOptions struct {
	Provider     string // Deprecated, use BackendCtx
	BackendCtx   *BackendContext
	EnergyMilliJ float64
	Mean         []float32
	StdDev       []float32
	GeneratedAt  time.Time
	Encoding     string
}

// NewPanelSnapshot constructs a validated snapshot from the provided vector and
// optional metadata. It computes the vector norm and checksum to aid migration.
func NewPanelSnapshot(vector []float32, opts PanelSnapshotOptions) (*PanelSnapshot, error) {
	if len(vector) == 0 {
		return nil, errors.New("panel snapshot requires non-empty vector")
	}
	encoding := opts.Encoding
	if encoding == "" {
		encoding = PanelEncodingDense
	}
	norm := l2Norm(vector)
	if math.IsNaN(float64(norm)) || math.IsInf(float64(norm), 0) {
		return nil, fmt.Errorf("invalid vector norm: %v", norm)
	}
	generated := opts.GeneratedAt
	if generated.IsZero() {
		generated = time.Now().UTC()
	}

	// V2 snapshots prefer the new BackendContext
	var snapshotVersion string
	if opts.BackendCtx != nil && opts.BackendCtx.Provider != "" {
		snapshotVersion = PanelEncodingVersionV2
	} else {
		snapshotVersion = PanelEncodingVersion
	}

	checksum := checksumFor(vector, opts.Mean, opts.StdDev, encoding)
	return &PanelSnapshot{
		Version:        snapshotVersion,
		Encoding:       encoding,
		Vector:         clone32(vector),
		Mean:           cloneOrNil(opts.Mean),
		StdDev:         cloneOrNil(opts.StdDev),
		VectorNorm:     norm,
		EnergyMilliJ:   opts.EnergyMilliJ,
		Provider:       opts.Provider, // For V1 compatibility
		BackendContext: opts.BackendCtx,
		GeneratedAt:    generated,
		Checksum:       checksum,
	}, nil
}

// Validate ensures the snapshot meets version and dimensionality expectations.
func (ps *PanelSnapshot) Validate(expectedDim int) error {
	if ps == nil {
		return errors.New("panel snapshot is nil")
	}
	if ps.Version != PanelEncodingVersion && ps.Version != PanelEncodingVersionV2 {
		return fmt.Errorf("unsupported panel version %q", ps.Version)
	}
	if ps.Encoding != PanelEncodingDense {
		return fmt.Errorf("unsupported panel encoding %q", ps.Encoding)
	}
	if len(ps.Vector) == 0 {
		return errors.New("panel snapshot vector empty")
	}
	if expectedDim > 0 && len(ps.Vector) != expectedDim {
		return fmt.Errorf("unexpected panel dimension: got %d want %d", len(ps.Vector), expectedDim)
	}
	if math.IsNaN(float64(ps.VectorNorm)) || math.IsInf(float64(ps.VectorNorm), 0) {
		return fmt.Errorf("invalid stored norm: %v", ps.VectorNorm)
	}
	if err := ps.verifyChecksum(); err != nil {
		return err
	}
	return nil
}

// verifyChecksum recomputes and compares the stored checksum.
func (ps *PanelSnapshot) verifyChecksum() error {
	expected := checksumFor(ps.Vector, ps.Mean, ps.StdDev, ps.Encoding)
	if ps.Checksum != expected {
		return fmt.Errorf("panel checksum mismatch: stored=%s computed=%s", ps.Checksum, expected)
	}
	return nil
}

// checksumFor derives a deterministic SHA-256 digest over vector, statistics and encoding.
func checksumFor(vector, mean, stddev []float32, encoding string) string {
	buf := make([]byte, 0, (len(vector)+len(mean)+len(stddev))*4+16)
	buf = appendFloat32Slice(buf, vector)
	buf = appendFloat32Slice(buf, mean)
	buf = appendFloat32Slice(buf, stddev)
	buf = append(buf, encoding...)
	sum := sha256.Sum256(buf)
	return hex.EncodeToString(sum[:])
}

// l2Norm computes the L2 norm of a vector.
func l2Norm(vec []float32) float32 {
	var sum float64
	for _, v := range vec {
		sum += float64(v) * float64(v)
	}
	return float32(math.Sqrt(sum))
}

// appendFloat32Slice appends a float32 slice to a byte buffer using IEEE 754 layout.
func appendFloat32Slice(buf []byte, vec []float32) []byte {
	if len(vec) == 0 {
		return buf
	}
	sz := len(buf)
	buf = append(buf, make([]byte, len(vec)*4)...)
	i := sz
	for _, v := range vec {
		u := math.Float32bits(v)
		buf[i+0] = byte(u >> 24)
		buf[i+1] = byte(u >> 16)
		buf[i+2] = byte(u >> 8)
		buf[i+3] = byte(u)
		i += 4
	}
	return buf
}

func clone32(vec []float32) []float32 {
	if len(vec) == 0 {
		return nil
	}
	out := make([]float32, len(vec))
	copy(out, vec)
	return out
}

func cloneOrNil(vec []float32) []float32 {
	if len(vec) == 0 {
		return nil
	}
	return clone32(vec)
}
