// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package mdns

import (
	"context"
	"fmt"
	"net"
	"sort"
	"strings"
	"sync"

	"github.com/grandcat/zeroconf"
)

// Default service identifiers for orchestrator discovery.
const (
	DefaultService = "_fluxibri-orchestrator._tcp"
	DefaultDomain  = "local."
)

// AdvertiseConfig configures an mDNS advertisement.
type AdvertiseConfig struct {
	Instance   string
	Service    string
	Domain     string
	Host       string
	Port       int
	IPs        []net.IP
	Text       map[string]string
	Interfaces []net.Interface
}

// Advertiser wraps a zeroconf server and ensures clean shutdowns.
type Advertiser struct {
	server *zeroconf.Server
	once   sync.Once
}

// Close stops the underlying mDNS advertisement.
func (a *Advertiser) Close() {
	if a == nil {
		return
	}
	a.once.Do(func() {
		if a.server != nil {
			a.server.Shutdown()
		}
	})
}

// Advertise starts an mDNS advertisement. The advertisement runs until the
// provided context is cancelled. Call Close to stop the advertisement early.
func Advertise(ctx context.Context, cfg AdvertiseConfig) (*Advertiser, error) {
	if strings.TrimSpace(cfg.Instance) == "" {
		return nil, fmt.Errorf("mdns advertise: instance is required")
	}
	service := strings.TrimSpace(cfg.Service)
	if service == "" {
		service = DefaultService
	}
	domain := normalizeDomain(cfg.Domain)
	if cfg.Port <= 0 {
		return nil, fmt.Errorf("mdns advertise: port must be positive")
	}

	text := formatTXT(cfg.Text)
	var (
		srv *zeroconf.Server
		err error
	)
	if strings.TrimSpace(cfg.Host) != "" && len(cfg.IPs) > 0 {
		srv, err = zeroconf.RegisterProxy(
			cfg.Instance,
			service,
			domain,
			cfg.Port,
			ensureDomainSuffix(cfg.Host, domain),
			ipStrings(cfg.IPs),
			text,
			cfg.Interfaces,
		)
	} else {
		srv, err = zeroconf.Register(
			cfg.Instance,
			service,
			domain,
			cfg.Port,
			text,
			cfg.Interfaces,
		)
	}
	if err != nil {
		return nil, fmt.Errorf("mdns advertise: %w", err)
	}

	advertiser := &Advertiser{server: srv}
	go func() {
		<-ctx.Done()
		advertiser.Close()
	}()
	return advertiser, nil
}

func formatTXT(text map[string]string) []string {
	if len(text) == 0 {
		return nil
	}
	keys := make([]string, 0, len(text))
	for k := range text {
		if strings.TrimSpace(k) != "" {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		v := strings.TrimSpace(text[k])
		out = append(out, fmt.Sprintf("%s=%s", k, v))
	}
	return out
}

func ipStrings(ips []net.IP) []string {
	if len(ips) == 0 {
		return nil
	}
	out := make([]string, 0, len(ips))
	for _, ip := range ips {
		if ip == nil {
			continue
		}
		out = append(out, ip.String())
	}
	return out
}

func normalizeDomain(raw string) string {
	d := strings.TrimSpace(raw)
	if d == "" {
		return DefaultDomain
	}
	if !strings.HasSuffix(d, ".") {
		d += "."
	}
	return d
}

func ensureDomainSuffix(host, domain string) string {
	host = strings.TrimSuffix(strings.TrimSpace(host), ".")
	if host == "" {
		return host
	}
	domain = strings.TrimSuffix(domain, ".")
	if domain == "" {
		return host + "."
	}
	if strings.HasSuffix(host, domain) {
		return host + "."
	}
	return fmt.Sprintf("%s.%s.", host, domain)
}
