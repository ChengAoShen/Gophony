package app

import (
	"errors"
	"net"
	"net/url"
	"os"
	"runtime"
	"strings"
)

// A proxy of the user's own, in place of the system's: Settings › Network.
// Only WebView2 (Windows) takes one from the app, as a browser argument
// read once, when its environment is created; WKWebView and WebKitGTK
// follow the system's settings alone. So it is a Windows setting, and a
// change applies once the app starts again.

// proxySupported reports whether this platform's web view takes a proxy
// of the app's.
const proxySupported = runtime.GOOS == "windows"

// proxyInUse is the proxy the app started with, "" for the system's.
var proxyInUse string

var errBadProxy = errors.New("bad proxy")

// normalizeProxy checks the proxy the user typed and returns it as
// scheme://host:port: an address without a scheme is an HTTP proxy's.
// "" is no proxy of the user's, the system's then.
func normalizeProxy(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", nil
	}
	if !strings.Contains(s, "://") {
		s = "http://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" || u.Port() == "" || u.Hostname() == "" || (u.Path != "" && u.Path != "/") || u.User != nil {
		return "", errBadProxy
	}
	switch u.Scheme = strings.ToLower(u.Scheme); u.Scheme {
	case "http", "https", "socks5", "socks5h":
	default:
		return "", errBadProxy
	}
	return u.Scheme + "://" + net.JoinHostPort(u.Hostname(), u.Port()), nil
}

// chromiumProxy is p as Chromium's --proxy-server takes it, which knows
// socks5 and resolves names through the proxy with it, not socks5h.
func chromiumProxy(p string) string {
	if rest, ok := strings.CutPrefix(p, "socks5h://"); ok {
		return "socks5://" + rest
	}
	return p
}

// useProxy sends the app's traffic through p, the proxy of the settings,
// before any of it starts: YouTube Music's pages, through WebView2's
// arguments, and Go's own requests (covers, lyrics, Last.fm, updates),
// through the environment that Go's transport and package netproxy read.
func useProxy(p string) {
	if !proxySupported {
		return
	}
	p, err := normalizeProxy(p)
	if err != nil || p == "" {
		return
	}
	proxyInUse = p
	arg := "--proxy-server=" + chromiumProxy(p)
	if prev := os.Getenv("WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS"); prev != "" {
		arg = prev + " " + arg
	}
	os.Setenv("WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS", arg)
	os.Setenv("HTTP_PROXY", p)
	os.Setenv("HTTPS_PROXY", p)
}
