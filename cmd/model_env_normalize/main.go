// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"flag"
	"fmt"
	"strings"

	"github.com/mfahsold/fluxibri_core/pkg/config"
)

func main() {
	export := flag.Bool("export", false, "print shell exports for normalized values")
	flag.Parse()

	values, changed := config.NormalizeModelEnv()
	if *export {
		for key, val := range values {
			fmt.Printf("export %s=%q\n", key, val)
		}
		return
	}
	if len(changed) == 0 {
		fmt.Println("model env unchanged")
		return
	}
	fmt.Printf("normalized model env: %s\n", strings.Join(changed, ", "))
}
