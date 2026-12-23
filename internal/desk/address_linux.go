package desk

import (
	"fmt"
	"net"

	"tinygo.org/x/bluetooth"
)

func parseAddress(raw string) (bluetooth.Address, error) {
	// Unlike bluetooth.ParseMAC, net.ParseMAC validates separator positions
	// and accepts lowercase. Only accept the standard six-byte colon form.
	if len(raw) == 17 && raw[2] == ':' && raw[5] == ':' && raw[8] == ':' && raw[11] == ':' && raw[14] == ':' {
		if mac, err := net.ParseMAC(raw); err == nil {
			address := bluetooth.MAC{mac[5], mac[4], mac[3], mac[2], mac[1], mac[0]}
			if address != (bluetooth.MAC{}) {
				return bluetooth.Address{MACAddress: bluetooth.MACAddress{MAC: address}}, nil
			}
		}
	}
	return bluetooth.Address{}, fmt.Errorf("invalid desk address %q: expected a Bluetooth MAC address (e.g. 11:22:33:AA:BB:CC); run the configure command to select your desk", raw)
}
