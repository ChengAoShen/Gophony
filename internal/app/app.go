package app

import (
	"context"
	"gophony/internal/ytm"
	"log"
	"net/url"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// nativeApp is the main window: native UI that MyGo draws on the GPU, in
// the manner of Apple Music, over YouTube Music's catalog and the user's
// library. Its state lives on the main thread.
type nativeApp struct {
	// onPlayPause stands in for the player's PlayPause in tests.
	onPlayPause func()

	win      *mygo.Window
	playerWV *mygo.WebView
	router   *ui.Router
	api      *ytm.API
	p        *Player

	query  string
	search ui.Handle

	pages map[string]*pageLoad
	// The route shown last, to tell when the user goes to another page.
	shownLoc string
	// npComments shows the song's comments in a column beside Now
	// Playing's lyrics; comments are those of the song playing.
	npComments bool
	comments   *commentsState
	// testUpdates takes what update runs, in tests, which have no window.
	testUpdates chan func()
	previews    map[string]*ytm.Header // optimistic headers for Hero container transforms
	lists       map[string]*ui.ListState
	gen         uint64 // bumped on reset() so stale in-flight fetches are ignored
	ctx         context.Context
	cancel      context.CancelFunc

	loggedIn  bool
	account   ytm.Account         // who is signed in, for Settings and the drawer
	acct      ytm.AccountSettings // the account's settings, for Settings; Quality 0 until known
	acctAsked bool                // asked for them already
	channels  []ytm.Channel       // the channels of the account, for Settings; asked once
	chanAsked bool
	// lib is what the song menus and the playlist dialog keep
	// (ui_library.go).
	lib libraryState
	// The Last.fm API account typed in Settings, before it is saved.
	lfmKey, lfmSecret string
	lfmFilled         bool
	// proxy is Settings › Network's field, filled from the settings once.
	proxy        string
	proxyFilled  bool
	proxyInvalid bool

	library   []ytm.Item
	libLoaded bool

	sheet            string // the side sheet open: "", "queue" or "eq"
	lastSheet        string // remembers the sheet content while sliding closed
	sidebarCollapsed bool   // whether the navigation drawer is hidden
	queue            []QueueItem

	nowPlaying bool // the now playing view, with the lyrics, is open
	videoMode  bool // show embedded 16:9 MV player inside Now Playing
	lyrics     map[string]*lyricsLoad
	npLyrics   lyricsPane // the synced lyrics of Now Playing

	queueBusy bool

	// The song just clicked, until the page plays it: its row lights at
	// once, with a spinner, rather than a second later when the page
	// reports it.
	pendingID string
	// heroID is the item last opened: only its cover, of all the covers
	// on a page, flies into the page it opens and back. A cover with a
	// Match is kept, as it leaves, to fly with the next one showing it:
	// every cover having one, the rows a fast scroll takes off the screen
	// left their covers behind for a moment, where they had been.
	heroID    string
	pendingAt time.Time

	videoAt time.Time // when Video mode was last switched

	volume      float64
	cover       *ui.Bitmap // the playing cover, decoded
	coverURL    string
	backdropBmp *ui.Bitmap // the cover, small and blurred, behind Now Playing
	backdropURL string
	driftT      float64   // how far the backdrop has drifted, in turns
	driftAt     time.Time // when driftT was last advanced
	volumeSet   time.Time
	unmuted     float64 // the volume before Mute
	scrub       float64
	scrubbing   bool
	scrubTimer  *time.Timer
}

// QueueItem is a track of the player's queue.
type QueueItem struct {
	Index    int    `json:"index"`
	VideoID  string `json:"videoId"`
	Title    string `json:"title"`
	Artist   string `json:"artist"`
	Duration string `json:"duration"`
	Thumb    string `json:"thumb"`
	Selected bool   `json:"selected"`
	Endpoint string `json:"endpoint"`
}

type pageLoad struct {
	page     *ytm.Page
	err      error
	loading  bool
	more     bool      // a continuation is loading
	fresh    bool      // the page is being fetched again, still shown meanwhile
	moreFail time.Time // when loading the continuation last failed

	// The page's rows, built again only when its sections change, not on
	// every frame a 5,000-song playlist scrolls.
	rows    []row
	rowsSig [4]int
	shuffle map[string]string // shuffleOf, by play endpoint

	fetch func(context.Context) (*ytm.Page, error) // fetches the page again
}

func newNativeApp(p *Player, api *ytm.API) *nativeApp {
	ctx, cancel := context.WithCancel(context.Background())
	a := &nativeApp{
		router:   newRouter(),
		api:      api,
		p:        p,
		pages:    map[string]*pageLoad{},
		previews: map[string]*ytm.Header{},
		lists:    map[string]*ui.ListState{},
		lyrics:   map[string]*lyricsLoad{},
		ctx:      ctx,
		cancel:   cancel,
		volume:   100,
	}
	p.OnChange(func(c Change) {
		mygo.RunOnMain(func() {
			if a.win == nil {
				return
			}
			if c.NewTrack && (a.sheet == "queue" || mini != nil && mini.panel == panelQueue) {
				a.refreshQueue()
			}
			if !c.NewTrack && c.Prev.Like != c.Cur.Like {
				delete(a.pages, "liked")
			}
			a.win.Invalidate()
		})
	})
	return a
}

func (a *nativeApp) open(width, height int) *mygo.Window {
	opts := mygo.WindowOptions{
		Title:     appName,
		Width:     width,
		Height:    height,
		MinWidth:  860,
		MinHeight: 560,
		StateKey:  "native",
		Content:   ui.View(a.view),
		// The app draws its own interface: the menu bar of Windows and
		// Linux stays out of sight until Alt or F10, and its shortcuts
		// work all along.
		AutoHideMenuBar: true,
	}
	if isMac {
		opts.TitleBarStyle = mygo.TitleBarHidden
		opts.TrafficLightPosition = &mygo.Point{X: 20, Y: 20}
		opts.Vibrancy = mygo.VibrancySidebar
	}
	a.win = mygo.NewWindow(opts)
	return a.win
}

// ---- data -----------------------------------------------------------------

// load fetches a page once, keyed by its route, and keeps it.
func (a *nativeApp) load(key string, fetch func(context.Context) (*ytm.Page, error)) *pageLoad {
	if pl, ok := a.pages[key]; ok {
		return pl
	}
	pl := &pageLoad{loading: true, fetch: fetch}
	a.pages[key] = pl
	gen, ctx := a.gen, a.ctx
	go func() {
		start := time.Now()
		page, err := retry(ctx, func() (*ytm.Page, error) { return fetch(ctx) })
		if debugMode {
			n := 0
			if page != nil {
				n = len(page.Sections)
			}
			log.Printf("debug: loaded %s in %v: %d sections, err=%v", key, time.Since(start).Round(time.Millisecond), n, err)
		}
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			if a.gen != gen {
				return
			}
			pl.page, pl.err, pl.loading = page, err, false
		})
	}()
	return pl
}

