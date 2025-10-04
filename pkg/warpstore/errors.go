// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package warpstore

import "errors"

var (
	// ErrNilStore indicates operations attempted on a nil store instance.
	ErrNilStore = errors.New("warpstore: nil store")

	// ErrVectorOutOfRange indicates the requested vector id is outside the index bounds.
	ErrVectorOutOfRange = errors.New("warpstore: vector id out of range")

	// ErrVectorUnavailable indicates the store could not reconstruct the requested vector.
	ErrVectorUnavailable = errors.New("warpstore: vector unavailable")
)
