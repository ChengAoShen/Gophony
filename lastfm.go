package main

import (
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"gophony/internal/config"
	"log"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
)

// Last.fm records what the user listens to ("scrobbles") on their Last.fm
// profile, and shows the song playing now there. The user connects their
// account once, in Settings: Gophony opens Last.fm's page that asks them
// to allow it, and keeps the session Last.fm then gives. A song counts
// once it has played for half its length or four minutes, whichever comes
// first, and only if it is longer than 30 seconds, as Last.fm asks.

// Gophony's API account at Last.fm (last.fm/api/account). A desktop app
// can't keep the secret from its users; Last.fm knows, and only signs
// requests with it. Last.fm gives API accounts to its Pro subscribers
// only: without one here, the user enters their own in Settings.
const (
	lastfmAPIKey = ""
	lastfmSecret = ""
)

const lastfmEndpoint = "https://ws.audioscrobbler.com/2.0/"

// lastfmBuiltIn reports whether this build has an API account.
func lastfmBuiltIn() bool { return lastfmAPIKey != "" && lastfmSecret != "" }

// lastfmCredentials is the API account in use: the build's, or else the
// one the user entered.
func lastfmCredentials() (key, secret string) {
	if lastfmBuiltIn() {
		return lastfmAPIKey, lastfmSecret
	}
	s := settings.Get()
	return s.LastfmKey, s.LastfmSecret
}

// lastfmAvailable reports whether there is an API account to use.
func lastfmAvailable() bool {
	key, secret := lastfmCredentials()
	return key != "" && secret != ""
}

type lastfmError struct {
	Code    int    `json:"error"`
	Message string `json:"message"`
}

func (e *lastfmError) Error() string { return fmt.Sprintf("last.fm %d: %s", e.Code, e.Message) }

// lastfmSign signs params as Last.fm asks: every parameter but format,
// sorted by name, name and value run together, then the secret, as MD5.
func lastfmSign(params url.Values, secret string) string {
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

type lastfmClient struct {
	http     *http.Client
	endpoint string
	key      string
	secret   string
}

// call runs method, signed, and decodes its answer into out.
func (c *lastfmClient) call(method string, params url.Values, out any) error {
	if params == nil {
		params = url.Values{}
	}
	key, secret := c.key, c.secret
	if key == "" {
		key, secret = lastfmCredentials()
	}
	params.Set("method", method)
	params.Set("api_key", key)
	params.Set("api_sig", lastfmSign(params, secret))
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
	var e lastfmError
	if json.Unmarshal(raw, &e) == nil && e.Code != 0 {
		return &e
	}
	if out != nil {
		return json.Unmarshal(raw, out)
	}
	return nil
}

func lastfmCode(err error) int {
	var e *lastfmError
	if errors.As(err, &e) {
		return e.Code
	}
	return 0
}

// lastfmTrack is a song as Last.fm takes it.
type lastfmTrack struct {
	Artist, Title, Album string
	Duration             float64 // seconds
	Started              time.Time
}

func (t lastfmTrack) values(session string) url.Values {
	v := url.Values{"artist": {t.Artist}, "track": {t.Title}, "sk": {session}}
	if t.Album != "" {
		v.Set("album", t.Album)
	}
	if t.Duration > 0 {
		v.Set("duration", fmt.Sprint(int(t.Duration)))
	}
	return v
}

// lastfmScrobbles reports whether a track of duration seconds counts once
// played for played seconds.
func lastfmScrobbles(duration, played float64) bool {
	if duration <= 30 {
		return false
	}
	return played >= min(duration/2, 240)
}

// lastfmScrobbler follows the player and the account.
type lastfmScrobbler struct {
	client *lastfmClient

	mu      sync.Mutex
	pending string // the token of a connection the user is asked to allow
	err     string // why connecting failed, shown in Settings

	// The track being listened to, from the player's goroutine only.
	key       string
	track     lastfmTrack
	played    float64
	lastPos   float64
	lastTick  time.Time
	announced bool
	scrobbled bool
	queue     []lastfmTrack // scrobbles Last.fm couldn't take yet
}

// lastfm's client takes the API account of lastfmCredentials.
var lastfm = &lastfmScrobbler{client: &lastfmClient{
	http:     &http.Client{Timeout: 10 * time.Second},
	endpoint: lastfmEndpoint,
}}

// Connecting reports whether the user is being asked to allow Gophony.
func (l *lastfmScrobbler) Connecting() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.pending != ""
}

