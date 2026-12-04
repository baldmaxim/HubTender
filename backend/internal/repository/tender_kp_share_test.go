package repository

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestSanitizeShareText(t *testing.T) {
	long := strings.Repeat("я", 600)
	got := SanitizeShareText(long, shareMaxUserAgentRunes)
	if utf8.RuneCountInString(got) != shareMaxUserAgentRunes || !utf8.ValidString(got) {
		t.Errorf("обрезка по рунам: %d рун, valid=%v", utf8.RuneCountInString(got), utf8.ValidString(got))
	}
	cases := map[string]string{
		"  Mozilla/5.0  ": "Mozilla/5.0",
		"bad\xff\xfeutf":  "badutf",
		"nul\x00byte":     "nulbyte",
		"":                "",
		"Привет, мир":     "Привет, мир",
	}
	for in, want := range cases {
		if got := SanitizeShareText(in, 100); got != want {
			t.Errorf("SanitizeShareText(%q)=%q, ожидалось %q", in, got, want)
		}
	}
	if got := SanitizeShareText(strings.Repeat("1", 100), shareMaxIPRunes); len(got) != shareMaxIPRunes {
		t.Errorf("ip длиннее лимита: %d", len(got))
	}
}
