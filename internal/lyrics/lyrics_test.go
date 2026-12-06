package lyrics

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestParseLRC(t *testing.T) {
	lines := ParseLRC("[ar:Someone]\n[00:12.50]First line\n[00:15.00][01:15.00]A chorus\n[00:20.00]\n[00:24.1]Another line")
	want := []Line{{12.5, "First line"}, {15, "A chorus"}, {20, ""}, {24.1, "Another line"}, {75, "A chorus"}}
	if len(lines) != len(want) {
		t.Fatalf("got %d lines: %v", len(lines), lines)
	}
	for i := range want {
		if lines[i] != want[i] {
			t.Errorf("line %d = %v, want %v", i, lines[i], want[i])
		}
	}
	l := &Lyrics{Lines: lines, Synced: true}
	if got := l.LineAt(10); got != -1 {
		t.Errorf("lineAt(10) = %d", got)
	}
	if got := l.LineAt(16); got != 1 {
		t.Errorf("lineAt(16) = %d", got)
	}
}

// For a song in Chinese, romanized lyrics are passed over while ones in
// its own script are there; a song in English keeps its
func TestRomanizedLyrics(t *testing.T) {
	zh := anyCJK([]Track{{Title: "晴天", Artist: "周杰伦"}})
	pinyin := lrcRecord{SyncedLyrics: "[00:39.66] sui ji yi yi zhi huang dao xian zai"}
	hanzi := lrcRecord{SyncedLyrics: "[00:39.66] 隨記憶一直晃到現在"}
	if !pinyin.romanized(zh) || hanzi.romanized(zh) {
		t.Fatal("Chinese song")
	}
	en := anyCJK([]Track{{Title: "Never Gonna Give You Up", Artist: "Rick Astley"}})
	if (lrcRecord{SyncedLyrics: "[00:18.00] We're no strangers to love"}).romanized(en) {
		t.Fatal("English song")
	}
	// A Chinese artist's song with a Latin title, by a Chinese name.
	if !(lrcRecord{PlainLyrics: "wo ai ni"}).romanized(anyCJK([]Track{{Title: "Love", Artist: "林俊杰"}})) {
		t.Fatal("Latin title, Chinese artist")
	}
	// Shown by its English names, known by its Chinese ones.
	if !(lrcRecord{PlainLyrics: "qing hua"}).romanized(anyCJK([]Track{{Title: "青花", Artist: "周传雄"}, {Title: "Qing Hua", Artist: "Steve Chou"}})) {
		t.Fatal("Latin names, Chinese ones too")
	}
}

// LRCLIB's match for a track may have plain lyrics only while another of
// its versions is synced: the synced one is taken.
func TestLyricsPreferSynced(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/get":
			w.Write([]byte(`{"trackName":"晴天","artistName":"周杰伦","duration":269,"plainLyrics":"故事的小黄花"}`))
		case "/search":
			if r.URL.Query().Get("q") != "" {
				w.Write([]byte(`[]`))
				return
			}
			w.Write([]byte(`[
				{"trackName":"晴天","artistName":"周杰伦","duration":269,"plainLyrics":"故事的小黄花"},
				{"trackName":"晴天","artistName":"周杰伦","duration":269,"syncedLyrics":"[00:29.00] gu shi de xiao huang hua"},
				{"trackName":"晴天","artistName":"周杰伦","duration":300,"syncedLyrics":"[00:29.00] 另一首"},
				{"trackName":"晴天","artistName":"周杰伦","duration":270,"syncedLyrics":"[00:29.00] 故事的小黄花"}
			]`))
		}
	}))
	defer srv.Close()
	old := lrclibBase
	lrclibBase = srv.URL
	defer func() { lrclibBase = old }()

	s := Track{Title: "晴天", Artist: "周杰伦", Duration: 269}
	l, err := lrclib(context.Background(), s, true, true)
	if err != nil || !l.Synced || l.Lines[0].Text != "故事的小黄花" {
		t.Fatalf("lyrics = %+v, %v; want the synced ones in Chinese", l, err)
	}
}
