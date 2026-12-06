package main

import (
	"context"
	"encoding/json"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
)

func mustJSON(t *testing.T, s string) obj {
	t.Helper()
	var j obj
	if err := json.Unmarshal([]byte(s), &j); err != nil {
		t.Fatal(err)
	}
	return j
}

// A song row knows its entry in the playlist, its album and its artist.
func TestParseSongRowLinks(t *testing.T) {
	row := mustJSON(t, `{"musicResponsiveListItemRenderer":{
		"flexColumns":[
			{"musicResponsiveListItemFlexColumnRenderer":{"text":{"runs":[{"text":"Song","navigationEndpoint":{"watchEndpoint":{"videoId":"v1"}}}]}}},
			{"musicResponsiveListItemFlexColumnRenderer":{"text":{"runs":[{"text":"Artist","navigationEndpoint":{"browseEndpoint":{"browseId":"UCart","browseEndpointContextSupportedConfigs":{"browseEndpointContextMusicConfig":{"pageType":"MUSIC_PAGE_TYPE_ARTIST"}}}}}]}}}
		],
		"playlistItemData":{"videoId":"v1","playlistSetVideoId":"SET1"},
		"menu":{"menuRenderer":{"items":[
			{"menuNavigationItemRenderer":{"text":{"runs":[{"text":"Go to album"}]},"navigationEndpoint":{"browseEndpoint":{"browseId":"MPREalb","browseEndpointContextSupportedConfigs":{"browseEndpointContextMusicConfig":{"pageType":"MUSIC_PAGE_TYPE_ALBUM"}}}}}}
		]}}}}`)
	it, ok := parseItem(row)
	if !ok {
		t.Fatal("row not parsed")
	}
	if it.SetVideoID != "SET1" || it.AlbumID != "MPREalb" || it.ArtistID != "UCart" {
		t.Fatalf("got set=%q album=%q artist=%q", it.SetVideoID, it.AlbumID, it.ArtistID)
	}
}

// A playlist of the user's is editable and not savable; someone else's,
// signed in, can be saved, and says whether it is.
func TestParseLibraryState(t *testing.T) {
	mine := parseHeader(mustJSON(t, `{"header":{"musicEditablePlaylistDetailHeaderRenderer":{"playlistId":"PLmine","header":{"musicResponsiveHeaderRenderer":{
		"title":{"runs":[{"text":"Mine"}]},"buttons":[]}}}}}`))
	if !mine.Editable || mine.CanSave || mine.PlaylistID != "PLmine" {
		t.Fatalf("own playlist: %+v", mine)
	}
	saved := parseHeader(mustJSON(t, `{"header":{"musicResponsiveHeaderRenderer":{"title":{"runs":[{"text":"Album"}]},"buttons":[
		{"toggleButtonRenderer":{"isToggled":true,"defaultServiceEndpoint":{"likeEndpoint":{"status":"LIKE","target":{"playlistId":"OLAK5uy_x"}}}}}]}}}`))
	if saved.Editable || !saved.CanSave || !saved.Saved || saved.PlaylistID != "OLAK5uy_x" {
		t.Fatalf("saved album: %+v", saved)
	}
	signedOut := parseHeader(mustJSON(t, `{"header":{"musicResponsiveHeaderRenderer":{"title":{"runs":[{"text":"Album"}]},"buttons":[
		{"toggleButtonRenderer":{"defaultNavigationEndpoint":{"modalEndpoint":{}}}},
		{"musicPlayButtonRenderer":{"playNavigationEndpoint":{"watchPlaylistEndpoint":{"playlistId":"OLAK5uy_y"}}}}]}}}`))
	if signedOut.CanSave || signedOut.PlaylistID != "OLAK5uy_y" {
		t.Fatalf("signed out: %+v", signedOut)
	}
}

func TestParseMyPlaylists(t *testing.T) {
	got := parseMyPlaylists(mustJSON(t, `{"contents":[{"addToPlaylistRenderer":{"playlists":[
		{"playlistAddToOptionRenderer":{"playlistId":"PL1","title":{"runs":[{"text":"Chill"}]},"containsSelectedVideos":"NONE"}},
		{"playlistAddToOptionRenderer":{"playlistId":"PL2","title":{"runs":[{"text":"Road"}]},"containsSelectedVideos":"ALL"}}]}}]}`))
	want := []PlaylistOption{{"Chill", "PL1", false}, {"Road", "PL2", true}}
	if !slices.Equal(got, want) {
		t.Fatalf("got %+v", got)
	}
}

