package main

import (
	"gophony/internal/config"
	"gophony/internal/lastfm"
	"gophony/internal/ytm"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/egoist/mygo/ui"
)

// Without an API account of the build's own, Settings asks for the user's,
// saves it on Connect and says when Last.fm refuses it.
func TestLastfmOwnKeySettings(t *testing.T) {
	if lastfm.BuiltIn() {
		t.Skip("this build has its own API account")
	}
	settings = config.New(englishSettings())
	var gotKey string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		gotKey = r.Form.Get("api_key")
		w.Write([]byte(`{"error":10,"message":"Invalid API key"}`))
	}))
	defer srv.Close()
	old := scrobbler
	scrobbler = newScrobbler(func(h lastfm.Hooks) *lastfm.Scrobbler { return lastfm.NewAt(srv.URL, h) })
	defer func() { scrobbler = old }()

	p := testPlayer()
	player = p
	a := newNativeApp(p, &ytm.API{})
	a.router.Push("/settings")
	tt := ui.NewTester(a.view, 1100, 2400)
	tt.Frame()
	if !tt.HasText("Get an API key") {
		t.Fatalf("no API key fields: %q", tt.Texts())
	}
	if err := tt.Click("API key"); err != nil {
		t.Fatal(err)
	}
	tt.Type("  mykey ")
	if err := tt.Click("Shared secret"); err != nil {
		t.Fatal(err)
	}
	tt.Type("mysecret")
	tt.Frame()
	if err := tt.Click("Connect"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return scrobbler.Err() != "" })
	tt.Frame()
	if s := settings.Get(); s.LastfmKey != "mykey" || s.LastfmSecret != "mysecret" {
		t.Fatalf("saved %q / %q", s.LastfmKey, s.LastfmSecret)
	}
	if gotKey != "mykey" || !tt.HasText("Last.fm didn't accept this API key") {
		t.Fatalf("key sent %q, texts %q", gotKey, tt.Texts())
	}
}
