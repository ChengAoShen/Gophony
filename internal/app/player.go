package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"gophony/internal/lyrics"
	"gophony/internal/ytm"
	"image"
	_ "image/jpeg"
	_ "image/png"

	"io"
	"log"
	"math"
	"net/http"
	"strings"
	"sync"
	"time"

	_ "golang.org/x/image/webp"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// TrackState is what the page reports about the player.
type TrackState struct {
	VideoID     string  `json:"videoId"`
	Title       string  `json:"title"`
	Artist      string  `json:"artist"`
	ArtistID    string  `json:"artistId"` // the artist's page, from the page's player bar
	Album       string  `json:"album"`
	Artwork     string  `json:"artwork"`
	Playing     bool    `json:"playing"`
	Buffering   bool    `json:"buffering"`
	HasVideo    bool    `json:"hasVideo"`
	Position    float64 `json:"position"`
	Duration    float64 `json:"duration"`
	Volume      int     `json:"volume"`
	Muted       bool    `json:"muted"`
	Like        string  `json:"like"`
	Ad          bool    `json:"ad"`
	HasNext     bool    `json:"hasNext"`
	HasPrevious bool    `json:"hasPrevious"`
	// At is when the page read Position, in Unix milliseconds.
	At int64 `json:"at"`
}

// lyricsTrack is the track as its lyrics are looked up by.
func (t TrackState) lyricsTrack() lyrics.Track {
	return lyrics.Track{VideoID: t.VideoID, Title: t.Title, Artist: t.Artist, Album: t.Album, Duration: t.Duration}
}

// Key identifies the track, to tell a new track from a state change: its
// video, or its title for what has none. The title alone is not part of a
// video's key, since the page often fills it in a moment after the video
// changed, which would count as a second new track.
func (s TrackState) Key() string {
	if s.VideoID != "" {
		return s.VideoID
	}
	return "\x00" + s.Title
}

// MetaKey identifies what the track is said to be: its video, title and
// artist. Lyrics are found by title and artist, and the page changes the
// video a moment before them, so lyrics follow this key, not Key.
func (s TrackState) MetaKey() string {
	return s.VideoID + "\x00" + s.Title + "\x00" + s.Artist
}

// metaSig is MetaKey with the duration, which the page also fills in late
// and lyrics are matched by: the metadata has settled once it stops
// changing.
func (s TrackState) metaSig() string { return s.MetaKey() + "\x00" + itoa(int(s.Duration)) }

// Liked reports whether the user gave the track a thumbs up.
func (s TrackState) Liked() bool { return s.Like == "LIKE" }

// Snapshot is a TrackState with the artwork the app fetched for it and the
// moment it was reported, so that the position can be told at any time.
type Snapshot struct {
	TrackState
	At       time.Time
	Art      []byte      // encoded cover, PNG or JPEG; nil until fetched
	ArtColor [3]uint8    // the cover's dominant color, darkened
	ArtSeed  [3]uint8    // the cover's most prominent hue, the seed of the dynamic theme
	HasSeed  bool        // ArtSeed is set
	ArtImage image.Image // the decoded cover
	MetaAt   time.Time   // when the title, artist and duration last changed
}

// MetaSettled reports whether the title, artist and duration have held
// for a moment, and if not, how long until they have.
func (s Snapshot) MetaSettled() (bool, time.Duration) {
	const settle = 700 * time.Millisecond
	if wait := settle - time.Since(s.MetaAt); s.MetaAt.IsZero() || wait <= 0 {
		return true, 0
	} else {
		return false, wait
	}
}

// Now is the position now, advanced from when it was reported.
func (s Snapshot) Now() float64 {
	p := s.Position
	if s.Playing && !s.Buffering && !s.At.IsZero() {
		p += time.Since(s.At).Seconds()
	}
	if s.Duration > 0 {
		p = math.Min(p, s.Duration)
	}
	return math.Max(0, p)
}

// Change describes an update to listeners.
type Change struct {
	Prev, Cur Snapshot
	// NewTrack is set when another track started.
	NewTrack bool
	// ArtReady is set when the cover of the current track arrived.
	ArtReady bool
	// Jumped is set when the position moved other than by playing.
	Jumped bool
}

// Player mirrors YouTube Music's player in Go, and sends it commands.
type Player struct {
	mu        sync.Mutex
	snap      Snapshot
	page      func() *mygo.Page
	listeners []func(Change)
	client    *http.Client
	artCache  map[string]artEntry
	artOrder  []string        // artCache's keys, oldest first
	fetching  map[string]bool // covers being downloaded

	// A seek the page has not reported yet: until it does, or the
	// deadline passes, reports of the old position are not believed, so
	// that a handle let go does not jump back before it goes on.
	seekFrom, seekTo float64
	seekUntil        time.Time

	cmds     chan string
	cmdsOnce sync.Once
}

