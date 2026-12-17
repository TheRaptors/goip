package iputil

import (
	"reflect"
	"testing"
)

func TestParseIP(t *testing.T) {
	cases := []struct {
		in   string
		want string
		ok   bool
	}{
		{"8.8.8.8", "8.8.8.8", true},
		{" 1.2.3.4 ", "1.2.3.4", true},
		{"2001:4860:4860::8888", "2001:4860:4860::8888", true},
		{"[2001:4860:4860::8888]", "2001:4860:4860::8888", true},
		{"fe80::1%eth0", "fe80::1", true},
		{"999.1.1.1", "", false},
		{"1.2.3", "", false},
		{"example.com", "", false},
		{"", "", false},
	}
	for _, c := range cases {
		got, ok := ParseIP(c.in)
		if ok != c.ok || got != c.want {
			t.Errorf("ParseIP(%q) = (%q, %v), want (%q, %v)", c.in, got, ok, c.want, c.ok)
		}
	}
}

func TestExtractIPs(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want []string
	}{
		{"ipv4 in log", "connect 8.8.8.8:443 failed", []string{"8.8.8.8"}},
		{"mixed v4 v6", "a 8.8.8.8 b 2001:4860:4860::8888 c 1.1.1.1", []string{"8.8.8.8", "2001:4860:4860::8888", "1.1.1.1"}},
		{"dedupe", "1.1.1.1 and 1.1.1.1", []string{"1.1.1.1"}},
		{"invalid octets", "999.1.2.3 1.2.3.4.5 1.2.3", []string{}},
		{"version string", "v1.2.3 and 1.2.3.4", []string{"1.2.3.4"}},
		{"time and mac", "time 12:34:56 mac aa:bb:cc:dd:ee:ff", []string{}},
		{"bracketed v6 with port", "http://[2001:db8::1]:8080/path", []string{"2001:db8::1"}},
		{"v6 after colon label", "IP:2001:db8::1", []string{"2001:db8::1"}},
		{"loopback v6", "ping ::1", []string{"::1"}},
		{"no ip", "hello world", []string{}},
		{"ip at line start/end", "1.2.3.4", []string{"1.2.3.4"}},
		{"adjacent digits", "11.2.3.4 and 1.2.3.45", []string{"11.2.3.4", "1.2.3.45"}},
	}
	for _, c := range cases {
		got := ExtractIPs(c.in)
		if len(got) == 0 && len(c.want) == 0 {
			continue
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: ExtractIPs(%q) = %v, want %v", c.name, c.in, got, c.want)
		}
	}
}

func TestLooksLikeDomain(t *testing.T) {
	cases := map[string]bool{
		"example.com":        true,
		"sub.example.co.uk":  true,
		"a-b.example.com":    true,
		"example.com.":       true,
		"localhost":          false,
		"1.2.3.4":            false,
		"foo.123":            false,
		"-bad.example.com":   false,
		"hello world":        false,
		"":                   false,
		"http://example.com": false,
	}
	for in, want := range cases {
		if got := LooksLikeDomain(in); got != want {
			t.Errorf("LooksLikeDomain(%q) = %v, want %v", in, got, want)
		}
	}
}
