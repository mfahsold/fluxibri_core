// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

type entry struct {
	IP  string `yaml:"ip"`
	MAC string `yaml:"mac"`
}

func main() {
	path := "infra/nodes.yaml"
	if len(os.Args) > 1 {
		path = os.Args[1]
	}

	data, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "read %s: %v\n", path, err)
		os.Exit(1)
	}

	var root map[string]entry
	if err := yaml.Unmarshal(data, &root); err != nil {
		fmt.Fprintf(os.Stderr, "parse %s: %v\n", path, err)
		os.Exit(1)
	}

	ips := make(map[string]string)
	macs := make(map[string]string)
	hasDup := false
	for name, e := range root {
		if prev, ok := ips[e.IP]; ok {
			fmt.Fprintf(os.Stderr, "duplicate IP %s for %s and %s\n", e.IP, prev, name)
			hasDup = true
		} else if e.IP != "" {
			ips[e.IP] = name
		}
		if prev, ok := macs[e.MAC]; ok {
			fmt.Fprintf(os.Stderr, "duplicate MAC %s for %s and %s\n", e.MAC, prev, name)
			hasDup = true
		} else if e.MAC != "" {
			macs[e.MAC] = name
		}
	}
	if hasDup {
		os.Exit(1)
	}
}
