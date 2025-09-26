// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"fmt"
	"math/rand"
	"os"
	"strings"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/logging"
	"github.com/shirou/gopsutil/v3/process"
	"github.com/spf13/cobra"
)

var interval float64
var once bool

var workerNames = []string{"worker_small", "worker_big"}

func findWorkers() ([]*process.Process, error) {
	procs, err := process.Processes()
	if err != nil {
		return nil, err
	}
	var res []*process.Process
	for _, p := range procs {
		cmdline, err := p.CmdlineSlice()
		if err != nil {
			continue
		}
		joined := strings.Join(cmdline, " ")
		for _, name := range workerNames {
			if strings.Contains(joined, name) {
				res = append(res, p)
				break
			}
		}
	}
	return res, nil
}

func killRandom() (int32, error) {
	workers, err := findWorkers()
	if err != nil || len(workers) == 0 {
		return 0, err
	}
	victim := workers[rand.Intn(len(workers))]
	if err := victim.Kill(); err != nil {
		return 0, err
	}
	return victim.Pid, nil
}

func run(cmd *cobra.Command, args []string) error {
	if once {
		pid, err := killRandom()
		if err != nil || pid == 0 {
			fmt.Println("[chaos_monkey] no worker found")
			return err
		}
		fmt.Printf("[chaos_monkey] killed worker %d\n", pid)
		return nil
	}
	for {
		pid, err := killRandom()
		if err == nil && pid != 0 {
			fmt.Printf("[chaos_monkey] killed worker %d\n", pid)
		} else {
			fmt.Println("[chaos_monkey] no worker found")
		}
		time.Sleep(time.Duration(interval * float64(time.Second)))
	}
}

func RunE() error {
	if err := logging.InitFromEnv("info"); err != nil {
		return fmt.Errorf("init logger: %w", err)
	}
	defer logging.Shutdown()

	root := &cobra.Command{Use: "chaos_monkey", Short: "Kill random worker", RunE: run}
	root.Flags().Float64Var(&interval, "interval", 60.0, "delay between kills")
	root.Flags().BoolVar(&once, "once", false, "kill only once")
	return root.Execute()
}

func main() {
	if err := RunE(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
