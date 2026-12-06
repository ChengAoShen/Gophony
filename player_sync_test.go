package main

import (
	"gophony/internal/ytm"
	"testing"
	"time"
)

func TestPlayerSync(t *testing.T) {
	p := newPlayer()
	var changes []Change
	p.OnChange(func(c Change) { changes = append(changes, c) })

	base := TrackState{VideoID: "v1", Title: "", Playing: true, Position: 10, Duration: 200, Volume: 80}
	p.report(base)
	// The title arriving after the video is not a second new track.
	withTitle := base
	withTitle.Title = "Song 1"
	changes = nil
	p.report(withTitle)
	if len(changes) != 1 || changes[0].NewTrack {
		t.Fatalf("title fill-in counted as a new track: %+v", changes)
	}

	// Buffering stops the position without turning playing off.
	buf := withTitle
	buf.Buffering = true
	p.report(buf)
	s := p.Snapshot()
	if !s.Playing {
		t.Fatal("buffering should keep Playing")
	}
	if n := s.Now(); n != s.Position {
		t.Fatalf("position moved while buffering: %v vs %v", n, s.Position)
	}

	// A stale report of the old position after a seek is not believed.
	p.report(withTitle)
	p.Seek(120)
	stale := withTitle
	stale.Position = 11
	changes = nil
	p.report(stale)
	if got := p.Snapshot().Now(); got < 119 || got > 122 {
		t.Fatalf("stale report pulled the handle back to %v", got)
	}
	for _, c := range changes {
		if c.Jumped {
			t.Fatal("stale report counted as a jump")
		}
	}
	// The page catching up is believed, and so is a real jump elsewhere.
	caught := withTitle
	caught.Position = 120.2
	p.report(caught)
	elsewhere := withTitle
	elsewhere.Position = 30
	changes = nil
	p.report(elsewhere)
	if got := p.Snapshot().Position; got != 30 || len(changes) != 1 || !changes[0].Jumped {
		t.Fatalf("real jump ignored: pos %v, changes %+v", got, changes)
	}

	// A new track keeps the last cover's colors until its own arrive.
	p.mu.Lock()
	p.snap.ArtSeed, p.snap.HasSeed = [3]uint8{1, 2, 3}, true
	p.mu.Unlock()
	next := TrackState{VideoID: "v2", Title: "Song 2", Playing: true, Duration: 100}
	p.report(next)
	if s := p.Snapshot(); !s.HasSeed || s.ArtSeed != [3]uint8{1, 2, 3} {
		t.Fatalf("seed dropped on new track: %+v", s.ArtSeed)
	}

	// The page's own timestamp places the position.
	stamped := next
	stamped.Position = 5
	stamped.At = time.Now().Add(-500 * time.Millisecond).UnixMilli()
	p.report(stamped)
	if n := p.Snapshot().Now(); n < 5.4 || n > 5.7 {
		t.Fatalf("timestamp not used: now %v", n)
	}
}

func TestProgressTick(t *testing.T) {
	s := Snapshot{TrackState: TrackState{Playing: true, Position: 10.2, Duration: 240}, At: time.Now()}
	d := progressTick(s)
	if d < 400*time.Millisecond || d > 520*time.Millisecond {
		t.Fatalf("tick %v for a 4-minute song", d)
	}
	s.Duration = 20 // short: a pixel every 42ms, clamped to 50ms
	if d := progressTick(s); d != 50*time.Millisecond {
		t.Fatalf("tick %v for a short clip", d)
	}
}

func TestPageRowsCached(t *testing.T) {
	pl := &pageLoad{page: &ytm.Page{Sections: []ytm.Section{{Kind: ytm.SectionList, Items: make([]ytm.Item, 5000)}}}}
	r1 := pl.pageRows(true)
	r2 := pl.pageRows(true)
	if len(r1) != 5001 || &r1[0] != &r2[0] {
		t.Fatalf("rows rebuilt or wrong: %d", len(r1))
	}
	pl.page.Sections[0].Items = append(pl.page.Sections[0].Items, ytm.Item{})
	if r3 := pl.pageRows(true); len(r3) != 5002 {
		t.Fatalf("rows not rebuilt after more items: %d", len(r3))
	}
}
