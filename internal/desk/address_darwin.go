package desk

import (
	"fmt"
	"strings"

	"tinygo.org/x/bluetooth"
)

func parseAddress(raw string) (bluetooth.Address, error) {
	// A CoreBluetooth peripheral identifier is a full UUID, not a short
	// service UUID. Ensure separators are in the right positions before parsing.
	if len(raw) == 36 && strings.Count(raw, "-") == 4 && raw[8] == '-' && raw[13] == '-' && raw[18] == '-' && raw[23] == '-' {
		if uuid, err := bluetooth.ParseUUID(raw); err == nil && uuid != (bluetooth.UUID{}) {
			return bluetooth.Address{UUID: uuid}, nil
		}
	}
	return bluetooth.Address{}, fmt.Errorf("invalid desk address %q: expected a CoreBluetooth peripheral UUID; run the configure command to select your desk on this Mac", raw)
}
