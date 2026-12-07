package app

import "testing"

func TestNormalizeProxy(t *testing.T) {
	for in, want := range map[string]string{
		"":                         "",
		"  ":                       "",
		"127.0.0.1:7890":           "http://127.0.0.1:7890",
		" HTTP://Proxy.lan:8080/ ": "http://Proxy.lan:8080",
		"socks5://127.0.0.1:1080":  "socks5://127.0.0.1:1080",
		"socks5h://[::1]:1080":     "socks5h://[::1]:1080",
		"https://p.example:443":    "https://p.example:443",
	} {
		if got, err := normalizeProxy(in); err != nil || got != want {
			t.Errorf("normalizeProxy(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"127.0.0.1", "ftp://h:21", "http://:80", "http://h:80/x", "http://u:p@h:80", "not a url:"} {
		if _, err := normalizeProxy(in); err == nil {
			t.Errorf("normalizeProxy(%q) accepted", in)
		}
	}
	if got := chromiumProxy("socks5h://h:1"); got != "socks5://h:1" {
		t.Errorf("chromiumProxy = %q", got)
	}
}
