// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package healthdash

import (
	"context"
	"html/template"
	"net/http"
	"sync"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// Collector periodically polls gRPC health endpoints and serves a small dashboard.
type Collector struct {
	clients  map[string]healthpb.HealthClient
	statuses map[string]healthpb.HealthCheckResponse_ServingStatus
	mu       sync.RWMutex
}

var statusGauge = promauto.NewGaugeVec(prometheus.GaugeOpts{
	Name: "health_status",
	Help: "Health status of monitored nodes (1=SERVING, 0 otherwise)",
}, []string{"node"})

// New creates a collector for the given service addresses.
func New(addresses map[string]string) *Collector {
	c := &Collector{
		clients:  make(map[string]healthpb.HealthClient),
		statuses: make(map[string]healthpb.HealthCheckResponse_ServingStatus),
	}
	for name, addr := range addresses {
		conn, err := grpc.Dial(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
		if err == nil {
			c.clients[name] = healthpb.NewHealthClient(conn)
		}
	}
	return c
}

// Start begins polling every interval until ctx is done.
func (c *Collector) Start(ctx context.Context, interval time.Duration) {
	go func() {
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			c.poll(ctx)
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	}()
}

func (c *Collector) poll(ctx context.Context) {
	for name, cl := range c.clients {
		resp, err := cl.Check(ctx, &healthpb.HealthCheckRequest{})
		status := healthpb.HealthCheckResponse_UNKNOWN
		if err == nil {
			status = resp.GetStatus()
		}
		c.mu.Lock()
		c.statuses[name] = status
		c.mu.Unlock()
		val := 0.0
		if status == healthpb.HealthCheckResponse_SERVING {
			val = 1.0
		}
		statusGauge.WithLabelValues(name).Set(val)
	}
}

var tpl = template.Must(template.New("dash").Parse(`<html><body><h1>Health</h1><ul>{{range $n,$s:=.}}<li>{{$n}}: {{$s}}</li>{{end}}</ul></body></html>`))

// ServeHTTP renders the current statuses.
func (c *Collector) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	tpl.Execute(w, c.statuses)
}
