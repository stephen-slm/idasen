package desk

import (
	"strings"
	"testing"
)

func TestParseDarwinAddress(t *testing.T) {
	const raw = "01234567-89AB-CDEF-0123-456789ABCDEF"
	address, err := parseAddress(raw)
	if err != nil || !strings.EqualFold(address.String(), raw) {
		t.Fatalf("parseAddress = (%v, %v), want %s", address, err, raw)
	}
	for _, invalid := range []string{
		"11:22:33:AA:BB:CC", "1800", "-1234567-89ab-cdef-0123-456789abcdef",
		"01234567-89AB-CDEF-0123-456789ABCDEG", "00000000-0000-0000-0000-000000000000",
	} {
		if _, err := parseAddress(invalid); err == nil || !strings.Contains(err.Error(), "configure") {
			t.Errorf("parseAddress(%q) error = %v, want a configuration error", invalid, err)
		}
	}
}
