package workerutil

import (
	"errors"
	"net"
	"os"
	"testing"
)

func TestDetectIPEnvOverride(t *testing.T) {
	const ip = "198.51.100.5"
	os.Setenv("NODE_IP", ip)
	defer os.Unsetenv("NODE_IP")
	if got := DetectIP(); got != ip {
		t.Fatalf("expected %s, got %s", ip, got)
	}
}

func TestDetectIPInterfaceFallback(t *testing.T) {
	os.Unsetenv("NODE_IP")
	oldDial := netDial
	oldIf := netInterfaces
	oldAddrs := interfaceAddrs
	defer func() {
		netDial = oldDial
		netInterfaces = oldIf
		interfaceAddrs = oldAddrs
	}()
	netDial = func(network, addr string) (net.Conn, error) { return nil, errors.New("fail") }
	iface := net.Interface{Index: 1, Flags: net.FlagUp, Name: "eth0"}
	netInterfaces = func() ([]net.Interface, error) { return []net.Interface{iface}, nil }
	interfaceAddrs = func(i net.Interface) ([]net.Addr, error) {
		if i.Name != "eth0" {
			return nil, errors.New("unknown")
		}
		return []net.Addr{&net.IPNet{IP: net.ParseIP("203.0.113.1"), Mask: net.CIDRMask(24, 32)}}, nil
	}
	if got := DetectIP(); got != "203.0.113.1" {
		t.Fatalf("fallback %s", got)
	}
}
