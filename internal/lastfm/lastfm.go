// Package lastfm records what the user listens to ("scrobbles") on their
// Last.fm profile, and shows the song playing now there. The user connects
// their account once, in Settings: Gophony opens Last.fm's page that asks
// them to allow it, and keeps the session Last.fm then gives. A song
// counts once it has played for half its length or four minutes, whichever
// comes first, and only if it is longer than 30 seconds, as Last.fm asks.
package lastfm

import (
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"gophony/internal/i18n"
	"log"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"
)

// Gophony's API account at Last.fm (last.fm/api/account). A desktop app
// can't keep the secret from its users; Last.fm knows, and only signs
// requests with it. Last.fm gives API accounts to its Pro subscribers
// only: without one here, the user enters their own in Settings.
const (
	apiKey    = ""
	apiSecret = ""
)

const endpoint = "https://ws.audioscrobbler.com/2.0/"

// BuiltIn reports whether this build has an API account.
func BuiltIn() bool { return apiKey != "" && apiSecret != "" }

type apiError struct {
	Code    int    `json:"error"`
	Message string `json:"message"`
}

func (e *apiError) Error() string { return fmt.Sprintf("last.fm %d: %s", e.Code, e.Message) }

// sign signs params as Last.fm asks: every parameter but format,
// sorted by name, name and value run together, then the secret, as MD5.
func sign(params url.Values, secret string) string {
	keys := make([]string, 0, len(params))
	for k := range params {
		if k != "format" && k != "callback" {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, k := range keys {
		b.WriteString(k)
		b.WriteString(params.Get(k))
	}
	b.WriteString(secret)
	sum := md5.Sum([]byte(b.String()))
	return hex.EncodeToString(sum[:])
}

type client struct {
	http     *http.Client
	endpoint string
	// creds is the API account to sign with.
	creds func() (key, secret string)
}

// call runs method, signed, and decodes its answer into out.
func (c *client) call(method string, params url.Values, out any) error {
	if params == nil {
		params = url.Values{}
	}
	key, secret := c.creds()
	params.Set("method", method)
	params.Set("api_key", key)
	params.Set("api_sig", sign(params, secret))
	params.Set("format", "json")
	resp, err := c.http.PostForm(c.endpoint, params)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	var raw json.RawMessage
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return fmt.Errorf("last.fm %s: %s", method, resp.Status)
	}
	var e apiError
	if json.Unmarshal(raw, &e) == nil && e.Code != 0 {
		return &e
	}
	if out != nil {
		return json.Unmarshal(raw, out)
	}
	return nil
}

func code(err error) int {
	var e *apiError
	if errors.As(err, &e) {
		return e.Code
	}
	return 0
}

// track is a song as Last.fm takes it.
type track struct {
	Artist, Title, Album string
	Duration             float64 // seconds
	Started              time.Time
}

func (t track) values(session string) url.Values {
	v := url.Values{"artist": {t.Artist}, "track": {t.Title}, "sk": {session}}
	if t.Album != "" {
		v.Set("album", t.Album)
	}
	if t.Duration > 0 {
		v.Set("duration", fmt.Sprint(int(t.Duration)))
	}
	return v
}

// scrobbles reports whether a track of duration seconds counts once
// played for played seconds.
func scrobbles(duration, played float64) bool {
	if duration <= 30 {
		return false
	}
	return played >= min(duration/2, 240)
}

// Hooks are what a Scrobbler asks of the app.
type Hooks struct {
	// Credentials is the user's own API account, for a build without one.
	Credentials func() (key, secret string)
	// SetSession keeps the session Last.fm gave, as user; ("", "") forgets
	// it.
	SetSession func(key, user string)
	// Changed tells the app to show the connection anew.
	Changed func()
	// Open opens url in the browser.
	Open func(url string)
}

// Play is what the player plays, as a scrobble takes it.
type Play struct {
	// Key tells one play of a song from another.
	Key                  string
	Title, Artist, Album string
	Position, Duration   float64 // seconds; Position as of now
	Playing, Buffering   bool
	// Ad is an ad playing; Settled is the song's names being final, as
	// they are a moment after it starts.
	Ad, Settled bool
}

// Scrobbler follows the player and the account.
type Scrobbler struct {
	client *client
	hooks  Hooks

	mu      sync.Mutex
	pending string // the token of a connection the user is asked to allow
	err     string // why connecting failed, shown in Settings

	// The track being listened to, from the player's goroutine only.
	key       string
	track     track
	played    float64
	lastPos   float64
	lastTick  time.Time
	announced bool
	scrobbled bool
	queue     []track // scrobbles Last.fm couldn't take yet
}

// New is a scrobbler of the account the hooks keep.
func New(h Hooks) *Scrobbler { return NewAt(endpoint, h) }

// NewAt is New, with Last.fm's API at url, as tests want.
func NewAt(url string, h Hooks) *Scrobbler {
	l := &Scrobbler{hooks: h}
	l.client = &client{http: &http.Client{Timeout: 10 * time.Second}, endpoint: url, creds: l.credentials}
	return l
}

// credentials is the API account in use: the build's, or else the one the
// user entered.
func (l *Scrobbler) credentials() (key, secret string) {
	if BuiltIn() {
		return apiKey, apiSecret
	}
	if l.hooks.Credentials == nil {
		return "", ""
	}
	return l.hooks.Credentials()
}

// Available reports whether there is an API account to use.
func (l *Scrobbler) Available() bool {
	key, secret := l.credentials()
	return key != "" && secret != ""
}

// Connecting reports whether the user is being asked to allow Gophony.
func (l *Scrobbler) Connecting() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.pending != ""
}

