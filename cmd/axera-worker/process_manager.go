package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"sync"
	"time"

	"github.com/mfahsold/fluxibri_core/pkg/logging"
)

// processManager handles communication with the NPU process via stdin/stdout.
type processManager struct {
	ctx            context.Context
	command        string
	args           []string
	cmd            *exec.Cmd
	mu             sync.Mutex
	stdout         io.ReadCloser
	stderr         io.ReadCloser
	stdin          io.WriteCloser
	commMutex      sync.Mutex
	responseChan   chan []byte
	requestTimeout time.Duration
}

// newProcessManager creates a new manager that communicates using stdin/stdout.
func newProcessManager(ctx context.Context, command string, args ...string) (*processManager, error) {
	pm := &processManager{
		ctx:            ctx,
		command:        command,
		args:           args,
		responseChan:   make(chan []byte, 1),
		requestTimeout: 30 * time.Second, // Default timeout
	}

	if err := pm.start(); err != nil {
		return nil, err
	}

	go pm.run()

	return pm, nil
}

// Close ensures the process is terminated.
func (pm *processManager) Close() {
	pm.mu.Lock()
	defer pm.mu.Unlock()

	if pm.cmd != nil && pm.cmd.Process != nil {
		if err := pm.cmd.Process.Kill(); err != nil {
			logging.Errorf("Failed to kill process: %v", err)
		}
	}
}

// start configures and starts the underlying process.
func (pm *processManager) start() (err error) {
	pm.mu.Lock()
	defer pm.mu.Unlock()

	pm.cmd = exec.CommandContext(pm.ctx, pm.command, pm.args...)

	pm.stdout, err = pm.cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("failed to get stdout pipe: %w", err)
	}

	pm.stdin, err = pm.cmd.StdinPipe()
	if err != nil {
		return fmt.Errorf("failed to get stdin pipe: %w", err)
	}

	pm.stderr, err = pm.cmd.StderrPipe()
	if err != nil {
		return fmt.Errorf("failed to get stderr pipe: %w", err)
	}

	if err := pm.cmd.Start(); err != nil {
		return fmt.Errorf("failed to start process: %w", err)
	}

	logging.Infof("Started process %s with PID %d", pm.command, pm.cmd.Process.Pid)
	return nil
}

// run monitors the process and handles its IO.
func (pm *processManager) run() {
	// Ensure process is cleaned up on exit
	defer pm.Close()

	// Start reading from stdout and stderr
	go pm.readResponses()
	go pm.logStderr()

	// Wait for context cancellation
	<-pm.ctx.Done()
	logging.Infof("Context cancelled, stopping process manager for %s.", pm.command)
}

// logStderr continuously reads from the process's stderr and logs it.
func (pm *processManager) logStderr() {
	scanner := bufio.NewScanner(pm.stderr)
	for scanner.Scan() {
		logging.Warnf("[NPU Process stderr]: %s", scanner.Text())
	}
	if err := scanner.Err(); err != nil && err != io.EOF {
		logging.Errorf("Error reading from stderr: %v", err)
	}
}

// readResponses continuously reads from the response pipe.
func (pm *processManager) readResponses() {
	defer close(pm.responseChan)
	logging.Infof("Starting stdout reader for NPU process")
	scanner := bufio.NewScanner(pm.stdout)
	for scanner.Scan() {
		line := scanner.Bytes()
		logging.Infof("Read line from stdout: %s", string(line))

		// Make a copy of the buffer, as it can be reused by the scanner
		lineCopy := make([]byte, len(line))
		copy(lineCopy, line)

		select {
		case pm.responseChan <- lineCopy:
		case <-pm.ctx.Done():
			logging.Warnf("Context cancelled, stopping response reader.")
			return
		}
	}
	if err := scanner.Err(); err != nil {
		if err != io.EOF && err != io.ErrClosedPipe {
			logging.Errorf("Error reading from stdout: %v", err)
		}
	}
	logging.Warnf("Stdout reader for NPU process is closing.")
}

// SendRequest sends a request to the managed process and waits for a response.
func (pm *processManager) SendRequest(ctx context.Context, req *NPURequest) (*NPUResponse, error) {
	pm.commMutex.Lock()
	defer pm.commMutex.Unlock()

	requestBytes, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	// Append a newline character to delimit messages
	requestBytes = append(requestBytes, '\n')

	if _, err := pm.stdin.Write(requestBytes); err != nil {
		return nil, fmt.Errorf("failed to write to stdin: %w", err)
	}
	logging.Infof("Successfully wrote %d bytes to stdin", len(requestBytes))

	select {
	case responseBytes, ok := <-pm.responseChan:
		if !ok {
			return nil, fmt.Errorf("response channel closed unexpectedly")
		}
		logging.Infof("Received response from channel: %s", string(responseBytes))
		var resp NPUResponse
		if err := json.Unmarshal(responseBytes, &resp); err != nil {
			return nil, fmt.Errorf("failed to unmarshal response '%s': %w", string(responseBytes), err)
		}
		return &resp, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(pm.requestTimeout):
		return nil, fmt.Errorf("request timed out after %v", pm.requestTimeout)
	}
}
