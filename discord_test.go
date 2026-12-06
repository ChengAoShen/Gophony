//go:build !windows

package main

import (
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Against a stand-in for the Discord app's socket: Gophony says hello as
// its application, shows the song playing, and clears it on pause.
func TestDiscordPresence(t *testing.T) {
	dir, err := os.MkdirTemp("/tmp", "dc")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	t.Setenv("XDG_RUNTIME_DIR", dir)
	ln, err := net.Listen("unix", filepath.Join(dir, "discord-ipc-0"))
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	frames := make(chan map[string]any, 8)
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		for {
			op, body, err := readDiscord(c)
			if err != nil {
				return
			}
			var m map[string]any
			json.Unmarshal(body, &m)
			m["op"] = float64(op)
			frames <- m
			if op == discordHandshake {
				writeDiscord(c, discordFrame, []byte(`{"cmd":"DISPATCH","evt":"READY"}`))
			}
		}
	}()
	next := func() map[string]any {
		select {
		case m := <-frames:
			return m
		case <-time.After(3 * time.Second):
			t.Fatal("no frame")
			return nil
		}
	}

	d := &discordPresence{kick: make(chan struct{}, 1)}
	snap := Snapshot{TrackState: TrackState{VideoID: "abc", Title: "Neon Avenue", Artist: "The Night Gophers", Album: "Afterglow",
		Artwork: "https://lh3.googleusercontent.com/x=w544", Playing: true, Position: 30, Duration: 200}, At: time.Now()}
	d.sync(snap, true)
	hello := next()
	if hello["op"] != float64(discordHandshake) || hello["client_id"] != discordAppID {
		t.Fatalf("handshake: %v", hello)
	}
	set := next()
	act := set["args"].(map[string]any)["activity"].(map[string]any)
	if set["cmd"] != "SET_ACTIVITY" || act["details"] != "Neon Avenue" || act["state"] != "The Night Gophers" || act["type"] != float64(2) || act["status_display_type"] != float64(2) {
		t.Fatalf("activity: %v", set)
	}
	ts := act["timestamps"].(map[string]any)
	if end, start := ts["end"].(float64), ts["start"].(float64); end-start != 200000 {
		t.Fatalf("timestamps: %v", ts)
	}
	if act["assets"].(map[string]any)["large_image"] != snap.Artwork {
		t.Fatalf("cover: %v", act["assets"])
	}

	// The same song, a moment later: nothing to send.
	d.shownAt = time.Time{}
	d.sync(snap, true)
	select {
	case m := <-frames:
		t.Fatalf("sent again: %v", m)
	case <-time.After(200 * time.Millisecond):
	}

	// Paused: the activity goes.
	d.shownAt = time.Time{}
	snap.Playing = false
	d.sync(snap, true)
	clear := next()
	if a, ok := clear["args"].(map[string]any)["activity"]; !ok || a != nil {
		t.Fatalf("pause: %v", clear)
	}

	// Within Discord's limit, an update waits its turn.
	snap.Playing = true
	if wait := d.sync(snap, true); wait <= 0 {
		t.Fatal("an update right after another went out")
	}
}
