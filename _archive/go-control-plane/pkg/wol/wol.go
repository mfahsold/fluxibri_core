// SPDX-FileCopyrightText: 2025 The Fluxibri Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package wol

import (
	"bytes"
	"encoding/hex"
	"errors"
	"net"
	"strings"
)

// SendMagicPacket broadcasts a Wake-on-LAN packet to the given address.
// It returns an error when the message cannot be delivered.
func SendMagicPacket(mac, ip string, port int) error {
	hw, err := net.ParseMAC(mac)
	if err != nil {
		return errors.New("invalid MAC address")
	}
	hexmac := strings.ReplaceAll(hw.String(), ":", "")
	hwBytes, err := hex.DecodeString(hexmac)
	if err != nil {
		return err
	}
	prefix := bytes.Repeat([]byte{0xff}, 6)
	repeat := bytes.Repeat(hwBytes, 16)
	pkt := append(prefix, repeat...)
	addr := &net.UDPAddr{IP: net.ParseIP(ip), Port: port}
	conn, err := net.DialUDP("udp", nil, addr)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := conn.Write(pkt); err != nil {
		return err
	}
	return nil
}