// A song's right-click menu has the queue, playlist and link actions;
// Remove only in a playlist of the user's.
func TestSongMenu(t *testing.T) {
	settings = &settingsStore{s: defaultSettings()}
	settings.s.Language = "en"
	p := testPlayer()
	player = p
	a := newNativeApp(p, &API{})
	a.loggedIn = true
	a.libLoaded = true
	a.lib.mineLoaded = true
	a.lib.mine = []PlaylistOption{{Title: "Chill", ID: "PL1"}}
	song := Item{Title: "Row Song", Subtitle: "Artist", VideoID: "abc", SetVideoID: "S1", AlbumID: "MPREx", Columns: []string{"Artist"}}
	a.pages["browse:VLPLmine:"] = &pageLoad{page: &Page{
		Header:   &Header{Title: "Mine", PlaylistID: "PLmine", Editable: true},
		Sections: []Section{{Kind: SectionList, Items: []Item{song}}},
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
	items := []Item{{SetVideoID: "a"}, {SetVideoID: "b"}, {SetVideoID: "c"}, {SetVideoID: "d"}}
	order := func(xs []Item) string {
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
	settings = &settingsStore{s: defaultSettings()}
	settings.s.Language = "en"
	p := testPlayer()
	player = p
	a := newNativeApp(p, &API{})
	a.loggedIn, a.libLoaded = true, true
	var items []Item
	for _, n := range []string{"One", "Two", "Three", "Four"} {
		items = append(items, Item{Title: "Song " + n, VideoID: "v" + n, SetVideoID: "s" + n, Columns: []string{"Artist"}})
	}
	a.pages["browse:VLPLmine:"] = &pageLoad{page: &Page{
		Header:   &Header{Title: "Mine", PlaylistID: "PLmine", Editable: true},
		Sections: []Section{{Kind: SectionList, Items: items}},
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
	settings = &settingsStore{s: defaultSettings()}
	settings.s.Language = "en"
	p := testPlayer()
	player = p
	a := newNativeApp(p, &API{})
	a.loggedIn, a.libLoaded = true, true
	a.pages["albums"] = &pageLoad{page: &Page{Sections: []Section{{Kind: SectionGrid, Items: []Item{{Title: "Afterglow", BrowseID: "MPREx", Subtitle: "Album"}}}}}}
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

// An artist's page says whom to follow and whether the user does.
func TestParseFollow(t *testing.T) {
	h := parseHeader(mustJSON(t, `{"header":{"musicImmersiveHeaderRenderer":{"title":{"runs":[{"text":"Artist"}]},
		"subscriptionButton":{"subscribeButtonRenderer":{"channelId":"UCx","subscribed":true}}}}}`))
	if h.ChannelID != "UCx" || !h.Followed {
		t.Fatalf("%+v", h)
	}
}

// A song's menu, signed in, carries the tokens that save it to the
// library and take it out, the right way round for where it is.
func TestParseLibraryTokens(t *testing.T) {
	row := func(icon string) string {
		return `{"musicResponsiveListItemRenderer":{"flexColumns":[{"musicResponsiveListItemFlexColumnRenderer":{"text":{"runs":[{"text":"Song"}]}}}],
		"playlistItemData":{"videoId":"v"},"menu":{"menuRenderer":{"items":[{"toggleMenuServiceItemRenderer":{"defaultIcon":{"iconType":"` + icon + `"},
		"defaultServiceEndpoint":{"feedbackEndpoint":{"feedbackToken":"T1"}},"toggledServiceEndpoint":{"feedbackEndpoint":{"feedbackToken":"T2"}}}}]}}}}`
	}
	out, _ := parseItem(mustJSON(t, row("LIBRARY_ADD")))
	if out.InLibrary || out.LibAdd != "T1" || out.LibRemove != "T2" {
		t.Fatalf("not in library: %+v", out)
	}
	in, _ := parseItem(mustJSON(t, row("LIBRARY_SAVED")))
	if !in.InLibrary || in.LibAdd != "T2" || in.LibRemove != "T1" {
		t.Fatalf("in library: %+v", in)
	}
}

// The drawer names an artist's "Top songs" by its artist, and leaves the
// user's own playlists as they are.
func TestLibraryLabel(t *testing.T) {
	a := newNativeApp(testPlayer(), &API{})
	a.library = []Item{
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
	settings = &settingsStore{s: defaultSettings()}
	settings.s.Language = "en"
	p := testPlayer()
	player = p
	a := newNativeApp(p, &API{})
	a.loggedIn, a.libLoaded, a.lib.mineLoaded = true, true, true
	a.pages["songs"] = &pageLoad{page: &Page{Sections: []Section{{Kind: SectionList, Items: []Item{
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
	settings = &settingsStore{s: defaultSettings()}
	settings.s.Language = "en"
	p := testPlayer()
	player = p
	a := newNativeApp(p, &API{})
	a.loggedIn, a.libLoaded = true, true
	artists := []Item{{Title: "Rick Astley", BrowseID: "UCa", Round: true}}
	fetches := 0
	page := func() *Page {
		return &Page{Sections: []Section{{Kind: SectionGrid, Items: append([]Item(nil), artists...)}}}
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
	a.pages["artists"] = &pageLoad{page: page(), fetch: func(context.Context) (*Page, error) {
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
	artists = append(artists, Item{Title: "Kate Bush", BrowseID: "UCb", Round: true})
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
