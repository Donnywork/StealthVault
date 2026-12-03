package main

import "testing"

func TestParseUnits(t *testing.T) {
	for in, want := range map[string]string{
		"0": "0", "0.01": "10000000000000000", "1": "1000000000000000000", ".5": "500000000000000000",
		"123.456789012345678901": "123456789012345678901",
	} {
		if got, err := parseUnits(in, 18); err != nil || got.String() != want {
			t.Errorf("parseUnits(%q) = %v, %v; want %s", in, got, err, want)
		}
	}
	for _, bad := range []string{"", ".", "-1", "1e5", "0.0000000000000000001", "1,5", " 1"} {
		if _, err := parseUnits(bad, 18); err == nil {
			t.Errorf("parseUnits(%q) accepted", bad)
		}
	}
}
