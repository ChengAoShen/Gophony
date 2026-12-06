package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func nowPlayingApp(t *testing.T) (*nativeApp, *ui.Tester) {
	t.Helper()
	settings = &settingsStore{s: defaultSettings()}
	settings.s.Language = "en"
	p := testPlayer()
	player = p
	a := newNativeApp(p, &API{})
	a.testUpdates = make(chan func(), 8)
	a.setNowPlaying(true)
	tt := ui.NewTester(a.view, 1200, 760)
	for range 30 {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
	return a, tt
}

// The lyrics' menu lists their versions; one picked replaces the lyrics
// shown, and Automatic brings back the one chosen for the user.
func TestLyricsVersionPicker(t *testing.T) {
	settings = &settingsStore{s: defaultSettings()}
	settings.s.Language = "en"
	p := testPlayer()
	auto := &Lyrics{Lines: sampleLyrics, Synced: true, Source: "LRCLIB"}
	pinyin := &Lyrics{Lines: []LyricLine{{At: 0, Text: "jie dao shang de ni hong"}}, Synced: true, Source: "LRCLIB"}
	ytm := &Lyrics{Lines: []LyricLine{{Text: "Neon lights along the avenue"}}, Source: "Musixmatch"}
	key := p.Snapshot().MetaKey()

	player = p
	a := newNativeApp(p, &API{})
	a.lyrics[key] = &lyricsLoad{lyrics: auto, auto: auto, track: p.Snapshot().TrackState, versions: []LyricsVersion{
		{Lyrics: auto, Preview: "Streetlights hum a song in blue"},
		{Lyrics: pinyin, Preview: "jie dao shang de ni hong", Romanized: true},
		{Lyrics: ytm, Preview: "Neon lights along the avenue"},
	}}
	a.setNowPlaying(true)
	tt := ui.NewTester(a.view, 1200, 760)
	for range 30 {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
	if err := tt.Click("Lyrics version"); err != nil {
		t.Fatalf("%v; texts %q", err, tt.Texts())
	}
	tt.Frame()
	menu := tt.Menu()
	want := []string{"Automatic", "Version 1", "Version 2 · Romanized", "YouTube Music"}
	for _, w := range want {
		found := false
		for _, m := range menu {
			if m == w {
				found = true
			}
		}
		if !found {
			t.Fatalf("menu %q lacks %q", menu, w)
		}
	}
	if err := tt.ChooseMenuItem("YouTube Music"); err != nil {
		t.Fatal(err)
	}
	for range 5 {
		tt.Frame()
	}
	if l := a.lyrics[key]; l.lyrics != ytm || l.chosen != 3 || !tt.HasText("Neon lights along the avenue") {
		t.Fatalf("chosen %d; texts %q", l.chosen, tt.Texts())
	}
	tt.Click("Lyrics version")
	tt.Frame()
	if err := tt.ChooseMenuItem("Automatic"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if l := a.lyrics[key]; l.lyrics != auto || l.chosen != 0 {
		t.Fatalf("back to auto: chosen %d", l.chosen)
	}
}

// The Comments button beside the lyrics' menu opens the song's comments in
// a column beside the lyrics, which stay; a comment's replies open under
// it, and Close puts the column away.
func TestNowPlayingComments(t *testing.T) {
	a, tt := nowPlayingApp(t)
	a.comments = &commentsState{video: "abc", count: "1,234 Comments", replies: map[string]*repliesState{}, items: []Comment{
		{ID: "c1", Author: "@gopher", Text: "The bridge at 2:10 is everything", Published: "2 days ago", Likes: "1.2K", Replies: "2", RepliesToken: "R1"},
		{ID: "c2", Author: "@nightgophers", Text: "Thank you all for listening", Published: "1 week ago", Creator: true, Hearted: true},
	}}
	if err := tt.Click("Comments"); err != nil {
		t.Fatalf("%v; texts %q", err, tt.Texts())
	}
	for range 30 {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
	if !a.npComments {
		t.Fatal("comments not open")
	}
	for _, s := range []string{"1,234 Comments", "@gopher", "The bridge at 2:10 is everything", "1.2K", "2 replies", "Thank you all for listening"} {
		if !tt.HasText(s) {
			t.Fatalf("no %q; texts %q", s, tt.Texts())
		}
	}
	// No player page in tests: the replies fail to load, and say nothing
	// is open yet but the spinner, then the button to hide them.
	if err := tt.Click("2 replies"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Hide replies") {
		t.Fatalf("texts %q", tt.Texts())
	}
	if err := tt.Click("Close"); err != nil {
		t.Fatal(err)
	}
	if a.npComments || !a.nowPlaying {
		t.Fatal("comments still open, or Now Playing closed")
	}
}
