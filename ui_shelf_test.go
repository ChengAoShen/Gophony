package main

import (
	"fmt"
	"gophony/internal/config"
	"gophony/internal/ytm"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// A swipe down the page over a shelf scrolls the page, even when it is not
// quite straight; a swipe sideways scrolls the shelf, which passes on what
// goes down meanwhile.
func TestShelfScrollAxis(t *testing.T) {
	settings = config.New(englishSettings())
	p := testPlayer()
	player = p
	a := newNativeApp(p, &ytm.API{})
	var secs []ytm.Section
	for n := 0; n < 6; n++ {
		var items []ytm.Item
		for i := 0; i < 20; i++ {
			items = append(items, ytm.Item{Title: fmt.Sprintf("Card %d-%d", n, i), BrowseID: fmt.Sprintf("MPRE%d_%d", n, i)})
		}
		secs = append(secs, ytm.Section{Title: fmt.Sprintf("Shelf %d", n), Kind: ytm.SectionCards, Items: items})
	}
	a.pages["home"] = &pageLoad{page: &ytm.Page{Sections: secs}}
	tt := ui.NewTester(a.view, 1100, 700)
	tt.Frame()

	r, ok := tt.Find("Card 0-1")
	if !ok {
		t.Fatalf("no shelf: %q", tt.Texts())
	}
	x, y := r.X+r.W/2, r.Y+r.H/2
	shelf := shelfScrolls[shelfKey("cards", secs[0])]
	swipe := func(dx, dy float32, n int) {
		for range n {
			tt.Scroll(x, y, dx, dy)
			tt.Advance(16 * time.Millisecond)
			tt.Frame()
		}
	}

	// Down, a little sideways: the page moves, the shelf doesn't.
	before, _ := tt.Find("Shelf 1")
	swipe(2, 12, 10)
	after, _ := tt.Find("Shelf 1")
	if shelf.x != 0 || after.Y >= before.Y {
		t.Fatalf("down: shelf at %v, page from %v to %v", shelf.x, before.Y, after.Y)
	}

	// A new swipe, sideways with a little down: the shelf moves.
	tt.Advance(time.Second)
	tt.Frame()
	r, _ = tt.Find("Card 0-1")
	x, y = r.X+r.W/2, r.Y+r.H/2
	swipe(15, 3, 10)
	if shelf.x < 100 {
		t.Fatalf("sideways: shelf at %v", shelf.x)
	}
	// The cards moved with it, and still take clicks where they are shown.
	tt.Advance(time.Second)
	tt.Frame()
	c3, ok := tt.Find("Card 0-3")
	if !ok || c3.W == 0 {
		t.Fatalf("card 3 not shown: %+v", c3)
	}
	if c0, _ := tt.Find("Card 0-0"); c0.W >= c3.W {
		t.Fatalf("card 0 not scrolled out of view: %+v", c0)
	}
	tt.ClickAt(c3.X+c3.W/2, c3.Y+c3.H/2)
	for range 3 {
		tt.Frame()
	}
	if loc := a.router.Location(); loc != "/browse/MPRE0_3" {
		t.Fatalf("clicked into %s", loc)
	}
}
