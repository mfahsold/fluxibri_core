package wol

import (
	"encoding/hex"
	"errors"
	"net"
	"regexp"
	"strings"
)

var macRe = regexp.MustCompile(`(?i)[0-9a-f]{2}([:-]?[0-9a-f]{2}){5}`)

func SendMagicPacket(mac, ip string, port int) (bool, error) {
	if !macRe.MatchString(mac) {
		return false, errors.New("invalid MAC address")
	}
	hexmac := strings.ReplaceAll(strings.ReplaceAll(mac, ":", ""), "-", "")
	hw, err := hex.DecodeString(hexmac)
	if err != nil {
		return false, err
	}
	pkt := make([]byte, 6+16*len(hw))
	for i := 0; i < 6; i++ {
		pkt[i] = 0xff
	}
	for i := 0; i < 16; i++ {
		copy(pkt[6+i*len(hw):], hw)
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
