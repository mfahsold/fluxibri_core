//go:build test

package metrics

import (
	"github.com/prometheus/client_golang/prometheus"
	"sync"
)

var readyMu sync.Mutex
var readyCh chan struct{}

// StartTest launches the exporter and signals when the server is ready.
func StartTest(addr string, reg *prometheus.Registry) (string, <-chan struct{}, error) {
	readyMu.Lock()
	readyCh = make(chan struct{})
	ch := readyCh
	readyMu.Unlock()
	a, err := start(addr, reg)
	close(ch)
	return a, ch, err
}
