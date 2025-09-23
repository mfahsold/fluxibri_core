// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build smoke

package tests

import (
	"context"
	"net"
	"net/http"
	"time"
)

// waitForPort repeatedly checks addr until it accepts connections or timeout elapses.
func waitForPort(addr string, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		conn, err := net.Dial("tcp", addr)
		if err == nil {
			conn.Close()
			return nil
		}
		if _, err = http.Get("http://" + addr); err == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return &net.OpError{Op: "dial", Net: "tcp", Addr: nil, Err: errTimeout(addr)}
		case <-ticker.C:
		}
	}
}

type errTimeout string

func (e errTimeout) Error() string { return "timeout waiting for " + string(e) }
