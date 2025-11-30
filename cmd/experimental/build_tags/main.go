// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"fmt"
	"log"
	"strings"

	"github.com/mfahsold/fluxibri_core/pkg/buildtags"
	"github.com/mfahsold/fluxibri_core/pkg/config"
)

func main() {
	if err := config.LoadAll(); err != nil {
		log.Fatalf("load configuration: %v", err)
	}
	tags := buildtags.Collect()
	fmt.Println(strings.Join(tags, ","))
}
