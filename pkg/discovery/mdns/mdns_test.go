// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package mdns

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"
)

func TestFormatTXT(t *testing.T) {
	t.Parallel()
	txt := formatTXT(map[string]string{
		"role":     "orchestrator",
		"instance": "alpha",
	})
	if len(txt) != 2 {
		t.Fatalf("expected 2 txt entries, got %d", len(txt))
	}
	if txt[0] != "instance=alpha" || txt[1] != "role=orchestrator" {
		t.Fatalf("unexpected ordering %+v", txt)
	}
}

func TestParseTXT(t *testing.T) {
	t.Parallel()
	got := parseTXT([]string{"role=orchestrator", "flag"})
	if got["role"] != "orchestrator" {
		t.Fatalf("unexpected value %s", got["role"])
	}
	if _, ok := got["flag"]; !ok {
		t.Fatalf("expected flag key")
	}
}

func TestAdvertiseAndDiscover(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	port, err := pickFreePort()
	if err != nil {
		t.Fatalf("pick port: %v", err)
	}

	cfg := AdvertiseConfig{
		Instance: "test-orchestrator",
		Service:  DefaultService,
		Domain:   DefaultDomain,
		Host:     "test-orchestrator",
		Port:     port,
		IPs:      []net.IP{net.ParseIP("127.0.0.1")},
		Text: map[string]string{
			"role": "orchestrator",
		},
	}

	adv, err := Advertise(ctx, cfg)
	if err != nil {
		t.Fatalf("advertise: %v", err)
	}
	t.Cleanup(adv.Close)

	time.Sleep(500 * time.Millisecond)

	entries, err := Discover(ctx, DefaultService, DiscoverOptions{
		Domain:  DefaultDomain,
		Timeout: 2 * time.Second,
		Limit:   1,
	})
	if errors.Is(err, ErrNoEntries) {
		t.Skip("mDNS responses unavailable in this environment")
	}
	if err != nil {
		t.Fatalf("discover: %v", err)
	}
	if len(entries) == 0 {
		t.Skip("no entries discovered; likely multicast blocked")
	}
	entry := entries[0]
	if entry.Text["role"] != "orchestrator" {
		t.Fatalf("unexpected txt %+v", entry.Text)
	}
}

func TestBestHostAndPort(t *testing.T) {
	t.Parallel()
	inst := ServiceInstance{
		HostName: "",
		IPv4:     []net.IP{net.ParseIP("192.168.1.10")},
		Port:     0,
	}
	host, err := inst.BestHost()
	if err != nil || host != "192.168.1.10" {
		t.Fatalf("unexpected host %s err=%v", host, err)
	}
	port, err := inst.BestPort("9000")
	if err != nil || port != 9000 {
		t.Fatalf("unexpected port %d err=%v", port, err)
	}
}

func pickFreePort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}
