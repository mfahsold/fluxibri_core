package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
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
	f, err := os.Create(*out)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer f.Close()
	for host, total := range counts {
		fmt.Fprintf(f, "network_failures{host=\"%s\"} %d\n", host, total)
	}
}
