// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package mdns

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/grandcat/zeroconf"
)

// ErrNoEntries indicates that no mDNS records were discovered.
var ErrNoEntries = errors.New("mdns: no instances discovered")

// DiscoverOptions controls the discovery process.
type DiscoverOptions struct {
	Domain  string
	Timeout time.Duration
	Limit   int
}

// ServiceInstance represents a discovered service record.
type ServiceInstance struct {
	Instance string
	Service  string
	Domain   string
	HostName string
	Port     int
	IPv4     []net.IP
	IPv6     []net.IP
	Text     map[string]string
}

// Discover retrieves service instances from mDNS.
func Discover(ctx context.Context, service string, opts DiscoverOptions) ([]ServiceInstance, error) {
	service = strings.TrimSpace(service)
	if service == "" {
		service = DefaultService
	}
	domain := normalizeDomain(opts.Domain)
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 5 * time.Second
	}

	resolver, err := zeroconf.NewResolver(nil)
	if err != nil {
		return nil, fmt.Errorf("mdns: create resolver: %w", err)
	}

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	entries := make(chan *zeroconf.ServiceEntry)
	var (
		wg     sync.WaitGroup
		mu     sync.Mutex
		result []ServiceInstance
		seen   = make(map[string]struct{})
	)

	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			select {
			case <-ctx.Done():
				return
			case entry, ok := <-entries:
				if !ok {
					return
				}
				inst := fromEntry(entry)
				key := fmt.Sprintf("%s|%s|%d", inst.Instance, inst.HostName, inst.Port)

				mu.Lock()
				if _, ok := seen[key]; !ok {
					seen[key] = struct{}{}
					result = append(result, inst)
					if opts.Limit > 0 && len(result) >= opts.Limit {
						mu.Unlock()
						cancel()
						return
					}
				}
				mu.Unlock()
			}
		}
	}()

	if err := resolver.Browse(ctx, service, domain, entries); err != nil {
		cancel()
		wg.Wait()
		return nil, fmt.Errorf("mdns: browse service %q: %w", service, err)
	}

	<-ctx.Done()
	wg.Wait()

	mu.Lock()
	defer mu.Unlock()
	if len(result) == 0 {
		return nil, ErrNoEntries
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].Instance < result[j].Instance
	})
	return result, nil
}

func fromEntry(entry *zeroconf.ServiceEntry) ServiceInstance {
	inst := ServiceInstance{
		Instance: entry.Instance,
		Service:  entry.Service,
		Domain:   normalizeDomain(entry.Domain),
		HostName: strings.TrimSuffix(entry.HostName, "."),
		Port:     entry.Port,
		Text:     parseTXT(entry.Text),
	}
	if len(entry.AddrIPv4) > 0 {
		inst.IPv4 = append([]net.IP(nil), entry.AddrIPv4...)
	}
	if len(entry.AddrIPv6) > 0 {
		inst.IPv6 = append([]net.IP(nil), entry.AddrIPv6...)
	}
	return inst
}

func parseTXT(txt []string) map[string]string {
	if len(txt) == 0 {
		return nil
	}
	out := make(map[string]string, len(txt))
	for _, item := range txt {
		parts := strings.SplitN(item, "=", 2)
		key := strings.TrimSpace(parts[0])
		if key == "" {
			continue
		}
		val := ""
		if len(parts) == 2 {
			val = strings.TrimSpace(parts[1])
		}
		out[key] = val
	}
	return out
}

// BestHost selects the most appropriate host for connecting to the service.
func (s ServiceInstance) BestHost() (string, error) {
	if strings.TrimSpace(s.HostName) != "" {
		return s.HostName, nil
	}
	if len(s.IPv4) > 0 && s.IPv4[0] != nil {
		return s.IPv4[0].String(), nil
	}
	if len(s.IPv6) > 0 && s.IPv6[0] != nil {
		return s.IPv6[0].String(), nil
	}
	return "", errors.New("mdns: no usable address in service entry")
}

// BestPort returns the advertised port or falls back to the provided default.
func (s ServiceInstance) BestPort(fallback string) (int, error) {
	if s.Port > 0 {
		return s.Port, nil
	}
	if fallback == "" {
		return 0, errors.New("mdns: fallback port empty")
	}
	p, err := strconv.Atoi(fallback)
	if err != nil {
		return 0, fmt.Errorf("mdns: fallback port parse: %w", err)
	}
	return p, nil
}
