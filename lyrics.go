package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"gophony/internal/i18n"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Lyrics are a track's words: lines with the time each starts at when
// they are synced, or plain lines.
type Lyrics struct {
	Lines  []LyricLine
	Synced bool
	Source string // who provides them, shown under them
}

type LyricLine struct {
	At   float64 // seconds; 0 for plain lyrics
	Text string
}

var errNoLyrics = errors.New("no lyrics for this track")

// fetchLyrics finds the track's lyrics: synced ones from LRCLIB, an open
// database of lyrics, which gets the track's title, artist, album and
// length and nothing else; or else YouTube Music's own, which are plain.
//
// LRCLIB often has several versions of a song's lyrics: for a song titled
// in Chinese, Japanese or Korean, some are romanized (pinyin, romaji),
// which are taken only when there is nothing in the song's own script.
func fetchLyrics(ctx context.Context, api *API, s TrackState) (*Lyrics, error) {
	tracks := lyricsTracks(ctx, api, s)
	cjk := tracksCJK(tracks)
	for _, t := range tracks {
		if l, err := lrclib(ctx, t, true, cjk); err == nil && l.Synced {
			return l, nil
		}
	}
	if l, err := ytmLyrics(ctx, api, s.VideoID); err == nil {
		return l, nil
	}
	for _, t := range tracks {
		if l, err := lrclib(ctx, t, false, cjk); err == nil {
			return l, nil
		}
	}
	return nil, errNoLyrics
}

// lyricsTracks is the track as LRCLIB may know it: by its names in the
// language of its artist first, then as the player shows it. The page
// shows them in the account's language, and YouTube Music gives many
// Chinese, Japanese and Korean artists a Latin name in English (周传雄 is
// "Steve Chou", 青花 "青花 - Qing Hua"), under which LRCLIB has the
// lyrics in pinyin if at all. The names in the language of the app, when
// it is Chinese, Japanese or Korean, else in Chinese for a track named in
// those scripts, are the artist's own.
func lyricsTracks(ctx context.Context, api *API, s TrackState) []TrackState {
	hl := i18n.Current()
	if !strings.HasPrefix(hl, "zh") && hl != "ja" && hl != "ko" {
		if !hasCJK(s.Title + s.Artist) {
			return []TrackState{s}
		}
		hl = "zh-CN"
	}
	if s.VideoID == "" || api == nil {
		return []TrackState{s}
	}
	title, artist, album, err := api.TrackNames(ctx, s.VideoID, hl)
	if err != nil || title == "" || artist == "" || title == s.Title && artist == s.Artist {
		return []TrackState{s}
	}
	n := s
	n.Title, n.Artist = title, artist
	if s.Album != "" && album != "" {
		n.Album = album
	}
	return []TrackState{n, s}
}

// tracksCJK reports whether any of the track's names is in Chinese,
// Japanese or Korean: its lyrics then are too.
func tracksCJK(tracks []TrackState) bool {
	for _, t := range tracks {
		if hasCJK(t.Title + t.Artist) {
			return true
		}
	}
	return false
}

// TrackNames is the title, artist and album of videoID in the language hl,
// as YouTube Music's queue shows them.
func (a *API) TrackNames(ctx context.Context, videoID, hl string) (title, artist, album string, err error) {
	out, err := a.callIn(ctx, "next", map[string]any{"videoId": videoID}, hl)
	if err != nil {
		return "", "", "", err
	}
	title, artist, album = trackNames(out, videoID)
	return title, artist, album, nil
}

// trackNames reads videoID's names from a next response.
func trackNames(out obj, videoID string) (title, artist, album string) {
	walk(out, func(o obj) bool {
		r, ok := o["playlistPanelVideoRenderer"].(obj)
		if !ok || str(r, "videoId") != videoID {
			return false
		}
		title = runs(r["title"])
		parts := strings.Split(runs(r["longBylineText"]), " • ")
		artist = strings.TrimSpace(parts[0])
		if len(parts) >= 3 {
			album = strings.TrimSpace(parts[1])
		}
		return true
	})
	return title, artist, album
}

// romanized reports whether rec's lyrics are the song's in Latin letters:
// the song is named in Chinese, Japanese or Korean (cjk), and its lyrics
// have none of their letters.
func (rec lrcRecord) romanized(cjk bool) bool {
	text := rec.SyncedLyrics + rec.PlainLyrics
	return strings.TrimSpace(text) != "" && cjk && !hasCJK(text)
}

// lrclibBase is LRCLIB's API.
var lrclibBase = "https://lrclib.net/api"

var lyricsClient = &http.Client{Timeout: 8 * time.Second}

type lrcRecord struct {
	TrackName    string  `json:"trackName"`
	ArtistName   string  `json:"artistName"`
	Duration     float64 `json:"duration"`
	Instrumental bool    `json:"instrumental"`
	PlainLyrics  string  `json:"plainLyrics"`
	SyncedLyrics string  `json:"syncedLyrics"`
}

