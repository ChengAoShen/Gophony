package main

import (
	"gophony/internal/ytm"
	"time"

	"github.com/egoist/mygo/ui"
)

// Shelves: rows of cards that scroll sideways.

// fadedShelf is a shelf that scrolls sideways, its right edge fading into
// the pane. The fade is a gradient drawn over the edge, not a mask: a
// mask renders the whole shelf offscreen on every frame, for each shelf
// in view, and made scrolling a page of shelves stutter.
//
// The shelf scrolls itself rather than being a scroll container: a
// touchpad's swipe down the page is never quite straight, and a container
// that scrolls sideways takes every event with any sideways part, so the
// page stopped and the shelf slid instead. Here each swipe picks its axis
// as it starts, as browsers do: mostly sideways, the shelf takes it;
// mostly down, it goes on to the page.
func fadedShelf(c *ui.Context, s *scheme, key string, body func()) {
	sh := shelfScrollOf(key)
	view := ui.Row(c.Key(key)).FillWidth().Clip()
	view.HandleInput(func(ev ui.InputEvent) bool { return sh.scroll(ev) })
	view.Children(func() {
		content := ui.Box(c).Shrink(0).Translate(-sh.x, 0).Children(body)
		sh.max = max(0, content.LayoutBounds().W-view.LayoutBounds().W)
		sh.x = min(sh.x, sh.max)
		pane := s.paneColor()
		ui.Box(c).Absolute().Top(0).Bottom(0).Right(0).Width(56).IgnoreInput(true).Gradient(pane.Alpha(0), pane, 90)
	})
}

// shelfScroll is where a shelf is scrolled to, and the axis of the swipe
// going on over it.
type shelfScroll struct {
	x, max float32
	axis   int8 // 0 not yet known, 1 sideways, 2 down the page
	last   time.Time
}

// shelfGesture is the pause after which a scroll is a new swipe, whose
// axis is chosen again; momentum keeps the events of a fling closer.
const shelfGesture = 180 * time.Millisecond

var shelfScrolls = map[string]*shelfScroll{}

func shelfScrollOf(key string) *shelfScroll {
	sh := shelfScrolls[key]
	if sh == nil {
		sh = &shelfScroll{}
		shelfScrolls[key] = sh
	}
	return sh
}

// scroll takes a scroll over the shelf, and reports whether it did.
func (sh *shelfScroll) scroll(ev ui.InputEvent) bool {
	if ev.Kind != ui.InputScroll {
		return false
	}
	dx, dy := ev.DX, ev.DY
	if ev.Mods&ui.Shift != 0 && dx == 0 {
		dx, dy = dy, 0 // Shift turns a wheel sideways
	}
	if ev.Time.Sub(sh.last) > shelfGesture {
		sh.axis = 0
	}
	sh.last = ev.Time
	if sh.axis == 0 {
		switch ax, ay := abs32(dx), abs32(dy); {
		case ax > ay:
			sh.axis = 1
		case ay > 0:
			sh.axis = 2
		}
	}
	if sh.axis != 1 {
		return false
	}
	x := max(0, min(sh.x+dx, sh.max))
	if x == sh.x {
		return false // at its end: the swipe goes on, as to go back a page
	}
	sh.x = x
	return true
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// shelfKey tells shelves apart, for their scroll state: by title and first
// item, since shelves may share a title or have none.
func shelfKey(kind string, sec ytm.Section) string {
	k := kind + "\x00" + sec.Title
	if len(sec.Items) > 0 {
		it := sec.Items[0]
		k += "\x00" + it.BrowseID + it.VideoID + it.Title
	}
	return k
}
