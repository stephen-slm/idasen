package desk

import (
	"strings"
	"testing"
)

func TestParseLinuxAddress(t *testing.T) {
	address, err := parseAddress("11:22:33:aa:bb:cc")
	if err != nil || address.String() != "11:22:33:AA:BB:CC" {
		t.Fatalf("parseAddress = (%v, %v), want 11:22:33:AA:BB:CC", address, err)
	}
	for _, invalid := range []string{"11:22:33:44:55", "11-22-33-AA-BB-CC", ":112233AABBCC::::", "11:22:33:AA:BB:GG", "00:00:00:00:00:00"} {
		if _, err := parseAddress(invalid); err == nil || !strings.Contains(err.Error(), "configure") {
			t.Errorf("parseAddress(%q) error = %v, want a configuration error", invalid, err)
		}
	}
}
