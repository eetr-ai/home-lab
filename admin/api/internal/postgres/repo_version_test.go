package postgres

import "testing"

func TestServerVersionNumber(t *testing.T) {
	cases := map[string]string{
		"18.7 (Debian 18.7-1.pgdg12+2)":    "18.7",
		"17.2 (Ubuntu 17.2-1.pgdg24.04+1)": "17.2",
		"18.7":                             "18.7",
		"19devel":                          "19devel",
		"":                                 "",
	}
	for raw, want := range cases {
		if got := serverVersionNumber(raw); got != want {
			t.Errorf("serverVersionNumber(%q) = %q, want %q", raw, got, want)
		}
	}
}
