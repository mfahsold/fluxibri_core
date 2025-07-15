package wol

import (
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
	pkt := make([]byte, 6+16*len(hwBytes))
	for i := 0; i < 6; i++ {
		pkt[i] = 0xff
	}
	for i := 0; i < 16; i++ {
		copy(pkt[6+i*len(hwBytes):], hwBytes)
	}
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