// libraryPages are the routes of the user's library, by their page key:
// what they show changes with what the user does here and elsewhere
// (follows an artist, saves an album, likes a song on their phone), so
// each visit fetches them again.
var libraryPages = map[string]string{
	"/liked": "liked", "/library": "library", "/songs": "songs", "/albums": "albums",
	"/artists": "artists", "/podcasts": "podcasts", "/history": "history",
}

// entered is told of each route the user goes to.
func (a *nativeApp) entered(loc string) {
	if key, ok := libraryPages[loc]; ok {
		a.revalidate(key)
	}
}

// revalidate fetches a page that was loaded again, showing it as it was
// until the new one comes, which then takes its place; on failure the
// page stays as it was.
func (a *nativeApp) revalidate(key string) {
	pl, ok := a.pages[key]
	if !ok || pl.loading || pl.fresh || pl.page == nil || pl.fetch == nil {
		return
	}
	pl.fresh = true
	gen, ctx, fetch := a.gen, a.ctx, pl.fetch
	go func() {
		page, err := retry(ctx, func() (*ytm.Page, error) { return fetch(ctx) })
		a.update(func() {
			if a.gen != gen || a.pages[key] != pl {
				return
			}
			pl.fresh = false
			if err != nil {
				log.Printf("refresh %s: %v", key, err)
				return
			}
			pl.page, pl.rows, pl.moreFail = page, nil, time.Time{}
		})
	}()
}

// loadMore fetches the continuation of a page and appends it.
func (a *nativeApp) loadMore(pl *pageLoad) {
	if pl.page == nil || pl.page.Continuation == "" || pl.more {
		return
	}
	// After a failure, wait before trying again: the list asks for more on
	// every frame its last rows show.
	if time.Since(pl.moreFail) < 10*time.Second {
		return
	}
	pl.more = true
	token := pl.page.Continuation
	gen, ctx := a.gen, a.ctx
	go func() {
		more, err := retry(ctx, func() (*ytm.Page, error) { return a.api.More(ctx, token) })
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			if a.gen != gen {
				return
			}
			pl.more = false
			if err != nil {
				log.Println("more:", err)
				pl.moreFail = time.Now()
				// Show the end of the list again once the wait is over.
				time.AfterFunc(10*time.Second, func() { a.win.Update(func() {}) })
				return
			}
			pl.page.Continuation = more.Continuation
			for _, s := range more.Sections {
				// A playlist's next songs continue its list.
				if n := len(pl.page.Sections); n > 0 && s.Title == "" && s.Kind == ytm.SectionList && pl.page.Sections[n-1].Kind == ytm.SectionList {
					pl.page.Sections[n-1].Items = append(pl.page.Sections[n-1].Items, s.Items...)
					continue
				}
				pl.page.Sections = append(pl.page.Sections, s)
			}
		})
	}()
}

