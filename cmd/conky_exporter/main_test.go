// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
)

func TestExporterReadsFile(t *testing.T) {
	data := `{"cpu":1,"mem":2,"swap":3,"net_up":4,"net_down":5,"temp":"6","battery":"7"}`
	f, err := os.CreateTemp(t.TempDir(), "metrics.json")
	if err != nil {
		t.Fatalf("tmp: %v", err)
	}
	if _, err := f.WriteString(data); err != nil {
		t.Fatalf("write: %v", err)
	}
	f.Close()
	addr, err := run("0", f.Name())
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	resp, err := http.Get("http://" + addr + "/metrics")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	out := string(b)
	if !strings.Contains(out, "fluxi_cpu_percent 1") || !strings.Contains(out, "fluxi_temp_celsius 6") {
		t.Fatalf("unexpected metrics:\n%s", out)
	}
}
