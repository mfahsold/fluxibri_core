// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package commands

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"

	"github.com/mfahsold/fluxibri_core/pkg/config"
	"github.com/spf13/cobra"
)

// FileReader matches os.ReadFile to allow injection for tests.
type FileReader func(string) ([]byte, error)

// NewEnvInfoCommand returns a cobra command that prints environment details.
func NewEnvInfoCommand(execFn ExecRunner, readFileFn FileReader) *cobra.Command {
	if execFn == nil {
		execFn = exec.Command
	}
	if readFileFn == nil {
		readFileFn = os.ReadFile
	}
	cmd := &cobra.Command{
		Use:   "env-info",
		Short: "Print environment details",
		RunE: func(cmd *cobra.Command, args []string) error {
			return writeEnvInfo(cmd.OutOrStdout(), execFn, readFileFn)
		},
	}
	return cmd
}

func writeEnvInfo(w io.Writer, execFn ExecRunner, readFileFn FileReader) error {
	if w == nil {
		w = os.Stdout
	}
	if _, err := fmt.Fprint(w, "go version: "); err != nil {
		return err
	}
	if c := execFn(config.GoBinary(), "version"); c != nil {
		if out, err := c.Output(); err == nil {
			if _, err := fmt.Fprint(w, string(out)); err != nil {
				return err
			}
		} else {
			if _, err := fmt.Fprintln(w, "go not found"); err != nil {
				return err
			}
		}
	} else {
		if _, err := fmt.Fprintln(w, "go not found"); err != nil {
			return err
		}
	}

	release := runtime.GOOS
	if data, err := readFileFn("/etc/os-release"); err == nil {
		for _, line := range strings.Split(string(data), "\n") {
			if strings.HasPrefix(line, "PRETTY_NAME=") {
				release = strings.Trim(line[len("PRETTY_NAME="):], "\"")
				break
			}
		}
	}
	if _, err := fmt.Fprintf(w, "os release: %s\n", release); err != nil {
		return err
	}

	cpu := "unknown"
	if runtime.GOOS == "linux" {
		if data, err := readFileFn("/proc/cpuinfo"); err == nil {
			for _, line := range strings.Split(string(data), "\n") {
				if strings.HasPrefix(line, "model name") {
					if parts := strings.SplitN(line, ":", 2); len(parts) == 2 {
						cpu = strings.TrimSpace(parts[1])
						break
					}
				}
			}
		}
	}
	if cpu == "unknown" {
		if c := execFn("sysctl", "-n", "machdep.cpu.brand_string"); c != nil {
			if out, err := c.Output(); err == nil {
				cpu = strings.TrimSpace(string(out))
			}
		}
	}
	if _, err := fmt.Fprintf(w, "cpu: %s\n", cpu); err != nil {
		return err
	}

	if _, err := fmt.Fprint(w, "docker: "); err != nil {
		return err
	}
	if c := execFn("docker", "--version"); c != nil {
		if out, err := c.Output(); err == nil {
			if _, err := fmt.Fprint(w, string(out)); err != nil {
				return err
			}
		} else {
			if _, err := fmt.Fprintln(w, "docker not found"); err != nil {
				return err
			}
		}
	} else {
		if _, err := fmt.Fprintln(w, "docker not found"); err != nil {
			return err
		}
	}

	vars := []string{"SMALL_MODEL_PATH", "BIG_MODEL_PATH", "MICRO_MODEL_PATH", "MODEL_CACHE"}
	for _, v := range vars {
		if _, err := fmt.Fprintf(w, "%s=%s\n", v, os.Getenv(v)); err != nil {
			return err
		}
	}
	return nil
}