// retry tries again on transient startup/network errors while respecting ctx.
func retry(ctx context.Context, fn func() (*ytm.Page, error)) (*ytm.Page, error) {
	var err error
	for i := range 6 {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		var p *ytm.Page
		if p, err = fn(); err == nil {
			return p, nil
		}
		if !isRetryable(err) {
			return nil, err
		}
		wait := time.Duration(300*(i+1)) * time.Millisecond
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(wait):
		}
	}
	return nil, err
}

func isRetryable(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	// Permanent HTTP 4xx errors won't succeed on retry.
	if strings.Contains(msg, "HTTP 4") && !strings.Contains(msg, "HTTP 429") {
		return false
	}
	return true
}

// reset forgets every page and cancels in-flight fetches, after signing in or out.
func (a *nativeApp) reset() {
	a.gen++
	if a.cancel != nil {
		a.cancel()
	}
	a.ctx, a.cancel = context.WithCancel(context.Background())
	a.pages = map[string]*pageLoad{}
	a.previews = map[string]*ytm.Header{}
	a.library, a.libLoaded = nil, false
}

// refreshPage clears the cached entry for key so the next frame refetches it.
// playPause plays or pauses (Space).
func (a *nativeApp) playPause() {
	if a.onPlayPause != nil {
		a.onPlayPause()
		return
	}
	a.p.PlayPause()
}

func (a *nativeApp) refreshCurrent() {
	loc := a.router.Location()
	u, err := url.Parse(loc)
	if err != nil {
		return
	}
	var key string
	switch {
	case u.Path == "/home":
		key = "home"
	case u.Path == "/explore":
		key = "explore"
	case u.Path == "/liked":
		key = "liked"
	case u.Path == "/library":
		key = "library"
		a.libLoaded = false
	case u.Path == "/albums":
		key = "albums"
	case u.Path == "/artists":
		key = "artists"
	case u.Path == "/songs", u.Path == "/podcasts", u.Path == "/history":
		key = strings.TrimPrefix(u.Path, "/")
	case u.Path == "/search":
		key = "search:" + u.Query().Get("q")
	case strings.HasPrefix(u.Path, "/browse/"):
		id, _ := url.PathUnescape(strings.TrimPrefix(u.Path, "/browse/"))
		key = "browse:" + id + ":" + u.Query().Get("params")
	}
	if key != "" {
		delete(a.pages, key)
	}
}

func (a *nativeApp) setLoggedIn(on bool) {
	if a.loggedIn == on {
		return
	}
	a.loggedIn = on
	a.acct, a.acctAsked = ytm.AccountSettings{}, false
	a.channels, a.chanAsked = nil, false
	a.reset()
	if a.win != nil {
		a.win.Invalidate()
	}
}

// loadAccountSettings asks once for the account's settings, for Settings.
func (a *nativeApp) loadAccountSettings() {
	if a.acctAsked || !a.loggedIn {
		return
	}
	a.acctAsked = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		st, err := a.api.AccountSettings(ctx)
		if err != nil {
			log.Println("account settings:", err)
			return
		}
		a.win.Update(func() { a.acct = st })
	}()
}

// loadChannels asks once for the channels the account can switch between.
func (a *nativeApp) loadChannels() {
	if a.chanAsked || !a.loggedIn {
		return
	}
	a.chanAsked = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		chs, err := a.api.Channels(ctx)
		if err != nil {
			log.Println("channels:", err)
			return
		}
		a.win.Update(func() { a.channels = chs })
	}()
}

// switchChannel makes the channel the active one: YouTube's own switch address
// is opened in the player page, which signs in as the channel and comes back
// to YouTube Music (see the page's OnDidFinishLoad, which then starts over).
func (a *nativeApp) switchChannel(ch ytm.Channel) {
	if ch.Selected || ch.SwitchURL == "" {
		return
	}
	if pg := playerPage(); pg != nil {
		pg.LoadURL(ch.SwitchURL)
	}
}

// setQuality sets the account's audio quality, shown at once.
func (a *nativeApp) setQuality(q int) {
	old := a.acct.Quality
	a.acct.Quality = q
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := a.api.SetAudioQuality(ctx, q); err != nil {
			log.Println("audio quality:", err)
			a.win.Update(func() { a.acct.Quality = old })
		}
	}()
}

