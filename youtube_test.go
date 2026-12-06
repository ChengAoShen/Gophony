package main

import (
	"testing"
)

func TestParseYouTubeURL(t *testing.T) {
	cases := []struct {
		in       string
		ok       bool
		video    string
		playlist string
		start    float64
	}{
		{"https://www.youtube.com/watch?v=dQw4w9WgXcQ", true, "dQw4w9WgXcQ", "", 0},
		{"https://music.youtube.com/watch?v=dQw4w9WgXcQ&list=RDAMVM123&t=1m30s", true, "dQw4w9WgXcQ", "RDAMVM123", 90},
		{"https://youtu.be/dQw4w9WgXcQ?t=42", true, "dQw4w9WgXcQ", "", 42},
		{"youtu.be/dQw4w9WgXcQ?t=1h2m3s", true, "dQw4w9WgXcQ", "", 3723},
		{"https://www.youtube.com/shorts/dQw4w9WgXcQ", true, "dQw4w9WgXcQ", "", 0},
		{"https://www.youtube.com/live/dQw4w9WgXcQ?start=15s", true, "dQw4w9WgXcQ", "", 15},
		{"https://www.youtube.com/playlist?list=PLabcdef12345", true, "", "PLabcdef12345", 0},
		{"https://music.youtube.com/playlist?list=OLAK5uy_abc", true, "", "OLAK5uy_abc", 0},
		{"never gonna give you up", false, "", "", 0},
		{"https://example.com/watch?v=dQw4w9WgXcQ", false, "", "", 0},
		{"https://www.youtube.com/watch?v=short", false, "", "", 0},
	}
	for _, tc := range cases {
		got, ok := parseYouTubeURL(tc.in)
		if ok != tc.ok {
			t.Errorf("parseYouTubeURL(%q) ok=%v, want %v (got=%+v)", tc.in, ok, tc.ok, got)
			continue
		}
		if !ok {
			continue
		}
		if got.VideoID != tc.video || got.PlaylistID != tc.playlist || got.StartSeconds != tc.start {
			t.Errorf("parseYouTubeURL(%q) = %+v, want video=%q list=%q start=%v", tc.in, got, tc.video, tc.playlist, tc.start)
		}
	}
}

func TestYouTubeHelpers(t *testing.T) {
	if got := youtubeWatchURL("dQw4w9WgXcQ", 0); got != "https://www.youtube.com/watch?v=dQw4w9WgXcQ" {
		t.Errorf("got %q", got)
	}
	if got := youtubeWatchURL("dQw4w9WgXcQ", 83.9); got != "https://www.youtube.com/watch?v=dQw4w9WgXcQ&t=83s" {
		t.Errorf("got %q", got)
	}
	if got := youtubeWatchURL("", 30); got != "" {
		t.Errorf("expected empty URL for empty videoID, got %q", got)
	}
	ep := youtubeTarget{VideoID: "dQw4w9WgXcQ", StartSeconds: 45}.watchEndpointJSON()
	if ep != `{"watchEndpoint":{"startTimeSeconds":45,"videoId":"dQw4w9WgXcQ"}}` {
		t.Errorf("unexpected endpoint JSON: %s", ep)
	}
	if bid := (youtubeTarget{PlaylistID: "PL123"}).browseID(); bid != "VLPL123" {
		t.Errorf("expected VLPL123, got %q", bid)
	}
	if bid := (youtubeTarget{PlaylistID: "OLAK5uy_test"}).browseID(); bid != "OLAK5uy_test" {
		t.Errorf("expected OLAK5uy_test, got %q", bid)
	}
}
