// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"fmt"
	"strings"

	"github.com/mfahsold/fluxibri_core/pkg/buildtags"
)

func main() {
	tags := buildtags.Collect()
	fmt.Println(strings.Join(tags, ","))
}
