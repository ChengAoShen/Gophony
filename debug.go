package main

import (
	"encoding/json"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"strings"

	"github.com/egoist/mygo"
)

// debugMode is on with GOPHONY_DEBUG=1: the player page is muted, so tests
// never play sound, and GOPHONY_DEBUG_ADDR (127.0.0.1:7788 by default) takes
// JavaScript in a POST body, runs it in the player page and answers with
// the result as JSON; POST /app drives the native app (see below). For
// development only.
var debugMode = os.Getenv("GOPHONY_DEBUG") != ""

func startDebugServer(page func() *mygo.Page) {
	if !debugMode {
		return
	}
	addr := os.Getenv("GOPHONY_DEBUG_ADDR")
	if addr == "" {
		addr = "127.0.0.1:7788"
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		log.Println("debug:", err)
		return
	}
	log.Println("debug: eval server on", addr)
	go http.Serve(ln, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// POST /app with "video" or "song" puts the native app in Now
		// Playing with that stage, as a click would, to inspect the page
		// at the size it really has; with a route ("/liked"), it opens it.
		if r.URL.Path == "/app" {
			cmd, _ := io.ReadAll(io.LimitReader(r.Body, 64))
			mygo.RunOnMain(func() {
				if native == nil || native.win == nil {
					return
				}
				if path := string(cmd); strings.HasPrefix(path, "/") {
					// A route: the page, as a click in the drawer opens it.
					native.nowPlaying = false
					native.router.Push(path)
				} else {
					native.nowPlaying = true
					native.setVideoMode(path == "video")
				}
				native.win.Invalidate()
			})
			return
		}
		js, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		p := page()
		if p == nil {
			http.Error(w, "no page", http.StatusServiceUnavailable)
			return
		}
		v, err := p.EvalContext(r.Context(), string(js))
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v)
	}))
}
