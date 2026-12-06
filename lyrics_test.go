package main

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestParseLRC(t *testing.T) {
	lines := parseLRC("[ar:Someone]\n[00:12.50]First line\n[00:15.00][01:15.00]A chorus\n[00:20.00]\n[00:24.1]Another line")
	want := []LyricLine{{12.5, "First line"}, {15, "A chorus"}, {20, ""}, {24.1, "Another line"}, {75, "A chorus"}}
	if len(lines) != len(want) {
		t.Fatalf("got %d lines: %v", len(lines), lines)
	}
	for i := range want {
		if lines[i] != want[i] {
			t.Errorf("line %d = %v, want %v", i, lines[i], want[i])
		}
	}
	l := &Lyrics{Lines: lines, Synced: true}
	if got := l.lineAt(10); got != -1 {
		t.Errorf("lineAt(10) = %d", got)
	}
	if got := l.lineAt(16); got != 1 {
		t.Errorf("lineAt(16) = %d", got)
	}
}

// Original lines, written for the tests and the screenshots.
var sampleLyrics = parseLRC(`[01:00.00]Streetlights hum a song in blue
[01:04.00]Every window waiting up for you
[01:08.00]We drive until the city sleeps
[01:11.00]Turning corners into memories
[01:15.00]Hold the night a little longer
[01:19.00]Let the radio grow stronger
[01:23.00]Neon rivers on the avenue
[01:27.00]Carry every word I meant to say to you
[01:31.00]And when the morning finds us here
[01:35.00]The quiet will be loud and clear
[01:39.00]So hold the night a little longer
[01:43.00]Just a little longer`)

// TestNowPlayingSnapshot draws the now playing view with synced lyrics:
// GOPHONY_SNAPSHOT=<dir> go test -run NowPlaying
func TestNowPlayingSnapshot(t *testing.T) {
	out := os.Getenv("GOPHONY_SNAPSHOT")
	if out == "" {
		t.Skip("set GOPHONY_SNAPSHOT")
	}
	settings = &settingsStore{s: defaultSettings()}
	p := testPlayer()
	player = p
	a := newNativeApp(p, &API{})
	a.nowPlaying = true
	a.lyrics[p.Snapshot().MetaKey()] = &lyricsLoad{lyrics: &Lyrics{Lines: sampleLyrics, Synced: true, Source: "LRCLIB"}}
	p.snap.Position, p.snap.At = 72, time.Now()
	tt := ui.NewTester(a.view, 1240, 800)
	tt.SetTitleBar(ui.TitleBar{Bottom: 38, Left: 78})
	for range 20 {
		tt.Frame()
		tt.Advance(100 * time.Millisecond)
	}
	tt.Frame()
	f, err := os.Create(filepath.Join(out, "now-playing.png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, frameScreenshot(tt.Image(), 18, 36, true, true)); err != nil {
		t.Fatal(err)
	}
}

// The trackpad scrolls the lyrics; a moment after it stops, they go back
// to the line being sung.
func TestLyricsScrollAndResume(t *testing.T) {
	settings = &settingsStore{s: defaultSettings()}
	p := testPlayer()
	player = p
	a := newNativeApp(p, &API{})
	a.nowPlaying = true
	a.lyrics[p.Snapshot().MetaKey()] = &lyricsLoad{lyrics: &Lyrics{Lines: sampleLyrics, Synced: true}}
	p.snap.Position, p.snap.At, p.snap.Playing = 72, time.Now(), false
	tt := ui.NewTester(a.view, 1240, 800)
	for range 12 {
		tt.Frame()
		tt.Advance(100 * time.Millisecond)
	}
	base := a.npLyrics.base
	if base == 0 || a.npLyrics.scroll.Y != base {
		t.Fatalf("lyrics rest at %v, want base %v", a.npLyrics.scroll.Y, base)
	}
	tt.Wheel(800, 400, 0, 240)
	tt.Frame()
	tt.Advance(50 * time.Millisecond)
	tt.Frame()
	if d := a.npLyrics.scroll.Y - base; d < 50 {
		t.Fatalf("the wheel moved the lyrics by %v", d)
	}
	for range 50 {
		tt.Advance(100 * time.Millisecond)
		tt.Frame()
	}
	if d := a.npLyrics.scroll.Y - base; d > 1 || d < -1 {
		t.Fatalf("the lyrics did not go back after the user stopped: %v from base", d)
	}
}