// setYouTubeLikes sets whether Liked Songs has YouTube's likes too, and
// fetches Liked Songs again.
func (a *nativeApp) setYouTubeLikes(on bool) {
	a.acct.YouTubeLikes = on
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		err := a.api.SetYouTubeLikes(ctx, on)
		a.win.Update(func() {
			if err != nil {
				log.Println("youtube likes:", err)
				a.acct.YouTubeLikes = !on
			}
			delete(a.pages, "liked")
		})
	}()
}

func (a *nativeApp) loadLibrary() {
	if a.libLoaded || !a.loggedIn {
		return
	}
	a.libLoaded = true
	gen, ctx := a.gen, a.ctx
	go func() {
		page, err := retry(ctx, func() (*ytm.Page, error) { return a.api.Browse(ctx, "FEmusic_liked_playlists", "") })
		if err != nil {
			log.Println("library:", err)
			return
		}
		var items []ytm.Item
		for _, s := range page.Sections {
			for _, it := range s.Items {
				if it.BrowseID != "" && it.BrowseID != "VLLM" {
					items = append(items, it)
				}
			}
		}
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			if a.gen != gen {
				return
			}
			a.library = items
		})
	}()
}

func (a *nativeApp) refreshQueue() {
	if a.queueBusy || a.api == nil {
		return
	}
	pg := a.api.Page()
	if pg == nil {
		return
	}
	a.queueBusy = true
	go func() {
		q, err := mygo.EvalAs[[]QueueItem](pg, "return window.__gophony ? window.__gophony.queue() : []")
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			a.queueBusy = false
			if err == nil {
				a.queue = q
			}
			invalidateMini()
		})
	}()
}

// setNowPlaying opens or closes the Now Playing view, turning off Video mode
// whenever Now Playing closes so the hidden player drops back to tiny quality.
func (a *nativeApp) setNowPlaying(on bool) {
	if a.nowPlaying == on {
		return
	}
	a.nowPlaying = on
	if !on {
		a.setVideoMode(false)
	}
}

// setVideoMode toggles the embedded MV view inside Now Playing.
func (a *nativeApp) setVideoMode(on bool) {
	if a.videoMode == on {
		return
	}
	a.videoMode = on
	a.videoAt = time.Now()
	if a.p != nil {
		a.p.SetVideoMode(on)
	}
}

// submitSearch handles the search bar: if the user pasted a YouTube or
// YouTube Music URL, play the track or open the playlist directly; otherwise
// search the catalog.
func (a *nativeApp) submitSearch(raw string) {
	q := strings.TrimSpace(raw)
	if q == "" {
		return
	}
	if yt, ok := ytm.ParseURL(q); ok {
		a.query = ""
		if yt.VideoID != "" {
			a.play(yt.WatchEndpoint())
			return
		}
		if bid := yt.BrowseID(); bid != "" {
			a.router.Push("/browse/" + url.PathEscape(bid))
			return
		}
	}
	a.router.Push("/search?q=" + url.QueryEscape(q))
}

// play plays an endpoint through YouTube Music's own player.
func (a *nativeApp) play(endpoint string) {
	if endpoint == "" {
		return
	}
	a.p.exec("playEndpoint(" + endpoint + ")")
}

// startPlaying marks the song whose play was asked for, for its row to
// answer the click at once (pending).
func (a *nativeApp) startPlaying(videoID string) {
	a.pendingID, a.pendingAt = videoID, time.Now()
}

// pending reports whether videoID was clicked and has not started yet.
func (a *nativeApp) pending(videoID string, cur Snapshot) bool {
	if videoID == "" || a.pendingID != videoID {
		return false
	}
	if cur.VideoID == videoID || time.Since(a.pendingAt) > 8*time.Second {
		a.pendingID = ""
		return false
	}
	return true
}

// openArtist opens the artist page id, out of Now Playing; name, if
// known, shows in its header while the page loads.
func (a *nativeApp) openArtist(id, name string) {
	a.setNowPlaying(false)
	a.openItem(ytm.Item{BrowseID: id, Title: name, Round: true})
}

func (a *nativeApp) openItem(it ytm.Item) {
	if it.Opens() {
		if it.Thumb != "" || it.Title != "" {
			if len(a.previews) > 64 {
				clear(a.previews)
			}
			a.previews[it.BrowseID] = &ytm.Header{
				Title:    it.Title,
				Subtitle: it.Subtitle,
				Thumb:    it.Thumb,
				Banner:   it.Round,
				Play:     it.Play,
			}
		}
		a.heroID = it.BrowseID
		u := "/browse/" + url.PathEscape(it.BrowseID)
		if it.BrowseParams != "" {
			u += "?params=" + url.QueryEscape(it.BrowseParams)
		}
		a.router.Push(u)
		return
	}
	a.startPlaying(it.VideoID)
	a.play(it.Play)
}