type artEntry struct {
	data  []byte
	img   image.Image
	color [3]uint8
	seed  [3]uint8
}

func newPlayer() *Player {
	return &Player{
		client:   &http.Client{Timeout: 10 * time.Second},
		artCache: map[string]artEntry{},
		fetching: map[string]bool{},
	}
}

// Snapshot returns the current state.
func (p *Player) Snapshot() Snapshot {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.snap
}

// OnChange adds a listener, called on its own goroutine for each change.
// Listeners must hop to the main thread themselves for UI work.
func (p *Player) OnChange(fn func(Change)) {
	p.mu.Lock()
	p.listeners = append(p.listeners, fn)
	p.mu.Unlock()
}

func (p *Player) emit(c Change) {
	p.mu.Lock()
	ls := append([]func(Change){}, p.listeners...)
	p.mu.Unlock()
	for _, fn := range ls {
		fn(c)
	}
}

func (p *Player) report(s TrackState) {
	now := time.Now()
	at := now
	// Place the position when the page read it, not when it got here; a
	// stamp off by more than a moment is a clock to distrust.
	if s.At > 0 {
		if t := time.UnixMilli(s.At); t.Before(now) && now.Sub(t) < 2*time.Second {
			at = t
		}
	}
	p.mu.Lock()
	prev := p.snap
	newTrack := prev.Key() != s.Key()
	if !newTrack && !p.seekUntil.IsZero() {
		stale := math.Abs(s.Position-p.seekFrom) < 2 && math.Abs(s.Position-p.seekTo) >= 1.5
		if !stale || now.After(p.seekUntil) {
			p.seekUntil = time.Time{}
		} else {
			// The page has not seeked yet: keep where the handle was let go.
			s.Position, at = prev.Now(), now
		}
	}
	if newTrack {
		p.seekUntil = time.Time{}
	}
	cur := Snapshot{TrackState: s, At: at, MetaAt: prev.MetaAt}
	if prev.metaSig() != s.metaSig() {
		cur.MetaAt = now
	}
	if !newTrack && prev.Artwork == s.Artwork {
		cur.Art, cur.ArtColor, cur.ArtImage = prev.Art, prev.ArtColor, prev.ArtImage
	}
	// The colors stay those of the last cover until the next one arrives,
	// so that a new track fades from one cover's scheme to the other's,
	// not through the default one.
	cur.ArtSeed, cur.HasSeed = prev.ArtSeed, prev.HasSeed
	if !newTrack {
		cur.ArtColor = prev.ArtColor
	}
	jumped := !newTrack && math.Abs(prev.Now()-cur.Now()) > 2
	unchanged := !newTrack && !jumped && withPosition(prev.TrackState, 0) == withPosition(s, 0)
	p.snap = cur
	needArt := s.Artwork != "" && cur.Art == nil && !p.fetching[s.Artwork]
	if needArt {
		p.fetching[s.Artwork] = true
	}
	p.mu.Unlock()

	if needArt {
		go p.fetchArt(s.Key(), s.Artwork)
	}
	if unchanged {
		return // only the position advanced, as listeners expect it to
	}
	p.emit(Change{Prev: prev, Cur: cur, NewTrack: newTrack, Jumped: jumped})
}

// withPosition is s at pos, and read at no particular moment, to compare
// two reports apart from the position moving.
func withPosition(s TrackState, pos float64) TrackState {
	s.Position, s.At = pos, 0
	return s
}

func (p *Player) fetchArt(key, url string) {
	defer func() {
		p.mu.Lock()
		delete(p.fetching, url)
		p.mu.Unlock()
	}()
	p.mu.Lock()
	e, ok := p.artCache[url]
	p.mu.Unlock()
	if !ok {
		var err error
		e, err = p.download(url)
		if err != nil {
			log.Println("artwork:", err)
			return
		}
		p.mu.Lock()
		// Forget the oldest covers past 64, not all of them at once.
		if _, had := p.artCache[url]; !had {
			p.artOrder = append(p.artOrder, url)
		}
		p.artCache[url] = e
		for len(p.artOrder) > 64 {
			delete(p.artCache, p.artOrder[0])
			p.artOrder = p.artOrder[1:]
		}
		p.mu.Unlock()
	}
	p.mu.Lock()
	if p.snap.Key() != key || p.snap.Artwork != url {
		p.mu.Unlock()
		return // the track changed meanwhile
	}
	prev := p.snap
	p.snap.Art, p.snap.ArtImage, p.snap.ArtColor = e.data, e.img, e.color
	p.snap.ArtSeed, p.snap.HasSeed = e.seed, true
	cur := p.snap
	p.mu.Unlock()
	p.emit(Change{Prev: prev, Cur: cur, ArtReady: true})
}

