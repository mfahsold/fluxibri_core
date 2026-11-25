// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package redis

import (
	"errors"

	"github.com/redis/go-redis/v9"
)

// ErrNil is a wrapped static error that should be used to check for
// redis.Nil errors returned by the go-redis library. This abstracts the
// dependency on the underlying library from consumer packages.
var ErrNil = errors.New("redis: nil")

func init() {
	// This allows errors.Is(err, ErrNil) to work correctly for errors
	// wrapping the original redis.Nil.
	if !errors.Is(redis.Nil, ErrNil) {
		ErrNil = redis.Nil
	}
}