// Err is why connecting failed, to show, or "".
func (l *Scrobbler) Err() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.err
}

func (l *Scrobbler) changed() {
	if l.hooks.Changed != nil {
		l.hooks.Changed()
	}
}

func (l *Scrobbler) setSession(key, user string) {
	if l.hooks.SetSession != nil {
		l.hooks.SetSession(key, user)
	}
}

// Connect asks Last.fm for a token, opens the page where the user allows
// Gophony, and waits for them to, for up to five minutes.
func (l *Scrobbler) Connect() {
	if !l.Available() || l.Connecting() {
		return
	}
	go func() {
		var tok struct {
			Token string `json:"token"`
		}
		if err := l.client.call("auth.getToken", nil, &tok); err != nil || tok.Token == "" {
			log.Println("last.fm: token:", err)
			msg := i18n.T("lastfm.failed")
			if code := code(err); code == 10 || code == 13 || code == 26 {
				msg = i18n.T("lastfm.bad_key") // invalid key, signature or suspended key
			}
			l.fail(msg)
			return
		}
		l.mu.Lock()
		l.pending, l.err = tok.Token, ""
		l.mu.Unlock()
		l.changed()
		key, _ := l.credentials()
		if l.hooks.Open != nil {
			l.hooks.Open("https://www.last.fm/api/auth/?api_key=" + url.QueryEscape(key) + "&token=" + url.QueryEscape(tok.Token))
		}

		deadline := time.Now().Add(5 * time.Minute)
		for time.Now().Before(deadline) {
			time.Sleep(3 * time.Second)
			l.mu.Lock()
			still := l.pending == tok.Token
			l.mu.Unlock()
			if !still {
				return // cancelled
			}
			var sess struct {
				Session struct {
					Name string `json:"name"`
					Key  string `json:"key"`
				} `json:"session"`
			}
			err := l.client.call("auth.getSession", url.Values{"token": {tok.Token}}, &sess)
			if code := code(err); code == 14 || code == 16 {
				continue // not allowed yet
			}
			if err != nil || sess.Session.Key == "" {
				log.Println("last.fm: session:", err)
				l.fail(i18n.T("lastfm.failed"))
				return
			}
			l.setSession(sess.Session.Key, sess.Session.Name)
			l.mu.Lock()
			l.pending = ""
			l.mu.Unlock()
			l.changed()
			return
		}
		l.fail("")
	}()
}

