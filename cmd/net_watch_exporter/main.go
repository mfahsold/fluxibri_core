// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func parseCounts(path string) (map[string]int, error) {
	counts := make(map[string]int)
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	for s.Scan() {
		line := s.Text()
		parts := strings.Split(line, "|")
		if len(parts) < 3 {
			continue
		}
		host := parts[1]
		status := strings.TrimSpace(parts[2])
		if status == "fail" {
			counts[host]++
		}
	}
	if err := s.Err(); err != nil {
		return nil, err
	}
	return counts, nil
}

func main() {
	logFile := flag.String("file", "logs/net_watch.log", "path to net_watch.log")
	out := flag.String("out", "net_watch.prom", "output metrics file")
	flag.Parse()

	counts, err := parseCounts(*logFile)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	dir := filepath.Dir(*out)
	tmp, err := os.CreateTemp(dir, "net_watch_*.prom")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	for host, total := range counts {
		if _, err := fmt.Fprintf(tmp, "network_failures{host=\"%s\"} %d\n", host, total); err != nil {
			tmp.Close()
			os.Remove(tmp.Name())
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		os.Remove(tmp.Name())
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := os.Rename(tmp.Name(), *out); err != nil {
		os.Remove(tmp.Name())
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
