package main

import (
	"os/exec"
	"regexp"
	"strings"
	"testing"
)

// TestBridgeCommands checks the page's command object: a key given twice
// in a JavaScript object literal silently keeps only the last, as once
// hid the resume behind playEndpoint; and every command the app sends
// must exist in it.
func TestBridgeCommands(t *testing.T) {
	src := bridgeJS
	start := strings.Index(src, "window.__gophony = Object.freeze({")
	if start < 0 {
		t.Fatal("bridge.js: the command object is missing")
	}
	method := regexp.MustCompile(`(?m)^    (?:async\s+)?([A-Za-z_$][\w$]*)\s*(?:\(|:)`)
	seen := map[string]bool{}
	for _, m := range method.FindAllStringSubmatch(src[start:], -1) {
		if seen[m[1]] {
			t.Errorf("bridge.js: command %q is defined twice; the first is lost", m[1])
		}
		seen[m[1]] = true
	}
	for _, name := range []string{"play", "pause", "next", "previous", "seek", "setVolume", "toggleLike",
		"toggleDislike", "focusSearch", "setVideoMode", "playEndpoint", "setEQ", "queue", "queueAdd", "account", "api"} {
		if !seen[name] {
			t.Errorf("bridge.js: the app sends %q, which the page does not define", name)
		}
	}
}

// TestBridgeSyntax parses bridge.js with Node, where it is installed.
func TestBridgeSyntax(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	if out, err := exec.Command(node, "--check", "inject/bridge.js").CombinedOutput(); err != nil {
		t.Fatalf("bridge.js does not parse:\n%s", out)
	}
}
