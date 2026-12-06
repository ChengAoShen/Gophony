package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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
	if l, err := lrclib(ctx, s, true); err == nil && l.Synced {
		return l, nil
	}
	if l, err := ytmLyrics(ctx, api, s.VideoID); err == nil {
		return l, nil
	}
	if l, err := lrclib(ctx, s, false); err == nil {
		return l, nil
	}
	return nil, errNoLyrics
}

// romanized reports whether rec's lyrics are the song's in Latin letters:
// the song is titled or sung by a name in Chinese, Japanese or Korean, and
// its lyrics have none of their letters.
func (rec lrcRecord) romanized(s TrackState) bool {
	text := rec.SyncedLyrics + rec.PlainLyrics
	return strings.TrimSpace(text) != "" && hasCJK(s.Title+s.Artist) && !hasCJK(text)
}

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
// romanized.
func lrclib(ctx context.Context, s TrackState, original bool) (*Lyrics, error) {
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
	var rec lrcRecord
	err := getJSON(ctx, "https://lrclib.net/api/get?"+q.Encode(), &rec)
	if err != nil || (rec.SyncedLyrics == "" && rec.PlainLyrics == "") || original && rec.romanized(s) {
		// Search, for a title spelled a little differently, and take the
		// closest in length.
		var recs []lrcRecord
		q := url.Values{"track_name": {s.Title}, "artist_name": {artist}}
		if err := getJSON(ctx, "https://lrclib.net/api/search?"+q.Encode(), &recs); err != nil {
			return nil, err
		}
		best := -1
		for i, r := range recs {
			if r.SyncedLyrics == "" && r.PlainLyrics == "" {
				continue
			}
			if s.Duration > 0 && math.Abs(r.Duration-s.Duration) > 4 {
				continue
			}
			if original && r.romanized(s) {
				continue
			}
			if best < 0 || (r.SyncedLyrics != "" && recs[best].SyncedLyrics == "") {
				best = i
			}
		}
		if best < 0 {
			return nil, errNoLyrics
		}
		rec = recs[best]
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
	if s.Title != "" && s.Artist != "" {
		artist := strings.TrimSpace(strings.Split(s.Artist, " • ")[0])
		var recs []lrcRecord
		q := url.Values{"track_name": {s.Title}, "artist_name": {artist}}
		lrcErr = getJSON(ctx, "https://lrclib.net/api/search?"+q.Encode(), &recs)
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
			v := LyricsVersion{Lyrics: l, Preview: lyricsPreview(l), Romanized: r.romanized(s)}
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
