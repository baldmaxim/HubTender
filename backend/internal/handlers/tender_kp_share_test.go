package handlers

import (
	"net/http/httptest"
	"testing"
)

func TestKPClientIP(t *testing.T) {
	cases := []struct {
		name       string
		realIP     string
		xff        string
		remoteAddr string
		want       string
	}{
		{"X-Real-IP приоритетнее", "203.0.113.7", "198.51.100.1", "10.0.0.1:5555", "203.0.113.7"},
		{"первый X-Forwarded-For", "", "198.51.100.1, 10.0.0.2", "10.0.0.1:5555", "198.51.100.1"},
		{"мусор в X-Real-IP пропускается", "not-an-ip", "198.51.100.1", "10.0.0.1:5555", "198.51.100.1"},
		{"мусор в XFF — адрес соединения", "", "evil\x00, 1.1.1.1", "10.0.0.1:5555", "10.0.0.1"},
		{"RemoteAddr", "", "", "10.0.0.1:5555", "10.0.0.1"},
		{"RemoteAddr IPv6", "", "", "[2001:db8::1]:443", "2001:db8::1"},
		{"IPv6 в X-Real-IP", "2001:db8::2", "", "10.0.0.1:5555", "2001:db8::2"},
		{"ничего", "", "", "", ""},
	}
	for _, c := range cases {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = c.remoteAddr
		if c.realIP != "" {
			r.Header.Set("X-Real-IP", c.realIP)
		}
		if c.xff != "" {
			r.Header["X-Forwarded-For"] = []string{c.xff}
		}
		if got := kpClientIP(r); got != c.want {
			t.Errorf("%s: %q, ожидалось %q", c.name, got, c.want)
		}
	}
}