func (l *Scrobbler) fail(msg string) {
	l.mu.Lock()
	l.pending, l.err = "", msg
	l.mu.Unlock()
	l.changed()
}

// Cancel stops waiting for the user to allow Gophony.
func (l *Scrobbler) Cancel() { l.fail("") }

// Disconnect forgets the session.
func (l *Scrobbler) Disconnect() {
	l.setSession("", "")
	l.fail("")
}

// Run follows the player from a goroutine of its own, once a second: now
// is what plays, and the session of the account to scrobble to, or "" to
// scrobble nothing.
func (l *Scrobbler) Run(now func() (Play, string)) {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for range t.C {
		play, session := now()
		if !l.Available() || session == "" {
			l.key = ""
			continue
		}
		l.tick(play, time.Now(), session)
	}
}

// tick takes the player's state at now.
func (l *Scrobbler) tick(snap Play, now time.Time, session string) {
	if snap.Ad || snap.Title == "" || snap.Artist == "" {
		l.lastTick = now
		return
	}
	if !snap.Settled {
		return
	}
	pos := snap.Position
	if key := snap.Key; key != l.key {
		l.key = key
		l.track = track{Artist: snap.Artist, Title: snap.Title, Album: snap.Album, Duration: snap.Duration, Started: now.Add(-time.Duration(pos * float64(time.Second)))}
		l.played, l.announced, l.scrobbled = 0, false, false
	} else if l.scrobbled && pos < 10 && l.lastPos > pos+30 {
		// The same song again, from the start: it counts again.
		l.track.Started = now.Add(-time.Duration(pos * float64(time.Second)))
		l.played, l.announced, l.scrobbled = 0, false, false
	} else if snap.Playing && !snap.Buffering && !l.lastTick.IsZero() {
		l.played += min(now.Sub(l.lastTick).Seconds(), 3)
	}
	if snap.Duration > 0 {
		l.track.Duration = snap.Duration
	}
	l.lastPos, l.lastTick = pos, now

	if snap.Playing && !l.announced {
		l.announced = true
		go func(t track) {
			if err := l.client.call("track.updateNowPlaying", t.values(session), nil); err != nil {
				l.sessionError(err)
			}
		}(l.track)
	}
	if !l.scrobbled && scrobbles(l.track.Duration, l.played) {
		l.scrobbled = true
		l.queue = append(l.queue, l.track)
		l.flush(session)
	}
}

// flush sends the scrobbles waiting, up to 50 at a time, as Last.fm takes.
func (l *Scrobbler) flush(session string) {
	batch := l.queue[:min(len(l.queue), 50)]
	v := url.Values{"sk": {session}}
	for i, t := range batch {
		n := fmt.Sprintf("[%d]", i)
		v.Set("artist"+n, t.Artist)
		v.Set("track"+n, t.Title)
		v.Set("timestamp"+n, fmt.Sprint(t.Started.Unix()))
		if t.Album != "" {
			v.Set("album"+n, t.Album)
		}
		if t.Duration > 0 {
			v.Set("duration"+n, fmt.Sprint(int(t.Duration)))
		}
	}
	err := l.client.call("track.scrobble", v, nil)
	switch code := code(err); {
	case err == nil:
		l.queue = l.queue[len(batch):]
	case code == 11 || code == 16 || code == 29 || code == 0:
		// Last.fm or the network is down for now: keep them for the next
		// one, within reason.
		log.Println("last.fm: scrobble:", err)
		if len(l.queue) > 500 {
			l.queue = l.queue[len(l.queue)-500:]
		}
	default:
		log.Println("last.fm: scrobble:", err)
		l.queue = l.queue[len(batch):]
		l.sessionError(err)
	}
}

// sessionError forgets a session Last.fm no longer takes (the user
// revoked it), so Settings asks to connect again.
func (l *Scrobbler) sessionError(err error) {
	if code(err) == 9 {
		log.Println("last.fm: session revoked")
		l.setSession("", "")
		l.changed()
	}
}
