package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"sync"

	"github.com/mfahsold/fluxibri_core/pkg/logging"
)

// processManager handles the lifecycle of the tokenizer and inference processes.
type processManager struct {
	ctx            context.Context
	command        string
	args           []string
	cmd            *exec.Cmd
	mu             sync.Mutex
	stdout, stderr io.ReadCloser
}

// newProcessManager creates a new process manager.
func newProcessManager(ctx context.Context, command string, args ...string) (*processManager, error) {
	return &processManager{
		ctx:     ctx,
		command: command,
		args:    args,
	}, nil
}

// run starts and monitors the managed process.
func (pm *processManager) run() error {
	pm.mu.Lock()
	pm.cmd = exec.CommandContext(pm.ctx, pm.command, pm.args...)
	var err error
	pm.stdout, err = pm.cmd.StdoutPipe()
	if err != nil {
		pm.mu.Unlock()
		return fmt.Errorf("failed to get stdout pipe: %w", err)
	}
	pm.stderr, err = pm.cmd.StderrPipe()
	if err != nil {
		pm.mu.Unlock()
		return fmt.Errorf("failed to get stderr pipe: %w", err)
	}
	pm.mu.Unlock()

	if err := pm.cmd.Start(); err != nil {
		return fmt.Errorf("failed to start process: %w", err)
	}
	logging.Infof("Process '%s' started with PID %d", pm.command, pm.cmd.Process.Pid)

	var wg sync.WaitGroup
	wg.Add(2)
	go pm.logStream(&wg, "stdout", pm.stdout)
	go pm.logStream(&wg, "stderr", pm.stderr)

	err = pm.cmd.Wait()
	wg.Wait() // Wait for logging to finish

	if err != nil {
		return fmt.Errorf("process exited with error: %w", err)
	}

	logging.Infof("Process '%s' exited gracefully.", pm.command)
	return nil
}

func (pm *processManager) logStream(wg *sync.WaitGroup, streamName string, stream io.ReadCloser) {
	defer wg.Done()
	scanner := bufio.NewScanner(stream)
	for scanner.Scan() {
		line := scanner.Text()
		// Simple heuristic to determine log level
		lowerLine := strings.ToLower(line)
		if strings.Contains(lowerLine, "error") {
			logging.Errorf("[%s] %s", streamName, line)
		} else if strings.Contains(lowerLine, "warn") {
			logging.Warnf("[%s] %s", streamName, line)
		} else {
			logging.Infof("[%s] %s", streamName, line)
		}
	}
	if err := scanner.Err(); err != nil {
		logging.Errorf("Error reading from %s stream: %v", streamName, err)
	}
}

// stop terminates the managed processes.
func (pm *processManager) stop() {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	if pm.cmd != nil && pm.cmd.Process != nil {
		logging.Infof("Stopping process '%s' (PID %d)...", pm.command, pm.cmd.Process.Pid)
		if err := pm.cmd.Process.Kill(); err != nil {
			logging.Warnf("Failed to kill process %d: %v", pm.cmd.Process.Pid, err)
		}
	}
}
