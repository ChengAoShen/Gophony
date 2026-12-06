package main

import (
	"context"
	"gophony/internal/config"
	"gophony/internal/ytm"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
)

// A song's right-click menu has the queue, playlist and link actions;
// Remove only in a playlist of the user's.
func TestSongMenu(t *testing.T) {
	settings = config.New(englishSettings())
	p := testPlayer()
	player = p
	a := newNativeApp(p, &ytm.API{})
	a.loggedIn = true
	a.libLoaded = true
	a.lib.mineLoaded = true
	a.lib.mine = []ytm.PlaylistOption{{Title: "Chill", ID: "PL1"}}
	song := ytm.Item{Title: "Row Song", Subtitle: "Artist", VideoID: "abc", SetVideoID: "S1", AlbumID: "MPREx", Columns: []string{"Artist"}}
	a.pages["browse:VLPLmine:"] = &pageLoad{page: &ytm.Page{
		Header:   &ytm.Header{Title: "Mine", PlaylistID: "PLmine", Editable: true},
		Sections: []ytm.Section{{Kind: ytm.SectionList, Items: []ytm.Item{song}}},
	}}
	a.router.Push("/browse/VLPLmine")
	tt := ui.NewTester(a.view, 1100, 700)
	tt.Frame()
	if err := tt.RightClick("Row Song"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	menu := tt.Menu()
	for _, want := range []string{"Play next", "Add to queue", "Add to playlist", "Remove from this playlist", "Go to album", "Copy link"} {
		if !slices.Contains(menu, want) {
			t.Fatalf("menu lacks %q: %q", want, menu)
		}
	}
	if slices.Contains(menu, "Go to artist") {
		t.Fatalf("no artist, but the menu offers it: %q", menu)
	}
	if err := tt.ChooseMenuItem("Play next"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.lib.notice != "Will play next" {
		t.Fatalf("notice = %q", a.lib.notice)
	}
}

func TestMoveOrder(t *testing.T) {
	items := []ytm.Item{{SetVideoID: "a"}, {SetVideoID: "b"}, {SetVideoID: "c"}, {SetVideoID: "d"}}
	order := func(xs []ytm.Item) string {
		s := ""
		for _, x := range xs {
			s += x.SetVideoID
		}
		return s
	}
	for _, tc := range []struct {
		from, to    int
		after, more bool
		want, succ  string
	}{
		{0, 2, true, false, "bcad", "d"},  // a down, after c
		{3, 1, false, false, "adbc", "b"}, // d up, before b
		{0, 3, true, false, "bcda", ""},   // a to the end
		{0, 3, true, true, "bcad", "d"},   // more to load: before the last loaded
		{2, 0, false, false, "cabd", "a"}, // c to the top
	} {
		got, succ := moveOrder(items, tc.from, tc.to, tc.after, tc.more)
		if order(got) != tc.want || succ != tc.succ {
			t.Errorf("move %d→%d after=%v more=%v: %s before %q, want %s before %q", tc.from, tc.to, tc.after, tc.more, order(got), succ, tc.want, tc.succ)
		}
	}
}

// In a playlist of the user's, a song dragged onto another moves there,
// and the page shows the new order at once.
func TestDragToReorder(t *testing.T) {
	settings = config.New(englishSettings())
	p := testPlayer()
	player = p
	a := newNativeApp(p, &ytm.API{})
	a.loggedIn, a.libLoaded = true, true
	var items []ytm.Item
	for _, n := range []string{"One", "Two", "Three", "Four"} {
		items = append(items, ytm.Item{Title: "Song " + n, VideoID: "v" + n, SetVideoID: "s" + n, Columns: []string{"Artist"}})
	}
	a.pages["browse:VLPLmine:"] = &pageLoad{page: &ytm.Page{
		Header:   &ytm.Header{Title: "Mine", PlaylistID: "PLmine", Editable: true},
		Sections: []ytm.Section{{Kind: ytm.SectionList, Items: items}},
	}}
	a.router.Push("/browse/VLPLmine")
	tt := ui.NewTester(a.view, 1100, 900)
	tt.Frame()
	r1, ok := tt.Find("Song One")
	r3, ok3 := tt.Find("Song Three")
	if !ok || !ok3 {
		t.Fatalf("songs missing: %q", tt.Texts())
	}
	x1, y1, y3 := r1.X+r1.W/2, r1.Y+r1.H/2, r3.Y+r3.H/2
	tt.Press(x1, y1)
	for k := 1; k <= 10; k++ {
		tt.Move(x1, y1+(y3-y1)*float32(k)/10)
		tt.Frame()
	}
	tt.Release(x1, y3)
	tt.Frame()
	tt.Frame()
	got := ""
	for _, it := range a.pages["browse:VLPLmine:"].page.Sections[0].Items {
		got += it.SetVideoID + " "
	}
	if got != "sTwo sThree sOne sFour " {
		t.Fatalf("order after the drag: %s", got)
	}
}

// Signed in, the drawer opens the albums saved to the library.
func TestAlbumsPage(t *testing.T) {
	settings = config.New(englishSettings())
	p := testPlayer()
	player = p
	a := newNativeApp(p, &ytm.API{})
	a.loggedIn, a.libLoaded = true, true
	a.pages["albums"] = &pageLoad{page: &ytm.Page{Sections: []ytm.Section{{Kind: ytm.SectionGrid, Items: []ytm.Item{{Title: "Afterglow", BrowseID: "MPREx", Subtitle: "Album"}}}}}}
	tt := ui.NewTester(a.view, 1100, 700)
	tt.Frame()
	if err := tt.Click("Albums"); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		tt.Frame()
	}
	if a.router.Location() != "/albums" || !tt.HasText("Afterglow") {
		t.Fatalf("at %s, texts %q", a.router.Location(), tt.Texts())
	}
}

// The drawer names an artist's "Top songs" by its artist, and leaves the
// user's own playlists as they are.
func TestLibraryLabel(t *testing.T) {
	a := newNativeApp(testPlayer(), &ytm.API{})
	a.library = []ytm.Item{
		{Title: "Top songs", BrowseID: "VLOLAK5uy_a", Author: "Rick Astley"},
		{Title: "Road trip", BrowseID: "VLPLmine", Author: "Gopher"},
		{Title: "Mix", BrowseID: "VLPL1", Author: "Alice"},
		{Title: "Mix", BrowseID: "VLPL2", Author: "Bob"},
	}
	for i, want := range []string{"Top songs · Rick Astley", "Road trip", "Mix · Alice", "Mix · Bob"} {
		if got := a.libraryLabel(a.library[i]); got != want {
			t.Errorf("%d: %q, want %q", i, got, want)
		}
	}
}

// The song menu saves a song to the library, then offers to take it out.
func TestSaveSongToLibrary(t *testing.T) {
	settings = config.New(englishSettings())
	p := testPlayer()
	player = p
	a := newNativeApp(p, &ytm.API{})
	a.loggedIn, a.libLoaded, a.lib.mineLoaded = true, true, true
	a.pages["songs"] = &pageLoad{page: &ytm.Page{Sections: []ytm.Section{{Kind: ytm.SectionList, Items: []ytm.Item{
		{Title: "Row Song", VideoID: "abc", LibAdd: "T1", LibRemove: "T2", Columns: []string{"Artist"}}}}}}}
	a.router.Push("/songs")
	tt := ui.NewTester(a.view, 1100, 700)
	tt.Frame()
	if err := tt.RightClick("Row Song"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem("Save to library"); err != nil {
		t.Fatalf("%v: %q", err, tt.Menu())
	}
	tt.Frame()
	if err := tt.RightClick("Row Song"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !slices.Contains(tt.Menu(), "Remove from library") {
		t.Fatalf("after saving: %q", tt.Menu())
	}
}

// A library page is fetched again each time the user goes to it, and shows
// what it had until the new one comes: an artist followed since is there.
func TestLibraryPageRefreshesOnVisit(t *testing.T) {
	settings = config.New(englishSettings())
	p := testPlayer()
	player = p
	a := newNativeApp(p, &ytm.API{})
	a.loggedIn, a.libLoaded = true, true
	artists := []ytm.Item{{Title: "Rick Astley", BrowseID: "UCa", Round: true}}
	fetches := 0
	page := func() *ytm.Page {
		return &ytm.Page{Sections: []ytm.Section{{Kind: ytm.SectionGrid, Items: append([]ytm.Item(nil), artists...)}}}
	}
	a.testUpdates = make(chan func(), 4)
	var tt *ui.Tester
	settle := func() bool {
		select {
		case fn := <-a.testUpdates:
			fn()
		default:
		}
		tt.Frame()
		return true
	}
	a.pages["artists"] = &pageLoad{page: page(), fetch: func(context.Context) (*ytm.Page, error) {
		fetches++
		return page(), nil
	}}
	tt = ui.NewTester(a.view, 1100, 700)
	tt.Frame()
	if err := tt.Click("Artists"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { settle(); return fetches == 1 && !a.pages["artists"].fresh })
	if !tt.HasText("Rick Astley") {
		t.Fatalf("texts %q", tt.Texts())
	}

	// Followed meanwhile; back to Home and to Artists again.
	artists = append(artists, ytm.Item{Title: "Kate Bush", BrowseID: "UCb", Round: true})
	if err := tt.Click("Home"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Artists"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { settle(); return fetches == 2 && !a.pages["artists"].fresh })
	for range 3 {
		tt.Frame()
	}
	if !tt.HasText("Kate Bush") || !tt.HasText("Rick Astley") {
		t.Fatalf("after the visit, texts %q", tt.Texts())
	}
}