// lrclib finds the track's lyrics on LRCLIB; with original, none that are
// romanized for a track named in Chinese, Japanese or Korean (cjk).
func lrclib(ctx context.Context, s TrackState, original, cjk bool) (*Lyrics, error) {
	if s.Title == "" || s.Artist == "" {
		return nil, errNoLyrics
	}
	artist := strings.TrimSpace(strings.Split(s.Artist, " • ")[0])
	q := url.Values{"track_name": {s.Title}, "artist_name": {artist}}
	if s.Album != "" {
		q.Set("album_name", s.Album)
	}
	if s.Duration > 0 {
		q.Set("duration", strconv.Itoa(int(math.Round(s.Duration))))
	}
	usable := func(r lrcRecord) bool {
		if r.Instrumental || r.SyncedLyrics == "" && r.PlainLyrics == "" {
			return false
		}
		if s.Duration > 0 && r.Duration > 0 && math.Abs(r.Duration-s.Duration) > 4 {
			return false
		}
		return !original || !r.romanized(cjk)
	}
	var rec lrcRecord
	err := getJSON(ctx, lrclibBase+"/get?"+q.Encode(), &rec)
	if err != nil || !usable(rec) || rec.SyncedLyrics == "" {
		// The match has no synced lyrics, or none of use: search, for a
		// title spelled a little differently, and take synced lyrics over
		// plain ones; then search the words of the title and artist.
		got := usable(rec) && err == nil
		for _, q := range []url.Values{
			{"track_name": {s.Title}, "artist_name": {artist}},
			{"q": {s.Title + " " + artist}},
		} {
			var recs []lrcRecord
			if err := getJSON(ctx, lrclibBase+"/search?"+q.Encode(), &recs); err != nil {
				continue
			}
			for _, r := range recs {
				if usable(r) && (!got || r.SyncedLyrics != "" && rec.SyncedLyrics == "") {
					rec, got = r, true
				}
			}
			if got && rec.SyncedLyrics != "" {
				break
			}
		}
		if !got {
			return nil, errNoLyrics
		}
	}
	if rec.SyncedLyrics != "" {
		if lines := parseLRC(rec.SyncedLyrics); len(lines) > 0 {
			return &Lyrics{Lines: lines, Synced: true, Source: "LRCLIB"}, nil
		}
	}
	if rec.PlainLyrics != "" {
		return &Lyrics{Lines: plainLines(rec.PlainLyrics), Source: "LRCLIB"}, nil
	}
	return nil, errNoLyrics
}

func getJSON(ctx context.Context, u string, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", appName+" "+appVersion+" ("+repoURL+")")
	resp, err := lyricsClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s", resp.Status)
	}
	return json.NewDecoder(resp.Body).Decode(v)
}

var lrcTag = regexp.MustCompile(`\[(\d+):(\d+(?:[.:]\d+)?)\]`)

// parseLRC reads LRC: lines led by one or more [mm:ss.xx] times.
func parseLRC(s string) []LyricLine {
	var out []LyricLine
	for _, raw := range strings.Split(s, "\n") {
		tags := lrcTag.FindAllStringSubmatchIndex(raw, -1)
		if len(tags) == 0 {
			continue
		}
		text := strings.TrimSpace(raw[tags[len(tags)-1][1]:])
		for _, t := range tags {
			m, _ := strconv.Atoi(raw[t[2]:t[3]])
			sec, _ := strconv.ParseFloat(strings.Replace(raw[t[4]:t[5]], ":", ".", 1), 64)
			out = append(out, LyricLine{At: float64(m)*60 + sec, Text: text})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].At < out[j].At })
	// Drop empty lines at the start; keep others, which mark pauses.
	for len(out) > 0 && out[0].Text == "" {
		out = out[1:]
	}
	return out
}

func plainLines(s string) []LyricLine {
	var out []LyricLine
	for _, l := range strings.Split(strings.ReplaceAll(s, "\r", ""), "\n") {
		out = append(out, LyricLine{Text: strings.TrimSpace(l)})
	}
	return out
}

// ytmLyrics reads YouTube Music's lyrics tab: the "next" response names
// a browse page (MPLY…) whose description shelf holds them.
func ytmLyrics(ctx context.Context, api *API, videoID string) (*Lyrics, error) {
	if api == nil || videoID == "" {
		return nil, errNoLyrics
	}
	next, err := api.call(ctx, "next", map[string]any{"videoId": videoID})
	if err != nil {
		return nil, err
	}
	id := ""
	walk(next, func(o obj) bool {
		if b, ok := o["browseEndpoint"].(obj); ok {
			if s, _ := b["browseId"].(string); strings.HasPrefix(s, "MPLY") {
				id = s
				return true
			}
		}
		return false
	})
	if id == "" {
		return nil, errNoLyrics
	}
	page, err := api.call(ctx, "browse", map[string]any{"browseId": id})
	if err != nil {
		return nil, err
	}
	shelf, _ := find(page, "musicDescriptionShelfRenderer").(obj)
	text := runs(get(shelf, "description"))
	if strings.TrimSpace(text) == "" {
		return nil, errNoLyrics
	}
	src := strings.TrimPrefix(runs(get(shelf, "footer")), "Source: ")
	return &Lyrics{Lines: plainLines(text), Source: src}, nil
}

