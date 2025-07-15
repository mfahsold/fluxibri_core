package wol

import (
	"bytes"
	"encoding/hex"
	"errors"
	"net"
	"strings"
)

func SendMagicPacket(mac, ip string, port int) (bool, error) {
	hw, err := net.ParseMAC(mac)
	if err != nil {
		return false, errors.New("invalid MAC address")
	}
	hexmac := strings.ReplaceAll(hw.String(), ":", "")
	hwBytes, err := hex.DecodeString(hexmac)
	if err != nil {
		return false, err
	}
	prefix := bytes.Repeat([]byte{0xff}, 6)
	repeat := bytes.Repeat(hwBytes, 16)
	pkt := append(prefix, repeat...)
	addr := &net.UDPAddr{IP: net.ParseIP(ip), Port: port}
	conn, err := net.DialUDP("udp", nil, addr)
	if err != nil {
		return false, err
	}
	defer conn.Close()
	if _, err := conn.Write(pkt); err != nil {
		return false, err
	}
	return true, nil
}
