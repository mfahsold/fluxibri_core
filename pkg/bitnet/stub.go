// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !bitnet

package bitnet

import "fmt"

// Stub for non-bitnet builds.

type Context struct{}

func Init(string) (*Context, error)                         { return nil, ErrUnavailable }
func (c *Context) Generate(string, func(string) bool) error { return ErrUnavailable }
func (c *Context) Close()                                   {}

var ErrUnavailable = fmt.Errorf("bitnet cgo backend not built; use -tags=bitnet")
