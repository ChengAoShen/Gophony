package main

import (
	"context"
	"encoding/json"
	"errors"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestAppIconPNG(t *testing.T) {
	if len(appIconPNG) == 0 {
		t.Fatal("appIconPNG is empty")
	}
}

func TestNativeUIInteractions(t *testing.T) {
	settings = &settingsStore{s: defaultSettings()}
	settings.s.Language = "en"
	p := testPlayer()
	player = p
	a := newNativeApp(p, &API{})
	a.pages["home"] = &pageLoad{page: &Page{
		Sections: []Section{{
			Title: "Albums",
			Kind:  SectionCards,
			Items: []Item{{
				Title:    "Afterglow",
				Subtitle: "The Night Gophers",
				BrowseID: "MPREb_test",
				Play:     `{"watchPlaylistEndpoint":{"playlistId":"OLAK_test"}}`,
			}},
		}},
	}}
	a.lyrics[p.Snapshot().MetaKey()] = &lyricsLoad{lyrics: &Lyrics{Lines: sampleLyrics, Synced: true, Source: "LRCLIB"}}
	a.queue = []QueueItem{{Title: "Neon Avenue", Artist: "The Night Gophers", Duration: "4:04", Selected: true}}

	tt := ui.NewTester(a.view, 960, 620)
	tt.Frame()
	if !tt.HasText("Afterglow") {
		t.Fatalf("home card missing; texts=%q", tt.Texts())
	}

	// Toggle sidebar collapse and expand cleanly.
	if err := tt.Click("Hide sidebar"); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		tt.Frame()
		tt.Advance(200 * time.Millisecond)
	}
	if !a.sidebarCollapsed {
		t.Fatal("expected sidebar collapsed")
	}
	if err := tt.Click("Show sidebar"); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		tt.Frame()
		tt.Advance(200 * time.Millisecond)
	}
	if a.sidebarCollapsed {
		t.Fatal("expected sidebar expanded")
	}

	// Open an album card: optimistic preview header should render immediately
	// while the browse page is loading, enabling Hero container transform.
	a.openItem(a.pages["home"].page.Sections[0].Items[0])
	a.pages["browse:MPREb_test:"] = &pageLoad{loading: true}
	for range 2 {
		tt.Frame()
		tt.Advance(200 * time.Millisecond)
	}
	if !tt.HasText("Afterglow") {
		t.Fatalf("optimistic preview header did not render while loading")
	}

	// Toggle Equalizer side sheet -> Up Next -> close, exercising Collapse transitions.
	if err := tt.Click("Equalizer"); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		tt.Frame()
		tt.Advance(200 * time.Millisecond)
	}
	if a.sheet != "eq" || !tt.HasText("Use equalizer") {
		t.Fatalf("expected eq side sheet open, got sheet=%q", a.sheet)
	}
	if err := tt.Click("Up next"); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		tt.Frame()
		tt.Advance(200 * time.Millisecond)
	}
	if a.sheet != "queue" {
		t.Fatalf("expected queue side sheet, got %q", a.sheet)
	}
	if err := tt.Click("Close"); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		tt.Frame()
		tt.Advance(200 * time.Millisecond)
	}
	if a.sheet != "" {
		t.Fatalf("expected side sheet closed, got %q", a.sheet)
	}

	// Open Now Playing overlay and verify synced lyrics measure cleanly without panic.
	if err := tt.Click("Lyrics"); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		tt.Frame()
		tt.Advance(200 * time.Millisecond)
	}
	if !a.nowPlaying {
		t.Fatal("expected nowPlaying open")
	}
	if !a.npLyrics.measured {
		t.Fatal("expected synced lyrics to finish measuring layout")
	}
	if !tt.HasText("Let the radio grow stronger") {
		t.Fatalf("expected synced lyric text visible")
	}

	// Switch Now Playing to Video (MV) mode and verify MV stage + lyrics render together.
	if err := tt.Click("Video"); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		tt.Frame()
		tt.Advance(200 * time.Millisecond)
	}
	if !a.videoMode || !tt.HasText("Music Video") {
		t.Fatalf("expected videoMode enabled and MV stage visible, videoMode=%v", a.videoMode)
	}

	// Close Now Playing overlay: videoMode must turn off automatically.
	if err := tt.Click("Close now playing"); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		tt.Frame()
		tt.Advance(300 * time.Millisecond)
	}
	if a.nowPlaying || a.videoMode {
		t.Fatalf("expected nowPlaying and videoMode closed, got nowPlaying=%v videoMode=%v", a.nowPlaying, a.videoMode)
	}

	// Submitting a YouTube playlist URL in the search bar navigates straight to /browse/VL...
	a.submitSearch("https://www.youtube.com/playlist?list=PLshowcase123")
	if got := a.router.Location(); got != "/browse/VLPLshowcase123" {
		t.Fatalf("expected playlist route /browse/VLPLshowcase123, got %q", got)
	}

	// Open Settings and verify simplified compact color dots & language switching.
	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		tt.Frame()
		tt.Advance(150 * time.Millisecond)
	}
	// Language is a dropdown: open it, then choose.
	if err := tt.Click("English"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("简体中文"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("首页") || !tt.HasText("设置") {
		t.Fatalf("expected Chinese UI labels after language switch, got texts=%q", tt.Texts())
	}
}

func TestI18nCoverageAndNormalize(t *testing.T) {
	en := translations["en"]
	for _, lang := range []string{"zh-CN", "zh-TW", "ja", "ko"} {
		tbl := translations[lang]
		for k := range en {
			if tbl[k] == "" {
				t.Errorf("missing %s translation for key %q", lang, k)
			}
		}
	}
	for in, want := range map[string]string{
		"zh_CN.UTF-8": "zh-CN",
		"zh-Hans-CN":  "zh-CN",
		"zh-Hant-TW":  "zh-TW",
		"zh_HK":       "zh-TW",
		"ja_JP.UTF-8": "ja",
		"ko-KR":       "ko",
		"en_US.UTF-8": "en",
		"C":           "",
	} {
		if got := normalizeLang(in); got != want {
			t.Errorf("normalizeLang(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPaletteSchemes(t *testing.T) {
	light := cachedScheme(ui.Hex("#E8264A"), false)
	dark := cachedScheme(ui.Hex("#E8264A"), true)
	if light.Dark || !dark.Dark {
		t.Fatalf("unexpected dark flags: light=%v dark=%v", light.Dark, dark.Dark)
	}
	if light.Surface == dark.Surface {
		t.Fatalf("light and dark surfaces should differ")
	}
	// Light surface should be much brighter than OnSurface; dark the reverse.
	if light.Surface.R <= light.OnSurface.R {
		t.Errorf("light surface (%v) should be lighter than OnSurface (%v)", light.Surface, light.OnSurface)
	}
	if dark.Surface.R >= dark.OnSurface.R {
		t.Errorf("dark surface (%v) should be darker than OnSurface (%v)", dark.Surface, dark.OnSurface)
	}
	// Default scheme must be clean neutral white/dark with soft Apple-Music coral-rose accent.
	ytLight := cachedScheme(youtubeSeed, false)
	if ytLight.Primary != ui.Hex("#FA2D48") || ytLight.ContainerLowest != ui.Hex("#FFFFFF") {
		t.Errorf("unexpected default light scheme: primary=%v pane=%v", ytLight.Primary, ytLight.ContainerLowest)
	}
	if ytLight.ContainerLow.R != ytLight.ContainerLow.G || int(ytLight.ContainerLow.B)-int(ytLight.ContainerLow.R) > 2 {
		t.Errorf("expected neutral light window background, got %v", ytLight.ContainerLow)
	}
	ytDark := cachedScheme(youtubeSeed, true)
	if ytDark.Surface.R != ytDark.Surface.G || int(ytDark.Surface.B)-int(ytDark.Surface.R) > 3 {
		t.Errorf("expected neutral dark surface, got %v", ytDark.Surface)
	}
	// Neutral seed makes a neutral (gray) primary color.
	mono := newScheme(ui.RGB(128, 128, 128), false)
	if mono.Primary.R != mono.Primary.G || mono.Primary.G != mono.Primary.B {
		t.Errorf("expected neutral primary for gray seed, got %v", mono.Primary)
	}
}

func TestPlayerOptimisticAndReport(t *testing.T) {
	p := newPlayer()
	var changes []Change
	p.OnChange(func(c Change) { changes = append(changes, c) })

	p.report(TrackState{VideoID: "v1", Title: "Song 1", Artist: "Artist 1", Playing: true, Position: 10, Duration: 200, Volume: 80})
	if len(changes) != 1 || !changes[0].NewTrack {
		t.Fatalf("expected NewTrack change, got %+v", changes)
	}
	p.Pause()
	if p.Snapshot().Playing {
		t.Fatal("expected optimistic Pause")
	}
	p.Seek(45)
	if p.Snapshot().Position != 45 {
		t.Fatalf("expected optimistic Seek to 45, got %v", p.Snapshot().Position)
	}
	p.SetVolume(150)
	if p.Snapshot().Volume != 100 {
		t.Fatalf("expected clamped volume 100, got %d", p.Snapshot().Volume)
	}
	p.ToggleLike()
	if !p.Snapshot().Liked() {
		t.Fatal("expected optimistic Like")
	}
	// Reporting a jumped position (>2s delta) emits Jumped=true.
	changes = nil
	p.report(TrackState{VideoID: "v1", Title: "Song 1", Artist: "Artist 1", Playing: false, Position: 90, Duration: 200, Volume: 100, Like: "LIKE"})
	if len(changes) != 1 || !changes[0].Jumped {
		t.Fatalf("expected Jumped change, got %+v", changes)
	}
}

func TestSettingsDebounceAndFlush(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	st := &settingsStore{path: path, s: defaultSettings()}
	st.Change(func(s *Settings) { s.Appearance = "dark"; s.EQPreamp = 3.5 })
	if got := st.Get(); got.Appearance != "dark" || got.EQPreamp != 3.5 {
		t.Fatalf("immediate memory update failed: %+v", got)
	}
	st.Flush()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("settings file not written after Flush: %v", err)
	}
	var loaded Settings
	if err := json.Unmarshal(data, &loaded); err != nil {
		t.Fatalf("invalid json written: %v", err)
	}
	if loaded.Appearance != "dark" || loaded.EQPreamp != 3.5 {
		t.Fatalf("unexpected persisted settings: %+v", loaded)
	}
}

func TestRetryRespectsContextAnd4xx(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	calls := 0
	if _, err := retry(ctx, func() (*Page, error) { calls++; return nil, errors.New("loading") }); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
	if calls != 0 {
		t.Fatalf("expected 0 calls on canceled context, got %d", calls)
	}

	// Permanent 404 should not be retried.
	calls = 0
	if _, err := retry(context.Background(), func() (*Page, error) { calls++; return nil, errors.New("browse: HTTP 404") }); err == nil {
		t.Fatal("expected error")
	}
	if calls != 1 {
		t.Fatalf("expected 1 attempt on HTTP 404, got %d", calls)
	}

	// Transient error retries and succeeds.
	calls = 0
	p, err := retry(context.Background(), func() (*Page, error) {
		calls++
		if calls < 2 {
			return nil, errors.New("loading")
		}
		return &Page{}, nil
	})
	if err != nil || p == nil || calls != 2 {
		t.Fatalf("expected success on 2nd attempt, got calls=%d err=%v", calls, err)
	}
}

// TestNativeSnapshots draws the main window's pages from saved responses:
// GOPHONY_SAMPLES=<dir> GOPHONY_SNAPSHOT=<dir> go test -run NativeSnapshots
func TestNativeSnapshots(t *testing.T) {
	samples, out := os.Getenv("GOPHONY_SAMPLES"), os.Getenv("GOPHONY_SNAPSHOT")
	if samples == "" || out == "" {
		t.Skip("set GOPHONY_SAMPLES and GOPHONY_SNAPSHOT")
	}
	page := func(n string) *Page {
		data, err := os.ReadFile(filepath.Join(samples, n+".json"))
		if err != nil {
			t.Fatal(err)
		}
		var j obj
		if err := json.Unmarshal(data, &j); err != nil {
			t.Fatal(err)
		}
		p := parsePage(j)
		p.Continuation = ""
		return p
	}
	for _, tc := range []struct{ name, route, key, sample, sheet, appearance, theme string }{
		{"home", "/home", "home", "home", "", "light", "dynamic"},
		{"home-dark", "/home", "home", "home", "", "dark", "dynamic"},
		{"album", "/browse/MPREb_A", "browse:MPREb_A:", "album", "", "light", "ocean"},
		{"playlist", "/browse/P", "browse:P:", "playlist", "queue", "dark", "forest"},
		{"artist", "/browse/R", "browse:R:", "artist", "", "dark", "dynamic"},
		{"search", "/search?q=daft+punk", "search:daft punk", "search", "", "light", "lavender"},
		{"settings", "/settings", "", "", "", "light", "dynamic"},
		{"eq", "/browse/MPREb_A", "browse:MPREb_A:", "album", "eq", "dark", "rose"},
	} {
		settings = &settingsStore{s: defaultSettings()}
		settings.s.Appearance, settings.s.Language = tc.appearance, "en"
		settings.s.EQEnabled, settings.s.EQPreset = true, "rock"
		settings.s.EQGains, _ = presetGains("rock")
		p := testPlayer()
		player = p
		a := newNativeApp(p, &API{})
		a.sheet = tc.sheet
		a.queue = []QueueItem{{Title: "Neon Avenue", Artist: "The Night Gophers", Duration: "4:04", Selected: true}, {Title: "Paper Moon Radio", Artist: "The Night Gophers", Duration: "3:41"}, {Title: "Slow Motion Summer", Artist: "Lumen Park", Duration: "3:55"}}
		a.loggedIn = true
		// A made-up account: the screenshots never show a real one.
		a.account = Account{LoggedIn: true, Name: "Gopher", Handle: "@gopher"}
		a.acct, a.acctAsked = AccountSettings{Quality: 2, YouTubeLikes: true}, true
		a.libLoaded = true
		a.library = []Item{{Title: "Chill Mix", BrowseID: "VLx"}, {Title: "Workout", BrowseID: "VLy"}}
		if tc.sample != "" {
			pg := page(tc.sample)
			// The samples were fetched signed out; signed in, an album
			// has its Save button.
			if h := pg.Header; h != nil && !h.Banner && h.PlaylistID != "" {
				h.CanSave = true
			}
			a.pages[tc.key] = &pageLoad{page: pg}
		}
		a.router.Push(tc.route)
		tt := ui.NewTester(a.view, 1240, 800)
		tt.SetTitleBar(ui.TitleBar{Bottom: 38, Left: 78})
		// Give the covers time to download and fade in.
		for range 40 {
			tt.Frame()
			time.Sleep(100 * time.Millisecond)
			tt.Advance(100 * time.Millisecond)
		}
		tt.Frame()
		f, err := os.Create(filepath.Join(out, "native-"+tc.name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, frameScreenshot(tt.Image(), 18, 36, true, tc.appearance == "dark")); err != nil {
			t.Fatal(err)
		}
		f.Close()
	}
}

// Space plays and pauses wherever the focus is: with nothing focused, and
// after a click left the focus on a button (which would otherwise take
// Space and click again).
func TestSpacePlaysPauses(t *testing.T) {
	settings = &settingsStore{s: defaultSettings()}
	settings.s.Language = "en"
	p := testPlayer()
	player = p
	a := newNativeApp(p, &API{})
	a.pages["home"] = &pageLoad{page: &Page{}}
	a.pages["library"] = &pageLoad{page: &Page{}}
	n := 0
	a.onPlayPause = func() { n++ }
	tt := ui.NewTester(a.view, 960, 620)
	tt.Frame()
	tt.Key(0, ui.KeySpace)
	tt.Frame()
	if n != 1 {
		t.Fatalf("space with no focus: %d play/pause", n)
	}
	if err := tt.Click("Library"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	route := a.router.Location()
	tt.Key(0, ui.KeySpace)
	tt.Frame()
	tt.Frame()
	if n != 2 {
		t.Fatalf("space after a click: %d play/pause", n)
	}
	if a.router.Location() != route {
		t.Fatalf("space clicked the button again: %s → %s", route, a.router.Location())
	}
}
