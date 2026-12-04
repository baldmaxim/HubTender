package config

import "testing"

func TestParseKPShareBaseURL(t *testing.T) {
	cases := []struct {
		raw, base, invalid string
	}{
		{"", "", ""},
		{"  ", "", ""},
		{"https://kp.su10.ru", "https://kp.su10.ru", ""},
		{" https://kp.su10.ru/ ", "https://kp.su10.ru", ""},
		{"http://localhost:8080", "http://localhost:8080", ""},
		{"kp.su10.ru", "", "kp.su10.ru"},
		{"ftp://kp.su10.ru", "", "ftp://kp.su10.ru"},
		{"https://kp.su10.ru/k", "", "https://kp.su10.ru/k"},
		{"https://kp.su10.ru/?a=1", "", "https://kp.su10.ru/?a=1"},
		{"https://kp.su10.ru#x", "", "https://kp.su10.ru#x"},
		{"https://", "", "https://"},
	}
	for _, c := range cases {
		base, invalid := parseKPShareBaseURL(c.raw)
		if base != c.base || invalid != c.invalid {
			t.Errorf("%q: got (%q, %q), want (%q, %q)", c.raw, base, invalid, c.base, c.invalid)
		}
	}
}
