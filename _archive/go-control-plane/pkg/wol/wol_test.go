// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package wol

import (
	"encoding/hex"
	"net"
	"testing"

	"github.com/mfahsold/fluxibri_core/testhelpers/testutil"
)

func TestSendMagicPacketInvalid(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	if err := SendMagicPacket("xx:yy", "127.0.0.1", 9); err == nil {
		testutil.AssertTrue(t, false, "expected error for invalid MAC")
	}
}

func TestSendMagicPacket(t *testing.T) {
	logger := testutil.NewLogger(t)
	perf := testutil.NewPerformanceTracker(t)
	defer func() { logger.Summary(); perf.Report() }()

	l, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: 0})
	if err != nil {
		testutil.AssertNoError(t, err, "listen")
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
		testutil.AssertNoError(t, err, "send")
	}
	pkt := <-recv
	testutil.AssertEqual(t, len(pkt), 6+16*6, "wrong packet length")
	for i := 0; i < 6; i++ {
		testutil.AssertEqual(t, pkt[i], byte(0xff), "prefix byte mismatch")
	}
	mac, _ := hex.DecodeString("aabbccddeeff")
	for i := 0; i < 16; i++ {
		start := 6 + i*len(mac)
		got := pkt[start : start+len(mac)]
		testutil.AssertEqual(t, string(got), string(mac), "mac repeat mismatch")
	}
}
