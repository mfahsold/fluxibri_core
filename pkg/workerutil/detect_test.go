package workerutil

import (
	"net"
	"testing"
)

func TestDetectIPAndMAC(t *testing.T) {
	ip := DetectIP()
	if net.ParseIP(ip) == nil {
		t.Fatalf("invalid ip %s", ip)
	}
	mac := DetectMAC()
	if mac == "" || mac == "00:00:00:00:00:00" {
		t.Fatalf("invalid mac %s", mac)
	}
}