// walk calls fn on every object inside o until fn returns true.
func walk(o any, fn func(obj) bool) bool {
	switch v := o.(type) {
	case obj:
		if fn(v) {
			return true
		}
		for _, x := range v {
			if walk(x, fn) {
				return true
			}
		}
	case []any:
		for _, x := range v {
			if walk(x, fn) {
				return true
			}
		}
	}
	return false
}

// lineAt returns the index of the synced line playing at t, -1 before
// the first.
func (l *Lyrics) lineAt(t float64) int {
	return sort.Search(len(l.Lines), func(i int) bool { return l.Lines[i].At > t }) - 1
}

// LyricsVersion is one of a track's lyrics, for the user to pick when the
// one chosen for them is not the one they want.
type LyricsVersion struct {
	Lyrics    *Lyrics
	Preview   string // a line of it, to tell the versions apart
	Romanized bool   // in Latin letters, for a song in Chinese, Japanese or Korean
}

// maxLyricsVersions is as many versions as the menu lists.
const maxLyricsVersions = 8

// lyricsVersions lists the track's lyrics: LRCLIB's of its length, the
// same text once (it often has a song several times, a few milliseconds
// apart), synced first and romanized last; then YouTube Music's.
func lyricsVersions(ctx context.Context, api *API, s TrackState) ([]LyricsVersion, error) {
	var out []LyricsVersion
	var lrcErr error
	tracks := lyricsTracks(ctx, api, s)
	cjk := tracksCJK(tracks)
	if s.Title != "" && s.Artist != "" {
		// Under each of its names, those in its artist's language first.
		var recs []lrcRecord
		for _, t := range tracks {
			artist := strings.TrimSpace(strings.Split(t.Artist, " • ")[0])
			var got []lrcRecord
			q := url.Values{"track_name": {t.Title}, "artist_name": {artist}}
			if err := getJSON(ctx, lrclibBase+"/search?"+q.Encode(), &got); err != nil {
				lrcErr = err
			}
			recs = append(recs, got...)
		}
		seen := map[string]bool{}
		var synced, plain, roman []LyricsVersion
		for _, r := range recs {
			if r.Instrumental || r.SyncedLyrics == "" && r.PlainLyrics == "" {
				continue
			}
			if s.Duration > 0 && math.Abs(r.Duration-s.Duration) > 4 {
				continue
			}
			var l *Lyrics
			if r.SyncedLyrics != "" {
				if lines := parseLRC(r.SyncedLyrics); len(lines) > 0 {
					l = &Lyrics{Lines: lines, Synced: true, Source: "LRCLIB"}
				}
			}
			if l == nil && r.PlainLyrics != "" {
				l = &Lyrics{Lines: plainLines(r.PlainLyrics), Source: "LRCLIB"}
			}
			if l == nil {
				continue
			}
			sig := lyricsSignature(l)
			if seen[sig] {
				continue
			}
			seen[sig] = true
			v := LyricsVersion{Lyrics: l, Preview: lyricsPreview(l), Romanized: r.romanized(cjk)}
			switch {
			case v.Romanized:
				roman = append(roman, v)
			case l.Synced:
				synced = append(synced, v)
			default:
				plain = append(plain, v)
			}
		}
		out = append(append(append(out, synced...), plain...), roman...)
	}
	if len(out) > maxLyricsVersions-1 {
		out = out[:maxLyricsVersions-1]
	}
	if l, err := ytmLyrics(ctx, api, s.VideoID); err == nil {
		out = append(out, LyricsVersion{Lyrics: l, Preview: lyricsPreview(l)})
	}
	if len(out) == 0 {
		if lrcErr != nil {
			return nil, lrcErr
		}
		return nil, errNoLyrics
	}
	return out, nil
}

// lyricsSignature is the words of l, without timing, spacing or case: two
// versions with the same are the same lyrics.
func lyricsSignature(l *Lyrics) string {
	var b strings.Builder
	for _, ln := range l.Lines {
		for _, r := range strings.ToLower(ln.Text) {
			if unicode.IsLetter(r) || unicode.IsNumber(r) {
				b.WriteRune(r)
			}
		}
	}
	return b.String()
}

// lyricsPreview is a line of l that says what it is: the first that isn't
// credits ("作词 : …", "Lyrics by …"), cut short.
func lyricsPreview(l *Lyrics) string {
	first := ""
	for _, ln := range l.Lines {
		t := strings.TrimSpace(ln.Text)
		if t == "" {
			continue
		}
		if first == "" {
			first = t
		}
		if strings.ContainsAny(t, ":：") {
			continue
		}
		first = t
		break
	}
	if r := []rune(first); len(r) > 42 {
		first = string(r[:41]) + "…"
	}
	return first
}
