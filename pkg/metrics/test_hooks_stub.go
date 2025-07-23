//go:build !test

package metrics

import "github.com/prometheus/client_golang/prometheus"

func StartTest(addr string, reg *prometheus.Registry) (string, <-chan struct{}, error) {
	ch := make(chan struct{})
	a, err := start(addr, reg)
	close(ch)
	return a, ch, err
}