func (p *Player) download(url string) (artEntry, error) {
	if !strings.HasPrefix(url, "https://") {
		return artEntry{}, fmt.Errorf("refusing %q", url)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return artEntry{}, err
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return artEntry{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return artEntry{}, fmt.Errorf("%s: %s", url, resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return artEntry{}, err
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return artEntry{}, err
	}
	return artEntry{data: data, img: img, color: dominantColor(img), seed: seedColor(img)}, nil
}

// dominantColor averages the cover, weighting saturated pixels, and darkens
// the result enough to sit behind white text.
func dominantColor(img image.Image) [3]uint8 {
	b := img.Bounds()
	step := max(1, min(b.Dx(), b.Dy())/48)
	var r, g, bl, w float64
	for y := b.Min.Y; y < b.Max.Y; y += step {
		for x := b.Min.X; x < b.Max.X; x += step {
			cr, cg, cb, _ := img.At(x, y).RGBA()
			fr, fg, fb := float64(cr>>8), float64(cg>>8), float64(cb>>8)
			mx := math.Max(fr, math.Max(fg, fb))
			mn := math.Min(fr, math.Min(fg, fb))
			weight := 1 + (mx-mn)/32 // saturation counts
			r, g, bl, w = r+fr*weight, g+fg*weight, bl+fb*weight, w+weight
		}
	}
	if w == 0 {
		return [3]uint8{24, 24, 28}
	}
	r, g, bl = r/w, g/w, bl/w
	// Keep the hue, cap the brightness.
	if l := 0.2126*r + 0.7152*g + 0.0722*bl; l > 70 {
		k := 70 / l
		r, g, bl = r*k, g*k, bl*k
	}
	return [3]uint8{uint8(r), uint8(g), uint8(bl)}
}

// seedColor picks the seed of a dynamic color scheme from the cover, as
// M3's dynamic color does from a wallpaper: the hue that colorful pixels
// cover most, weighted by how colorful they are, and the average color of
// that hue. A cover with no color gives gray, which makes a neutral scheme.
func seedColor(img image.Image) [3]uint8 {
	b := img.Bounds()
	step := max(1, min(b.Dx(), b.Dy())/64)
	const buckets = 36
	var score [buckets]float64
	var sum [buckets][3]float64
	for y := b.Min.Y; y < b.Max.Y; y += step {
		for x := b.Min.X; x < b.Max.X; x += step {
			cr, cg, cb, _ := img.At(x, y).RGBA()
			c := [3]uint8{uint8(cr >> 8), uint8(cg >> 8), uint8(cb >> 8)}
			l, ch, h := srgbToLCh(ui.RGB(c[0], c[1], c[2]))
			if ch < 12 || l < 15 || l > 92 {
				continue
			}
			k := int(h/10) % buckets
			w := ch
			score[k] += w
			for i := range 3 {
				sum[k][i] += float64(c[i]) * w
			}
		}
	}
	best, total := 0, 0.0
	for k := range buckets {
		// Neighboring hues count too, so a hue split across buckets wins.
		s := score[k] + 0.5*(score[(k+1)%buckets]+score[(k+buckets-1)%buckets])
		total += score[k]
		if s > score[best]+0.5*(score[(best+1)%buckets]+score[(best+buckets-1)%buckets]) {
			best = k
		}
	}
	if total == 0 || score[best] == 0 {
		return [3]uint8{128, 128, 128}
	}
	w := score[best]
	return [3]uint8{uint8(sum[best][0] / w), uint8(sum[best][1] / w), uint8(sum[best][2] / w)}
}

// ---- commands ---------------------------------------------------------

func (p *Player) setPage(fn func() *mygo.Page) {
	p.mu.Lock()
	p.page = fn
	p.mu.Unlock()
}

func (p *Player) exec(js string) {
	p.mu.Lock()
	getPage := p.page
	p.mu.Unlock()
	if getPage == nil {
		return
	}
	p.cmdsOnce.Do(func() {
		p.cmds = make(chan string, 64)
		go p.runCommands()
	})
	select {
	case p.cmds <- js:
	default:
		log.Println("player: commands backed up, dropping", js)
	}
}

// runCommands sends the commands to the page one at a time, in the order
// they were given, so that a pause never overtakes the play before it, nor
// one volume step another.
func (p *Player) runCommands() {
	for js := range p.cmds {
		p.mu.Lock()
		getPage := p.page
		p.mu.Unlock()
		var pg *mygo.Page
		if getPage != nil {
			pg = getPage()
		}
		if pg == nil {
			continue
		}
		// A page that does not answer (navigating, suspended) must not hold
		// up every command after it: wait a little, then go on.
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		if _, err := pg.EvalContext(ctx, "return window.__gophony && window.__gophony."+js); err != nil {
			log.Println("player:", js, err)
		}
		cancel()
	}
}

// optimistic updates the mirrored state right away, so that the UI
// answers a click before the page reports back.
func (p *Player) optimistic(fn func(*TrackState)) {
	p.mu.Lock()
	prev := p.snap
	p.snap.Position = prev.Now()
	p.snap.At = time.Now()
	fn(&p.snap.TrackState)
	cur := p.snap
	p.mu.Unlock()
	p.emit(Change{Prev: prev, Cur: cur})
}

func (p *Player) Play() {
	p.optimistic(func(s *TrackState) { s.Playing = true })
	p.exec("play()")
}

func (p *Player) Pause() {
	p.optimistic(func(s *TrackState) { s.Playing = false })
	p.exec("pause()")
}

func (p *Player) PlayPause() {
	if p.Snapshot().Playing {
		p.Pause()
	} else {
		p.Play()
	}
}

func (p *Player) Next()     { p.exec("next()") }
func (p *Player) Previous() { p.exec("previous()") }

func (p *Player) Seek(seconds float64) {
	p.mu.Lock()
	p.seekFrom, p.seekTo, p.seekUntil = p.snap.Now(), seconds, time.Now().Add(1500*time.Millisecond)
	p.mu.Unlock()
	p.optimistic(func(s *TrackState) { s.Position = seconds })
	p.exec(fmt.Sprintf("seek(%f)", seconds))
}

func (p *Player) SeekBy(delta float64) {
	s := p.Snapshot()
	p.Seek(math.Max(0, math.Min(s.Now()+delta, s.Duration)))
}

func (p *Player) SetVolume(percent int) {
	percent = max(0, min(100, percent))
	p.optimistic(func(s *TrackState) { s.Volume = percent })
	p.exec(fmt.Sprintf("setVolume(%d)", percent))
}

// Queue puts a song in the queue: to play next, or at the end of the
// songs queued.
func (p *Player) Queue(videoID string, next bool) {
	if videoID == "" {
		return
	}
	b, _ := json.Marshal(videoID)
	p.exec(fmt.Sprintf("queueAdd(%s, %t)", b, next))
}

func (p *Player) ToggleLike() {
	p.optimistic(func(s *TrackState) {
		if s.Like == "LIKE" {
			s.Like = "INDIFFERENT"
		} else {
			s.Like = "LIKE"
		}
	})
	p.exec("toggleLike()")
}

func (p *Player) ToggleDislike() { p.exec("toggleDislike()") }
func (p *Player) FocusSearch()   { p.exec("focusSearch()") }

// SetVideoMode toggles the embedded player between hidden audio-only mode and
// 16:9 HD music video theater mode.
func (p *Player) SetVideoMode(on bool) {
	if on {
		p.exec("setVideoMode(true)")
	} else {
		p.exec("setVideoMode(false)")
	}
}

// OpenOnYouTube opens the currently playing track on YouTube at its current timestamp.
func (p *Player) OpenOnYouTube() {
	s := p.Snapshot()
	if u := ytm.WatchURL(s.VideoID, s.Now()); u != "" {
		go mygo.Shell.OpenExternal(u)
	}
}

// Bridge receives the page's reports. Only music.youtube.com, which the
// main window trusts, may call it.
type Bridge struct{ p *Player }

// Report tells the app the player's state.
func (b *Bridge) Report(s TrackState) { b.p.report(s) }

// Log records what the page saw of playback: errors, stalls.
func (b *Bridge) Log(msg string) { pageLog(msg) }

func formatTime(sec float64) string {
	if sec <= 0 || math.IsNaN(sec) || math.IsInf(sec, 0) {
		return "0:00"
	}
	t := int(sec)
	if t >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", t/3600, t/60%60, t%60)
	}
	return fmt.Sprintf("%d:%02d", t/60, t%60)
}
