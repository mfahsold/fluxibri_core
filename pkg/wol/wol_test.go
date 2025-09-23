// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package wol

import (
	"encoding/hex"
	"net"
	"testing"
)

func TestSendMagicPacketInvalid(t *testing.T) {
	if err := SendMagicPacket("xx:yy", "127.0.0.1", 9); err == nil {
		t.Fatalf("expected error for invalid MAC")
	}
}

func TestSendMagicPacket(t *testing.T) {
	l, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: 0})
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer l.Close()
	port := l.LocalAddr().(*net.UDPAddr).Port
	recv := make(chan []byte, 1)
	go func() {
		buf := make([]byte, 150)
		n, _, err := l.ReadFromUDP(buf)
		if err != nil {
			t.Error(err)
			return
		}
		recv <- buf[:n]
	}()
	err = SendMagicPacket("AA:BB:CC:DD:EE:FF", "127.0.0.1", port)
	if err != nil {
		t.Fatalf("send: %v", err)
	}
	pkt := <-recv
	if len(pkt) != 6+16*6 {
		t.Fatalf("wrong length %d", len(pkt))
	}
	for i := 0; i < 6; i++ {
		if pkt[i] != 0xff {
			t.Fatalf("prefix byte %d = %02x", i, pkt[i])
		}
	}
	mac, _ := hex.DecodeString("aabbccddeeff")
	for i := 0; i < 16; i++ {
		start := 6 + i*len(mac)
		if got := pkt[start : start+len(mac)]; string(got) != string(mac) {
			t.Fatalf("mac repeat %d mismatch", i)
		}
	}
}
