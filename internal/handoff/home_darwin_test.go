package handoff

import "testing"

func TestAccountForUID(t *testing.T) {
	for _, raw := range []string{"alice\t\tUniqueID = (\n    501\n)\n", "alice 501", "alice UniqueID = 501"} {
		if name, err := accountForUID(raw, "501"); err != nil || name != "alice" {
			t.Fatalf("%q: %q, %v", raw, name, err)
		}
	}
	for _, raw := range []string{"", "alice 502", "alice UniqueID = ( 502 )", "alice UniqueID = ( 501 502 )", "alice 501\nbob 501", "alice UniqueID = ( 501 )\nbob UniqueID = ( 501 )", "../alice 501", ".. 501"} {
		if _, err := accountForUID(raw, "501"); err == nil {
			t.Fatalf("accepted %q", raw)
		}
	}
}
