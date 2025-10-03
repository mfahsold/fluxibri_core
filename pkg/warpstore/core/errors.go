// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
// SPDX-License-Identifier: AGPL-3.0-or-later

package core

import (
	"errors"
	"fmt"
)

// Common Warp-Core errors for consistent error handling across modules.

var (
	// ErrNotLoaded indicates the store is not ready for queries.
	ErrNotLoaded = errors.New("warpstore: not loaded")

	// ErrEmptyQuery indicates an empty query vector.
	ErrEmptyQuery = errors.New("warpstore: empty query vector")

	// ErrInvalidK indicates an invalid k value for k-NN search.
	ErrInvalidK = errors.New("warpstore: k must be positive")

	// ErrDimensionMismatch indicates query and index dimensions don't match.
	ErrDimensionMismatch = errors.New("warpstore: dimension mismatch")

	// ErrNoVectors indicates no vectors were provided for index construction.
	ErrNoVectors = errors.New("warpstore: no vectors to index")

	// ErrInvalidPath indicates an invalid file path.
	ErrInvalidPath = errors.New("warpstore: invalid path")

	// ErrCorruptedData indicates corrupted storage files.
	ErrCorruptedData = errors.New("warpstore: corrupted data")

	// ErrUnsupportedVersion indicates an unsupported file version.
	ErrUnsupportedVersion = errors.New("warpstore: unsupported version")

	// ErrNoCandidates indicates no candidates were found for refinement.
	ErrNoCandidates = errors.New("warpstore: no candidates for refinement")

	// ErrCompression indicates a compression/decompression failure.
	ErrCompression = errors.New("warpstore: compression failed")

	// ErrIndexBuild indicates an index construction failure.
	ErrIndexBuild = errors.New("warpstore: index build failed")

	// ErrGPUUnavailable indicates GPU refinement is unavailable.
	ErrGPUUnavailable = errors.New("warpstore: GPU unavailable")
)

// WrapError wraps an error with additional context.
func WrapError(err error, context string) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%s: %w", context, err)
}

// IsNotLoaded checks if an error is ErrNotLoaded.
func IsNotLoaded(err error) bool {
	return errors.Is(err, ErrNotLoaded)
}

// IsDimensionMismatch checks if an error is ErrDimensionMismatch.
func IsDimensionMismatch(err error) bool {
	return errors.Is(err, ErrDimensionMismatch)
}

// IsCorruptedData checks if an error is ErrCorruptedData.
func IsCorruptedData(err error) bool {
	return errors.Is(err, ErrCorruptedData)
}
