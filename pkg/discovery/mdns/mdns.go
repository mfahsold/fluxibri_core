// Package mdns provides mDNS service discovery
package mdns

import (
	"context"
	"errors"
	"time"
)

// ErrNoEntries is returned when no mDNS entries are found
var ErrNoEntries = errors.New("no mDNS entries found")

// ServiceInstance represents a discovered service instance
type ServiceInstance struct {
	HostName string
	Port     int
}

// BestHost returns the best hostname for this service instance
func (s ServiceInstance) BestHost() (string, error) {
	return s.HostName, nil
}

// BestPort returns the best port for this service instance
func (s ServiceInstance) BestPort(defaultPort int) (int, error) {
	if s.Port > 0 {
		return s.Port, nil
	}
	return defaultPort, nil
}

// DiscoverOptions configures the discovery process
type DiscoverOptions struct {
	Domain  string
	Timeout time.Duration
	Limit   int
}

// Discover performs mDNS service discovery
func Discover(ctx context.Context, serviceName string, opts DiscoverOptions) ([]ServiceInstance, error) {
	// Stub implementation - return empty results
	return []ServiceInstance{}, nil
}

// AdvertiseConfig configures the advertisement process
type AdvertiseConfig struct {
	Instance string
	Service  string
	Domain   string
	Host     string
	Port     int
	IPs      []string
	Text     map[string]string
}

// Advertiser represents an mDNS advertisement
type Advertiser struct {
	config AdvertiseConfig
}

// Advertise starts advertising a service via mDNS
func Advertise(ctx context.Context, config AdvertiseConfig) (*Advertiser, error) {
	// Stub implementation - just return an advertiser
	return &Advertiser{config: config}, nil
}

// Close stops the mDNS advertisement
func (a *Advertiser) Close() error {
	// Stub implementation - nothing to do
	return nil
}
