package main

import (
	"gophony/internal/config"
	"gophony/internal/ytm"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestLastfmSign(t *testing.T) {
	// md5("api_keyKmethodauth.getSessiontokenTsecret"); format is left out.
	v := url.Values{"method": {"auth.getSession"}, "token": {"T"}, "api_key": {"K"}, "format": {"json"}}
	if got, want := lastfmSign(v, "secret"), "37d55b7ad890b24ee678f74fac66d197"; got != want {
		// Computed independently: printf 'api_keyKmethodauth.getSessiontokenTsecret' | md5
		t.Fatalf("sign = %s, want %s", got, want)
	}
}

func TestLastfmScrobbles(t *testing.T) {
	for _, c := range []struct {
		dur, played float64
		want        bool
	}{
		{30, 30, false},   // too short to count
		{200, 99, false},  // under half
		{200, 100, true},  // half
		{600, 239, false}, // long: four minutes is enough
		{600, 240, true},
	} {
		if got := lastfmScrobbles(c.dur, c.played); got != c.want {
			t.Errorf("scrobbles(%v, %v) = %v", c.dur, c.played, got)
		}
	}
}

// fakeLastfm records the methods called and their parameters.
type fakeLastfm struct {
	mu    sync.Mutex
	calls []url.Values
}

func (f *fakeLastfm) methods() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var m []string
	for _, c := range f.calls {
		m = append(m, c.Get("method"))
	}
	return m
}

func newFakeLastfm(t *testing.T) (*fakeLastfm, *lastfmScrobbler) {
	f := &fakeLastfm{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		signed := url.Values{}
		for k, v := range r.Form {
			if k != "api_sig" {
				signed[k] = v
			}
		}
		if r.Form.Get("api_sig") != lastfmSign(signed, "S") {
			w.Write([]byte(`{"error":13,"message":"Invalid method signature supplied"}`))
			return
		}
		f.mu.Lock()
		f.calls = append(f.calls, r.Form)
		f.mu.Unlock()
		w.Write([]byte(`{}`))
	}))
	t.Cleanup(srv.Close)
	return f, &lastfmScrobbler{client: &lastfmClient{http: srv.Client(), endpoint: srv.URL, key: "K", secret: "S"}}
}

func TestLastfmScrobbleFlow(t *testing.T) {
	f, l := newFakeLastfm(t)
	start := time.Unix(1_800_000_000, 0)
	snap := Snapshot{TrackState: TrackState{VideoID: "v1", Title: "Neon Avenue", Artist: "The Night Gophers", Album: "Gopher Nights", Duration: 200, Playing: true}}
	// An ad first: nothing.
	ad := snap
	ad.Ad = true
	l.tick(ad, start, "SK")
	for i := 0; i <= 100; i++ {
		now := start.Add(time.Duration(i) * time.Second)
		snap.Position, snap.At = float64(i), now
		l.tick(snap, now, "SK")
	}
	waitFor(t, func() bool { return len(f.methods()) == 2 })
	m := f.methods()
	if m[0] != "track.updateNowPlaying" && m[1] != "track.updateNowPlaying" {
		t.Fatalf("calls = %v, want now playing", m)
	}
	f.mu.Lock()
	var sc url.Values
	for _, c := range f.calls {
		if c.Get("method") == "track.scrobble" {
			sc = c
		}
	}
	f.mu.Unlock()
	if sc == nil {
		t.Fatalf("calls = %v, want a scrobble", m)
	}
	if sc.Get("artist[0]") != "The Night Gophers" || sc.Get("track[0]") != "Neon Avenue" || sc.Get("album[0]") != "Gopher Nights" ||
		sc.Get("timestamp[0]") != "1800000000" || sc.Get("sk") != "SK" || sc.Get("duration[0]") != "200" {
		t.Fatalf("scrobble = %v", sc)
	}

	// More of the same play doesn't count twice.
	for i := 101; i < 150; i++ {
		now := start.Add(time.Duration(i) * time.Second)
		snap.Position = float64(i)
		l.tick(snap, now, "SK")
	}
	if n := len(f.methods()); n != 2 {
		t.Fatalf("%d calls after the scrobble, want 2", n)
	}
}

func TestLastfmPausedTimeDoesNotCount(t *testing.T) {
	f, l := newFakeLastfm(t)
	start := time.Unix(1_800_000_000, 0)
	snap := Snapshot{TrackState: TrackState{VideoID: "v1", Title: "A", Artist: "B", Duration: 200, Playing: true}}
	l.tick(snap, start, "SK")
	snap.Playing = false
	for i := 1; i < 300; i++ {
		l.tick(snap, start.Add(time.Duration(i)*time.Second), "SK")
	}
	time.Sleep(100 * time.Millisecond)
	for _, m := range f.methods() {
		if m == "track.scrobble" {
			t.Fatal("scrobbled a paused song")
		}
	}
}

func waitFor(t *testing.T, ok func() bool) {
	t.Helper()
	for i := 0; i < 100; i++ {
		if ok() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("timed out")
}

// Without an API account of the build's own, Settings asks for the user's,
// saves it on Connect and says when Last.fm refuses it.
func TestLastfmOwnKeySettings(t *testing.T) {
	if lastfmBuiltIn() {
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
	old := lastfm
	lastfm = &lastfmScrobbler{client: &lastfmClient{http: srv.Client(), endpoint: srv.URL}}
	defer func() { lastfm = old }()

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
	waitFor(t, func() bool { return lastfm.Err() != "" })
	tt.Frame()
	if s := settings.Get(); s.LastfmKey != "mykey" || s.LastfmSecret != "mysecret" {
		t.Fatalf("saved %q / %q", s.LastfmKey, s.LastfmSecret)
	}
	if gotKey != "mykey" || !tt.HasText("Last.fm didn't accept this API key") {
		t.Fatalf("key sent %q, texts %q", gotKey, tt.Texts())
	}
}
