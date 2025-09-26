// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"encoding/json"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"

	"github.com/mfahsold/fluxibri_core/pkg/envutil"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

type metricsFile struct {
	path string
}

func (m metricsFile) update() {
	f, err := os.Open(m.path)
	if err != nil {
		return
	}
	defer f.Close()
	var data struct {
		CPU     float64 `json:"cpu"`
		Mem     float64 `json:"mem"`
		Swap    float64 `json:"swap"`
		NetUp   float64 `json:"net_up"`
		NetDown float64 `json:"net_down"`
		Temp    string  `json:"temp"`
		Battery string  `json:"battery"`
	}
	if err := json.NewDecoder(f).Decode(&data); err != nil {
		return
	}
	cpuGauge.Set(data.CPU)
	memGauge.Set(data.Mem)
	swapGauge.Set(data.Swap)
	upGauge.Set(data.NetUp)
	downGauge.Set(data.NetDown)
	if v, err := strconv.ParseFloat(data.Temp, 64); err == nil {
		tempGauge.Set(v)
	}
	if v, err := strconv.ParseFloat(data.Battery, 64); err == nil {
		battGauge.Set(v)
	}
}

var (
	cpuGauge  = prometheus.NewGauge(prometheus.GaugeOpts{Name: "fluxi_cpu_percent", Help: "CPU usage percent"})
	memGauge  = prometheus.NewGauge(prometheus.GaugeOpts{Name: "fluxi_mem_percent", Help: "Memory usage percent"})
	swapGauge = prometheus.NewGauge(prometheus.GaugeOpts{Name: "fluxi_swap_percent", Help: "Swap usage percent"})
	upGauge   = prometheus.NewGauge(prometheus.GaugeOpts{Name: "fluxi_net_up_kb", Help: "Network upload kB/s"})
	downGauge = prometheus.NewGauge(prometheus.GaugeOpts{Name: "fluxi_net_down_kb", Help: "Network download kB/s"})
	tempGauge = prometheus.NewGauge(prometheus.GaugeOpts{Name: "fluxi_temp_celsius", Help: "CPU temperature in C"})
	battGauge = prometheus.NewGauge(prometheus.GaugeOpts{Name: "fluxi_battery_percent", Help: "Battery level"})
)

func run(port, file string) (string, error) {
	prometheus.MustRegister(cpuGauge, memGauge, swapGauge, upGauge, downGauge, tempGauge, battGauge)
	mf := metricsFile{path: file}
	mux := http.NewServeMux()
	mux.HandleFunc("/metrics", func(w http.ResponseWriter, r *http.Request) {
		mf.update()
		promhttp.Handler().ServeHTTP(w, r)
	})
	ln, err := net.Listen("tcp", "127.0.0.1:"+port)
	if err != nil {
		return "", err
	}
	addr := ln.Addr().String()
	log.Printf("conky exporter listening on %s, reading %s", addr, file)
	go http.Serve(ln, mux)
	return addr, nil
}

func main() {
	file := envutil.Get("CONKY_METRICS_FILE", "/tmp/fluxi_metrics.json")
	port := envutil.Get("PROM_PORT", "8000")
	if _, err := run(port, file); err != nil {
		log.Fatal(err)
	}
}
