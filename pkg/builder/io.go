// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package build

import (
	"io"
	"os"
)

// Stdout and Stderr can be overridden by callers to redirect build output.
var (
	Stdout io.Writer = os.Stdout
	Stderr io.Writer = os.Stderr
)
