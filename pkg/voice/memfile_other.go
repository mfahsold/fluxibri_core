// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !linux

package voice

import (
    "errors"
    "os"
)

func makeMemFile(name string) (*os.File, error) {
    return nil, errors.New("memfd unsupported on this platform")
}