func (l *lastfmScrobbler) Err() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.err
}

func lastfmRedraw() {
	mygo.RunOnMain(func() {
		if mainWin != nil {
			mainWin.Invalidate()
		}
	})
}

// Connect asks Last.fm for a token, opens the page where the user allows
// Gophony, and waits for them to, for up to five minutes.
func (l *lastfmScrobbler) Connect() {
	if !lastfmAvailable() || l.Connecting() {
		return
	}
	go func() {
		var tok struct {
			Token string `json:"token"`
		}
		if err := l.client.call("auth.getToken", nil, &tok); err != nil || tok.Token == "" {
			log.Println("last.fm: token:", err)
			msg := tr("lastfm.failed")
			if code := lastfmCode(err); code == 10 || code == 13 || code == 26 {
				msg = tr("lastfm.bad_key") // invalid key, signature or suspended key
			}
			l.fail(msg)
			return
		}
		l.mu.Lock()
		l.pending, l.err = tok.Token, ""
		l.mu.Unlock()
		lastfmRedraw()
		key, _ := lastfmCredentials()
		mygo.Shell.OpenExternal("https://www.last.fm/api/auth/?api_key=" + url.QueryEscape(key) + "&token=" + url.QueryEscape(tok.Token))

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
			if code := lastfmCode(err); code == 14 || code == 16 {
				continue // not allowed yet
			}
			if err != nil || sess.Session.Key == "" {
				log.Println("last.fm: session:", err)
				l.fail(tr("lastfm.failed"))
				return
			}
			settings.Change(func(s *config.Settings) {
				s.LastfmSession, s.LastfmUser, s.Lastfm = sess.Session.Key, sess.Session.Name, true
			})
			l.mu.Lock()
			l.pending = ""
			l.mu.Unlock()
			lastfmRedraw()
			return
		}
		l.fail("")
	}()
}

func (l *lastfmScrobbler) fail(msg string) {
	l.mu.Lock()
	l.pending, l.err = "", msg
	l.mu.Unlock()
	lastfmRedraw()
}

// Cancel stops waiting for the user to allow Gophony.
func (l *lastfmScrobbler) Cancel() { l.fail("") }

// Disconnect forgets the session.
func (l *lastfmScrobbler) Disconnect() {
	settings.Change(func(s *config.Settings) { s.LastfmSession, s.LastfmUser = "", "" })
	l.fail("")
}

// run follows the player from a goroutine of its own.
func (l *lastfmScrobbler) run(p *Player) {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for range t.C {
		s := settings.Get()
		if !lastfmAvailable() || s.LastfmSession == "" || !s.Lastfm {
			l.key = ""
			continue
		}
		l.tick(p.Snapshot(), time.Now(), s.LastfmSession)
	}
}

// tick takes the player's state at now.
func (l *lastfmScrobbler) tick(snap Snapshot, now time.Time, session string) {
	if snap.Ad || snap.Title == "" || snap.Artist == "" {
		l.lastTick = now
		return
	}
	if settled, _ := snap.MetaSettled(); !settled {
		return
	}
	pos := snap.Now()
	if key := snap.Key(); key != l.key {
		l.key = key
		l.track = lastfmTrack{Artist: snap.Artist, Title: snap.Title, Album: snap.Album, Duration: snap.Duration, Started: now.Add(-time.Duration(pos * float64(time.Second)))}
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
		go func(t lastfmTrack) {
			if err := l.client.call("track.updateNowPlaying", t.values(session), nil); err != nil {
				l.sessionError(err)
			}
		}(l.track)
	}
	if !l.scrobbled && lastfmScrobbles(l.track.Duration, l.played) {
		l.scrobbled = true
		l.queue = append(l.queue, l.track)
		l.flush(session)
	}
}

// flush sends the scrobbles waiting, up to 50 at a time, as Last.fm takes.
func (l *lastfmScrobbler) flush(session string) {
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
	switch code := lastfmCode(err); {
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
func (l *lastfmScrobbler) sessionError(err error) {
	if lastfmCode(err) == 9 {
		log.Println("last.fm: session revoked")
		settings.Change(func(s *config.Settings) { s.LastfmSession, s.LastfmUser = "", "" })
		lastfmRedraw()
	}
}
